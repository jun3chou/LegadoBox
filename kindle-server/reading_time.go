package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ReadingTime holds daily and cumulative reading durations read from kindle-legado.
type ReadingTime struct {
	Date     string `json:"date,omitempty"`
	TodaySec int64  `json:"todaySec"`
	TotalSec int64  `json:"totalSec"`
	HasData  bool   `json:"hasData"`
}

// ReadLegadoReadingTime reads kindle-legado's persisted reading-time-v2 (0.3.0+) or legacy reading-time file.
func ReadLegadoReadingTime(root string, now time.Time) ReadingTime {
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time-v2")); err == nil {
		if rt := parseReadingTimeV2Bytes(b, now); rt.HasData {
			return rt
		}
	}
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time")); err == nil {
		return parseReadingTimeBytes(b, now)
	}
	return ReadingTime{}
}

func parseReadingTimeV2Bytes(b []byte, now time.Time) ReadingTime {
	trimmed := bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	rawLines := strings.Split(strings.ReplaceAll(string(trimmed), "\r\n", "\n"), "\n")

	var headerParsed bool
	var totalSec int64
	var todaySec int64
	var latestDate string
	todayStr := now.Format("20060102")
	hasToday := false

	for _, line := range rawLines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if !headerParsed {
			if len(fields) < 2 {
				return ReadingTime{}
			}
			ver, err1 := strconv.ParseInt(fields[0], 10, 64)
			tot, err2 := strconv.ParseInt(fields[1], 10, 64)
			if err1 != nil || err2 != nil || ver <= 0 || tot < 0 {
				return ReadingTime{}
			}
			totalSec = tot
			headerParsed = true
			continue
		}
		if !isEightDigits(fields[0]) || len(fields) < 2 {
			break
		}
		sec, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || sec < 0 {
			continue
		}
		if fields[0] > latestDate {
			latestDate = fields[0]
		}
		if fields[0] == todayStr {
			todaySec += sec
			hasToday = true
		}
	}

	if !headerParsed {
		return ReadingTime{}
	}
	if todaySec > totalSec {
		totalSec = todaySec
	}
	date := latestDate
	if hasToday {
		date = todayStr
	}
	return ReadingTime{
		Date:     date,
		TodaySec: todaySec,
		TotalSec: totalSec,
		HasData:  true,
	}
}

func parseReadingTimeBytes(b []byte, now time.Time) ReadingTime {
	trimmed := bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	fields := strings.Fields(string(trimmed))
	if len(fields) < 2 {
		return ReadingTime{}
	}
	dateStr := fields[0]
	if !isEightDigits(dateStr) {
		return ReadingTime{}
	}
	v1, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || v1 < 0 {
		return ReadingTime{}
	}

	totalSec := v1
	todayCand := v1
	if len(fields) >= 3 {
		v2, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || v2 < 0 {
			return ReadingTime{}
		}
		if v2 > totalSec {
			totalSec = v2
		} else {
			todayCand = v2
		}
	}

	var todaySec int64
	if dateStr == now.Format("20060102") {
		todaySec = todayCand
	}
	return ReadingTime{
		Date:     dateStr,
		TodaySec: todaySec,
		TotalSec: totalSec,
		HasData:  true,
	}
}

func isEightDigits(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < 8; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

type ReadingDayStat struct {
	Date string `json:"date"`
	Sec  int64  `json:"sec"`
}

type ReadingYearStat struct {
	Year int   `json:"year"`
	Sec  int64 `json:"sec"`
}

type ReadingBookStat struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Author     string `json:"author,omitempty"`
	CoverFile  string `json:"coverFile,omitempty"`
	HasCover   bool   `json:"hasCover"`
	InShelf    bool   `json:"inShelf"`
	Finished   bool   `json:"finished,omitempty"`
	TotalSec   int64  `json:"totalSec"`
	RecentSec  int64  `json:"recentSec"`
	YearSec    int64  `json:"yearSec"`
	LastDate   string           `json:"lastDate,omitempty"`
	ActiveDays int              `json:"activeDays"`
	Daily      []ReadingDayStat `json:"daily,omitempty"`
}

