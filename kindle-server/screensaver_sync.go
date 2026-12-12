package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

type SystemScreensaverStatus struct {
	Enabled       bool   `json:"enabled"`
	LastSyncedAt  int64  `json:"lastSyncedAt,omitempty"`
	LastSyncedTip string `json:"lastSyncedTip,omitempty"`
}

const (
	screensaverMarkerName     = ".legado-box-ss-marker"
	screensaverManifestName   = "manifest.json"
	screensaverSourceSigName  = "source-sig.txt"
	screensaverMaxRotateSlots = 12
)

var (
	screensaverTargetDir    = "/usr/share/blanket/screensaver"
	screensaverWorkRoot     = "/tmp/legado-box-ss"
	screensaverSupportedFn  = platformSupportsSystemScreensaver
	screensaverIsMountedFn  = platformIsPathMounted
	screensaverBindMountFn  = platformBindMount
	screensaverUnmountFn    = platformUnmount
	screensaverScreenSizeFn = platformScreensaverScreenSize
)

func (a *App) getSystemScreensaverStatus() SystemScreensaverStatus {
	cfg := a.getBoxConfig()
	if cfg.SystemScreensaver == nil {
		return SystemScreensaverStatus{}
	}
	return SystemScreensaverStatus{
		Enabled:       cfg.SystemScreensaver.Enabled,
		LastSyncedAt:  cfg.SystemScreensaver.LastSyncedAt,
		LastSyncedTip: cfg.SystemScreensaver.LastSyncedTip,
	}
}

func (a *App) handleWallpaperSystemScreensaver(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                true,
			"systemScreensaver": a.getSystemScreensaverStatus(),
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}

		prevCfg := a.getBoxConfig()
		if _, err := a.updateBoxConfig(func(c *BoxConfig) error {
			if c.SystemScreensaver == nil {
				c.SystemScreensaver = &SystemScreensaverConfig{}
			}
			c.SystemScreensaver.Enabled = req.Enabled
			return nil
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		if err := a.syncSystemScreensaverMount(); err != nil {
			_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
				if prevCfg.SystemScreensaver != nil {
					ss := *prevCfg.SystemScreensaver
					c.SystemScreensaver = &ss
				} else {
					c.SystemScreensaver = nil
				}
				return nil
			})
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}

		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                true,
			"systemScreensaver": a.getSystemScreensaverStatus(),
			"status":            a.snapshotStatus(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET / POST")
	}
}

func resolveSystemScreensaverSources(root string) (sources []string, tip string, ok bool) {
	wp := readWallpaperSettings(root)
	if wp.Mode != 2 {
		return nil, "", false
	}

	if !wp.Rotate {
		if strings.EqualFold(wp.Name, receiptWallpaperFileName) {
			p := receiptWallpaperPath(root)
			if fileExists(p) {
				return []string{p}, "在读小票", true
			}
			return nil, "", false
		}
		if strings.EqualFold(wp.Name, calendarWallpaperFileName) {
			p := calendarWallpaperPath(root)
			if fileExists(p) {
				return []string{p}, "每日日历", true
			}
			return nil, "", false
		}
		safe := sanitizeUploadFilename(wp.Name)
		if safe == "" {
			return nil, "", false
		}
		p := filepath.Join(root, "kindle-legado", "inbox", "wallpapers", safe)
		if fileExists(p) {
			return []string{p}, safe, true
		}
		return nil, "", false
	}

	items := listUserWallpapers(root)
	if len(items) == 0 {
		return nil, "", false
	}
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	if len(names) > screensaverMaxRotateSlots {
		names = names[:screensaverMaxRotateSlots]
	}

	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	out := make([]string, 0, len(names))
	for _, name := range names {
		p := filepath.Join(wpDir, name)
		if fileExists(p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, "", false
	}
	return out, fmt.Sprintf("图库轮换（%d 张）", len(out)), true
}

func renderScreensaverGrayPNGToFile(srcPath, dstPath string, screenW, screenH int) error {
	screenW, screenH = normalizePortraitSize(screenW, screenH)

	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	imgCfg, format, err := image.DecodeConfig(f)
	_ = f.Close()
	if err != nil {
		return fmt.Errorf("解码壁纸尺寸失败: %w", err)
	}

	if strings.EqualFold(format, "png") && imgCfg.Width == screenW && imgCfg.Height == screenH {
		data, readErr := os.ReadFile(srcPath)
		if readErr != nil {
			return readErr
		}
		return writeBytesAtomic(dstPath, data, 0o644)
	}

	f2, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	srcImg, _, err := image.Decode(f2)
	_ = f2.Close()
	if err != nil {
		return fmt.Errorf("解码壁纸图像失败: %w", err)
	}

	sb := srcImg.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return fmt.Errorf("壁纸尺寸无效")
	}

	cropRect := sb
	targetRatio := float64(screenW) / float64(screenH)
	srcRatio := float64(sw) / float64(sh)
	if srcRatio > targetRatio {
		newW := int(float64(sh) * targetRatio)
		if newW < 1 {
			newW = 1
		}
		dx := (sw - newW) / 2
		cropRect = image.Rect(sb.Min.X+dx, sb.Min.Y, sb.Min.X+dx+newW, sb.Max.Y)
	} else if srcRatio < targetRatio {
		newH := int(float64(sw) / targetRatio)
		if newH < 1 {
			newH = 1
		}
		dy := (sh - newH) / 2
		cropRect = image.Rect(sb.Min.X, sb.Min.Y+dy, sb.Max.X, sb.Min.Y+dy+newH)
	}

	dst := image.NewGray(image.Rect(0, 0, screenW, screenH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), srcImg, cropRect, draw.Over, nil)
	return writeGrayPNGAtomic(dstPath, dst)
}

