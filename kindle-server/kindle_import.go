package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxKindleCSVBytes      = 32 << 20
	maxKindleZipDepth      = 2
	maxKindleZipEntryBytes = 32 << 20
	maxKindleZipTotalBytes = 64 << 20
)

var kindleEbookTitleExts = []string{
	".azw8", ".azw3", ".azw", ".mobi", ".kfx", ".epub",
	".pdf", ".txt", ".fb2", ".djvu", ".cbz", ".cbr", ".docx", ".doc",
}

type kindleBookMetaEntry struct {
	title  string
	author string
}

type kindleCSVShard struct {
	name        string
	displayName string
	data        []byte
}

var errKindleNoReadingRows = errors.New("Kindle.zip 中没有有效的阅读记录")

const kindleZipRetry = "请重新下载并上传完整的 Kindle.zip，无需解压。"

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

func cleanKindleCSVTitle(raw string) string {
	s := sanitizeImportText(raw, 120)
	switch strings.ToLower(s) {
	case "", "not available", "n/a", "na", "unknown", "null", "none", "-":
		return ""
	}
	lower := strings.ToLower(s)
	for _, ext := range kindleEbookTitleExts {
		if strings.HasSuffix(lower, ext) && len(s) > len(ext) {
			s = strings.TrimSpace(s[:len(s)-len(ext)])
			break
		}
	}
	switch strings.ToLower(s) {
	case "", "not available", "n/a", "na", "unknown", "null", "none", "-":
		return ""
	default:
		return s
	}
}

func cleanKindleCSVAuthor(raw string) string {
	s := cleanKOReaderAuthor(raw)
	switch strings.ToLower(s) {
	case "", "not available", "na", "null", "none", "-":
		return ""
	default:
		return s
	}
}

