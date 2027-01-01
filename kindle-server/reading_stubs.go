package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type ReadingStub struct {
	BookID           string `json:"bookId"`
	Name             string `json:"name,omitempty"`
	Author           string `json:"author,omitempty"`
	CoverFile        string `json:"coverFile,omitempty"`
	FinishedDate     string `json:"finishedDate,omitempty"` // YYYYMMDD
	FirstDate        string `json:"firstDate,omitempty"`    // YYYYMMDD
	TotalSec         int64  `json:"totalSec,omitempty"`
	ActiveDays       int    `json:"activeDays,omitempty"`
	AnnotationsCount int    `json:"annotationsCount,omitempty"`
	Rating           int    `json:"rating,omitempty"` // 0..5
	Note             string `json:"note,omitempty"`   // <= 120 runes
	Quote            string `json:"quote,omitempty"`  // <= 240 runes
	Color            string `json:"color,omitempty"`  // optional #rrggbb
	Seq              int    `json:"seq,omitempty"`
	UpdatedAt        int64  `json:"updatedAt,omitempty"`
}

type ReadingStubStore struct {
	Version int                    `json:"version"`
	NextSeq int                    `json:"nextSeq"`
	Items   map[string]ReadingStub `json:"items"`
}

func readingStubsPath(root string) string {
	return filepath.Join(root, "legado-box", "reading-stubs.json")
}

func emptyReadingStubStore() ReadingStubStore {
	return ReadingStubStore{
		Version: 1,
		NextSeq: 1,
		Items:   make(map[string]ReadingStub),
	}
}

func readReadingStubStore(root string) (ReadingStubStore, error) {
	data, err := os.ReadFile(readingStubsPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return emptyReadingStubStore(), nil
	}
	if err != nil {
		return ReadingStubStore{}, err
	}
	var st ReadingStubStore
	if err := json.Unmarshal(data, &st); err != nil {
		return ReadingStubStore{}, errors.New("票根数据文件已损坏")
	}
	if st.Items == nil {
		st.Items = make(map[string]ReadingStub)
	}
	if st.Version <= 0 {
		st.Version = 1
	}
	maxSeq := 0
	for _, it := range st.Items {
		if it.Seq > maxSeq {
			maxSeq = it.Seq
		}
	}
	if st.NextSeq <= maxSeq {
		st.NextSeq = maxSeq + 1
	}
	return st, nil
}

