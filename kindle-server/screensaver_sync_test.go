package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestPNG(t *testing.T, p string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{Y: uint8((x + y) % 256)})
		}
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func writeTestJPEG(t *testing.T, p string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 160, B: 200, A: 255})
		}
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
}

func TestSystemScreensaverResolveSources(t *testing.T) {
	root := t.TempDir()
	writeTestPNG(t, receiptWallpaperPath(root), 1072, 1448)
	writeTestPNG(t, calendarWallpaperPath(root), 1072, 1448)
	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	writeTestPNG(t, filepath.Join(wpDir, "a.png"), 1072, 1448)
	writeTestPNG(t, filepath.Join(wpDir, "b.jpg"), 1600, 1200)

	// Mode 0/1 must skip
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 0}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := resolveSystemScreensaverSources(root); ok {
		t.Fatal("expected mode 0 to skip")
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := resolveSystemScreensaverSources(root); ok {
		t.Fatal("expected mode 1 to skip")
	}

	// Receipt
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: receiptWallpaperFileName}); err != nil {
		t.Fatal(err)
	}
	srcs, _, ok := resolveSystemScreensaverSources(root)
	if !ok || len(srcs) != 1 || srcs[0] != receiptWallpaperPath(root) {
		t.Fatalf("expected receipt wallpaper, got ok=%v srcs=%v", ok, srcs)
	}

	// Calendar
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: calendarWallpaperFileName}); err != nil {
		t.Fatal(err)
	}
	srcs, _, ok = resolveSystemScreensaverSources(root)
	if !ok || len(srcs) != 1 || srcs[0] != calendarWallpaperPath(root) {
		t.Fatalf("expected calendar wallpaper, got ok=%v srcs=%v", ok, srcs)
	}

	// Custom fixed
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: "b.jpg"}); err != nil {
		t.Fatal(err)
	}
	srcs, _, ok = resolveSystemScreensaverSources(root)
	if !ok || len(srcs) != 1 || filepath.Base(srcs[0]) != "b.jpg" {
		t.Fatalf("expected b.jpg, got ok=%v srcs=%v", ok, srcs)
	}

	// Custom rotate
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: true}); err != nil {
		t.Fatal(err)
	}
	srcs, _, ok = resolveSystemScreensaverSources(root)
	if !ok || len(srcs) != 2 || filepath.Base(srcs[0]) != "a.png" || filepath.Base(srcs[1]) != "b.jpg" {
		t.Fatalf("expected both wallpapers in rotate mode, got ok=%v srcs=%v", ok, srcs)
	}
}

