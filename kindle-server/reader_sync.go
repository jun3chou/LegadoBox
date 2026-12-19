package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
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

// ReaderChapterMeta represents a chapter entry aligned with kindle-legado's epub.json / index.json.
type ReaderChapterMeta struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	Path   string `json:"path,omitempty"`
	Start  *int64 `json:"start,omitempty"`
	End    *int64 `json:"end,omitempty"`
	Length int64  `json:"length,omitempty"`
}

// ReaderProgressState represents reading progress for a local book.
type ReaderProgressState struct {
	Chapter      string `json:"chapter"`
	ChapterIndex int    `json:"chapterIndex"`
	Offset       int64  `json:"offset"`
	Context      string `json:"context,omitempty"`
	Finished     bool   `json:"finished,omitempty"`
	UpdatedAt    int64  `json:"updatedAt,omitempty"`
}

// ReaderAnnotationItem represents a synced highlight, note, or bookmark.
type ReaderAnnotationItem struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Chapter   string `json:"chapter,omitempty"`
	Quote     string `json:"quote,omitempty"`
	Note      string `json:"note,omitempty"`
	Start     int64  `json:"start,omitempty"`
	End       int64  `json:"end,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
}

func resolveLocalReaderBook(root, bookID string) (ShelfBook, string, string, string, error) {
	bookID = strings.TrimSpace(bookID)
	if bookID == "" {
		return ShelfBook{}, "", "", "", fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	shelf := ReadLegadoShelf(root)
	var target *ShelfBook
	for i := range shelf {
		if shelf[i].ID == bookID {
			cp := shelf[i]
			target = &cp
			break
		}
	}
	if target == nil {
		return ShelfBook{}, "", "", "", fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}
	if !target.IsLocal || !target.HasLocalFile || !strings.HasPrefix(target.BookURL, "local://") {
		return ShelfBook{}, "", "", "", fmt.Errorf("%w: 仅支持已下载到本地的书籍", ErrShelfBadInput)
	}
	if target.PageMode {
		return ShelfBook{}, "", "", "", fmt.Errorf("%w: 暂不支持固定版式或 PDF 书籍的手机阅读", ErrShelfBadInput)
	}
	hash := sanitizeUploadFilename(strings.TrimPrefix(target.BookURL, "local://"))
	if hash == "" {
		return ShelfBook{}, "", "", "", fmt.Errorf("%w: 书籍本地目录无效", ErrShelfBadInput)
	}
	bDir := filepath.Join(root, "kindle-legado", "data", "books", hash)
	if epubPath := findLocalEpubFile(bDir); epubPath != "" {
		return *target, bDir, epubPath, "epub", nil
	}
	if txtPath := findLocalTxtFile(bDir); txtPath != "" {
		return *target, bDir, txtPath, "txt", nil
	}
	return ShelfBook{}, "", "", "", fmt.Errorf("%w: 手机端暂仅支持流式 EPUB 和 TXT 格式", ErrShelfBadInput)
}

func readLocalReaderChapters(bDir string) []ReaderChapterMeta {
	for _, name := range []string{"epub.json", "index.json"} {
		b, err := os.ReadFile(filepath.Join(bDir, name))
		if err != nil {
			continue
		}
		var doc struct {
			Chapters []rawBookChapterMeta `json:"chapters"`
		}
		if json.Unmarshal(b, &doc) == nil && len(doc.Chapters) > 0 {
			out := make([]ReaderChapterMeta, len(doc.Chapters))
			for i, ch := range doc.Chapters {
				length := ch.Length
				if length <= 0 {
					length = ch.ByteLength
				}
				if length <= 0 {
					length = ch.Size
				}
				if length <= 0 && ch.Start != nil && ch.End != nil && *ch.End > *ch.Start {
					length = *ch.End - *ch.Start
				}
				out[i] = ReaderChapterMeta{
					Index:  i,
					Title:  strings.TrimSpace(ch.Title),
					Path:   strings.TrimSpace(ch.Path),
					Start:  ch.Start,
					End:    ch.End,
					Length: length,
				}
			}
			return out
		}
	}
	return []ReaderChapterMeta{}
}

func readReaderProgressState(root, bookID string) ReaderProgressState {
	safeID := sanitizeUploadFilename(bookID)
	if safeID == "" {
		return ReaderProgressState{}
	}
	p := filepath.Join(root, "kindle-legado", "data", "progress", safeID+".json")
	st, err := os.Stat(p)
	if err != nil {
		return ReaderProgressState{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ReaderProgressState{}
	}
	var raw struct {
		Chapter         string `json:"chapter"`
		Offset          int64  `json:"offset"`
		Context         string `json:"context"`
		FinishedChapter string `json:"finishedChapter"`
		UpdatedAt       int64  `json:"updatedAt"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return ReaderProgressState{}
	}
	idx, ok := parseLocalChapterIndex(raw.Chapter)
	if !ok {
		idx = 0
	}
	upd := raw.UpdatedAt
	if upd <= 0 {
		upd = st.ModTime().Unix()
	}
	return ReaderProgressState{
		Chapter:      strings.TrimSpace(raw.Chapter),
		ChapterIndex: idx,
		Offset:       raw.Offset,
		Context:      strings.TrimSpace(raw.Context),
		Finished:     strings.TrimSpace(raw.FinishedChapter) != "",
		UpdatedAt:    upd,
	}
}

