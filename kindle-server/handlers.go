package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type StatusResponse struct {
	OK                  bool     `json:"ok"`
	Version             string   `json:"version"`
	DeviceName          string   `json:"deviceName"`
	Port                int      `json:"port"`
	LegadoVersion       string   `json:"legadoVersion"`
	LegadoRunning       bool     `json:"legadoRunning"`
	FreeBytes           uint64   `json:"freeBytes"`
	TotalBytes          uint64   `json:"totalBytes"`
	Mode                string   `json:"mode"`
	IdleTimeoutSec      int64    `json:"idleTimeoutSec"`
	IdleRemainingSec    int64    `json:"idleRemainingSec"`
	Backups             []string `json:"backups"`
	SourcesCount        int      `json:"sourcesCount"`
	ShelfCount          int      `json:"shelfCount"`
	InboxBooksCount     int      `json:"inboxBooksCount"`
	LegadoBooksCount    int      `json:"legadoBooksCount"`
	DocumentsBooksCount int      `json:"documentsBooksCount"`
	WallpapersCount     int      `json:"wallpapersCount"`
	CustomFontsCount    int      `json:"customFontsCount"`
	SystemTelemetry
}

type FileEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
	Builtin bool   `json:"builtin,omitempty"`
}

type SourceSummary struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Group   string `json:"group"`
	Enabled bool   `json:"enabled"`
}

var builtinFontNames = map[string]bool{
	"LXGWWenKai-Regular.ttf": true,
	"NotoEmoji.ttf":          true,
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleIndex)
	mux.HandleFunc("/manifest.json", a.handleManifest)
	mux.HandleFunc("/icon.svg", a.handleIconSVG)
	mux.HandleFunc("/api/status", a.handleStatus)
	mux.HandleFunc("/api/qr.png", a.handleQRPng)
	mux.HandleFunc("/api/show-qr", a.handleShowQR)
	mux.HandleFunc("/api/mode", a.handleMode)
	mux.HandleFunc("/api/books", a.handleBooks)
	mux.HandleFunc("/api/books/import", a.handleBooksImport)
	mux.HandleFunc("/api/books/download", a.handleBookDownload)
	mux.HandleFunc("/api/shelf", a.handleShelf)
	mux.HandleFunc("/api/shelf/cover", a.handleShelfCover)
	mux.HandleFunc("/api/shelf/download", a.handleShelfDownload)
	mux.HandleFunc("/api/sources", a.handleSources)
	mux.HandleFunc("/api/update", a.handleUpdate)
	mux.HandleFunc("/api/rollback", a.handleRollback)
	mux.HandleFunc("/api/backup-data", a.handleBackupData)
	mux.HandleFunc("/api/wallpapers", a.handleWallpapers)
	mux.HandleFunc("/api/wallpapers/file", a.handleWallpaperFile)
	mux.HandleFunc("/api/fonts", a.handleFonts)
	mux.HandleFunc("/api/shutdown", a.handleShutdown)
	return mux
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	a.touchActivity()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(webIndexHTML)
}

func (a *App) handleManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	_, _ = w.Write([]byte(`{
  "name": "LegadoBox",
  "short_name": "LegadoBox",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#ffffff",
  "theme_color": "#ffffff",
  "icons": [
    {
      "src": "/icon.svg",
      "sizes": "any",
      "type": "image/svg+xml",
      "purpose": "any maskable"
    }
  ]
}`))
}

func (a *App) handleIconSVG(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="28" fill="#111827"/><rect x="34" y="22" width="60" height="84" rx="8" fill="none" stroke="#ffffff" stroke-width="6"/><rect x="44" y="34" width="40" height="52" rx="3" fill="none" stroke="#ffffff" stroke-width="4"/><path d="M64 46v24m-9-11 9 11 9-11" fill="none" stroke="#ffffff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="64" cy="96" r="3" fill="#ffffff"/></svg>`))
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	if r.URL.Query().Get("passive") != "1" {
		a.touchActivity()
	}
	writeJSON(w, http.StatusOK, a.snapshotStatus())
}

func (a *App) handleQRPng(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	ip := platformWlanIP()
	if ip == "" {
		ip = strings.Split(r.Host, ":")[0]
	}
	urlStr := fmt.Sprintf("http://%s:%d", ip, a.port)
	altStr := fmt.Sprintf("http://legado.local:%d", a.port)
	pngBytes, err := RenderQRCardPNG(urlStr, altStr)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pngBytes)
}

