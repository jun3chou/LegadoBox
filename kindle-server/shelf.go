package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrShelfConflict = errors.New("shelf conflict")
	ErrShelfBadInput = errors.New("shelf bad input")
	ErrShelfNotFound = errors.New("shelf not found")
)

// Some catalogues supply HTML while others use objects for these optional
// fields. Keep malformed metadata from invalidating the whole shelf.
type shelfIntroFields struct {
	Intro       json.RawMessage `json:"intro,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
}

func (f shelfIntroFields) shortIntro() string {
	for _, raw := range []json.RawMessage{f.Intro, f.Description} {
		var s string
		if len(raw) == 0 || len(raw) > 32<<10 || raw[0] != '"' || json.Unmarshal(raw, &s) != nil {
			continue
		}
		s = strings.Join(strings.Fields(zlibStripHTML(firstNRunes(s, 512))), " ")
		if s != "" {
			return firstNRunes(s, 160)
		}
	}
	return ""
}

// Synced shelves may report remoteFile as a flag instead of a filename.
// Only a real filename can override disk metadata. cloudOnly separately
// identifies a book whose contents are not available on the reader.
type shelfRemoteFile string

func (f *shelfRemoteFile) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true", "false", "null":
		*f = ""
		return nil
	default:
		return json.Unmarshal(data, (*string)(f))
	}
}

type rawShelfEntry struct {
	shelfIntroFields
	ID               string          `json:"id"`
	Source           string          `json:"source"`
	BookURL          string          `json:"bookUrl"`
	TocURL           string          `json:"tocUrl"`
	Name             string          `json:"name"`
	Author           string          `json:"author"`
	LastOpened       int64           `json:"lastOpened"`
	CoverFile        string          `json:"coverFile"`
	SkipShelfRefresh bool            `json:"skipShelfRefresh"`
	CloudOnly        bool            `json:"cloudOnly"`
	RemoteFile       shelfRemoteFile `json:"remoteFile"`
}

type rawProgressEntry struct {
	Chapter         string `json:"chapter"`
	Offset          int64  `json:"offset"`
	Context         string `json:"context"`
	FinishedChapter string `json:"finishedChapter"`
	FixedPage       *int   `json:"fixedPage"`
	Page            *int   `json:"page"`
	Document        string `json:"document"`
}

type rawEpubMeta struct {
	shelfIntroFields
	Chapters []rawBookChapterMeta `json:"chapters"`
}

type rawPdfOutlineItem struct {
	Page  *int   `json:"page"`
	Depth int    `json:"depth"`
	Label string `json:"label"`
	Title string `json:"title"`
}

type ShelfGroup struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
	Pinned     bool   `json:"pinned,omitempty"`
	ManualRank *int   `json:"manualRank,omitempty"`
}

type ShelfBook struct {
	progressStem     string
	shelfIndex       int
	RecentOrder      int                  `json:"recentOrder,omitempty"`
	ReaderProgress   *ReaderProgressState `json:"readerProgress,omitempty"`
	ReaderVersion    string               `json:"readerVersion,omitempty"`
	ID               string               `json:"id"`
	Intro            string               `json:"intro,omitempty"`
	Name             string               `json:"name"`
	Author           string               `json:"author"`
	Source           string               `json:"source"`
	IsLocal          bool                 `json:"isLocal"`
	BookURL          string               `json:"bookUrl"`
	CoverFile        string               `json:"coverFile"`
	HasCover         bool                 `json:"hasCover"`
	LastOpened       int64                `json:"lastOpened"`
	ChapterTitle     string               `json:"chapterTitle"`
	ChapterIndex     int                  `json:"chapterIndex"`
	ChapterTotal     int                  `json:"chapterTotal"`
	ProgressPct      int                  `json:"progressPct"`
	Finished         bool                 `json:"finished"`
	Context          string               `json:"context"`
	HasLocalFile     bool                 `json:"hasLocalFile"`
	PageMode         bool                 `json:"pageMode,omitempty"`
	AnnotationsCount int                  `json:"annotationsCount,omitempty"`
	Binding          string               `json:"binding,omitempty"`
	Pinned           bool                 `json:"pinned,omitempty"`
	GroupIDs         []string             `json:"groupIds,omitempty"`
	UnreadChapters   int                  `json:"unreadChapters,omitempty"`
	SkipShelfRefresh bool                 `json:"skipShelfRefresh,omitempty"`
	CloudOnly        bool                 `json:"cloudOnly,omitempty"`
	RemoteFile       string               `json:"remoteFile,omitempty"`
	WordCount        int64                `json:"wordCount,omitempty"`
	FileSize         int64                `json:"fileSize,omitempty"`
	ManualRank       *int                 `json:"manualRank,omitempty"`
}

func ReadLegadoShelf(root string) []ShelfBook {
	books, _ := ReadLegadoShelfWithMeta(root)
	return books
}

func ReadLegadoShelfSummary(root string) (int, *ShelfBook) {
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	b, err := os.ReadFile(shelfPath)
	if err != nil {
		return 0, nil
	}
	var raw []rawShelfEntry
	if err := json.Unmarshal(b, &raw); err != nil || len(raw) == 0 {
		return 0, nil
	}
	bestIdx := 0
	for i := 1; i < len(raw); i++ {
		if raw[i].LastOpened > raw[bestIdx].LastOpened {
			bestIdx = i
		}
	}
	entry := raw[bestIdx]
	recent := &ShelfBook{
		shelfIndex:  bestIdx,
		RecentOrder: 1,
		ID:          entry.ID,
		Name:        strings.TrimSpace(entry.Name),
		Author:      strings.TrimSpace(entry.Author),
		Source:      entry.Source,
		BookURL:     entry.BookURL,
		LastOpened:  entry.LastOpened,
	}
	return len(raw), recent
}

func compareShelfBooksRecent(a, b ShelfBook) int {
	if a.LastOpened != b.LastOpened {
		if a.LastOpened > b.LastOpened {
			return -1
		}
		return 1
	}
	if a.shelfIndex != b.shelfIndex {
		if a.shelfIndex < b.shelfIndex {
			return -1
		}
		return 1
	}
	return 0
}

func assignShelfRecentOrder(books []ShelfBook) {
	if len(books) == 0 {
		return
	}
	idx := make([]int, len(books))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		return compareShelfBooksRecent(books[idx[i]], books[idx[j]]) < 0
	})
	for rank, bi := range idx {
		books[bi].RecentOrder = rank + 1
	}
}

func pickRecentShelfBook(books []ShelfBook) *ShelfBook {
	if len(books) == 0 {
		return nil
	}
	bestIdx := 0
	for i := 1; i < len(books); i++ {
		best := books[bestIdx]
		cur := books[i]
		if cur.RecentOrder > 0 && best.RecentOrder > 0 {
			if cur.RecentOrder < best.RecentOrder {
				bestIdx = i
			}
			continue
		}
		if compareShelfBooksRecent(cur, best) < 0 {
			bestIdx = i
		}
	}
	b := books[bestIdx]
	return &b
}

func positiveRank(p *int) int {
	if p != nil && *p > 0 {
		return *p
	}
	return 0
}

func sortShelfBooks(books []ShelfBook, orderMode string) {
	sort.SliceStable(books, func(i, j int) bool {
		if books[i].Pinned != books[j].Pinned {
			return books[i].Pinned
		}
		switch orderMode {
		case shelfOrderManual:
			ra := positiveRank(books[i].ManualRank)
			rb := positiveRank(books[j].ManualRank)
			if ra != rb {
				return ra > 0 && (rb == 0 || ra < rb)
			}
		case shelfOrderTitle:
			if books[i].Name != books[j].Name {
				return books[i].Name < books[j].Name
			}
		}
		if books[i].RecentOrder > 0 && books[j].RecentOrder > 0 && books[i].RecentOrder != books[j].RecentOrder {
			return books[i].RecentOrder < books[j].RecentOrder
		}
		return compareShelfBooksRecent(books[i], books[j]) < 0
	})
}

func ReadLegadoShelfWithMeta(root string) ([]ShelfBook, []ShelfGroup) {
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	b, err := os.ReadFile(shelfPath)
	if err != nil {
		return []ShelfBook{}, []ShelfGroup{}
	}
	var raw []rawShelfEntry
	if err := json.Unmarshal(b, &raw); err != nil {
		return []ShelfBook{}, []ShelfGroup{}
	}

	coversDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")

	knownBookIDs := make(map[string]bool, len(raw))
	for _, entry := range raw {
		if id := strings.TrimSpace(entry.ID); id != "" {
			knownBookIDs[id] = true
		}
	}
	groupsMeta, bookGroupsMap, pinnedMap := readShelfGroupsDisk(root, knownBookIDs)
	unreadMap := readCatalogUpdatesDisk(root)
	manualOrderMap := readShelfManualOrderDisk(root)
	groupCounts := make(map[string]int, len(groupsMeta))

	out := make([]ShelfBook, 0, len(raw))
	for idx, entry := range raw {
		isLocal := entry.Source == "local-book" || strings.HasPrefix(entry.BookURL, "local://")
		safeCover := sanitizeUploadFilename(entry.CoverFile)
		hasCover := safeCover != "" && fileExists(filepath.Join(coversDir, safeCover))

		trimID := strings.TrimSpace(entry.ID)
		gids := bookGroupsMap[trimID]
		for _, gid := range gids {
			groupCounts[gid]++
		}

		book := ShelfBook{
			shelfIndex:       idx,
			ID:               entry.ID,
			Intro:            entry.shortIntro(),
			Name:             strings.TrimSpace(entry.Name),
			Author:           strings.TrimSpace(entry.Author),
			Source:           entry.Source,
			IsLocal:          isLocal,
			BookURL:          entry.BookURL,
			CoverFile:        safeCover,
			HasCover:         hasCover,
			LastOpened:       entry.LastOpened,
			Pinned:           pinnedMap[trimID],
			GroupIDs:         gids,
			UnreadChapters:   unreadMap[trimID],
			SkipShelfRefresh: entry.SkipShelfRefresh,
			CloudOnly:        entry.CloudOnly,
			RemoteFile:       strings.TrimSpace(string(entry.RemoteFile)),
		}
		if rank, ok := manualOrderMap[trimID]; ok && rank > 0 {
			r := rank
			book.ManualRank = &r
		}

		// Read progress JSON and annotation count if present.
		safeID := entry.progressID()
		book.progressStem = safeID
		if i := strings.IndexByte(safeID, '.'); i == 32 && len(safeID) == 65 {
			book.Binding = safeID[i+1:]
		}
		var prog rawProgressEntry
		if safeID != "" {
			if pb, err := os.ReadFile(filepath.Join(progressDir, safeID+".json")); err == nil {
				if json.Unmarshal(pb, &prog) == nil {
					book.Context = strings.TrimSpace(prog.Context)
					book.Finished = strings.TrimSpace(prog.FinishedChapter) != ""
				}
			}
			book.AnnotationsCount = countBookAnnotations(root, safeID)
		}

		// Resolve local book metadata & downloadable file.
		if strings.HasPrefix(entry.BookURL, "local://") {
			hash := sanitizeUploadFilename(strings.TrimPrefix(entry.BookURL, "local://"))
			if hash != "" {
				bDir := filepath.Join(booksDir, hash)
				localPath, size := localShelfFileInfo(bDir)
				book.HasLocalFile = localPath != ""
				book.FileSize = size
				applyLocalBookMeta(bDir, prog, &book, strings.ToLower(filepath.Ext(localPath)))
			}
		}

		if book.Finished {
			book.ProgressPct = 100
			if book.ChapterTotal > 0 && book.ChapterIndex == 0 {
				book.ChapterIndex = book.ChapterTotal
			}
		}

		out = append(out, book)
	}

	for i := range groupsMeta {
		groupsMeta[i].Count = groupCounts[groupsMeta[i].ID]
		if rank, ok := manualOrderMap[groupsMeta[i].ID]; ok && rank > 0 {
			r := rank
			groupsMeta[i].ManualRank = &r
		}
	}

	assignShelfRecentOrder(out)
	sortShelfBooks(out, readShelfOrderModeDisk(root))
	return out, groupsMeta
}

func parseLocalChapterIndex(chapter string) (int, bool) {
	if chapter == "" {
		return 0, false
	}
	pos := strings.LastIndex(chapter, "/")
	if pos < 0 || pos+1 >= len(chapter) {
		return 0, false
	}
	idx, err := strconv.Atoi(chapter[pos+1:])
	if err != nil {
		return 0, false
	}
	return idx, true
}

// Fixed-layout metadata may store a page count or a list of page descriptors.
type fixedPageCount int

func (n *fixedPageCount) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '[' {
		var pages []json.RawMessage
		if err := json.Unmarshal(data, &pages); err != nil {
			return err
		}
		*n = fixedPageCount(len(pages))
		return nil
	}
	return json.Unmarshal(data, (*int)(n))
}

type fixedEpubChapter struct {
	Title        string `json:"title"`
	ReadingBytes int64  `json:"reading_bytes"`
}

type fixedBookMeta struct {
	total    int
	chapters []fixedEpubChapter
	// A non-null entry marks a fixed insert, e.g. the cover or title page.
	fixedPages []*struct{}
}

func readFixedBookMeta(bDir string) fixedBookMeta {
	var result fixedBookMeta
	for _, name := range []string{"fixed.json", "epub-fixed.json"} {
		data, err := os.ReadFile(filepath.Join(bDir, name))
		if err != nil {
			continue
		}
		data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
		var meta struct {
			Extension  string            `json:"extension"`
			Pages      fixedPageCount    `json:"pages"`
			Items      []json.RawMessage `json:"items"`
			PageCount  int               `json:"pageCount"`
			TotalPages int               `json:"totalPages"`
			Count      int               `json:"count"`
			Epub       struct {
				Pages []*struct{} `json:"pages"`
				Comic bool        `json:"comic"`
			} `json:"epub"`
			Chapters []fixedEpubChapter `json:"chapters"`
		}
		if len(data) > 0 && data[0] == '[' {
			if json.Unmarshal(data, &meta.Pages) != nil {
				continue
			}
		} else if json.Unmarshal(data, &meta) != nil {
			continue
		}
		if result.total == 0 {
			for _, count := range []int{int(meta.Pages), meta.PageCount, meta.TotalPages, meta.Count, len(meta.Items)} {
				if count > 0 {
					result.total = count
					break
				}
			}
		}
		if name == "fixed.json" && result.total > 0 {
			if meta.Epub.Comic || (meta.Extension != "" && !strings.EqualFold(meta.Extension, "epub")) {
				return result
			}
			result.fixedPages = meta.Epub.Pages
			if len(result.fixedPages) == result.total && !slices.Contains(result.fixedPages, nil) {
				return result // Entirely fixed layout.
			}
		}
		if name == "epub-fixed.json" && len(meta.Chapters) > 0 && (result.total == 0 || len(meta.Chapters) == result.total) {
			result.chapters = meta.Chapters
			result.total = len(meta.Chapters)
		}
	}
	return result
}

func lookupPdfOutlineTitle(bDir string, curPage0 int) string {
	if bDir == "" || curPage0 < 0 {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(bDir, "pdf-outline.json"))
	if err != nil {
		return ""
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ""
	}
	var items []rawPdfOutlineItem
	if trimmed[0] == '[' {
		_ = json.Unmarshal(trimmed, &items)
	} else {
		var obj struct {
			Entries []rawPdfOutlineItem `json:"entries"`
			Items   []rawPdfOutlineItem `json:"items"`
			Outline []rawPdfOutlineItem `json:"outline"`
		}
		if json.Unmarshal(trimmed, &obj) == nil {
			switch {
			case len(obj.Entries) > 0:
				items = obj.Entries
			case len(obj.Items) > 0:
				items = obj.Items
			case len(obj.Outline) > 0:
				items = obj.Outline
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	bestPage := -1
	bestTitle := ""
	for _, it := range items {
		if it.Page == nil {
			continue
		}
		pg := *it.Page
		if pg < 0 || pg > curPage0 {
			continue
		}
		title := strings.TrimSpace(it.Label)
		if title == "" {
			title = strings.TrimSpace(it.Title)
		}
		if title == "" {
			continue
		}
		if pg >= bestPage {
			bestPage = pg
			bestTitle = title
		}
	}
	return bestTitle
}

func loadLocalChapterTitles(bDir string) []string {
	if bDir == "" {
		return nil
	}
	for _, name := range []string{"epub.json", "epub-fixed.json", "index.json"} {
		b, err := os.ReadFile(filepath.Join(bDir, name))
		if err != nil {
			continue
		}
		var meta rawEpubMeta
		if json.Unmarshal(b, &meta) != nil {
			meta.Chapters = nativeTXT(bDir, bytes.TrimSpace(b))
		}
		if len(meta.Chapters) > 0 {
			titles := make([]string, len(meta.Chapters))
			for i, ch := range meta.Chapters {
				titles[i] = strings.TrimSpace(ch.Title)
			}
			return titles
		}
	}
	return nil
}

func resolveProgressPageIndex(prog rawProgressEntry) (int, bool) {
	if prog.FixedPage != nil && *prog.FixedPage >= 0 {
		return *prog.FixedPage, true
	}
	if prog.Page != nil && *prog.Page >= 0 {
		return *prog.Page, true
	}
	return parseLocalChapterIndex(prog.Chapter)
}

func applyLocalBookMeta(bDir string, prog rawProgressEntry, book *ShelfBook, ext string) {
	// Mixed EPUBs share one index for fixed inserts and flowing chapters.
	if meta := readFixedBookMeta(bDir); meta.total > 0 {
		book.ChapterTotal = meta.total
		book.PageMode = len(meta.chapters) == 0
		if !book.PageMode {
			idx, ok := parseLocalChapterIndex(prog.Chapter)
			if !ok {
				idx, ok = resolveProgressPageIndex(prog)
			}
			if !ok || idx < 0 || idx >= meta.total {
				return
			}
			book.ChapterTitle = strings.TrimSpace(meta.chapters[idx].Title)
			book.ChapterIndex = idx + 1
			book.ProgressPct = meta.chapterProgress(idx, prog.Offset)
		} else if idx, ok := resolveProgressPageIndex(prog); ok && idx >= 0 {
			idx = min(idx, meta.total-1)
			book.ChapterIndex = idx + 1
			book.ProgressPct = int(int64(book.ChapterIndex) * 100 / int64(meta.total))
			book.ChapterTitle = lookupPdfOutlineTitle(bDir, idx)
		}
		return
	}

	// 2. Reflowable EPUB metadata (epub.json)
	if eb, err := os.ReadFile(filepath.Join(bDir, "epub.json")); err == nil {
		var meta rawEpubMeta
		if json.Unmarshal(eb, &meta) == nil && len(meta.Chapters) > 0 {
			if book.Intro == "" {
				book.Intro = meta.shortIntro()
			}
			book.ChapterTotal = len(meta.Chapters)
			book.WordCount = estimateChapterWords(meta.Chapters, 0, true)
			if idx, ok := parseLocalChapterIndex(prog.Chapter); ok && idx >= 0 && idx < len(meta.Chapters) {
				book.ChapterIndex = idx + 1
				book.ChapterTitle = strings.TrimSpace(meta.Chapters[idx].Title)
				if pct, okPct := computeEpubWeightedProgress(bDir, meta.Chapters, idx, prog.Offset); okPct {
					book.ProgressPct = pct
				} else {
					book.ProgressPct = (book.ChapterIndex * 100) / book.ChapterTotal
				}
			}
			return
		}
	}

	// 3. Generic 0.3.0 local index (index.json)
	if ib, err := os.ReadFile(filepath.Join(bDir, "index.json")); err == nil {
		var idxMeta struct {
			shelfIntroFields
			Chapters     []rawBookChapterMeta `json:"chapters"`
			Pages        []json.RawMessage    `json:"pages"`
			ChapterCount int                  `json:"chapterCount"`
			PageCount    int                  `json:"pageCount"`
			Count        int                  `json:"count"`
		}
		err := json.Unmarshal(ib, &idxMeta)
		if err != nil {
			idxMeta.Chapters = nativeTXT(bDir, bytes.TrimSpace(ib))
		}
		if err == nil || len(idxMeta.Chapters) > 0 {
			if book.Intro == "" {
				book.Intro = idxMeta.shortIntro()
			}
			if len(idxMeta.Chapters) > 0 {
				book.ChapterTotal = len(idxMeta.Chapters)
				var txtSize int64
				if ext == ".txt" {
					txtSize = book.FileSize
				}
				book.WordCount = estimateChapterWords(idxMeta.Chapters, txtSize, ext == ".epub")
				if idx, ok := parseLocalChapterIndex(prog.Chapter); ok && idx >= 0 && idx < len(idxMeta.Chapters) {
					book.ChapterIndex = idx + 1
					book.ChapterTitle = strings.TrimSpace(idxMeta.Chapters[idx].Title)
					if pct, okPct := computeIndexWeightedProgress(bDir, idxMeta.Chapters, idx, prog.Offset); okPct {
						book.ProgressPct = pct
					} else {
						book.ProgressPct = (book.ChapterIndex * 100) / book.ChapterTotal
					}
				}
				return
			}
			if total := len(idxMeta.Pages); total > 0 || idxMeta.PageCount > 0 {
				if total == 0 {
					total = idxMeta.PageCount
				}
				book.PageMode = true
				book.ChapterTotal = total
				if idx, ok := resolveProgressPageIndex(prog); ok && idx >= 0 {
					if idx >= total {
						idx = total - 1
					}
					book.ChapterIndex = idx + 1
					book.ProgressPct = (book.ChapterIndex * 100) / book.ChapterTotal
					book.ChapterTitle = lookupPdfOutlineTitle(bDir, idx)
				}
				return
			}
			total := idxMeta.ChapterCount
			if total == 0 {
				total = idxMeta.Count
			}
			if total > 0 {
				book.ChapterTotal = total
				if idx, ok := parseLocalChapterIndex(prog.Chapter); ok && idx >= 0 {
					if idx >= total {
						idx = total - 1
					}
					book.ChapterIndex = idx + 1
					book.ProgressPct = (book.ChapterIndex * 100) / book.ChapterTotal
				}
			}
		}
	}

	if book.WordCount == 0 && !book.PageMode && book.FileSize > 0 && ext == ".txt" {
		book.WordCount = book.FileSize / 3
		if book.WordCount < 1 {
			book.WordCount = 1
		}
	}
}

var supportedLocalBookExts = []string{
	".fb2.zip",
	".epub", ".txt", ".azw3", ".mobi", ".pdf",
	".fb2", ".fbz", ".html", ".htm", ".docx", ".rtf", ".cbz",
}

func findLocalShelfFile(bookDir string) string {
	p, _ := localShelfFileInfo(bookDir)
	return p
}

func localShelfFileInfo(bookDir string) (string, int64) {
	for _, base := range []string{"original", "book"} {
		for _, ext := range supportedLocalBookExts {
			p := filepath.Join(bookDir, base+ext)
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				return p, info.Size()
			}
		}
	}
	entries, _ := os.ReadDir(bookDir)
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		lower := strings.ToLower(ent.Name())
		for _, ext := range supportedLocalBookExts {
			if strings.HasSuffix(lower, ext) {
				if info, err := ent.Info(); err == nil {
					return filepath.Join(bookDir, ent.Name()), info.Size()
				}
			}
		}
	}
	return "", 0
}

func findShelfBookDownload(root, id string) (filePath, downloadName string, ok bool) {
	shelf := ReadLegadoShelf(root)
	for _, b := range shelf {
		if b.ID != id {
			continue
		}
		if !strings.HasPrefix(b.BookURL, "local://") {
			return "", "", false
		}
		hash := sanitizeUploadFilename(strings.TrimPrefix(b.BookURL, "local://"))
		if hash == "" {
			return "", "", false
		}
		p := findLocalShelfFile(filepath.Join(root, "kindle-legado", "data", "books", hash))
		if p == "" {
			return "", "", false
		}
		ext := filepath.Ext(p)
		if strings.HasSuffix(strings.ToLower(p), ".fb2.zip") {
			ext = ".fb2.zip"
		}
		safeTitle := sanitizeUploadFilename(b.Name)
		if safeTitle == "" {
			safeTitle = hash
		}
		if !strings.HasSuffix(strings.ToLower(safeTitle), strings.ToLower(ext)) {
			safeTitle += ext
		}
		return p, safeTitle, true
	}
	return "", "", false
}

func cleanShelfText(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, raw)
	return strings.TrimSpace(cleaned)
}

func decodeShelfForEdit(raw []byte, entries *[]map[string]any) error {
	if !json.Valid(raw) {
		return errors.New("书架格式无效")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(entries)
}

// RenameShelfBook updates a book's display name in kindle-shelf.json.
func RenameShelfBook(root, id, newName string) (ShelfBook, error) {
	return UpdateShelfBookMeta(root, id, newName, nil)
}

// UpdateShelfBookMeta updates a book's display name (and optionally author) in
// kindle-shelf.json while preserving all unknown fields written by kindle-legado.
func UpdateShelfBookMeta(root, id, newName string, newAuthor *string) (ShelfBook, error) {
	return updateShelfMeta(root, id, newName, newAuthor, &editFields{}, nil, nil)
}

func updateShelfMeta(root, id, newName string, newAuthor *string, fields *editFields, expected *rawShelfEntry, app *App) (ShelfBook, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ShelfBook{}, fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	cleaned := cleanShelfText(newName)
	if cleaned == "" {
		return ShelfBook{}, fmt.Errorf("%w: 书籍名称不能为空", ErrShelfBadInput)
	}
	if utf8.RuneCountInString(cleaned) > 200 || len(cleaned) > 255 {
		return ShelfBook{}, fmt.Errorf("%w: 书籍名称过长（最多 200 字且不超过 255 字节）", ErrShelfBadInput)
	}
	var cleanedAuthor string
	if newAuthor != nil {
		cleanedAuthor = cleanShelfText(*newAuthor)
		if utf8.RuneCountInString(cleanedAuthor) > 200 || len(cleanedAuthor) > 255 {
			return ShelfBook{}, fmt.Errorf("%w: 作者名称过长（最多 200 字且不超过 255 字节）", ErrShelfBadInput)
		}
	}
	live := isLegadoRunningFn()
	if live {
		if expected == nil {
			return ShelfBook{}, shelfChanged()
		}
		if err := liveReady(root, minLiveImportMemAvailBytes); err != nil {
			return ShelfBook{}, err
		}
	}
	var unlock func()
	if live || ReadLegadoVersion(root) == "0.7.1" {
		release, err := lockShelfSnapshot(root)
		if err != nil {
			return ShelfBook{}, fmt.Errorf("%w: 书架正在更新，请稍后重试", ErrShelfConflict)
		}
		unlock = release
		defer func() {
			if unlock != nil {
				unlock()
			}
		}()
	}

	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	rawBytes, err := os.ReadFile(shelfPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ShelfBook{}, fmt.Errorf("%w: 尚未找到书架数据", ErrShelfNotFound)
		}
		return ShelfBook{}, fmt.Errorf("读取书架数据失败: %w", err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF}))
	var entries []map[string]any
	if err := decodeShelfForEdit(trimmed, &entries); err != nil {
		return ShelfBook{}, fmt.Errorf("解析书架数据失败: %w", err)
	}

	found := false
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		entryID, _ := entry["id"].(string)
		if strings.TrimSpace(entryID) == id {
			get := func(k string) string { v, _ := entry[k].(string); return v }
			if expected != nil && (expected.ID != id || strings.TrimSpace(get("name")) != expected.Name || strings.TrimSpace(get("author")) != expected.Author || get("source") != expected.Source || get("bookUrl") != expected.BookURL) {
				return ShelfBook{}, shelfChanged()
			}
			fields.name = entry["name"] != cleaned
			author, _ := entry["author"].(string)
			fields.author = newAuthor != nil && author != cleanedAuthor
			entry["name"] = cleaned
			if newAuthor != nil {
				entry["author"] = cleanedAuthor
			}
			found = true
			break
		}
	}
	if !found {
		return ShelfBook{}, fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}

	outBytes, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return ShelfBook{}, fmt.Errorf("序列化书架数据失败: %w", err)
	}
	if app.isDeviceSleeping() || !live && isLegadoRunningFn() {
		return ShelfBook{}, shelfChanged()
	}
	if err := writeFileAtomic0600(shelfPath, outBytes); err != nil {
		return ShelfBook{}, fmt.Errorf("更新 kindle-shelf.json 失败: %w", err)
	}
	if unlock != nil {
		unlock()
		unlock = nil
	}

	for _, b := range ReadLegadoShelf(root) {
		if b.ID == id {
			overlayCustomCover(root, &b)
			return b, nil
		}
	}
	return ShelfBook{ID: id, Name: cleaned, Author: cleanedAuthor}, nil
}

func detectCoverImageExt(origFilename string, data []byte) (string, bool) {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return ".jpg", true
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
		return ".png", true
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "", false
	}
	ext := strings.ToLower(filepath.Ext(origFilename))
	switch ext {
	case ".jpg", ".jpeg":
		return ".jpg", true
	case ".png":
		return ".png", true
	}
	return "", false
}

func isCoverReferenced(entries []map[string]any, coverName string) bool {
	if coverName == "" {
		return false
	}
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if c, _ := entry["coverFile"].(string); sanitizeUploadFilename(c) == coverName {
			return true
		}
	}
	return false
}

// UpdateShelfBookCover saves a custom cover image into covers cache and binds it to kindle-shelf.json.
func UpdateShelfBookCover(root, id, origFilename string, imgData []byte) (ShelfBook, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ShelfBook{}, fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	if len(imgData) == 0 || len(imgData) > 10<<20 {
		return ShelfBook{}, fmt.Errorf("%w: 封面图片大小无效（最大 10 MB）", ErrShelfBadInput)
	}
	ext, ok := detectCoverImageExt(origFilename, imgData)
	if !ok {
		return ShelfBook{}, fmt.Errorf("%w: 封面仅支持 JPG / PNG 图片", ErrShelfBadInput)
	}
	if isLegadoRunningFn() {
		return ShelfBook{}, fmt.Errorf("%w: 检测到开源阅读正在运行，为防止书架数据被覆盖，请先退出开源阅读后再修改", ErrShelfConflict)
	}

	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	rawBytes, err := os.ReadFile(shelfPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ShelfBook{}, fmt.Errorf("%w: 尚未找到书架数据", ErrShelfNotFound)
		}
		return ShelfBook{}, fmt.Errorf("读取书架数据失败: %w", err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF}))
	var entries []map[string]any
	if err := decodeShelfForEdit(trimmed, &entries); err != nil {
		return ShelfBook{}, fmt.Errorf("解析书架数据失败: %w", err)
	}

	var targetEntry map[string]any
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		entryID, _ := entry["id"].(string)
		if strings.TrimSpace(entryID) == id {
			targetEntry = entry
			break
		}
	}
	if targetEntry == nil {
		return ShelfBook{}, fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}

	coversDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers")
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		return ShelfBook{}, fmt.Errorf("创建封面缓存目录失败: %w", err)
	}

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s:%d:", id, time.Now().UnixNano())
	_, _ = h.Write(imgData)
	newCoverName := fmt.Sprintf("%x%s", h.Sum(nil)[:16], ext)
	newCoverPath := filepath.Join(coversDir, newCoverName)
	if err := os.WriteFile(newCoverPath, imgData, 0o644); err != nil {
		return ShelfBook{}, fmt.Errorf("写入封面文件失败: %w", err)
	}

	oldCover, _ := targetEntry["coverFile"].(string)
	targetEntry["coverFile"] = newCoverName

	outBytes, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		_ = os.Remove(newCoverPath)
		return ShelfBook{}, fmt.Errorf("序列化书架数据失败: %w", err)
	}
	tmpPath := shelfPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		_ = os.Remove(newCoverPath)
		return ShelfBook{}, fmt.Errorf("写入书架数据失败: %w", err)
	}
	if err := os.Rename(tmpPath, shelfPath); err != nil {
		_ = os.Remove(tmpPath)
		_ = os.Remove(newCoverPath)
		return ShelfBook{}, fmt.Errorf("更新 kindle-shelf.json 失败: %w", err)
	}

	oldSafe := sanitizeUploadFilename(oldCover)
	if oldSafe != "" && oldSafe != newCoverName && !isCoverReferenced(entries, oldSafe) {
		_ = os.Remove(filepath.Join(coversDir, oldSafe))
	}

	for _, b := range ReadLegadoShelf(root) {
		if b.ID == id {
			return b, nil
		}
	}
	return ShelfBook{ID: id, CoverFile: newCoverName, HasCover: true}, nil
}

func cleanupLocalBookFileOnly(root string, removed map[string]any, remaining []map[string]any) {
	removedBookURL, _ := removed["bookUrl"].(string)
	if strings.HasPrefix(removedBookURL, "local://") {
		shared := false
		for _, entry := range remaining {
			if u, _ := entry["bookUrl"].(string); u == removedBookURL {
				shared = true
				break
			}
		}
		if !shared {
			if hash := sanitizeUploadFilename(strings.TrimPrefix(removedBookURL, "local://")); hash != "" {
				_ = os.RemoveAll(filepath.Join(root, "kindle-legado", "data", "books", hash))
			}
		}
	}
}

func cleanupRemovedShelfEntry(root string, removed map[string]any, remaining []map[string]any) {
	entryID, _ := removed["id"].(string)
	if safeID := sanitizeUploadFilename(strings.TrimSpace(entryID)); safeID != "" {
		_ = os.Remove(filepath.Join(root, "kindle-legado", "data", "progress", safeID+".json"))
		for _, annPath := range annotationFileCandidates(root, safeID) {
			_ = os.Remove(annPath)
		}
	}
	cleanupLocalBookFileOnly(root, removed, remaining)
	removedCover, _ := removed["coverFile"].(string)
	if safeCover := sanitizeUploadFilename(removedCover); safeCover != "" && !isCoverReferenced(remaining, safeCover) {
		_ = os.Remove(filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", safeCover))
	}
}

// DeleteShelfBook removes a book from kindle-shelf.json while preserving reading progress, annotations, and local book files (matching native kindle-legado).
func DeleteShelfBook(root, id string) error {
	return DeleteShelfBookWithOptions(root, id, false)
}

// DeleteShelfBookWithOptions removes a book from kindle-shelf.json and optionally purges reading progress, annotations, local book files, and custom cover.
func DeleteShelfBookWithOptions(root, id string, purge bool) error {
	n, err := DeleteShelfBooksBatchWithOptions(root, []string{id}, purge)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}
	return nil
}

// DeleteShelfBooksBatch removes multiple books from kindle-shelf.json atomically while preserving reading progress, annotations, and local book files.
func DeleteShelfBooksBatch(root string, ids []string) (int, error) {
	return DeleteShelfBooksBatchWithOptions(root, ids, false)
}

// DeleteShelfBooksBatchWithOptions removes multiple books from kindle-shelf.json atomically, updates 0.4.0 tombstones/groups, and optionally purges associated files.
func DeleteShelfBooksBatchWithOptions(root string, ids []string, purge bool) (int, error) {
	want := make(map[string]bool, len(ids))
	for _, rawID := range ids {
		if id := strings.TrimSpace(rawID); id != "" {
			want[id] = true
		}
	}
	if len(want) == 0 {
		return 0, fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	if isLegadoRunningFn() {
		return 0, fmt.Errorf("%w: 检测到开源阅读正在运行，为防止书架数据被覆盖，请先退出开源阅读后再删除", ErrShelfConflict)
	}

	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	rawBytes, err := os.ReadFile(shelfPath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, fmt.Errorf("%w: 尚未找到书架数据", ErrShelfNotFound)
		}
		return 0, fmt.Errorf("读取书架数据失败: %w", err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF}))
	var entries []map[string]any
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return 0, fmt.Errorf("解析书架数据失败: %w", err)
	}

	remaining := make([]map[string]any, 0, len(entries))
	removedList := make([]map[string]any, 0, len(want))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		entryID, _ := entry["id"].(string)
		if want[strings.TrimSpace(entryID)] {
			removedList = append(removedList, entry)
			continue
		}
		remaining = append(remaining, entry)
	}
	if len(removedList) == 0 {
		return 0, fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}

	outBytes, err := json.MarshalIndent(remaining, "", "  ")
	if err != nil {
		return 0, fmt.Errorf("序列化书架数据失败: %w", err)
	}
	tmpPath := shelfPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return 0, fmt.Errorf("写入书架数据失败: %w", err)
	}
	if err := os.Rename(tmpPath, shelfPath); err != nil {
		_ = os.Remove(tmpPath)
		return 0, fmt.Errorf("更新 kindle-shelf.json 失败: %w", err)
	}

	_ = appendShelfRemovedTombstones(root, removedList)
	_ = pruneRemovedFromShelfGroupsDisk(root, want)

	if purge {
		for _, removed := range removedList {
			cleanupRemovedShelfEntry(root, removed, remaining)
		}
	}
	return len(removedList), nil
}

func resolveLocalBookTotalUnits(bDir string) int {
	if meta := readFixedBookMeta(bDir); meta.total > 0 {
		return meta.total
	}
	if eb, err := os.ReadFile(filepath.Join(bDir, "epub.json")); err == nil {
		var meta rawEpubMeta
		if json.Unmarshal(eb, &meta) == nil && len(meta.Chapters) > 0 {
			return len(meta.Chapters)
		}
	}
	if ib, err := os.ReadFile(filepath.Join(bDir, "index.json")); err == nil {
		var idxMeta struct {
			Chapters     []json.RawMessage `json:"chapters"`
			Pages        []json.RawMessage `json:"pages"`
			ChapterCount int               `json:"chapterCount"`
			PageCount    int               `json:"pageCount"`
			Count        int               `json:"count"`
		}
		if n := len(nativeTXT(bDir, bytes.TrimSpace(ib))); n > 0 {
			return n
		}
		if json.Unmarshal(ib, &idxMeta) == nil {
			switch {
			case len(idxMeta.Chapters) > 0:
				return len(idxMeta.Chapters)
			case len(idxMeta.Pages) > 0:
				return len(idxMeta.Pages)
			case idxMeta.PageCount > 0:
				return idxMeta.PageCount
			case idxMeta.ChapterCount > 0:
				return idxMeta.ChapterCount
			case idxMeta.Count > 0:
				return idxMeta.Count
			}
		}
	}
	return 0
}

func resolveFinishedChapterValue(root string, entry rawShelfEntry, prog map[string]any) string {
	if existing, _ := prog["finishedChapter"].(string); strings.TrimSpace(existing) != "" {
		return strings.TrimSpace(existing)
	}
	if strings.HasPrefix(entry.BookURL, "local://") {
		hash := sanitizeUploadFilename(strings.TrimPrefix(entry.BookURL, "local://"))
		if hash != "" {
			if total := resolveLocalBookTotalUnits(filepath.Join(root, "kindle-legado", "data", "books", hash)); total > 0 {
				return fmt.Sprintf("local://%s/%d", hash, total-1)
			}
			if isLowerHexLen(entry.ID, 32) {
				return ""
			}
			if ch, _ := prog["chapter"].(string); strings.TrimSpace(ch) != "" {
				return strings.TrimSpace(ch)
			}
			return fmt.Sprintf("local://%s/0", hash)
		}
	}
	if isLowerHexLen(entry.ID, 32) {
		return ""
	}
	if ch, _ := prog["chapter"].(string); strings.TrimSpace(ch) != "" {
		return strings.TrimSpace(ch)
	}
	if toc := strings.TrimSpace(entry.TocURL); toc != "" {
		return toc
	}
	if bu := strings.TrimSpace(entry.BookURL); bu != "" {
		return bu
	}
	return "manual"
}

func jsonInt64Val(v any) (int64, bool) {
	switch n := v.(type) {
	case json.Number:
		iv, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return iv, true
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return 0, false
		}
		if n < -9223372036854775808 || n >= 9223372036854775808 {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

func isSyntheticManualProgress(obj map[string]any, entry rawShelfEntry) bool {
	if obj == nil || entry.LastOpened != 0 {
		return false
	}
	if obj["fixedPage"] != nil || obj["page"] != nil {
		return false
	}
	if offRaw, hasOff := obj["offset"]; hasOff && offRaw != nil {
		off, ok := jsonInt64Val(offRaw)
		if !ok || off != 0 {
			return false
		}
	}
	if ctxRaw, hasCtx := obj["context"]; hasCtx && ctxRaw != nil {
		ctx, ok := ctxRaw.(string)
		if !ok || strings.TrimSpace(ctx) != "" {
			return false
		}
	}
	doc, _ := obj["document"].(string)
	ch, _ := obj["chapter"].(string)
	return doc == "0000000000000000" || (doc == "" && strings.TrimSpace(ch) == "")
}

// SetShelfBooksFinished marks or unmarks shelf books as finished in native kindle-legado progress files.
func SetShelfBooksFinished(root string, ids []string, finished bool) (int, error) {
	unlock, lockErr := lockReaderCommit(root)
	if lockErr != nil {
		return 0, fmt.Errorf("%w: 书架或进度正在使用", ErrShelfConflict)
	}
	defer unlock()
	if isLegadoRunningFn() {
		return 0, fmt.Errorf("%w: 开源阅读运行中，请先退出后再修改已读完状态", ErrShelfConflict)
	}
	want := make(map[string]bool, len(ids))
	order := make([]string, 0, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if id != "" && !want[id] {
			want[id] = true
			order = append(order, id)
		}
	}
	if len(order) == 0 {
		return 0, fmt.Errorf("%w: 请先选择至少一本书籍", ErrShelfBadInput)
	}
	if len(order) > 200 {
		return 0, fmt.Errorf("%w: 单次最多操作 200 本书籍", ErrShelfBadInput)
	}

	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	shelfInfo, shelfStatErr := os.Stat(shelfPath)
	rawBytes, err := os.ReadFile(shelfPath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, fmt.Errorf("%w: 尚未找到书架数据", ErrShelfNotFound)
		}
		return 0, fmt.Errorf("读取书架数据失败: %w", err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF}))
	var entries []rawShelfEntry
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return 0, fmt.Errorf("解析书架数据失败: %w", err)
	}

	byID := make(map[string]rawShelfEntry, len(entries))
	for _, entry := range entries {
		if tid := strings.TrimSpace(entry.ID); tid != "" {
			byID[tid] = entry
		}
	}
	matched := make([]rawShelfEntry, 0, len(order))
	for _, id := range order {
		if entry, ok := byID[id]; ok {
			matched = append(matched, entry)
		}
	}
	if len(matched) == 0 {
		return 0, fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}

	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		return 0, fmt.Errorf("创建进度目录失败: %w", err)
	}

	updated := 0
	for _, entry := range matched {
		safeID := entry.progressID()
		if safeID == "" {
			continue
		}
		progPath := filepath.Join(progressDir, safeID+".json")
		origInfo, origErr := os.Stat(progPath)
		if !finished && os.IsNotExist(origErr) {
			updated++
			continue
		}
		if origErr != nil && !os.IsNotExist(origErr) {
			return updated, fmt.Errorf("读取进度状态失败: %w", origErr)
		}

		obj, readErr := readPositionObject(progPath)
		if readErr != nil {
			return updated, readErr
		}
		if !positionBelongsTo(obj, entry.Source, entry.TocURL) {
			return updated, fmt.Errorf("%w: 进度与书架绑定不符", ErrShelfConflict)
		}
		if !finished && obj != nil && isSyntheticManualProgress(obj, entry) {
			if err := os.Remove(progPath); err != nil && !os.IsNotExist(err) {
				return updated, fmt.Errorf("移除临时进度文件失败: %w", err)
			}
			updated++
			continue
		}
		if obj == nil {
			obj = map[string]any{
				"version": 1,
				"source":  entry.Source,
				"chapter": "",
				"offset":  0,
			}
			if toc := strings.TrimSpace(entry.TocURL); toc != "" {
				obj["toc"] = toc
			}
		}

		if finished {
			finCh := resolveFinishedChapterValue(root, entry, obj)
			if finCh == "" {
				return updated, fmt.Errorf("%w: 无法确认《%s》的末章，请在开源阅读中完成", ErrShelfBadInput, entry.Name)
			}
			if v, ok := jsonInt64Val(obj["version"]); !ok || v != 1 {
				obj["version"] = 1
			}
			if s, ok := obj["source"].(string); !ok || strings.TrimSpace(s) == "" {
				obj["source"] = entry.Source
			}
			if _, ok := obj["toc"].(string); !ok {
				obj["toc"] = entry.TocURL
			}
			if ch, _ := obj["chapter"].(string); strings.TrimSpace(ch) == "" {
				obj["chapter"] = finCh
			}
			if doc, ok := obj["document"].(string); !ok || len(doc) > 16 {
				obj["document"] = "0000000000000000"
			}
			if off, ok := jsonInt64Val(obj["offset"]); !ok || off < 0 || off > 2097152 {
				obj["offset"] = 0
			}
			if px, ok := jsonInt64Val(obj["px"]); !ok || px < 26 || px > 96 {
				obj["px"] = 42
			}
			if _, ok := obj["context"].(string); !ok {
				obj["context"] = ""
			}
			obj["finishedChapter"] = finCh
		} else {
			delete(obj, "finishedChapter")
		}

		outBytes, err := json.Marshal(obj)
		if err != nil {
			return updated, fmt.Errorf("序列化进度数据失败: %w", err)
		}
		tmpPath := progPath + ".tmp"
		if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
			_ = os.Remove(tmpPath)
			return updated, fmt.Errorf("写入进度数据失败: %w", err)
		}
		if err := os.Rename(tmpPath, progPath); err != nil {
			_ = os.Remove(tmpPath)
			return updated, fmt.Errorf("更新进度文件失败: %w", err)
		}

		// Preserve mtime so pickCurrentReceiptBookWithProgress is not hijacked by manual finished toggles.
		if origErr == nil {
			_ = os.Chtimes(progPath, origInfo.ModTime(), origInfo.ModTime())
		} else if shelfStatErr == nil {
			t := shelfInfo.ModTime().Add(-time.Second)
			_ = os.Chtimes(progPath, t, t)
		}
		updated++
	}
	return updated, nil
}
