package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLunarAndGanZhiExactness(t *testing.T) {
	cst := beijingLocation()

	cases := []struct {
		name      string
		date      time.Time
		monthCN   string
		weekdayCN string
		lunarText string
		leap      bool
		gzYear    string
		gzMonth   string
		gzDay     string
	}{
		{
			name:      "2026-12-08 OWSPACE reference",
			date:      time.Date(2026, 12, 8, 12, 0, 0, 0, cst),
			monthCN:   "十二月",
			weekdayCN: "星期二",
			lunarText: "农历 十月三十",
			leap:      false,
			gzYear:    "丙午年",
			gzMonth:   "庚子月",
			gzDay:     "丙辰日",
		},
		{
			name:      "2025 Spring Festival",
			date:      time.Date(2025, 1, 29, 9, 0, 0, 0, cst),
			monthCN:   "一月",
			weekdayCN: "星期三",
			lunarText: "农历 正月初一",
			leap:      false,
		},
		{
			name:      "2025 Leap Sixth Month",
			date:      time.Date(2025, 7, 25, 9, 0, 0, 0, cst),
			monthCN:   "七月",
			weekdayCN: "星期五",
			lunarText: "农历 闰六月初一",
			leap:      true,
		},
		{
			name:      "2026 Spring Festival",
			date:      time.Date(2026, 2, 17, 9, 0, 0, 0, cst),
			monthCN:   "二月",
			weekdayCN: "星期二",
			lunarText: "农历 正月初一",
			leap:      false,
			gzYear:    "丙午年",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeLunarDate(tc.date)
			if got.SolarMonthCN != tc.monthCN {
				t.Fatalf("SolarMonthCN = %q, want %q", got.SolarMonthCN, tc.monthCN)
			}
			if got.WeekdayCN != tc.weekdayCN {
				t.Fatalf("WeekdayCN = %q, want %q", got.WeekdayCN, tc.weekdayCN)
			}
			if got.LunarText != tc.lunarText {
				t.Fatalf("LunarText = %q, want %q", got.LunarText, tc.lunarText)
			}
			if got.IsLeapMonth != tc.leap {
				t.Fatalf("IsLeapMonth = %v, want %v", got.IsLeapMonth, tc.leap)
			}
			if tc.gzYear != "" && got.GanZhiYear != tc.gzYear {
				t.Fatalf("GanZhiYear = %q, want %q", got.GanZhiYear, tc.gzYear)
			}
			if tc.gzMonth != "" && got.GanZhiMonth != tc.gzMonth {
				t.Fatalf("GanZhiMonth = %q, want %q", got.GanZhiMonth, tc.gzMonth)
			}
			if tc.gzDay != "" && got.GanZhiDay != tc.gzDay {
				t.Fatalf("GanZhiDay = %q, want %q", got.GanZhiDay, tc.gzDay)
			}
		})
	}
}

func TestCalendarEmbeddedSerifFont(t *testing.T) {
	f, err := getCalendarSerifFont()
	if err != nil || f == nil {
		t.Fatalf("getCalendarSerifFont failed: err=%v font=%v", err, f)
	}
	fs := &receiptFontSet{serif: f, typewriter: f}
	for _, r := range "0123456789KINDLELEGADO" {
		if !fs.hasGlyph(f, r) {
			t.Fatalf("embedded calendar-serif.ttf missing glyph %q", r)
		}
	}
}

func TestCalendarYiJiUnsigned32BitSafe(t *testing.T) {
	// Verify 2026-12-08 specifically (whose FNV-1a uint32 hash has bit 31 set: 0x865c2bf4, negative as int32)
	// never panics on 32-bit ARM and always picks a valid phrase.
	got20261208 := pickCalendarYiJi("20261208")
	if got20261208 == "" {
		t.Fatalf("expected non-empty Yi/Ji for 20261208")
	}

	// Simulate 32-bit signed int behavior explicitly for the same hash and verify unsigned modulo range.
	hashFn := func(dateStr string) uint32 {
		h := uint32(2166136261)
		for i := 0; i < len(dateStr); i++ {
			h ^= uint32(dateStr[i])
			h *= 16777619
		}
		return h
	}
	h0 := hashFn("20261208")
	if int32(h0) >= 0 {
		t.Fatalf("expected 0x%08x to have sign bit set as int32", h0)
	}
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 1000; i++ {
		ds := start.AddDate(0, 0, i).Format("20060102")
		h := hashFn(ds)
		idx := int(h % uint32(len(calendarYiJiPool)))
		if idx < 0 || idx >= len(calendarYiJiPool) {
			t.Fatalf("out-of-range index %d for %s", idx, ds)
		}
		if pickCalendarYiJi(ds) == "" {
			t.Fatalf("empty Yi/Ji for %s", ds)
		}
	}
}