func (a *App) handleShowQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	ip := platformWlanIP()
	if ip == "" {
		ip = strings.Split(r.Host, ":")[0]
	}
	urlStr := fmt.Sprintf("http://%s:%d", ip, a.port)
	altStr := fmt.Sprintf("http://legado.local:%d", a.port)
	pngBytes, err := RenderQRCardPNG(urlStr, altStr)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	qrPath := "/tmp/legado-box-qr.png"
	if err := os.WriteFile(qrPath, pngBytes, 0o644); err == nil {
		platformShowQR(qrPath, urlStr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "url": urlStr})
}

func (a *App) handleMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	mode := r.URL.Query().Get("mode")
	if mode != "manual" && mode != "daemon" {
		writeJSONError(w, http.StatusBadRequest, "无效的 mode 参数")
		return
	}
	a.setMode(mode)
	writeJSON(w, http.StatusOK, a.snapshotStatus())
}

func (a *App) booksDirForTarget(target string) (string, error) {
	switch target {
	case "", "legado":
		return filepath.Join(a.root, "kindle-legado", "inbox", "books"), nil
	case "documents":
		return filepath.Join(a.root, "documents"), nil
	default:
		return "", errors.New("无效的 target 参数，仅支持 legado 或 documents")
	}
}

func (a *App) handleBooks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		dir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		items := listBooksInDir(dir, target == "documents")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"target": target,
			"items":  items,
		})
	case http.MethodPost:
		a.touchActivity()
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		destDir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建目标目录失败: %v", err))
			return
		}
		tmpPath := filepath.Join(destDir, fmt.Sprintf(".upload-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmpPath)
		if err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safeName := sanitizeUploadFilename(origName)
		if safeName == "" {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, "无法识别上传的文件名")
			return
		}
		dstPath := filepath.Join(destDir, safeName)
		if err := os.Rename(tmpPath, dstPath); err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存文件失败: %v", err))
			return
		}
		resp := map[string]any{
			"ok":       true,
			"target":   target,
			"fileName": safeName,
			"size":     written,
			"path":     filepath.ToSlash(dstPath),
		}
		if target == "legado" && r.URL.Query().Get("autoImport") != "0" {
			imp := a.runAutoImport()
			resp["autoImported"] = imp.AutoImported
			resp["importedCount"] = imp.ImportedCount
			resp["unchangedCount"] = imp.UnchangedCount
			resp["failedCount"] = imp.FailedCount
			if imp.FallbackReason != "" {
				resp["fallbackReason"] = imp.FallbackReason
			}
			if imp.Detail != "" {
				resp["importDetail"] = imp.Detail
			}
		}
		writeJSON(w, http.StatusOK, resp)
	case http.MethodDelete:
		a.touchActivity()
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		dir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		if name == "" || (target == "documents" && strings.HasSuffix(strings.ToLower(name), ".sh")) {
			writeJSONError(w, http.StatusBadRequest, "无效或受保护的文件名")
			return
		}
		p := filepath.Join(dir, name)
		if !fileExists(p) {
			writeJSONError(w, http.StatusNotFound, "文件不存在")
			return
		}
		if err := os.Remove(p); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("删除失败: %v", err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleBookDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	target := r.URL.Query().Get("target")
	if target == "" {
		target = "legado"
	}
	dir, err := a.booksDirForTarget(target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "无效的文件名")
		return
	}
	p := filepath.Join(dir, name)
	if !fileExists(p) {
		writeJSONError(w, http.StatusNotFound, "文件不存在")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeFile(w, r, p)
}

func (a *App) handleBooksImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	imp := a.runAutoImport()
	inboxCount := len(listBooksInDir(filepath.Join(a.root, "kindle-legado", "inbox", "books"), false))
	shelfCount := len(ReadLegadoShelf(a.root))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"autoImported":    imp.AutoImported,
		"importedCount":   imp.ImportedCount,
		"unchangedCount":  imp.UnchangedCount,
		"failedCount":     imp.FailedCount,
		"fallbackReason":  imp.FallbackReason,
		"detail":          imp.Detail,
		"shelfCount":      shelfCount,
		"inboxBooksCount": inboxCount,
	})
}

func (a *App) handleShelf(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	items := ReadLegadoShelf(a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"total": len(items),
		"items": items,
	})
}

