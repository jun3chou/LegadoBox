package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
