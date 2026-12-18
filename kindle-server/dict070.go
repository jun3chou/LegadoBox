package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxDictUploadBytes = 128 << 20

type NativeDictItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Format    string `json:"format,omitempty"`
	Entries   int    `json:"entries,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Preferred bool   `json:"preferred,omitempty"`
}

type NativeDictInboxEntry struct {
	Name  string `json:"name"`
	IsDir bool   `json:"isDir,omitempty"`
	Size  int64  `json:"size,omitempty"`
}

type NativeDictStatus struct {
	OK            bool                   `json:"ok"`
	Supported     bool                   `json:"supported"`
	LegadoRunning bool                   `json:"legadoRunning"`
	Items         []NativeDictItem       `json:"items"`
	PendingFiles  []string               `json:"pendingFiles"`
	InboxEntries  []NativeDictInboxEntry `json:"inboxEntries"`
}

type VocabularyItem struct {
	Term     string `json:"term"`
	Meaning  string `json:"meaning"`
	Book     string `json:"book,omitempty"`
	Example  string `json:"example,omitempty"`
	Hits     int    `json:"hits"`
	Mastered bool   `json:"mastered"`
	Revision string `json:"revision,omitempty"`
}

func nativeDictIndexPath(root string) string {
	p1 := filepath.Join(root, "kindle-legado", "data", "dictionaries", "index.json")
	if fileExists(p1) {
		return p1
	}
	p2 := filepath.Join(root, "kindle-legado", "data", "source-state", "dictionaries", "index.json")
	if fileExists(p2) {
		return p2
	}
	return p1
}

func nativeDictInboxDir(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "dictionaries")
}

func writeNativeDictWorkerError(w http.ResponseWriter, root string, err error) {
	statusCode := http.StatusInternalServerError
	code := ""
	msg := "词典索引失败"
	if err != nil {
		msg = err.Error()
	}
	var wErr *workerOpError
	if errors.As(err, &wErr) && wErr.Status > 0 {
		statusCode = wErr.Status
		code = wErr.Code
		msg = wErr.Msg
	}
	payload := map[string]any{
		"ok":     false,
		"error":  msg,
		"status": readNativeDictStatus(root, nil, nil),
	}
	if code != "" {
		payload["code"] = code
	}
	writeJSON(w, statusCode, payload)
}

func listNativeDictInboxEntries(root string) []NativeDictInboxEntry {
	dir := nativeDictInboxDir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []NativeDictInboxEntry{}
	}
	out := make([]NativeDictInboxEntry, 0, len(entries))
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") || isJunkSyncName(name) {
			continue
		}
		isDir := ent.IsDir()
		var size int64
		if isDir {
			size = dirSizeBytes(filepath.Join(dir, name))
		} else if info, infoErr := ent.Info(); infoErr == nil {
			size = info.Size()
		}
		out = append(out, NativeDictInboxEntry{
			Name:  name,
			IsDir: isDir,
			Size:  size,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (it VocabularyItem) statusLabel() string {
	if it.Mastered {
		return "已掌握"
	}
	return "待复习"
}

func parseNativeDictItemsFromJSON(raw []byte, isInstalled bool) []NativeDictItem {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil
	}

	parseSlice := func(arr []map[string]any) []NativeDictItem {
		out := make([]NativeDictItem, 0, len(arr))
		hasExplicitPref := false
		for _, m := range arr {
			if m == nil {
				continue
			}
			id := firstNonEmptyStr(m, "id", "file", "dictId", "key", "name")
			if id == "" {
				continue
			}
			name := firstNonEmptyStr(m, "name", "title", "bookname", "label", "id", "file")
			if name == "" {
				name = id
			}
			pref, _ := m["preferred"].(bool)
			if !pref {
				pref, _ = m["isPreferred"].(bool)
			}
			if !pref {
				pref, _ = m["active"].(bool)
			}
			if pref {
				hasExplicitPref = true
			}
			var size int64
			if s, ok := m["size"].(float64); ok && s > 0 {
				size = int64(s)
			}
			out = append(out, NativeDictItem{
				ID:        id,
				Name:      name,
				Format:    firstNonEmptyStr(m, "format", "type", "kind"),
				Entries:   readIntField(m, "count", "entries", "wordCount"),
				Size:      size,
				Preferred: pref,
			})
		}
		if isInstalled && len(out) > 0 && !hasExplicitPref {
			out[0].Preferred = true
		}
		return out
	}

	if trimmed[0] == '[' {
		var arr []map[string]any
		if json.Unmarshal(trimmed, &arr) == nil {
			return parseSlice(arr)
		}
		return nil
	}

	var doc map[string]any
	if json.Unmarshal(trimmed, &doc) != nil || doc == nil {
		return nil
	}
	for _, key := range []string{"items", "dictionaries", "installed", "dicts"} {
		if rawArr, ok := doc[key].([]any); ok {
			arr := make([]map[string]any, 0, len(rawArr))
			for _, el := range rawArr {
				if m, ok := el.(map[string]any); ok && m != nil {
					arr = append(arr, m)
				}
			}
			return parseSlice(arr)
		}
	}
	return nil
}

func listPendingNativeDictFiles(root string) []string {
	dir := nativeDictInboxDir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	var out []string
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") || isJunkSyncName(name) {
			continue
		}
		if ent.IsDir() {
			out = append(out, name+"/")
		} else {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func computePendingDictNames(candidates, installed []NativeDictItem) []string {
	if len(candidates) == 0 {
		return []string{}
	}
	instIDs := make(map[string]bool, len(installed))
	instNames := make(map[string]bool, len(installed))
	for _, it := range installed {
		if it.ID != "" {
			instIDs[it.ID] = true
		}
		if it.Name != "" {
			instNames[strings.ToLower(strings.TrimSpace(it.Name))] = true
		}
	}
	var pending []string
	for _, c := range candidates {
		if c.ID != "" && instIDs[c.ID] {
			continue
		}
		lowName := strings.ToLower(strings.TrimSpace(c.Name))
		if lowName != "" && instNames[lowName] {
			continue
		}
		label := strings.TrimSpace(c.Name)
		if label == "" {
			label = c.ID
		}
		if label != "" {
			pending = append(pending, label)
		}
	}
	return pending
}

func readStarDictBookname(ifoPath string) string {
	f, err := os.Open(ifoPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 64*1024))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if idx := strings.IndexByte(line, '='); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:idx]), "bookname") {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	return ""
}

func resolveInstalledNativeDicts(root string, workerRaw []byte) []NativeDictItem {
	if len(workerRaw) > 0 {
		if items := parseNativeDictItemsFromJSON(workerRaw, true); len(items) > 0 {
			return items
		}
	}
	if b, err := os.ReadFile(nativeDictIndexPath(root)); err == nil {
		if items := parseNativeDictItemsFromJSON(b, true); items != nil {
			return items
		}
	}
	return nil
}

func filterPendingFilesAgainstInstalled(inboxDir string, rawFiles []string, installed []NativeDictItem) []string {
	if len(rawFiles) == 0 {
		return []string{}
	}
	instNames := make(map[string]bool, len(installed)*2)
	for _, it := range installed {
		if n := strings.ToLower(strings.TrimSpace(it.Name)); n != "" {
			instNames[n] = true
		}
		if id := strings.ToLower(strings.TrimSpace(it.ID)); id != "" {
			instNames[id] = true
		}
	}
	stemBooknames := make(map[string]string)
	if inboxDir != "" {
		if entries, err := os.ReadDir(inboxDir); err == nil {
			for _, ent := range entries {
				if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".ifo") {
					continue
				}
				if stem := starDictBaseStem(ent.Name()); stem != "" {
					if bn := strings.ToLower(readStarDictBookname(filepath.Join(inboxDir, ent.Name()))); bn != "" {
						stemBooknames[stem] = bn
					}
				}
			}
		}
	}
	var out []string
	for _, f := range rawFiles {
		base := strings.TrimSuffix(f, "/")
		baseNoExt := strings.TrimSuffix(base, filepath.Ext(base))
		if instNames[strings.ToLower(base)] || instNames[strings.ToLower(baseNoExt)] {
			continue
		}
		if stem := starDictBaseStem(base); stem != "" {
			if bn := stemBooknames[stem]; bn != "" && instNames[bn] {
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

func readNativeDictStatus(root string, workerRaw []byte, pendingOverride []string) NativeDictStatus {
	supported := isLegadoAtLeast(root, 0, 7, 0)
	st := NativeDictStatus{
		OK:            true,
		Supported:     supported,
		LegadoRunning: isLegadoRunningFn(),
		Items:         []NativeDictItem{},
		PendingFiles:  []string{},
		InboxEntries:  []NativeDictInboxEntry{},
	}
	if !supported {
		return st
	}
	st.InboxEntries = listNativeDictInboxEntries(root)
	if len(workerRaw) > 0 {
		if items := parseNativeDictItemsFromJSON(workerRaw, true); items != nil {
			st.Items = items
		}
	}
	if len(st.Items) == 0 {
		if b, err := os.ReadFile(nativeDictIndexPath(root)); err == nil {
			if items := parseNativeDictItemsFromJSON(b, true); items != nil {
				st.Items = items
			}
		}
	}
	if pendingOverride != nil {
		st.PendingFiles = pendingOverride
	} else {
		st.PendingFiles = filterPendingFilesAgainstInstalled(nativeDictInboxDir(root), listPendingNativeDictFiles(root), st.Items)
	}
	return st
}

func (a *App) indexPendingNativeDictsLocked(ctx context.Context, reimportIfSingle bool) ([]NativeDictItem, []string, int, error) {
	_ = os.MkdirAll(nativeDictInboxDir(a.root), 0o755)
	browseRaw, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op":     "dictionary",
		"action": "browse",
		"id":     "",
	}, 30*time.Second)
	if err != nil {
		return nil, nil, 0, err
	}
	candidates := parseNativeDictItemsFromJSON(browseRaw, false)

	listRaw, listErr := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op":     "dictionary",
		"action": "list",
		"id":     "",
	}, 20*time.Second)
	var installed []NativeDictItem
	if listErr == nil {
		installed = parseNativeDictItemsFromJSON(listRaw, true)
	} else if b, err := os.ReadFile(nativeDictIndexPath(a.root)); err == nil {
		installed = parseNativeDictItemsFromJSON(b, true)
	}

	instIDs := make(map[string]bool, len(installed))
	for _, it := range installed {
		if it.ID != "" {
			instIDs[it.ID] = true
		}
	}

	imported := 0
	var lastImportRaw []byte
	for _, cand := range candidates {
		if cand.ID == "" || instIDs[cand.ID] {
			continue
		}
		impRaw, impErr := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
			"op":     "dictionary",
			"action": "import",
			"id":     cand.ID,
		}, 120*time.Second)
		if impErr != nil {
			return nil, nil, imported, impErr
		}
		lastImportRaw = impRaw
		imported++
	}
	if imported == 0 && reimportIfSingle && len(candidates) == 1 && candidates[0].ID != "" {
		impRaw, impErr := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
			"op":     "dictionary",
			"action": "import",
			"id":     candidates[0].ID,
		}, 120*time.Second)
		if impErr != nil {
			return nil, nil, 0, impErr
		}
		lastImportRaw = impRaw
		imported++
	}

	if imported > 0 {
		if refreshed, refErr := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
			"op":     "dictionary",
			"action": "list",
			"id":     "",
		}, 20*time.Second); refErr == nil {
			if parsed := parseNativeDictItemsFromJSON(refreshed, true); parsed != nil {
				installed = parsed
			}
		} else if len(lastImportRaw) > 0 {
			if parsed := parseNativeDictItemsFromJSON(lastImportRaw, true); parsed != nil {
				installed = parsed
			}
		}
	}

	pending := computePendingDictNames(candidates, installed)
	return installed, pending, imported, nil
}

func (a *App) handleDictionaryNative(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	if !isLegadoAtLeast(a.root, 0, 7, 0) {
		writeJSON(w, http.StatusOK, NativeDictStatus{
			OK:           true,
			Supported:    false,
			Items:        []NativeDictItem{},
			PendingFiles: []string{},
			InboxEntries: []NativeDictInboxEntry{},
		})
		return
	}

	var workerRaw []byte
	var pendingOverride []string
	if r.URL.Query().Get("refresh") == "1" && !checkLiveDictGuard(a.root).Blocked {
		_ = os.MkdirAll(nativeDictInboxDir(a.root), 0o755)
		if err := a.acquireOpLock(r.Context(), 2*time.Second); err == nil {
			raw, opErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
				"op":     "dictionary",
				"action": "list",
				"id":     "",
			}, 20*time.Second)
			if opErr == nil {
				workerRaw = raw
			}
			browseRaw, browseErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
				"op":     "dictionary",
				"action": "browse",
				"id":     "",
			}, 20*time.Second)
			a.opMu.Unlock()
			if browseErr == nil {
				installed := parseNativeDictItemsFromJSON(workerRaw, true)
				if len(installed) == 0 {
					if b, err := os.ReadFile(nativeDictIndexPath(a.root)); err == nil {
						installed = parseNativeDictItemsFromJSON(b, true)
					}
				}
				candidates := parseNativeDictItemsFromJSON(browseRaw, false)
				pendingOverride = computePendingDictNames(candidates, installed)
			}
		}
	}
	writeJSON(w, http.StatusOK, readNativeDictStatus(a.root, workerRaw, pendingOverride))
}

func isAllowedNativeDictUpload(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, ext := range []string{".ifo", ".idx", ".dict", ".dz", ".syn", ".tsv", ".tab", ".txt", ".u8", ".zip", ".gz"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

func isStarDictSidecarOnly(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, ext := range []string{".idx.gz", ".dict.dz", ".syn", ".idx", ".dict", ".dz"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

func starDictBaseStem(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	low := strings.ToLower(base)
	for _, ext := range []string{".idx.gz", ".dict.dz", ".ifo", ".idx", ".dict", ".dz", ".syn"} {
		if strings.HasSuffix(low, ext) {
			return strings.ToLower(base[:len(base)-len(ext)])
		}
	}
	return ""
}

func cleanupStarDictSiblings(inboxDir, name string) {
	stem := starDictBaseStem(name)
	if stem == "" {
		return
	}
	entries, err := os.ReadDir(inboxDir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		if starDictBaseStem(ent.Name()) == stem {
			_ = os.Remove(filepath.Join(inboxDir, ent.Name()))
		}
	}
}

func cleanupInstalledStarDictInInbox(inboxDir string, installed []NativeDictItem) {
	if inboxDir == "" || len(installed) == 0 {
		return
	}
	instKeys := make(map[string]bool, len(installed)*2)
	for _, it := range installed {
		if n := strings.ToLower(strings.TrimSpace(it.Name)); n != "" {
			instKeys[n] = true
		}
		if id := strings.ToLower(strings.TrimSpace(it.ID)); id != "" {
			instKeys[id] = true
		}
	}
	entries, err := os.ReadDir(inboxDir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		low := strings.ToLower(name)
		if strings.HasSuffix(low, ".ifo") {
			stem := starDictBaseStem(name)
			bn := strings.ToLower(readStarDictBookname(filepath.Join(inboxDir, name)))
			if (stem != "" && instKeys[stem]) || (bn != "" && instKeys[bn]) {
				cleanupStarDictSiblings(inboxDir, name)
			}
			continue
		}
		if isPlainDictZipEntry(name) {
			baseNoExt := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
			if instKeys[low] || instKeys[baseNoExt] {
				_ = os.Remove(filepath.Join(inboxDir, name))
			}
		}
	}
}

func isStarDictZipEntry(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, ext := range []string{".ifo", ".idx", ".idx.gz", ".dict", ".dict.dz", ".dz", ".syn"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

func isPlainDictZipEntry(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, ext := range []string{".tsv", ".tab", ".txt", ".u8"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

func extractNativeDictZipFlatSafe(zipPath, inboxDir string) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("无法打开词典压缩包: %w", err)
	}
	defer zr.Close()

	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		return nil, err
	}
	cleanInbox := filepath.Clean(inboxDir)

	hasIfo := false
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := strings.TrimLeft(strings.TrimPrefix(filepath.ToSlash(f.Name), "./"), "/")
		if rel == "" || isAppleDoubleOrMeta(rel) || isJunkSyncPath(rel) {
			continue
		}
		base := sanitizeUploadFilename(filepath.Base(rel))
		if strings.HasPrefix(base, ".") {
			continue
		}
		if strings.HasSuffix(strings.ToLower(base), ".ifo") {
			hasIfo = true
			break
		}
	}

	var extracted []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := strings.TrimLeft(strings.TrimPrefix(filepath.ToSlash(f.Name), "./"), "/")
		if rel == "" || isAppleDoubleOrMeta(rel) || isJunkSyncPath(rel) {
			continue
		}
		cleanRel := filepath.Clean(filepath.FromSlash(rel))
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			return extracted, fmt.Errorf("压缩包包含非法路径: %s", rel)
		}
		safeBase := sanitizeUploadFilename(filepath.Base(cleanRel))
		if safeBase == "" || safeBase == "." || safeBase == ".." || strings.HasPrefix(safeBase, ".") {
			continue
		}
		if hasIfo {
			if !isStarDictZipEntry(safeBase) {
				continue
			}
		} else if !isPlainDictZipEntry(safeBase) {
			continue
		}
		target := filepath.Join(cleanInbox, safeBase)
		if !isWithinRealRoot(cleanInbox, target) {
			return extracted, fmt.Errorf("压缩包包含越界路径: %s", rel)
		}
		if err := extractZipEntryToFile(f, target); err != nil {
			return extracted, err
		}
		extracted = append(extracted, target)
	}
	if len(extracted) == 0 {
		return nil, fmt.Errorf("压缩包内未找到有效的词典文件（需要 .ifo/.idx/.dict 或 TSV/TXT/U8）")
	}
	return extracted, nil
}

func (a *App) handleDictionaryNativeUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	if !isLegadoAtLeast(a.root, 0, 7, 0) {
		writeJSONError(w, http.StatusBadRequest, "原生离线词典功能需要开源阅读 0.7.0+")
		return
	}

	inboxDir := nativeDictInboxDir(a.root)
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxDictUploadBytes)
	tmpUpload := filepath.Join(inboxDir, fmt.Sprintf(".native-dict-%d.tmp", time.Now().UnixNano()))
	origName, _, err := streamUploadToFile(r, tmpUpload)
	if err != nil {
		_ = os.Remove(tmpUpload)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	safeName := sanitizeUploadFilename(origName)
	if safeName == "" || !isAllowedNativeDictUpload(safeName) {
		_ = os.Remove(tmpUpload)
		writeJSONError(w, http.StatusBadRequest, "仅支持 StarDict（.ifo/.idx/.dict/.dz/.syn/.zip）或 TSV/TXT 词典文件")
		return
	}

	stageOnly := r.URL.Query().Get("stageOnly") == "1"
	commitBatch := r.URL.Query().Get("commitBatch") == "1"

	var createdPaths []string
	if strings.EqualFold(filepath.Ext(safeName), ".zip") {
		paths, err := extractNativeDictZipFlatSafe(tmpUpload, inboxDir)
		_ = os.Remove(tmpUpload)
		if err != nil {
			for _, p := range paths {
				_ = os.Remove(p)
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		createdPaths = paths
	} else {
		dstPath := filepath.Join(inboxDir, safeName)
		if err := os.Rename(tmpUpload, dstPath); err != nil {
			_ = os.Remove(tmpUpload)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		createdPaths = []string{dstPath}
	}

	cleanupCreated := func() {
		for _, p := range createdPaths {
			_ = os.Remove(p)
		}
	}

	staged := true
	msg := "词典文件已上传到收件箱，稍后点击「索引」即可生效"
	var stOverride *NativeDictStatus
	if stageOnly || (!commitBatch && !strings.EqualFold(filepath.Ext(safeName), ".zip") && isStarDictSidecarOnly(safeName)) {
		msg = "已暂存词典配套文件到收件箱，补齐后可自动或手动索引"
	} else if guard := checkLiveDictGuard(a.root); guard.Blocked {
		msg = guard.Reason + "（已暂存收件箱，退出开源阅读后点「索引」即可生效）"
	} else if err := a.acquireOpLock(r.Context(), 2*time.Second); err == nil {
		installed, pending, imported, idxErr := a.indexPendingNativeDictsLocked(r.Context(), true)
		a.opMu.Unlock()
		if idxErr != nil {
			if !commitBatch {
				cleanupCreated()
			}
			a.invalidateStatusCache()
			writeNativeDictWorkerError(w, a.root, idxErr)
			return
		}
		if imported == 0 && len(installed) == 0 {
			if !commitBatch {
				cleanupCreated()
			}
			a.invalidateStatusCache()
			errMsg := "未识别到可索引词典，已自动清理上传文件"
			if commitBatch {
				errMsg = "未识别到可索引词典，请检查配套文件是否完整"
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":     false,
				"error":  errMsg,
				"status": readNativeDictStatus(a.root, nil, nil),
			})
			return
		}
		cleanupCreated()
		if commitBatch || strings.HasSuffix(strings.ToLower(safeName), ".ifo") || isStarDictSidecarOnly(safeName) {
			cleanupStarDictSiblings(inboxDir, safeName)
		}
		if commitBatch || imported > 0 {
			cleanupInstalledStarDictInInbox(inboxDir, installed)
		}
		staged = false
		if imported > 0 {
			msg = fmt.Sprintf("已上传并完成 %d 本词典索引", imported)
		} else {
			msg = "词典已完成索引"
		}
		if installed == nil {
			installed = []NativeDictItem{}
		}
		if pending == nil {
			pending = []string{}
		}
		stOverride = &NativeDictStatus{
			OK:            true,
			Supported:     true,
			LegadoRunning: isLegadoRunningFn(),
			Items:         installed,
			PendingFiles:  pending,
			InboxEntries:  listNativeDictInboxEntries(a.root),
		}
	}

	a.invalidateStatusCache()
	var st NativeDictStatus
	if stOverride != nil {
		st = *stOverride
	} else {
		st = readNativeDictStatus(a.root, nil, nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"staged":  staged,
		"message": msg,
		"status":  st,
	})
}

func (a *App) handleDictionaryNativeAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	if !isLegadoAtLeast(a.root, 0, 7, 0) {
		writeJSONError(w, http.StatusBadRequest, "原生离线词典功能需要开源阅读 0.7.0+")
		return
	}
	if guard := checkLiveDictGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	var req struct {
		Action string `json:"action"`
		ID     string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	id := strings.TrimSpace(req.ID)
	if action == "import" && id == "" {
		action = "auto"
	}
	switch action {
	case "auto":
		_ = os.MkdirAll(nativeDictInboxDir(a.root), 0o755)
	case "import", "prefer", "remove":
		if id == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少词典 ID")
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的词典操作: "+action)
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	if action == "auto" {
		installed, pending, imported, idxErr := a.indexPendingNativeDictsLocked(r.Context(), false)
		if idxErr != nil {
			writeNativeDictWorkerError(w, a.root, idxErr)
			return
		}
		if imported == 0 && len(installed) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":     false,
				"error":  "收件箱中未找到可索引词典，请确认文件直接放在收件箱（不支持子目录）或删除无效文件",
				"status": readNativeDictStatus(a.root, nil, nil),
			})
			return
		}
		if imported > 0 {
			cleanupInstalledStarDictInInbox(nativeDictInboxDir(a.root), installed)
		}
		a.invalidateStatusCache()
		msg := "收件箱中的词典均已建立索引"
		if imported > 0 {
			msg = fmt.Sprintf("已完成 %d 本词典索引", imported)
		}
		if installed == nil {
			installed = []NativeDictItem{}
		}
		if pending == nil {
			pending = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"action":  action,
			"message": msg,
			"status": NativeDictStatus{
				OK:            true,
				Supported:     true,
				LegadoRunning: false,
				Items:         installed,
				PendingFiles:  pending,
				InboxEntries:  listNativeDictInboxEntries(a.root),
			},
		})
		return
	}

	timeout := 30 * time.Second
	if action == "import" {
		timeout = 120 * time.Second
	}
	raw, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":     "dictionary",
		"action": action,
		"id":     id,
	}, timeout)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var pendingOverride []string
	if browseRaw, browseErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":     "dictionary",
		"action": "browse",
		"id":     "",
	}, 20*time.Second); browseErr == nil {
		installed := resolveInstalledNativeDicts(a.root, raw)
		pendingOverride = computePendingDictNames(parseNativeDictItemsFromJSON(browseRaw, false), installed)
	}

	a.invalidateStatusCache()
	msg := "操作已完成"
	switch action {
	case "import":
		msg = "已完成离线词典索引"
	case "prefer":
		msg = "已设为优先词典"
	case "remove":
		msg = "已移除原生词典"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"action":  action,
		"message": msg,
		"status":  readNativeDictStatus(a.root, raw, pendingOverride),
	})
}

func (a *App) handleDictionaryNativeInbox(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 DELETE")
		return
	}
	a.touchActivity()
	if !isLegadoAtLeast(a.root, 0, 7, 0) {
		writeJSONError(w, http.StatusBadRequest, "原生离线词典功能需要开源阅读 0.7.0+")
		return
	}

	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\") {
		writeJSONError(w, http.StatusBadRequest, "无效的文件名")
		return
	}

	inboxDir := nativeDictInboxDir(a.root)
	cleanInbox := filepath.Clean(inboxDir)
	target := filepath.Join(cleanInbox, name)
	if !isWithinRealRoot(cleanInbox, target) {
		writeJSONError(w, http.StatusBadRequest, "非法路径")
		return
	}
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		writeJSONError(w, http.StatusNotFound, "文件不存在")
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if err := os.RemoveAll(target); err != nil {
		a.opMu.Unlock()
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("删除失败: %v", err))
		return
	}

	var workerRaw []byte
	var pendingOverride []string
	if !checkLiveDictGuard(a.root).Blocked {
		if raw, opErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
			"op":     "dictionary",
			"action": "list",
			"id":     "",
		}, 20*time.Second); opErr == nil {
			workerRaw = raw
		}
		if browseRaw, browseErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
			"op":     "dictionary",
			"action": "browse",
			"id":     "",
		}, 20*time.Second); browseErr == nil {
			installed := resolveInstalledNativeDicts(a.root, workerRaw)
			pendingOverride = computePendingDictNames(parseNativeDictItemsFromJSON(browseRaw, false), installed)
		}
	}
	a.opMu.Unlock()

	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "已删除收件箱文件",
		"status":  readNativeDictStatus(a.root, workerRaw, pendingOverride),
	})
}

func readVocabularyItems(root string) ([]VocabularyItem, error) {
	// Kindle-Legado passes data/source-state to the reader. Only fall back
	// when the native directory is missing, so deleted words stay deleted.
	data := filepath.Join(root, "kindle-legado", "data")
	native := filepath.Join(data, "source-state", "vocabulary")
	dir := native
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		dir = filepath.Join(data, "vocabulary")
	}
	merged := make(map[string]VocabularyItem)
	var invalid bool
	addItem := func(it VocabularyItem, ext string) {
		it.Term = strings.TrimSpace(it.Term)
		if it.Term == "" {
			invalid = true
			return
		}
		// The reader stores the same JSON record under both extensions.
		it.Mastered = ext == ".done" || it.Mastered
		it.Meaning = strings.TrimSpace(it.Meaning)
		it.Book = strings.TrimSpace(it.Book)
		it.Example = strings.TrimSpace(it.Example)
		if it.Hits <= 0 {
			it.Hits = 1
		}
		if prev, ok := merged[it.Term]; ok {
			prev.Revision = "" // A merged row is not a single editable native record.
			prev.Mastered = prev.Mastered || it.Mastered
			if it.Hits > prev.Hits {
				prev.Hits = it.Hits
			}
			if prev.Meaning == "" {
				prev.Meaning = it.Meaning
			}
			if prev.Book == "" {
				prev.Book = it.Book
			}
			if prev.Example == "" {
				prev.Example = it.Example
			}
			merged[it.Term] = prev
			return
		}
		merged[it.Term] = it
	}

	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if path == dir && !entry.IsDir() {
			return errors.New("invalid vocabulary directory")
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || isJunkSyncName(name) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if !entry.Type().IsRegular() || (ext != ".json" && ext != ".jsonl" && ext != ".done") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			// A word can be renamed between listing and reading it.
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) == 0 {
			return nil
		}
		if trimmed[0] == '[' {
			var arr []VocabularyItem
			if json.Unmarshal(trimmed, &arr) != nil {
				invalid = true
				return nil
			}
			for _, it := range arr {
				it.Revision = ""
				addItem(it, ext)
			}
			return nil
		}
		var single VocabularyItem
		if ext != ".jsonl" && json.Unmarshal(trimmed, &single) == nil {
			single.Revision = ""
			if filepath.Dir(path) == native && single.Term == strings.TrimSpace(single.Term) &&
				name == vocabFilename(single.Term, ext == ".done") && !single.Mastered && len(raw) <= maxVocabRecord {
				single.Revision = vocabRevision(raw)
			}
			addItem(single, ext)
			return nil
		}
		scanner := bufio.NewScanner(bytes.NewReader(trimmed))
		scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var item VocabularyItem
			if json.Unmarshal(line, &item) != nil {
				invalid = true
				continue
			}
			item.Revision = ""
			addItem(item, ext)
		}
		if scanner.Err() != nil {
			invalid = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if invalid && len(merged) == 0 {
		return nil, errors.New("invalid vocabulary records")
	}

	out := make([]VocabularyItem, 0, len(merged))
	for _, it := range merged {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Hits != out[j].Hits {
			return out[i].Hits > out[j].Hits
		}
		return out[i].Term < out[j].Term
	})
	return out, nil
}

func (a *App) handleVocabulary(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.editVocabulary(w, r)
		return
	}
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
		return
	}
	items, err := readVocabularyItems(a.root)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "生词本读取失败")
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "txt":
		var b strings.Builder
		for _, it := range items {
			b.WriteString(it.Term)
			if it.Meaning != "" {
				b.WriteByte('\t')
				b.WriteString(it.Meaning)
			}
			if it.Book != "" {
				b.WriteString("\t[")
				b.WriteString(it.Book)
				b.WriteByte(']')
			}
			fmt.Fprintf(&b, "\t%s\n", it.statusLabel())
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="vocabulary.txt"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, b.String())
		return
	case "csv":
		var buf bytes.Buffer
		buf.Write([]byte{0xEF, 0xBB, 0xBF})
		cw := csv.NewWriter(&buf)
		_ = cw.Write([]string{"词条", "释义", "来源书籍", "例句", "查询次数", "状态"})
		for _, it := range items {
			_ = cw.Write([]string{it.Term, it.Meaning, it.Book, it.Example, fmt.Sprintf("%d", it.Hits), it.statusLabel()})
		}
		cw.Flush()
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="vocabulary.csv"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
		return
	case "md":
		var b strings.Builder
		b.WriteString("# 生词本\n\n")
		for _, it := range items {
			b.WriteString("- **")
			b.WriteString(it.Term)
			b.WriteString("**")
			if it.Hits > 1 {
				b.WriteString(fmt.Sprintf("（%d 次）", it.Hits))
			}
			if it.Meaning != "" {
				b.WriteString("：")
				b.WriteString(it.Meaning)
			}
			if it.Book != "" {
				b.WriteString(" — *")
				b.WriteString(it.Book)
				b.WriteString("*")
			}
			fmt.Fprintf(&b, " · %s\n", it.statusLabel())
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="vocabulary.md"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, b.String())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"supported": isLegadoAtLeast(a.root, 0, 7, 0),
		"total":     len(items),
		"items":     items,
	})
}

// Native records use the UTF-8 bytes of the term as a lowercase hex basename.
// Only the suffix changes when the reader toggles mastery.
const maxVocabRecord = 32 << 10

func vocabFilename(term string, mastered bool) string {
	ext := ".json"
	if mastered {
		ext = ".done"
	}
	return fmt.Sprintf("%x%s", term, ext)
}

func vocabRevision(raw []byte) string {
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("%x", sum[:16])
}

type vocabularyEdit struct {
	Term     string `json:"term"`
	Revision string `json:"revision"`
	Mastered bool   `json:"mastered"`
	Action   string `json:"action"`
}

func (a *App) editVocabulary(w http.ResponseWriter, r *http.Request) {
	var req vocabularyEdit
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil ||
		req.Term == "" || len(req.Term) > 80 || req.Term != strings.TrimSpace(req.Term) ||
		len(req.Revision) != 32 || !(req.Action == "remove" || req.Action == "master" && !req.Mastered || req.Action == "review" && req.Mastered) {
		writeJSONError(w, http.StatusBadRequest, "无效的生词操作")
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()
	if !isLegadoAtLeast(a.root, 0, 7, 0) {
		writeJSONError(w, http.StatusBadRequest, "需要开源阅读 0.7.0 或更高版本")
		return
	}
	if guard := checkLiveDictGuard(a.root); guard.Blocked {
		writeJSONError(w, http.StatusConflict, guard.Reason)
		return
	}
	conflict := func() {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": "vocabulary_changed", "error": "词条已变化，请刷新后再试"})
	}
	// No client paths, symlinks, legacy collections or cross-directory moves.
	dir := a.root
	for _, part := range []string{"kindle-legado", "data", "source-state", "vocabulary"} {
		dir = filepath.Join(dir, part)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			conflict()
			return
		}
	}
	src := filepath.Join(dir, vocabFilename(req.Term, req.Mastered))
	dst := filepath.Join(dir, vocabFilename(req.Term, !req.Mastered))
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxVocabRecord {
		conflict()
		return
	}
	raw, err := os.ReadFile(src)
	var record VocabularyItem
	if err != nil || vocabRevision(raw) != req.Revision ||
		json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}), &record) != nil || record.Term != req.Term {
		conflict()
		return
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		conflict()
		return
	}
	if req.Action == "remove" {
		err = os.Remove(src)
	} else {
		err = os.Rename(src, dst)
	}
	if err != nil {
		writeJSONError(w, http.StatusConflict, "操作未完成，请刷新后再试")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