func TestCalendarRenderWithAndWithoutHighlights(t *testing.T) {
	origScreen := detectCalendarScreenSizeFn
	detectCalendarScreenSizeFn = func() (int, int) { return 1072, 1448 }
	defer func() { detectCalendarScreenSizeFn = origScreen }()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, beijingLocation())

	// 1. With highlights: verify valid PNG, pixel contrast, and non-repeating consecutive quote hashes.
	rootWithNotes := t.TempDir()
	setupTestReceiptFixture(t, rootWithNotes, now, 2000, 1000, 1800, 3600)
	app1 := newTestAppNoPin(rootWithNotes, 0, "daemon", "Kindle", 0)

	if err := app1.renderCalendarWallpaperNow(now, true, "manual"); err != nil {
		t.Fatalf("renderCalendarWallpaperNow with notes failed: %v", err)
	}
	outImg := decodeTestGrayPNG(t, calendarWallpaperPath(rootWithNotes))
	if outImg.Bounds().Dx() != 1072 || outImg.Bounds().Dy() != 1448 {
		t.Fatalf("unexpected calendar PNG bounds: %v", outImg.Bounds())
	}
	minShade, maxShade := uint8(255), uint8(0)
	for _, px := range outImg.Pix {
		if px < minShade {
			minShade = px
		}
		if px > maxShade {
			maxShade = px
		}
	}
	if maxShade-minShade < 100 {
		t.Fatalf("expected crisp ink contrast on calendar PNG, got min=%d max=%d", minShade, maxShade)
	}

	ca1 := app1.getBoxConfig().CalendarAuto
	if ca1 == nil || ca1.LastQuoteHash == "" || ca1.LastDate != "20261208" || ca1.LastYiJi == "" {
		t.Fatalf("unexpected CalendarAuto metadata after render: %+v", ca1)
	}

	prevHash := ca1.LastQuoteHash
	for i := 0; i < 6; i++ {
		if err := app1.renderCalendarWallpaperNow(now, true, "manual"); err != nil {
			t.Fatalf("consecutive render %d failed: %v", i, err)
		}
		curHash := app1.getBoxConfig().CalendarAuto.LastQuoteHash
		if curHash == "" || curHash == prevHash {
			t.Fatalf("render %d repeated or cleared quote hash: prev=%q cur=%q", i, prevHash, curHash)
		}
		prevHash = curHash
	}

	// 2. Without highlights: verify clean quote-less calendar fallback.
	rootNoNotes := t.TempDir()
	app2 := newTestAppNoPin(rootNoNotes, 0, "daemon", "Kindle", 0)
	if err := app2.renderCalendarWallpaperNow(now, true, "manual"); err != nil {
		t.Fatalf("renderCalendarWallpaperNow without notes failed: %v", err)
	}
	outNoNotes := decodeTestGrayPNG(t, calendarWallpaperPath(rootNoNotes))
	if outNoNotes.Bounds().Dx() != 1072 || outNoNotes.Bounds().Dy() != 1448 {
		t.Fatalf("unexpected quote-less calendar PNG bounds: %v", outNoNotes.Bounds())
	}
	ca2 := app2.getBoxConfig().CalendarAuto
	if ca2 == nil || ca2.LastQuoteHash != "" || ca2.LastDate != "20261208" {
		t.Fatalf("expected empty quote hash without highlights, got %+v", ca2)
	}
}