func annotationStableID(kind, chapter string, start, end int64, quote string) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%s|%d|%d|%s", kind, chapter, start, end, strings.TrimSpace(quote))))
	return "k_" + hex.EncodeToString(h[:8])
}

func readReaderAnnotations(root, safeID string) []ReaderAnnotationItem {
	if safeID == "" {
		return []ReaderAnnotationItem{}
	}
	b, err := readBookAnnotationsFile(root, safeID)
	if err != nil {
		return []ReaderAnnotationItem{}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return []ReaderAnnotationItem{}
	}
	var rawList []map[string]any
	if trimmed[0] == '[' {
		_ = json.Unmarshal(trimmed, &rawList)
	} else {
		var obj map[string]any
		if json.Unmarshal(trimmed, &obj) == nil && obj != nil {
			if arr, ok := obj["items"].([]any); ok {
				for _, it := range arr {
					if m, ok := it.(map[string]any); ok {
						rawList = append(rawList, m)
					}
				}
			}
		}
	}
	if len(rawList) == 0 {
		// Fall back to existing parser for bookmarks/highlights/notes split objects.
		parsed := parseRawAnnotationItems(b)
		out := make([]ReaderAnnotationItem, 0, len(parsed))
		for _, r := range parsed {
			kind, quote, note := classifyAnnotationKind(r)
			start := r.Start
			if start == 0 && r.Offset > 0 {
				start = r.Offset
			}
			end := r.End
			chap := strings.TrimSpace(r.Chapter)
			out = append(out, ReaderAnnotationItem{
				ID:      annotationStableID(kind, chap, start, end, quote),
				Kind:    kind,
				Chapter: chap,
				Quote:   quote,
				Note:    note,
				Start:   start,
				End:     end,
			})
		}
		return out
	}

	out := make([]ReaderAnnotationItem, 0, len(rawList))
	for _, m := range rawList {
		raw := rawAnnotationEntry{}
		if v, ok := m["kind"].(string); ok {
			raw.Kind = v
		}
		if v, ok := m["type"].(string); ok {
			raw.Type = v
		}
		if v, ok := m["chapter"].(string); ok {
			raw.Chapter = v
		}
		if v, ok := m["quote"].(string); ok {
			raw.Quote = v
		}
		if v, ok := m["text"].(string); ok {
			raw.Text = v
		}
		if v, ok := m["note"].(string); ok {
			raw.Note = v
		}
		if v, ok := m["comment"].(string); ok {
			raw.Comment = v
		}
		if v, ok := jsonInt64Val(m["start"]); ok {
			raw.Start = v
		}
		if v, ok := jsonInt64Val(m["end"]); ok {
			raw.End = v
		}
		if v, ok := jsonInt64Val(m["offset"]); ok {
			raw.Offset = v
		}
		kind, quote, note := classifyAnnotationKind(raw)
		start := raw.Start
		if start == 0 && raw.Offset > 0 {
			start = raw.Offset
		}
		chap := strings.TrimSpace(raw.Chapter)
		id, _ := m["id"].(string)
		id = strings.TrimSpace(id)
		if id == "" {
			id = annotationStableID(kind, chap, start, raw.End, quote)
		}
		upd, _ := jsonInt64Val(m["updatedAt"])
		out = append(out, ReaderAnnotationItem{
			ID:        id,
			Kind:      kind,
			Chapter:   chap,
			Quote:     quote,
			Note:      note,
			Start:     start,
			End:       raw.End,
			UpdatedAt: upd,
		})
	}
	return out
}

