package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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

		hasInboxFile := fileExists(sourcesPath)
		var fileSize int64
		if info, err := os.Stat(sourcesPath); err == nil {
			fileSize = info.Size()
		}
		sizeWarn := sourceSizeWarning(fileSize)

		if guard := checkLiveSearchGuard(a.root); guard.Blocked {
			items, hasCached := a.getCachedWorkerSources()
			backing := "cache"
			if !hasCached {
				items = listSourceSummaries(sourcesPath)
				backing = "inbox"
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"backing":      backing,
				"locked":       false,
				"guardCode":    guard.Code,
				"guardNotice":  guard.Reason,
				"total":        len(items),
				"enabledCount": countEnabledSummaries(items),
				"items":        items,
				"hasInboxFile": hasInboxFile,
				"size":         fileSize,
				"sizeWarning":  sizeWarn,
			})
			return
		}

		if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
			writeWorkerOpError(w, err)
			return
		}
		rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{"op": "sources"}, 15*time.Second)
		a.opMu.Unlock()

		if err == nil {
			workerItems, parseErr := parseWorkerSourcesList(rawRes)
			if parseErr != nil {
				writeJSONError(w, http.StatusBadGateway, parseErr.Error())
				return
			}
			items := enrichWorkerSourcesWithInbox(workerItems, sourcesPath)
			a.setCachedWorkerSources(items)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"backing":      "worker",
				"locked":       false,
				"total":        len(items),
				"enabledCount": countEnabledSummaries(items),
				"items":        items,
				"hasInboxFile": hasInboxFile,
				"size":         fileSize,
				"sizeWarning":  sizeWarn,
			})
			return
		}

		if !isWorkerSourceFallbackErr(err) {
			writeWorkerOpError(w, err)
			return
		}

		items := listSourceSummaries(sourcesPath)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"backing":      "inbox",
			"locked":       false,
			"total":        len(items),
			"enabledCount": countEnabledSummaries(items),
			"items":        items,
			"hasInboxFile": hasInboxFile,
			"size":         fileSize,
			"sizeWarning":  sizeWarn,
		})
	case http.MethodPost:
		a.touchActivity()
		mode := r.URL.Query().Get("mode")
		var rawData []byte
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.HasPrefix(ct, "application/json") {
			var req struct {
				RawJSON   string `json:"rawJson"`
				URL       string `json:"url"`
				Mode      string `json:"mode"`
				Subscribe bool   `json:"subscribe"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
				return
			}
			if strings.TrimSpace(req.Mode) != "" {
				mode = strings.TrimSpace(req.Mode)
			}
			if strings.TrimSpace(req.RawJSON) != "" {
				rawData = []byte(req.RawJSON)
			} else if strings.TrimSpace(req.URL) != "" {
				if req.Subscribe && isLegadoAtLeast(a.root, 0, 7, 0) {
					if isLegadoRunningFn() {
						writeJSONError(w, http.StatusConflict, "开源阅读运行中，请先退出后再订阅书源链接")
						return
					}
					if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
						writeWorkerOpError(w, err)
						return
					}
					rawRes, wErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
						"op":        "import_sources_url",
						"url":       strings.TrimSpace(req.URL),
						"subscribe": true,
					}, 60*time.Second)
					a.opMu.Unlock()
					if wErr != nil {
						writeWorkerOpError(w, wErr)
						return
					}
					var parsed map[string]any
					_ = json.Unmarshal(rawRes, &parsed)
					a.clearCachedWorkerSources()
					a.invalidateStatusCache()
					writeJSON(w, http.StatusOK, map[string]any{
						"ok":           true,
						"subscribed":   true,
						"autoImported": true,
						"added":        readStatInt(parsed, "added", "imported"),
						"updated":      readStatInt(parsed, "updated"),
						"skipped":      readStatInt(parsed, "skipped"),
						"protected":    readStatInt(parsed, "protected"),
						"total":        readStatInt(parsed, "total", "count"),
						"result":       parsed,
					})
					return
				}
				fetched, fetchErr := fetchBookSourcesURL(r.Context(), req.URL)
				if fetchErr != nil {
					writeJSONError(w, http.StatusBadGateway, fetchErr.Error())
					return
				}
				rawData = fetched
			} else {
				writeJSONError(w, http.StatusBadRequest, "请提供书源 JSON 内容或链接")
				return
			}
		} else {
			var err error
			rawData, err = readUploadBytes(r, 32<<20)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		if mode == "" {
			mode = "merge"
		}
		if mode != "merge" && mode != "replace" {
			writeJSONError(w, http.StatusBadRequest, "无效的 mode 参数，仅支持 merge 或 replace")
			return
		}
		incoming, skipped, err := parseBookSourcesJSONWithStats(rawData)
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
					existing = pruneDeletedInboxSources(a.root, parsed)
				}
			}
			finalList, added, updated = mergeBookSources(existing, incoming)
		}
		if err := writeSourcesAtomic(sourcesPath, finalList); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.clearCachedWorkerSources()
		a.invalidateStatusCache()
		imp := a.runAutoImportSourcesList(incoming)
		info, _ := os.Stat(sourcesPath)
		sz := int64(0)
		if info != nil {
			sz = info.Size()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"mode":           mode,
			"added":          added,
			"updated":        updated,
			"skipped":        skipped,
			"total":          len(finalList),
			"size":           sz,
			"sizeWarning":    sourceSizeWarning(sz),
			"autoImported":   imp.AutoImported,
			"workerImport":   imp,
			"fallbackReason": imp.FallbackReason,
		})
	case http.MethodPatch:
		a.touchActivity()
		if guard := checkLiveSearchGuard(a.root); guard.Blocked {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":    false,
				"code":  guard.Code,
				"error": guard.Reason,
			})
			return
		}

		var req struct {
			Source  string `json:"source"`
			Index   *int   `json:"index"`
			URL     string `json:"url"`
			Enabled bool   `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}

		targetSource := strings.TrimSpace(req.Source)
		targetURL := strings.TrimSpace(req.URL)
		if targetSource == "" {
			targetSource = targetURL
		}
		if targetSource == "" && req.Index != nil {
			if cached, ok := a.getCachedWorkerSources(); ok && *req.Index >= 0 && *req.Index < len(cached) {
				targetSource = strings.TrimSpace(cached[*req.Index].Source)
				if targetURL == "" {
					targetURL = strings.TrimSpace(cached[*req.Index].URL)
				}
			}
		}

		if targetSource != "" {
			if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
				writeWorkerOpError(w, err)
				return
			}
			_, wErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
				"op":      "set_source",
				"source":  targetSource,
				"enabled": req.Enabled,
			}, 15*time.Second)
			a.opMu.Unlock()

			if wErr == nil {
				updates := map[string]bool{targetSource: req.Enabled}
				if targetURL != "" {
					updates[targetURL] = req.Enabled
				}
				a.updateCachedWorkerSourcesEnabled(updates)
				syncInboxSourceEnabled(sourcesPath, updates)
				a.invalidateStatusCache()
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":           true,
					"backing":      "worker",
					"source":       targetSource,
					"url":          targetURL,
					"enabled":      req.Enabled,
					"autoImported": true,
				})
				return
			}
			if !isWorkerSourceFallbackErr(wErr) {
				writeWorkerOpError(w, wErr)
				return
			}
		}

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
		pos := -1
		if targetURL != "" {
			for i, item := range list {
				u, _ := item["bookSourceUrl"].(string)
				if strings.TrimSpace(u) == targetURL {
					pos = i
					break
				}
			}
		}
		if pos < 0 && req.Index != nil && *req.Index >= 0 && *req.Index < len(list) {
			pos = *req.Index
		}
		if pos < 0 {
			writeJSONError(w, http.StatusNotFound, "未找到对应的书源条目")
			return
		}
		list[pos]["enabled"] = req.Enabled
		if err := writeSourcesAtomic(sourcesPath, list); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateStatusCache()
		imp := a.runAutoImportSources()
		u, _ := list[pos]["bookSourceUrl"].(string)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"backing":        "inbox",
			"index":          pos,
			"url":            strings.TrimSpace(u),
			"enabled":        req.Enabled,
			"autoImported":   imp.AutoImported,
			"fallbackReason": imp.FallbackReason,
		})
	case http.MethodDelete:
		writeJSONError(w, http.StatusMethodNotAllowed, "开源阅读暂不支持删除已入库书源，请使用启用/禁用开关")
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleSourcesBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Action  string   `json:"action"`
		Sources []string `json:"sources"`
		Indices []int    `json:"indices"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if req.Action != "enable" && req.Action != "disable" && req.Action != "delete" {
		writeJSONError(w, http.StatusBadRequest, "无效的批量操作类型")
		return
	}
	if req.Action == "delete" {
		a.handleSourcesBatchDelete(w, r, req.Sources, req.Indices)
		return
	}
	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	targetSources := make([]string, 0, len(req.Sources))
	seenSrc := make(map[string]bool, len(req.Sources))
	for _, s := range req.Sources {
		s = strings.TrimSpace(s)
		if s == "" || seenSrc[s] {
			continue
		}
		seenSrc[s] = true
		targetSources = append(targetSources, s)
	}
	if len(targetSources) == 0 && len(req.Indices) == 0 {
		writeJSONError(w, http.StatusBadRequest, "未指定要操作的书源")
		return
	}

	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	enableVal := req.Action == "enable"

	if len(targetSources) > 0 {
		if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
			writeWorkerOpError(w, err)
			return
		}
		batchCtx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		affected := 0
		failed := 0
		fallback := false
		var firstErr error
		updates := make(map[string]bool, len(targetSources))

		for i, src := range targetSources {
			if i > 0 {
				if guard := checkLiveSearchGuard(a.root); guard.Blocked {
					firstErr = &workerOpError{
						Status: http.StatusConflict,
						Code:   guard.Code,
						Msg:    guard.Reason,
					}
					failed += len(targetSources) - i
					break
				}
			}
			_, wErr := runAndDecodeWorkerOp(batchCtx, a.root, map[string]any{
				"op":      "set_source",
				"source":  src,
				"enabled": enableVal,
			}, 15*time.Second)
			if wErr != nil {
				if i == 0 && isWorkerSourceFallbackErr(wErr) {
					fallback = true
					firstErr = wErr
					break
				}
				failed++
				if firstErr == nil {
					firstErr = wErr
				}
				continue
			}
			affected++
			updates[src] = enableVal
		}
		cancel()
		a.opMu.Unlock()

		if !fallback {
			if len(updates) > 0 {
				a.updateCachedWorkerSourcesEnabled(updates)
				syncInboxSourceEnabled(sourcesPath, updates)
				a.invalidateStatusCache()
			}
			if affected == 0 && firstErr != nil {
				writeWorkerOpError(w, firstErr)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"backing":      "worker",
				"action":       req.Action,
				"affected":     affected,
				"failed":       failed,
				"autoImported": true,
			})
			return
		}
		if len(req.Indices) == 0 {
			writeWorkerOpError(w, firstErr)
			return
		}
	}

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

	idxSet := make(map[int]bool, len(req.Indices))
	for _, idx := range req.Indices {
		if idx >= 0 && idx < len(list) {
			idxSet[idx] = true
		}
	}

	affected := 0
	for i, item := range list {
		if idxSet[i] {
			item["enabled"] = enableVal
			affected++
		}
	}

	if err := writeSourcesAtomic(sourcesPath, list); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.invalidateStatusCache()
	imp := a.runAutoImportSources()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"backing":        "inbox",
		"action":         req.Action,
		"affected":       affected,
		"total":          len(list),
		"autoImported":   imp.AutoImported,
		"fallbackReason": imp.FallbackReason,
	})
}

func (a *App) handleSourcesImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	if !fileExists(sourcesPath) {
		writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
		return
	}
	a.clearCachedWorkerSources()
	imp := a.runAutoImportSources()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"autoImported":   imp.AutoImported,
		"workerImport":   imp,
		"fallbackReason": imp.FallbackReason,
		"detail":         imp.Detail,
	})
}

func fetchBookSourcesURL(ctx context.Context, rawURL string) ([]byte, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("仅支持有效的 http/https 书源订阅链接")
	}
	normURL := parsed.String()
	candidates := []string{normURL}
	host := strings.ToLower(parsed.Hostname())
	if host == "github.com" || host == "raw.githubusercontent.com" || host == "gist.githubusercontent.com" {
		for _, p := range selfUpdateProxyPrefixes {
			if p != "" {
				candidates = append(candidates, strings.TrimRight(p, "/")+"/"+normURL)
			}
		}
	}

	client := newOutboundHTTPClient(20*time.Second, 15*time.Second, nil)
	var lastErr error
	for _, u := range candidates {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
		if reqErr != nil {
			cancel()
			lastErr = reqErr
			continue
		}
		req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)
		resp, doErr := client.Do(req)
		if doErr != nil {
			cancel()
			lastErr = doErr
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if int64(len(data)) > 32<<20 {
			return nil, errors.New("远程书源超过 32MB 限制")
		}
		return data, nil
	}
	return nil, fmt.Errorf("拉取远程书源失败: %v", lastErr)
}

func sourceSizeWarning(sz int64) string {
	if sz > 16<<20 {
		return fmt.Sprintf("当前 sources.json 大小为 %s，已超出开源阅读 0.3.0+ 的 16 MiB 上限，导入可能被截断或失败", formatBytes(uint64(sz)))
	}
	if sz > 12<<20 {
		return fmt.Sprintf("当前 sources.json 大小为 %s，接近开源阅读 0.3.0+ 的 16 MiB 上限", formatBytes(uint64(sz)))
	}
	return ""
}

func hasSourceReviewRule(item map[string]any) bool {
	for _, k := range []string{"reviewUrl", "chapterReviewUrl", "paragraphReviewUrl", "reviewDetailUrl", "reviewSummaryUrl"} {
		if u, _ := item[k].(string); strings.TrimSpace(u) != "" {
			return true
		}
	}
	if rr, ok := item["ruleReview"]; ok && rr != nil {
		switch v := rr.(type) {
		case string:
			if strings.TrimSpace(v) != "" && strings.TrimSpace(v) != "{}" {
				return true
			}
		case map[string]any:
			if len(v) > 0 {
				return true
			}
		}
	}
	return false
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
		cmt, _ := item["bookSourceComment"].(string)
		en := true
		if v, ok := item["enabled"].(bool); ok {
			en = v
		}
		out = append(out, SourceSummary{
			Index:     i,
			Name:      strings.TrimSpace(name),
			URL:       strings.TrimSpace(u),
			Group:     strings.TrimSpace(grp),
			Comment:   strings.TrimSpace(cmt),
			Enabled:   en,
			HasReview: hasSourceReviewRule(item),
		})
	}
	return out
}

func (a *App) getCachedWorkerSources() ([]SourceSummary, bool) {
	a.sourcesCacheMu.RLock()
	defer a.sourcesCacheMu.RUnlock()
	if !a.workerSourcesLoaded {
		return nil, false
	}
	out := make([]SourceSummary, len(a.workerSourcesCache))
	copy(out, a.workerSourcesCache)
	return out, true
}

func (a *App) setCachedWorkerSources(items []SourceSummary) {
	cp := make([]SourceSummary, len(items))
	copy(cp, items)
	a.sourcesCacheMu.Lock()
	a.workerSourcesCache = cp
	a.workerSourcesLoaded = true
	a.sourcesCacheMu.Unlock()
}

func (a *App) clearCachedWorkerSources() {
	a.sourcesCacheMu.Lock()
	a.workerSourcesCache = nil
	a.workerSourcesLoaded = false
	a.sourcesCacheMu.Unlock()
}

func (a *App) updateCachedWorkerSourcesEnabled(updates map[string]bool) {
	if len(updates) == 0 {
		return
	}
	a.sourcesCacheMu.Lock()
	defer a.sourcesCacheMu.Unlock()
	if !a.workerSourcesLoaded {
		return
	}
	for i := range a.workerSourcesCache {
		src := strings.TrimSpace(a.workerSourcesCache[i].Source)
		u := strings.TrimSpace(a.workerSourcesCache[i].URL)
		if val, ok := updates[src]; ok {
			a.workerSourcesCache[i].Enabled = val
		} else if val, ok := updates[u]; ok {
			a.workerSourcesCache[i].Enabled = val
		}
	}
}

func countEnabledSummaries(items []SourceSummary) int {
	n := 0
	for _, it := range items {
		if it.Enabled {
			n++
		}
	}
	return n
}

func isWorkerSourceFallbackErr(err error) bool {
	var wErr *workerOpError
	if !errors.As(err, &wErr) {
		return false
	}
	switch wErr.Code {
	case "preview_unsupported", "missing_worker", "unsupported_worker_op":
		return true
	default:
		return false
	}
}

func enrichWorkerSourcesWithInbox(workerItems []WorkerSourceItem, sourcesPath string) []SourceSummary {
	inbox := listSourceSummaries(sourcesPath)
	byURL := make(map[string]SourceSummary, len(inbox))
	byHash12 := make(map[string]SourceSummary, len(inbox))
	byName := make(map[string]SourceSummary, len(inbox))
	for _, meta := range inbox {
		if u := strings.TrimSpace(meta.URL); u != "" {
			if _, exists := byURL[u]; !exists {
				byURL[u] = meta
			}
			if h := legadoSourceURLHash12(u); h != "" {
				if _, exists := byHash12[h]; !exists {
					byHash12[h] = meta
				}
			}
		}
		if n := strings.TrimSpace(meta.Name); n != "" {
			if _, exists := byName[n]; !exists {
				byName[n] = meta
			}
		}
	}

	out := make([]SourceSummary, 0, len(workerItems))
	for i, wi := range workerItems {
		src := strings.TrimSpace(wi.Source)
		u := strings.TrimSpace(wi.URL)
		if u == "" && (strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://")) {
			u = src
		}
		name := strings.TrimSpace(wi.Name)
		meta, hasMeta := byURL[u]
		if !hasMeta && src != "" && src != u {
			meta, hasMeta = byURL[src]
		}
		if !hasMeta {
			if h, ok := legadoSourceFileHash12(src); ok {
				meta, hasMeta = byHash12[h]
			}
		}
		if !hasMeta && name != "" {
			meta, hasMeta = byName[name]
		}

		group := ""
		comment := ""
		hasReview := false
		if hasMeta {
			group = meta.Group
			comment = meta.Comment
			hasReview = meta.HasReview
			if u == "" {
				u = meta.URL
			}
		}

		out = append(out, SourceSummary{
			Index:        i,
			Source:       src,
			Name:         name,
			URL:          u,
			Group:        group,
			Comment:      comment,
			Enabled:      wi.Enabled,
			HasReview:    hasReview,
			Capabilities: wi.Capabilities,
		})
	}
	return out
}

func syncInboxSourceEnabled(sourcesPath string, updates map[string]bool) {
	if len(updates) == 0 {
		return
	}
	b, err := os.ReadFile(sourcesPath)
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return
	}
	hashUpdates := make(map[string]bool)
	for k, v := range updates {
		if h, ok := legadoSourceFileHash12(k); ok {
			hashUpdates[h] = v
		}
	}
	changed := false
	for _, item := range list {
		u, _ := item["bookSourceUrl"].(string)
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		val, ok := updates[u]
		if !ok {
			if h := legadoSourceURLHash12(u); h != "" {
				val, ok = hashUpdates[h]
			}
		}
		if ok {
			cur, hasCur := item["enabled"].(bool)
			if !hasCur || cur != val {
				item["enabled"] = val
				changed = true
			}
		}
	}
	if changed {
		_ = writeSourcesAtomic(sourcesPath, list)
	}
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

func parseBookSourcesJSON(raw []byte) ([]map[string]any, error) {
	valid, _, err := parseBookSourcesJSONWithStats(raw)
	return valid, err
}

func parseBookSourcesJSONWithStats(raw []byte) ([]map[string]any, int, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, 0, errors.New("书源文件内容为空")
	}

	var valid []map[string]any
	skipped := 0

	if trimmed[0] == '[' {
		var rawElems []json.RawMessage
		if err := json.Unmarshal(trimmed, &rawElems); err != nil {
			return nil, 0, fmt.Errorf("无效的书源 JSON 数组: %w", err)
		}
		valid = make([]map[string]any, 0, len(rawElems))
		for _, elem := range rawElems {
			var item map[string]any
			if err := json.Unmarshal(elem, &item); err != nil || item == nil {
				skipped++
				continue
			}
			u, _ := item["bookSourceUrl"].(string)
			n, _ := item["bookSourceName"].(string)
			if strings.TrimSpace(u) == "" && strings.TrimSpace(n) == "" {
				skipped++
				continue
			}
			valid = append(valid, item)
		}
	} else if trimmed[0] == '{' {
		var single map[string]any
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return nil, 0, fmt.Errorf("无效的书源 JSON 对象: %w", err)
		}
		if single != nil {
			u, _ := single["bookSourceUrl"].(string)
			n, _ := single["bookSourceName"].(string)
			if strings.TrimSpace(u) == "" && strings.TrimSpace(n) == "" {
				skipped++
			} else {
				valid = append(valid, single)
			}
		} else {
			skipped++
		}
	} else {
		return nil, 0, errors.New("书源必须是有效的 Legado 3.0 JSON 对象或数组")
	}

	if len(valid) == 0 {
		return nil, skipped, errors.New("JSON 中未包含有效的 bookSourceUrl 或 bookSourceName 书源条目")
	}
	return valid, skipped, nil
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