func (a *App) handleShelfCover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	name := sanitizeUploadFilename(r.URL.Query().Get("file"))
	if name == "" {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", name)
	if !fileExists(p) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, p)
}

func (a *App) handleShelfDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	p, dlName, ok := findShelfBookDownload(a.root, id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "未找到该书的本地文件")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": dlName}))
	http.ServeFile(w, r, p)
}

func (a *App) handleSources(w http.ResponseWriter, r *http.Request) {
	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("download") == "1" {
			if !fileExists(sourcesPath) {
				writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
				return
			}
			w.Header().Set("Content-Disposition", `attachment; filename="sources.json"`)
			http.ServeFile(w, r, sourcesPath)
			return
		}
		items := listSourceSummaries(sourcesPath)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"total": len(items),
			"items": items,
		})
	case http.MethodPost:
		a.touchActivity()
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = "merge"
		}
		if mode != "merge" && mode != "replace" {
			writeJSONError(w, http.StatusBadRequest, "无效的 mode 参数，仅支持 merge 或 replace")
			return
		}
		rawData, err := readUploadBytes(r, 32<<20)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		incoming, err := parseBookSourcesJSON(rawData)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inboxDir := filepath.Dir(sourcesPath)
		if err := os.MkdirAll(inboxDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建 inbox 目录失败: %v", err))
			return
		}
		var finalList []map[string]any
		added, updated := 0, 0
		if mode == "replace" {
			finalList = incoming
			added = len(incoming)
		} else {
			var existing []map[string]any
			if b, err := os.ReadFile(sourcesPath); err == nil && len(bytes.TrimSpace(b)) > 0 {
				if parsed, err := parseBookSourcesJSON(b); err == nil {
					existing = parsed
				}
			}
			finalList, added, updated = mergeBookSources(existing, incoming)
		}
		if err := writeSourcesAtomic(sourcesPath, finalList); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		info, _ := os.Stat(sourcesPath)
		sz := int64(0)
		if info != nil {
			sz = info.Size()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"mode":    mode,
			"added":   added,
			"updated": updated,
			"total":   len(finalList),
			"size":    sz,
		})
	case http.MethodDelete:
		a.touchActivity()
		b, err := os.ReadFile(sourcesPath)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
			return
		}
		list, err := parseBookSourcesJSON(b)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		targetURL := r.URL.Query().Get("url")
		idxStr := r.URL.Query().Get("index")
		var next []map[string]any
		if targetURL != "" {
			for _, item := range list {
				u, _ := item["bookSourceUrl"].(string)
				if u != targetURL {
					next = append(next, item)
				}
			}
		} else if idxStr != "" {
			idx, convErr := strconv.Atoi(idxStr)
			if convErr != nil || idx < 0 || idx >= len(list) {
				writeJSONError(w, http.StatusBadRequest, "无效的书源索引")
				return
			}
			next = append(next, list[:idx]...)
			next = append(next, list[idx+1:]...)
		} else {
			writeJSONError(w, http.StatusBadRequest, "请提供 url 或 index 参数")
			return
		}
		if len(next) == 0 {
			_ = os.Remove(sourcesPath)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "total": 0})
			return
		}
		if err := writeSourcesAtomic(sourcesPath, next); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "total": len(next)})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "已有更新或回退操作正在执行，请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	tmpZip := filepath.Join(a.root, ".kindle-drop-upload.zip")
	_ = os.Remove(tmpZip)
	_, _, err := streamUploadToFile(r, tmpZip)
	if err != nil {
		_ = os.Remove(tmpZip)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer os.Remove(tmpZip)

	res, err := ApplyLegadoUpdate(a.root, tmpZip)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "正在运行") {
			status = http.StatusConflict
		}
		writeJSONError(w, status, err.Error())
		return
	}
	a.touchActivity()
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "已有更新或回退操作正在执行，请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	backupName := r.URL.Query().Get("backup")
	res, err := RollbackLegado(a.root, backupName)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "正在运行") {
			status = http.StatusConflict
		}
		writeJSONError(w, status, err.Error())
		return
	}
	a.touchActivity()
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleBackupData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	klDir := filepath.Join(a.root, "kindle-legado")
	dataDir := filepath.Join(klDir, "data")
	sourcesFile := filepath.Join(klDir, "inbox", "sources.json")
	if !dirExists(dataDir) && !fileExists(sourcesFile) {
		writeJSONError(w, http.StatusNotFound, "暂无可备份的开源阅读数据")
		return
	}

	fileName := fmt.Sprintf("kindle-legado-data-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))

	zw := zip.NewWriter(w)
	defer zw.Close()

	if dirExists(dataDir) {
		_ = filepath.Walk(dataDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(klDir, path)
			if err != nil {
				return nil
			}
			return addFileToZip(zw, path, filepath.ToSlash(rel), info)
		})
	}
	if fileExists(sourcesFile) {
		if info, err := os.Stat(sourcesFile); err == nil {
			_ = addFileToZip(zw, sourcesFile, "inbox/sources.json", info)
		}
	}
}