type ReadingStatsResponse struct {
	OK             bool              `json:"ok"`
	Format         string            `json:"format"`
	HasData        bool              `json:"hasData"`
	Today          string            `json:"today"`
	TodaySec       int64             `json:"todaySec"`
	WeekSec        int64             `json:"weekSec"`
	MonthSec       int64             `json:"monthSec"`
	TotalSec       int64             `json:"totalSec"`
	ActiveDays     int               `json:"activeDays"`
	CurrentStreak  int               `json:"currentStreak"`
	LongestStreak  int               `json:"longestStreak"`
	AvgDailySec    int64             `json:"avgDailySec"`
	Daily          []ReadingDayStat  `json:"daily"`
	Years          []ReadingYearStat `json:"years"`
	Books          []ReadingBookStat `json:"books"`
	TopBooksTotal  []ReadingBookStat `json:"topBooksTotal"`
	TopBooksRecent []ReadingBookStat `json:"topBooksRecent"`
}

func emptyReadingStatsResponse(format string, now time.Time) ReadingStatsResponse {
	return ReadingStatsResponse{
		OK:             true,
		Format:         format,
		HasData:        false,
		Today:          now.Format("20060102"),
		Daily:          []ReadingDayStat{},
		Years:          []ReadingYearStat{},
		Books:          []ReadingBookStat{},
		TopBooksTotal:  []ReadingBookStat{},
		TopBooksRecent: []ReadingBookStat{},
	}
}

// ReadLegadoReadingStats builds full daily, yearly, streak, and top-book reading stats.
func ReadLegadoReadingStats(root string, now time.Time) ReadingStatsResponse {
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time-v2")); err == nil {
		if stats, ok := parseReadingStatsV2(b, ReadLegadoShelf(root), now); ok {
			return stats
		}
	}
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time")); err == nil {
		rt := parseReadingTimeBytes(b, now)
		if rt.HasData {
			res := emptyReadingStatsResponse("v1", now)
			res.HasData = true
			res.TodaySec = rt.TodaySec
			res.TotalSec = rt.TotalSec
			if rt.Date != "" && rt.TodaySec > 0 {
				res.Daily = append(res.Daily, ReadingDayStat{Date: rt.Date, Sec: rt.TodaySec})
				res.ActiveDays = 1
				res.AvgDailySec = rt.TodaySec
				if rt.Date >= now.AddDate(0, 0, -6).Format("20060102") {
					res.WeekSec = rt.TodaySec
				}
				if rt.Date >= now.AddDate(0, 0, -29).Format("20060102") {
					res.MonthSec = rt.TodaySec
				}
				if rt.Date == res.Today || rt.Date == now.AddDate(0, 0, -1).Format("20060102") {
					res.CurrentStreak = 1
				}
				res.LongestStreak = 1
			}
			return res
		}
	}
	return emptyReadingStatsResponse("none", now)
}