func formatFileETag(st os.FileInfo) string {
	return fmt.Sprintf("\"%d-%d\"", st.Size(), st.ModTime().UnixNano())
}

func etagMatches(headerVal, targetETag string) bool {
	if strings.TrimSpace(headerVal) == "" || targetETag == "" {
		return false
	}
	for _, part := range strings.Split(headerVal, ",") {
		tag := strings.TrimSpace(part)
		tag = strings.TrimPrefix(tag, "W/")
		if tag == "*" || tag == targetETag {
			return true
		}
	}
	return false
}

func (a *App) handleReaderBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	book, bDir, filePath, format, err := resolveLocalReaderBook(a.root, id)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusUnprocessableEntity
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err.Error())
		return
	}
	st, err := os.Stat(filePath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "无法读取书籍文件信息")
		return
	}
	safeID := sanitizeUploadFilename(book.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"book":          book,
		"format":        format,
		"fileName":      filepath.Base(filePath),
		"fileSize":      st.Size(),
		"fileEtag":      formatFileETag(st),
		"chapters":      readLocalReaderChapters(bDir),
		"progress":      readReaderProgressState(a.root, book.ID),
		"annotations":   readReaderAnnotations(a.root, safeID),
		"fonts":         listAllFonts(a.root),
		"legadoRunning": isLegadoRunningFn(),
	})
}

func (a *App) handleReaderFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	_, _, filePath, format, err := resolveLocalReaderBook(a.root, id)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusUnprocessableEntity
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err.Error())
		return
	}
	st, err := os.Stat(filePath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "未找到书籍文件")
		return
	}
	etag := formatFileETag(st)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if format == "epub" {
		w.Header().Set("Content-Type", "application/epub+zip")
	} else {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	http.ServeFile(w, r, filePath)
}

type readerSyncRequest struct {
	BookID        string               `json:"bookId"`
	ClientID      string               `json:"clientId"`
	ApplyProgress bool                 `json:"applyProgress"`
	Progress      *ReaderProgressState `json:"progress"`
	Annotations   []ReaderAnnotationItem `json:"annotations"`
	ReadingTime   map[string]int64     `json:"readingTime"`
}

func (a *App) handleReaderSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req readerSyncRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再同步手机阅读数据",
		})
		return
	}
	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	book, bDir, _, _, err := resolveLocalReaderBook(a.root, req.BookID)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusUnprocessableEntity
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err.Error())
		return
	}

	safeID := sanitizeUploadFilename(book.ID)
	if safeID == "" {
		writeJSONError(w, http.StatusBadRequest, "书籍 ID 无效")
		return
	}
	chapters := readLocalReaderChapters(bDir)

	if req.ApplyProgress && req.Progress != nil {
		if err := applyReaderProgressSync(a.root, book, safeID, chapters, *req.Progress); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	if len(req.Annotations) > 0 {
		if err := mergeReaderAnnotationsSync(a.root, safeID, req.Annotations); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	var deltaSec int64
	if len(req.ReadingTime) > 0 {
		d, err := applyReaderReadingTimeSync(a.root, req.ClientID, book, req.ReadingTime)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		deltaSec = d
	}

	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                  true,
		"progress":            readReaderProgressState(a.root, book.ID),
		"annotations":         readReaderAnnotations(a.root, safeID),
		"readingTimeDeltaSec": deltaSec,
	})
}