func (a *App) handleWallpapers(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"items": listFilesWithExt(dir, map[string]bool{".png": true, ".jpg": true, ".jpeg": true}, nil),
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
			writeJSONError(w, http.StatusBadRequest, "休眠壁纸仅支持 PNG / JPG / JPEG 格式")
			return
		}
		if err := os.Rename(tmp, filepath.Join(dir, safe)); err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fileName": safe, "size": written})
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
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
	if name == "" || !fileExists(p) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, p)
}

func (a *App) handleFonts(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(a.root, "kindle-legado", "fonts")
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"items": listFilesWithExt(dir, map[string]bool{".ttf": true, ".otf": true}, builtinFontNames),
		})
	case http.MethodPost:
		a.touchActivity()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		tmp := filepath.Join(dir, fmt.Sprintf(".font-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmp)
		if err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safe := sanitizeUploadFilename(origName)
		ext := strings.ToLower(filepath.Ext(safe))
		if safe == "" || (ext != ".ttf" && ext != ".otf") {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, "字体仅支持 TTF / OTF 格式")
			return
		}
		if err := os.Rename(tmp, filepath.Join(dir, safe)); err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fileName": safe, "size": written})
	case http.MethodDelete:
		a.touchActivity()
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		if builtinFontNames[name] {
			writeJSONError(w, http.StatusBadRequest, "内置默认字体不可删除")
			return
		}
		p := filepath.Join(dir, name)
		if name == "" || !fileExists(p) {
			writeJSONError(w, http.StatusNotFound, "字体文件不存在")
			return
		}
		if err := os.Remove(p); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "服务即将关闭"})
	go func() {
		time.Sleep(200 * time.Millisecond)
		a.triggerShutdown()
	}()
}

func addFileToZip(zw *zip.Writer, fullPath, relPath string, info os.FileInfo) error {
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = relPath
	hdr.Method = zip.Deflate
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

func listBooksInDir(dir string, filterDocuments bool) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FileEntry{}
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		lower := strings.ToLower(name)
		if filterDocuments && (strings.HasSuffix(lower, ".sh") || strings.HasSuffix(lower, ".tgz") || strings.HasSuffix(lower, ".sdr")) {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func listFilesWithExt(dir string, allowedExt map[string]bool, builtins map[string]bool) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FileEntry{}
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if len(allowedExt) > 0 && !allowedExt[ext] {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
			Builtin: builtins != nil && builtins[name],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return !out[i].Builtin
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func countCustomFonts(root string) int {
	items := listFilesWithExt(filepath.Join(root, "kindle-legado", "fonts"), map[string]bool{".ttf": true, ".otf": true}, builtinFontNames)
	n := 0
	for _, it := range items {
		if !it.Builtin {
			n++
		}
	}
	return n
}

func listSourceSummaries(sourcesPath string) []SourceSummary {
	b, err := os.ReadFile(sourcesPath)
	if err != nil {
		return []SourceSummary{}
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return []SourceSummary{}
	}
	out := make([]SourceSummary, 0, len(list))
	for i, item := range list {
		name, _ := item["bookSourceName"].(string)
		u, _ := item["bookSourceUrl"].(string)
		grp, _ := item["bookSourceGroup"].(string)
		en := true
		if v, ok := item["enabled"].(bool); ok {
			en = v
		}
		out = append(out, SourceSummary{
			Index:   i,
			Name:    strings.TrimSpace(name),
			URL:     strings.TrimSpace(u),
			Group:   strings.TrimSpace(grp),
			Enabled: en,
		})
	}
	return out
}

func writeSourcesAtomic(sourcesPath string, list []map[string]any) error {
	outBytes, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化书源失败: %w", err)
	}
	tmpPath := sourcesPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("写入书源失败: %w", err)
	}
	if err := os.Rename(tmpPath, sourcesPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("替换 sources.json 失败: %w", err)
	}
	return nil
}

func streamUploadToFile(r *http.Request, dstPath string) (string, int64, error) {
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", 0, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", 0, fmt.Errorf("读取上传表单失败: %w", err)
			}
			fn := part.FileName()
			if fn == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			if fn == "" {
				fn = r.Header.Get("X-Filename")
			}
			n, copyErr := copyStreamToFile(part, dstPath)
			_ = part.Close()
			if copyErr != nil {
				return "", 0, copyErr
			}
			return fn, n, nil
		}
		return "", 0, errors.New("未找到上传的文件字段")
	}

	fn := r.Header.Get("X-Filename")
	if fn == "" {
		fn = r.URL.Query().Get("filename")
	}
	n, copyErr := copyStreamToFile(r.Body, dstPath)
	if copyErr != nil {
		return "", 0, copyErr
	}
	return fn, n, nil
}

