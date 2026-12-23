package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func removeInboxSources(sourcesPath string, deleted map[string]bool, sources []WorkerSourceItem) error {
	b, err := os.ReadFile(sourcesPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(b)) == 0 || bytes.Equal(bytes.TrimSpace(b), []byte("[]")) {
		return nil
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return err
	}

	// Worker IDs can differ from inbox URLs. Never match by name alone:
	// two sources can share a name, and the UI may infer a URL from it.
	urls := make(map[string]bool)
	retained := make(map[string]bool)
	for _, item := range sources {
		u := strings.TrimSpace(item.URL)
		if deleted[strings.TrimSpace(item.Source)] {
			urls[u] = true
		} else {
			retained[u] = true
		}
	}
	kept := make([]map[string]any, 0, len(list))
	changed := false
	for _, item := range list {
		u, _ := item["bookSourceUrl"].(string)
		u = strings.TrimSpace(u)
		if u != "" && (deleted[u] || (urls[u] && !retained[u])) {
			changed = true
			continue
		}
		kept = append(kept, item)
	}
	if changed {
		return writeSourcesAtomic(sourcesPath, kept)
	}
	return nil
}

func (a *App) handleSourcesBatchDelete(w http.ResponseWriter, r *http.Request, rawSources []string, indices []int) {
	if !isLegadoAtLeast(a.root, 0, 6, 0) {
		writeJSONError(w, http.StatusBadRequest, "当前开源阅读版本不支持删除已入库书源，请升级至 0.6.0+")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再删除书源",
		})
		return
	}

	targetSources := make([]string, 0, len(rawSources))
	seen := make(map[string]bool, len(rawSources))
	for _, s := range rawSources {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		targetSources = append(targetSources, s)
	}

	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	if len(targetSources) == 0 && len(indices) > 0 {
		a.sourcesCacheMu.Lock()
		cached := append([]SourceSummary(nil), a.workerSourcesCache...)
		hasCache := a.workerSourcesLoaded
		a.sourcesCacheMu.Unlock()
		if hasCache {
			for _, idx := range indices {
				if idx >= 0 && idx < len(cached) {
					s := strings.TrimSpace(cached[idx].Source)
					if s == "" {
						s = strings.TrimSpace(cached[idx].URL)
					}
					if s != "" && !seen[s] {
						seen[s] = true
						targetSources = append(targetSources, s)
					}
				}
			}
		}
	}
	if len(targetSources) == 0 {
		writeJSONError(w, http.StatusBadRequest, "未指定要删除的书源")
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	// Resolve opaque IDs before deletion. The display cache may be missing
	// or contain URLs inferred from a non-unique display name.
	var sources []WorkerSourceItem
	for _, id := range targetSources {
		if strings.HasPrefix(id, "https://") || strings.HasPrefix(id, "http://") {
			continue
		}
		if _, err := os.Stat(sourcesPath); errors.Is(err, os.ErrNotExist) {
			break
		}
		raw, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{"op": "sources"}, 15*time.Second)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		sources, err = parseWorkerSourcesList(raw)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		break
	}
	rawRes, wErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":      "delete_sources",
		"sources": targetSources,
	}, 30*time.Second)
	if wErr != nil {
		var opErr *workerOpError
		if errors.As(wErr, &opErr) && opErr.Code == "unsupported_worker_op" {
			writeJSONError(w, http.StatusBadRequest, "当前开源阅读版本不支持删除已入库书源，请升级至 0.6.0+")
			return
		}
		writeWorkerOpError(w, wErr)
		return
	}

	var parsed map[string]any
	_ = json.Unmarshal(rawRes, &parsed)
	affected := len(targetSources)
	failed := 0
	if parsed != nil {
		if n := readIntField(parsed, "removed", "deleted", "affected"); n >= 0 {
			if _, has := parsed["removed"]; has {
				affected = n
			} else if _, has := parsed["deleted"]; has {
				affected = n
			} else if _, has := parsed["affected"]; has {
				affected = n
			}
		}
		if f := readIntField(parsed, "failed"); f > 0 {
			failed = f
		}
	}

	a.clearCachedWorkerSources()
	defer a.invalidateStatusCache()
	if failed > 0 {
		writeJSONError(w, http.StatusConflict, "部分书源删除失败，导入文件尚未清理，请刷新后重试")
		return
	}
	if err := removeInboxSources(sourcesPath, seen, sources); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "已执行书源删除，但清理 inbox/sources.json 失败，再次导入可能恢复旧书源："+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"backing":      "worker",
		"action":       "delete",
		"affected":     affected,
		"failed":       failed,
		"autoImported": true,
		"result":       parsed,
	})
}

