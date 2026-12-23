package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// BookAnnotation represents a bookmark, highlight, or note created in kindle-legado 0.3.0+.
type BookAnnotation struct {
	Index        int    `json:"index"`
	Kind         string `json:"kind"`
	Chapter      string `json:"chapter,omitempty"`
	ChapterTitle string `json:"chapterTitle,omitempty"`
	Quote        string `json:"quote,omitempty"`
	Note         string `json:"note,omitempty"`
	Start        int64  `json:"start,omitempty"`
	End          int64  `json:"end,omitempty"`
	Page         int    `json:"page,omitempty"`
}

// BookAnnotationsResponse holds all parsed annotations and summary counts for one book.
type BookAnnotationsResponse struct {
	OK         bool             `json:"ok"`
	Book       ShelfBook        `json:"book"`
	Total      int              `json:"total"`
	Bookmarks  int              `json:"bookmarks"`
	Highlights int              `json:"highlights"`
	Notes      int              `json:"notes"`
	Items      []BookAnnotation `json:"items"`
}

type rawAnnotationEntry struct {
	Kind     string `json:"kind"`
	Type     string `json:"type"`
	Chapter  string `json:"chapter"`
	Document string `json:"document"`
	Quote    string `json:"quote"`
	Text     string `json:"text"`
	Note     string `json:"note"`
	Comment  string `json:"comment"`
	Start    int64  `json:"start"`
	End      int64  `json:"end"`
	Offset   int64  `json:"offset"`
	Page     *int   `json:"page"`
	FixedPg  *int   `json:"fixedPage"`
}

func parseRawAnnotationItems(data []byte) []rawAnnotationEntry {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '[' {
		var list []rawAnnotationEntry
		if json.Unmarshal(trimmed, &list) == nil {
			return list
		}
		return nil
	}
	var doc struct {
		Items      []rawAnnotationEntry `json:"items"`
		Bookmarks  []rawAnnotationEntry `json:"bookmarks"`
		Highlights []rawAnnotationEntry `json:"highlights"`
		Notes      []rawAnnotationEntry `json:"notes"`
	}
	if json.Unmarshal(trimmed, &doc) != nil {
		return nil
	}
	if len(doc.Items) > 0 {
		return doc.Items
	}
	var combined []rawAnnotationEntry
	for _, it := range doc.Bookmarks {
		if it.Kind == "" {
			it.Kind = "bookmark"
		}
		combined = append(combined, it)
	}
	for _, it := range doc.Highlights {
		if it.Kind == "" {
			it.Kind = "highlight"
		}
		combined = append(combined, it)
	}
	for _, it := range doc.Notes {
		if it.Kind == "" {
			it.Kind = "note"
		}
		combined = append(combined, it)
	}
	return combined
}

func annotationFileCandidates(root, safeID string) []string {
	if safeID == "" {
		return nil
	}
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	return []string{
		filepath.Join(progressDir, safeID+".json.annotations.json"),
		filepath.Join(progressDir, safeID+".annotations.json"),
	}
}

func readBookAnnotationsFile(root, safeID string) ([]byte, error) {
	var lastErr error
	for _, p := range annotationFileCandidates(root, safeID) {
		b, err := os.ReadFile(p)
		if err == nil {
			return b, nil
		}
		if !os.IsNotExist(err) {
			lastErr = err
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, os.ErrNotExist
}

func annotationFileStatSig(root, safeID string) fileSig {
	for _, p := range annotationFileCandidates(root, safeID) {
		if sig := fileStatSig(p); sig.exists {
			return sig
		}
	}
	return fileSig{}
}

func classifyAnnotationKind(raw rawAnnotationEntry) (kind, quote, note string) {
	quote = raw.Quote
	if quote == "" {
		quote = strings.TrimSpace(raw.Text)
	}
	note = raw.Note
	if note == "" {
		note = strings.TrimSpace(raw.Comment)
	}
	kind = strings.ToLower(strings.TrimSpace(raw.Kind))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(raw.Type))
	}
	switch {
	case raw.Start == raw.End && raw.Document != "" && kind == "":
		kind = "bookmark"
	case note != "":
		kind = "note"
	case kind == "bookmark":
		kind = "bookmark"
	case kind == "note":
		kind = "note"
	case quote != "":
		kind = "highlight"
	default:
		kind = "bookmark"
	}
	return kind, quote, note
}

