package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
	Chapter string `json:"chapter"`
	Offset  int64  `json:"offset"`
	Context string `json:"context"`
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