func isZIPBytes(raw []byte) bool {
	return len(raw) >= 4 &&
		raw[0] == 'P' && raw[1] == 'K' &&
		(raw[2] == 3 || raw[2] == 5 || raw[2] == 7) &&
		(raw[3] == 4 || raw[3] == 6 || raw[3] == 8)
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

func parseKindleMetadataCSV(raw []byte, dst map[string]kindleBookMetaEntry) {
	if dst == nil {
		return
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return
	}
	r := csv.NewReader(bytes.NewReader(trimmed))
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	var header []string
	for {
		rec, err := r.Read()
		if err == io.EOF || err != nil {
			return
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

	colID, colDocID := -1, -1
	colTitle, colSortableTitle, colFilename, colAuthor := -1, -1, -1, -1
	for idx, h := range header {
		key := normalizeKindleCSVHeader(h)
		switch key {
		case "documentid", "docid", "asin", "contentid", "bookid", "itemasin", "resourceid":
			if colID < 0 {
				colID = idx
			}
		case "personaldocumentid":
			if colDocID < 0 {
				colDocID = idx
			}
		case "title", "productname", "bookname", "name", "书名":
			if colTitle < 0 {
				colTitle = idx
			}
		case "sortabletitle":
			if colSortableTitle < 0 {
				colSortableTitle = idx
			}
		case "filename", "file":
			if colFilename < 0 {
				colFilename = idx
			}
		case "author", "authors", "sortableauthorname", "seriesauthor", "作者":
			if colAuthor < 0 {
				colAuthor = idx
			}
		}
	}
	if (colID < 0 && colDocID < 0) || (colTitle < 0 && colSortableTitle < 0 && colFilename < 0 && colAuthor < 0) {
		return
	}

	cell := func(rec []string, idx int) string {
		if idx < 0 || idx >= len(rec) {
			return ""
		}
		return rec[idx]
	}

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		id := cleanKindleCSVASIN(cell(rec, colID))
		if id == "" && colDocID >= 0 {
			id = cleanKindleCSVASIN(cell(rec, colDocID))
		}
		if id == "" {
			continue
		}
		title := cleanKindleCSVTitle(cell(rec, colTitle))
		if title == "" && colSortableTitle >= 0 {
			title = cleanKindleCSVTitle(cell(rec, colSortableTitle))
		}
		if title == "" && colFilename >= 0 {
			title = cleanKindleCSVTitle(cell(rec, colFilename))
		}
		author := cleanKindleCSVAuthor(cell(rec, colAuthor))
		if title == "" && author == "" {
			continue
		}
		k := strings.ToUpper(id)
		cur := dst[k]
		if cur.title == "" && title != "" {
			cur.title = title
		}
		if cur.author == "" && author != "" {
			cur.author = author
		}
		dst[k] = cur
	}
}

// ParseKindleImportUpload parses an Amazon Kindle.zip archive (including
// a nested wrapper zip containing Kindle.zip) and rejects bare non-ZIP uploads.
func ParseKindleImportUpload(raw []byte, loc *time.Location, now time.Time) (*ReadingImportPayload, error) {
	if !isZIPBytes(raw) {
		return nil, errors.New("请直接上传亚马逊导出的 Kindle.zip 文件（无需解压）")
	}
	return ParseKindleArchiveZIP(raw, loc, now)
}

// ParseKindleArchiveZIP extracts reading sessions and resolves personal-document
// and store ASIN titles/authors from Amazon's Kindle.zip export archive.
func ParseKindleArchiveZIP(raw []byte, loc *time.Location, now time.Time) (*ReadingImportPayload, error) {
	type collected struct {
		primarySession   []kindleCSVShard
		fallbackSession  []kindleCSVShard
		docMetaCSVs      []kindleCSVShard
		libraryMetaCSVs  []kindleCSVShard
		insightsMetaCSVs []kindleCSVShard
		totalExtracted   int64
	}
	var col collected

	readEntry := func(f *zip.File, errMsg string, required bool, displayName string) ([]byte, bool, error) {
		remaining := int64(maxKindleZipTotalBytes) - col.totalExtracted
		if remaining <= 0 {
			return nil, false, errors.New("ZIP 压缩包解压后体积超过 64 MB 上限")
		}
		limit := int64(maxKindleZipEntryBytes)
		if remaining < limit {
			limit = remaining
		}
		rc, err := f.Open()
		if err != nil {
			if required {
				return nil, false, fmt.Errorf("无法读取 %s。%s", displayName, kindleZipRetry)
			}
			return nil, false, nil
		}
		b, readErr := readLimitedBytes(rc, limit, errMsg)
		_ = rc.Close()
		if readErr != nil {
			if required && (errors.Is(readErr, zip.ErrChecksum) || errors.Is(readErr, io.ErrUnexpectedEOF)) {
				return nil, false, fmt.Errorf("无法读取 %s。%s", displayName, kindleZipRetry)
			}
			return nil, false, readErr
		}
		col.totalExtracted += int64(len(b))
		return b, true, nil
	}

	var walkZip func(zipBytes []byte, prefix string, depth int) error
	walkZip = func(zipBytes []byte, prefix string, depth int) error {
		zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
		if err != nil {
			if depth == 0 {
				return errors.New("ZIP 压缩包格式无效或已损坏，请确认上传的是完整的 Kindle.zip")
			}
			return nil
		}
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			normName := strings.ReplaceAll(f.Name, "\\", "/")
			lowerName := strings.ToLower(normName)
			base := path.Base(lowerName)
			if strings.Contains(lowerName, "__macosx/") || strings.HasPrefix(base, "._") {
				continue
			}

			fullName := normName
			if prefix != "" {
				fullName = prefix + "!/" + normName
			}

			if strings.HasSuffix(base, ".zip") {
				if depth+1 >= maxKindleZipDepth {
					continue
				}
				b, ok, err := readEntry(f, "ZIP 压缩包内层文件体积超过上限", false, fullName)
				if err != nil {
					return err
				}
				if ok && isZIPBytes(b) {
					if err := walkZip(b, fullName, depth+1); err != nil {
						return err
					}
				}
				continue
			}

			if !strings.HasSuffix(base, ".csv") || base == "filedescriptions.csv" {
				continue
			}

			isPrimary := base == "kindle.devices.readingsession.csv" || strings.Contains(base, "readingsession")
			isInsights := strings.Contains(base, "sessions_with_adjustments") || strings.Contains(base, "reading-insights-sessions")
			isDocMeta := strings.Contains(base, "documentmetadata")
			isLibMeta := strings.Contains(base, "customerrelationshipindex") ||
				strings.Contains(base, "customerrelationshiptypes") ||
				strings.Contains(base, "contentupdates")
			if !isPrimary && !isInsights && !isDocMeta && !isLibMeta {
				continue
			}

			isReading := isPrimary || isInsights
			b, ok, err := readEntry(f, "ZIP 压缩包内 CSV 文件体积超过上限", isReading, fullName)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if !isReading && len(bytes.TrimSpace(b)) == 0 {
				continue
			}
			entry := kindleCSVShard{name: strings.ToLower(fullName), displayName: fullName, data: b}
			if isPrimary {
				col.primarySession = append(col.primarySession, entry)
			} else if isInsights {
				col.fallbackSession = append(col.fallbackSession, entry)
				if len(bytes.TrimSpace(b)) > 0 {
					col.insightsMetaCSVs = append(col.insightsMetaCSVs, entry)
				}
			} else if isDocMeta {
				col.docMetaCSVs = append(col.docMetaCSVs, entry)
			} else if isLibMeta {
				col.libraryMetaCSVs = append(col.libraryMetaCSVs, entry)
			}
		}
		return nil
	}

	if err := walkZip(raw, "", 0); err != nil {
		return nil, err
	}

	sortEntries := func(entries []kindleCSVShard) {
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].name < entries[j].name
		})
	}

	sortEntries(col.docMetaCSVs)
	sortEntries(col.libraryMetaCSVs)
	sortEntries(col.insightsMetaCSVs)
	sortEntries(col.primarySession)
	sortEntries(col.fallbackSession)

	metaMap := make(map[string]kindleBookMetaEntry)
	for _, e := range col.docMetaCSVs {
		parseKindleMetadataCSV(e.data, metaMap)
	}
	for _, e := range col.libraryMetaCSVs {
		parseKindleMetadataCSV(e.data, metaMap)
	}
	for _, e := range col.insightsMetaCSVs {
		parseKindleMetadataCSV(e.data, metaMap)
	}

	if len(col.primarySession) > 0 {
		payload, err := parseKindleReadingSessionCSVsWithMeta(col.primarySession, metaMap, loc, now)
		if err == nil {
			return payload, nil
		}
		if !errors.Is(err, errKindleNoReadingRows) || len(col.fallbackSession) == 0 {
			return nil, err
		}
	}
	if len(col.fallbackSession) > 0 {
		return parseKindleReadingSessionCSVsWithMeta(col.fallbackSession, metaMap, loc, now)
	}

	return nil, errors.New("压缩包内缺少 Kindle 阅读记录文件。" + kindleZipRetry)
}