func countBookAnnotations(root, safeID string) int {
	if safeID == "" {
		return 0
	}
	b, err := readBookAnnotationsFile(root, safeID)
	if err != nil {
		return 0
	}
	return len(parseRawAnnotationItems(b))
}

func countBookNotesAndHighlights(root, safeID string) int {
	if safeID == "" {
		return 0
	}
	b, err := readBookAnnotationsFile(root, safeID)
	if err != nil {
		return 0
	}
	n := 0
	for _, raw := range parseRawAnnotationItems(b) {
		kind, _, _ := classifyAnnotationKind(raw)
		if kind != "bookmark" {
			n++
		}
	}
	return n
}

// ReadBookAnnotations reads and enriches bookmarks, highlights, and notes for a shelf book.
func ReadBookAnnotations(root, bookID string) (BookAnnotationsResponse, error) {
	bookID = strings.TrimSpace(bookID)
	if bookID == "" {
		return BookAnnotationsResponse{}, fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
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
		return BookAnnotationsResponse{}, fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}
	return readBookAnnotationsForBook(root, *target)
}

func readBookAnnotationsForBook(root string, target ShelfBook) (BookAnnotationsResponse, error) {
	res := BookAnnotationsResponse{
		OK:    true,
		Book:  target,
		Items: []BookAnnotation{},
	}

	safeID := sanitizeUploadFilename(target.ID)
	if safeID == "" {
		return res, nil
	}
	b, err := readBookAnnotationsFile(root, safeID)
	if err != nil {
		if os.IsNotExist(err) {
			return res, nil
		}
		return res, fmt.Errorf("读取标注文件失败: %w", err)
	}

	var bDir string
	if strings.HasPrefix(target.BookURL, "local://") {
		if hash := sanitizeUploadFilename(strings.TrimPrefix(target.BookURL, "local://")); hash != "" {
			bDir = filepath.Join(root, "kindle-legado", "data", "books", hash)
		}
	}

	rawItems := parseRawAnnotationItems(b)
	for i, raw := range rawItems {
		kind, quote, note := classifyAnnotationKind(raw)

		switch kind {
		case "note":
			res.Notes++
		case "highlight":
			res.Highlights++
		default:
			res.Bookmarks++
		}

		page := 0
		if raw.FixedPg != nil && *raw.FixedPg >= 0 {
			page = *raw.FixedPg + 1
		} else if raw.Page != nil && *raw.Page >= 0 {
			page = *raw.Page + 1
		}

		chap := strings.TrimSpace(raw.Chapter)
		chapTitle := resolveAnnotationChapterTitle(bDir, chap, page)

		start := raw.Start
		if start == 0 && raw.Offset > 0 {
			start = raw.Offset
		}
		res.Items = append(res.Items, BookAnnotation{
			Index:        i + 1,
			Kind:         kind,
			Chapter:      chap,
			ChapterTitle: chapTitle,
			Quote:        quote,
			Note:         note,
			Start:        start,
			End:          raw.End,
			Page:         page,
		})
	}
	res.Total = len(res.Items)
	res.Book.AnnotationsCount = res.Total
	return res, nil
}

func resolveAnnotationChapterTitle(bDir, chapter string, page1Based int) string {
	if bDir != "" {
		if page1Based > 0 {
			if title := lookupPdfOutlineTitle(bDir, page1Based-1); title != "" {
				return fmt.Sprintf("第 %d 页 · %s", page1Based, title)
			}
			return fmt.Sprintf("第 %d 页", page1Based)
		}
		if idx, ok := parseLocalChapterIndex(chapter); ok && idx >= 0 {
			if chapters := loadLocalChapterTitles(bDir); idx < len(chapters) && chapters[idx] != "" {
				return chapters[idx]
			}
			return fmt.Sprintf("第 %d 章", idx+1)
		}
	}
	if page1Based > 0 {
		return fmt.Sprintf("第 %d 页", page1Based)
	}
	if idx, ok := parseLocalChapterIndex(chapter); ok && idx >= 0 {
		return fmt.Sprintf("第 %d 章", idx+1)
	}
	if chapter != "" && !strings.HasPrefix(chapter, "local://") && !strings.HasPrefix(chapter, "http") {
		return chapter
	}
	return ""
}

