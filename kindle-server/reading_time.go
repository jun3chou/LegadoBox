package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	legadoV2MaxDailyEntries     = 930
	legadoV2MaxYearEntries      = 5
	legadoV2MaxBookDailyEntries = 930
	legadoV2MaxBookNameBytes    = 255
)

func isValidLegadoBookID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := 0; i < 32; i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func syntheticLegadoBookID(seed string, used map[string]bool) string {
	for i := 0; ; i++ {
		input := "legadobox:book:" + seed
		if i > 0 {
			input = input + "#" + strconv.Itoa(i)
		}
		sum := sha256.Sum256([]byte(input))
		cand := hex.EncodeToString(sum[:16])
		if used == nil || !used[cand] {
			return cand
		}
	}
}

func sanitizeAndTruncateBookNameUTF8(name string, maxBytes int) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range strings.ToValidUTF8(name, "\uFFFD") {
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		cleaned = "未命名书籍"
	}
	if maxBytes <= 0 || len(cleaned) <= maxBytes {
		return cleaned
	}
	out := cleaned[:maxBytes]
	for len(out) > 0 && !utf8.ValidString(out) {
		out = out[:len(out)-1]
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "未命名书籍"
	}
	return out
}

func jsonQuoteBookName(name string) string {
	safe := sanitizeAndTruncateBookNameUTF8(name, legadoV2MaxBookNameBytes)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(safe); err != nil {
		return `"未命名书籍"`
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func decodeQuotedBookName(quoted string) string {
	var unquoted string
	if err := json.Unmarshal([]byte(quoted), &unquoted); err == nil {
		return strings.TrimSpace(unquoted)
	}
	if s, err := strconv.Unquote(quoted); err == nil {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(strings.Trim(quoted, `"`))
}

// ReadingTime holds daily and cumulative reading durations read from kindle-legado.
type ReadingTime struct {
	Date     string `json:"date,omitempty"`
	TodaySec int64  `json:"todaySec"`
	TotalSec int64  `json:"totalSec"`
	HasData  bool   `json:"hasData"`
}

// ReadLegadoReadingTime reads kindle-legado's persisted reading-time-v2 (0.3.0+, plus 0.6.0 reading-time-peers-v1) or legacy reading-time file.
func ReadLegadoReadingTime(root string, now time.Time) ReadingTime {
	if combined, hasData, hasPeers := readCombinedDiskReadingV2(root, now); hasPeers && hasData {
		return parseReadingTimeV2Bytes(formatReadingTimeV2(combined, false), now)
	}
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

func naturalWeekStartStr(now time.Time) string {
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	return now.AddDate(0, 0, -(wd - 1)).Format("20060102")
}

func naturalMonthStartStr(now time.Time) string {
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("20060102")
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
	TotalSec   int64            `json:"totalSec"`
	RecentSec  int64            `json:"recentSec"`
	YearSec    int64            `json:"yearSec"`
	Yearly     map[string]int64 `json:"yearly,omitempty"`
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
	return readLegadoReadingStatsWithShelf(root, nil, now)
}

func readLegadoReadingStatsWithShelf(root string, shelf []ShelfBook, now time.Time) ReadingStatsResponse {
	resolveShelf := func() []ShelfBook {
		if shelf == nil {
			shelf = ReadLegadoShelf(root)
		}
		return shelf
	}
	if combined, hasData, hasPeers := readCombinedDiskReadingV2(root, now); hasPeers && hasData {
		if stats, ok := parseReadingStatsV2(formatReadingTimeV2(combined, false), resolveShelf(), now); ok {
			return stats
		}
	}
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time-v2")); err == nil {
		if stats, ok := parseReadingStatsV2(b, resolveShelf(), now); ok {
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
				weekStart := naturalWeekStartStr(now)
				monthStart := naturalMonthStartStr(now)
				if rt.Date >= weekStart && rt.Date <= res.Today {
					res.WeekSec = rt.TodaySec
				}
				if rt.Date >= monthStart && rt.Date <= res.Today {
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
	return parseReadingStatsV2WithYearExtras(b, shelf, now, nil)
}

func parseReadingStatsV2WithYearExtras(b []byte, shelf []ShelfBook, now time.Time, extraYearlyByID map[string]map[string]int64) (ReadingStatsResponse, bool) {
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
	weekStart := naturalWeekStartStr(now)
	monthStart := naturalMonthStartStr(now)
	recentCutoff := now.AddDate(0, 0, -29).Format("20060102")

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
		if d >= weekStart && d <= todayStr {
			res.WeekSec += sec
		}
		if d >= monthStart && d <= todayStr {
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
		yearly := map[string]int64{}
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
				if d >= recentCutoff {
					bs.RecentSec += sec
				}
				if len(d) >= 4 && sec > 0 {
					yearly[d[:4]] += sec
				}
			}
			bs.Daily = daily
			bs.ActiveDays = len(daily)
		}
		if ym := extraYearlyByID[id]; len(ym) > 0 {
			for yr, ey := range ym {
				if len(yr) == 4 && ey > 0 {
					yearly[yr] += ey
				}
			}
		}
		if bs.TotalSec > 0 {
			for yr, sec := range yearly {
				if sec > bs.TotalSec {
					yearly[yr] = bs.TotalSec
				}
			}
		}
		if len(yearly) > 0 {
			bs.Yearly = yearly
			bs.YearSec = yearly[yearPrefix]
		} else {
			bs.YearSec = 0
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

	allBooks = mergeReadingBookStatsByName(allBooks, recentCutoff, yearPrefix)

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

func sumBookDailyYearSec(daily []ReadingDayStat, yearPrefix string) int64 {
	if yearPrefix == "" || len(daily) == 0 {
		return 0
	}
	var sum int64
	for _, it := range daily {
		if it.Sec > 0 && strings.HasPrefix(it.Date, yearPrefix) {
			sum += it.Sec
		}
	}
	return sum
}

func bookExtraYearly(b ReadingBookStat, yearPrefix string) map[string]int64 {
	extras := map[string]int64{}
	if len(b.Yearly) > 0 {
		for yr, sec := range b.Yearly {
			if len(yr) != 4 || sec <= 0 {
				continue
			}
			if extra := sec - sumBookDailyYearSec(b.Daily, yr); extra > 0 {
				extras[yr] += extra
			}
		}
	} else if b.YearSec > 0 && yearPrefix != "" {
		if extra := b.YearSec - sumBookDailyYearSec(b.Daily, yearPrefix); extra > 0 {
			extras[yearPrefix] += extra
		}
	}
	return extras
}

func mergeReadingBookStatsByName(books []ReadingBookStat, recentCutoff, yearPrefix string) []ReadingBookStat {
	type mergedGroup struct {
		stat        ReadingBookStat
		bestSec     int64
		extraYearly map[string]int64
		daily       map[string]int64
	}
	groups := make([]mergedGroup, 0, len(books))
	byName := make(map[string][]int, len(books))

	for _, b := range books {
		bExtraYearly := bookExtraYearly(b, yearPrefix)
		nameKey := strings.TrimSpace(b.Name)
		matchIdx := -1
		if nameKey != "" && nameKey != b.ID {
			for _, gi := range byName[nameKey] {
				gAuthor := groups[gi].stat.Author
				if gAuthor != "" && b.Author != "" && !authorsCompatible(gAuthor, b.Author) {
					continue
				}
				matchIdx = gi
				break
			}
		}
		if matchIdx < 0 {
			var dm map[string]int64
			if len(b.Daily) > 0 {
				dm = make(map[string]int64, len(b.Daily))
				for _, it := range b.Daily {
					if it.Date != "" && it.Sec > 0 {
						dm[it.Date] += it.Sec
					}
				}
			}
			cp := b
			if len(b.Yearly) > 0 {
				ym := make(map[string]int64, len(b.Yearly))
				for yr, sec := range b.Yearly {
					if len(yr) == 4 && sec > 0 {
						ym[yr] = sec
					}
				}
				cp.Yearly = ym
			}
			gi := len(groups)
			groups = append(groups, mergedGroup{
				stat:        cp,
				bestSec:     b.TotalSec,
				extraYearly: bExtraYearly,
				daily:       dm,
			})
			if nameKey != "" && nameKey != b.ID {
				byName[nameKey] = append(byName[nameKey], gi)
			}
			continue
		}

		g := &groups[matchIdx]
		dst := &g.stat
		preferB := (b.InShelf && !dst.InShelf) || (b.InShelf == dst.InShelf && b.TotalSec > g.bestSec)
		if preferB {
			if dst.Author != "" && b.Author == "" {
				// Keep existing non-empty author
			} else if b.Author != "" {
				dst.Author = b.Author
			}
			if b.HasCover {
				dst.CoverFile = b.CoverFile
				dst.HasCover = true
			} else if !dst.HasCover && b.CoverFile != "" {
				dst.CoverFile = b.CoverFile
			}
			dst.ID = b.ID
			if strings.TrimSpace(b.Name) != "" {
				dst.Name = b.Name
			}
			g.bestSec = b.TotalSec
		} else {
			if dst.Author == "" && b.Author != "" {
				dst.Author = b.Author
			}
			if b.HasCover && !dst.HasCover {
				dst.CoverFile = b.CoverFile
				dst.HasCover = true
			} else if dst.CoverFile == "" && b.CoverFile != "" {
				dst.CoverFile = b.CoverFile
			}
		}
		dst.InShelf = dst.InShelf || b.InShelf
		dst.Finished = dst.Finished || b.Finished
		dst.TotalSec += b.TotalSec
		for yr, extra := range bExtraYearly {
			g.extraYearly[yr] += extra
		}

		if len(b.Daily) > 0 {
			if g.daily == nil {
				g.daily = make(map[string]int64, len(b.Daily))
				for _, it := range dst.Daily {
					if it.Date != "" && it.Sec > 0 {
						g.daily[it.Date] += it.Sec
					}
				}
			}
			for _, it := range b.Daily {
				if it.Date != "" && it.Sec > 0 {
					g.daily[it.Date] += it.Sec
				}
			}
			ds := make([]string, 0, len(g.daily))
			for d := range g.daily {
				ds = append(ds, d)
			}
			sort.Strings(ds)
			daily := make([]ReadingDayStat, 0, len(ds))
			dst.LastDate = ""
			dst.RecentSec = 0
			for _, d := range ds {
				sec := g.daily[d]
				daily = append(daily, ReadingDayStat{Date: d, Sec: sec})
				if d > dst.LastDate {
					dst.LastDate = d
				}
				if d >= recentCutoff {
					dst.RecentSec += sec
				}
			}
			dst.Daily = daily
			dst.ActiveDays = len(daily)
		}
		yearly := map[string]int64{}
		for d, sec := range g.daily {
			if len(d) >= 4 && sec > 0 {
				yearly[d[:4]] += sec
			}
		}
		for yr, extra := range g.extraYearly {
			if len(yr) == 4 && extra > 0 {
				yearly[yr] += extra
			}
		}
		if dst.TotalSec > 0 {
			for yr, sec := range yearly {
				if sec > dst.TotalSec {
					yearly[yr] = dst.TotalSec
				}
			}
		}
		if len(yearly) > 0 {
			dst.Yearly = yearly
			dst.YearSec = yearly[yearPrefix]
		} else {
			dst.Yearly = nil
			dst.YearSec = 0
		}
	}

	out := make([]ReadingBookStat, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.stat)
	}
	return out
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
		name = decodeQuotedBookName(quoted)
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

func readPeerReadingV2(root string) (RawReadingV2, bool) {
	p := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1")
	b, err := os.ReadFile(p)
	if err != nil {
		return RawReadingV2{}, false
	}
	return ParseReadingTimeV2Full(b)
}

func mergeRawReadingV2Docs(base, extra RawReadingV2) RawReadingV2 {
	out := RawReadingV2{
		Version:  base.Version,
		TotalSec: base.TotalSec + extra.TotalSec,
		Daily:    make(map[string]int64, len(base.Daily)+len(extra.Daily)),
		Years:    make(map[int]int64, len(base.Years)+len(extra.Years)),
		Books:    make(map[string]*RawReadingV2Book, len(base.Books)+len(extra.Books)),
	}
	if out.Version <= 0 {
		out.Version = 1
	}
	var sumDaily int64
	for _, src := range []map[string]int64{base.Daily, extra.Daily} {
		for d, sec := range src {
			if sec > 0 && isEightDigits(d) {
				out.Daily[d] += sec
				sumDaily += sec
			}
		}
	}
	if out.TotalSec < sumDaily {
		out.TotalSec = sumDaily
	}
	for _, src := range []map[int]int64{base.Years, extra.Years} {
		for yr, sec := range src {
			if sec > 0 && yr >= 1970 && yr <= 9999 {
				out.Years[yr] += sec
			}
		}
	}
	for _, src := range []map[string]*RawReadingV2Book{base.Books, extra.Books} {
		for id, bk := range src {
			if bk == nil || id == "" {
				continue
			}
			dst := out.Books[id]
			if dst == nil {
				dst = &RawReadingV2Book{
					ID:    id,
					Name:  strings.TrimSpace(bk.Name),
					Daily: make(map[string]int64, len(bk.Daily)),
				}
				out.Books[id] = dst
			} else if dst.Name == "" && strings.TrimSpace(bk.Name) != "" {
				dst.Name = strings.TrimSpace(bk.Name)
			}
			dst.TotalSec += bk.TotalSec
			for d, sec := range bk.Daily {
				if sec > 0 && isEightDigits(d) {
					dst.Daily[d] += sec
				}
			}
			var bkSum int64
			for _, sec := range dst.Daily {
				bkSum += sec
			}
			if dst.TotalSec < bkSum {
				dst.TotalSec = bkSum
			}
		}
	}
	return out
}

func readCombinedDiskReadingV2(root string, now time.Time) (RawReadingV2, bool, bool) {
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	var localDoc RawReadingV2
	hasLocal := false
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time-v2")); err == nil {
		if doc, ok := ParseReadingTimeV2Full(b); ok {
			localDoc = doc
			hasLocal = true
		}
	}
	if !hasLocal {
		if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time")); err == nil {
			rt := parseReadingTimeBytes(b, now)
			if rt.HasData {
				localDoc = RawReadingV2{
					Version:  1,
					TotalSec: rt.TotalSec,
					Daily:    make(map[string]int64),
					Years:    make(map[int]int64),
					Books:    make(map[string]*RawReadingV2Book),
				}
				if rt.Date != "" && rt.TodaySec > 0 {
					localDoc.Daily[rt.Date] = rt.TodaySec
				}
				hasLocal = true
			}
		}
	}

	peerDoc, hasPeers := readPeerReadingV2(root)
	if !hasPeers {
		return localDoc, hasLocal, false
	}
	if !hasLocal {
		return peerDoc, true, true
	}
	return mergeRawReadingV2Docs(localDoc, peerDoc), true, true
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
		name = decodeQuotedBookName(quoted)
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

// FormatReadingTimeV2 serializes RawReadingV2 back into kindle-legado's reading-time-v2 format,
// enforcing kindle-legado 0.4.0 parser limits for on-disk compatibility.
func FormatReadingTimeV2(doc RawReadingV2) []byte {
	return formatReadingTimeV2(doc, true)
}

func formatReadingTimeV2(doc RawReadingV2, enforceKindleLimits bool) []byte {
	ver := doc.Version
	if enforceKindleLimits || ver <= 0 {
		ver = 1
	}

	dates := make([]string, 0, len(doc.Daily))
	var sumAllDaily int64
	yearMap := make(map[int]int64)
	for d, sec := range doc.Daily {
		if sec <= 0 || !isEightDigits(d) {
			continue
		}
		dates = append(dates, d)
		sumAllDaily += sec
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

	if enforceKindleLimits && len(dates) > legadoV2MaxDailyEntries {
		dates = dates[len(dates)-legadoV2MaxDailyEntries:]
	}

	years := make([]int, 0, len(yearMap))
	for yr, sec := range yearMap {
		if yr > 0 && sec > 0 {
			years = append(years, yr)
		}
	}
	sort.Ints(years)
	if enforceKindleLimits && len(years) > legadoV2MaxYearEntries {
		years = years[len(years)-legadoV2MaxYearEntries:]
	}

	var sumEmittedYears int64
	for _, yr := range years {
		sumEmittedYears += yearMap[yr]
	}

	totalSec := doc.TotalSec
	if totalSec < sumAllDaily {
		totalSec = sumAllDaily
	}
	if totalSec < sumEmittedYears {
		totalSec = sumEmittedYears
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

	if len(years) > 0 {
		buf.WriteString("years\n")
		for _, yr := range years {
			buf.WriteString(strconv.Itoa(yr))
			buf.WriteByte(' ')
			buf.WriteString(strconv.FormatInt(yearMap[yr], 10))
			buf.WriteByte('\n')
		}
	}

	type formattedBook struct {
		id       string
		name     string
		totalSec int64
		daily    map[string]int64
		dates    []string
	}
	books := make([]formattedBook, 0, len(doc.Books))
	for _, bk := range doc.Books {
		if bk == nil {
			continue
		}
		id := strings.TrimSpace(bk.ID)
		if id == "" {
			continue
		}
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
		if enforceKindleLimits && btot <= 0 {
			continue
		}
		if enforceKindleLimits && len(bDates) > legadoV2MaxBookDailyEntries {
			bDates = bDates[len(bDates)-legadoV2MaxBookDailyEntries:]
		}
		name := bk.Name
		if strings.TrimSpace(name) == "" {
			name = id
		}
		books = append(books, formattedBook{
			id:       id,
			name:     name,
			totalSec: btot,
			daily:    bk.Daily,
			dates:    bDates,
		})
	}
	sort.Slice(books, func(i, j int) bool {
		if books[i].totalSec != books[j].totalSec {
			return books[i].totalSec > books[j].totalSec
		}
		return books[i].id < books[j].id
	})
	if len(books) > 0 {
		buf.WriteString("books\n")
		for _, bk := range books {
			buf.WriteString(bk.id)
			buf.WriteByte(' ')
			buf.WriteString(strconv.FormatInt(bk.totalSec, 10))
			buf.WriteByte(' ')
			buf.WriteString(jsonQuoteBookName(bk.name))
			if len(bk.dates) > 0 {
				buf.WriteByte('\t')
				for i, d := range bk.dates {
					if i > 0 {
						buf.WriteByte(',')
					}
					buf.WriteString(d)
					buf.WriteByte(':')
					buf.WriteString(strconv.FormatInt(bk.daily[d], 10))
				}
			}
			buf.WriteByte('\n')
		}
	}
	return buf.Bytes()
}

// ValidateKindleLegadoReadingTimeV2 strictly validates reading-time-v2 bytes against
// kindle-legado 0.4.0's time_load + kl_read_ranking + parse_rank invariants.
func ValidateKindleLegadoReadingTimeV2(b []byte) error {
	return validateKindleLegadoReadingTimeV2(b, nil)
}

func validateKindleLegadoReadingTimeV2(b []byte, allowedShelfIDs map[string]bool) error {
	if len(b) == 0 {
		return fmt.Errorf("reading-time-v2 为空")
	}
	if bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) {
		return fmt.Errorf("reading-time-v2 包含 UTF-8 BOM")
	}
	if bytes.IndexByte(b, '\r') >= 0 {
		return fmt.Errorf("reading-time-v2 包含 CR 回车符")
	}
	if b[len(b)-1] != '\n' {
		return fmt.Errorf("reading-time-v2 末尾缺少换行符")
	}

	lines := strings.Split(string(b[:len(b)-1]), "\n")
	if len(lines) == 0 {
		return fmt.Errorf("reading-time-v2 缺少头行")
	}

	// Header: exact "1 <uint64>"
	if !strings.HasPrefix(lines[0], "1 ") {
		return fmt.Errorf("reading-time-v2 头行版本不是 1: %q", lines[0])
	}
	totalSec, err := strconv.ParseUint(lines[0][2:], 10, 64)
	if err != nil {
		return fmt.Errorf("reading-time-v2 头行总时长非法: %w", err)
	}

	section := "daily"
	dailyCount := 0
	prevDate := 0
	var sumDaily uint64

	yearCount := 0
	prevYear := 0
	var sumYears uint64

	for idx := 1; idx < len(lines); idx++ {
		line := lines[idx]
		switch section {
		case "daily":
			if line == "years" {
				section = "years"
				continue
			}
			if line == "books" {
				section = "books"
				continue
			}
			parts := strings.Split(line, " ")
			if len(parts) != 2 || !isEightDigits(parts[0]) {
				return fmt.Errorf("daily 第 %d 行格式非法: %q", idx+1, line)
			}
			dInt, err := strconv.Atoi(parts[0])
			if err != nil || dInt <= prevDate {
				return fmt.Errorf("daily 第 %d 行日期未严格递增: %q", idx+1, line)
			}
			sec, err := strconv.ParseUint(parts[1], 10, 64)
			if err != nil {
				return fmt.Errorf("daily 第 %d 行时长非法: %q", idx+1, line)
			}
			if sumDaily+sec < sumDaily || sumDaily+sec > totalSec {
				return fmt.Errorf("daily 第 %d 行累计时长超过总时长", idx+1)
			}
			dailyCount++
			if dailyCount > legadoV2MaxDailyEntries {
				return fmt.Errorf("daily 条数超过 %d 上限", legadoV2MaxDailyEntries)
			}
			prevDate = dInt
			sumDaily += sec

		case "years":
			if line == "books" {
				section = "books"
				continue
			}
			parts := strings.Split(line, " ")
			if len(parts) != 2 {
				return fmt.Errorf("years 第 %d 行格式非法: %q", idx+1, line)
			}
			yr, err := strconv.Atoi(parts[0])
			if err != nil || yr <= prevYear {
				return fmt.Errorf("years 第 %d 行年份未严格递增: %q", idx+1, line)
			}
			sec, err := strconv.ParseUint(parts[1], 10, 64)
			if err != nil {
				return fmt.Errorf("years 第 %d 行时长非法: %q", idx+1, line)
			}
			if sumYears+sec < sumYears || sumYears+sec > totalSec {
				return fmt.Errorf("years 第 %d 行累计时长超过总时长", idx+1)
			}
			yearCount++
			if yearCount > legadoV2MaxYearEntries {
				return fmt.Errorf("years 条数超过 %d 上限", legadoV2MaxYearEntries)
			}
			prevYear = yr
			sumYears += sec

		case "books":
			if err := validateKindleLegadoBookLine(line, allowedShelfIDs); err != nil {
				return fmt.Errorf("books 第 %d 行非法: %w", idx+1, err)
			}
		}
	}
	return nil
}

func validateKindleLegadoBookLine(line string, allowedShelfIDs map[string]bool) error {
	sp1 := strings.IndexByte(line, ' ')
	if sp1 <= 0 {
		return fmt.Errorf("缺少书目 ID")
	}
	id := line[:sp1]
	if !isValidLegadoBookID(id) && !(allowedShelfIDs != nil && allowedShelfIDs[id]) {
		return fmt.Errorf("书目 ID %q 不是 32 位小写十六进制", id)
	}

	rest := line[sp1+1:]
	sp2 := strings.IndexByte(rest, ' ')
	if sp2 <= 0 {
		return fmt.Errorf("缺少书目时长")
	}
	bkTotal, err := strconv.ParseUint(rest[:sp2], 10, 64)
	if err != nil || bkTotal == 0 {
		return fmt.Errorf("书目时长 %q 必须为正整数", rest[:sp2])
	}

	nameAndTail := rest[sp2+1:]
	nameToken := nameAndTail
	tail := ""
	hasTab := false
	if tabIdx := strings.IndexByte(nameAndTail, '\t'); tabIdx >= 0 {
		hasTab = true
		nameToken = nameAndTail[:tabIdx]
		tail = nameAndTail[tabIdx+1:]
	}

	if len(nameToken) < 2 || nameToken[0] != '"' || nameToken[len(nameToken)-1] != '"' {
		return fmt.Errorf("书名 JSON 字符串边界非法: %q", nameToken)
	}
	for i := 0; i < len(nameToken); i++ {
		if nameToken[i] < 0x20 {
			return fmt.Errorf("书名包含控制字符 0x%02x", nameToken[i])
		}
	}
	var decodedName string
	if err := json.Unmarshal([]byte(nameToken), &decodedName); err != nil {
		return fmt.Errorf("书名不是合法 JSON 字符串: %w", err)
	}
	if len(decodedName) > legadoV2MaxBookNameBytes {
		return fmt.Errorf("书名 UTF-8 字节数 %d 超过 %d", len(decodedName), legadoV2MaxBookNameBytes)
	}

	if !hasTab {
		return nil
	}
	if tail == "" {
		return fmt.Errorf("制表符后缺少每日记录")
	}
	tokens := strings.Split(tail, ",")
	if len(tokens) > legadoV2MaxBookDailyEntries {
		return fmt.Errorf("单书每日记录条数 %d 超过 %d 上限", len(tokens), legadoV2MaxBookDailyEntries)
	}
	prevDate := 0
	var sumBkDaily uint64
	for _, tok := range tokens {
		colon := strings.IndexByte(tok, ':')
		if colon <= 0 {
			return fmt.Errorf("单书每日记录缺少冒号: %q", tok)
		}
		dStr := tok[:colon]
		secStr := tok[colon+1:]
		if !isEightDigits(dStr) {
			return fmt.Errorf("单书每日日期非法: %q", tok)
		}
		dInt, err := strconv.Atoi(dStr)
		if err != nil || dInt <= prevDate {
			return fmt.Errorf("单书每日日期未严格递增: %q", tok)
		}
		sec, err := strconv.ParseUint(secStr, 10, 64)
		if err != nil || sec == 0 {
			return fmt.Errorf("单书每日时长非法: %q", tok)
		}
		if sumBkDaily+sec < sumBkDaily || sumBkDaily+sec > bkTotal {
			return fmt.Errorf("单书每日累计时长超过书籍总时长")
		}
		prevDate = dInt
		sumBkDaily += sec
	}
	return nil
}
