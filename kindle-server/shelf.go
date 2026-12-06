package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

type rawShelfEntry struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	BookURL    string `json:"bookUrl"`
	TocURL     string `json:"tocUrl"`
	Name       string `json:"name"`
	Author     string `json:"author"`
	LastOpened int64  `json:"lastOpened"`
	CoverFile  string `json:"coverFile"`
}

type rawProgressEntry struct {
	Chapter         string `json:"chapter"`
	Offset          int64  `json:"offset"`
	Context         string `json:"context"`
	FinishedChapter string `json:"finishedChapter"`
}

type rawEpubMeta struct {
	Chapters []struct {
		Title string `json:"title"`
		Path  string `json:"path"`
	} `json:"chapters"`
}

type ShelfBook struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Author       string `json:"author"`
	Source       string `json:"source"`
	IsLocal      bool   `json:"isLocal"`
	BookURL      string `json:"bookUrl"`
	CoverFile    string `json:"coverFile"`
	HasCover     bool   `json:"hasCover"`
	LastOpened   int64  `json:"lastOpened"`
	ChapterTitle string `json:"chapterTitle"`
	ChapterIndex int    `json:"chapterIndex"`
	ChapterTotal int    `json:"chapterTotal"`
	ProgressPct  int    `json:"progressPct"`
	Finished     bool   `json:"finished"`
	Context      string `json:"context"`
	HasLocalFile bool   `json:"hasLocalFile"`
}