// FormatAnnotationsMarkdown renders book annotations into clean Obsidian/Notion-ready Markdown.
func FormatAnnotationsMarkdown(res BookAnnotationsResponse) string {
	return formatBookMarkdownBody(res, true)
}

// FormatNotesAndHighlightsMarkdown renders only notes and highlights for a book (excluding bookmarks).
func FormatNotesAndHighlightsMarkdown(res BookAnnotationsResponse) string {
	return formatBookMarkdownBody(filterHighlightsAndNotes(res), false)
}

func filterHighlightsAndNotes(res BookAnnotationsResponse) BookAnnotationsResponse {
	filtered := make([]BookAnnotation, 0, len(res.Items))
	notes, highlights := 0, 0
	for _, it := range res.Items {
		if it.Kind == "bookmark" {
			continue
		}
		if it.Kind == "note" {
			notes++
		} else {
			highlights++
		}
		filtered = append(filtered, it)
	}
	out := res
	out.Items = filtered
	out.Notes = notes
	out.Highlights = highlights
	out.Bookmarks = 0
	out.Total = len(filtered)
	return out
}

func formatBookMarkdownBody(res BookAnnotationsResponse, includeBookmarks bool) string {
	var sb strings.Builder
	title := strings.TrimSpace(res.Book.Name)
	if title == "" {
		title = res.Book.ID
	}
	sb.WriteString("# ")
	sb.WriteString(title)
	sb.WriteString("\n\n")
	if author := strings.TrimSpace(res.Book.Author); author != "" {
		sb.WriteString("- 作者：")
		sb.WriteString(author)
		sb.WriteByte('\n')
	}
	if includeBookmarks {
		sb.WriteString(fmt.Sprintf("- 统计：共 %d 条（笔记 %d · 划线 %d · 书签 %d）\n\n", res.Total, res.Notes, res.Highlights, res.Bookmarks))
	} else {
		sb.WriteString(fmt.Sprintf("- 统计：共 %d 条（笔记 %d · 划线 %d）\n\n", res.Total, res.Notes, res.Highlights))
	}

	if len(res.Items) == 0 {
		if includeBookmarks {
			sb.WriteString("暂无书签、划线或笔记。\n")
		} else {
			sb.WriteString("暂无划线或笔记。\n")
		}
		return sb.String()
	}

	lastChap := ""
	for _, it := range res.Items {
		chapHeading := strings.TrimSpace(it.ChapterTitle)
		if chapHeading == "" && it.Page > 0 {
			chapHeading = "第 " + strconv.Itoa(it.Page) + " 页"
		}
		if chapHeading != "" && chapHeading != lastChap {
			sb.WriteString("## ")
			sb.WriteString(chapHeading)
			sb.WriteString("\n\n")
			lastChap = chapHeading
		}

		switch it.Kind {
		case "note":
			if it.Quote != "" {
				sb.WriteString("> ")
				sb.WriteString(strings.ReplaceAll(it.Quote, "\n", "\n> "))
				sb.WriteString("\n\n")
			}
			sb.WriteString("**笔记**：")
			sb.WriteString(it.Note)
			sb.WriteString("\n\n")
		case "highlight":
			sb.WriteString("> ")
			sb.WriteString(strings.ReplaceAll(it.Quote, "\n", "\n> "))
			sb.WriteString("\n\n")
		default:
			if !includeBookmarks {
				continue
			}
			label := "书签"
			if it.Quote != "" {
				label += "：" + it.Quote
			}
			sb.WriteString("- ")
			sb.WriteString(label)
			sb.WriteString("\n\n")
		}
	}
	return sb.String()
}

