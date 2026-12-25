package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Chapter     string `json:"chapter,omitempty"`
	Quote       string `json:"quote,omitempty"`
	Note        string `json:"note,omitempty"`
	Start       int64  `json:"start,omitempty"`
	End         int64  `json:"end,omitempty"`
	UpdatedAt   int64  `json:"updatedAt,omitempty"`
	Deleted     bool   `json:"deleted,omitempty"`
	SyncNonce   string `json:"syncNonce,omitempty"`
	Document    string `json:"document,omitempty"`
	Before      string `json:"before,omitempty"`
	After       string `json:"after,omitempty"`
	UniqueQuote bool   `json:"uniqueQuote,omitempty"`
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
	for _, name := range []string{"epub.json", "epub-fixed.json", "index.json"} {
		b, err := os.ReadFile(filepath.Join(bDir, name))
		if err != nil {
			continue
		}
		if native := nativeTXT(bDir, bytes.TrimSpace(b)); len(native) > 0 {
			out := make([]ReaderChapterMeta, len(native))
			for i, c := range native {
				out[i] = ReaderChapterMeta{Index: i, Title: c.Title, Start: c.Start, End: c.End, Length: c.Length}
			}
			return out
		}
		var doc struct {
			Chapters []struct {
				rawBookChapterMeta
				ReadingBytes int64 `json:"reading_bytes"`
			} `json:"chapters"`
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
				if length <= 0 {
					length = ch.ReadingBytes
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

func localBookHash(bookURL string) string {
	if !strings.HasPrefix(bookURL, "local://") {
		return ""
	}
	return sanitizeUploadFilename(strings.TrimPrefix(bookURL, "local://"))
}

func canonicalLocalChapter(bookURL string, idx int) string {
	if hash := localBookHash(bookURL); hash != "" {
		if idx < 0 {
			idx = 0
		}
		return fmt.Sprintf("local://%s/%d", hash, idx)
	}
	return ""
}

func readReaderProgressState(root, bookID string, bookURL ...string) ReaderProgressState {
	var urlHint string
	if len(bookURL) > 0 {
		urlHint = bookURL[0]
	}
	safeID := sanitizeUploadFilename(bookID)
	if safeID == "" {
		if ch := canonicalLocalChapter(urlHint, 0); ch != "" {
			return ReaderProgressState{Chapter: ch, ChapterIndex: 0}
		}
		return ReaderProgressState{}
	}
	p := filepath.Join(root, "kindle-legado", "data", "progress", safeID+".json")
	st, err := os.Stat(p)
	if err != nil {
		if ch := canonicalLocalChapter(urlHint, 0); ch != "" {
			return ReaderProgressState{Chapter: ch, ChapterIndex: 0}
		}
		return ReaderProgressState{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if ch := canonicalLocalChapter(urlHint, 0); ch != "" {
			return ReaderProgressState{Chapter: ch, ChapterIndex: 0}
		}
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
		if ch := canonicalLocalChapter(urlHint, 0); ch != "" {
			return ReaderProgressState{Chapter: ch, ChapterIndex: 0}
		}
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
	chap := strings.TrimSpace(raw.Chapter)
	if chap == "" {
		chap = canonicalLocalChapter(urlHint, idx)
	}
	return ReaderProgressState{
		Chapter:      chap,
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
	items, _ := readReaderAnnotationsChecked(root, safeID)
	return items
}

func readReaderAnnotationsChecked(root, safeID string) ([]ReaderAnnotationItem, error) {
	if safeID == "" {
		return []ReaderAnnotationItem{}, nil
	}
	b, err := readBookAnnotationsFile(root, safeID)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err != nil {
		return []ReaderAnnotationItem{}, nil
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 || len(trimmed) > nativeMarkLimit || !utf8.Valid(trimmed) {
		return nil, errors.New("笔记为空、超出限制或编码错误")
	}
	var rawList []map[string]any
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &rawList); err != nil {
			return nil, err
		}
	} else {
		var obj map[string]any
		if json.Unmarshal(trimmed, &obj) != nil || obj == nil {
			return nil, errors.New("笔记格式异常")
		}
		if items, exists := obj["items"]; exists {
			arr, ok := items.([]any)
			if !ok {
				return nil, errors.New("笔记列表格式异常")
			}
			for _, it := range arr {
				m, ok := it.(map[string]any)
				if !ok {
					return nil, errors.New("笔记条目格式异常")
				}
				rawList = append(rawList, m)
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
		return out, nil
	}

	out := make([]ReaderAnnotationItem, 0, len(rawList))
	for _, m := range rawList {
		if m == nil {
			return nil, errors.New("笔记条目格式异常")
		}
		raw := rawAnnotationEntry{}
		raw.Document, _ = m["document"].(string)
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
		nonce, _ := m["syncNonce"].(string)
		document, _ := m["document"].(string)
		before, _ := m["before"].(string)
		after, _ := m["after"].(string)
		unique, _ := m["uniqueQuote"].(bool)
		out = append(out, ReaderAnnotationItem{
			ID:        id,
			Kind:      kind,
			Chapter:   chap,
			Quote:     quote,
			Note:      note,
			Start:     start,
			End:       raw.End,
			UpdatedAt: upd, SyncNonce: nonce, Document: document, Before: before, After: after, UniqueQuote: unique,
		})
	}
	return out, nil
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

func (a *App) readBookTotalReadingSec(bookID string) int64 {
	bookID = strings.TrimSpace(bookID)
	if bookID == "" {
		return 0
	}
	// Follow the same source selection as getMergedReadingStats without
	// formatting, reparsing and ranking the entire library for one book.
	now := time.Now()
	a.readingMu.Lock()
	ledger, _, _ := a.ingestLocalReadingTimeLocked(now)
	a.readingMu.Unlock()
	var doc RawReadingV2
	var ok bool
	if hasLegadoNativeReadingStatsSync(a.root) {
		doc, _, ok = a.buildCombinedDiskWithExternalLedger(now, ledger)
	}
	if !ok {
		if len(ledger.Devices) <= 1 && !ledger.PendingFlush && !ledgerHasBookYearly(ledger) {
			doc, _, _ = readCombinedDiskReadingV2(a.root, now)
		} else {
			doc = a.buildMergedReadingV2(ledger)
		}
	}
	if b := doc.Books[bookID]; b != nil && b.TotalSec > 0 {
		return b.TotalSec
	}
	return 0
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
	overlayCustomCover(a.root, &book)
	st, err := os.Stat(filePath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "无法读取书籍文件信息")
		return
	}
	safeID := sanitizeUploadFilename(book.ID)
	if _, err := readPositionObject(filepath.Join(a.root, "kindle-legado", "data", "progress", safeID+".json")); err != nil {
		writeJSONError(w, 422, err.Error())
		return
	}
	a.refreshPhoneReadingDeviceName(r.Header.Get("X-LegadoBox-Client-Key"), resolveReaderClientName("", r.Header.Get("X-LegadoBox-Client-Name")))
	annotations, err := readReaderAnnotationsChecked(a.root, safeID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "笔记读取失败，已保留原文件")
		return
	}
	chapters := readLocalReaderChapters(bDir)
	if filepath.Base(filePath) == "body.txt" && len(chapters) == 0 {
		writeJSONError(w, 422, "TXT 目录不完整，请重新导入")
		return
	}
	progress := readReaderProgressState(a.root, book.ID, book.BookURL)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                  true,
		"book":                book,
		"format":              format,
		"fileName":            filepath.Base(filePath),
		"fileSize":            st.Size(),
		"fileEtag":            formatFileETag(st),
		"chapters":            chapters,
		"progress":            progress,
		"annotations":         annotations,
		"readerRevision":      readerRevision(progress, annotations),
		"fonts":               listAllFonts(a.root),
		"legadoRunning":       isLegadoRunningFn(),
		"bookTotalReadingSec": a.readBookTotalReadingSec(book.ID),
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
	BookID         string                 `json:"bookId"`
	ClientID       string                 `json:"clientId"`
	ClientName     string                 `json:"clientName,omitempty"`
	ReaderRevision string                 `json:"readerRevision,omitempty"`
	Dual           bool                   `json:"dual,omitempty"`
	ApplyProgress  bool                   `json:"applyProgress"`
	Progress       *ReaderProgressState   `json:"progress"`
	Annotations    []ReaderAnnotationItem `json:"annotations"`
	ReadingTime    map[string]int64       `json:"readingTime"`
}

func readerRevision(p ReaderProgressState, items []ReaderAnnotationItem) string {
	raw, _ := json.Marshal([]any{p, items})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func resolveReaderClientName(reqName, headerVal string) string {
	if s := strings.TrimSpace(reqName); s != "" {
		return s
	}
	h := strings.TrimSpace(headerVal)
	if h == "" {
		return ""
	}
	if decoded, err := url.QueryUnescape(h); err == nil && strings.TrimSpace(decoded) != "" {
		return strings.TrimSpace(decoded)
	}
	return h
}

func (a *App) handleReaderSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req readerSyncRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6<<20))
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
		return
	}
	// Keep the local commit serialized. External WebDAV can take seconds.
	var mirror func()
	defer func() {
		a.opMu.Unlock()
		if mirror != nil {
			a.readerMirrorMu.Lock()
			defer a.readerMirrorMu.Unlock()
			mirror()
		}
	}()

	legadoRunning := isLegadoRunningFn()
	clientName := resolveReaderClientName(req.ClientName, r.Header.Get("X-LegadoBox-Client-Name"))

	book, bDir, filePath, format, err := resolveLocalReaderBook(a.root, req.BookID)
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

	unlock, err := lockReaderCommit(a.root)
	if err != nil {
		writeJSONError(w, 409, "开源阅读正在保存，请稍后重试")
		return
	}
	defer unlock()
	if _, err := readPositionObject(filepath.Join(a.root, "kindle-legado", "data", "progress", safeID+".json")); err != nil {
		writeJSONError(w, 422, err.Error())
		return
	}
	current, err := readReaderAnnotationsChecked(a.root, safeID)
	if err != nil {
		writeJSONError(w, 500, "标注文件异常，已保留原件")
		return
	}
	if (req.Dual || req.ReaderRevision != "") && req.ReaderRevision != readerRevision(readReaderProgressState(a.root, book.ID, book.BookURL), current) {
		writeJSONError(w, 409, "阅读记录已变化，请重新同步")
		return
	}
	var writeMarks func() error
	if len(req.Annotations) > 0 {
		err = prepareReaderAnnotations(a.root, safeID, book.BookURL, req.Annotations, &writeMarks)
		if err != nil {
			writeJSONError(w, 422, err.Error())
			return
		}
	}
	if req.ApplyProgress && req.Progress != nil {
		if req.Progress.ChapterIndex < 0 || len(chapters) > 0 && req.Progress.ChapterIndex >= len(chapters) || req.Progress.Offset < 0 || req.Progress.Offset > readerMaxProgressOff || req.Progress.Finished && len(chapters) == 0 {
			writeJSONError(w, 422, "章节或进度超出原书范围，请重新取书")
			return
		}
		if err := applyReaderProgressSync(a.root, book, safeID, bDir, filePath, format, chapters, *req.Progress); err != nil {
			writeJSONError(w, 422, err.Error())
			return
		}
	}
	if writeMarks != nil {
		if err := writeMarks(); err != nil {
			writeJSONError(w, 500, err.Error())
			return
		}
	}
	var deltaSec int64
	if len(req.ReadingTime) > 0 || strings.TrimSpace(req.ClientID) != "" {
		d, afterCommit, err := a.applyReaderReadingTimeSync(r.Context(), req.ClientID, clientName, book, req.ReadingTime, req.Dual)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		deltaSec, mirror = d, afterCommit
	}
	if req.ApplyProgress && req.Progress != nil {
		sent := readReaderProgressState(a.root, book.ID, book.BookURL)
		previous := mirror
		mirror = func() {
			a.mirrorAndroidBookProgressWebDav(book, chapters, sent)
			if previous != nil {
				previous()
			}
		}
	}

	a.invalidateStatusCache()
	annotations, err := readReaderAnnotationsChecked(a.root, safeID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "笔记读取失败，已保留原文件")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                  true,
		"legadoRunning":       legadoRunning,
		"progress":            readReaderProgressState(a.root, book.ID, book.BookURL),
		"annotations":         annotations,
		"readingTimeDeltaSec": deltaSec,
		"bookTotalReadingSec": a.readBookTotalReadingSec(book.ID),
	})
}

const (
	readerMaxChapterBytes = 4 << 20
	readerMaxProgressOff  = 2097152
	readerContextMaxRunes = 96
	readerContextMaxBytes = 96
)

var (
	readerBodyRE     = regexp.MustCompile(`(?is)<body\b[^>]*>(.*?)</body>`)
	readerSkipTagREs = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`),
		regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`),
		regexp.MustCompile(`(?is)<rt\b[^>]*>.*?</rt>`),
		regexp.MustCompile(`(?is)<rp\b[^>]*>.*?</rp>`),
		regexp.MustCompile(`(?is)<aside\b[^>]*>.*?</aside>`),
	}
	readerBlockRE  = regexp.MustCompile(`(?i)</?(?:p|div|h[1-6]|li|blockquote|pre|tr|td|th|dt|dd|figcaption)\b[^>]*>|<br\b[^>]*/?>|<hr\b[^>]*/?>`)
	readerAnyTagRE = regexp.MustCompile(`(?s)<[^>]+>`)
	readerSpaceRE  = regexp.MustCompile(`[ \t\r]+`)
)

func isReaderTrimSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '\u3000' || r == '\u00A0'
}

func isReaderCompactSpace(r rune) bool {
	return unicode.IsSpace(r) || r == '\u00A0' || r == '\u3000'
}

func extractEpubChapterParagraphs(epubPath, chapPath string) ([]string, bool) {
	if epubPath == "" || strings.TrimSpace(chapPath) == "" {
		return nil, false
	}
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, false
	}
	defer zr.Close()

	norm := normalizeZipMemberPath(chapPath)
	suffix := "/" + norm
	var target *zip.File
	for _, f := range zr.File {
		fn := normalizeZipMemberPath(f.Name)
		if fn == norm {
			target = f
			break
		}
		if target == nil && strings.HasSuffix(fn, suffix) {
			target = f
		}
	}
	if target == nil {
		return nil, false
	}
	rc, err := target.Open()
	if err != nil {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(rc, readerMaxChapterBytes))
	_ = rc.Close()
	if err != nil {
		return nil, false
	}

	s := string(raw)
	if m := readerBodyRE.FindStringSubmatchIndex(s); len(m) >= 4 {
		s = s[m[2]:m[3]]
	}
	for _, re := range readerSkipTagREs {
		s = re.ReplaceAllString(s, "")
	}
	s = readerBlockRE.ReplaceAllString(s, "\n")
	s = readerAnyTagRE.ReplaceAllString(s, "")
	s = html.UnescapeString(s)

	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = readerSpaceRE.ReplaceAllString(line, " ")
		line = strings.TrimFunc(line, isReaderTrimSpace)
		if line != "" {
			out = append(out, line)
		}
	}
	return out, len(out) > 0
}

func extractTxtChapterParagraphs(txtPath string, chapters []ReaderChapterMeta, idx int) ([]string, bool) {
	st, err := os.Stat(txtPath)
	if err != nil || st.Size() <= 0 {
		return nil, false
	}
	fileLen := st.Size()
	var start, end int64 = 0, fileLen
	if len(chapters) > 0 {
		if idx < 0 {
			idx = 0
		} else if idx >= len(chapters) {
			idx = len(chapters) - 1
		}
		ch := chapters[idx]
		if ch.Start != nil && *ch.Start >= 0 {
			start = *ch.Start
			if start > fileLen {
				start = fileLen
			}
			if ch.End != nil && *ch.End > start {
				end = *ch.End
			} else if idx+1 < len(chapters) && chapters[idx+1].Start != nil && *chapters[idx+1].Start > start {
				end = *chapters[idx+1].Start
			}
			if end > fileLen {
				end = fileLen
			}
		} else {
			slice := fileLen / int64(len(chapters))
			if slice < 1024 {
				slice = 1024
			}
			start = int64(idx) * slice
			if start > fileLen {
				start = fileLen
			}
			if idx == len(chapters)-1 {
				end = fileLen
			} else {
				end = int64(idx+1) * slice
				if end > fileLen {
					end = fileLen
				}
			}
		}
	} else {
		const chunk = 32 * 1024
		start = int64(idx) * chunk
		if start > fileLen {
			start = fileLen
		}
		end = start + chunk
		if end > fileLen {
			end = fileLen
		}
	}
	n := end - start
	if n <= 0 {
		return nil, false
	}
	if n > readerMaxChapterBytes {
		n = readerMaxChapterBytes
	}
	f, err := os.Open(txtPath)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if start > 0 {
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return nil, false
		}
	}
	buf := make([]byte, n)
	readN, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, false
	}
	raw := buf[:readN]
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(raw) {
		return nil, false
	}
	s := strings.ReplaceAll(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimFunc(line, isReaderTrimSpace)
		if line != "" {
			out = append(out, line)
		}
	}
	return out, len(out) > 0
}