func scanScreensaverTargetDir(targetDir string) ([]string, []string, error) {
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return nil, nil, err
	}
	var pngNames, otherNames []string
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if strings.EqualFold(filepath.Ext(name), ".png") {
			pngNames = append(pngNames, name)
		} else {
			otherNames = append(otherNames, name)
		}
	}
	sort.Slice(pngNames, func(i, j int) bool {
		return strings.ToLower(pngNames[i]) < strings.ToLower(pngNames[j])
	})
	return pngNames, otherNames, nil
}

func linkOrCopyFileAtomic(srcPath, dstPath string) error {
	dir := filepath.Dir(dstPath)
	base := filepath.Base(dstPath)
	tmpPath := filepath.Join(dir, fmt.Sprintf(".tmp-%s-%d", base, time.Now().UnixNano()))
	_ = os.Remove(tmpPath)
	if err := os.Link(srcPath, tmpPath); err == nil {
		if err := os.Rename(tmpPath, dstPath); err == nil {
			return nil
		}
		_ = os.Remove(tmpPath)
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	return writeBytesAtomic(dstPath, data, 0o644)
}

func unmountSystemScreensaverLocked(targetDir, workRoot string) error {
	mntDir := filepath.Join(workRoot, "mnt")
	markerPath := filepath.Join(mntDir, screensaverMarkerName)
	targetMarker := filepath.Join(targetDir, screensaverMarkerName)

	if screensaverIsMountedFn(targetDir) {
		// Only unmount if this directory carries our marker (never detach LinkSS or third-party mounts).
		if !fileExists(targetMarker) && !fileExists(markerPath) {
			return nil
		}
		if err := screensaverUnmountFn(targetDir); err != nil {
			return err
		}
	}
	_ = os.RemoveAll(workRoot)
	return nil
}

func (a *App) syncSystemScreensaverBestEffort() {
	if err := a.syncSystemScreensaverMount(); err != nil {
		log.Printf("system-screensaver sync: %v", err)
	}
}

func (a *App) scheduleSystemScreensaverSync(delay time.Duration) {
	if !screensaverSupportedFn() {
		return
	}
	if delay <= 0 {
		delay = 1500 * time.Millisecond
	}
	select {
	case <-a.shutdownCh:
		return
	default:
	}
	a.sysScreensaverTimerMu.Lock()
	defer a.sysScreensaverTimerMu.Unlock()
	select {
	case <-a.shutdownCh:
		return
	default:
	}
	if a.sysScreensaverTimer != nil {
		a.sysScreensaverTimer.Reset(delay)
		return
	}
	a.sysScreensaverTimer = time.AfterFunc(delay, func() {
		select {
		case <-a.shutdownCh:
			return
		default:
			a.syncSystemScreensaverBestEffort()
		}
	})
}

func screensaverImageCacheKey(w, h int, srcPath string, sig fileSig) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%dx%d|%s|%d|%d", w, h, srcPath, sig.size, sig.modUnixNano)))
	return hex.EncodeToString(sum[:8])
}

