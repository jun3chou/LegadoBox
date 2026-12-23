package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"
)

func readLegadoWebDavConfig(root string) (string, map[string]any, error) {
	p := legadoWebDavConfigPath(root)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, errors.New("请先在「设备 → 设置 → WebDAV 同步」中配置连接信息")
		}
		return "", nil, fmt.Errorf("读取 WebDAV 配置失败: %w", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil || cfg == nil {
		return "", nil, errors.New("WebDAV 配置无效，请重新保存")
	}
	u, _ := cfg["url"].(string)
	if strings.TrimSpace(u) == "" {
		return "", nil, errors.New("请先在「设备 → 设置 → WebDAV 同步」中配置连接信息")
	}
	return p, cfg, nil
}

func resolveLegadoWebDavConfigPath(root string) (string, error) {
	p, _, err := readLegadoWebDavConfig(root)
	return p, err
}

// The worker uses androidProgress.directory relative to the sync endpoint.
// Only display the host and book subdirectory, never credentials or URL tokens.
func bookUploadTarget(cfg map[string]any) string {
	raw, _ := cfg["url"].(string)
	name := "WebDAV 同步书库"
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Hostname() != "" {
		switch strings.ToLower(u.Hostname()) {
		case "127.0.0.1", "localhost", "::1":
			name = "Kindle 本机书库"
		default:
			name = u.Host
		}
	}
	ap, _ := cfg["androidProgress"].(map[string]any)
	dir, _ := ap["directory"].(string)
	if dir = strings.TrimSpace(dir); dir == "" {
		dir = "legado"
	}
	return name + " · " + dir + "/books/"
}

func (a *App) handleShelfSetRefreshSkip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		ID   string `json:"id"`
		Skip bool   `json:"skip"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	ctx, err := a.shelfContext(r.Context(), "set_shelf_refresh", id)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if err := a.acquireOpLock(ctx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	refs, err := resolveWorkerBookRefs(ctx, a.root, []string{id})
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if len(refs) == 0 {
		writeJSONError(w, http.StatusNotFound, "未找到对应书籍")
		return
	}

	raw, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op":      "set_shelf_refresh",
		"id":      id,
		"binding": refs[0]["binding"],
		"skip":    req.Skip,
	}, 15*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var result struct {
		Status           string
		SkipShelfRefresh *bool
	}
	if json.Unmarshal(raw, &result) != nil || (result.Status != "" || isLegadoAtLeast(a.root, 0, 7, 1)) && (result.Status != "saved" || result.SkipShelfRefresh == nil || *result.SkipShelfRefresh != req.Skip) {
		writeJSONError(w, 409, "刷新设置未确认，请刷新书架后重试")
		return
	}
	a.invalidateStatusCache()
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"id":               id,
		"skipShelfRefresh": req.Skip,
		"items":            items,
		"groups":           groups,
	})
}

func (a *App) handleShelfExportCached(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		ID     string `json:"id"`
		Format string `json:"format"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	id := strings.TrimSpace(req.ID)
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if id == "" || (format != "txt" && format != "epub") {
		writeJSONError(w, http.StatusBadRequest, "请提供有效的书籍 ID 与导出格式（txt 或 epub）")
		return
	}
	ctx, err := a.shelfContext(r.Context(), "export_cached_book", id)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if err := a.acquireOpLock(ctx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	refs, err := resolveWorkerBookRefs(ctx, a.root, []string{id})
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if len(refs) == 0 {
		writeJSONError(w, http.StatusNotFound, "未找到对应书籍")
		return
	}

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox")
	// 0.7.1 writes beside inbox, earlier workers may write inside it.
	native := isLegadoAtLeast(a.root, 0, 7, 1)
	exportsDir := cacheExportDir(a.root, native)
	if err := os.MkdirAll(exportsDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	rawRes, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op":      "export_cached_book",
		"id":      id,
		"binding": refs[0]["binding"],
		"inbox":   inboxDir,
		"format":  format,
	}, 120*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed map[string]any
	if json.Unmarshal(rawRes, &parsed) != nil || parsed == nil || parsed["ok"] == false {
		writeJSONError(w, 502, "无法确认导出结果")
		return
	}
	status, _ := parsed["status"].(string)
	switch status {
	case "empty":
		writeJSONError(w, 409, "暂无可导出的缓存章节")
		return
	case "changed", "local":
		writeJSONError(w, 409, "书籍已变化或不支持缓存导出，请刷新书架")
		return
	case "exported":
	case "":
		if native {
			writeJSONError(w, 502, "未能确认导出结果")
			return
		}
	default:
		writeJSONError(w, 502, "未能确认导出结果")
		return
	}
	rawName := firstNonEmptyStr(parsed, "file", "path", "fileName", "filename")
	safeName := sanitizeUploadFilename(filepath.Base(rawName))
	if safeName == "" || native && safeName != rawName || !strings.EqualFold(filepath.Ext(safeName), "."+format) {
		writeJSONError(w, 502, "导出文件名无效")
		return
	}
	dstPath := filepath.Join(exportsDir, safeName)
	info, statErr := os.Lstat(dstPath)
	if !native && os.IsNotExist(statErr) {
		altPath := filepath.Join(inboxDir, safeName)
		if original, e := os.Lstat(altPath); e == nil && original.Mode().IsRegular() && os.Rename(altPath, dstPath) == nil {
			info, statErr = os.Lstat(dstPath)
		}
	}
	if statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		writeJSONError(w, 404, "未找到有效的导出文件")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"fileName": safeName,
		"native":   native,
		"size":     info.Size(),
		"result":   parsed,
	})
}

