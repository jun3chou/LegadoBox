package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type WallpaperSettings struct {
	Mode   int    `json:"mode"`
	Rotate bool   `json:"rotate"`
	Name   string `json:"name"`
}

func (a *App) handleWallpapers(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	wpExts := map[string]bool{".png": true, ".jpg": true, ".jpeg": true}
	switch r.Method {
	case http.MethodGet:
		items := listUserWallpapers(a.root)
		cfg := readWallpaperSettings(a.root)
		activeName := ""
		if cfg.Mode == 2 {
			activeName = cfg.Name
		}
		if activeName != "" {
			for i := range items {
				if strings.EqualFold(items[i].Name, activeName) {
					items[i].Active = true
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                true,
			"activeName":        activeName,
			"settings":          cfg,
			"receiptAuto":       a.getReceiptAutoStatus(),
			"calendarAuto":      a.getCalendarAutoStatus(),
			"systemScreensaver": a.getSystemScreensaverStatus(),
			"items":             items,
		})
	case http.MethodPost:
		a.touchActivity()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		tmp := filepath.Join(dir, fmt.Sprintf(".wp-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmp)
		if err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safe := sanitizeUploadFilename(origName)
		ext := strings.ToLower(filepath.Ext(safe))
		if safe == "" || (ext != ".png" && ext != ".jpg" && ext != ".jpeg") {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, "自定义壁纸仅支持 PNG / JPG / JPEG 格式")
			return
		}
		if err := os.Rename(tmp, filepath.Join(dir, safe)); err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateWallpaperStatusCache()
		if r.URL.Query().Get("batch") != "1" {
			a.scheduleSystemScreensaverSync(1500 * time.Millisecond)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fileName": safe, "size": written})
	case http.MethodPatch:
		a.touchActivity()
		var req struct {
			Mode        *int    `json:"mode"`
			Rotate      *bool   `json:"rotate"`
			Name        *string `json:"name"`
			DisableAuto bool    `json:"disableAuto"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		if req.Mode != nil && (*req.Mode < 0 || *req.Mode > 2) {
			writeJSONError(w, http.StatusBadRequest, "无效的壁纸模式（仅支持 0=系统、1=封面、2=自定义）")
			return
		}
		if req.DisableAuto {
			prevCfg := a.getBoxConfig()
			prevRunMode := ""
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevRunMode == "manual" {
				prevRunMode = "manual"
			} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevRunMode == "manual" {
				prevRunMode = "manual"
			}
			_ = os.Remove(receiptWallpaperPath(a.root))
			a.clearCachedReceiptPNG()
			a.cleanupReceiptRawCache()
			_ = os.Remove(calendarWallpaperPath(a.root))
			_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
				if c.ReceiptAuto != nil {
					c.ReceiptAuto.Enabled = false
					c.ReceiptAuto.PrevRunMode = ""
					c.ReceiptAuto.PrevWallpaper = nil
					c.ReceiptAuto.LastError = ""
				}
				if c.CalendarAuto != nil {
					c.CalendarAuto.Enabled = false
					c.CalendarAuto.PrevRunMode = ""
					c.CalendarAuto.PrevWallpaper = nil
					c.CalendarAuto.LastError = ""
				}
				return nil
			})
			if prevRunMode == "manual" {
				a.setMode("manual")
			}
		}
		cfg := readWallpaperSettings(a.root)
		if req.Mode != nil {
			cfg.Mode = *req.Mode
		}
		if req.Rotate != nil {
			cfg.Rotate = *req.Rotate
		}
		if req.Name != nil {
			rawName := strings.TrimSpace(*req.Name)
			if rawName == "" {
				cfg.Name = ""
			} else {
				safe := sanitizeUploadFilename(rawName)
				ext := strings.ToLower(filepath.Ext(safe))
				if safe == "" || !wpExts[ext] || !fileExists(filepath.Join(dir, safe)) {
					writeJSONError(w, http.StatusNotFound, "指定的壁纸文件不存在")
					return
				}
				cfg.Name = safe
			}
		}
		if cfg.Mode == 2 && cfg.Rotate {
			// Ensure hidden dynamic artifacts never participate in rotation scans.
			_ = os.Remove(receiptWallpaperPath(a.root))
			a.clearCachedReceiptPNG()
			_ = os.Remove(calendarWallpaperPath(a.root))
		}
		if cfg.Mode == 2 && !cfg.Rotate {
			if cfg.Name == "" || !fileExists(filepath.Join(dir, cfg.Name)) {
				items := listUserWallpapers(a.root)
				if len(items) > 0 {
					cfg.Name = items[0].Name
				} else {
					cfg.Name = ""
				}
			}
		}
		if err := writeWallpaperSettings(a.root, cfg); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("写入壁纸配置失败: %v", err))
			return
		}
		a.invalidateWallpaperStatusCache()
		a.syncSystemScreensaverBestEffort()
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()
		activeName := ""
		if cfg.Mode == 2 {
			activeName = cfg.Name
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"settings":     cfg,
			"activeName":   activeName,
			"receiptAuto":  a.getReceiptAutoStatus(),
			"calendarAuto": a.getCalendarAutoStatus(),
			"status":       a.snapshotStatus(),
		})
	case http.MethodDelete:
		a.touchActivity()
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		p := filepath.Join(dir, name)
		if name == "" || !fileExists(p) {
			writeJSONError(w, http.StatusNotFound, "壁纸文件不存在")
			return
		}
		if err := os.Remove(p); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if strings.EqualFold(name, receiptWallpaperFileName) {
			a.clearCachedReceiptPNG()
		}
		if fileExists(wallpaperSettingsPath(a.root)) {
			cfg := readWallpaperSettings(a.root)
			if cfg.Name != "" && strings.EqualFold(cfg.Name, name) {
				items := listUserWallpapers(a.root)
				if len(items) > 0 {
					cfg.Name = items[0].Name
				} else {
					cfg.Name = ""
				}
				_ = writeWallpaperSettings(a.root, cfg)
			}
		}
		a.invalidateWallpaperStatusCache()
		a.syncSystemScreensaverBestEffort()
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"name":         name,
			"receiptAuto":  a.getReceiptAutoStatus(),
			"calendarAuto": a.getCalendarAutoStatus(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleWallpaperFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	dir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	p := filepath.Join(dir, name)
	if name == "" {
		http.NotFound(w, r)
		return
	}
	sig := fileStatSig(p)
	if !sig.exists {
		if strings.EqualFold(name, receiptWallpaperFileName) {
			a.clearCachedReceiptPNG()
		}
		http.NotFound(w, r)
		return
	}
	if strings.EqualFold(name, receiptWallpaperFileName) {
		w.Header().Set("Cache-Control", "no-store")
		if pngBytes := a.getCachedReceiptPNG(sig); len(pngBytes) > 0 {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", strconv.Itoa(len(pngBytes)))
			_, _ = w.Write(pngBytes)
			return
		}
	} else if strings.EqualFold(name, calendarWallpaperFileName) {
		w.Header().Set("Cache-Control", "no-store")
	} else if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "private, max-age=86400")
	}
	http.ServeFile(w, r, p)
}

func (a *App) handleWallpaperReceiptAuto(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
			ReceiptAutoStatus
		}{
			OK:                true,
			ReceiptAutoStatus: a.getReceiptAutoStatus(),
		})
	case http.MethodPost:
		a.touchActivity()
		req, err := readReceiptAutoRequest(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !req.HasEnabled {
			prevCfg := a.getBoxConfig()
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && (req.Refresh || req.CycleNote || req.hasOptionPatch()) {
				req.Enabled = true
				req.HasEnabled = true
			} else {
				writeJSONError(w, http.StatusBadRequest, "缺少 enabled 参数")
				return
			}
		}

		if !req.Enabled {
			var restoredMode string
			cfg := a.getBoxConfig()
			prevMode := ""
			var prevWP *WallpaperSettings
			if cfg.ReceiptAuto != nil {
				prevMode = cfg.ReceiptAuto.PrevRunMode
				if cfg.ReceiptAuto.PrevWallpaper != nil {
					cp := *cfg.ReceiptAuto.PrevWallpaper
					prevWP = &cp
				}
			}
			wasReceiptActive := isReceiptWallpaperActive(a.root)
			_ = os.Remove(receiptWallpaperPath(a.root))
			a.clearCachedReceiptPNG()
			a.cleanupReceiptRawCache()
			if wasReceiptActive {
				restoredWP := resolveRestoredWallpaperSettings(a.root, prevWP)
				if wErr := writeWallpaperSettings(a.root, restoredWP); wErr != nil {
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("恢复壁纸配置失败: %v", wErr))
					return
				}
			}
			_, err := a.updateBoxConfig(func(c *BoxConfig) error {
				if c.ReceiptAuto == nil {
					c.ReceiptAuto = &ReceiptAutoConfig{}
				}
				c.ReceiptAuto.Enabled = false
				c.ReceiptAuto.PrevRunMode = ""
				c.ReceiptAuto.PrevWallpaper = nil
				c.ReceiptAuto.LastError = ""
				applyReceiptAutoReqOptions(c.ReceiptAuto, req)
				return nil
			})
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
				return
			}
			if prevMode == "manual" {
				a.setMode("manual")
				restoredMode = "manual"
			} else {
				a.mu.Lock()
				restoredMode = a.mode
				a.mu.Unlock()
			}
			a.invalidateStatusCache()
			a.syncSystemScreensaverBestEffort()
			a.notifyReceiptWatch()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"restoredMode": restoredMode,
				"settings":     readWallpaperSettings(a.root),
				"receiptAuto":  a.getReceiptAutoStatus(),
				"calendarAuto": a.getCalendarAutoStatus(),
				"status":       a.snapshotStatus(),
			})
			return
		}

		// Enabling or updating automatic receipt wallpaper updates.
		prevCfg := cloneBoxConfig(a.getBoxConfig())
		targetStyle := receiptStyleCurrentBook
		if prevCfg.ReceiptAuto != nil {
			targetStyle = normalizeReceiptStyle(prevCfg.ReceiptAuto.Style)
		}
		if req.Style != nil {
			targetStyle = normalizeReceiptStyle(*req.Style)
		}

		tmplW, tmplH := 0, 0
		if len(req.TemplateData) > 0 {
			w0, h0, err := validateAndSaveReceiptTemplate(a.root, req.TemplateData)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			tmplW, tmplH = w0, h0
		} else if targetStyle == receiptStyleCurrentBook {
			tmplPath := receiptTemplatePath(a.root)
			if !fileExists(tmplPath) {
				writeJSONError(w, http.StatusBadRequest, "请先生成并上传小票模板")
				return
			}
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.TemplateWidth > 0 && prevCfg.ReceiptAuto.TemplateHeight > 0 {
				tmplW = prevCfg.ReceiptAuto.TemplateWidth
				tmplH = prevCfg.ReceiptAuto.TemplateHeight
			} else if w0, h0, decErr := readImageFileDimensions(tmplPath); decErr == nil {
				tmplW, tmplH = w0, h0
			}
		} else {
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.TemplateWidth > 0 && prevCfg.ReceiptAuto.TemplateHeight > 0 {
				tmplW = prevCfg.ReceiptAuto.TemplateWidth
				tmplH = prevCfg.ReceiptAuto.TemplateHeight
			} else if w0, h0, decErr := readImageFileDimensions(receiptTemplatePath(a.root)); decErr == nil {
				tmplW, tmplH = w0, h0
			} else {
				tmplW, tmplH = normalizePortraitSize(detectCalendarScreenSizeFn())
			}
		}

		a.mu.Lock()
		curRunMode := a.mode
		a.mu.Unlock()
		prevRunMode := curRunMode
		if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.ReceiptAuto.PrevRunMode
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.CalendarAuto.PrevRunMode
		}

		curWP := readWallpaperSettings(a.root)
		isDynamicNamed := curWP.Mode == 2 && !curWP.Rotate &&
			(strings.EqualFold(curWP.Name, receiptWallpaperFileName) || strings.EqualFold(curWP.Name, calendarWallpaperFileName))
		var prevWP *WallpaperSettings
		if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		} else if !isDynamicNamed {
			cp := curWP
			prevWP = &cp
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		}

		// Invalidate cached template and base image only when uploading a fresh template.
		a.receiptAutoMu.Lock()
		if len(req.TemplateData) > 0 {
			a.receiptTmplKey = ""
			a.receiptBaseKey = ""
		}
		a.receiptWatchSig = ""
		a.receiptPendingRender = false
		a.receiptAutoMu.Unlock()

		var candidateCfg ReceiptAutoConfig
		if prevCfg.ReceiptAuto != nil {
			candidateCfg = *prevCfg.ReceiptAuto
		}
		if candidateCfg.ShowNote == nil {
			candidateCfg.ShowNote = boolPtr(true)
		}
		candidateCfg.Enabled = true
		candidateCfg.CooldownSec = receiptDefaultCooldown
		candidateCfg.PrevRunMode = prevRunMode
		candidateCfg.PrevWallpaper = prevWP
		if tmplW > 0 && tmplH > 0 {
			candidateCfg.TemplateWidth = tmplW
			candidateCfg.TemplateHeight = tmplH
		}
		applyReceiptAutoReqOptions(&candidateCfg, req)
		candidateCfg.LastSignature = ""
		candidateCfg.LastError = ""

		forceRender := req.CycleNote || req.Refresh || len(req.TemplateData) > 0
		if err := a.renderReceiptWallpaperWithConfig(time.Now(), forceRender, "manual", &candidateCfg, "daemon"); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		calPath := calendarWallpaperPath(a.root)
		if fileExists(calPath) {
			_ = os.Remove(calPath)
		}
		wpCfg := WallpaperSettings{
			Mode:   2,
			Rotate: false,
			Name:   receiptWallpaperFileName,
		}
		if curWP != wpCfg {
			if err := writeWallpaperSettings(a.root, wpCfg); err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("应用壁纸配置失败: %v", err))
				return
			}
			a.invalidateWallpaperStatusCache()
			a.scheduleSystemScreensaverSync(400 * time.Millisecond)
			watchSig := a.receiptInputWatchSig(time.Now())
			a.receiptAutoMu.Lock()
			a.receiptWatchSig = watchSig
			a.receiptAutoMu.Unlock()
		}

		if curRunMode != "daemon" {
			a.setModeInMemory("daemon")
		}
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()

		resp := map[string]any{
			"ok":           true,
			"receiptAuto":  a.getReceiptAutoStatus(),
			"calendarAuto": a.getCalendarAutoStatus(),
			"settings":     wpCfg,
			"status":       a.snapshotRunModeStatus(),
		}
		if r.URL.Query().Get("inlinePreview") == "1" || r.Header.Get("X-Include-Preview") == "1" {
			if pngBytes := a.getCachedReceiptPNG(fileStatSig(receiptWallpaperPath(a.root))); len(pngBytes) > 0 {
				resp["previewDataUrl"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
			}
		}
		writeJSON(w, http.StatusOK, resp)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleWallpaperCalendarAuto(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
			CalendarAutoStatus
		}{
			OK:                 true,
			CalendarAutoStatus: a.getCalendarAutoStatus(),
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			Enabled *bool `json:"enabled"`
			Refresh bool  `json:"refresh"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		if req.Enabled == nil {
			if req.Refresh {
				if err := a.renderCalendarWallpaperNow(time.Now(), true, "manual"); err != nil {
					writeJSONError(w, http.StatusInternalServerError, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":           true,
					"calendarAuto": a.getCalendarAutoStatus(),
					"receiptAuto":  a.getReceiptAutoStatus(),
					"settings":     readWallpaperSettings(a.root),
					"status":       a.snapshotStatus(),
				})
				return
			}
			writeJSONError(w, http.StatusBadRequest, "缺少 enabled 参数")
			return
		}

		if !*req.Enabled {
			var restoredMode string
			cfg := a.getBoxConfig()
			prevMode := ""
			var prevWP *WallpaperSettings
			if cfg.CalendarAuto != nil {
				prevMode = cfg.CalendarAuto.PrevRunMode
				if cfg.CalendarAuto.PrevWallpaper != nil {
					cp := *cfg.CalendarAuto.PrevWallpaper
					prevWP = &cp
				}
			}
			wasActive := isCalendarWallpaperActive(a.root)
			_ = os.Remove(calendarWallpaperPath(a.root))
			if wasActive {
				restoredWP := resolveRestoredWallpaperSettings(a.root, prevWP)
				if wErr := writeWallpaperSettings(a.root, restoredWP); wErr != nil {
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("恢复壁纸配置失败: %v", wErr))
					return
				}
			}
			_, err := a.updateBoxConfig(func(c *BoxConfig) error {
				if c.CalendarAuto == nil {
					c.CalendarAuto = &CalendarAutoConfig{}
				}
				c.CalendarAuto.Enabled = false
				c.CalendarAuto.PrevRunMode = ""
				c.CalendarAuto.PrevWallpaper = nil
				c.CalendarAuto.LastError = ""
				return nil
			})
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
				return
			}
			if prevMode == "manual" {
				a.setMode("manual")
				restoredMode = "manual"
			} else {
				a.mu.Lock()
				restoredMode = a.mode
				a.mu.Unlock()
			}
			a.invalidateStatusCache()
			a.syncSystemScreensaverBestEffort()
			a.notifyCalendarWatch()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"restoredMode": restoredMode,
				"settings":     readWallpaperSettings(a.root),
				"calendarAuto": a.getCalendarAutoStatus(),
				"receiptAuto":  a.getReceiptAutoStatus(),
				"status":       a.snapshotStatus(),
			})
			return
		}

		// Enabling daily OWSPACE-style calendar updates.
		prevCfg := a.getBoxConfig()
		a.mu.Lock()
		curRunMode := a.mode
		a.mu.Unlock()
		prevRunMode := curRunMode
		if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.CalendarAuto.PrevRunMode
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.ReceiptAuto.PrevRunMode
		}

		curWP := readWallpaperSettings(a.root)
		isDynamicNamed := curWP.Mode == 2 && !curWP.Rotate &&
			(strings.EqualFold(curWP.Name, receiptWallpaperFileName) || strings.EqualFold(curWP.Name, calendarWallpaperFileName))
		var prevWP *WallpaperSettings
		if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		} else if !isDynamicNamed {
			cp := curWP
			prevWP = &cp
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		}

		_, err := a.updateBoxConfig(func(c *BoxConfig) error {
			var existing CalendarAutoConfig
			if c.CalendarAuto != nil {
				existing = *c.CalendarAuto
			}
			existing.Enabled = true
			existing.PrevRunMode = prevRunMode
			existing.PrevWallpaper = prevWP
			existing.LastError = ""
			c.CalendarAuto = &existing
			if c.ReceiptAuto != nil {
				c.ReceiptAuto.Enabled = false
				c.ReceiptAuto.PrevRunMode = ""
				c.ReceiptAuto.PrevWallpaper = nil
				c.ReceiptAuto.LastError = ""
			}
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
			return
		}

		if err := a.renderCalendarWallpaperNow(time.Now(), true, "manual"); err != nil {
			_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
				if prevCfg.CalendarAuto != nil {
					cp := *prevCfg.CalendarAuto
					if prevCfg.CalendarAuto.PrevWallpaper != nil {
						wp := *prevCfg.CalendarAuto.PrevWallpaper
						cp.PrevWallpaper = &wp
					}
					c.CalendarAuto = &cp
				} else {
					c.CalendarAuto = nil
				}
				if prevCfg.ReceiptAuto != nil {
					cp := *prevCfg.ReceiptAuto
					if prevCfg.ReceiptAuto.ShowNote != nil {
						v := *prevCfg.ReceiptAuto.ShowNote
						cp.ShowNote = &v
					}
					if prevCfg.ReceiptAuto.PrevWallpaper != nil {
						wp := *prevCfg.ReceiptAuto.PrevWallpaper
						cp.PrevWallpaper = &wp
					}
					c.ReceiptAuto = &cp
				} else {
					c.ReceiptAuto = nil
				}
				return nil
			})
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		_ = os.Remove(receiptWallpaperPath(a.root))
		a.clearCachedReceiptPNG()
		a.cleanupReceiptRawCache()
		wpCfg := WallpaperSettings{
			Mode:   2,
			Rotate: false,
			Name:   calendarWallpaperFileName,
		}
		if err := writeWallpaperSettings(a.root, wpCfg); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("应用壁纸配置失败: %v", err))
			return
		}

		a.setMode("daemon")
		a.invalidateStatusCache()
		a.syncSystemScreensaverBestEffort()
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"calendarAuto": a.getCalendarAutoStatus(),
			"receiptAuto":  a.getReceiptAutoStatus(),
			"settings":     readWallpaperSettings(a.root),
			"status":       a.snapshotStatus(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func wallpaperSettingsPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "sleep-wallpaper")
}