func parseReadingStatsV2(b []byte, shelf []ShelfBook, now time.Time) (ReadingStatsResponse, bool) {
	trimmed := bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	rawLines := strings.Split(strings.ReplaceAll(string(trimmed), "\r\n", "\n"), "\n")

	var headerParsed bool
	var totalSec int64
	section := "daily"

	dailyMap := map[string]int64{}
	yearMap := map[int]int64{}
	bookOrder := []string{}
	bookMap := map[string]*ReadingBookStat{}
	bookDailyMap := map[string]map[string]int64{}

	todayStr := now.Format("20060102")
	yearPrefix := now.Format("2006")
	weekCutoff := now.AddDate(0, 0, -6).Format("20060102")
	monthCutoff := now.AddDate(0, 0, -29).Format("20060102")

	for _, rawLine := range rawLines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if !headerParsed {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return ReadingStatsResponse{}, false
			}
			ver, err1 := strconv.ParseInt(fields[0], 10, 64)
			tot, err2 := strconv.ParseInt(fields[1], 10, 64)
			if err1 != nil || err2 != nil || ver <= 0 || tot < 0 {
				return ReadingStatsResponse{}, false
			}
			totalSec = tot
			headerParsed = true
			continue
		}

		switch line {
		case "years":
			section = "years"
			continue
		case "books":
			section = "books"
			continue
		}

		switch section {
		case "daily":
			fields := strings.Fields(line)
			if len(fields) >= 2 && isEightDigits(fields[0]) {
				if sec, err := strconv.ParseInt(fields[1], 10, 64); err == nil && sec >= 0 {
					dailyMap[fields[0]] += sec
				}
			}
		case "years":
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				yr, err1 := strconv.Atoi(fields[0])
				sec, err2 := strconv.ParseInt(fields[1], 10, 64)
				if err1 == nil && err2 == nil && yr >= 1970 && yr <= 9999 && sec >= 0 {
					yearMap[yr] += sec
				}
			}
		case "books":
			bs, dayMap, ok := parseReadingV2BookLine(line)
			if !ok {
				continue
			}
			if prev, exists := bookMap[bs.ID]; exists {
				prev.TotalSec += bs.TotalSec
				if prev.Name == "" {
					prev.Name = bs.Name
				}
			} else {
				cp := bs
				bookMap[bs.ID] = &cp
				bookOrder = append(bookOrder, bs.ID)
			}
			if len(dayMap) > 0 {
				dm := bookDailyMap[bs.ID]
				if dm == nil {
					dm = make(map[string]int64, len(dayMap))
					bookDailyMap[bs.ID] = dm
				}
				for d, sec := range dayMap {
					dm[d] += sec
				}
			}
		}
	}

	if !headerParsed {
		return ReadingStatsResponse{}, false
	}

	res := emptyReadingStatsResponse("v2", now)
	res.HasData = true

	dates := make([]string, 0, len(dailyMap))
	var sumDaily int64
	for d, sec := range dailyMap {
		dates = append(dates, d)
		sumDaily += sec
		if d == todayStr {
			res.TodaySec += sec
		}
		if d >= weekCutoff && d <= todayStr {
			res.WeekSec += sec
		}
		if d >= monthCutoff && d <= todayStr {
			res.MonthSec += sec
		}
		if sec > 0 {
			res.ActiveDays++
		}
	}
	sort.Strings(dates)

	if totalSec < res.TodaySec {
		totalSec = res.TodaySec
	}
	if totalSec == 0 && sumDaily > 0 {
		totalSec = sumDaily
	}
	res.TotalSec = totalSec
	if res.ActiveDays > 0 {
		res.AvgDailySec = sumDaily / int64(res.ActiveDays)
	}

	for _, d := range dates {
		res.Daily = append(res.Daily, ReadingDayStat{Date: d, Sec: dailyMap[d]})
	}

	if len(yearMap) == 0 {
		for _, d := range dates {
			if yr, err := strconv.Atoi(d[:4]); err == nil {
				yearMap[yr] += dailyMap[d]
			}
		}
	}
	years := make([]int, 0, len(yearMap))
	for yr := range yearMap {
		years = append(years, yr)
	}
	sort.Ints(years)
	for _, yr := range years {
		res.Years = append(res.Years, ReadingYearStat{Year: yr, Sec: yearMap[yr]})
	}

	res.CurrentStreak, res.LongestStreak = computeReadingStreaks(dailyMap, now)

	shelfByID := make(map[string]ShelfBook, len(shelf))
	for _, b := range shelf {
		shelfByID[b.ID] = b
	}

	allBooks := make([]ReadingBookStat, 0, len(bookOrder))
	for _, id := range bookOrder {
		bs := *bookMap[id]
		if dm := bookDailyMap[id]; len(dm) > 0 {
			ds := make([]string, 0, len(dm))
			for d := range dm {
				ds = append(ds, d)
			}
			sort.Strings(ds)
			daily := make([]ReadingDayStat, 0, len(ds))
			for _, d := range ds {
				sec := dm[d]
				daily = append(daily, ReadingDayStat{Date: d, Sec: sec})
				if d > bs.LastDate {
					bs.LastDate = d
				}
				if d >= monthCutoff {
					bs.RecentSec += sec
				}
				if yearPrefix != "" && strings.HasPrefix(d, yearPrefix) {
					bs.YearSec += sec
				}
			}
			bs.Daily = daily
			bs.ActiveDays = len(daily)
		}
		if sb, ok := shelfByID[id]; ok {
			bs.InShelf = true
			bs.Finished = sb.Finished
			if sb.Name != "" {
				bs.Name = sb.Name
			}
			bs.Author = sb.Author
			bs.CoverFile = sb.CoverFile
			bs.HasCover = sb.HasCover
		}
		if bs.Name == "" {
			bs.Name = bs.ID
		}
		allBooks = append(allBooks, bs)
	}

	totalSorted := append([]ReadingBookStat(nil), allBooks...)
	sort.Slice(totalSorted, func(i, j int) bool {
		if totalSorted[i].TotalSec != totalSorted[j].TotalSec {
			return totalSorted[i].TotalSec > totalSorted[j].TotalSec
		}
		return totalSorted[i].LastDate > totalSorted[j].LastDate
	})
	fullBooks := make([]ReadingBookStat, 0, len(totalSorted))
	for _, b := range totalSorted {
		if b.TotalSec > 0 || b.YearSec > 0 {
			fullBooks = append(fullBooks, b)
		}
	}
	res.Books = fullBooks
	if len(totalSorted) > 10 {
		totalSorted = totalSorted[:10]
	}
	res.TopBooksTotal = totalSorted

	recentSorted := make([]ReadingBookStat, 0, len(allBooks))
	for _, b := range allBooks {
		if b.RecentSec > 0 {
			recentSorted = append(recentSorted, b)
		}
	}
	sort.Slice(recentSorted, func(i, j int) bool {
		if recentSorted[i].RecentSec != recentSorted[j].RecentSec {
			return recentSorted[i].RecentSec > recentSorted[j].RecentSec
		}
		return recentSorted[i].LastDate > recentSorted[j].LastDate
	})
	if len(recentSorted) > 10 {
		recentSorted = recentSorted[:10]
	}
	res.TopBooksRecent = recentSorted

	return res, true
}

