package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxKindleCSVBytes = 32 << 20

func normalizeKindleCSVHeader(raw string) string {
	s := strings.TrimPrefix(raw, "\xEF\xBB\xBF")
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch r {
		case ' ', '\t', '_', '-', '"', '\'', '(', ')', '（', '）':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func cleanKindleCSVASIN(raw string) string {
	s := sanitizeImportText(raw, 64)
	switch strings.ToLower(s) {
	case "", "not available", "n/a", "na", "unknown", "null", "none", "-":
		return ""
	default:
		return s
	}
}

func parseKindleTimestamp(raw string, loc *time.Location) (time.Time, bool) {
	if loc == nil {
		loc = time.Local
	}
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if s == "" {
		return time.Time{}, false
	}
	switch strings.ToLower(s) {
	case "not available", "n/a", "null", "none", "-":
		return time.Time{}, false
	}

	// Numeric Unix timestamps (10-digit seconds or 13-digit milliseconds)
	isDigits := true
	for _, r := range s {
		if r < '0' || r > '9' {
			isDigits = false
			break
		}
	}
	if isDigits && (len(s) == 10 || len(s) == 13) {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			var dt time.Time
			if len(s) == 13 {
				dt = time.UnixMilli(n).In(loc)
			} else {
				dt = time.Unix(n, 0).In(loc)
			}
			if dt.Year() >= 1990 && dt.Year() <= 2100 {
				return dt, true
			}
			return time.Time{}, false
		}
	}

	// RFC3339 / RFC3339Nano
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if dt, err := time.Parse(layout, s); err == nil {
			dt = dt.In(loc)
			if dt.Year() >= 1990 && dt.Year() <= 2100 {
				return dt, true
			}
			return time.Time{}, false
		}
	}

	// Explicit timezone formats
	for _, layout := range []string{
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05.999 UTC",
		"2006-01-02 15:04:05 UTC",
		"2006-01-02T15:04:05.999 UTC",
		"2006-01-02T15:04:05 UTC",
		"2006-01-02 15:04:05 MST",
	} {
		if dt, err := time.Parse(layout, s); err == nil {
			dt = dt.In(loc)
			if dt.Year() >= 1990 && dt.Year() <= 2100 {
				return dt, true
			}
			return time.Time{}, false
		}
	}

	// Local-time formats (including date-only fallback)
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006/01/02 15:04:05",
		"2006-01-02",
		"2006/01/02",
		"20060102",
	} {
		if dt, err := time.ParseInLocation(layout, s, loc); err == nil {
			if dt.Year() >= 1990 && dt.Year() <= 2100 {
				return dt, true
			}
			return time.Time{}, false
		}
	}

	return time.Time{}, false
}

func parseKindleNumberAsMillis(raw string, multiplier int64) (int64, bool) {
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n * multiplier, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f*float64(multiplier) + 0.5), true
	}
	return 0, false
}