func applyReaderProgressSync(root string, book ShelfBook, safeID string, chapters []ReaderChapterMeta, prog ReaderProgressState) error {
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		return fmt.Errorf("创建进度目录失败: %w", err)
	}
	progPath := filepath.Join(progressDir, safeID+".json")

	var obj map[string]any
	if pb, err := os.ReadFile(progPath); err == nil {
		dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(bytes.TrimPrefix(pb, []byte{0xEF, 0xBB, 0xBF}))))
		dec.UseNumber()
		_ = dec.Decode(&obj)
	}
	if obj == nil {
		obj = map[string]any{
			"version":  1,
			"source":   book.Source,
			"document": "0000000000000000",
			"px":       42,
		}
	}

	chapterStr := strings.TrimSpace(prog.Chapter)
	if chapterStr == "" {
		hash := sanitizeUploadFilename(strings.TrimPrefix(book.BookURL, "local://"))
		idx := prog.ChapterIndex
		if idx < 0 {
			idx = 0
		}
		chapterStr = fmt.Sprintf("local://%s/%d", hash, idx)
	}
	obj["chapter"] = chapterStr
	off := prog.Offset
	if off < 0 {
		off = 0
	}
	obj["offset"] = off
	obj["context"] = strings.TrimSpace(prog.Context)
	upd := prog.UpdatedAt
	if upd <= 0 {
		upd = time.Now().Unix()
	}
	obj["updatedAt"] = upd
	if prog.Finished {
		finCh := chapterStr
		if len(chapters) > 0 {
			hash := sanitizeUploadFilename(strings.TrimPrefix(book.BookURL, "local://"))
			finCh = fmt.Sprintf("local://%s/%d", hash, len(chapters)-1)
		}
		obj["finishedChapter"] = finCh
	} else {
		delete(obj, "finishedChapter")
	}

	outBytes, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化进度失败: %w", err)
	}
	if err := writeFileAtomic0600(progPath, outBytes); err != nil {
		return fmt.Errorf("写入进度失败: %w", err)
	}

	// Update lastOpened in kindle-shelf.json without disturbing other fields.
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	if sb, err := os.ReadFile(shelfPath); err == nil {
		dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(bytes.TrimPrefix(sb, []byte{0xEF, 0xBB, 0xBF}))))
		dec.UseNumber()
		var entries []map[string]any
		if dec.Decode(&entries) == nil && len(entries) > 0 {
			modified := false
			for _, e := range entries {
				if e == nil {
					continue
				}
				eid, _ := e["id"].(string)
				if strings.TrimSpace(eid) == book.ID {
					ts := upd
					if prev, ok := jsonInt64Val(e["lastOpened"]); ok && prev > 1_000_000_000_000 && ts < 1_000_000_000_000 {
						ts = ts * 1000
					}
					e["lastOpened"] = ts
					modified = true
					break
				}
			}
			if modified {
				if shelfBytes, err := json.MarshalIndent(entries, "", "  "); err == nil {
					_ = writeFileAtomic0600(shelfPath, shelfBytes)
				}
			}
		}
	}
	return nil
}