func (a *App) syncSystemScreensaverMount() error {
	if !screensaverSupportedFn() {
		return nil
	}

	renderedCount := 0
	defer func() {
		if renderedCount > 0 {
			runtime.GC()
			debug.FreeOSMemory()
		}
	}()

	a.sysScreensaverMu.Lock()
	defer a.sysScreensaverMu.Unlock()

	targetDir := screensaverTargetDir
	workRoot := screensaverWorkRoot
	mntDir := filepath.Join(workRoot, "mnt")
	imgsDir := filepath.Join(workRoot, "imgs")
	manifestPath := filepath.Join(workRoot, screensaverManifestName)
	markerPath := filepath.Join(mntDir, screensaverMarkerName)
	targetMarker := filepath.Join(targetDir, screensaverMarkerName)

	cfg := a.getBoxConfig()
	if cfg.SystemScreensaver == nil || !cfg.SystemScreensaver.Enabled {
		return unmountSystemScreensaverLocked(targetDir, workRoot)
	}

	sources, tip, ok := resolveSystemScreensaverSources(a.root)
	if !ok || len(sources) == 0 {
		// System/Cover mode or no custom wallpaper yet -> restore native screensavers cleanly.
		return unmountSystemScreensaverLocked(targetDir, workRoot)
	}

	if !dirExists(targetDir) {
		return fmt.Errorf("未检测到系统屏保目录（%s）", targetDir)
	}

	isMounted := screensaverIsMountedFn(targetDir)
	hasOurMarker := fileExists(targetMarker) || fileExists(markerPath)
	if isMounted && !hasOurMarker {
		return fmt.Errorf("检测到系统屏保已被其他插件接管（如 LinkSS），为避免冲突未覆盖")
	}

	var pngNames []string
	if !isMounted {
		scannedPNGs, otherNames, err := scanScreensaverTargetDir(targetDir)
		if err != nil {
			return fmt.Errorf("读取系统屏保目录失败: %w", err)
		}
		if len(scannedPNGs) == 0 {
			return fmt.Errorf("系统屏保目录内未找到可用 PNG 槽位")
		}
		pngNames = scannedPNGs

		if err := os.MkdirAll(mntDir, 0o755); err != nil {
			return err
		}
		for _, other := range otherNames {
			src := filepath.Join(targetDir, other)
			info, statErr := os.Stat(src)
			if statErr != nil || info.IsDir() || info.Size() > 1<<20 {
				continue
			}
			if data, readErr := os.ReadFile(src); readErr == nil {
				_ = writeBytesAtomic(filepath.Join(mntDir, other), data, 0o644)
			}
		}
		if rawManifest, err := json.Marshal(pngNames); err == nil {
			_ = writeBytesAtomic(manifestPath, rawManifest, 0o644)
		}
	} else {
		if b, err := os.ReadFile(manifestPath); err == nil {
			_ = json.Unmarshal(b, &pngNames)
		}
		if len(pngNames) == 0 {
			scannedPNGs, _, err := scanScreensaverTargetDir(mntDir)
			if err != nil || len(scannedPNGs) == 0 {
				return fmt.Errorf("读取已挂载屏保列表失败")
			}
			pngNames = scannedPNGs
		}
	}

	if err := os.MkdirAll(imgsDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(mntDir, 0o755); err != nil {
		return err
	}

	w, h := screensaverScreenSizeFn()
	sourceSig := buildScreensaverSourceSig(w, h, tip, sources)
	sourceSigPath := filepath.Join(workRoot, screensaverSourceSigName)
	if isMounted && hasOurMarker && len(pngNames) > 0 {
		if prevSig, err := os.ReadFile(sourceSigPath); err == nil && strings.TrimSpace(string(prevSig)) == sourceSig {
			if allScreensaverSlotsPresent(mntDir, pngNames) {
				return nil
			}
		}
	}

	genFiles := make([]string, 0, len(sources))
	for _, srcPath := range sources {
		sig := fileStatSig(srcPath)
		key := screensaverImageCacheKey(w, h, srcPath, sig)
		dstImg := filepath.Join(imgsDir, fmt.Sprintf("cache-%s.png", key))
		if st, statErr := os.Stat(dstImg); statErr == nil && !st.IsDir() && st.Size() > 0 {
			genFiles = append(genFiles, dstImg)
			continue
		}
		if err := renderScreensaverGrayPNGToFile(srcPath, dstImg, w, h); err != nil {
			return err
		}
		renderedCount++
		genFiles = append(genFiles, dstImg)
	}

	for i, fname := range pngNames {
		srcGen := genFiles[i%len(genFiles)]
		dstSlot := filepath.Join(mntDir, fname)
		if err := linkOrCopyFileAtomic(srcGen, dstSlot); err != nil {
			return fmt.Errorf("更新系统屏保文件失败: %w", err)
		}
	}
	_ = writeBytesAtomic(markerPath, []byte("legado-box\n"), 0o644)

	// Remove older image generations so tmpfs footprint stays minimal.
	keepSet := make(map[string]bool, len(genFiles))
	for _, g := range genFiles {
		keepSet[filepath.Base(g)] = true
	}
	if oldEntries, err := os.ReadDir(imgsDir); err == nil {
		for _, ent := range oldEntries {
			if !keepSet[ent.Name()] {
				_ = os.Remove(filepath.Join(imgsDir, ent.Name()))
			}
		}
	}

	if !isMounted {
		if err := screensaverBindMountFn(mntDir, targetDir); err != nil {
			_ = os.RemoveAll(workRoot)
			return err
		}
	}
	_ = writeBytesAtomic(sourceSigPath, []byte(sourceSig+"\n"), 0o644)

	_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
		if c.SystemScreensaver == nil {
			return nil
		}
		c.SystemScreensaver.LastSyncedAt = time.Now().Unix()
		c.SystemScreensaver.LastSyncedTip = tip
		return nil
	})
	return nil
}

func buildScreensaverSourceSig(w, h int, tip string, sources []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%dx%d|%s", w, h, tip)
	for _, src := range sources {
		sig := fileStatSig(src)
		fmt.Fprintf(&b, "|%s:%d:%d", src, sig.size, sig.modUnixNano)
	}
	return b.String()
}

func allScreensaverSlotsPresent(mntDir string, pngNames []string) bool {
	if len(pngNames) == 0 {
		return false
	}
	for _, name := range pngNames {
		if !fileExists(filepath.Join(mntDir, name)) {
			return false
		}
	}
	return true
}
