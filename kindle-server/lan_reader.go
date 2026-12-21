package main

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"time"
)

const lanAnnotationsPath = "kindle-legado/legado/annotations_v1.json"

// A device id owns one cumulative counter, even when a phone reached
// multiple Kindles via different routes. Never add two copies of it.
func mergeLANStats(left, right []byte) ([]byte, error) {
	type stats map[string]*legadoWebDavReadingDevice
	decode := func(b []byte) (stats, error) {
		var s stats
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if !json.Valid(b) || d.Decode(&s) != nil || s == nil {
			return nil, errLANConflict
		}
		for id, dev := range s {
			if id == "" || dev == nil || dev.Total < 0 || dev.Books == nil || !validLANPeriods(dev.Days, "20060102") || !validLANPeriods(dev.Years, "2006") {
				return nil, errLANConflict
			}
			for key, book := range dev.Books {
				if key == "" || book.Seconds < 0 || !validLANPeriods(book.Days, "20060102") {
					return nil, errLANConflict
				}
			}
		}
		return s, nil
	}
	a, e := decode(left)
	if e != nil {
		return nil, e
	}
	b, e := decode(right)
	if e != nil {
		return nil, e
	}
	for id, src := range b {
		dst := a[id]
		if dst == nil {
			a[id] = src
			continue
		}
		if reflect.DeepEqual(dst, src) {
			continue
		}
		if !mergeLANDevice(dst, src) {
			return nil, errLANConflict
		}
	}
	return marshalLANMerge(a)
}

func validLANPeriods(m map[string]int64, layout string) bool {
	if m == nil {
		return false
	}
	for k, n := range m {
		if _, err := time.Parse(layout, k); err != nil || n < 0 {
			return false
		}
	}
	return true
}

func maxLANPeriods(dst, src map[string]int64) {
	for k, n := range src {
		dst[k] = max(dst[k], n)
	}
}

func addLANSeconds(dst *int64, n int64) bool {
	if n > math.MaxInt64-*dst {
		return false
	}
	*dst += n
	return true
}

// Native history can retain totals after pruning day details. Use the
// merged details as lower bounds, preserving those historical counters.
func mergeLANDevice(dst, src *legadoWebDavReadingDevice) bool {
	maxLANPeriods(dst.Days, src.Days)
	maxLANPeriods(dst.Years, src.Years)
	for id, b := range src.Books {
		prev, ok := dst.Books[id]
		if ok {
			if prev.Title != "" && b.Title != "" && b.Title != prev.Title {
				return false
			}
			if b.Title == "" {
				b.Title = prev.Title
			}
			b.Seconds = max(prev.Seconds, b.Seconds)
			maxLANPeriods(b.Days, prev.Days)
		}
		dst.Books[id] = b
	}
	var bookTotal int64
	byDay := make(map[string]int64)
	for id, b := range dst.Books {
		var sum int64
		for day, n := range b.Days {
			daily := byDay[day]
			if !addLANSeconds(&sum, n) || !addLANSeconds(&daily, n) {
				return false
			}
			byDay[day] = daily
		}
		b.Seconds = max(b.Seconds, sum)
		if !addLANSeconds(&bookTotal, b.Seconds) {
			return false
		}
		dst.Books[id] = b
	}
	maxLANPeriods(dst.Days, byDay)
	byYear := make(map[string]int64)
	for day, n := range dst.Days {
		year := day[:4]
		yearly := byYear[year]
		if !addLANSeconds(&yearly, n) {
			return false
		}
		byYear[year] = yearly
	}
	maxLANPeriods(dst.Years, byYear)
	// Years and books describe overlapping time. Never sum those two views.
	var yearTotal int64
	for _, n := range dst.Years {
		if !addLANSeconds(&yearTotal, n) {
			return false
		}
	}
	dst.Total = max(bookTotal, yearTotal, dst.Total, src.Total)
	return true
}

// Marks are keyed by immutable content id. A null is an explicit
// deletion of that id. An edited note gets a new id. Conflicting bodies
// for one id must never be guessed from file timestamps.
func mergeLANMarks(x, y map[string]any) (any, error) {
	out := make(map[string]any, len(x))
	for _, m := range []map[string]any{x, y} {
		for id, v := range m {
			if id == "" {
				return nil, errLANConflict
			}
			if _, ok := v.(map[string]any); v != nil && !ok {
				return nil, errLANConflict
			}
			if old, ok := out[id]; ok {
				if old == nil || v == nil {
					v = nil
				} else if !reflect.DeepEqual(old, v) {
					return nil, errLANConflict
				}
			}
			out[id] = v
		}
	}
	return out, nil
}

func lanProgressFile(path string, l, r map[string]any) bool {
	if !strings.Contains(path, "/bookProgress/") {
		return false
	}
	name, _ := l["name"].(string)
	if name == "" || name != r["name"] || !reflect.DeepEqual(l["author"], r["author"]) {
		return false
	}
	for _, m := range []map[string]any{l, r} {
		for _, k := range []string{"durChapterIndex", "durChapterPos", "durChapterTime"} {
			n, ok := m[k].(json.Number)
			if i, e := n.Int64(); !ok || e != nil || i < 0 {
				return false
			}
		}
	}
	return true
}