func mergeReaderAnnotationsSync(root, safeID string, incoming []ReaderAnnotationItem) error {
	cands := annotationFileCandidates(root, safeID)
	targetPath := cands[0]
	for _, p := range cands {
		if fileExists(p) {
			targetPath = p
			break
		}
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("创建标注目录失败: %w", err)
	}

	var existingRaw []map[string]any
	wrapInItemsObj := false
	var wrapperObj map[string]any

	if b, err := os.ReadFile(targetPath); err == nil {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) > 0 && trimmed[0] == '[' {
			dec := json.NewDecoder(bytes.NewReader(trimmed))
			dec.UseNumber()
			_ = dec.Decode(&existingRaw)
		} else if len(trimmed) > 0 && trimmed[0] == '{' {
			dec := json.NewDecoder(bytes.NewReader(trimmed))
			dec.UseNumber()
			if dec.Decode(&wrapperObj) == nil && wrapperObj != nil {
				if arr, ok := wrapperObj["items"].([]any); ok {
					wrapInItemsObj = true
					for _, it := range arr {
						if m, ok := it.(map[string]any); ok {
							existingRaw = append(existingRaw, m)
						}
					}
				}
			}
		}
	}

	itemKey := func(kind, chap string, start, end int64, quote, id string) string {
		if id != "" {
			return "id:" + id
		}
		return "sig:" + annotationStableID(kind, chap, start, end, quote)
	}

	merged := make([]map[string]any, 0, len(existingRaw)+len(incoming))
	indexByID := make(map[string]int, len(existingRaw))
	indexBySig := make(map[string]int, len(existingRaw))

	for _, m := range existingRaw {
		if m == nil {
			continue
		}
		kind, _ := m["kind"].(string)
		if kind == "" {
			kind, _ = m["type"].(string)
		}
		kind = strings.ToLower(strings.TrimSpace(kind))
		chap, _ := m["chapter"].(string)
		quote, _ := m["quote"].(string)
		if quote == "" {
			quote, _ = m["text"].(string)
		}
		start, _ := jsonInt64Val(m["start"])
		if start == 0 {
			start, _ = jsonInt64Val(m["offset"])
		}
		end, _ := jsonInt64Val(m["end"])
		id, _ := m["id"].(string)
		id = strings.TrimSpace(id)
		sig := annotationStableID(kind, strings.TrimSpace(chap), start, end, quote)
		idx := len(merged)
		merged = append(merged, m)
		if id != "" {
			indexByID[id] = idx
		}
		indexBySig[sig] = idx
	}

	deletedIdx := make(map[int]bool)
	for _, inc := range incoming {
		kind := strings.ToLower(strings.TrimSpace(inc.Kind))
		if kind == "" {
			if strings.TrimSpace(inc.Note) != "" {
				kind = "note"
			} else {
				kind = "highlight"
			}
		}
		chap := strings.TrimSpace(inc.Chapter)
		quote := strings.TrimSpace(inc.Quote)
		note := strings.TrimSpace(inc.Note)
		id := strings.TrimSpace(inc.ID)
		sig := annotationStableID(kind, chap, inc.Start, inc.End, quote)

		matchIdx := -1
		if id != "" {
			if idx, ok := indexByID[id]; ok {
				matchIdx = idx
			}
		}
		if matchIdx < 0 {
			if idx, ok := indexBySig[sig]; ok {
				matchIdx = idx
			}
		}

		if inc.Deleted {
			if matchIdx >= 0 {
				deletedIdx[matchIdx] = true
			}
			continue
		}

		if matchIdx >= 0 {
			m := merged[matchIdx]
			if id != "" {
				m["id"] = id
			}
			m["kind"] = kind
			m["chapter"] = chap
			m["quote"] = quote
			if note != "" {
				m["note"] = note
			} else {
				delete(m, "note")
			}
			m["start"] = inc.Start
			m["end"] = inc.End
			if inc.UpdatedAt > 0 {
				m["updatedAt"] = inc.UpdatedAt
			}
			delete(deletedIdx, matchIdx)
			continue
		}

		rec := map[string]any{
			"id":      id,
			"kind":    kind,
			"chapter": chap,
			"quote":   quote,
			"start":   inc.Start,
			"end":     inc.End,
		}
		if id == "" {
			rec["id"] = sig
		}
		if note != "" {
			rec["note"] = note
		}
		if inc.UpdatedAt > 0 {
			rec["updatedAt"] = inc.UpdatedAt
		} else {
			rec["updatedAt"] = time.Now().Unix()
		}
		idx := len(merged)
		merged = append(merged, rec)
		_ = itemKey
		if rid, _ := rec["id"].(string); rid != "" {
			indexByID[rid] = idx
		}
		indexBySig[sig] = idx
	}

	finalList := make([]map[string]any, 0, len(merged))
	for i, m := range merged {
		if !deletedIdx[i] {
			finalList = append(finalList, m)
		}
	}

	var outBytes []byte
	var err error
	if wrapInItemsObj && wrapperObj != nil {
		wrapperObj["items"] = finalList
		outBytes, err = json.MarshalIndent(wrapperObj, "", "  ")
	} else {
		outBytes, err = json.MarshalIndent(finalList, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("序列化标注失败: %w", err)
	}
	return writeFileAtomic0600(targetPath, outBytes)
}

