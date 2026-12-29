package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type legadoControlError struct {
	Status int
	Msg    string
}

func (e *legadoControlError) Error() string {
	return e.Msg
}

func writeLegadoControlError(w http.ResponseWriter, err error) {
	var ctrlErr *legadoControlError
	if errors.As(err, &ctrlErr) && ctrlErr.Status > 0 {
		writeJSONError(w, ctrlErr.Status, ctrlErr.Msg)
		return
	}
	writeJSONError(w, http.StatusInternalServerError, err.Error())
}

func (a *App) handleLegadoStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.legadoCtrlMu.Lock()
	defer a.legadoCtrlMu.Unlock()

	msg, err := startLegadoFn(a.root)
	if err != nil {
		writeLegadoControlError(w, err)
		return
	}
	a.invalidateStatusCache()
	a.notifySyncLifecycle()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"legadoRunning": true,
		"message":       msg,
	})
}

func (a *App) handleLegadoStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.legadoCtrlMu.Lock()
	defer a.legadoCtrlMu.Unlock()

	msg, err := stopLegadoFn(a.root)
	if err != nil {
		writeLegadoControlError(w, err)
		return
	}
	_ = a.IngestLocalReadingTime()
	_, _ = a.FlushPendingReadingTime()
	a.invalidateStatusCache()
	a.notifySyncLifecycle()
	a.notifyReceiptWatch()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"legadoRunning": false,
		"message":       msg,
	})
}

type DeviceLightState struct {
	HasFrontlight bool `json:"hasFrontlight"`
	Frontlight    int  `json:"frontlight"`
	MaxFrontlight int  `json:"maxFrontlight"`
	HasWarmth     bool `json:"hasWarmth"`
	Warmth        int  `json:"warmth"`
	MaxWarmth     int  `json:"maxWarmth"`
}

