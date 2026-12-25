package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ImportBookOutcome struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type ImportResult struct {
	AutoImported   bool                `json:"autoImported"`
	ImportedCount  int                 `json:"importedCount,omitempty"`
	UnchangedCount int                 `json:"unchangedCount,omitempty"`
	FailedCount    int                 `json:"failedCount,omitempty"`
	FallbackCode   string              `json:"fallbackCode,omitempty"`
	FallbackReason string              `json:"fallbackReason,omitempty"`
	Detail         string              `json:"detail,omitempty"`
	Items          []ImportBookOutcome `json:"items,omitempty"`
}

type SourceImportResult struct {
	AutoImported   bool   `json:"autoImported"`
	ImportedCount  int    `json:"importedCount,omitempty"`
	UpdatedCount   int    `json:"updatedCount,omitempty"`
	SkippedCount   int    `json:"skippedCount,omitempty"`
	TotalCount     int    `json:"totalCount,omitempty"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	Detail         string `json:"detail,omitempty"`
}

const (
	minLiveImportMemAvailBytes uint64 = 64 << 20
	minLiveSearchMemAvailBytes uint64 = 48 << 20
)

type liveWorkerGuard struct {
	Blocked bool
	Code    string
	Reason  string
}

var (
	runLocalBookImportFn    = platformImportLocalBooks
	runBookSourcesImportFn  = platformImportBookSourcesDir
	liveMemAvailableBytesFn = platformMemAvailableBytes
	liveLegadoImportBusyFn  = platformIsLegadoImportBusy
)

func workerReqOp(req any) string {
	switch m := req.(type) {
	case map[string]any:
		s, _ := m["op"].(string)
		return strings.TrimSpace(s)
	case map[string]string:
		return strings.TrimSpace(m["op"])
	default:
		return ""
	}
}

func isLiveAllowedWorkerOp(op string) bool {
	switch op {
	case "sources", "set_source", "test_source", "search_sources", "detail", "toc", "add_book", "preview_book_link", "dictionary":
		return true
	default:
		return false
	}
}

func checkLiveBookImportGuard(root string) liveWorkerGuard {
	if !isLegadoRunningFn() {
		return liveWorkerGuard{}
	}
	if busy, detail := liveLegadoImportBusyFn(root); busy {
		return liveWorkerGuard{
			Blocked: true,
			Code:    "legado_import_busy",
			Reason:  detail + "，已放入待导入书箱，退出开源阅读后将自动入库",
		}
	}
	if avail, ok := liveMemAvailableBytesFn(); ok && avail < minLiveImportMemAvailBytes {
		mb := avail / (1024 * 1024)
		return liveWorkerGuard{
			Blocked: true,
			Code:    "low_memory",
			Reason:  fmt.Sprintf("Kindle 可用内存偏低（约 %d MB），已暂存待导入书箱，退出开源阅读后将自动入库", mb),
		}
	}
	return liveWorkerGuard{}
}

func checkLiveDictGuard(root string) liveWorkerGuard {
	if !isLegadoRunningFn() {
		return liveWorkerGuard{}
	}
	if busy, detail := liveLegadoImportBusyFn(root); busy {
		return liveWorkerGuard{
			Blocked: true,
			Code:    "legado_import_busy",
			Reason:  detail + "，请稍后再试",
		}
	}
	if avail, ok := liveMemAvailableBytesFn(); ok && avail < minLiveImportMemAvailBytes {
		mb := avail / (1024 * 1024)
		return liveWorkerGuard{
			Blocked: true,
			Code:    "low_memory",
			Reason:  fmt.Sprintf("Kindle 可用内存偏低（约 %d MB），退出开源阅读后再操作更稳妥", mb),
		}
	}
	return liveWorkerGuard{}
}

func checkLiveSearchGuard(root string) liveWorkerGuard {
	if !isLegadoRunningFn() {
		return liveWorkerGuard{}
	}
	if busy, detail := liveLegadoImportBusyFn(root); busy {
		return liveWorkerGuard{
			Blocked: true,
			Code:    "legado_import_busy",
			Reason:  detail + "，请稍后再试",
		}
	}
	if avail, ok := liveMemAvailableBytesFn(); ok && avail < minLiveSearchMemAvailBytes {
		mb := avail / (1024 * 1024)
		return liveWorkerGuard{
			Blocked: true,
			Code:    "low_memory",
			Reason:  fmt.Sprintf("Kindle 可用内存偏低（约 %d MB），为防闪退暂缓操作，请稍后再试", mb),
		}
	}
	return liveWorkerGuard{}
}

func checkLiveSourceImportGuard(root string) liveWorkerGuard {
	if !isLegadoRunningFn() {
		return liveWorkerGuard{}
	}
	if busy, detail := liveLegadoImportBusyFn(root); busy {
		return liveWorkerGuard{
			Blocked: true,
			Code:    "legado_import_busy",
			Reason:  detail + "，书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入",
		}
	}
	if avail, ok := liveMemAvailableBytesFn(); ok && avail < minLiveImportMemAvailBytes {
		mb := avail / (1024 * 1024)
		return liveWorkerGuard{
			Blocked: true,
			Code:    "low_memory",
			Reason:  fmt.Sprintf("Kindle 可用内存偏低（约 %d MB），书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入", mb),
		}
	}
	return liveWorkerGuard{}
}

func (a *App) runAutoImport() ImportResult {
	if !a.opMu.TryLock() {
		return ImportResult{
			AutoImported:   false,
			FallbackReason: "后台正忙（正在更新或导入），文件已放入待导入书箱，请稍后重试解析或在开源阅读点击「导入 → USB 导入」",
		}
	}
	defer a.opMu.Unlock()

	if guard := checkLiveBookImportGuard(a.root); guard.Blocked {
		return ImportResult{
			AutoImported:   false,
			FallbackCode:   guard.Code,
			FallbackReason: guard.Reason,
		}
	}

	preCleaned := cleanupImportedInboxBooks(a.root)
	if preCleaned > 0 {
		a.refreshInboxCleanSigs(true)
		inboxBooksDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
		if len(listBooksInDir(inboxBooksDir, false)) == 0 {
			return ImportResult{
				AutoImported:   true,
				UnchangedCount: preCleaned,
			}
		}
	}

	res := runLocalBookImportFn(a.root)
	cleaned := cleanupImportedInboxBooks(a.root)
	a.refreshInboxCleanSigs(cleaned > 0)
	return res
}

func (a *App) autoImportInboxOnLegadoExit() {
	if isLegadoRunningFn() {
		return
	}
	inboxBooksDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	if !hasInboxBookFiles(inboxBooksDir) {
		return
	}
	imp := a.runAutoImport()
	a.invalidateStatusCache()
	log.Printf("auto-import on legado exit: autoImported=%v imported=%d unchanged=%d failed=%d code=%s reason=%s",
		imp.AutoImported, imp.ImportedCount, imp.UnchangedCount, imp.FailedCount, imp.FallbackCode, imp.FallbackReason)
}

func hasInboxBookFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if !ent.IsDir() && !strings.HasPrefix(ent.Name(), ".") {
			return true
		}
	}
	return false
}

func (a *App) refreshInboxCleanSigs(invalidateStatus bool) {
	shelfPath := filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	shelfSig := fileStatSig(shelfPath)
	dirSig := fileStatSig(inboxDir)

	a.inboxCleanMu.Lock()
	a.inboxCleanShelfSig = shelfSig
	a.inboxCleanDirSig = dirSig
	a.inboxCleanMu.Unlock()

	if invalidateStatus {
		a.statusCacheMu.Lock()
		a.statusCache.inboxAt = time.Time{}
		a.statusCacheMu.Unlock()
	}
}

func (a *App) maybeCleanupImportedInboxBooks() int {
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	if !hasInboxBookFiles(inboxDir) {
		return 0
	}
	if isLegadoRunningFn() {
		return 0
	}
	shelfPath := filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	shelfSig := fileStatSig(shelfPath)
	dirSig := fileStatSig(inboxDir)

	a.inboxCleanMu.Lock()
	unchanged := shelfSig == a.inboxCleanShelfSig && dirSig == a.inboxCleanDirSig
	a.inboxCleanMu.Unlock()
	if unchanged {
		return 0
	}

	if !a.opMu.TryLock() {
		return 0
	}
	defer a.opMu.Unlock()

	if isLegadoRunningFn() {
		return 0
	}
	removed := cleanupImportedInboxBooks(a.root)
	a.refreshInboxCleanSigs(removed > 0)
	return removed
}

func (a *App) watchInboxAutoCleanup() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.shutdownCh:
			return
		case <-ticker.C:
			if a.isDeviceSleeping() {
				continue
			}
			a.mu.Lock()
			daemon := a.mode == "daemon"
			a.mu.Unlock()
			if !daemon {
				continue
			}
			a.maybeCleanupImportedInboxBooks()
		}
	}
}

func (a *App) runAutoImportSourcesFromDir(inboxDir string) SourceImportResult {
	if !a.opMu.TryLock() {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "后台正忙（正在更新或导入），书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入",
		}
	}
	defer a.opMu.Unlock()
	if guard := checkLiveSourceImportGuard(a.root); guard.Blocked {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: guard.Reason,
		}
	}
	return runBookSourcesImportFn(a.root, inboxDir)
}

func (a *App) runAutoImportSources() SourceImportResult {
	return a.runAutoImportSourcesFromDir(filepath.Join(a.root, "kindle-legado", "inbox"))
}

func (a *App) runAutoImportSourcesList(incoming []map[string]any) SourceImportResult {
	if !a.opMu.TryLock() {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "后台正忙（正在更新或导入），书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入",
		}
	}
	defer a.opMu.Unlock()
	if guard := checkLiveSourceImportGuard(a.root); guard.Blocked {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: guard.Reason,
		}
	}
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "自动入库准备临时文件失败，书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入",
			Detail:         err.Error(),
		}
	}
	stageDir, err := os.MkdirTemp(inboxDir, ".import-stage-*")
	if err != nil {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "自动入库准备临时文件失败，书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入",
			Detail:         err.Error(),
		}
	}
	defer os.RemoveAll(stageDir)
	if err := writeSourcesAtomic(filepath.Join(stageDir, "sources.json"), incoming); err != nil {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "自动入库准备临时文件失败，书源已保存到 inbox/sources.json，请稍后重试或在开源阅读手动导入",
			Detail:         err.Error(),
		}
	}
	return runBookSourcesImportFn(a.root, stageDir)
}

func sha256FileHex(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cleanupImportedInboxBooks(root string) int {
	shelf := ReadLegadoShelf(root)
	shelfHashes := make(map[string]bool)
	for _, b := range shelf {
		if strings.HasPrefix(b.BookURL, "local://") {
			h := strings.TrimSpace(strings.TrimPrefix(b.BookURL, "local://"))
			if h != "" {
				shelfHashes[h] = true
			}
		}
	}
	if len(shelfHashes) == 0 {
		return 0
	}

	inboxBooksDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	entries, err := os.ReadDir(inboxBooksDir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, ent := range entries {
		if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		p := filepath.Join(inboxBooksDir, ent.Name())
		h, err := sha256FileHex(p)
		if err != nil || !shelfHashes[h] {
			continue
		}
		bookDataDir := filepath.Join(root, "kindle-legado", "data", "books", h)
		dataEntries, err := os.ReadDir(bookDataDir)
		if err != nil || len(dataEntries) == 0 {
			continue
		}
		if os.Remove(p) == nil {
			removed++
		}
	}
	return removed
}

func readStatInt(m map[string]any, keys ...string) int {
	if m == nil {
		return 0
	}
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return int(v)
		case int:
			return v
		case []any:
			return len(v)
		}
	}
	return 0
}

func extractWorkerResponseJSON(rawStdout []byte) (string, map[string]any, map[string]any, error) {
	trimmed := bytes.TrimSpace(rawStdout)
	if len(trimmed) == 0 {
		return "", nil, nil, fmt.Errorf("worker returned empty stdout")
	}
	// Take last non-empty line in case worker prints diagnostics first.
	lines := strings.Split(string(trimmed), "\n")
	var jsonLine string
	for i := len(lines) - 1; i >= 0; i-- {
		s := strings.TrimSpace(lines[i])
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			jsonLine = s
			break
		}
	}
	if jsonLine == "" {
		return "", nil, nil, fmt.Errorf("unexpected worker output: %s", truncateStr(string(trimmed), 160))
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(jsonLine), &obj); err != nil {
		return "", nil, nil, fmt.Errorf("invalid worker JSON: %w", err)
	}
	if errStr, ok := obj["error"].(string); ok && strings.TrimSpace(errStr) != "" {
		return jsonLine, obj, nil, fmt.Errorf("worker error: %s", strings.TrimSpace(errStr))
	}
	if okVal, hasOK := obj["ok"].(bool); hasOK && !okVal {
		msg, _ := obj["message"].(string)
		if msg == "" {
			msg = "worker ok=false"
		}
		return jsonLine, obj, nil, fmt.Errorf("%s", msg)
	}

	stats := obj
	if resMap, ok := obj["result"].(map[string]any); ok && resMap != nil {
		if errStr, ok := resMap["error"].(string); ok && strings.TrimSpace(errStr) != "" {
			return jsonLine, obj, nil, fmt.Errorf("worker error: %s", strings.TrimSpace(errStr))
		}
		stats = resMap
	}
	return jsonLine, obj, stats, nil
}

func parseWorkerImportResponse(rawStdout []byte, pendingBefore int) (ImportResult, error) {
	jsonLine, obj, stats, err := extractWorkerResponseJSON(rawStdout)
	if err != nil {
		if jsonLine != "" {
			return ImportResult{Detail: jsonLine}, err
		}
		return ImportResult{}, err
	}

	added := readStatInt(stats, "added", "imported", "importedCount", "count")
	if added == 0 {
		added = readStatInt(stats, "books")
	}
	if added == 0 && stats != nil {
		added = readStatInt(obj, "books")
	}
	unchanged := readStatInt(stats, "unchanged", "skipped")
	failed := readStatInt(stats, "failed", "errors")
	items := extractWorkerImportItems(stats, obj)

	if failed > 0 {
		errMsg := fmt.Errorf("自动解析有 %d 本失败（开源阅读未返回具体原因），文件已保留在待导入书箱", failed)
		if added+unchanged > 0 {
			errMsg = fmt.Errorf("已入架 %d 本，另有 %d 本解析失败并留在待导入书箱", added+unchanged, failed)
		}
		return ImportResult{
			AutoImported:   false,
			ImportedCount:  added,
			UnchangedCount: unchanged,
			FailedCount:    failed,
			Detail:         jsonLine,
			Items:          items,
		}, errMsg
	}
	if pendingBefore > 0 && added == 0 && unchanged == 0 {
		return ImportResult{
			AutoImported: false,
			Detail:       jsonLine,
			Items:        items,
		}, fmt.Errorf("自动解析未识别到待导入书籍（可能因开源阅读版本更新导致接口变化），文件已保留在待导入书箱，请在开源阅读手动点击「导入 → USB 导入」")
	}

	return ImportResult{
		AutoImported:   true,
		ImportedCount:  added,
		UnchangedCount: unchanged,
		Detail:         jsonLine,
		Items:          items,
	}, nil
}

func parseWorkerSourcesImportResponse(rawStdout []byte) (SourceImportResult, error) {
	jsonLine, _, stats, err := extractWorkerResponseJSON(rawStdout)
	if err != nil {
		if jsonLine != "" {
			return SourceImportResult{Detail: jsonLine}, err
		}
		return SourceImportResult{}, err
	}
	return SourceImportResult{
		AutoImported:  true,
		ImportedCount: readStatInt(stats, "imported", "added", "importedCount"),
		UpdatedCount:  readStatInt(stats, "updated", "updatedCount"),
		SkippedCount:  readStatInt(stats, "skipped", "skippedCount"),
		TotalCount:    readStatInt(stats, "total", "count"),
		Detail:        jsonLine,
	}, nil
}

func extractWorkerImportItems(stats, rootObj map[string]any) []ImportBookOutcome {
	var out []ImportBookOutcome
	seen := make(map[string]bool)
	sources := []map[string]any{stats}
	if rootObj != nil {
		sources = append(sources, rootObj)
	}

	addOutcome := func(name, status, reason string) {
		if name == "" && reason == "" {
			return
		}
		k := status + "\x00" + name + "\x00" + reason
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, ImportBookOutcome{
			Name:   name,
			Status: status,
			Reason: reason,
		})
	}

	keys := []string{"items", "results", "books", "errors", "failures"}
	for _, src := range sources {
		if src == nil {
			continue
		}
		for _, key := range keys {
			arr, ok := src[key].([]any)
			if !ok || len(arr) == 0 {
				continue
			}
			isErrList := key == "errors" || key == "failures"
			for _, el := range arr {
				if s, ok := el.(string); ok {
					s = strings.TrimSpace(s)
					if s == "" {
						continue
					}
					var name, reason string
					if idx := strings.Index(s, ": "); idx > 0 {
						prefix := strings.TrimSpace(s[:idx])
						rest := strings.TrimSpace(s[idx+2:])
						if rest != "" && strings.Contains(prefix, ".") && !strings.ContainsAny(prefix, "\r\n") {
							name = prefix
							reason = rest
						} else {
							reason = s
						}
					} else {
						reason = s
					}
					addOutcome(name, "failed", reason)
					continue
				}
				m, ok := el.(map[string]any)
				if !ok || m == nil {
					continue
				}
				var name string
				for _, nk := range []string{"name", "fileName", "filename", "file", "title", "path"} {
					if s, _ := m[nk].(string); strings.TrimSpace(s) != "" {
						name = strings.TrimSpace(s)
						break
					}
				}
				var status string
				for _, sk := range []string{"status", "state", "result"} {
					if s, _ := m[sk].(string); strings.TrimSpace(s) != "" {
						status = strings.ToLower(strings.TrimSpace(s))
						break
					}
				}
				var reason string
				for _, rk := range []string{"reason", "error", "message"} {
					if s, _ := m[rk].(string); strings.TrimSpace(s) != "" {
						reason = strings.TrimSpace(s)
						break
					}
				}
				if status == "" {
					if isErrList || reason != "" {
						status = "failed"
					} else {
						status = "imported"
					}
				}
				addOutcome(name, status, reason)
			}
		}
	}
	return out
}

func truncateStr(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func isLegadoProcess(comm, cmd, exe string) bool {
	if strings.Contains(cmd, "legado-box-worker-bin") || strings.Contains(exe, "legado-box-worker-bin") {
		return false
	}
	if comm == "kindle-legado" || comm == "kindle-worker" || comm == "kindle-mobi" || comm == "kindle-pages" {
		return true
	}
	return strings.Contains(cmd, "/kindle-legado/bin/") ||
		strings.Contains(cmd, "kindle-legado/start.sh") ||
		strings.Contains(cmd, "kindle-worker") ||
		strings.Contains(cmd, "kindle-mobi") ||
		strings.Contains(cmd, "kindle-pages")
}

func humanizeImportError(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "encrypted epub"):
		return "检测到加密 EPUB（含 DRM 或残留 META-INF/encryption.xml）"
	case strings.Contains(low, "invalid epub image path"):
		return "EPUB 图片路径非法（含 : * 等特殊字符）"
	case strings.Contains(low, "invalid or oversized epub text"):
		return "EPUB 正文编码无效或超出 256 MiB 上限"
	case strings.Contains(low, "oversized epub"):
		return "EPUB 体积超出解析上限"
	case strings.Contains(low, "epub index is too large"):
		return "EPUB 索引过大"
	case strings.Contains(low, "unsupported epub image"), strings.Contains(low, "not a supported raster member"), strings.Contains(low, "invalid epub raster header"), strings.Contains(low, "unsupported epub raster"):
		return "EPUB 包含不支持或损坏的图片格式"
	case strings.Contains(low, "invalid epub encoding"):
		return "EPUB 编码无效"
	case strings.Contains(low, "signal: killed"):
		return "解析进程被系统终止（可能因大文件内存不足）"
	case strings.Contains(low, "context deadline exceeded"):
		return "解析超时"
	case strings.Contains(low, "chapter content exceeds"):
		return "单章正文超出大小限制"
	case strings.Contains(low, "too many epub members"):
		return "EPUB 内部文件数超出上限"
	case strings.Contains(low, "manifest is too large"):
		return "EPUB 清单超出大小限制"
	case strings.Contains(low, "dtd"):
		return "EPUB XML 包含不受支持的 DTD 声明"
	case strings.Contains(low, "invalid epub xml"):
		return "EPUB XML 结构异常"
	case strings.Contains(low, "missing ncx"):
		return "EPUB 缺少有效的 NCX 目录"
	case strings.Contains(low, "reflowable epub chapter is missing"):
		return "EPUB 章节内容缺失"
	case strings.Contains(low, "inconsistent epub section length"), strings.Contains(low, "duplicate epub section name"), strings.Contains(low, "invalid reading section boundary"):
		return "EPUB 章节分段结构异常"
	case strings.Contains(low, "mobi non-image records exceed 64 mib"), strings.Contains(low, "oversized mobi content"):
		return "MOBI/AZW3 索引或文本超出转换上限"
	case strings.Contains(low, "oversized mobi image"):
		return "MOBI/AZW3 内含单张图片超过 32 MiB 上限"
	case strings.Contains(low, "mobi/azw3 conversion timed out"):
		return "MOBI/AZW3 大书转换超时"
	case strings.Contains(low, "oversized epub reading copy"), strings.Contains(low, "oversized epub reading section"), strings.Contains(low, "indivisible large epub chapter"):
		return "EPUB 章节或阅读副本超出大小上限"
	case strings.Contains(low, "too many epub sections"):
		return "EPUB 分段数量超出 4096 节上限"
	case strings.Contains(low, "too many txt chapters"):
		return "TXT 章节数量超出 16384 节上限"
	case strings.Contains(low, "local book exceeds the format size limit"):
		return "本地书籍超出对应格式的单文件大小上限"
	default:
		return truncateStr(s, 140)
	}
}

func extractImportErrorText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(s), &obj); err == nil && obj != nil {
			sources := []map[string]any{obj}
			if resMap, ok := obj["result"].(map[string]any); ok && resMap != nil {
				sources = append([]map[string]any{resMap}, sources...)
			}
			for _, m := range sources {
				for _, k := range []string{"error", "message", "reason"} {
					if v, _ := m[k].(string); strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v)
					}
				}
			}
			return ""
		}
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "worker error:"))
	if s == "worker ok=false" {
		return ""
	}
	return s
}

func formatImportFailureReason(baseMsg, detail string, items []ImportBookOutcome) string {
	var itemMsgs []string
	for _, it := range items {
		if strings.ToLower(strings.TrimSpace(it.Status)) != "failed" {
			continue
		}
		hr := humanizeImportError(it.Reason)
		if hr == "" {
			continue
		}
		if name := strings.TrimSpace(it.Name); name != "" {
			itemMsgs = append(itemMsgs, name+": "+hr)
		} else {
			itemMsgs = append(itemMsgs, hr)
		}
	}
	if len(itemMsgs) == 0 {
		for _, it := range items {
			hr := humanizeImportError(it.Reason)
			if hr == "" {
				continue
			}
			if name := strings.TrimSpace(it.Name); name != "" {
				itemMsgs = append(itemMsgs, name+": "+hr)
			} else {
				itemMsgs = append(itemMsgs, hr)
			}
		}
	}
	if len(itemMsgs) > 0 {
		summary := itemMsgs[0]
		if len(itemMsgs) == 2 {
			summary = strings.Join(itemMsgs, "；")
		} else if len(itemMsgs) > 2 {
			summary = fmt.Sprintf("%s；%s 等 %d 本", itemMsgs[0], itemMsgs[1], len(itemMsgs))
		}
		return fmt.Sprintf("自动解析失败：%s，文件已保留在待导入书箱", summary)
	}
	if extracted := extractImportErrorText(detail); extracted != "" {
		return fmt.Sprintf("自动解析失败：%s，文件已保留在待导入书箱", humanizeImportError(extracted))
	}
	return baseMsg
}

func formatSourceImportFailureReason(defaultMsg, detail string) string {
	msg := extractImportErrorText(detail)
	if msg == "" {
		msg = strings.TrimSpace(detail)
	}
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "source_import_too_large"), strings.Contains(low, "exceeds 16 mib"):
		return "书源超过 16 MiB 上限，自动入库失败，书源已保存到 inbox/sources.json"
	case strings.Contains(low, "source_import_empty"), strings.Contains(low, "no valid book source"):
		return "未检测到有效书源条目，书源已保存到 inbox/sources.json，请检查后重试或手动导入"
	case strings.Contains(low, "source_import_encoding"), strings.Contains(low, "invalid utf-8"), strings.Contains(low, "utf-16"):
		return "书源编码格式不被支持（需 UTF-8 或 UTF-16），书源已保存到 inbox/sources.json"
	case strings.Contains(low, "source_import_json"), strings.Contains(low, "source_import_format"), strings.Contains(low, "expected a book source"):
		return "书源 JSON 结构不被开源阅读识别，已在 inbox/sources.json 保留"
	case strings.Contains(low, "source_import_missing"), strings.Contains(low, "was not found"):
		return "未找到 inbox/sources.json，请先保存或上传书源后再试"
	case strings.Contains(low, "context deadline exceeded"), strings.Contains(low, "timeout"):
		return "自动入库超时，书源已保存到 inbox/sources.json，请在开源阅读「搜书 → 书源管理 → 导入书源」手动导入"
	case strings.Contains(low, "signal: killed"):
		return "解析进程被系统终止（可能因书源过大内存不足），书源已保存到 inbox/sources.json"
	default:
		return defaultMsg
	}
}