// BookAnnotationsSummary summarizes annotation counts for a book in the shelf hub.
type BookAnnotationsSummary struct {
	BookID     string `json:"bookId"`
	BookName   string `json:"bookName"`
	Author     string `json:"author,omitempty"`
	HasCover   bool   `json:"hasCover,omitempty"`
	CoverFile  string `json:"coverFile,omitempty"`
	Total      int    `json:"total"`
	Notes      int    `json:"notes"`
	Highlights int    `json:"highlights"`
	Bookmarks  int    `json:"bookmarks"`
}

// AllAnnotationItem represents one aggregated annotation entry across the entire bookshelf.
type AllAnnotationItem struct {
	BookID       string `json:"bookId"`
	BookName     string `json:"bookName"`
	Author       string `json:"author,omitempty"`
	HasCover     bool   `json:"hasCover,omitempty"`
	CoverFile    string `json:"coverFile,omitempty"`
	Index        int    `json:"index"`
	Kind         string `json:"kind"`
	Chapter      string `json:"chapter,omitempty"`
	ChapterTitle string `json:"chapterTitle,omitempty"`
	Quote        string `json:"quote,omitempty"`
	Note         string `json:"note,omitempty"`
	Start        int64  `json:"start,omitempty"`
	End          int64  `json:"end,omitempty"`
	Page         int    `json:"page,omitempty"`
}

// AllAnnotationsResponse aggregates all annotations across all books on the shelf.
type AllAnnotationsResponse struct {
	OK         bool                     `json:"ok"`
	TotalBooks int                      `json:"totalBooks"`
	Total      int                      `json:"total"`
	Notes      int                      `json:"notes"`
	Highlights int                      `json:"highlights"`
	Bookmarks  int                      `json:"bookmarks"`
	Books      []BookAnnotationsSummary `json:"books"`
	Items      []AllAnnotationItem      `json:"items"`
}

// ReadAllShelfAnnotations collects notes and highlights across every bookshelf item (bookmarks excluded).
func ReadAllShelfAnnotations(root string) AllAnnotationsResponse {
	shelf := ReadLegadoShelf(root)
	out := AllAnnotationsResponse{
		OK:    true,
		Books: []BookAnnotationsSummary{},
		Items: []AllAnnotationItem{},
	}
	for _, book := range shelf {
		rawRes, err := readBookAnnotationsForBook(root, book)
		if err != nil {
			continue
		}
		res := filterHighlightsAndNotes(rawRes)
		if res.Total == 0 {
			continue
		}
		out.TotalBooks++
		out.Total += res.Total
		out.Notes += res.Notes
		out.Highlights += res.Highlights
		out.Books = append(out.Books, BookAnnotationsSummary{
			BookID:     res.Book.ID,
			BookName:   res.Book.Name,
			Author:     res.Book.Author,
			HasCover:   res.Book.HasCover,
			CoverFile:  res.Book.CoverFile,
			Total:      res.Total,
			Notes:      res.Notes,
			Highlights: res.Highlights,
		})
		for _, it := range res.Items {
			out.Items = append(out.Items, AllAnnotationItem{
				BookID:       res.Book.ID,
				BookName:     res.Book.Name,
				Author:       res.Book.Author,
				HasCover:     res.Book.HasCover,
				CoverFile:    res.Book.CoverFile,
				Index:        it.Index,
				Kind:         it.Kind,
				Chapter:      it.Chapter,
				ChapterTitle: it.ChapterTitle,
				Quote:        it.Quote,
				Note:         it.Note,
				Start:        it.Start,
				End:          it.End,
				Page:         it.Page,
			})
		}
	}
	return out
}

func yamlQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", " ")
	return `"` + s + `"`
}