func splitReadingV2DailyTokens(tail string) []string {
	return strings.FieldsFunc(tail, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
}

func parseReadingV2BookLine(line string) (ReadingBookStat, map[string]int64, bool) {
	firstQuote := strings.IndexByte(line, '"')
	if firstQuote <= 0 {
		return ReadingBookStat{}, nil, false
	}
	prefixFields := strings.Fields(line[:firstQuote])
	if len(prefixFields) < 2 {
		return ReadingBookStat{}, nil, false
	}
	id := strings.TrimSpace(prefixFields[0])
	totalSec, err := strconv.ParseInt(prefixFields[1], 10, 64)
	if id == "" || err != nil || totalSec < 0 {
		return ReadingBookStat{}, nil, false
	}

	rest := line[firstQuote:]
	endQuote := findClosingQuote(rest)
	var name, tail string
	if endQuote > 0 {
		quoted := rest[:endQuote+1]
		if unquoted, err := strconv.Unquote(quoted); err == nil {
			name = strings.TrimSpace(unquoted)
		} else {
			name = strings.TrimSpace(strings.Trim(quoted, `"`))
		}
		tail = rest[endQuote+1:]
	} else {
		name = strings.TrimSpace(strings.TrimPrefix(rest, `"`))
	}

	bs := ReadingBookStat{
		ID:       id,
		Name:     name,
		TotalSec: totalSec,
	}
	var dayMap map[string]int64
	for _, tok := range splitReadingV2DailyTokens(tail) {
		colon := strings.IndexByte(tok, ':')
		if colon <= 0 {
			continue
		}
		d := tok[:colon]
		secStr := tok[colon+1:]
		if !isEightDigits(d) {
			continue
		}
		sec, err := strconv.ParseInt(secStr, 10, 64)
		if err != nil || sec <= 0 {
			continue
		}
		if dayMap == nil {
			dayMap = make(map[string]int64)
		}
		dayMap[d] += sec
	}
	return bs, dayMap, true
}

func findClosingQuote(s string) int {
	if len(s) < 2 || s[0] != '"' {
		return -1
	}
	escaped := false
	for i := 1; i < len(s); i++ {
		if escaped {
			escaped = false
			continue
		}
		if s[i] == '\\' {
			escaped = true
			continue
		}
		if s[i] == '"' {
			return i
		}
	}
	return -1
}

func computeReadingStreaks(dailyMap map[string]int64, now time.Time) (int, int) {
	loc := now.Location()
	activeDates := make([]string, 0, len(dailyMap))
	for d, sec := range dailyMap {
		if sec > 0 && isEightDigits(d) {
			activeDates = append(activeDates, d)
		}
	}
	if len(activeDates) == 0 {
		return 0, 0
	}
	sort.Strings(activeDates)

	longest := 0
	run := 0
	var prevTime time.Time
	for _, d := range activeDates {
		t, err := time.ParseInLocation("20060102", d, loc)
		if err != nil {
			continue
		}
		if run > 0 && prevTime.AddDate(0, 0, 1).Format("20060102") == d {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		prevTime = t
	}

	cur := 0
	cursor := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if dailyMap[cursor.Format("20060102")] <= 0 {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for dailyMap[cursor.Format("20060102")] > 0 {
		cur++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return cur, longest
}

// RawReadingV2Book holds full structured per-book reading time from reading-time-v2.
type RawReadingV2Book struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	TotalSec int64            `json:"totalSec"`
	Daily    map[string]int64 `json:"daily"`
}

// RawReadingV2 holds the complete parsed representation of kindle-legado's reading-time-v2 file.
type RawReadingV2 struct {
	Version  int64                      `json:"version"`
	TotalSec int64                      `json:"totalSec"`
	Daily    map[string]int64           `json:"daily"`
	Years    map[int]int64              `json:"years"`
	Books    map[string]*RawReadingV2Book `json:"books"`
}

// ParseReadingTimeV2Full parses reading-time-v2 into an editable, round-trippable structure.
func ParseReadingTimeV2Full(b []byte) (RawReadingV2, bool) {
	trimmed := bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	rawLines := strings.Split(strings.ReplaceAll(string(trimmed), "\r\n", "\n"), "\n")

	doc := RawReadingV2{
		Version: 1,
		Daily:   make(map[string]int64),
		Years:   make(map[int]int64),
		Books:   make(map[string]*RawReadingV2Book),
	}

	headerParsed := false
	section := "daily"

	for _, rawLine := range rawLines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if !headerParsed {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return RawReadingV2{}, false
			}
			ver, err1 := strconv.ParseInt(fields[0], 10, 64)
			tot, err2 := strconv.ParseInt(fields[1], 10, 64)
			if err1 != nil || err2 != nil || ver <= 0 || tot < 0 {
				return RawReadingV2{}, false
			}
			doc.Version = ver
			doc.TotalSec = tot
			headerParsed = true
			continue
		}

		switch line {
		case "years":
			section = "years"
			continue
		case "books":
			section = "books"
			continue
		}

		switch section {
		case "daily":
			fields := strings.Fields(line)
			if len(fields) >= 2 && isEightDigits(fields[0]) {
				if sec, err := strconv.ParseInt(fields[1], 10, 64); err == nil && sec >= 0 {
					doc.Daily[fields[0]] += sec
				}
			}
		case "years":
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				yr, err1 := strconv.Atoi(fields[0])
				sec, err2 := strconv.ParseInt(fields[1], 10, 64)
				if err1 == nil && err2 == nil && yr >= 1970 && yr <= 9999 && sec >= 0 {
					doc.Years[yr] += sec
				}
			}
		case "books":
			bk, ok := parseRawReadingV2BookLine(line)
			if !ok {
				continue
			}
			if prev, exists := doc.Books[bk.ID]; exists {
				prev.TotalSec += bk.TotalSec
				if prev.Name == "" {
					prev.Name = bk.Name
				}
				for d, sec := range bk.Daily {
					prev.Daily[d] += sec
				}
			} else {
				doc.Books[bk.ID] = bk
			}
		}
	}

	if !headerParsed {
		return RawReadingV2{}, false
	}
	var sumDaily int64
	for _, sec := range doc.Daily {
		sumDaily += sec
	}
	if doc.TotalSec < sumDaily {
		doc.TotalSec = sumDaily
	}
	return doc, true
}