func ReadLegadoShelf(root string) []ShelfBook {
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	b, err := os.ReadFile(shelfPath)
	if err != nil {
		return []ShelfBook{}
	}
	var raw []rawShelfEntry
	if err := json.Unmarshal(b, &raw); err != nil {
		return []ShelfBook{}
	}

	coversDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")

	out := make([]ShelfBook, 0, len(raw))
	for _, entry := range raw {
		isLocal := entry.Source == "local-book" || strings.HasPrefix(entry.BookURL, "local://")
		safeCover := sanitizeUploadFilename(entry.CoverFile)
		hasCover := safeCover != "" && fileExists(filepath.Join(coversDir, safeCover))

		book := ShelfBook{
			ID:         entry.ID,
			Name:       strings.TrimSpace(entry.Name),
			Author:     strings.TrimSpace(entry.Author),
			Source:     entry.Source,
			IsLocal:    isLocal,
			BookURL:    entry.BookURL,
			CoverFile:  safeCover,
			HasCover:   hasCover,
			LastOpened: entry.LastOpened,
		}

		// Read progress JSON if present.
		safeID := sanitizeUploadFilename(entry.ID)
		var prog rawProgressEntry
		if safeID != "" {
			if pb, err := os.ReadFile(filepath.Join(progressDir, safeID+".json")); err == nil {
				if json.Unmarshal(pb, &prog) == nil {
					book.Context = strings.TrimSpace(prog.Context)
					book.Finished = strings.TrimSpace(prog.FinishedChapter) != ""
				}
			}
		}

		// Resolve local book metadata & downloadable file.
		if strings.HasPrefix(entry.BookURL, "local://") {
			hash := sanitizeUploadFilename(strings.TrimPrefix(entry.BookURL, "local://"))
			if hash != "" {
				bDir := filepath.Join(booksDir, hash)
				if findLocalShelfFile(bDir) != "" {
					book.HasLocalFile = true
				}
				if eb, err := os.ReadFile(filepath.Join(bDir, "epub.json")); err == nil {
					var meta rawEpubMeta
					if json.Unmarshal(eb, &meta) == nil && len(meta.Chapters) > 0 {
						book.ChapterTotal = len(meta.Chapters)
						if idx, ok := parseLocalChapterIndex(prog.Chapter); ok && idx >= 0 && idx < len(meta.Chapters) {
							book.ChapterIndex = idx + 1
							book.ChapterTitle = strings.TrimSpace(meta.Chapters[idx].Title)
							book.ProgressPct = (book.ChapterIndex * 100) / book.ChapterTotal
						}
					}
				}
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

	sort.Slice(out, func(i, j int) bool {
		if out[i].LastOpened != out[j].LastOpened {
			return out[i].LastOpened > out[j].LastOpened
		}
		return out[i].Name < out[j].Name
	})
	return out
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

func findLocalShelfFile(bookDir string) string {
	for _, cand := range []string{"book.epub", "book.txt", "book.azw3", "book.mobi", "book.pdf"} {
		p := filepath.Join(bookDir, cand)
		if fileExists(p) {
			return p
		}
	}
	entries, err := os.ReadDir(bookDir)
	if err != nil {
		return ""
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		lower := strings.ToLower(ent.Name())
		for _, ext := range []string{".epub", ".txt", ".azw3", ".mobi", ".pdf"} {
			if strings.HasSuffix(lower, ext) {
				return filepath.Join(bookDir, ent.Name())
			}
		}
	}
	return ""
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

// RenameShelfBook updates a book's display name in kindle-shelf.json.
func RenameShelfBook(root, id, newName string) (ShelfBook, error) {
	return UpdateShelfBookMeta(root, id, newName, nil)
}

// UpdateShelfBookMeta updates a book's display name (and optionally author) in
// kindle-shelf.json while preserving all unknown fields written by kindle-legado.
func UpdateShelfBookMeta(root, id, newName string, newAuthor *string) (ShelfBook, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ShelfBook{}, fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	cleaned := cleanShelfText(newName)
	if cleaned == "" {
		return ShelfBook{}, fmt.Errorf("%w: 书籍名称不能为空", ErrShelfBadInput)
	}
	if utf8.RuneCountInString(cleaned) > 200 {
		return ShelfBook{}, fmt.Errorf("%w: 书籍名称过长（最多 200 字）", ErrShelfBadInput)
	}
	var cleanedAuthor string
	if newAuthor != nil {
		cleanedAuthor = cleanShelfText(*newAuthor)
		if utf8.RuneCountInString(cleanedAuthor) > 200 {
			return ShelfBook{}, fmt.Errorf("%w: 作者名称过长（最多 200 字）", ErrShelfBadInput)
		}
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
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return ShelfBook{}, fmt.Errorf("解析书架数据失败: %w", err)
	}

	found := false
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		entryID, _ := entry["id"].(string)
		if strings.TrimSpace(entryID) == id {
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
	tmpPath := shelfPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return ShelfBook{}, fmt.Errorf("写入书架数据失败: %w", err)
	}
	if err := os.Rename(tmpPath, shelfPath); err != nil {
		_ = os.Remove(tmpPath)
		return ShelfBook{}, fmt.Errorf("更新 kindle-shelf.json 失败: %w", err)
	}

	for _, b := range ReadLegadoShelf(root) {
		if b.ID == id {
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
	if err := json.Unmarshal(trimmed, &entries); err != nil {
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

// DeleteShelfBook removes a book from kindle-shelf.json and cleans up orphaned progress, local book directory, and custom cover.
func DeleteShelfBook(root, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	if isLegadoRunningFn() {
		return fmt.Errorf("%w: 检测到开源阅读正在运行，为防止书架数据被覆盖，请先退出开源阅读后再删除", ErrShelfConflict)
	}

	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	rawBytes, err := os.ReadFile(shelfPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: 尚未找到书架数据", ErrShelfNotFound)
		}
		return fmt.Errorf("读取书架数据失败: %w", err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF}))
	var entries []map[string]any
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return fmt.Errorf("解析书架数据失败: %w", err)
	}

	remaining := make([]map[string]any, 0, len(entries))
	var removed map[string]any
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		entryID, _ := entry["id"].(string)
		if removed == nil && strings.TrimSpace(entryID) == id {
			removed = entry
			continue
		}
		remaining = append(remaining, entry)
	}
	if removed == nil {
		return fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}

	outBytes, err := json.MarshalIndent(remaining, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化书架数据失败: %w", err)
	}
	tmpPath := shelfPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("写入书架数据失败: %w", err)
	}
	if err := os.Rename(tmpPath, shelfPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("更新 kindle-shelf.json 失败: %w", err)
	}

	// Best-effort cleanup of orphaned progress, local book folder, and custom cover.
	if safeID := sanitizeUploadFilename(id); safeID != "" {
		_ = os.Remove(filepath.Join(root, "kindle-legado", "data", "progress", safeID+".json"))
	}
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
	removedCover, _ := removed["coverFile"].(string)
	if safeCover := sanitizeUploadFilename(removedCover); safeCover != "" && !isCoverReferenced(remaining, safeCover) {
		_ = os.Remove(filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", safeCover))
	}
	return nil
}