func cacheExportDir(root string, native bool) string {
	if native {
		return filepath.Join(root, "kindle-legado", "exports")
	}
	return filepath.Join(root, "kindle-legado", "inbox", "exports")
}

func (a *App) handleShelfExportCachedDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	rawFile := strings.TrimSpace(r.URL.Query().Get("file"))
	safeName := sanitizeUploadFilename(rawFile)
	ext := strings.ToLower(filepath.Ext(safeName))
	if safeName == "" || safeName != rawFile || (ext != ".txt" && ext != ".epub") {
		writeJSONError(w, http.StatusBadRequest, "不支持下载该导出文件")
		return
	}

	dir := cacheExportDir(a.root, r.URL.Query().Get("native") == "1")
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		writeJSONError(w, 404, "导出目录不存在")
		return
	}
	p := filepath.Join(dir, safeName)
	if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() {
		writeJSONError(w, http.StatusNotFound, "导出文件不存在")
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}

func (a *App) handleAndroidBooksList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}

	cfgPath, err := resolveLegadoWebDavConfigPath(a.root)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	folder := strings.TrimSpace(r.URL.Query().Get("folder"))
	offset := 0
	if rawOff := strings.TrimSpace(r.URL.Query().Get("offset")); rawOff != "" {
		if n, convErr := strconv.Atoi(rawOff); convErr == nil && n >= 0 {
			offset = n
		}
	}
	reqPayload := map[string]any{
		"op":     "list_android_books",
		"config": cfgPath,
		"folder": folder,
		"offset": offset,
	}
	if rawPS := strings.TrimSpace(r.URL.Query().Get("pageSize")); rawPS != "" {
		if ps, convErr := strconv.Atoi(rawPS); convErr == nil && ps > 0 && ps <= 200 {
			reqPayload["page_size"] = ps
		}
	}

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, reqPayload, 30*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed map[string]any
	if err := json.Unmarshal(rawRes, &parsed); err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("解析手机书库列表失败: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": parsed,
	})
}

func (a *App) handleAndroidBooksImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	remotePath := strings.TrimSpace(req.Path)
	if remotePath == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少手机书库文件路径")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再从手机书库下载",
		})
		return
	}
	cfgPath, err := resolveLegadoWebDavConfigPath(a.root)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":     "import_android_book",
		"config": cfgPath,
		"path":   remotePath,
	}, 120*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed map[string]any
	_ = json.Unmarshal(rawRes, &parsed)
	a.invalidateStatusCache()
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": parsed,
		"items":  items,
		"groups": groups,
	})
}

func (a *App) handleAndroidBooksUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	ctx, err := a.shelfContext(r.Context(), "upload_android_book", id)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	cfgPath, cfg, err := readLegadoWebDavConfig(a.root)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.acquireOpLock(ctx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	refs, err := resolveWorkerBookRefs(ctx, a.root, []string{id})
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if len(refs) == 0 {
		writeJSONError(w, http.StatusNotFound, "未找到对应书籍")
		return
	}

	// Resolving the binding may take seconds. A settings change must not
	// redirect a single upload to another library.
	if ctx.Value(shelfRequestKey{}) != nil {
		_, latest, err := readLegadoWebDavConfig(a.root)
		if err != nil || !reflect.DeepEqual(cfg, latest) {
			writeJSONError(w, 409, "书库配置已变化，请确认目标后重试")
			return
		}
	}
	rawRes, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op":      "upload_android_book",
		"config":  cfgPath,
		"id":      id,
		"binding": refs[0]["binding"],
	}, 120*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	// The worker can finish successfully without writing a file. Never retry
	// a name conflict or treat an unfamiliar result as a completed upload.
	var result struct {
		Status string `json:"status"`
		File   string `json:"file,omitempty"`
		OK     *bool  `json:"ok,omitempty"`
	}
	if err := json.Unmarshal(rawRes, &result); err != nil || (result.OK != nil && !*result.OK) {
		result.Status = ""
	}
	target := bookUploadTarget(cfg)
	status := http.StatusConflict
	var message string
	switch result.Status {
	case "uploaded", "already_uploaded":
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": result, "target": target})
		return
	case "name_conflict":
		message = "同名文件内容不同，已保留原文件，未覆盖"
	case "changed":
		message = "书籍信息已变化，请刷新书架后重试"
	case "original_missing":
		status = http.StatusNotFound
		message = "找不到本地原书，请检查书籍文件"
	default:
		status = http.StatusBadGateway
		result.Status = "upload_unconfirmed"
		message = "未能确认上传结果，请检查同步书库"
	}
	writeJSON(w, status, map[string]any{
		"ok": false, "code": result.Status, "error": message, "target": target, "result": result,
	})
}