func TestCalendarAutoAPIAndMutualExclusion(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 2000, 1000, 1800, 3600)

	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	_ = os.MkdirAll(wpDir, 0o755)
	_ = os.WriteFile(filepath.Join(wpDir, "user-bg.png"), []byte("dummy-user-png"), 0o644)
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 1}); err != nil {
		t.Fatalf("seed cover mode: %v", err)
	}

	app := newTestAppNoPin(root, 0, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Enable daily calendar from manual + mode=1 -> switches to daemon, renders PNG, hides from items.
	calResp, err := http.Post(ts.URL+"/api/wallpapers/calendar-auto", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("POST calendar-auto enable: %v", err)
	}
	var calBody struct {
		OK           bool               `json:"ok"`
		CalendarAuto CalendarAutoStatus `json:"calendarAuto"`
		ReceiptAuto  ReceiptAutoStatus  `json:"receiptAuto"`
		Settings     WallpaperSettings  `json:"settings"`
		Status       StatusResponse     `json:"status"`
	}
	_ = json.NewDecoder(calResp.Body).Decode(&calBody)
	calResp.Body.Close()
	if calResp.StatusCode != http.StatusOK || !calBody.OK || !calBody.CalendarAuto.Enabled || !calBody.CalendarAuto.Active {
		t.Fatalf("unexpected calendar enable response: status=%d body=%+v", calResp.StatusCode, calBody)
	}
	if calBody.Status.Mode != "daemon" || calBody.Settings.Mode != 2 || calBody.Settings.Name != calendarWallpaperFileName {
		t.Fatalf("expected daemon + daily-calendar.png active, got status=%+v settings=%+v", calBody.Status, calBody.Settings)
	}
	if !fileExists(calendarWallpaperPath(root)) {
		t.Fatalf("expected %s rendered on disk", calendarWallpaperFileName)
	}

	wpResp, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET /api/wallpapers: %v", err)
	}
	var wpList struct {
		OK           bool               `json:"ok"`
		CalendarAuto CalendarAutoStatus `json:"calendarAuto"`
		Items        []FileEntry        `json:"items"`
	}
	_ = json.NewDecoder(wpResp.Body).Decode(&wpList)
	wpResp.Body.Close()
	if !wpList.OK || !wpList.CalendarAuto.Active || len(wpList.Items) != 1 || wpList.Items[0].Name != "user-bg.png" {
		t.Fatalf("expected only user-bg.png in items + active calendarAuto, got %+v", wpList)
	}

	// 2. Mutual exclusion: switch straight to ReceiptAuto -> disables CalendarAuto, removes daily-calendar.png, preserves PrevRunMode/PrevWallpaper.
	tmpl := makeTestReceiptTemplatePNG(t, 1072, 1448)
	rcResp := postReceiptAutoEnable(t, ts.URL, tmpl)
	var rcBody struct {
		OK           bool               `json:"ok"`
		ReceiptAuto  ReceiptAutoStatus  `json:"receiptAuto"`
		CalendarAuto CalendarAutoStatus `json:"calendarAuto"`
	}
	_ = json.NewDecoder(rcResp.Body).Decode(&rcBody)
	rcResp.Body.Close()
	if rcResp.StatusCode != http.StatusOK || !rcBody.OK || !rcBody.ReceiptAuto.Active || rcBody.CalendarAuto.Enabled {
		t.Fatalf("expected receipt active & calendar disabled, got %+v", rcBody)
	}
	if fileExists(calendarWallpaperPath(root)) {
		t.Fatalf("expected %s deleted when switching to receipt", calendarWallpaperFileName)
	}
	if app.getBoxConfig().ReceiptAuto.PrevRunMode != "manual" || app.getBoxConfig().ReceiptAuto.PrevWallpaper == nil || app.getBoxConfig().ReceiptAuto.PrevWallpaper.Mode != 1 {
		t.Fatalf("expected ReceiptAuto to inherit PrevRunMode=manual & PrevWallpaper mode=1, got %+v", app.getBoxConfig().ReceiptAuto)
	}

	// 3. Switch straight back to CalendarAuto -> disables ReceiptAuto, removes reading-receipt.png, inherits PrevRunMode=manual.
	calResp2, err := http.Post(ts.URL+"/api/wallpapers/calendar-auto", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("POST calendar-auto re-enable: %v", err)
	}
	var calBody2 struct {
		OK           bool               `json:"ok"`
		CalendarAuto CalendarAutoStatus `json:"calendarAuto"`
		ReceiptAuto  ReceiptAutoStatus  `json:"receiptAuto"`
	}
	_ = json.NewDecoder(calResp2.Body).Decode(&calBody2)
	calResp2.Body.Close()
	if calResp2.StatusCode != http.StatusOK || !calBody2.OK || !calBody2.CalendarAuto.Active || calBody2.ReceiptAuto.Enabled {
		t.Fatalf("expected calendar active & receipt disabled, got %+v", calBody2)
	}
	if fileExists(receiptWallpaperPath(root)) {
		t.Fatalf("expected %s deleted when switching to calendar", receiptWallpaperFileName)
	}

	// 4. PATCH /api/wallpapers with disableAuto=true -> disables calendar, removes PNG, restores manual runMode, sets mode=0.
	patchReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/wallpapers", strings.NewReader(`{"mode":0,"disableAuto":true}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil {
		t.Fatalf("PATCH disableAuto: %v", err)
	}
	var patchBody struct {
		OK           bool               `json:"ok"`
		Settings     WallpaperSettings  `json:"settings"`
		CalendarAuto CalendarAutoStatus `json:"calendarAuto"`
		ReceiptAuto  ReceiptAutoStatus  `json:"receiptAuto"`
		Status       StatusResponse     `json:"status"`
	}
	_ = json.NewDecoder(patchResp.Body).Decode(&patchBody)
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK || !patchBody.OK || patchBody.Settings.Mode != 0 ||
		patchBody.CalendarAuto.Enabled || patchBody.ReceiptAuto.Enabled ||
		patchBody.Status.Mode != "manual" || patchBody.Status.IdleTimeoutSec != 900 {
		t.Fatalf("unexpected PATCH disableAuto result: status=%d body=%+v", patchResp.StatusCode, patchBody)
	}
	if fileExists(calendarWallpaperPath(root)) {
		t.Fatalf("expected %s removed after PATCH disableAuto", calendarWallpaperFileName)
	}

	// 5. Direct enable -> disable via POST /api/wallpapers/calendar-auto restores previous mode cleanly.
	enResp, err := http.Post(ts.URL+"/api/wallpapers/calendar-auto", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("POST calendar-auto enable 2: %v", err)
	}
	enResp.Body.Close()
	disResp, err := http.Post(ts.URL+"/api/wallpapers/calendar-auto", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatalf("POST calendar-auto disable: %v", err)
	}
	var disBody struct {
		OK           bool               `json:"ok"`
		RestoredMode string             `json:"restoredMode"`
		Settings     WallpaperSettings  `json:"settings"`
		CalendarAuto CalendarAutoStatus `json:"calendarAuto"`
		Status       StatusResponse     `json:"status"`
	}
	_ = json.NewDecoder(disResp.Body).Decode(&disBody)
	disResp.Body.Close()
	if disResp.StatusCode != http.StatusOK || !disBody.OK || disBody.RestoredMode != "manual" ||
		disBody.Settings.Mode != 0 || disBody.CalendarAuto.Enabled || disBody.Status.Mode != "manual" {
		t.Fatalf("unexpected direct disable result: status=%d body=%+v", disResp.StatusCode, disBody)
	}
}