// ParseKindleReadingSessionCSV parses Amazon's Kindle.Devices.ReadingSession.csv
// (or compatible reading-session CSVs) into a canonical legadobox-reading-import-v1 payload.
func ParseKindleReadingSessionCSV(raw []byte, loc *time.Location, now time.Time) (*ReadingImportPayload, error) {
	if loc == nil {
		loc = time.Local
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, errors.New("上传的 CSV 文件为空")
	}

	r := csv.NewReader(bytes.NewReader(trimmed))
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	var header []string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return nil, errors.New("未在 CSV 中检测到有效的表头")
		}
		if err != nil {
			return nil, errors.New("CSV 格式解析失败，请确认文件未损坏（如 Kindle.Devices.ReadingSession.csv）")
		}
		nonEmpty := false
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				nonEmpty = true
				break
			}
		}
		if nonEmpty {
			header = rec
			break
		}
	}

	colASIN, colTitle, colAuthor := -1, -1, -1
	colStart, colEnd := -1, -1
	colMs, colSec, colMin := -1, -1, -1

	for idx, h := range header {
		key := normalizeKindleCSVHeader(h)
		switch key {
		case "asin", "contentid", "bookid", "itemasin", "resourceid":
			if colASIN < 0 {
				colASIN = idx
			}
		case "title", "bookname", "productname", "book", "name", "书名":
			if colTitle < 0 {
				colTitle = idx
			}
		case "author", "authors", "作者":
			if colAuthor < 0 {
				colAuthor = idx
			}
		case "starttimestamp", "starttime", "sessionstart", "timestamp", "date", "readingdate", "日期":
			if colStart < 0 {
				colStart = idx
			}
		case "endtimestamp", "endtime", "sessionend":
			if colEnd < 0 {
				colEnd = idx
			}
		case "totalreadingmillis", "readingmillis", "durationinms", "durationms", "millis", "milliseconds", "totalreadingtimeinms", "readingtimeinms":
			if colMs < 0 {
				colMs = idx
			}
		case "totalreadingseconds", "readingseconds", "durationsec", "durationseconds", "totalsec", "seconds", "duration":
			if colSec < 0 {
				colSec = idx
			}
		case "totalreadingminutes", "readingminutes", "durationmin", "minutes":
			if colMin < 0 {
				colMin = idx
			}
		}
	}

	hasDurCol := colMs >= 0 || colSec >= 0 || colMin >= 0
	if colStart < 0 || (!hasDurCol && colEnd < 0) {
		return nil, errors.New("未识别到 Kindle 阅读记录列，请上传包含 start_timestamp 与 total_reading_millis 的 Kindle.Devices.ReadingSession.csv")
	}

	cell := func(rec []string, idx int) string {
		if idx < 0 || idx >= len(rec) {
			return ""
		}
		return rec[idx]
	}

	type kdBookMeta struct {
		sourceBookID string
		title        string
		author       string
	}
	bookOrder := make([]string, 0)
	bookMeta := make(map[string]*kdBookMeta)
	bookDailyMs := make(map[string]map[string]int64)
	allDailyMs := make(map[string]int64)

	maxRowDurMs := int64(maxDailySecLimit) * 1000

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		startTime, okStart := parseKindleTimestamp(cell(rec, colStart), loc)
		if !okStart {
			continue
		}

		var durMs int64
		var hasDur bool
		if colMs >= 0 {
			durMs, hasDur = parseKindleNumberAsMillis(cell(rec, colMs), 1)
		}
		if !hasDur && colSec >= 0 {
			durMs, hasDur = parseKindleNumberAsMillis(cell(rec, colSec), 1000)
		}
		if !hasDur && colMin >= 0 {
			durMs, hasDur = parseKindleNumberAsMillis(cell(rec, colMin), 60000)
		}
		if (!hasDur || durMs <= 0) && colEnd >= 0 {
			if endTime, okEnd := parseKindleTimestamp(cell(rec, colEnd), loc); okEnd && endTime.After(startTime) {
				durMs = endTime.Sub(startTime).Milliseconds()
				hasDur = true
			}
		}
		if !hasDur || durMs <= 0 || durMs > maxRowDurMs {
			continue
		}

		dateKey := startTime.Format("20060102")
		allDailyMs[dateKey] += durMs

		asin := cleanKindleCSVASIN(cell(rec, colASIN))
		title := cleanKOReaderTitle(cell(rec, colTitle))
		author := cleanKOReaderAuthor(cell(rec, colAuthor))
		if asin == "" && title == "" {
			continue
		}

		var sbID string
		if asin != "" {
			sbID = "kd_" + strings.ToLower(asin)
		} else {
			sbID = "kd_t_" + stableBookHash12(normalizeImportTitle(title), normalizeImportAuthor(author))
		}
		dispTitle := title
		if dispTitle == "" {
			dispTitle = asin
		}

		meta, exists := bookMeta[sbID]
		if !exists {
			meta = &kdBookMeta{
				sourceBookID: sbID,
				title:        dispTitle,
				author:       author,
			}
			bookMeta[sbID] = meta
			bookOrder = append(bookOrder, sbID)
			bookDailyMs[sbID] = make(map[string]int64)
		} else {
			if title != "" && (meta.title == "" || meta.title == asin) {
				meta.title = title
			}
			if meta.author == "" && author != "" {
				meta.author = author
			}
		}
		bookDailyMs[sbID][dateKey] += durMs
	}

	allDaily := make(map[string]int64, len(allDailyMs))
	var sumAllDaily int64
	for d, ms := range allDailyMs {
		sec := (ms + 500) / 1000
		if sec > maxDailySecLimit {
			sec = maxDailySecLimit
		}
		if sec > 0 {
			allDaily[d] = sec
			sumAllDaily += sec
		}
	}

	books := make([]ReadingImportBookInput, 0, len(bookOrder))
	for _, sbID := range bookOrder {
		meta := bookMeta[sbID]
		dmMs := bookDailyMs[sbID]
		dm := make(map[string]int64, len(dmMs))
		var sumBk int64
		for d, ms := range dmMs {
			sec := (ms + 500) / 1000
			if sec > maxDailySecLimit {
				sec = maxDailySecLimit
			}
			if sec > 0 {
				dm[d] = sec
				sumBk += sec
			}
		}
		if sumBk <= 0 {
			continue
		}
		books = append(books, ReadingImportBookInput{
			SourceBookID: meta.sourceBookID,
			Title:        meta.title,
			Author:       meta.author,
			TotalSec:     sumBk,
			Daily:        dm,
		})
	}

	sort.Slice(books, func(i, j int) bool {
		if books[i].TotalSec != books[j].TotalSec {
			return books[i].TotalSec > books[j].TotalSec
		}
		if books[i].Title != books[j].Title {
			return books[i].Title < books[j].Title
		}
		return books[i].SourceBookID < books[j].SourceBookID
	})

	if len(books) > maxImportBooks {
		books = books[:maxImportBooks]
	}

	if len(allDaily) == 0 && len(books) == 0 {
		return nil, errors.New("未在 CSV 中找到有效的 Kindle 阅读记录")
	}

	payload := ReadingImportPayload{
		Schema:        readingImportSchemaV1,
		SourceID:      "kindle",
		SourceName:    "Kindle 原生",
		ExportedAt:    now.Format(time.RFC3339),
		TotalSec:      sumAllDaily,
		ExtraTotalSec: 0,
		Daily:         allDaily,
		Books:         books,
	}
	return ValidateReadingImportPayload(payload)
}

func (a *App) handleReadingImportKindlePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var csvBytes []byte
	var err error
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))

	if strings.HasPrefix(ct, "multipart/form-data") {
		if err = r.ParseMultipartForm(maxKindleCSVBytes + (2 << 20)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "上传表单解析失败，请确认 CSV 文件不超过 32 MB")
			return
		}
		f, _, fErr := r.FormFile("file")
		if fErr != nil {
			writeJSONError(w, http.StatusBadRequest, "请先选择 Kindle.Devices.ReadingSession.csv 文件")
			return
		}
		defer f.Close()
		csvBytes, err = readLimitedBytes(f, maxKindleCSVBytes, "上传的 CSV 文件超过 32 MB 上限")
		if err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
	} else {
		csvBytes, err = readLimitedBytes(r.Body, maxKindleCSVBytes, "上传的 CSV 文件超过 32 MB 上限")
		if err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
	}

	payload, err := ParseKindleReadingSessionCSV(csvBytes, time.Local, time.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp := a.buildReadingImportPreviewResponse(payload)
	writeJSON(w, http.StatusOK, resp)
}