func (a *App) handleDeviceLight(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		light, err := getDeviceLightFn()
		if err != nil {
			writeLegadoControlError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"light": light,
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			Frontlight *int `json:"frontlight"`
			Warmth     *int `json:"warmth"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
			return
		}
		if req.Frontlight == nil && req.Warmth == nil {
			writeJSONError(w, http.StatusBadRequest, "请提供前光亮度或色温参数")
			return
		}
		if req.Frontlight != nil && (*req.Frontlight < 0 || *req.Frontlight > 24) {
			writeJSONError(w, http.StatusBadRequest, "前光亮度须在 0~24 之间")
			return
		}
		if req.Warmth != nil && (*req.Warmth < 0 || *req.Warmth > 24) {
			writeJSONError(w, http.StatusBadRequest, "色温等级须在 0~24 之间")
			return
		}
		a.deviceCtrlMu.Lock()
		light, err := setDeviceLightFn(req.Frontlight, req.Warmth)
		a.deviceCtrlMu.Unlock()
		if err != nil {
			writeLegadoControlError(w, err)
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"light": light,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleDeviceRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()

	if isLegadoRunningFn() {
		writeJSONError(w, http.StatusConflict, "开源阅读运行中，请在阅读器内刷新画面或退出后再全刷")
		return
	}
	if err := refreshScreenFn(); err != nil {
		writeLegadoControlError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "已触发屏幕全刷",
	})
}

func (a *App) handleDeviceLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()

	msg, err := lockKindleFn()
	if err != nil {
		writeLegadoControlError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": msg,
	})
}

func (a *App) handleDeviceTurnPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var req TurnPageRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
		return
	}
	dir, xRatio, yRatio, err := normalizeTurnPageRatios(req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if a.isDeviceSleeping() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":       false,
			"sleeping": true,
			"error":    "Kindle 当前处于休眠状态，已忽略翻页",
		})
		return
	}

	a.touchActivity()
	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()

	if err := a.remotePage(dir, xRatio, yRatio, req.SwapXY); err != nil {
		writeLegadoControlError(w, err)
		return
	}
	msg := "已翻至下一页"
	if dir == "prev" {
		msg = "已翻至上一页"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"direction": dir,
		"xRatio":    xRatio,
		"yRatio":    yRatio,
		"message":   msg,
	})
}

var supportedFontExts = map[string]bool{
	".ttf": true,
	".otf": true,
	".ttc": true,
}

func isVersionAtLeast(rawVer string, wantMajor, wantMinor, wantPatch int) bool {
	ver := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(rawVer), "v"))
	if ver == "" {
		return false
	}
	if idx := strings.IndexAny(ver, "-+ "); idx >= 0 {
		ver = ver[:idx]
	}
	parts := strings.Split(ver, ".")
	if len(parts) < 2 {
		return false
	}
	parsePart := func(i int) (int, bool) {
		if i >= len(parts) {
			return 0, true
		}
		n, err := strconv.Atoi(parts[i])
		return n, err == nil
	}
	maj, ok0 := parsePart(0)
	min, ok1 := parsePart(1)
	pat, ok2 := parsePart(2)
	if !ok0 || !ok1 || !ok2 {
		return false
	}
	if maj != wantMajor {
		return maj > wantMajor
	}
	if min != wantMinor {
		return min > wantMinor
	}
	return pat >= wantPatch
}

func isLegadoAtLeast(root string, wantMajor, wantMinor, wantPatch int) bool {
	return isVersionAtLeast(ReadLegadoVersion(root), wantMajor, wantMinor, wantPatch)
}

func fontRoleHint(name string) string {
	switch name {
	case "AlibabaPuHuiTi-3-55-Regular.ttf":
		return "菜单优先字体"
	case "LXGWWenKai-Regular.ttf":
		return "正文优先字体"
	default:
		return ""
	}
}

func listAllFonts(root string) []FileEntry {
	sharedDir := filepath.Join(root, "fonts")

	items := listFilesWithExt(sharedDir, supportedFontExts, nil)
	for i := range items {
		items[i].Scope = "shared"
		items[i].Builtin = false
		items[i].RoleHint = fontRoleHint(items[i].Name)
		items[i].Protected = items[i].Name == "LXGWWenKai-Regular.ttf"
		items[i].DisplayName = ReadFontDisplayName(filepath.Join(sharedDir, items[i].Name), items[i].Name, items[i].Size, items[i].ModTime)
	}
	return items
}

func (a *App) handleFonts(w http.ResponseWriter, r *http.Request) {
	sharedDir := filepath.Join(a.root, "fonts")
	switch r.Method {
	case http.MethodGet:
		items := listAllFonts(a.root)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"items":     items,
			"sharedDir": "/mnt/us/fonts",
		})
	case http.MethodPost:
		a.touchActivity()
		if err := os.MkdirAll(sharedDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		tmp := filepath.Join(sharedDir, fmt.Sprintf(".font-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmp)
		if err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safe := sanitizeUploadFilename(origName)
		ext := strings.ToLower(filepath.Ext(safe))
		if safe == "" || !supportedFontExts[ext] {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, "字体仅支持 TTF / OTF / TTC 格式")
			return
		}
		if err := os.Rename(tmp, filepath.Join(sharedDir, safe)); err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"fileName": safe,
			"size":     written,
			"scope":    "shared",
		})
	case http.MethodDelete:
		a.touchActivity()
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		if name == "" {
			writeJSONError(w, http.StatusNotFound, "字体文件不存在")
			return
		}
		targetPath := filepath.Join(sharedDir, name)
		if !fileExists(targetPath) {
			writeJSONError(w, http.StatusNotFound, "字体文件不存在")
			return
		}
		force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
		if name == "LXGWWenKai-Regular.ttf" && isLegadoAtLeast(a.root, 0, 4, 0) && !force {
			writeJSONError(w, http.StatusConflict, "LXGWWenKai-Regular.ttf 是开源阅读 0.4.0 启动必需的默认正文字体，删除将导致无法启动；如确认删除请勾选强制删除")
			return
		}
		if err := os.Remove(targetPath); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "scope": "shared"})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleFontFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	ext := strings.ToLower(filepath.Ext(name))
	if name == "" || !supportedFontExts[ext] {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(a.root, "fonts", name)
	if !fileExists(p) {
		http.NotFound(w, r)
		return
	}
	switch ext {
	case ".otf":
		w.Header().Set("Content-Type", "font/otf")
	case ".ttc":
		w.Header().Set("Content-Type", "font/collection")
	default:
		w.Header().Set("Content-Type", "font/ttf")
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, p)
}

func countCustomFonts(root string) int {
	return len(listFilesWithExt(filepath.Join(root, "fonts"), supportedFontExts, nil))
}