func TestCalendarWatcherOnDemandLifecycle(t *testing.T) {
	root := t.TempDir()
	origWake := startCalendarWakeWatcherFn
	origPoll := pollPowerdStateFn
	origSize := detectCalendarScreenSizeFn
	defer func() {
		startCalendarWakeWatcherFn = origWake
		pollPowerdStateFn = origPoll
		detectCalendarScreenSizeFn = origSize
	}()

	var starts int
	var mu sync.Mutex
	var stopChs []<-chan struct{}
	startCalendarWakeWatcherFn = func(stopCh <-chan struct{}) <-chan struct{} {
		mu.Lock()
		starts++
		stopChs = append(stopChs, stopCh)
		mu.Unlock()
		return make(chan struct{})
	}
	pollPowerdStateFn = func() string { return "Active" }
	detectCalendarScreenSizeFn = func() (int, int) { return 1072, 1448 }

	app := newTestAppNoPin(root, 0, "manual", "Kindle", time.Minute)
	done := make(chan struct{})
	go func() {
		app.watchCalendarAuto()
		close(done)
	}()

	time.Sleep(80 * time.Millisecond)
	mu.Lock()
	if starts != 0 {
		mu.Unlock()
		app.triggerShutdown()
		<-done
		t.Fatalf("expected 0 wake-watcher starts while calendar is disabled, got %d", starts)
	}
	mu.Unlock()

	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: calendarWallpaperFileName}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.CalendarAuto = &CalendarAutoConfig{Enabled: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.notifyCalendarWatch()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := starts
		mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	if starts != 1 || len(stopChs) != 1 {
		mu.Unlock()
		app.triggerShutdown()
		<-done
		t.Fatalf("expected 1 wake-watcher start after enabling calendar, got %d", starts)
	}
	firstStop := stopChs[0]
	mu.Unlock()

	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.CalendarAuto.Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.notifyCalendarWatch()

	select {
	case <-firstStop:
	case <-time.After(2 * time.Second):
		app.triggerShutdown()
		<-done
		t.Fatalf("expected wake-watcher stopCh closed after disabling calendar")
	}

	app.triggerShutdown()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected watchCalendarAuto to exit on shutdown")
	}
}