func parseRawReadingV2BookLine(line string) (*RawReadingV2Book, bool) {
	firstQuote := strings.IndexByte(line, '"')
	if firstQuote <= 0 {
		return nil, false
	}
	prefixFields := strings.Fields(line[:firstQuote])
	if len(prefixFields) < 2 {
		return nil, false
	}
	id := strings.TrimSpace(prefixFields[0])
	totalSec, err := strconv.ParseInt(prefixFields[1], 10, 64)
	if id == "" || err != nil || totalSec < 0 {
		return nil, false
	}

	rest := line[firstQuote:]
	endQuote := findClosingQuote(rest)
	var name, tail string
	if endQuote > 0 {
		quoted := rest[:endQuote+1]
		if unquoted, err := strconv.Unquote(quoted); err == nil {
			name = strings.TrimSpace(unquoted)
		} else {
			name = strings.TrimSpace(strings.Trim(quoted, `"`))
		}
		tail = rest[endQuote+1:]
	} else {
		name = strings.TrimSpace(strings.TrimPrefix(rest, `"`))
	}

	bk := &RawReadingV2Book{
		ID:       id,
		Name:     name,
		TotalSec: totalSec,
		Daily:    make(map[string]int64),
	}
	for _, tok := range splitReadingV2DailyTokens(tail) {
		colon := strings.IndexByte(tok, ':')
		if colon <= 0 {
			continue
		}
		d := tok[:colon]
		secStr := tok[colon+1:]
		if !isEightDigits(d) {
			continue
		}
		sec, err := strconv.ParseInt(secStr, 10, 64)
		if err != nil || sec <= 0 {
			continue
		}
		bk.Daily[d] += sec
	}
	return bk, true
}