func copyStreamToFile(src io.Reader, dstPath string) (int64, error) {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败: %w", err)
	}
	n, err := io.Copy(out, src)
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("写入文件失败: %w", err)
	}
	if n == 0 {
		return 0, errors.New("上传的文件为空")
	}
	return n, nil
}

func readUploadBytes(r *http.Request, maxBytes int64) ([]byte, error) {
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return nil, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("读取表单失败: %w", err)
			}
			if part.FileName() == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			data, readErr := io.ReadAll(io.LimitReader(part, maxBytes+1))
			_ = part.Close()
			if readErr != nil {
				return nil, readErr
			}
			if int64(len(data)) > maxBytes {
				return nil, errors.New("书源文件过大（超过 32MB）")
			}
			return data, nil
		}
		return nil, errors.New("未找到上传的书源文件")
	}

	data, readErr := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if readErr != nil {
		return nil, readErr
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("书源文件过大（超过 32MB）")
	}
	return data, nil
}

func parseBookSourcesJSON(raw []byte) ([]map[string]any, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, errors.New("书源文件内容为空")
	}
	var list []map[string]any
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, fmt.Errorf("无效的书源 JSON 数组: %w", err)
		}
	} else if trimmed[0] == '{' {
		var single map[string]any
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return nil, fmt.Errorf("无效的书源 JSON 对象: %w", err)
		}
		list = []map[string]any{single}
	} else {
		return nil, errors.New("书源必须是有效的 Legado 3.0 JSON 对象或数组")
	}

	valid := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if item == nil {
			continue
		}
		u, _ := item["bookSourceUrl"].(string)
		n, _ := item["bookSourceName"].(string)
		if strings.TrimSpace(u) == "" && strings.TrimSpace(n) == "" {
			continue
		}
		valid = append(valid, item)
	}
	if len(valid) == 0 {
		return nil, errors.New("JSON 中未包含有效的 bookSourceUrl 或 bookSourceName 书源条目")
	}
	return valid, nil
}

func mergeBookSources(existing, incoming []map[string]any) ([]map[string]any, int, int) {
	result := make([]map[string]any, 0, len(existing)+len(incoming))
	idxByKey := make(map[string]int, len(existing))
	sourceKey := func(item map[string]any) string {
		if u, ok := item["bookSourceUrl"].(string); ok && strings.TrimSpace(u) != "" {
			return "url:" + strings.TrimSpace(u)
		}
		if n, ok := item["bookSourceName"].(string); ok && strings.TrimSpace(n) != "" {
			return "name:" + strings.TrimSpace(n)
		}
		return ""
	}
	for _, item := range existing {
		pos := len(result)
		result = append(result, item)
		if k := sourceKey(item); k != "" {
			idxByKey[k] = pos
		}
	}
	added, updated := 0, 0
	for _, item := range incoming {
		k := sourceKey(item)
		if k != "" {
			if pos, ok := idxByKey[k]; ok {
				result[pos] = item
				updated++
				continue
			}
			idxByKey[k] = len(result)
		}
		result = append(result, item)
		added++
	}
	return result, added, updated
}

func countSourcesFile(root string) int {
	p := filepath.Join(root, "kindle-legado", "inbox", "sources.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return 0
	}
	return len(list)
}

func sanitizeUploadFilename(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || base == "/" {
		return ""
	}
	clean := strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == 0 {
			return -1
		}
		return r
	}, base)
	return strings.TrimSpace(clean)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": msg,
	})
}
