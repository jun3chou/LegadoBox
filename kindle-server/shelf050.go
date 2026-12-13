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

func resolveLegadoWebDavConfigPath(root string) (string, error) {
	p := legadoWebDavConfigPath(root)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("请先在「管理 → 设置 → WebDAV」中配置连接信息")
		}
		return "", fmt.Errorf("读取 WebDAV 配置失败: %w", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil || cfg == nil {
		return "", errors.New("WebDAV 配置无效，请重新保存")
	}
	u, _ := cfg["url"].(string)
	if strings.TrimSpace(u) == "" {
		return "", errors.New("请先在「管理 → 设置 → WebDAV」中配置连接信息")
	}
	return p, nil
}

func (a *App) handleShelfSetRefreshSkip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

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
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再调整整架刷新设置",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	refs, err := resolveWorkerBookRefs(r.Context(), a.root, []string{id})
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if len(refs) == 0 {
		writeJSONError(w, http.StatusNotFound, "未找到对应书籍")
		return
	}

	if _, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":      "set_shelf_refresh",
		"id":      id,
		"binding": refs[0]["binding"],
		"skip":    req.Skip,
	}, 15*time.Second); err != nil {
		writeWorkerOpError(w, err)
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
	a.touchActivity()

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
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再导出缓存书籍",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	refs, err := resolveWorkerBookRefs(r.Context(), a.root, []string{id})
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if len(refs) == 0 {
		writeJSONError(w, http.StatusNotFound, "未找到对应书籍")
		return
	}

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox")
	exportsDir := filepath.Join(inboxDir, "exports")
	if err := os.MkdirAll(exportsDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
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
	_ = json.Unmarshal(rawRes, &parsed)
	rawName := firstNonEmptyStr(parsed, "file", "path", "fileName", "filename")
	safeName := sanitizeUploadFilename(filepath.Base(rawName))
	if safeName == "" {
		writeJSONError(w, http.StatusBadGateway, "导出成功但未返回有效文件名")
		return
	}

	dstPath := filepath.Join(exportsDir, safeName)
	info, statErr := os.Stat(dstPath)
	if statErr != nil || info.IsDir() {
		// Fallback: check directly under inbox if worker placed it there.
		altPath := filepath.Join(inboxDir, safeName)
		if altInfo, altErr := os.Stat(altPath); altErr == nil && !altInfo.IsDir() {
			if moveErr := os.Rename(altPath, dstPath); moveErr == nil {
				info = altInfo
				statErr = nil
			}
		}
	}
	if statErr != nil || info.IsDir() {
		writeJSONError(w, http.StatusNotFound, "未找到导出的缓存文件")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"fileName": safeName,
		"size":     info.Size(),
		"result":   parsed,
	})
}

func (a *App) handleShelfExportCachedDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	rawFile := strings.TrimSpace(r.URL.Query().Get("file"))
	safeName := sanitizeUploadFilename(rawFile)
	ext := strings.ToLower(filepath.Ext(safeName))
	if safeName == "" || safeName != rawFile || (ext != ".txt" && ext != ".epub") {
		writeJSONError(w, http.StatusBadRequest, "不支持下载该导出文件")
		return
	}

	p := filepath.Join(a.root, "kindle-legado", "inbox", "exports", safeName)
	if !fileExists(p) {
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
	a.touchActivity()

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
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再上传到手机书库",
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

	refs, err := resolveWorkerBookRefs(r.Context(), a.root, []string{id})
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if len(refs) == 0 {
		writeJSONError(w, http.StatusNotFound, "未找到对应书籍")
		return
	}

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":      "upload_android_book",
		"config":  cfgPath,
		"id":      id,
		"binding": refs[0]["binding"],
	}, 120*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed map[string]any
	_ = json.Unmarshal(rawRes, &parsed)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": parsed,
	})
}
