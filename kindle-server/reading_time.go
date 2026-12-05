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

// ReadLegadoReadingTime reads kindle-legado's persisted reading-time file.
func ReadLegadoReadingTime(root string, now time.Time) ReadingTime {
	p := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time")
	b, err := os.ReadFile(p)
	if err != nil {
		return ReadingTime{}
	}
	return parseReadingTimeBytes(b, now)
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