// FormatReadingTimeV2 serializes RawReadingV2 back into kindle-legado's reading-time-v2 format.
func FormatReadingTimeV2(doc RawReadingV2) []byte {
	ver := doc.Version
	if ver <= 0 {
		ver = 1
	}

	dates := make([]string, 0, len(doc.Daily))
	var sumDaily int64
	yearMap := make(map[int]int64)
	for d, sec := range doc.Daily {
		if sec <= 0 || !isEightDigits(d) {
			continue
		}
		dates = append(dates, d)
		sumDaily += sec
		if yr, err := strconv.Atoi(d[:4]); err == nil {
			yearMap[yr] += sec
		}
	}
	sort.Strings(dates)

	for yr, sec := range doc.Years {
		if sec > yearMap[yr] {
			yearMap[yr] = sec
		}
	}

	totalSec := doc.TotalSec
	if totalSec < sumDaily {
		totalSec = sumDaily
	}

	var buf bytes.Buffer
	buf.WriteString(strconv.FormatInt(ver, 10))
	buf.WriteByte(' ')
	buf.WriteString(strconv.FormatInt(totalSec, 10))
	buf.WriteByte('\n')

	for _, d := range dates {
		buf.WriteString(d)
		buf.WriteByte(' ')
		buf.WriteString(strconv.FormatInt(doc.Daily[d], 10))
		buf.WriteByte('\n')
	}

	years := make([]int, 0, len(yearMap))
	for yr, sec := range yearMap {
		if sec > 0 {
			years = append(years, yr)
		}
	}
	sort.Ints(years)
	if len(years) > 0 {
		buf.WriteString("years\n")
		for _, yr := range years {
			buf.WriteString(strconv.Itoa(yr))
			buf.WriteByte(' ')
			buf.WriteString(strconv.FormatInt(yearMap[yr], 10))
			buf.WriteByte('\n')
		}
	}

	books := make([]*RawReadingV2Book, 0, len(doc.Books))
	for _, bk := range doc.Books {
		if bk != nil && bk.ID != "" {
			books = append(books, bk)
		}
	}
	sort.Slice(books, func(i, j int) bool {
		if books[i].TotalSec != books[j].TotalSec {
			return books[i].TotalSec > books[j].TotalSec
		}
		return books[i].ID < books[j].ID
	})
	if len(books) > 0 {
		buf.WriteString("books\n")
		for _, bk := range books {
			var sumBkDaily int64
			bDates := make([]string, 0, len(bk.Daily))
			for d, sec := range bk.Daily {
				if sec > 0 && isEightDigits(d) {
					bDates = append(bDates, d)
					sumBkDaily += sec
				}
			}
			sort.Strings(bDates)
			btot := bk.TotalSec
			if btot < sumBkDaily {
				btot = sumBkDaily
			}
			name := bk.Name
			if name == "" {
				name = bk.ID
			}
			buf.WriteString(bk.ID)
			buf.WriteByte(' ')
			buf.WriteString(strconv.FormatInt(btot, 10))
			buf.WriteByte(' ')
			buf.WriteString(strconv.Quote(name))
			if len(bDates) > 0 {
				buf.WriteByte('\t')
				for i, d := range bDates {
					if i > 0 {
						buf.WriteByte(',')
					}
					buf.WriteString(d)
					buf.WriteByte(':')
					buf.WriteString(strconv.FormatInt(bk.Daily[d], 10))
				}
			}
			buf.WriteByte('\n')
		}
	}
	return buf.Bytes()
}