type kindleSessionRow struct {
	startUnixNano int64
	endUnixNano   int64
	hasEnd        bool
	dateKey       string
	durMs         int64
	asin          string
	title         string
	author        string
}

type kindleSessionRowKey struct {
	startUnixNano int64
	endUnixNano   int64
	hasEnd        bool
	durMs         int64
	asinUpper     string
	titleNorm     string
}

// ParseKindleReadingSessionCSV parses Amazon's Kindle.Devices.ReadingSession.csv
// (or compatible reading-session CSVs) into a canonical legadobox-reading-import-v1 payload.
func ParseKindleReadingSessionCSV(raw []byte, loc *time.Location, now time.Time) (*ReadingImportPayload, error) {
	return parseKindleReadingSessionCSVsWithMeta([]kindleCSVShard{{data: raw}}, nil, loc, now)
}

func kindleRecordError(err error, got, want int) error {
	if e, ok := err.(*csv.ParseError); ok {
		if e.Err == csv.ErrFieldCount {
			return fmt.Errorf("第 %d 行有 %d 列，表头为 %d 列", e.StartLine, got, want)
		}
		return fmt.Errorf("第 %d 行的引号格式有误", e.StartLine)
	}
	return errors.New("无法读取阅读记录")
}

func parseKindleSessionRows(raw []byte, extMeta map[string]kindleBookMetaEntry, loc *time.Location) ([]kindleSessionRow, error) {
	if loc == nil {
		loc = time.Local
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("阅读记录文件为空")
	}

	// Preserve leading blank lines so errors point to the original file.
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1

	var header []string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return nil, errors.New("缺少阅读记录表头")
		}
		if err != nil {
			return nil, kindleRecordError(err, len(rec), r.FieldsPerRecord)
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

	colASIN, colDocID, colTitle, colAuthor := -1, -1, -1, -1
	colStart, colEnd := -1, -1
	colMs, colSec, colMin := -1, -1, -1

	for idx, h := range header {
		key := normalizeKindleCSVHeader(h)
		switch key {
		case "asin", "contentid", "bookid", "itemasin", "resourceid":
			if colASIN < 0 {
				colASIN = idx
			}
		case "personaldocumentid", "documentid", "docid":
			if colDocID < 0 {
				colDocID = idx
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
		case "totalreadingmillis", "readingmillis", "totalreadingmilliseconds", "readingmilliseconds", "durationinms", "durationms", "millis", "milliseconds", "totalreadingtimeinms", "readingtimeinms", "totalreadingtimeinmilliseconds", "readingtimeinmilliseconds":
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
		line, _ := r.FieldPos(0)
		return nil, fmt.Errorf("第 %d 行的表头缺少阅读时间字段", line)
	}

	// A missing column must not be interpreted as an empty duration, which
	// would incorrectly substitute the entire start-to-end interval.
	r.FieldsPerRecord = len(header)
	cell := func(rec []string, idx int) string {
		if idx < 0 || idx >= len(rec) {
			return ""
		}
		return rec[idx]
	}

	maxRowDurMs := int64(maxDailySecLimit) * 1000
	rows := make([]kindleSessionRow, 0)

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, kindleRecordError(err, len(rec), r.FieldsPerRecord)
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

		var endUnixNano int64
		var hasEnd bool
		if colEnd >= 0 {
			if endTime, okEnd := parseKindleTimestamp(cell(rec, colEnd), loc); okEnd {
				endUnixNano = endTime.UnixNano()
				hasEnd = true
				if !hasDur && endTime.After(startTime) {
					durMs = endTime.Sub(startTime).Milliseconds()
					hasDur = true
				}
			}
		}
		if !hasDur || durMs <= 0 || durMs > maxRowDurMs {
			continue
		}

		asin := cleanKindleCSVASIN(cell(rec, colASIN))
		if asin == "" && colDocID >= 0 {
			asin = cleanKindleCSVASIN(cell(rec, colDocID))
		}
		title := cleanKindleCSVTitle(cell(rec, colTitle))
		author := cleanKindleCSVAuthor(cell(rec, colAuthor))
		if asin != "" && extMeta != nil {
			if m, ok := extMeta[strings.ToUpper(asin)]; ok {
				if title == "" && m.title != "" {
					title = m.title
				}
				if author == "" && m.author != "" {
					author = m.author
				}
			}
		}

		rows = append(rows, kindleSessionRow{
			startUnixNano: startTime.UnixNano(),
			endUnixNano:   endUnixNano,
			hasEnd:        hasEnd,
			dateKey:       startTime.Format("20060102"),
			durMs:         durMs,
			asin:          asin,
			title:         title,
			author:        author,
		})
	}

	return rows, nil
}

func parseKindleReadingSessionCSVsWithMeta(shards []kindleCSVShard, extMeta map[string]kindleBookMetaEntry, loc *time.Location, now time.Time) (*ReadingImportPayload, error) {
	if len(shards) == 0 {
		return nil, errKindleNoReadingRows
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

	globalMaxCount := make(map[kindleSessionRowKey]int)

	for _, shard := range shards {
		rows, err := parseKindleSessionRows(shard.data, extMeta, loc)
		if err != nil {
			if shard.displayName != "" {
				return nil, fmt.Errorf("%s 解析失败（%w）。%s", shard.displayName, err, kindleZipRetry)
			}
			return nil, err
		}

		shardCounts := make(map[kindleSessionRowKey]int, len(rows))
		for _, row := range rows {
			key := kindleSessionRowKey{
				startUnixNano: row.startUnixNano,
				endUnixNano:   row.endUnixNano,
				hasEnd:        row.hasEnd,
				durMs:         row.durMs,
			}
			if row.asin != "" {
				key.asinUpper = strings.ToUpper(row.asin)
			} else {
				key.titleNorm = normalizeImportTitle(row.title)
			}
			shardCounts[key]++
			if shardCounts[key] <= globalMaxCount[key] {
				continue
			}

			allDailyMs[row.dateKey] += row.durMs
			if row.asin == "" && row.title == "" {
				continue
			}

			var sbID string
			if row.asin != "" {
				sbID = "kd_" + strings.ToLower(row.asin)
			} else {
				sbID = "kd_t_" + stableBookHash12(normalizeImportTitle(row.title), normalizeImportAuthor(row.author))
			}
			dispTitle := row.title
			if dispTitle == "" {
				dispTitle = row.asin
			}

			meta, exists := bookMeta[sbID]
			if !exists {
				meta = &kdBookMeta{
					sourceBookID: sbID,
					title:        dispTitle,
					author:       row.author,
				}
				bookMeta[sbID] = meta
				bookOrder = append(bookOrder, sbID)
				bookDailyMs[sbID] = make(map[string]int64)
			} else {
				if row.title != "" && (meta.title == "" || meta.title == row.asin) {
					meta.title = row.title
				}
				if meta.author == "" && row.author != "" {
					meta.author = row.author
				}
			}
			bookDailyMs[sbID][row.dateKey] += row.durMs
		}
		for k, cnt := range shardCounts {
			if cnt > globalMaxCount[k] {
				globalMaxCount[k] = cnt
			}
		}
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
		return nil, errKindleNoReadingRows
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

	var fileBytes []byte
	var err error
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))

	if strings.HasPrefix(ct, "multipart/form-data") {
		if err = r.ParseMultipartForm(maxKindleCSVBytes + (2 << 20)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "上传表单解析失败，请确认文件不超过 32 MB")
			return
		}
		f, _, fErr := r.FormFile("file")
		if fErr != nil {
			writeJSONError(w, http.StatusBadRequest, "请先选择亚马逊导出的 Kindle.zip 文件")
			return
		}
		defer f.Close()
		fileBytes, err = readLimitedBytes(f, maxKindleCSVBytes, "上传的文件超过 32 MB 上限")
		if err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
	} else {
		fileBytes, err = readLimitedBytes(r.Body, maxKindleCSVBytes, "上传的文件超过 32 MB 上限")
		if err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
	}

	payload, err := ParseKindleImportUpload(fileBytes, time.Local, time.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp := a.buildReadingImportPreviewResponse(payload)
	writeJSON(w, http.StatusOK, resp)
}