func compactStringWithByteMap(s string) (string, []int) {
	var b strings.Builder
	b.Grow(len(s))
	offsets := make([]int, 0, len(s))
	for i, r := range s {
		if isReaderCompactSpace(r) {
			continue
		}
		b.WriteRune(r)
		offsets = append(offsets, i)
	}
	return b.String(), offsets
}

func compactStringOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isReaderCompactSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func sliceVerbatimContext(para string, byteStart int) (int, string) {
	if byteStart < 0 {
		byteStart = 0
	}
	if byteStart >= len(para) {
		return byteStart, ""
	}
	for byteStart < len(para) {
		r, sz := utf8.DecodeRuneInString(para[byteStart:])
		if !isReaderTrimSpace(r) {
			break
		}
		byteStart += sz
	}
	rem := para[byteStart:]
	end := 0
	runes := 0
	for i, r := range rem {
		if runes >= readerContextMaxRunes {
			break
		}
		rl := utf8.RuneLen(r)
		if rl < 0 {
			rl = 1
		}
		if end+rl > readerContextMaxBytes && runes > 0 {
			break
		}
		end = i + rl
		runes++
	}
	ctx := strings.TrimRightFunc(rem[:end], isReaderTrimSpace)
	return byteStart, ctx
}

func absInt64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func clampOffset(off int64) int64 {
	if off < 0 {
		return 0
	}
	if off > readerMaxProgressOff {
		return readerMaxProgressOff
	}
	return off
}

func sanitizeFallbackContext(raw string, maxRunes int) string {
	s := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[:nl]
	}
	s = strings.TrimFunc(s, isReaderTrimSpace)
	if maxRunes > 0 {
		rs := []rune(s)
		if len(rs) > maxRunes {
			s = strings.TrimRightFunc(string(rs[:maxRunes]), isReaderTrimSpace)
		}
	}
	return s
}

func matchReaderNeedle(paragraphs []string, paraStarts []int64, needle string, hintOffset int64, compact bool) (int, int, bool) {
	needle = strings.TrimFunc(needle, isReaderTrimSpace)
	if needle == "" {
		return 0, 0, false
	}
	var cNeedle string
	if compact {
		cNeedle = compactStringOnly(needle)
		if cNeedle == "" {
			return 0, 0, false
		}
	}
	bestP, bestLocal := -1, 0
	var bestDist int64
	for pIdx, para := range paragraphs {
		if !compact {
			pos := 0
			for pos <= len(para)-len(needle) {
				hit := strings.Index(para[pos:], needle)
				if hit < 0 {
					break
				}
				local := pos + hit
				dist := absInt64(paraStarts[pIdx] + int64(local) - hintOffset)
				if bestP < 0 || dist < bestDist {
					bestP, bestLocal, bestDist = pIdx, local, dist
				}
				pos = local + 1
			}
		} else {
			cPara, byteMap := compactStringWithByteMap(para)
			pos := 0
			for pos <= len(cPara)-len(cNeedle) {
				hit := strings.Index(cPara[pos:], cNeedle)
				if hit < 0 {
					break
				}
				cIdx := pos + hit
				// Convert UTF-8 byte index in cPara to rune index for byteMap.
				rIdx := utf8.RuneCountInString(cPara[:cIdx])
				if rIdx < len(byteMap) {
					local := byteMap[rIdx]
					dist := absInt64(paraStarts[pIdx] + int64(local) - hintOffset)
					if bestP < 0 || dist < bestDist {
						bestP, bestLocal, bestDist = pIdx, local, dist
					}
				}
				pos = cIdx + 1
			}
		}
	}
	if bestP < 0 {
		return 0, 0, false
	}
	return bestP, bestLocal, true
}

func reconcileReaderChapterProgress(filePath, format string, chapters []ReaderChapterMeta, idx int, hintOffset int64, rawContext string) (int64, string) {
	if hintOffset < 0 {
		hintOffset = 0
	}
	var paragraphs []string
	var ok bool
	switch format {
	case "epub":
		if idx >= 0 && idx < len(chapters) {
			paragraphs, ok = extractEpubChapterParagraphs(filePath, chapters[idx].Path)
		}
	case "txt":
		paragraphs, ok = extractTxtChapterParagraphs(filePath, chapters, idx)
	}
	if !ok || len(paragraphs) == 0 {
		return clampOffset(hintOffset), sanitizeFallbackContext(rawContext, 24)
	}

	paraStarts := make([]int64, len(paragraphs))
	var totalBytes int64
	for i, p := range paragraphs {
		paraStarts[i] = totalBytes
		totalBytes += int64(len(p)) + 1 // +1 for '\n' separator
	}
	if totalBytes > 0 {
		totalBytes--
	}

	trimmedCtx := strings.TrimFunc(rawContext, isReaderTrimSpace)
	if trimmedCtx != "" {
		// 1. Exact single-paragraph match.
		if pIdx, local, found := matchReaderNeedle(paragraphs, paraStarts, trimmedCtx, hintOffset, false); found {
			adjLocal, ctx := sliceVerbatimContext(paragraphs[pIdx], local)
			return clampOffset(paraStarts[pIdx] + int64(adjLocal)), ctx
		}
		// 2. Whitespace-normalized single-paragraph match.
		if pIdx, local, found := matchReaderNeedle(paragraphs, paraStarts, trimmedCtx, hintOffset, true); found {
			adjLocal, ctx := sliceVerbatimContext(paragraphs[pIdx], local)
			return clampOffset(paraStarts[pIdx] + int64(adjLocal)), ctx
		}
		// 3. Cross-paragraph recovery: split on whitespace/newlines and try longest pieces (>= 4 runes).
		parts := strings.FieldsFunc(trimmedCtx, isReaderTrimSpace)
		candidates := make([]string, 0, len(parts)+4)
		for _, part := range parts {
			if utf8.RuneCountInString(part) >= 4 {
				candidates = append(candidates, part)
			}
		}
		// Sort longest rune length first (stable insertion sort for small slice).
		for i := 1; i < len(candidates); i++ {
			cur := candidates[i]
			curLen := utf8.RuneCountInString(cur)
			j := i - 1
			for j >= 0 && utf8.RuneCountInString(candidates[j]) < curLen {
				candidates[j+1] = candidates[j]
				j--
			}
			candidates[j+1] = cur
		}
		// Also try rune prefixes of trimmedCtx.
		rs := []rune(trimmedCtx)
		for _, plen := range []int{16, 12, 8, 6} {
			if len(rs) > plen {
				p := strings.TrimFunc(string(rs[:plen]), isReaderTrimSpace)
				if utf8.RuneCountInString(p) >= 4 {
					candidates = append(candidates, p)
				}
			}
		}
		for _, cand := range candidates {
			if pIdx, local, found := matchReaderNeedle(paragraphs, paraStarts, cand, hintOffset, false); found {
				adjLocal, ctx := sliceVerbatimContext(paragraphs[pIdx], local)
				return clampOffset(paraStarts[pIdx] + int64(adjLocal)), ctx
			}
			if pIdx, local, found := matchReaderNeedle(paragraphs, paraStarts, cand, hintOffset, true); found {
				adjLocal, ctx := sliceVerbatimContext(paragraphs[pIdx], local)
				return clampOffset(paraStarts[pIdx] + int64(adjLocal)), ctx
			}
		}
	}

	// Fallback: clamp hintOffset inside [0, min(totalBytes, readerMaxProgressOff)] on a valid UTF-8 boundary.
	off := clampOffset(hintOffset)
	if totalBytes > 0 && off > totalBytes {
		off = totalBytes
	}
	if totalBytes > 0 {
		pIdx := 0
		for i := len(paragraphs) - 1; i >= 0; i-- {
			if off >= paraStarts[i] {
				pIdx = i
				break
			}
		}
		local := int(off - paraStarts[pIdx])
		if local > len(paragraphs[pIdx]) {
			local = len(paragraphs[pIdx])
		}
		for local > 0 && local < len(paragraphs[pIdx]) && !utf8.RuneStart(paragraphs[pIdx][local]) {
			local--
		}
		off = clampOffset(paraStarts[pIdx] + int64(local))
		if trimmedCtx == "" && off > 0 {
			adjLocal, ctx := sliceVerbatimContext(paragraphs[pIdx], local)
			if ctx != "" {
				return clampOffset(paraStarts[pIdx] + int64(adjLocal)), ctx
			}
		}
	}
	return off, sanitizeFallbackContext(rawContext, 24)
}