func applyReaderReadingTimeSync(root, clientID string, book ShelfBook, reported map[string]int64) (int64, error) {
	cid := sanitizeUploadFilename(strings.TrimSpace(clientID))
	if cid == "" {
		cid = "android-reader"
	}

	ledgerDir := filepath.Join(root, "legado-box")
	if err := os.MkdirAll(ledgerDir, 0o755); err != nil {
		return 0, fmt.Errorf("创建账本目录失败: %w", err)
	}
	ledgerPath := filepath.Join(ledgerDir, "reader-peer-ledger.json")
	ledger := make(map[string]map[string]map[string]int64)
	if lb, err := os.ReadFile(ledgerPath); err == nil {
		_ = json.Unmarshal(lb, &ledger)
	}
	if ledger[cid] == nil {
		ledger[cid] = make(map[string]map[string]int64)
	}
	if ledger[cid][book.ID] == nil {
		ledger[cid][book.ID] = make(map[string]int64)
	}

	deltaByDay := make(map[string]int64)
	var totalDelta int64
	for day, repSec := range reported {
		if !isEightDigits(day) || repSec <= 0 {
			continue
		}
		prev := ledger[cid][book.ID][day]
		if repSec > prev {
			d := repSec - prev
			deltaByDay[day] = d
			totalDelta += d
			ledger[cid][book.ID][day] = repSec
		}
	}
	if totalDelta <= 0 {
		return 0, nil
	}

	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return 0, fmt.Errorf("创建时长目录失败: %w", err)
	}
	peersPath := filepath.Join(stateDir, "reading-time-peers-v1")

	baseDoc, ok := readPeerReadingV2(root)
	if !ok {
		baseDoc = RawReadingV2{
			Version: 1,
			Daily:   make(map[string]int64),
			Years:   make(map[int]int64),
			Books:   make(map[string]*RawReadingV2Book),
		}
	}

	deltaDoc := RawReadingV2{
		Version:  1,
		TotalSec: totalDelta,
		Daily:    make(map[string]int64, len(deltaByDay)),
		Years:    make(map[int]int64),
		Books:    make(map[string]*RawReadingV2Book, 1),
	}
	bk := &RawReadingV2Book{
		ID:       book.ID,
		Name:     strings.TrimSpace(book.Name),
		TotalSec: totalDelta,
		Daily:    make(map[string]int64, len(deltaByDay)),
	}
	for day, d := range deltaByDay {
		deltaDoc.Daily[day] = d
		bk.Daily[day] = d
		if yr, err := strconv.Atoi(day[:4]); err == nil && yr >= 1970 && yr <= 9999 {
			deltaDoc.Years[yr] += d
		}
	}
	deltaDoc.Books[book.ID] = bk

	merged := mergeRawReadingV2Docs(baseDoc, deltaDoc)
	formatted := FormatReadingTimeV2(merged)
	if err := writeFileAtomic0600(peersPath, formatted); err != nil {
		return 0, fmt.Errorf("写入 reading-time-peers-v1 失败: %w", err)
	}

	if lb, err := json.MarshalIndent(ledger, "", "  "); err == nil {
		_ = writeFileAtomic0600(ledgerPath, lb)
	}
	return totalDelta, nil
}
