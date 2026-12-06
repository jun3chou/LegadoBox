package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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

	res := BookAnnotationsResponse{
		OK:    true,
		Book:  *target,
		Items: []BookAnnotation{},
	}

	safeID := sanitizeUploadFilename(bookID)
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
		quote := strings.TrimSpace(raw.Quote)
		if quote == "" {
			quote = strings.TrimSpace(raw.Text)
		}
		note := strings.TrimSpace(raw.Note)
		if note == "" {
			note = strings.TrimSpace(raw.Comment)
		}
		kind := strings.ToLower(strings.TrimSpace(raw.Kind))
		if kind == "" {
			kind = strings.ToLower(strings.TrimSpace(raw.Type))
		}
		switch {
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
	sb.WriteString(fmt.Sprintf("- 统计：共 %d 条（笔记 %d · 划线 %d · 书签 %d）\n\n", res.Total, res.Notes, res.Highlights, res.Bookmarks))

	if len(res.Items) == 0 {
		sb.WriteString("暂无书签、划线或笔记。\n")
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