func readShelfEntryTocURL(root, bookID string) string {
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	sb, err := os.ReadFile(shelfPath)
	if err != nil {
		return ""
	}
	var entries []rawShelfEntry
	if json.Unmarshal(bytes.TrimSpace(bytes.TrimPrefix(sb, []byte{0xEF, 0xBB, 0xBF})), &entries) != nil {
		return ""
	}
	for _, e := range entries {
		if strings.TrimSpace(e.ID) == bookID {
			return strings.TrimSpace(e.TocURL)
		}
	}
	return ""
}

func applyReaderProgressSync(root string, book ShelfBook, safeID, bDir, filePath, format string, chapters []ReaderChapterMeta, prog ReaderProgressState) error {
	_ = bDir
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		return fmt.Errorf("创建进度目录失败: %w", err)
	}
	progPath := filepath.Join(progressDir, safeID+".json")

	obj, err := readPositionObject(progPath)
	if err != nil {
		return err
	}
	if !positionBelongsTo(obj, book.Source, book.BookURL) {
		return errors.New("进度与当前书籍绑定不符，已保留原件")
	}
	if obj == nil {
		obj = map[string]any{}
	}
	obj["version"] = 1
	if s, ok := obj["source"].(string); !ok || strings.TrimSpace(s) == "" {
		obj["source"] = book.Source
	}
	if t, ok := obj["toc"].(string); !ok || strings.TrimSpace(t) == "" {
		if toc := readShelfEntryTocURL(root, book.ID); toc != "" {
			obj["toc"] = toc
		} else {
			obj["toc"] = book.BookURL
		}
	}
	if px, ok := jsonInt64Val(obj["px"]); !ok || px < 26 || px > 96 {
		obj["px"] = 42
	}
	delete(obj, "fixedPage")
	delete(obj, "page")
	delete(obj, "updatedAt")

	idx := prog.ChapterIndex
	if idx < 0 {
		idx = 0
	}
	if len(chapters) > 0 && idx >= len(chapters) {
		idx = len(chapters) - 1
	}
	hash := localBookHash(book.BookURL)
	chapterStr := fmt.Sprintf("local://%s/%d", hash, idx)
	obj["chapter"] = chapterStr
	// Only publish a fingerprint when we have the exact native document.
	obj["document"] = "0000000000000000"

	var off int64
	var ctx string
	if format == "txt" && filepath.Base(filePath) == "body.txt" {
		body, err := nativeChapter(filePath, chapters, prog.ChapterIndex)
		if err != nil {
			return err
		}
		off, err = nativeOffset(body, prog.Offset, prog.Context)
		if err != nil {
			return err
		}
		ctx = nativePrefix(body[off:], 96)
		obj["document"] = nativeDocument(body)
	} else {
		off, ctx = reconcileReaderChapterProgress(filePath, format, chapters, idx, prog.Offset, prog.Context)
		if (off > 0 || prog.Offset > 0) && isLowerHexLen(safeID, 32) {
			var parts []string
			if format == "epub" && idx < len(chapters) {
				parts, _ = extractEpubChapterParagraphs(filePath, chapters[idx].Path)
			} else if format == "txt" {
				parts, _ = extractTxtChapterParagraphs(filePath, chapters, idx)
			}
			text := strings.Join(parts, "\n")
			if len(ctx) < 24 || len(ctx) > 96 || strings.Index(text, ctx) < 0 || strings.Index(text, ctx) != strings.LastIndex(text, ctx) {
				return errors.New("阅读位置过短或重复，已保留原进度，请换一处再同步")
			}
		}
	}
	obj["offset"] = off
	obj["context"] = ctx

	upd := prog.UpdatedAt
	if upd <= 0 {
		upd = time.Now().Unix()
	}
	if prog.Finished {
		finCh := chapterStr
		if len(chapters) > 0 {
			finCh = fmt.Sprintf("local://%s/%d", hash, len(chapters)-1)
		}
		obj["finishedChapter"] = finCh
	} else {
		delete(obj, "finishedChapter")
	}

	outBytes, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("序列化进度失败: %w", err)
	}
	if err := writeFileAtomic0600(progPath, outBytes); err != nil {
		return fmt.Errorf("写入进度失败: %w", err)
	}

	// Update lastOpened in kindle-shelf.json only when kindle-legado is stopped to avoid lock races.
	if !isLegadoRunningFn() {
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
						if ts < 1_000_000_000_000 {
							ts = ts * 1000
						}
						if prior, ok := jsonInt64Val(e["lastOpened"]); ok && prior >= ts {
							break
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
	}
	return nil
}

func sanitizeBookProgressPart(s string) string {
	cleaned := strings.TrimSpace(s)
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		"\x00", "",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	cleaned = replacer.Replace(cleaned)
	for strings.Contains(cleaned, "..") {
		cleaned = strings.ReplaceAll(cleaned, "..", "_")
	}
	return strings.Trim(cleaned, " .")
}

func (a *App) mirrorAndroidBookProgressWebDav(book ShelfBook, chapters []ReaderChapterMeta, prog ReaderProgressState) {
	if !ReadLegadoWebDavStatus(a.root, a.port).MatchesBox {
		return
	}
	cfg := ReadLegadoWebDavFullConfig(a.root, a.port)
	if cfg.Warning != "" {
		return
	}
	ap := cfg.AndroidProgress
	if isLowerHexLen(book.ID, 32) && isLegadoAtLeast(a.root, 0, 7, 1) {
		// Only the original worker can resolve Android pairings, publisher
		// formatting, replacement rules and a remote compare-and-swap together.
		// Never override its conflict or disabled responses with a local write.
		if ap.AutoSync {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if !a.opMu.TryLock() {
				return
			}
			defer a.opMu.Unlock()
			_, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{"op": "android_progress", "config": legadoWebDavConfigPath(a.root), "progress": filepath.Join(a.root, "kindle-legado", "data", "progress"), "id": book.ID, "binding": book.ID, "push": true, "auto_sync": true}, 15*time.Second)
			if err != nil {
				log.Printf("[reader-sync] native Android progress unavailable")
			}
			return
		}
		// An explicit opt-out takes precedence over the legacy bridge.
		if ap.ExplicitAutoSync {
			return
		}
		pairs, err := filepath.Glob(filepath.Join(a.root, "kindle-legado", "data", "source-state", "android-progress-pairs-*.json"))
		if err != nil || len(pairs) > 0 {
			return
		}
	}
	apDir := strings.TrimSpace(ap.Directory)
	if apDir == "" {
		apDir = "legado"
	}
	if strings.Contains(apDir, "..") || strings.ContainsAny(apDir, "/\\\x00") {
		return
	}
	namePart := sanitizeBookProgressPart(book.Name)
	if namePart == "" {
		return
	}
	fileName := namePart + "_" + sanitizeBookProgressPart(book.Author) + ".json"
	if len(fileName) > 255 {
		return
	}
	relPath := apDir + "/bookProgress/" + fileName
	chTitle := ""
	if prog.ChapterIndex >= 0 && prog.ChapterIndex < len(chapters) {
		chTitle = chapters[prog.ChapterIndex].Title
	}
	_, path, format := readerFile(a.root, book.BookURL)
	var body string
	if format == "txt" {
		body, _ = nativeChapter(findLocalTxtFile(filepath.Dir(path)), chapters, prog.ChapterIndex)
	} else if prog.ChapterIndex >= 0 && prog.ChapterIndex < len(chapters) {
		parts, _ := extractEpubChapterParagraphs(path, chapters[prog.ChapterIndex].Path)
		body = strings.Join(parts, "\n")
	}
	mapped, ok := androidOffset(body, chTitle, book.Name, prog.Offset, ap)
	if !ok {
		return
	}
	old, _, exists, err := a.readWebDavLocalFile(relPath)
	if err != nil {
		return
	}
	if exists {
		var prev struct {
			Name, Author   string
			DurChapterTime int64
		}
		if json.Unmarshal(old, &prev) != nil || prev.Name != book.Name || prev.Author != book.Author || prev.DurChapterTime >= prog.UpdatedAt*1000 {
			return
		}
	}
	payload := map[string]any{
		"name":            book.Name,
		"author":          book.Author,
		"durChapterIndex": prog.ChapterIndex,
		"durChapterPos":   mapped,
		"durChapterTitle": chTitle,
		"durChapterTime":  time.Now().UnixMilli(),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	if err := a.writeWebDavLocalFile(relPath, data, time.Now().Unix()); err != nil {
		log.Printf("[reader-sync] mirror bookProgress failed (%s): %v", relPath, err)
		return
	}
	if a.isLanSyncEnabled() {
		a.scheduleWebDavFileMirror(relPath)
	}
}