func readWallpaperSettings(root string) WallpaperSettings {
	b, err := os.ReadFile(wallpaperSettingsPath(root))
	if err != nil {
		return WallpaperSettings{}
	}
	raw := strings.ReplaceAll(string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})), "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	start := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) != "" {
			start = i
			break
		}
	}
	if start < 0 {
		return WallpaperSettings{}
	}
	line0 := strings.TrimSpace(lines[start])
	line1 := ""
	if start+1 < len(lines) {
		line1 = sanitizeUploadFilename(lines[start+1])
	}
	low0 := strings.ToLower(line0)

	if strings.HasPrefix(low0, "v2 ") {
		fields := strings.Fields(line0)
		cfg := WallpaperSettings{Name: line1}
		if len(fields) >= 2 {
			if m, err := strconv.Atoi(fields[1]); err == nil && m >= 0 && m <= 2 {
				cfg.Mode = m
			}
		}
		if len(fields) >= 3 {
			if r, err := strconv.Atoi(fields[2]); err == nil && r != 0 {
				cfg.Rotate = true
			}
		}
		return cfg
	}
	if strings.HasPrefix(low0, "v1 ") {
		fields := strings.Fields(line0)
		cfg := WallpaperSettings{Name: line1}
		if len(fields) >= 2 {
			if m, err := strconv.Atoi(fields[1]); err == nil && m >= 0 && m <= 2 {
				cfg.Mode = m
			}
		}
		if len(fields) >= 4 && (fields[2] != "0" || fields[3] != "0") {
			cfg.Rotate = true
		}
		return cfg
	}
	if line0 == "2" {
		return WallpaperSettings{Mode: 2, Rotate: false, Name: line1}
	}
	if low0 == "cover" {
		return WallpaperSettings{Mode: 1, Rotate: false, Name: line1}
	}
	if strings.HasPrefix(low0, "system") || low0 == "default" || low0 == "none" {
		return WallpaperSettings{Mode: 0, Rotate: false, Name: line1}
	}
	val := line0
	if strings.HasPrefix(low0, "custom:") {
		val = strings.TrimSpace(val[len("custom:"):])
		return WallpaperSettings{Mode: 2, Rotate: false, Name: sanitizeUploadFilename(val)}
	}
	safe := sanitizeUploadFilename(val)
	ext := strings.ToLower(filepath.Ext(safe))
	if safe != "" && (ext == ".png" || ext == ".jpg" || ext == ".jpeg") {
		return WallpaperSettings{Mode: 2, Rotate: false, Name: safe}
	}
	return WallpaperSettings{}
}

func writeWallpaperSettings(root string, cfg WallpaperSettings) error {
	p := wallpaperSettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if cfg.Mode < 0 || cfg.Mode > 2 {
		cfg.Mode = 0
	}
	rot := 0
	if cfg.Rotate {
		rot = 1
	}
	name := sanitizeUploadFilename(cfg.Name)
	content := fmt.Sprintf("v2 %d %d\n%s\n", cfg.Mode, rot, name)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func readActiveWallpaperName(root string) string {
	cfg := readWallpaperSettings(root)
	if cfg.Mode == 2 {
		return cfg.Name
	}
	return ""
}