// FormatObsidianAnnotationMarkdown prefixes FormatNotesAndHighlightsMarkdown output with Obsidian YAML frontmatter.
func FormatObsidianAnnotationMarkdown(res BookAnnotationsResponse) string {
	filtered := filterHighlightsAndNotes(res)
	title := strings.TrimSpace(filtered.Book.Name)
	if title == "" {
		title = filtered.Book.ID
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString("title: ")
	sb.WriteString(yamlQuote(title))
	sb.WriteByte('\n')
	if author := strings.TrimSpace(filtered.Book.Author); author != "" {
		sb.WriteString("author: ")
		sb.WriteString(yamlQuote(author))
		sb.WriteByte('\n')
	}
	sb.WriteString(fmt.Sprintf("total: %d\nnotes: %d\nhighlights: %d\ntags: [kindle-legado, reading-notes]\n---\n\n",
		filtered.Total, filtered.Notes, filtered.Highlights))
	sb.WriteString(FormatNotesAndHighlightsMarkdown(filtered))
	return sb.String()
}

// FormatAllShelfAnnotationsMarkdown combines shelf notes and highlights into one Markdown document.
func FormatAllShelfAnnotationsMarkdown(root string, bookIDs []string) (string, int) {
	shelf := ReadLegadoShelf(root)
	want := make(map[string]bool, len(bookIDs))
	for _, id := range bookIDs {
		if t := strings.TrimSpace(id); t != "" {
			want[t] = true
		}
	}

	var sections []string
	totalItems := 0
	totalNotes := 0
	totalHighlights := 0
	for _, b := range shelf {
		if len(want) > 0 && !want[b.ID] {
			continue
		}
		rawRes, err := readBookAnnotationsForBook(root, b)
		if err != nil {
			continue
		}
		res := filterHighlightsAndNotes(rawRes)
		if res.Total == 0 {
			continue
		}
		totalItems += res.Total
		totalNotes += res.Notes
		totalHighlights += res.Highlights
		sections = append(sections, strings.TrimSpace(FormatNotesAndHighlightsMarkdown(res)))
	}

	var sb strings.Builder
	sb.WriteString("# 全书架阅读笔记汇总\n\n")
	sb.WriteString(fmt.Sprintf("- 收录书籍：%d 本\n- 累计记录：共 %d 条（笔记 %d · 划线 %d）\n\n",
		len(sections), totalItems, totalNotes, totalHighlights))
	if len(sections) == 0 {
		sb.WriteString("暂无划线或笔记。\n")
		return sb.String(), 0
	}
	for i, sec := range sections {
		if i > 0 {
			sb.WriteString("\n---\n\n")
		}
		sb.WriteString(sec)
		sb.WriteByte('\n')
	}
	return sb.String(), len(sections)
}

// WriteAnnotationsZip writes one Markdown file per annotated book (excluding bookmarks) into w as a ZIP archive.
func WriteAnnotationsZip(w io.Writer, root string, bookIDs []string, obsidian bool) (int, error) {
	shelf := ReadLegadoShelf(root)
	want := make(map[string]bool, len(bookIDs))
	for _, id := range bookIDs {
		if t := strings.TrimSpace(id); t != "" {
			want[t] = true
		}
	}

	zw := zip.NewWriter(w)
	usedNames := make(map[string]int)
	count := 0
	for _, b := range shelf {
		if len(want) > 0 && !want[b.ID] {
			continue
		}
		rawRes, err := readBookAnnotationsForBook(root, b)
		if err != nil {
			continue
		}
		res := filterHighlightsAndNotes(rawRes)
		if res.Total == 0 {
			continue
		}
		base := sanitizeUploadFilename(res.Book.Name)
		if base == "" {
			base = sanitizeUploadFilename(res.Book.ID)
		}
		if base == "" {
			base = "book"
		}
		fileName := base + "-笔记.md"
		if obsidian {
			fileName = base + ".md"
		}
		lower := strings.ToLower(fileName)
		if n := usedNames[lower]; n > 0 {
			ext := filepath.Ext(fileName)
			stem := strings.TrimSuffix(fileName, ext)
			fileName = fmt.Sprintf("%s-%d%s", stem, n+1, ext)
		}
		usedNames[lower]++

		fw, err := zw.Create(fileName)
		if err != nil {
			_ = zw.Close()
			return count, err
		}
		var content string
		if obsidian {
			content = FormatObsidianAnnotationMarkdown(res)
		} else {
			content = FormatNotesAndHighlightsMarkdown(res)
		}
		if _, err := io.WriteString(fw, content); err != nil {
			_ = zw.Close()
			return count, err
		}
		count++
	}
	if err := zw.Close(); err != nil {
		return count, err
	}
	return count, nil
}