func isLowerHexLen(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < n; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func annotationSyncNonce(seed string) string {
	sum := sha256.Sum256([]byte("ann:" + seed))
	return hex.EncodeToString(sum[:16])
}

func annotationPosSig(chap string, start, end int64, quote string) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%s", strings.TrimSpace(chap), start, end, strings.TrimSpace(quote))))
	return hex.EncodeToString(h[:8])
}

func mapEntryToRawAnnotation(m map[string]any) rawAnnotationEntry {
	var raw rawAnnotationEntry
	if v, ok := m["kind"].(string); ok {
		raw.Kind = v
	}
	if v, ok := m["type"].(string); ok {
		raw.Type = v
	}
	if v, ok := m["chapter"].(string); ok {
		raw.Chapter = v
	}
	if v, ok := m["document"].(string); ok {
		raw.Document = v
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
	return raw
}

func nativeAnnotationRichness(m map[string]any) int {
	score := 0
	if b, _ := m["before"].(string); b != "" {
		score += 2
	} else if a, _ := m["after"].(string); a != "" {
		score += 2
	}
	if doc, _ := m["document"].(string); isLowerHexLen(strings.ToLower(strings.TrimSpace(doc)), 16) && doc != "0000000000000000" {
		score += 2
	}
	if nonce, _ := m["syncNonce"].(string); isLowerHexLen(strings.ToLower(strings.TrimSpace(nonce)), 32) {
		score++
	}
	if uq, ok := m["uniqueQuote"].(bool); ok && uq {
		score++
	}
	if ak, _ := m["androidKey"].(string); strings.TrimSpace(ak) != "" {
		score++
	}
	return score
}

func sanitizeNativeAnnotationMap(m map[string]any, hash, fallbackDoc, fallbackNonceSeed string) map[string]any {
	raw := mapEntryToRawAnnotation(m)
	chap := strings.TrimSpace(raw.Chapter)
	if hash != "" && isAllDigits(chap) {
		chap = fmt.Sprintf("local://%s/%s", hash, chap)
	}
	quote := raw.Quote
	if quote == "" {
		quote = strings.TrimSpace(raw.Text)
	}
	note := raw.Note
	if note == "" {
		note = strings.TrimSpace(raw.Comment)
	}
	start := raw.Start
	if start == 0 && raw.Offset > 0 {
		start = raw.Offset
	}
	end := raw.End
	if end < start {
		end = start
	}

	doc := strings.ToLower(strings.TrimSpace(raw.Document))
	if !isLowerHexLen(doc, 16) {
		if isLowerHexLen(fallbackDoc, 16) {
			doc = fallbackDoc
		} else {
			doc = "0000000000000000"
		}
	}

	nonceRaw, _ := m["syncNonce"].(string)
	nonce := strings.ToLower(strings.TrimSpace(nonceRaw))
	if !isLowerHexLen(nonce, 32) {
		seed := strings.TrimSpace(fallbackNonceSeed)
		if seed == "" {
			seed = annotationPosSig(chap, start, end, quote)
		}
		nonce = annotationSyncNonce(seed)
	}

	before, _ := m["before"].(string)
	after, _ := m["after"].(string)
	uniqueQuote, _ := m["uniqueQuote"].(bool)

	rec := map[string]any{
		"chapter":     chap,
		"document":    doc,
		"start":       start,
		"end":         end,
		"quote":       quote,
		"note":        note,
		"before":      before,
		"after":       after,
		"uniqueQuote": uniqueQuote,
		"syncNonce":   nonce,
	}
	if ak, ok := m["androidKey"].(string); ok && ak != "" {
		rec["androidKey"] = ak
	}
	if an, ok := m["androidNote"].(string); ok {
		rec["androidNote"] = an
	}
	if pg, ok := m["page"]; ok && pg != nil {
		rec["page"] = pg
	}
	if fp, ok := m["fixedPage"]; ok && fp != nil {
		rec["fixedPage"] = fp
	}
	return rec
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func mergeReaderAnnotationsSync(root, safeID, bookURL string, incoming []ReaderAnnotationItem) error {
	var write func() error
	if err := prepareReaderAnnotations(root, safeID, bookURL, incoming, &write); err != nil {
		return err
	}
	return write()
}
func prepareReaderAnnotations(root, safeID, bookURL string, incoming []ReaderAnnotationItem, write *func() error) error {
	hash := localBookHash(bookURL)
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

	var progChap, progDoc string
	if pb, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "progress", safeID+".json")); err == nil {
		var pm struct {
			Chapter  string `json:"chapter"`
			Document string `json:"document"`
		}
		if json.Unmarshal(pb, &pm) == nil {
			progChap = strings.TrimSpace(pm.Chapter)
			docCand := strings.ToLower(strings.TrimSpace(pm.Document))
			if isLowerHexLen(docCand, 16) {
				progDoc = docCand
			}
		}
	}
	docForChapter := func(chap string) string {
		if progDoc != "" && progChap != "" && strings.TrimSpace(chap) == progChap {
			return progDoc
		}
		return "0000000000000000"
	}

	var existingRaw []map[string]any
	var wrapperObj map[string]any

	if b, err := os.ReadFile(targetPath); err == nil {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
		invalid := errors.New("笔记文件格式异常，已保留原文件")
		if len(trimmed) == 0 {
			return invalid
		}
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if trimmed[0] == '[' {
			if dec.Decode(&existingRaw) != nil {
				return invalid
			}
		} else {
			if dec.Decode(&wrapperObj) != nil {
				return invalid
			}
			if wrapperObj["version"] != json.Number("1") {
				return invalid
			}
			arr, ok := wrapperObj["items"].([]any)
			if !ok {
				return invalid
			}
			for _, it := range arr {
				m, ok := it.(map[string]any)
				if !ok {
					return invalid
				}
				existingRaw = append(existingRaw, m)
			}
		}
		if dec.Decode(new(any)) != io.EOF {
			return invalid
		}
		for _, item := range existingRaw {
			if item == nil {
				return invalid
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	merged := make([]map[string]any, 0, len(existingRaw)+len(incoming))
	richness := make([]int, 0, len(existingRaw)+len(incoming))
	indexByID := make(map[string]int, len(existingRaw)*2)
	indexByNonce := make(map[string]int, len(existingRaw))
	indexByPos := make(map[string]int, len(existingRaw))

	for _, m := range existingRaw {
		if m == nil {
			continue
		}
		raw := mapEntryToRawAnnotation(m)
		kind, quote, note := classifyAnnotationKind(raw)
		chap := strings.TrimSpace(raw.Chapter)
		if hash != "" && isAllDigits(chap) {
			chap = fmt.Sprintf("local://%s/%s", hash, chap)
		}
		start := raw.Start
		if start == 0 && raw.Offset > 0 {
			start = raw.Offset
		}
		end := raw.End
		if end < start {
			end = start
		}
		oldID, _ := m["id"].(string)
		oldID = strings.TrimSpace(oldID)
		sig := annotationStableID(kind, chap, start, end, quote)
		posSig := annotationPosSig(chap, start, end, quote)
		seed := oldID
		if seed == "" {
			seed = sig
		}
		clean := m
		if wrapperObj == nil || m["kind"] != nil || m["id"] != nil || m["type"] != nil {
			clean = sanitizeNativeAnnotationMap(m, hash, docForChapter(chap), seed)
		} else if err := validateNativeMark(m, bookURL); err != nil {
			return fmt.Errorf("原标注异常，已保留原件：%w", err)
		}
		score := nativeAnnotationRichness(m)
		nonce, _ := clean["syncNonce"].(string)

		if prevIdx, dup := indexByPos[posSig]; dup && (quote != "" || chap != "") {
			prev := merged[prevIdx]
			if cleanNonce, _ := prev["syncNonce"].(string); cleanNonce != "" && nonce != "" && cleanNonce != nonce && m["id"] == nil && m["kind"] == nil {
				return errors.New("同位置存在不同标注，已保留原件")
			}
			if oldNote, _ := prev["note"].(string); oldNote != "" && note != "" && note != oldNote {
				return errors.New("同一位置有多版笔记，已保留原文件")
			}
			if score > richness[prevIdx] {
				if prevNote, _ := prev["note"].(string); clean["note"] == "" && prevNote != "" {
					clean["note"] = prevNote
				}
				merged[prevIdx] = clean
				richness[prevIdx] = score
			} else if prevNote, _ := prev["note"].(string); prevNote == "" && note != "" {
				prev["note"] = note
			}
			if oldID != "" {
				indexByID[oldID] = prevIdx
				indexByNonce[annotationSyncNonce(oldID)] = prevIdx
			}
			indexByID[sig] = prevIdx
			if nonce != "" {
				indexByNonce[nonce] = prevIdx
			}
			continue
		}

		idx := len(merged)
		merged = append(merged, clean)
		richness = append(richness, score)
		if oldID != "" {
			indexByID[oldID] = idx
			indexByNonce[annotationSyncNonce(oldID)] = idx
		}
		indexByID[sig] = idx
		if nonce != "" {
			indexByNonce[nonce] = idx
		}
		if quote != "" || chap != "" {
			indexByPos[posSig] = idx
		}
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
		if hash != "" && isAllDigits(chap) {
			chap = fmt.Sprintf("local://%s/%s", hash, chap)
		}
		quote := inc.Quote
		note := inc.Note
		start := inc.Start
		end := inc.End
		if !inc.Deleted && (end < start || start < 0 || end > readerMaxProgressOff) {
			return errors.New("标注范围无效")
		}
		if !inc.Deleted && (kind == "bookmark" && end != start || end == start && quote == "" && (inc.Document == "" || inc.Document == "0000000000000000")) {
			return errors.New("书签未能定位，已保留原件")
		}
		id := strings.TrimSpace(inc.ID)
		sig := annotationStableID(kind, chap, start, end, quote)
		posSig := annotationPosSig(chap, start, end, quote)

		matchIdx := -1
		if idx, ok := indexByNonce[inc.SyncNonce]; ok && isLowerHexLen(inc.SyncNonce, 32) {
			matchIdx = idx
		}
		if matchIdx < 0 && id != "" {
			if idx, ok := indexByID[id]; ok {
				matchIdx = idx
			}
			if matchIdx < 0 {
				if idx, ok := indexByNonce[annotationSyncNonce(id)]; ok {
					matchIdx = idx
				}
			}
		}
		if matchIdx < 0 {
			if idx, ok := indexByID[sig]; ok {
				matchIdx = idx
			}
		}
		if matchIdx < 0 && (quote != "" || chap != "") {
			if idx, ok := indexByPos[posSig]; ok {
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
			m["chapter"] = chap
			m["quote"] = quote
			m["note"] = note
			m["start"] = start
			m["end"] = end
			if id != "" {
				indexByID[id] = matchIdx
				indexByNonce[annotationSyncNonce(id)] = matchIdx
			}
			indexByID[sig] = matchIdx
			if quote != "" || chap != "" {
				indexByPos[posSig] = matchIdx
			}
			delete(deletedIdx, matchIdx)
			continue
		}

		seed := id
		if seed == "" {
			seed = sig
		}
		rawRec := map[string]any{
			"chapter": chap,
			"quote":   quote,
			"note":    note,
			"start":   start,
			"end":     end,
		}
		if isLowerHexLen(inc.SyncNonce, 32) {
			rawRec["syncNonce"] = inc.SyncNonce
			if isLowerHexLen(inc.Document, 16) {
				rawRec["document"] = inc.Document
			}
			rawRec["before"] = nativeSuffix(inc.Before, 48)
			rawRec["after"] = nativePrefix(inc.After, 48)
			rawRec["uniqueQuote"] = inc.UniqueQuote
		}
		clean := sanitizeNativeAnnotationMap(rawRec, hash, docForChapter(chap), seed)
		idx := len(merged)
		merged = append(merged, clean)
		richness = append(richness, nativeAnnotationRichness(clean))
		if id != "" {
			indexByID[id] = idx
			indexByNonce[annotationSyncNonce(id)] = idx
		}
		indexByID[sig] = idx
		if nonce, _ := clean["syncNonce"].(string); nonce != "" {
			indexByNonce[nonce] = idx
		}
		if quote != "" || chap != "" {
			indexByPos[posSig] = idx
		}
	}

	finalList := make([]map[string]any, 0, len(merged))
	for i, m := range merged {
		if !deletedIdx[i] {
			finalList = append(finalList, m)
		}
	}

	if wrapperObj == nil {
		wrapperObj = make(map[string]any, 2)
	}
	outBytes, err := encodeNativeMarks(wrapperObj, finalList, bookURL)
	if err != nil {
		return err
	}
	*write = func() error { return writeFileAtomic0600(targetPath, outBytes) }
	return nil
}

type legadoWebDavReadingBook struct {
	Title   string           `json:"title"`
	Seconds int64            `json:"seconds"`
	Days    map[string]int64 `json:"days"`
}

type legadoWebDavReadingDevice struct {
	Total int64                              `json:"total"`
	Days  map[string]int64                   `json:"days"`
	Years map[string]int64                   `json:"years"`
	Books map[string]legadoWebDavReadingBook `json:"books"`
}

func phoneReadingStatsDeviceID(cid string) string {
	sum := sha256.Sum256([]byte("legadobox-phone:" + cid))
	return hex.EncodeToString(sum[:16])
}

func (a *App) refreshPhoneReadingDeviceName(clientID, clientName string) {
	cid := sanitizeUploadFilename(strings.TrimSpace(clientID))
	cleanName := strings.TrimSpace(clientName)
	if cid == "" || cleanName == "" {
		return
	}
	devKey := "phone:" + cid
	wantName := formatPhoneReadingDeviceName(cleanName)
	updated := false

	a.readingMu.Lock()
	rLedger := loadReadingLedger(a.root)
	if dev := rLedger.Devices[devKey]; dev != nil && (dev.DeviceName != wantName || dev.ModelCode != "") {
		dev.DeviceName = wantName
		dev.ModelCode = ""
		dev.UpdatedAtUnix = time.Now().Unix()
		rLedger.Revision++
		_ = saveReadingLedger(a.root, rLedger)
		updated = true
	}
	a.readingMu.Unlock()

	if updated {
		a.invalidateStatusCache()
	}
}

func formatPhoneReadingDeviceName(clientName string) string {
	trimmed := strings.TrimSpace(clientName)
	if trimmed == "" {
		return "手机"
	}
	return trimmed
}

func buildPhoneReadingV2FromLedger(root, cid string, ledger map[string]map[string]map[string]int64, fallbackBook ShelfBook) (RawReadingV2, bool) {
	books := ledger[cid]
	if len(books) == 0 {
		return RawReadingV2{}, false
	}
	_, _, idToName := buildShelfBookKeyMaps(root)
	doc := RawReadingV2{
		Version: 1,
		Daily:   make(map[string]int64),
		Years:   make(map[int]int64),
		Books:   make(map[string]*RawReadingV2Book),
	}
	for bid, dayMap := range books {
		var bTotal int64
		bd := make(map[string]int64)
		for day, sec := range dayMap {
			if !isEightDigits(day) || sec <= 0 {
				continue
			}
			bd[day] = sec
			bTotal += sec
			doc.Daily[day] += sec
			doc.TotalSec += sec
			if yr, err := strconv.Atoi(day[:4]); err == nil && yr >= 1970 && yr <= 9999 {
				doc.Years[yr] += sec
			}
		}
		if bTotal <= 0 {
			continue
		}
		name := strings.TrimSpace(idToName[bid])
		if name == "" && bid == fallbackBook.ID {
			name = strings.TrimSpace(fallbackBook.Name)
		}
		if name == "" {
			name = bid
		}
		doc.Books[bid] = &RawReadingV2Book{
			ID:       bid,
			Name:     name,
			TotalSec: bTotal,
			Daily:    bd,
		}
	}
	if doc.TotalSec <= 0 {
		return RawReadingV2{}, false
	}
	return doc, true
}

func phoneReadingStatsFromDoc(doc RawReadingV2) legadoWebDavReadingDevice {
	out := legadoWebDavReadingDevice{
		Total: doc.TotalSec,
		Days:  make(map[string]int64, len(doc.Daily)),
		Years: make(map[string]int64, len(doc.Years)),
		Books: make(map[string]legadoWebDavReadingBook, len(doc.Books)),
	}
	for d, sec := range doc.Daily {
		if sec > 0 && isEightDigits(d) {
			out.Days[d] = sec
		}
	}
	for yr, sec := range doc.Years {
		if sec > 0 && yr >= 1970 && yr <= 9999 {
			out.Years[strconv.Itoa(yr)] = sec
		}
	}
	for bid, bk := range doc.Books {
		if bk == nil || bk.TotalSec <= 0 {
			continue
		}
		days := make(map[string]int64, len(bk.Daily))
		for d, sec := range bk.Daily {
			if sec > 0 && isEightDigits(d) {
				days[d] = sec
			}
		}
		out.Books[bid] = legadoWebDavReadingBook{
			Title:   strings.TrimSpace(bk.Name),
			Seconds: bk.TotalSec,
			Days:    days,
		}
	}
	return out
}

func mergePhoneReadingStatsJSON(existingRaw []byte, phoneDevID string, incoming legadoWebDavReadingDevice) ([]byte, bool, error) {
	rootMap := make(map[string]json.RawMessage)
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(existingRaw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &rootMap); err != nil || rootMap == nil {
			return nil, false, fmt.Errorf("解析 reading_stats_v1.json 失败: %w", err)
		}
	}

	var cur legadoWebDavReadingDevice
	hadExisting := false
	if prevRaw, ok := rootMap[phoneDevID]; ok && len(bytes.TrimSpace(prevRaw)) > 0 {
		if err := json.Unmarshal(prevRaw, &cur); err != nil || string(prevRaw) == "null" {
			return nil, false, errors.New("云端手机时长格式异常")
		}
		hadExisting = true
	}
	if cur.Days == nil {
		cur.Days = make(map[string]int64)
	}
	if cur.Years == nil {
		cur.Years = make(map[string]int64)
	}
	if cur.Books == nil {
		cur.Books = make(map[string]legadoWebDavReadingBook)
	}

	changed := !hadExisting
	for d, sec := range incoming.Days {
		if sec > cur.Days[d] {
			cur.Days[d] = sec
			changed = true
		}
	}
	for yr, sec := range incoming.Years {
		if sec > cur.Years[yr] {
			cur.Years[yr] = sec
			changed = true
		}
	}
	for bid, ib := range incoming.Books {
		cb := cur.Books[bid]
		if cb.Days == nil {
			cb.Days = make(map[string]int64)
		}
		if cb.Title == "" && ib.Title != "" {
			cb.Title = ib.Title
			changed = true
		}
		var bSum int64
		for d, sec := range ib.Days {
			if sec > cb.Days[d] {
				cb.Days[d] = sec
				changed = true
			}
		}
		for _, sec := range cb.Days {
			bSum += sec
		}
		wantSec := ib.Seconds
		if bSum > wantSec {
			wantSec = bSum
		}
		if wantSec > cb.Seconds {
			cb.Seconds = wantSec
			changed = true
		}
		cur.Books[bid] = cb
	}
	// Two routes can have disjoint books on the same day. The maximum
	// device total alone would lose part of that day. Aggregate the union
	// of book/day maxima without dropping old unattributed totals.
	bookDays := make(map[string]int64)
	for _, book := range cur.Books {
		for day, seconds := range book.Days {
			bookDays[day] += seconds
		}
	}
	for day, seconds := range bookDays {
		if seconds > cur.Days[day] {
			cur.Days[day] = seconds
			changed = true
		}
	}
	var sumDays int64
	yearTotals := make(map[string]int64)
	for day, sec := range cur.Days {
		sumDays += sec
		if isEightDigits(day) {
			yearTotals[day[:4]] += sec
		}
	}
	for year, seconds := range yearTotals {
		if seconds > cur.Years[year] {
			cur.Years[year] = seconds
			changed = true
		}
	}
	wantTotal := incoming.Total
	if sumDays > wantTotal {
		wantTotal = sumDays
	}
	if wantTotal > cur.Total {
		cur.Total = wantTotal
		changed = true
	}

	if !windowDevice(&cur) {
		return nil, false, errors.New("阅读统计超出原生范围，请检查日期、书名和时长")
	}
	if !changed && !hadExisting {
		return nil, false, nil
	}
	entryBytes, err := json.Marshal(cur)
	if err != nil {
		return nil, false, err
	}
	if hadExisting {
		var prev legadoWebDavReadingDevice
		if json.Unmarshal(rootMap[phoneDevID], &prev) == nil {
			canonical, _ := json.Marshal(prev)
			if bytes.Equal(canonical, entryBytes) {
				return nil, false, nil
			}
		}
	}
	rootMap[phoneDevID] = entryBytes
	out, err := json.Marshal(rootMap)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

func (a *App) upsertPhoneReadingLedgerEntry(cid, clientName string, peerLedger map[string]map[string]map[string]int64, fallbackBook ShelfBook) {
	books := peerLedger[cid]
	if len(books) == 0 {
		return
	}
	idToCanon, _, idToName := buildShelfBookKeyMaps(a.root)
	devKey := "phone:" + cid

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	rLedger := loadReadingLedger(a.root)
	dev := rLedger.Devices[devKey]
	changed := false
	if dev == nil {
		dev = &DeviceReadingContrib{
			DeviceID: devKey,
			Daily:    make(map[string]int64),
			Books:    make(map[string]*BookTimeContrib),
		}
		rLedger.Devices[devKey] = dev
		changed = true
	}
	if dev.Daily == nil {
		dev.Daily = make(map[string]int64)
	}
	if dev.Books == nil {
		dev.Books = make(map[string]*BookTimeContrib)
	}
	wantName := formatPhoneReadingDeviceName(clientName)
	if dev.DeviceName == "" || (strings.TrimSpace(clientName) != "" && dev.DeviceName != wantName) {
		dev.DeviceName = wantName
		changed = true
	}
	if dev.ModelCode != "" {
		dev.ModelCode = ""
		changed = true
	}

	dayTotals := make(map[string]int64)
	for bid, dayMap := range books {
		canon := idToCanon[bid]
		if canon == "" {
			if bid == fallbackBook.ID && strings.HasPrefix(fallbackBook.BookURL, "local://") {
				canon = strings.TrimSpace(fallbackBook.BookURL)
			} else {
				canon = "id:" + bid
			}
		}
		bkName := strings.TrimSpace(idToName[bid])
		if bkName == "" && bid == fallbackBook.ID {
			bkName = strings.TrimSpace(fallbackBook.Name)
		}
		bk := dev.Books[canon]
		if bk == nil {
			bk = &BookTimeContrib{
				Key:        canon,
				LastBookID: bid,
				Name:       bkName,
				Daily:      make(map[string]int64),
			}
			dev.Books[canon] = bk
			changed = true
		} else {
			if bk.Daily == nil {
				bk.Daily = make(map[string]int64)
			}
			if bk.Name == "" && bkName != "" {
				bk.Name = bkName
				changed = true
			}
		}
		for day, sec := range dayMap {
			if !isEightDigits(day) || sec <= 0 {
				continue
			}
			dayTotals[day] += sec
			if sec > bk.Daily[day] {
				bk.Daily[day] = sec
				changed = true
			}
		}
	}
	for day, sec := range dayTotals {
		if sec > dev.Daily[day] {
			dev.Daily[day] = sec
			changed = true
		}
	}
	if changed {
		dev.UpdatedAtUnix = time.Now().Unix()
		rLedger.Revision++
		_ = saveReadingLedger(a.root, rLedger)
	}
}

func (a *App) syncPhoneReadingStatsWebDav(ctx context.Context, cid string, fullDoc RawReadingV2) {
	const relPath = phoneStatsPath
	phoneDevID := phoneReadingStatsDeviceID(cid)
	phoneStats := phoneReadingStatsFromDoc(fullDoc)

	if ReadLegadoWebDavStatus(a.root, a.port).MatchesBox {
		existing, _, _, err := a.readWebDavLocalFile(relPath)
		if err != nil {
			log.Printf("[reader-sync] read local %s failed: %v", relPath, err)
			return
		}
		out, changed, err := mergePhoneReadingStatsJSON(existing, phoneDevID, phoneStats)
		if err != nil {
			log.Printf("[reader-sync] merge local %s failed: %v", relPath, err)
			return
		}
		if !changed {
			return
		}
		if err := a.writeWebDavLocalFile(relPath, out, time.Now().Unix()); err != nil {
			log.Printf("[reader-sync] write local %s failed: %v", relPath, err)
			return
		}
		if a.isLanSyncEnabled() {
			a.scheduleWebDavFileMirror(relPath)
		}
		return
	}

	ext := ReadRawExternalWebDav(a.root, a.port)
	if ext == nil || !ReadLegadoWebDavSyncContent(a.root).Library {
		return
	}
	if err := uploadPhoneHistory(ctx, ext, map[string]legadoWebDavReadingDevice{phoneDevID: phoneStats}); err != nil {
		log.Print("[reader-sync] 手机阅读时长待重试")
	}
}

type readerTimeLedger map[string]map[string]map[string]int64

// Only a single reader commit can run under opMu. The marker records the
// high-water marks for one book, not another copy of the entire time ledger.
type readerTimeCommit struct {
	Client, Book  string
	Days          map[string]int64
	Before, After [sha256.Size]byte
}

func saveReaderTimeLedger(path string, ledger readerTimeLedger) error {
	data, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	return writeFileAtomic0600(path, data)
}

func recoverReaderTimeCommit(ledgerPath, peersPath string, ledger readerTimeLedger) error {
	pending := ledgerPath + ".pending"
	data, err := os.ReadFile(pending)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var c readerTimeCommit
	if json.Unmarshal(data, &c) != nil || c.Client == "" || c.Book == "" || len(c.Days) == 0 {
		return errors.New("阅读时长恢复记录损坏，已保留原文件")
	}
	raw, err := os.ReadFile(peersPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	switch sha256.Sum256(raw) {
	case c.After:
		if ledger[c.Client] == nil {
			ledger[c.Client] = make(map[string]map[string]int64)
		}
		ledger[c.Client][c.Book] = c.Days
		if err := saveReaderTimeLedger(ledgerPath, ledger); err != nil {
			return err
		}
	case c.Before:
		// Nothing committed; calculate the delta again from the caller's report.
	default:
		return errors.New("阅读时长文件在恢复前发生变化，已保留原文件")
	}
	return os.Remove(pending)
}

func (a *App) applyReaderReadingTimeSync(ctx context.Context, clientID, clientName string, book ShelfBook, reported map[string]int64, direct bool) (int64, func(), error) {
	cid := sanitizeUploadFilename(strings.TrimSpace(clientID))
	if cid == "" {
		cid = "android-reader"
	}

	ledgerDir := filepath.Join(a.root, "legado-box")
	if err := os.MkdirAll(ledgerDir, 0o755); err != nil {
		return 0, nil, fmt.Errorf("创建账本目录失败: %w", err)
	}
	ledgerPath := filepath.Join(ledgerDir, "reader-peer-ledger.json")
	stateDir := filepath.Join(a.root, "kindle-legado", "data", "source-state")
	peersPath := filepath.Join(stateDir, "reading-time-peers-v1")
	ledger := make(readerTimeLedger)
	if lb, err := os.ReadFile(ledgerPath); err == nil {
		if json.Unmarshal(lb, &ledger) != nil || ledger == nil {
			return 0, nil, errors.New("阅读时长账本损坏，已保留原文件")
		}
	} else if !os.IsNotExist(err) {
		return 0, nil, err
	}
	if err := recoverReaderTimeCommit(ledgerPath, peersPath, ledger); err != nil {
		return 0, nil, err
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
	fullPhoneDoc, hasAnyPhoneData := buildPhoneReadingV2FromLedger(a.root, cid, ledger, book)
	if !hasAnyPhoneData {
		return 0, nil, nil
	}

	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return 0, nil, err
	}
	// Native WebDAV checkpoints replace the whole peer aggregate. A phone
	// already imported from the cloud cannot be identified in this flat file.
	// Keep per-client receipts independently; never add to an opaque total.
	if direct || (ReadRawExternalWebDav(a.root, a.port) != nil && ReadLegadoWebDavSyncContent(a.root).Library) {
		if totalDelta > 0 {
			if err := saveReaderTimeLedger(ledgerPath, ledger); err != nil {
				return 0, nil, err
			}
		}
		a.upsertPhoneReadingLedgerEntry(cid, clientName, ledger, book)
		// Direct clients own their cloud bucket. A LAN receipt must not
		// credit the device card again or trigger a second cloud write.
		if direct {
			return 0, nil, nil
		}
		return 0, func() { a.syncPhoneReadingStatsWebDav(ctx, cid, fullPhoneDoc) }, nil
	}

	var oldPeers, nextPeers []byte
	var err error
	if totalDelta > 0 {
		oldPeers, err = os.ReadFile(peersPath)
	} else {
		_, err = os.Stat(peersPath)
	}
	if err != nil && !os.IsNotExist(err) {
		return 0, nil, err
	}
	if os.IsNotExist(err) {
		nextPeers = FormatReadingTimeV2(fullPhoneDoc)
	} else if totalDelta > 0 {
		baseDoc, ok := ParseReadingTimeV2Full(oldPeers)
		if !ok {
			return 0, nil, errors.New("阅读时长文件损坏，已保留原文件")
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
		nextPeers = FormatReadingTimeV2(merged)
	}
	pending := ledgerPath + ".pending"
	if totalDelta > 0 {
		data, err := json.Marshal(readerTimeCommit{Client: cid, Book: book.ID, Days: ledger[cid][book.ID], Before: sha256.Sum256(oldPeers), After: sha256.Sum256(nextPeers)})
		if err != nil {
			return 0, nil, err
		}
		if err := writeFileAtomic0600(pending, data); err != nil {
			return 0, nil, err
		}
	}
	if nextPeers != nil {
		if err := writeFileAtomic0600(peersPath, nextPeers); err != nil {
			return 0, nil, err
		}
	}
	if totalDelta > 0 {
		if err := saveReaderTimeLedger(ledgerPath, ledger); err != nil {
			return 0, nil, err
		}
		if err := os.Remove(pending); err != nil {
			return 0, nil, err
		}
	}

	a.upsertPhoneReadingLedgerEntry(cid, clientName, ledger, book)
	return totalDelta, func() { a.syncPhoneReadingStatsWebDav(ctx, cid, fullPhoneDoc) }, nil
}
