package main

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func legadoSourceURLHash12(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return ""
	}
	sum := md5.Sum([]byte(u))
	return hex.EncodeToString(sum[:])[:12]
}

func legadoSourceFileHash12(sourceID string) (string, bool) {
	id := strings.TrimSpace(sourceID)
	if id == "" || strings.ContainsAny(id, "/\\\x00") {
		return "", false
	}
	stem, ok := strings.CutSuffix(id, ".legado.json")
	if !ok {
		return "", false
	}
	sep := strings.LastIndexByte(stem, '-')
	if sep <= 0 {
		return "", false
	}
	hash := stem[sep+1:]
	if len(hash) != 12 {
		return "", false
	}
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return "", false
		}
	}
	return hash, true
}

func readLegadoRuleSourceURL(root, sourceID string) string {
	id := strings.TrimSpace(sourceID)
	if id == "" || id == ".." || strings.ContainsAny(id, "/\\\x00") || !strings.HasSuffix(id, ".legado.json") || filepath.Base(id) != id {
		return ""
	}
	rulePath := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "data", "local", "book_sources", id)
	b, err := os.ReadFile(rulePath)
	if err != nil {
		return ""
	}
	var doc struct {
		URL string `json:"bookSourceUrl"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return ""
	}
	return strings.TrimSpace(doc.URL)
}

func sha256HexString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func loadDeletedLegadoSourceSHA256(root string) map[string]bool {
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	deleted := make(map[string]bool)
	restored := make(map[string]bool)

	if b, err := os.ReadFile(filepath.Join(stateDir, "kindle-source_edits_v1.json")); err == nil {
		var ledger struct {
			Entries map[string]struct {
				Value bool `json:"value"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(b, &ledger); err == nil {
			for k, v := range ledger.Entries {
				if v.Value {
					deleted[k] = true
				} else {
					restored[k] = true
				}
			}
		}
	}

	if b, err := os.ReadFile(filepath.Join(stateDir, "kindle-source-changes.json")); err == nil {
		var changes struct {
			Retired map[string]string `json:"retired"`
		}
		if err := json.Unmarshal(b, &changes); err == nil {
			for k := range changes.Retired {
				if !restored[k] {
					deleted[k] = true
				}
			}
		}
	}

	return deleted
}

func pruneDeletedInboxSources(root string, existing []map[string]any) []map[string]any {
	if len(existing) == 0 {
		return existing
	}
	deleted := loadDeletedLegadoSourceSHA256(root)
	if len(deleted) == 0 {
		return existing
	}
	kept := make([]map[string]any, 0, len(existing))
	for _, item := range existing {
		rawU, _ := item["bookSourceUrl"].(string)
		u := strings.TrimSpace(rawU)
		if u != "" && (deleted[sha256HexString(u)] || (rawU != u && deleted[sha256HexString(rawU)])) {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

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
	deletedHashes := make(map[string]bool)
	retainedHashes := make(map[string]bool)
	for k := range deleted {
		if h, ok := legadoSourceFileHash12(k); ok {
			deletedHashes[h] = true
		}
	}
	for _, item := range sources {
		src := strings.TrimSpace(item.Source)
		u := strings.TrimSpace(item.URL)
		if deleted[src] {
			urls[u] = true
			if h, ok := legadoSourceFileHash12(src); ok {
				deletedHashes[h] = true
			}
		} else {
			retained[u] = true
			if h, ok := legadoSourceFileHash12(src); ok {
				retainedHashes[h] = true
			}
		}
	}
	kept := make([]map[string]any, 0, len(list))
	changed := false
	for _, item := range list {
		rawU, _ := item["bookSourceUrl"].(string)
		u := strings.TrimSpace(rawU)
		if u != "" {
			match := deleted[u] || deleted[rawU] || (urls[u] && !retained[u])
			if !match {
				if h := legadoSourceURLHash12(u); h != "" && deletedHashes[h] && !retainedHashes[h] {
					match = true
				}
			}
			if !match && rawU != u {
				if h := legadoSourceURLHash12(rawU); h != "" && deletedHashes[h] && !retainedHashes[h] {
					match = true
				}
			}
			if match {
				changed = true
				continue
			}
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

	// Resolve opaque IDs before deletion. Real kindle-worker "sources" replies
	// omit url, so read rule files for exact bookSourceUrl matching as well.
	deleteKeys := make(map[string]bool, len(seen)*2)
	for k := range seen {
		deleteKeys[k] = true
	}
	var sources []WorkerSourceItem
	if _, statErr := os.Stat(sourcesPath); statErr == nil {
		needSourcesOp := false
		for _, id := range targetSources {
			if strings.HasPrefix(id, "https://") || strings.HasPrefix(id, "http://") {
				continue
			}
			needSourcesOp = true
			if _, ok := legadoSourceFileHash12(id); !ok || len(targetSources) <= 64 {
				if u := readLegadoRuleSourceURL(a.root, id); u != "" {
					deleteKeys[u] = true
				}
			}
		}
		if needSourcesOp {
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
		}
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
	if err := removeInboxSources(sourcesPath, deleteKeys, sources); err != nil {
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
