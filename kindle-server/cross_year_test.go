package main

import (
	"testing"
	"time"
)

func TestPeriodRangeBoundsCrossYear(t *testing.T) {
	cases := []struct {
		name      string
		now       time.Time
		period    string
		wantStart string
		wantEnd   string
		wantLabel string
	}{
		{
			name:      "week-2026-12-28",
			now:       time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local),
			period:    "week",
			wantStart: "20261228",
			wantEnd:   "20270103",
			wantLabel: "2026.12.28 – 2027.01.03",
		},
		{
			name:      "week-2027-01-01",
			now:       time.Date(2027, 1, 1, 9, 0, 0, 0, time.Local),
			period:    "week",
			wantStart: "20261228",
			wantEnd:   "20270103",
			wantLabel: "2026.12.28 – 2027.01.03",
		},
		{
			name:      "7d-2027-01-01",
			now:       time.Date(2027, 1, 1, 9, 0, 0, 0, time.Local),
			period:    "7d",
			wantStart: "20261226",
			wantEnd:   "20270101",
			wantLabel: "2026.12.26 – 2027.01.01",
		},
		{
			name:      "month-2027-01-01",
			now:       time.Date(2027, 1, 1, 9, 0, 0, 0, time.Local),
			period:    "month",
			wantStart: "20270101",
			wantEnd:   "20270101",
			wantLabel: "2027.01.01 – 01.01",
		},
		{
			name:      "week-2027-01-05",
			now:       time.Date(2027, 1, 5, 9, 0, 0, 0, time.Local),
			period:    "week",
			wantStart: "20270104",
			wantEnd:   "20270110",
			wantLabel: "2027.01.04 – 01.10",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, _, sub := periodRangeBounds(tc.now, tc.period)
			if start != tc.wantStart || end != tc.wantEnd || sub != tc.wantLabel {
				t.Fatalf("got (%q, %q, %q), want (%q, %q, %q)",
					start, end, sub, tc.wantStart, tc.wantEnd, tc.wantLabel)
			}
		})
	}
}

func TestPulseEmptyNewYearAndYearlyBooks(t *testing.T) {
	if got := computePulseAvgMin(0, 0, false, 3600); got != 0 {
		t.Fatalf("empty year avgMin: got %d, want 0", got)
	}
	if got := computePulseAvgMin(0, 0, true, 3600); got != 60 {
		t.Fatalf("total scope fallback avgMin: got %d, want 60", got)
	}
	if got := computePulseAvgMin(5400, 2, false, 3600); got != 45 {
		t.Fatalf("active year avgMin: got %d, want 45", got)
	}

	books := []ReadingBookStat{
		{ID: "old2026", Name: "旧书2026", TotalSec: 12000, YearSec: 0, Yearly: map[string]int64{"2026": 12000}},
	}
	if got := selectPulseTopBooks(books, "year", 3); len(got) != 0 {
		t.Fatalf("expected empty year top list, got %+v", got)
	}
	if got := selectPulseTopBooks(books, "total", 3); len(got) != 1 || got[0].name != "旧书2026" {
		t.Fatalf("expected total top list to keep 2026 book, got %+v", got)
	}

	// Parse multi-year book stats with extra undated yearly durations.
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local)
	raw := []byte("2 14400\n20261231 3600\n20270102 1800\nyears\n2026 12600\n2027 1800\nbooks\nb1 14400 \"跨年之书\" 20261231:3600,20270102:1800\n")
	extraYearly := map[string]map[string]int64{
		"b1": {"2026": 9000},
	}
	stats, ok := parseReadingStatsV2WithYearExtras(raw, []ShelfBook{{ID: "b1", Name: "跨年之书"}}, now, extraYearly)
	if !ok {
		t.Fatalf("parseReadingStatsV2WithYearExtras returned ok=false")
	}
	if len(stats.Books) != 1 {
		t.Fatalf("expected 1 book, got %d", len(stats.Books))
	}
	b := stats.Books[0]
	if b.YearSec != 1800 {
		t.Fatalf("expected 2027 YearSec=1800, got %d", b.YearSec)
	}
	if b.Yearly["2026"] != 12600 || b.Yearly["2027"] != 1800 {
		t.Fatalf("unexpected Yearly map: %+v", b.Yearly)
	}

	// Merge two entries of the same book preserving multi-year totals.
	merged := mergeReadingBookStatsByName([]ReadingBookStat{
		{ID: "b1", Name: "同一本书", InShelf: true, TotalSec: 10000, Daily: []ReadingDayStat{{Date: "20261231", Sec: 1000}}, Yearly: map[string]int64{"2026": 10000}},
		{ID: "b2", Name: "同一本书", InShelf: false, TotalSec: 5000, Daily: []ReadingDayStat{{Date: "20270102", Sec: 2000}}, Yearly: map[string]int64{"2026": 3000, "2027": 2000}},
	}, "20261204", "2027")
	if len(merged) != 1 {
		t.Fatalf("expected merged len 1, got %d", len(merged))
	}
	if merged[0].YearSec != 2000 || merged[0].Yearly["2026"] != 13000 || merged[0].Yearly["2027"] != 2000 {
		t.Fatalf("unexpected merged book: %+v", merged[0])
	}

	// Render smoke test on 2027-01-01 with only 2026 reading history.
	root := t.TempDir()
	ny := time.Date(2027, 1, 1, 9, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, ny, 5000, 3000, 0, 7200)
	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	fs, err := app.openReceiptFontSetCached()
	if err != nil {
		t.Fatalf("openReceiptFontSetCached: %v", err)
	}
	defer fs.close()

	emptyNewYearStats := ReadingStatsResponse{
		OK:            true,
		Format:        "v2",
		HasData:       true,
		Today:         "20270101",
		TodaySec:      0,
		WeekSec:       7200,
		MonthSec:      0,
		TotalSec:      18000,
		ActiveDays:    5,
		CurrentStreak: 1,
		LongestStreak: 5,
		AvgDailySec:   3600,
		Daily:         []ReadingDayStat{{Date: "20261231", Sec: 7200}},
		Years:         []ReadingYearStat{{Year: 2026, Sec: 18000}},
		Books:         books,
	}
	rc := &ReceiptAutoConfig{
		BillPeriod:       "month",
		BillLimit:        5,
		PulseRange:       "year",
		PulseTopMode:     "year",
		PulseShowCurrent: boolPtr(true),
		PulseShowTop:     boolPtr(true),
	}
	assertGrayImageNonUniform(t, "ny-pulse", renderReadingPulseGray(root, ny, 1072, 1448, fs, ShelfBook{Name: "测试书"}, 20, emptyNewYearStats, rc), 1072, 1448)
	assertGrayImageNonUniform(t, "ny-bill", renderPeriodBillGray(root, ny, 1072, 1448, fs, emptyNewYearStats, rc), 1072, 1448)
	assertGrayImageNonUniform(t, "ny-cal", renderReadingCalendarGray(root, ny, 1072, 1448, fs, emptyNewYearStats, rc), 1072, 1448)
}