func saveReadingStubStore(root string, st ReadingStubStore) error {
	p := readingStubsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	if st.Version <= 0 {
		st.Version = 1
	}
	if st.Items == nil {
		st.Items = make(map[string]ReadingStub)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic0600(p, data)
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validStubDate(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	_, err := time.Parse("20060102", s)
	return err == nil
}

func validHexColor(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	rs := []rune(s)
	return string(rs[:maxRunes])
}

func sanitizeReadingStub(in ReadingStub) (ReadingStub, error) {
	out := in
	out.BookID = strings.TrimSpace(out.BookID)
	if out.BookID == "" {
		return ReadingStub{}, errors.New("缺少书籍 ID")
	}
	if utf8.RuneCountInString(out.BookID) > 160 || hasControlChar(out.BookID) {
		return ReadingStub{}, errors.New("无效的书籍 ID")
	}
	out.Name = truncateRunes(strings.TrimSpace(out.Name), 120)
	out.Author = truncateRunes(strings.TrimSpace(out.Author), 80)

	out.CoverFile = strings.TrimSpace(out.CoverFile)
	if utf8.RuneCountInString(out.CoverFile) > 200 ||
		strings.Contains(out.CoverFile, "/") ||
		strings.Contains(out.CoverFile, `\`) ||
		strings.Contains(out.CoverFile, "..") ||
		hasControlChar(out.CoverFile) {
		return ReadingStub{}, errors.New("无效的封面文件名")
	}

	out.FinishedDate = strings.TrimSpace(out.FinishedDate)
	if !validStubDate(out.FinishedDate) {
		return ReadingStub{}, errors.New("完读日期格式无效")
	}
	out.FirstDate = strings.TrimSpace(out.FirstDate)
	if !validStubDate(out.FirstDate) {
		return ReadingStub{}, errors.New("开读日期格式无效")
	}

	if out.TotalSec < 0 {
		out.TotalSec = 0
	}
	if out.ActiveDays < 0 {
		out.ActiveDays = 0
	}
	if out.AnnotationsCount < 0 {
		out.AnnotationsCount = 0
	}
	if out.Rating < 0 || out.Rating > 5 {
		return ReadingStub{}, errors.New("评分须在 0 到 5 之间")
	}

	out.Note = strings.TrimSpace(out.Note)
	if utf8.RuneCountInString(out.Note) > 120 {
		return ReadingStub{}, errors.New("短评最多 120 个字")
	}
	out.Quote = strings.TrimSpace(out.Quote)
	if utf8.RuneCountInString(out.Quote) > 240 {
		return ReadingStub{}, errors.New("摘录最多 240 个字")
	}

	out.Color = strings.ToLower(strings.TrimSpace(out.Color))
	if !validHexColor(out.Color) {
		return ReadingStub{}, errors.New("无效的主题色")
	}

	return out, nil
}

func recordFinishedBookStubs(root string, bookIDs []string, shelf []ShelfBook) error {
	if len(bookIDs) == 0 {
		return nil
	}
	st, err := readReadingStubStore(root)
	if err != nil {
		return err
	}
	byID := make(map[string]ShelfBook, len(shelf))
	for _, b := range shelf {
		byID[b.ID] = b
	}
	today := time.Now().Format("20060102")
	now := time.Now().Unix()
	changed := false

	for _, rawID := range bookIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || utf8.RuneCountInString(id) > 160 || hasControlChar(id) {
			continue
		}
		b, hasBook := byID[id]
		existing, exists := st.Items[id]
		if exists {
			if existing.FinishedDate == "" {
				existing.FinishedDate = today
			}
			if hasBook {
				if name := truncateRunes(strings.TrimSpace(b.Name), 120); name != "" {
					existing.Name = name
				}
				if author := truncateRunes(strings.TrimSpace(b.Author), 80); author != "" {
					existing.Author = author
				}
				if cover := strings.TrimSpace(b.CoverFile); cover != "" &&
					!strings.Contains(cover, "/") && !strings.Contains(cover, `\`) && !strings.Contains(cover, "..") {
					existing.CoverFile = cover
				}
				if b.AnnotationsCount > existing.AnnotationsCount {
					existing.AnnotationsCount = b.AnnotationsCount
				}
			}
			existing.UpdatedAt = now
			st.Items[id] = existing
			changed = true
			continue
		}
		entry := ReadingStub{
			BookID:       id,
			FinishedDate: today,
			Seq:          st.NextSeq,
			UpdatedAt:    now,
		}
		st.NextSeq++
		if hasBook {
			entry.Name = truncateRunes(strings.TrimSpace(b.Name), 120)
			entry.Author = truncateRunes(strings.TrimSpace(b.Author), 80)
			cover := strings.TrimSpace(b.CoverFile)
			if cover != "" && !strings.Contains(cover, "/") && !strings.Contains(cover, `\`) && !strings.Contains(cover, "..") {
				entry.CoverFile = cover
			}
			if b.AnnotationsCount > 0 {
				entry.AnnotationsCount = b.AnnotationsCount
			}
		}
		st.Items[id] = entry
		changed = true
	}

	if !changed {
		return nil
	}
	return saveReadingStubStore(root, st)
}

func (a *App) handleReadingStubs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.stubMu.Lock()
		st, err := readReadingStubStore(a.root)
		a.stubMu.Unlock()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list := make([]ReadingStub, 0, len(st.Items))
		for _, it := range st.Items {
			list = append(list, it)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Seq != list[j].Seq {
				return list[i].Seq < list[j].Seq
			}
			if list[i].UpdatedAt != list[j].UpdatedAt {
				return list[i].UpdatedAt < list[j].UpdatedAt
			}
			return list[i].BookID < list[j].BookID
		})
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"items":   list,
			"nextSeq": st.NextSeq,
		})

	case http.MethodPost:
		a.touchActivity()
		var payload ReadingStub
		dec := json.NewDecoder(io.LimitReader(r.Body, 256<<10))
		if err := dec.Decode(&payload); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		clean, err := sanitizeReadingStub(payload)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		a.stubMu.Lock()
		defer a.stubMu.Unlock()
		st, err := readReadingStubStore(a.root)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		existing, exists := st.Items[clean.BookID]
		if exists {
			clean.Seq = existing.Seq
			if clean.Name == "" {
				clean.Name = existing.Name
			}
			if clean.Author == "" {
				clean.Author = existing.Author
			}
			if clean.CoverFile == "" {
				clean.CoverFile = existing.CoverFile
			}
			if clean.FirstDate == "" {
				clean.FirstDate = existing.FirstDate
			}
			if clean.TotalSec == 0 {
				clean.TotalSec = existing.TotalSec
			}
			if clean.ActiveDays == 0 {
				clean.ActiveDays = existing.ActiveDays
			}
			if clean.AnnotationsCount == 0 {
				clean.AnnotationsCount = existing.AnnotationsCount
			}
		}
		if clean.Seq <= 0 {
			clean.Seq = st.NextSeq
			st.NextSeq++
		}
		clean.UpdatedAt = time.Now().Unix()
		st.Items[clean.BookID] = clean
		if err := saveReadingStubStore(a.root, st); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "保存票根失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"item":    clean,
			"nextSeq": st.NextSeq,
		})

	case http.MethodDelete:
		a.touchActivity()
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
			return
		}
		a.stubMu.Lock()
		defer a.stubMu.Unlock()
		st, err := readReadingStubStore(a.root)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_, existed := st.Items[id]
		if existed {
			delete(st.Items, id)
			if err := saveReadingStubStore(a.root, st); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "删除票根失败")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"deleted": existed,
		})

	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET、POST 或 DELETE")
	}
}