func (a *App) handleSourceTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Source string `json:"source"`
		Key    string `json:"key"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	src := strings.TrimSpace(req.Source)
	if src == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书源标识")
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" {
		key = "凡人修仙传"
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	rawRes, wErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":     "test_source",
		"source": src,
		"key":    key,
	}, 45*time.Second)
	if wErr != nil {
		var opErr *workerOpError
		if errors.As(wErr, &opErr) && opErr.Code == "unsupported_worker_op" {
			writeJSONError(w, http.StatusBadRequest, "当前开源阅读版本不支持书源测活，请升级至 0.6.0+")
			return
		}
		writeWorkerOpError(w, wErr)
		return
	}

	var parsed map[string]any
	_ = json.Unmarshal(rawRes, &parsed)
	passed, _ := parsed["passed"].(bool)
	failure := firstNonEmptyStr(parsed, "failure", "error", "message")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"source":  src,
		"key":     key,
		"passed":  passed,
		"failure": failure,
		"result":  parsed,
	})
}

func (a *App) handleShelfCloudDownload(w http.ResponseWriter, r *http.Request) {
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
			"error": "开源阅读运行中，请先退出后再下载云端书籍",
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

	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":        "transfer_webdav_book",
		"config":    cfgPath,
		"progress":  progressDir,
		"id":        id,
		"binding":   refs[0]["binding"],
		"upload":    false,
		"temporary": false,
	}, 180*time.Second)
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
		"id":     id,
		"result": parsed,
		"items":  items,
		"groups": groups,
	})
}

func (a *App) handleAndroidBooksDownloadAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Folder string `json:"folder"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
	}
	folder := strings.TrimSpace(req.Folder)

	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再批量下载云端书库",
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
		"op":              "download_all_cloud_books",
		"config":          cfgPath,
		"folder":          folder,
		"report_progress": false,
	}, 300*time.Second)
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
		"folder": folder,
		"result": parsed,
		"items":  items,
		"groups": groups,
	})
}

func (a *App) handleWebDavManualSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		PublishOriginals bool  `json:"publishOriginals"`
		ShelfData        *bool `json:"shelfData"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
	}

	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再触发云端同步",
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

	var opReq map[string]any
	timeout := 120 * time.Second
	if req.PublishOriginals {
		opReq = map[string]any{
			"op":     "publish_webdav_books",
			"config": cfgPath,
		}
		timeout = 180 * time.Second
	} else {
		// A native sync replaces the peer aggregate. First make sure historical
		// LAN receipts exist as separate phone entries on the same account.
		if err := a.backfillPhoneHistory(r.Context(), ReadRawExternalWebDav(a.root, a.port)); err != nil {
			writeJSONError(w, http.StatusBadGateway, "手机阅读时长未能补齐，已暂停本次同步，请检查 WebDAV 后重试")
			return
		}
		if isLegadoRunningFn() {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": "legado_running", "error": "开源阅读运行中，请先退出后再触发云端同步"})
			return
		}
		// Request the complete manual pass. The worker independently filters groups.
		shelfData := true
		if req.ShelfData != nil {
			shelfData = *req.ShelfData
		}
		opReq = map[string]any{
			"op":         "sync_webdav",
			"config":     cfgPath,
			"progress":   filepath.Join(a.root, "kindle-legado", "data", "progress"),
			"background": false,
			"shelf_data": shelfData,
		}
		if isLegadoAtLeast(a.root, 0, 6, 0) {
			opReq["checkpoint"] = false
		}
	}

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, opReq, timeout)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed map[string]any
	if json.Unmarshal(rawRes, &parsed) != nil || parsed == nil {
		writeJSONError(w, 502, "原生同步结果无法解析")
		return
	}
	a.invalidateStatusCache()
	if !req.PublishOriginals && parsed["status"] == "synced" && ReadLegadoWebDavSyncContent(a.root).Library {
		if err := a.syncShelfEdits(r.Context(), ReadRawExternalWebDav(a.root, a.port)); err != nil {
			writeJSONError(w, 502, "原生同步已执行，书籍信息同步未完成："+err.Error())
			return
		}
	}
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": parsed,
		"items":  items,
		"groups": groups,
	})
}