func TestSystemScreensaverBindMountLifecycleAndConflictGuard(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(t.TempDir(), "blanket-screensaver")
	workRoot := filepath.Join(t.TempDir(), "work-ss")
	for _, name := range []string{"bg_ss00.png", "bg_ss01.png", "bg_ss02.png", "bg_ss03.png"} {
		writeTestPNG(t, filepath.Join(targetDir, name), 1072, 1448)
	}

	writeTestPNG(t, receiptWallpaperPath(root), 1072, 1448)
	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	writeTestJPEG(t, filepath.Join(wpDir, "pic1.jpg"), 1600, 1200)
	writeTestPNG(t, filepath.Join(wpDir, "pic2.png"), 800, 1000)

	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: receiptWallpaperFileName}); err != nil {
		t.Fatal(err)
	}

	prevTarget := screensaverTargetDir
	prevWork := screensaverWorkRoot
	prevSup := screensaverSupportedFn
	prevMounted := screensaverIsMountedFn
	prevBind := screensaverBindMountFn
	prevUnmount := screensaverUnmountFn
	prevSize := screensaverScreenSizeFn
	t.Cleanup(func() {
		screensaverTargetDir = prevTarget
		screensaverWorkRoot = prevWork
		screensaverSupportedFn = prevSup
		screensaverIsMountedFn = prevMounted
		screensaverBindMountFn = prevBind
		screensaverUnmountFn = prevUnmount
		screensaverScreenSizeFn = prevSize
	})

	mounted := false
	bindCalls := 0
	unmountCalls := 0
	screensaverTargetDir = targetDir
	screensaverWorkRoot = workRoot
	screensaverSupportedFn = func() bool { return true }
	screensaverScreenSizeFn = func() (int, int) { return 1072, 1448 }
	screensaverIsMountedFn = func(_ string) bool { return mounted }
	screensaverBindMountFn = func(src, dst string) error {
		bindCalls++
		mounted = true
		return nil
	}
	screensaverUnmountFn = func(dst string) error {
		unmountCalls++
		mounted = false
		return nil
	}

	app := NewApp(root, 0, "manual", "KT6", time.Minute)
	t.Cleanup(app.triggerShutdown)

	// 1. Enable via API -> mounts once and creates all 4 slots + marker
	rec := httptest.NewRecorder()
	app.handleWallpaperSystemScreensaver(rec, httptest.NewRequest(http.MethodPost, "/api/wallpapers/system-screensaver", bytes.NewBufferString(`{"enabled":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("enable failed status=%d body=%s", rec.Code, rec.Body.String())
	}
	if bindCalls != 1 || !mounted {
		t.Fatalf("expected 1 bindMount, got bindCalls=%d mounted=%v", bindCalls, mounted)
	}
	mntDir := filepath.Join(workRoot, "mnt")
	if !fileExists(filepath.Join(mntDir, screensaverMarkerName)) {
		t.Fatal("expected marker file in mntDir")
	}
	for _, name := range []string{"bg_ss00.png", "bg_ss01.png", "bg_ss02.png", "bg_ss03.png"} {
		f, err := os.Open(filepath.Join(mntDir, name))
		if err != nil {
			t.Fatalf("missing slot %s: %v", name, err)
		}
		cfg, fmtName, err := image.DecodeConfig(f)
		_ = f.Close()
		if err != nil || fmtName != "png" || cfg.Width != 1072 || cfg.Height != 1448 {
			t.Fatalf("slot %s invalid png: fmt=%q %dx%d err=%v", name, fmtName, cfg.Width, cfg.Height, err)
		}
	}

	// 2. Switch to rotate mode -> updates slots in-place without extra bindMount, and maps multiple wallpapers
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: true}); err != nil {
		t.Fatal(err)
	}
	if err := app.syncSystemScreensaverMount(); err != nil {
		t.Fatalf("rotate sync failed: %v", err)
	}
	if bindCalls != 1 {
		t.Fatalf("expected no duplicate bindMount on update, got %d", bindCalls)
	}
	b0, _ := os.ReadFile(filepath.Join(mntDir, "bg_ss00.png"))
	b1, _ := os.ReadFile(filepath.Join(mntDir, "bg_ss01.png"))
	b2, _ := os.ReadFile(filepath.Join(mntDir, "bg_ss02.png"))
	if bytes.Equal(b0, b1) || !bytes.Equal(b0, b2) {
		t.Fatalf("expected round-robin slot mapping in rotate mode")
	}

	// 3. Switch back to System Mode (Mode=0) -> auto-unmounts cleanly
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 0}); err != nil {
		t.Fatal(err)
	}
	if err := app.syncSystemScreensaverMount(); err != nil {
		t.Fatalf("mode=0 sync failed: %v", err)
	}
	if unmountCalls != 1 || mounted {
		t.Fatalf("expected auto-unmount on mode=0, unmountCalls=%d mounted=%v", unmountCalls, mounted)
	}

	// 4. Disable via API -> restores cleanly; then if foreign mount exists without marker, refuse with conflict & rollback
	recDisable := httptest.NewRecorder()
	app.handleWallpaperSystemScreensaver(recDisable, httptest.NewRequest(http.MethodPost, "/api/wallpapers/system-screensaver", bytes.NewBufferString(`{"enabled":false}`)))
	if recDisable.Code != http.StatusOK || app.getSystemScreensaverStatus().Enabled {
		t.Fatalf("expected disable ok, got code=%d enabled=%v", recDisable.Code, app.getSystemScreensaverStatus().Enabled)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: receiptWallpaperFileName}); err != nil {
		t.Fatal(err)
	}
	mounted = true // foreign mount (no marker)
	recConflict := httptest.NewRecorder()
	app.handleWallpaperSystemScreensaver(recConflict, httptest.NewRequest(http.MethodPost, "/api/wallpapers/system-screensaver", bytes.NewBufferString(`{"enabled":true}`)))
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 on foreign mount conflict, got %d body=%s", recConflict.Code, recConflict.Body.String())
	}
	if unmountCalls != 1 {
		t.Fatalf("must never unmount foreign mount, unmountCalls=%d", unmountCalls)
	}
	if app.getSystemScreensaverStatus().Enabled {
		t.Fatal("expected Enabled rolled back to false on conflict")
	}
	var statusResp struct {
		OK bool `json:"ok"`
	}
	_ = json.Unmarshal(recConflict.Body.Bytes(), &statusResp)
	if statusResp.OK {
		t.Fatal("expected ok=false on conflict")
	}
}

func TestSystemScreensaverSkipsRerenderWhenUnchanged(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(t.TempDir(), "blanket-screensaver")
	workRoot := filepath.Join(t.TempDir(), "work-ss")
	for _, name := range []string{"bg_ss00.png", "bg_ss01.png"} {
		writeTestPNG(t, filepath.Join(targetDir, name), 1072, 1448)
	}
	writeTestPNG(t, receiptWallpaperPath(root), 1072, 1448)
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: receiptWallpaperFileName}); err != nil {
		t.Fatal(err)
	}

	prevTarget := screensaverTargetDir
	prevWork := screensaverWorkRoot
	prevSup := screensaverSupportedFn
	prevMounted := screensaverIsMountedFn
	prevBind := screensaverBindMountFn
	prevUnmount := screensaverUnmountFn
	prevSize := screensaverScreenSizeFn
	t.Cleanup(func() {
		screensaverTargetDir = prevTarget
		screensaverWorkRoot = prevWork
		screensaverSupportedFn = prevSup
		screensaverIsMountedFn = prevMounted
		screensaverBindMountFn = prevBind
		screensaverUnmountFn = prevUnmount
		screensaverScreenSizeFn = prevSize
	})

	mounted := false
	screensaverTargetDir = targetDir
	screensaverWorkRoot = workRoot
	screensaverSupportedFn = func() bool { return true }
	screensaverScreenSizeFn = func() (int, int) { return 1072, 1448 }
	screensaverIsMountedFn = func(_ string) bool { return mounted }
	screensaverBindMountFn = func(_, _ string) error {
		mounted = true
		return nil
	}
	screensaverUnmountFn = func(_ string) error {
		mounted = false
		return nil
	}

	app := NewApp(root, 0, "manual", "KT6", time.Minute)
	t.Cleanup(app.triggerShutdown)
	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.SystemScreensaver = &SystemScreensaverConfig{Enabled: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.syncSystemScreensaverMount(); err != nil {
		t.Fatalf("initial sync failed: %v", err)
	}
	imgsDir := filepath.Join(workRoot, "imgs")
	firstEntries, err := os.ReadDir(imgsDir)
	if err != nil || len(firstEntries) != 1 {
		t.Fatalf("expected 1 generated image after first sync, got len=%d err=%v", len(firstEntries), err)
	}
	firstGenName := firstEntries[0].Name()

	// Second sync with identical source & mount must skip re-encoding.
	if err := app.syncSystemScreensaverMount(); err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	secondEntries, err := os.ReadDir(imgsDir)
	if err != nil || len(secondEntries) != 1 {
		t.Fatalf("expected 1 generated image after second sync, got len=%d err=%v", len(secondEntries), err)
	}
	if secondEntries[0].Name() != firstGenName {
		t.Fatalf("expected unchanged gen file %s, got %s", firstGenName, secondEntries[0].Name())
	}
}

func TestWallpaperBatchUploadSkipsSyncAndPreservesOtherCache(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(t.TempDir(), "blanket-screensaver")
	workRoot := filepath.Join(t.TempDir(), "work-ss")
	writeTestPNG(t, filepath.Join(targetDir, "bg_ss00.png"), 1072, 1448)
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: true}); err != nil {
		t.Fatal(err)
	}

	prevTarget := screensaverTargetDir
	prevWork := screensaverWorkRoot
	prevSup := screensaverSupportedFn
	prevMounted := screensaverIsMountedFn
	prevBind := screensaverBindMountFn
	t.Cleanup(func() {
		screensaverTargetDir = prevTarget
		screensaverWorkRoot = prevWork
		screensaverSupportedFn = prevSup
		screensaverIsMountedFn = prevMounted
		screensaverBindMountFn = prevBind
	})

	bindCalls := 0
	screensaverTargetDir = targetDir
	screensaverWorkRoot = workRoot
	screensaverSupportedFn = func() bool { return true }
	screensaverIsMountedFn = func(_ string) bool { return false }
	screensaverBindMountFn = func(_, _ string) error {
		bindCalls++
		return nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	t.Cleanup(app.triggerShutdown)
	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.SystemScreensaver = &SystemScreensaverConfig{Enabled: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	shelfStamp := time.Now().Add(-2 * time.Second)
	app.statusCacheMu.Lock()
	app.statusCache.shelfAt = shelfStamp
	app.statusCache.wpAt = shelfStamp
	app.statusCacheMu.Unlock()

	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	var jpgBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 100, 140))
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	res := postMultipartFile(t, ts.URL+"/api/wallpapers?batch=1", "batch1.jpg", jpgBuf.Bytes())
	if res["ok"] != true {
		t.Fatalf("expected batch upload ok, got %+v", res)
	}
	if bindCalls != 0 {
		t.Fatalf("expected batch=1 upload to skip screensaver sync, got bindCalls=%d", bindCalls)
	}

	app.statusCacheMu.Lock()
	gotShelfAt := app.statusCache.shelfAt
	gotWpAt := app.statusCache.wpAt
	app.statusCacheMu.Unlock()
	if !gotShelfAt.Equal(shelfStamp) {
		t.Fatalf("expected shelfAt preserved on wallpaper upload, got %v want %v", gotShelfAt, shelfStamp)
	}
	if !gotWpAt.IsZero() {
		t.Fatalf("expected wpAt invalidated on wallpaper upload, got %v", gotWpAt)
	}

	fileResp, err := http.Get(ts.URL + "/api/wallpapers/file?name=batch1.jpg&v=1")
	if err != nil {
		t.Fatal(err)
	}
	fileResp.Body.Close()
	if cc := fileResp.Header.Get("Cache-Control"); cc != "private, max-age=86400" {
		t.Fatalf("expected Cache-Control private, max-age=86400, got %q", cc)
	}
}

func TestSystemScreensaverIncrementalImageCache(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(t.TempDir(), "blanket-screensaver")
	workRoot := filepath.Join(t.TempDir(), "work-ss")
	for _, name := range []string{"bg_ss00.png", "bg_ss01.png", "bg_ss02.png"} {
		writeTestPNG(t, filepath.Join(targetDir, name), 1072, 1448)
	}
	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	writeTestJPEG(t, filepath.Join(wpDir, "a.jpg"), 800, 1000)
	writeTestPNG(t, filepath.Join(wpDir, "b.png"), 800, 1000)
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: true}); err != nil {
		t.Fatal(err)
	}

	prevTarget := screensaverTargetDir
	prevWork := screensaverWorkRoot
	prevSup := screensaverSupportedFn
	prevMounted := screensaverIsMountedFn
	prevBind := screensaverBindMountFn
	prevSize := screensaverScreenSizeFn
	t.Cleanup(func() {
		screensaverTargetDir = prevTarget
		screensaverWorkRoot = prevWork
		screensaverSupportedFn = prevSup
		screensaverIsMountedFn = prevMounted
		screensaverBindMountFn = prevBind
		screensaverScreenSizeFn = prevSize
	})

	mounted := false
	screensaverTargetDir = targetDir
	screensaverWorkRoot = workRoot
	screensaverSupportedFn = func() bool { return true }
	screensaverScreenSizeFn = func() (int, int) { return 1072, 1448 }
	screensaverIsMountedFn = func(_ string) bool { return mounted }
	screensaverBindMountFn = func(_, _ string) error {
		mounted = true
		return nil
	}

	app := NewApp(root, 0, "manual", "KT6", time.Minute)
	t.Cleanup(app.triggerShutdown)
	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.SystemScreensaver = &SystemScreensaverConfig{Enabled: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.syncSystemScreensaverMount(); err != nil {
		t.Fatalf("first sync failed: %v", err)
	}

	imgsDir := filepath.Join(workRoot, "imgs")
	firstModTimes := make(map[string]time.Time)
	entries1, err := os.ReadDir(imgsDir)
	if err != nil || len(entries1) != 2 {
		t.Fatalf("expected 2 cached images, got %d err=%v", len(entries1), err)
	}
	for _, ent := range entries1 {
		info, err := ent.Info()
		if err != nil {
			t.Fatal(err)
		}
		firstModTimes[ent.Name()] = info.ModTime()
	}

	time.Sleep(20 * time.Millisecond)
	writeTestPNG(t, filepath.Join(wpDir, "c.png"), 800, 1000)
	if err := app.syncSystemScreensaverMount(); err != nil {
		t.Fatalf("second sync failed: %v", err)
	}

	entries2, err := os.ReadDir(imgsDir)
	if err != nil || len(entries2) != 3 {
		t.Fatalf("expected 3 cached images after adding c.png, got %d err=%v", len(entries2), err)
	}
	reused := 0
	for _, ent := range entries2 {
		if prevMod, ok := firstModTimes[ent.Name()]; ok {
			info, err := ent.Info()
			if err != nil {
				t.Fatal(err)
			}
			if !info.ModTime().Equal(prevMod) {
				t.Fatalf("expected cached image %s reused without re-render", ent.Name())
			}
			reused++
		}
	}
	if reused != 2 {
		t.Fatalf("expected 2 cached images reused, got %d", reused)
	}
}
