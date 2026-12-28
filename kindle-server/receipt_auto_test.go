package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makeTestReceiptTemplatePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// White card area inside transparent outer margin, matching JS template layout.
	cardX := int(float64(w)*0.016 + 0.5)
	cardW := w - cardX*2
	cardTop := int(float64(h)*0.024 + 0.5)
	cardBottom := int(float64(h)*0.976 + 0.5)
	for y := cardTop; y < cardBottom; y++ {
		for x := cardX; x < cardX+cardW; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode template png: %v", err)
	}
	return buf.Bytes()
}

func makeTestCoverJPEG(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir covers: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 120, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 120; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(40 + x), G: uint8(80 + y/2), B: 140, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create cover: %v", err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode cover jpeg: %v", err)
	}
}

func setupTestReceiptFixture(t *testing.T, root string, now time.Time, bookALastOpened, bookBLastOpened int64, todaySec int64, bookATotalSec int64) {
	t.Helper()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	coversDir := filepath.Join(stateDir, "reader", "cache", "covers")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progressDir, 0o755)
	makeTestCoverJPEG(t, filepath.Join(coversDir, "coverA.jpg"))
	makeTestCoverJPEG(t, filepath.Join(coversDir, "coverB.jpg"))

	shelf := []map[string]any{
		{
			"id":         "bookA",
			"name":       "卡拉马佐夫兄弟（套装上下册）",
			"author":     "陀思妥耶夫斯基",
			"source":     "local-book",
			"bookUrl":    "local://hashA",
			"coverFile":  "coverA.jpg",
			"lastOpened": bookALastOpened,
		},
		{
			"id":         "bookB",
			"name":       "人类群星闪耀时",
			"author":     "斯蒂芬·茨威格",
			"source":     "local-book",
			"bookUrl":    "local://hashB",
			"coverFile":  "coverB.jpg",
			"lastOpened": bookBLastOpened,
		},
	}
	sb, _ := json.Marshal(shelf)
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), sb, 0o644); err != nil {
		t.Fatalf("write shelf: %v", err)
	}

	setupLocalBook := func(hash, id string, chIdx, chTotal int) {
		bDir := filepath.Join(root, "kindle-legado", "data", "books", hash)
		_ = os.MkdirAll(bDir, 0o755)
		tocs := make([]map[string]any, chTotal)
		for i := 0; i < chTotal; i++ {
			tocs[i] = map[string]any{"title": fmt.Sprintf("第%d章", i+1), "url": fmt.Sprintf("c/%d", i)}
		}
		tb, _ := json.Marshal(tocs)
		_ = os.WriteFile(filepath.Join(bDir, "toc.json"), tb, 0o644)
		p := map[string]any{"chapter": fmt.Sprintf("c/%d", chIdx), "offset": 10}
		pb, _ := json.Marshal(p)
		_ = os.WriteFile(filepath.Join(progressDir, id+".json"), pb, 0o644)
	}
	setupLocalBook("hashA", "bookA", 25, 118)
	setupLocalBook("hashB", "bookB", 4, 14)

	// Keep initial progress mtimes strictly <= shelf mtime so steady-state fixture orders by lastOpened.
	steadyProgTime := time.Now().Add(-10 * time.Second)
	for _, id := range []string{"bookA", "bookB"} {
		_ = os.Chtimes(filepath.Join(progressDir, id+".json"), steadyProgTime, steadyProgTime)
	}
	_ = os.Chtimes(filepath.Join(stateDir, "kindle-shelf.json"), time.Now(), time.Now())

	writeNotes := func(id string, items []map[string]any) {
		nb, _ := json.Marshal(map[string]any{"items": items})
		if err := os.WriteFile(filepath.Join(progressDir, id+".annotations.json"), nb, 0o644); err != nil {
			t.Fatalf("write annotations: %v", err)
		}
	}
	writeNotes("bookA", []map[string]any{
		{"kind": "highlight", "quote": "美这个东西不但可怕，而且神秘。"},
		{"kind": "note", "quote": "我爱的不是苦难本身。", "note": "笔记A2"},
	})
	writeNotes("bookB", []map[string]any{
		{"kind": "highlight", "quote": "一个人生命中最大的幸运，莫过于在他的人生中途发现自己的人生使命。"},
	})

	writeTestReadingTimeV2(t, root, now.Format("20060102"), todaySec, map[string]int64{
		"bookA": bookATotalSec,
	}, nil)
}

func writeTestReadingTimeV2(t *testing.T, root, todayStr string, todaySec int64, bookTotals map[string]int64, extraDays map[string]int64) {
	t.Helper()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	total := todaySec
	for _, s := range extraDays {
		total += s
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("1 %d", total))
	for d, s := range extraDays {
		if s > 0 {
			lines = append(lines, fmt.Sprintf("%s %d", d, s))
		}
	}
	if todaySec > 0 {
		lines = append(lines, fmt.Sprintf("%s %d", todayStr, todaySec))
	}
	if total > 0 {
		lines = append(lines, "years")
		lines = append(lines, fmt.Sprintf("%s %d", todayStr[:4], total))
	}
	if len(bookTotals) > 0 {
		lines = append(lines, "books")
		for id, sec := range bookTotals {
			lines = append(lines, fmt.Sprintf("%s %d %q %s:%d", id, sec, id, todayStr, sec))
		}
	}
	if err := os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write reading-time-v2: %v", err)
	}
}

func postReceiptAutoEnable(t *testing.T, baseURL string, tmplBytes []byte) *http.Response {
	return postReceiptAutoEnableWithFont(t, baseURL, tmplBytes, false, "")
}

func postReceiptAutoEnableWithFont(t *testing.T, baseURL string, tmplBytes []byte, includeFont bool, templateFont string) *http.Response {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("enabled", "true")
	if includeFont {
		_ = mw.WriteField("templateFont", templateFont)
	}
	fw, err := mw.CreateFormFile("template", "receipt-template.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(tmplBytes); err != nil {
		t.Fatalf("write template part: %v", err)
	}
	_ = mw.Close()

	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/wallpapers/receipt-auto", &body)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST receipt-auto enable: %v", err)
	}
	return resp
}

func decodeTestGrayPNG(t *testing.T, path string) *image.Gray {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open wallpaper png: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode wallpaper png: %v", err)
	}
	g, ok := img.(*image.Gray)
	if !ok {
		t.Fatalf("expected grayscale png, got %T", img)
	}
	return g
}

func TestReceiptAutoToggleAndModeRestore(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 2000, 1000, 2340, 7560)

	// Seed an initial user wallpaper and set book cover mode before enabling receipt auto.
	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	_ = os.MkdirAll(wpDir, 0o755)
	_ = os.WriteFile(filepath.Join(wpDir, "user-bg.png"), makeTestReceiptTemplatePNG(t, 400, 400), 0o644)
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 1}); err != nil {
		t.Fatalf("seed prior wallpaper settings: %v", err)
	}

	// 1. Starting in manual mode -> enable switches to daemon and remembers prevRunMode=manual & prevWallpaper
	app := newTestAppNoPin(root, 0, "manual", "Kindle", 15*time.Minute)
	defer app.triggerShutdown()
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	tmpl := makeTestReceiptTemplatePNG(t, 1072, 1448)
	resp := postReceiptAutoEnable(t, ts.URL, tmpl)
	rawBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("enable expected 200, got %d body=%s", resp.StatusCode, string(rawBody))
	}

	var enableRes struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
		Settings    WallpaperSettings `json:"settings"`
		Status      StatusResponse    `json:"status"`
	}
	if err := json.Unmarshal(rawBody, &enableRes); err != nil {
		t.Fatalf("decode enable response: %v", err)
	}
	if !enableRes.OK || !enableRes.ReceiptAuto.Enabled || !enableRes.ReceiptAuto.Active {
		t.Fatalf("unexpected receiptAuto status after enable: %+v", enableRes.ReceiptAuto)
	}
	if enableRes.ReceiptAuto.PrevRunMode != "manual" || enableRes.ReceiptAuto.RunMode != "daemon" || enableRes.ReceiptAuto.CooldownSec != 600 {
		t.Fatalf("expected prevRunMode=manual runMode=daemon cooldown=600, got %+v", enableRes.ReceiptAuto)
	}
	if enableRes.Status.Mode != "daemon" || enableRes.Status.IdleTimeoutSec != 0 {
		t.Fatalf("expected status daemon 0s, got mode=%q idle=%d", enableRes.Status.Mode, enableRes.Status.IdleTimeoutSec)
	}
	if enableRes.Status.WallpapersCount != 1 {
		t.Fatalf("expected WallpapersCount=1 excluding reading-receipt.png, got %d", enableRes.Status.WallpapersCount)
	}
	if enableRes.Settings.Mode != 2 || enableRes.Settings.Rotate || enableRes.Settings.Name != receiptWallpaperFileName {
		t.Fatalf("unexpected wallpaper settings: %+v", enableRes.Settings)
	}

	// Verify config.json persistence
	cfg := loadBoxConfig(root)
	if cfg.RunMode != "daemon" || cfg.ReceiptAuto == nil || !cfg.ReceiptAuto.Enabled || cfg.ReceiptAuto.PrevRunMode != "manual" {
		t.Fatalf("unexpected persisted config: %+v", cfg)
	}
	if cfg.ReceiptAuto.PrevWallpaper == nil || cfg.ReceiptAuto.PrevWallpaper.Mode != 1 {
		t.Fatalf("expected PrevWallpaper mode=1 saved, got %+v", cfg.ReceiptAuto.PrevWallpaper)
	}
	if !fileExists(receiptTemplatePath(root)) {
		t.Fatalf("expected template file at %s", receiptTemplatePath(root))
	}

	// Verify rendered reading-receipt.png is valid 1072x1448 grayscale PNG with real pixel variance
	outImg := decodeTestGrayPNG(t, receiptWallpaperPath(root))
	if outImg.Bounds().Dx() != 1072 || outImg.Bounds().Dy() != 1448 {
		t.Fatalf("unexpected wallpaper bounds: %v", outImg.Bounds())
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
		t.Fatalf("expected high dynamic range receipt pixels, got min=%d max=%d", minShade, maxShade)
	}

	// GET /api/wallpapers should expose receiptAuto status and hide reading-receipt.png from items
	wpResp, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET /api/wallpapers: %v", err)
	}
	var wpBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
		Items       []FileEntry       `json:"items"`
	}
	_ = json.NewDecoder(wpResp.Body).Decode(&wpBody)
	wpResp.Body.Close()
	if !wpBody.ReceiptAuto.Enabled || !wpBody.ReceiptAuto.Active {
		t.Fatalf("GET /api/wallpapers missing active receiptAuto: %+v", wpBody.ReceiptAuto)
	}
	for _, it := range wpBody.Items {
		if strings.EqualFold(it.Name, receiptWallpaperFileName) {
			t.Fatalf("GET /api/wallpapers should omit %s from user items, got %+v", receiptWallpaperFileName, wpBody.Items)
		}
	}
	if len(wpBody.Items) != 1 || wpBody.Items[0].Name != "user-bg.png" {
		t.Fatalf("expected only user-bg.png in items, got %+v", wpBody.Items)
	}

	// 2. Disable restores manual mode (15m idle timeout), restores prior wallpaper, and removes reading-receipt.png
	disResp, err := http.Post(ts.URL+"/api/wallpapers/receipt-auto", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatalf("POST disable: %v", err)
	}
	var disRes struct {
		OK           bool              `json:"ok"`
		RestoredMode string            `json:"restoredMode"`
		Settings     WallpaperSettings `json:"settings"`
		ReceiptAuto  ReceiptAutoStatus `json:"receiptAuto"`
		Status       StatusResponse    `json:"status"`
	}
	_ = json.NewDecoder(disResp.Body).Decode(&disRes)
	disResp.Body.Close()
	if disResp.StatusCode != http.StatusOK || !disRes.OK || disRes.RestoredMode != "manual" {
		t.Fatalf("unexpected disable response: status=%d res=%+v", disResp.StatusCode, disRes)
	}
	if disRes.ReceiptAuto.Enabled || disRes.Status.Mode != "manual" || disRes.Status.IdleTimeoutSec != 900 {
		t.Fatalf("expected restored manual mode, got status=%+v receiptAuto=%+v", disRes.Status, disRes.ReceiptAuto)
	}
	if disRes.Settings.Mode != 1 {
		t.Fatalf("expected restored wallpaper mode=1, got %+v", disRes.Settings)
	}
	if fileExists(receiptWallpaperPath(root)) {
		t.Fatalf("expected %s deleted on disable", receiptWallpaperFileName)
	}

	// 3. Starting in daemon mode -> enable -> disable stays daemon
	root2 := t.TempDir()
	setupTestReceiptFixture(t, root2, now, 2000, 1000, 1200, 3600)
	appDaemon := newTestAppNoPin(root2, 0, "daemon", "Kindle", 0)
	defer appDaemon.triggerShutdown()
	tsDaemon := httptest.NewServer(appDaemon.routes())
	defer tsDaemon.Close()

	resp2 := postReceiptAutoEnable(t, tsDaemon.URL, tmpl)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("daemon enable failed: %d", resp2.StatusCode)
	}
	disResp2, err := http.Post(tsDaemon.URL+"/api/wallpapers/receipt-auto", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatalf("daemon disable: %v", err)
	}
	var disRes2 struct {
		RestoredMode string         `json:"restoredMode"`
		Status       StatusResponse `json:"status"`
	}
	_ = json.NewDecoder(disResp2.Body).Decode(&disRes2)
	disResp2.Body.Close()
	if disRes2.RestoredMode != "daemon" || disRes2.Status.Mode != "daemon" || disRes2.Status.IdleTimeoutSec != 0 {
		t.Fatalf("expected daemon mode preserved, got %+v", disRes2)
	}
}

func TestReceiptAutoCooldownBookSwitchAndMidnightGuard(t *testing.T) {
	oldDebounce := receiptBookDebounce
	receiptBookDebounce = 0
	defer func() { receiptBookDebounce = oldDebounce }()

	root := t.TempDir()
	baseNow := time.Date(2026, 12, 8, 14, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, baseNow, 2000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			ShowNote:    boolPtr(true),
			CooldownSec: 600,
			PrevRunMode: "manual",
		}
		return nil
	})

	// Initial render at t0
	rendered, retryAfter, err := app.maybeRenderReceiptAuto(baseNow, false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("initial maybeRenderReceiptAuto: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	cfg1 := app.getBoxConfig().ReceiptAuto
	if cfg1.LastRenderedBook != "bookA" {
		t.Fatalf("expected bookA, got %q", cfg1.LastRenderedBook)
	}
	firstNoteQuote := cfg1.LastNoteQuote
	firstNoteText := cfg1.LastNoteText
	if firstNoteQuote == "" && firstNoteText == "" {
		t.Fatalf("expected initial note picked from bookA")
	}

	// 1. Unchanged data even after 10m -> skip
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(10*time.Minute), false)
	if err != nil || rendered || retryAfter != 0 {
		t.Fatalf("expected skip on unchanged data, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// 2. Same book data change inside 600s cooldown (+30s) -> skip with retryAfter ~570s and mark pending
	todayStr := baseNow.Format("20060102")
	writeTestReadingTimeV2(t, root, todayStr, 1980, map[string]int64{"bookA": 3780}, nil)

	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(30*time.Second), false)
	if err != nil || rendered || retryAfter != 570*time.Second {
		t.Fatalf("expected cooldown skip at +30s with retryAfter=570s, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	app.receiptAutoMu.Lock()
	pending := app.receiptPendingRender
	app.receiptAutoMu.Unlock()
	if !pending {
		t.Fatalf("expected receiptPendingRender=true during cooldown")
	}

	// 3. After cooldown (+601s) -> renders and preserves existing note for same book & same day
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(601*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("expected render after cooldown at +601s, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	cfg2 := app.getBoxConfig().ReceiptAuto
	if cfg2.LastNoteQuote != firstNoteQuote || cfg2.LastNoteText != firstNoteText {
		t.Fatalf("expected same note preserved across same-book refresh, got (%q,%q) want (%q,%q)",
			cfg2.LastNoteQuote, cfg2.LastNoteText, firstNoteQuote, firstNoteText)
	}

	// 4. Switching book inside 600s cooldown (+615s) -> renders immediately (0s debounce) and switches note to bookB
	setupTestReceiptFixture(t, root, baseNow, 2000, 3000, 2100, 3900)
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(615*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("expected immediate render on book switch, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	cfg3 := app.getBoxConfig().ReceiptAuto
	if cfg3.LastRenderedBook != "bookB" {
		t.Fatalf("expected bookB after switch, got %q", cfg3.LastRenderedBook)
	}
	if !strings.Contains(cfg3.LastNoteQuote, "最大的幸运") {
		t.Fatalf("expected note from bookB, got %q", cfg3.LastNoteQuote)
	}

	// 5. Midnight rollover with 0 min today & same book -> skip overwriting yesterday's receipt
	nextDay := baseNow.Add(24 * time.Hour)
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(nextDay, false)
	if err != nil || rendered || retryAfter != 0 {
		t.Fatalf("expected midnight 0-min guard to skip, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// Once today reaches >= 60s -> updates cleanly
	nextDayStr := nextDay.Format("20060102")
	writeTestReadingTimeV2(t, root, nextDayStr, 90, map[string]int64{"bookB": 90}, map[string]int64{todayStr: 2100})
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(nextDay.Add(2*time.Minute), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("expected render once today has >=60s, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if app.getBoxConfig().ReceiptAuto.LastRenderedDate != nextDayStr {
		t.Fatalf("expected date updated to %s, got %s", nextDayStr, app.getBoxConfig().ReceiptAuto.LastRenderedDate)
	}

	// 6. User switches wallpaper away -> status becomes paused & watcher skips updates
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 1}); err != nil {
		t.Fatalf("write cover wallpaper mode: %v", err)
	}
	stPaused := app.getReceiptAutoStatus()
	if !stPaused.Enabled || stPaused.Active || stPaused.PausedReason != "wallpaper_mode" {
		t.Fatalf("expected paused wallpaper_mode status, got %+v", stPaused)
	}
	writeTestReadingTimeV2(t, root, nextDayStr, 600, map[string]int64{"bookB": 600}, map[string]int64{todayStr: 2100})
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(nextDay.Add(5*time.Minute), false)
	if err != nil || rendered || retryAfter != 0 {
		t.Fatalf("expected skip while wallpaper mode switched away, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
}

func TestReceiptWrapCJKPunctuationAndBarcode(t *testing.T) {
	// Mock fixed-width 10px/rune measurer, maxW=60 (6 runes per line)
	measure := func(s string) float64 {
		return float64(len([]rune(s)) * 10)
	}
	lines := wrapReceiptTextGo("卡拉马佐夫兄弟）", 60, 2, measure)
	if len(lines) != 2 || strings.HasPrefix(lines[1], "）") {
		t.Fatalf("closing paren should pull preceding char instead of starting line 2 alone, got %v", lines)
	}
	lines2 := wrapReceiptTextGo("卡拉马佐夫(兄弟)", 60, 2, measure)
	if len(lines2) != 2 || strings.HasSuffix(lines2[0], "(") {
		t.Fatalf("opening paren should wrap with next char, got %v", lines2)
	}

	b1 := computeReceiptBarcodeBars("20261208|bookA", 50, 900)
	b2 := computeReceiptBarcodeBars("20261208|bookA", 50, 900)
	b3 := computeReceiptBarcodeBars("20261208|bookB", 50, 900)
	if len(b1) < 40 || len(b1) != len(b2) {
		t.Fatalf("unexpected barcode bars length: %d vs %d", len(b1), len(b2))
	}
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("barcode should be deterministic at bar %d: %v vs %v", i, b1[i], b2[i])
		}
	}
	sameOther := true
	for i := range b1 {
		if b1[i] != b3[i] {
			sameOther = false
			break
		}
	}
	if sameOther {
		t.Fatalf("expected different books to produce distinct barcodes")
	}
}

func TestReceiptProgressNewerThanShelfSwitchAndRawCaches(t *testing.T) {
	oldDebounce := receiptBookDebounce
	receiptBookDebounce = 0
	defer func() { receiptBookDebounce = oldDebounce }()

	root := t.TempDir()
	baseNow := time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, baseNow, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			ShowNote:    boolPtr(true),
			CooldownSec: 60,
			PrevRunMode: "manual",
		}
		return nil
	})

	// Initial render chooses bookA (higher lastOpened).
	rendered, _, err := app.maybeRenderReceiptAuto(baseNow, false)
	if err != nil || !rendered {
		t.Fatalf("initial render failed: rendered=%v err=%v", rendered, err)
	}
	if got := app.getBoxConfig().ReceiptAuto.LastRenderedBook; got != "bookA" {
		t.Fatalf("expected initial bookA, got %q", got)
	}
	if !fileExists(receiptTmplCachePath(root)) || !fileExists(receiptBaseCachePath(root)) {
		t.Fatalf("expected raw template and base cache files to be created")
	}

	// Simulate user switching to bookB and turning a page: progress/bookB.json mtime becomes strictly newer
	// than kindle-shelf.json even before kindle-worker updates lastOpened on kindle-shelf.json.
	progBPath := filepath.Join(root, "kindle-legado", "data", "progress", "bookB.json")
	_ = os.WriteFile(progBPath, []byte(`{"chapter":"c/6","offset":20}`), 0o644)
	future := time.Now().Add(5 * time.Second)
	_ = os.Chtimes(progBPath, future, future)

	rendered, _, err = app.maybeRenderReceiptAuto(baseNow.Add(5*time.Second), false)
	if err != nil || !rendered {
		t.Fatalf("expected immediate switch via newer progress file: rendered=%v err=%v", rendered, err)
	}
	if got := app.getBoxConfig().ReceiptAuto.LastRenderedBook; got != "bookB" {
		t.Fatalf("expected bookB chosen via newer progress file, got %q", got)
	}
}

func TestReceiptAutoTemplateFontMetadataAndReuse(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 2000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	tmpl := makeTestReceiptTemplatePNG(t, 1072, 1448)
	const fontName = "汇文明朝体GBKv1.001.ttf"

	// 1. Multipart enable with template + templateFont persists and exposes templateFont.
	resp1 := postReceiptAutoEnableWithFont(t, ts.URL, tmpl, true, fontName)
	raw1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("enable with font expected 200, got %d body=%s", resp1.StatusCode, string(raw1))
	}
	var en1 struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	if err := json.Unmarshal(raw1, &en1); err != nil {
		t.Fatalf("decode enable response: %v", err)
	}
	if !en1.OK || en1.ReceiptAuto.TemplateFont != fontName || en1.ReceiptAuto.TemplateWidth != 1072 || en1.ReceiptAuto.TemplateHeight != 1448 {
		t.Fatalf("unexpected enable receiptAuto: %+v", en1.ReceiptAuto)
	}

	// Verify GET /api/wallpapers/receipt-auto and GET /api/wallpapers both expose templateFont.
	getAutoResp, err := http.Get(ts.URL + "/api/wallpapers/receipt-auto")
	if err != nil {
		t.Fatalf("GET receipt-auto: %v", err)
	}
	var getAutoBody struct {
		OK bool `json:"ok"`
		ReceiptAutoStatus
	}
	_ = json.NewDecoder(getAutoResp.Body).Decode(&getAutoBody)
	getAutoResp.Body.Close()
	if !getAutoBody.OK || getAutoBody.TemplateFont != fontName || !getAutoBody.HasTemplate {
		t.Fatalf("GET /api/wallpapers/receipt-auto mismatch: %+v", getAutoBody)
	}

	getWpResp, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET wallpapers: %v", err)
	}
	var getWpBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	_ = json.NewDecoder(getWpResp.Body).Decode(&getWpBody)
	getWpResp.Body.Close()
	if !getWpBody.OK || getWpBody.ReceiptAuto.TemplateFont != fontName {
		t.Fatalf("GET /api/wallpapers mismatch: %+v", getWpBody.ReceiptAuto)
	}

	// 2. Disable keeps hasTemplate and templateFont while deleting reading-receipt.png.
	disResp, err := http.Post(ts.URL+"/api/wallpapers/receipt-auto", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatalf("POST disable: %v", err)
	}
	var disBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	_ = json.NewDecoder(disResp.Body).Decode(&disBody)
	disResp.Body.Close()
	if disResp.StatusCode != http.StatusOK || !disBody.OK || disBody.ReceiptAuto.Enabled {
		t.Fatalf("disable unexpected: status=%d body=%+v", disResp.StatusCode, disBody)
	}
	if !disBody.ReceiptAuto.HasTemplate || disBody.ReceiptAuto.TemplateFont != fontName ||
		disBody.ReceiptAuto.TemplateWidth != 1072 || disBody.ReceiptAuto.TemplateHeight != 1448 {
		t.Fatalf("expected hasTemplate & templateFont preserved after disable, got %+v", disBody.ReceiptAuto)
	}
	if fileExists(receiptWallpaperPath(root)) {
		t.Fatalf("expected %s removed on disable", receiptWallpaperFileName)
	}

	// 3. Re-enable via JSON without uploading a new template reuses template and preserves templateFont.
	reResp, err := http.Post(ts.URL+"/api/wallpapers/receipt-auto", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("POST JSON re-enable: %v", err)
	}
	rawRe, _ := io.ReadAll(reResp.Body)
	reResp.Body.Close()
	if reResp.StatusCode != http.StatusOK {
		t.Fatalf("JSON re-enable expected 200, got %d body=%s", reResp.StatusCode, string(rawRe))
	}
	var reBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	if err := json.Unmarshal(rawRe, &reBody); err != nil {
		t.Fatalf("decode re-enable: %v", err)
	}
	if !reBody.OK || !reBody.ReceiptAuto.Enabled || !reBody.ReceiptAuto.Active ||
		reBody.ReceiptAuto.TemplateFont != fontName ||
		reBody.ReceiptAuto.TemplateWidth != 1072 || reBody.ReceiptAuto.TemplateHeight != 1448 {
		t.Fatalf("re-enable did not preserve template metadata: %+v", reBody.ReceiptAuto)
	}
	if !fileExists(receiptWallpaperPath(root)) {
		t.Fatalf("expected %s rendered on JSON re-enable", receiptWallpaperFileName)
	}

	// 4. Uploading fallback template with empty templateFont clears it; uploading with font updates it.
	respFallback := postReceiptAutoEnableWithFont(t, ts.URL, tmpl, true, "")
	var fbBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	_ = json.NewDecoder(respFallback.Body).Decode(&fbBody)
	respFallback.Body.Close()
	if respFallback.StatusCode != http.StatusOK || !fbBody.OK || fbBody.ReceiptAuto.TemplateFont != "" {
		t.Fatalf("expected empty templateFont on fallback upload, got status=%d body=%+v", respFallback.StatusCode, fbBody.ReceiptAuto)
	}

	respUpgraded := postReceiptAutoEnableWithFont(t, ts.URL, tmpl, true, fontName)
	var upBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	_ = json.NewDecoder(respUpgraded.Body).Decode(&upBody)
	respUpgraded.Body.Close()
	if respUpgraded.StatusCode != http.StatusOK || !upBody.OK || upBody.ReceiptAuto.TemplateFont != fontName {
		t.Fatalf("expected upgraded templateFont=%q, got status=%d body=%+v", fontName, respUpgraded.StatusCode, upBody.ReceiptAuto)
	}
}

func TestReceiptAutoRollingLog(t *testing.T) {
	root := t.TempDir()
	logPath := receiptLogPath(root)

	// Write enough lines to exceed 64 KiB and verify trimming keeps the tail within cap.
	for i := 0; i < 900; i++ {
		appendReceiptAutoLog(root, fmt.Sprintf("rendered book=book-%04d trigger=inotify total=120ms (font=0ms base=10ms draw=30ms encode=80ms)", i))
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read rolling log: %v", err)
	}
	if len(data) == 0 || len(data) > receiptLogMaxBytes {
		t.Fatalf("expected rolling log size in (0, %d], got %d", receiptLogMaxBytes, len(data))
	}
	s := string(data)
	if !strings.Contains(s, "book-0899") {
		t.Fatalf("expected newest entry book-0899 retained in rolling log")
	}
	if strings.Contains(s, "book-0000") {
		t.Fatalf("expected oldest entry book-0000 trimmed from rolling log")
	}
	if !strings.HasSuffix(s, "\n") {
		t.Fatalf("expected rolling log to end with newline")
	}
}

func postReceiptAutoJSON(t *testing.T, baseURL string, payload map[string]any) (int, struct {
	OK          bool              `json:"ok"`
	Error       string            `json:"error"`
	ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
}) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	resp, err := http.Post(baseURL+"/api/wallpapers/receipt-auto", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("POST /api/wallpapers/receipt-auto: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var out struct {
		OK          bool              `json:"ok"`
		Error       string            `json:"error"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	_ = json.Unmarshal(body, &out)
	return resp.StatusCode, out
}

func assertGrayImageNonUniform(t *testing.T, label string, img *image.Gray, wantW, wantH int) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: expected non-nil gray image", label)
	}
	b := img.Bounds()
	if b.Dx() != wantW || b.Dy() != wantH {
		t.Fatalf("%s: dimensions=%dx%d want %dx%d", label, b.Dx(), b.Dy(), wantW, wantH)
	}
	var minP, maxP uint8 = 255, 0
	for _, px := range img.Pix {
		if px < minP {
			minP = px
		}
		if px > maxP {
			maxP = px
		}
	}
	if minP >= maxP {
		t.Fatalf("%s: expected non-uniform gray image, got min=%d max=%d", label, minP, maxP)
	}
}

func TestReceiptAutoMultiStyleNoTemplateHTTP(t *testing.T) {
	origScreen := detectCalendarScreenSizeFn
	detectCalendarScreenSizeFn = func() (int, int) { return 1072, 1448 }
	defer func() { detectCalendarScreenSizeFn = origScreen }()

	root := t.TempDir()
	now := time.Date(2026, 12, 9, 20, 30, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, now, 5000, 3000, 2400, 7200)
	writeTestReadingTimeV2(t, root, now.Format("20060102"), 2400, map[string]int64{
		"bookA": 7200,
		"bookB": 3600,
	}, map[string]int64{
		"20261202": 1800,
		"20261203": 2100,
		"20261207": 1500,
		"20261208": 3000,
	})

	app := newTestAppNoPin(root, 0, "manual", "Kindle", 15*time.Minute)
	defer app.triggerShutdown()
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// All three native Go styles must enable and render cleanly even without receipt-template.png.
	for _, st := range []string{receiptStylePeriodReceipt, receiptStyleReadingCalendar, receiptStyleReadingPulse} {
		code, body := postReceiptAutoJSON(t, ts.URL, map[string]any{
			"enabled": true,
			"style":   st,
		})
		if code != http.StatusOK || !body.OK {
			t.Fatalf("enable style %s failed: status=%d err=%q", st, code, body.Error)
		}
		if !body.ReceiptAuto.Enabled || !body.ReceiptAuto.Active || body.ReceiptAuto.Style != st {
			t.Fatalf("style %s status mismatch: %+v", st, body.ReceiptAuto)
		}
		if body.ReceiptAuto.HasTemplate {
			t.Fatalf("style %s should not require template PNG", st)
		}
		img := decodeTestGrayPNG(t, receiptWallpaperPath(root))
		assertGrayImageNonUniform(t, "http-style-"+st, img, 1072, 1448)
	}

	// Patch options without specifying "enabled" while already enabled.
	code, body := postReceiptAutoJSON(t, ts.URL, map[string]any{
		"style":            receiptStylePeriodReceipt,
		"billPeriod":       "month",
		"billLimit":        3,
		"billShowExcerpt":  false,
		"billShowProgress": false,
	})
	if code != http.StatusOK || !body.OK {
		t.Fatalf("option patch failed: status=%d err=%q", code, body.Error)
	}
	ra := body.ReceiptAuto
	if ra.Style != receiptStylePeriodReceipt || ra.BillPeriod != "month" || ra.BillLimit != 3 ||
		ra.BillShowExcerpt || ra.BillShowProgress || !ra.Active {
		t.Fatalf("unexpected patched receiptAuto status: %+v", ra)
	}

	// Switching to current_book when no template exists is rejected cleanly with 400 without corrupting active style.
	code, body = postReceiptAutoJSON(t, ts.URL, map[string]any{
		"style": receiptStyleCurrentBook,
	})
	if code != http.StatusBadRequest || body.OK || !strings.Contains(body.Error, "模板") {
		t.Fatalf("expected 400 template required for current_book without template, got status=%d body=%+v", code, body)
	}
	if cfgAfter := app.getBoxConfig().ReceiptAuto; cfgAfter == nil || cfgAfter.Style != receiptStylePeriodReceipt || !cfgAfter.Enabled {
		t.Fatalf("expected previous enabled style preserved after 400 rejection, got %+v", cfgAfter)
	}
}

func TestReceiptAutoCurrentBookOptionsAndCycleNoteHTTP(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 9, 21, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, now, 6000, 2000, 1800, 5400)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Upload v2 template with custom metrics and showEstRemain=false.
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	_ = mw.WriteField("enabled", "true")
	_ = mw.WriteField("style", receiptStyleCurrentBook)
	_ = mw.WriteField("templateVersion", "2")
	_ = mw.WriteField("templateFont", "")
	_ = mw.WriteField("leftMetric", "week")
	_ = mw.WriteField("rightMetric", "streak")
	_ = mw.WriteField("showEstRemain", "false")
	fw, err := mw.CreateFormFile("template", "receipt-template.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write(makeTestReceiptTemplatePNG(t, 1072, 1448))
	_ = mw.Close()

	resp, err := http.Post(ts.URL+"/api/wallpapers/receipt-auto", mw.FormDataContentType(), &form)
	if err != nil {
		t.Fatalf("multipart POST failed: %v", err)
	}
	var upBody struct {
		OK          bool              `json:"ok"`
		ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&upBody)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !upBody.OK {
		t.Fatalf("multipart upload failed: status=%d body=%+v", resp.StatusCode, upBody)
	}
	if upBody.ReceiptAuto.TemplateVersion != 2 || upBody.ReceiptAuto.LeftMetric != "week" ||
		upBody.ReceiptAuto.RightMetric != "streak" || upBody.ReceiptAuto.ShowEstRemain ||
		upBody.ReceiptAuto.NoteCount < 2 {
		t.Fatalf("unexpected v2 receiptAuto status: %+v", upBody.ReceiptAuto)
	}
	firstQuote := upBody.ReceiptAuto.LastNoteQuote
	firstPNG, err := os.ReadFile(receiptWallpaperPath(root))
	if err != nil {
		t.Fatalf("read rendered png: %v", err)
	}

	// Cycle note via option-only JSON POST and confirm quote and output bytes update.
	code, cyBody := postReceiptAutoJSON(t, ts.URL, map[string]any{
		"cycleNote": true,
	})
	if code != http.StatusOK || !cyBody.OK {
		t.Fatalf("cycleNote failed: status=%d err=%q", code, cyBody.Error)
	}
	if cyBody.ReceiptAuto.LastNoteQuote == "" || cyBody.ReceiptAuto.LastNoteQuote == firstQuote {
		t.Fatalf("expected quote to cycle from %q, got %q", firstQuote, cyBody.ReceiptAuto.LastNoteQuote)
	}
	secondPNG, err := os.ReadFile(receiptWallpaperPath(root))
	if err != nil {
		t.Fatalf("read second png: %v", err)
	}
	if bytes.Equal(firstPNG, secondPNG) {
		t.Fatalf("expected cycleNote to produce updated PNG bytes")
	}
}

func TestReceiptAutoStylesAllVariantsRenderGray(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 9, 19, 15, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, now, 5000, 3000, 2400, 7200)
	writeTestReadingTimeV2(t, root, now.Format("20060102"), 2400, map[string]int64{
		"bookA": 9000,
		"bookB": 4200,
	}, map[string]int64{
		"20261130": 1200,
		"20261201": 1800,
		"20261204": 2400,
		"20261208": 3600,
	})

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	fs, err := app.openReceiptFontSetCached()
	if err != nil {
		t.Fatalf("openReceiptFontSetCached: %v", err)
	}
	defer fs.close()

	populatedStats := ReadLegadoReadingStats(root, now)
	shelf := ReadLegadoShelf(root)
	var activeBook ShelfBook
	if len(shelf) > 0 {
		activeBook = shelf[0]
	}

	sizes := [][2]int{{1072, 1448}, {1236, 1648}, {1264, 1680}}
	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		for _, period := range []string{"week", "7d", "month"} {
			for _, limit := range []int{3, 5} {
				rc := &ReceiptAutoConfig{
					BillPeriod:       period,
					BillLimit:        limit,
					BillShowExcerpt:  boolPtr(limit == 5),
					BillShowProgress: boolPtr(limit == 3),
				}
				img := renderPeriodBillGray(root, now, w, h, fs, populatedStats, rc)
				assertGrayImageNonUniform(t, fmt.Sprintf("bill-%s-%d-%dx%d", period, limit, w, h), img, w, h)
			}
		}

		for _, ws := range []string{"mon", "sun"} {
			for _, maxBars := range []int{2, 3} {
				rc := &ReceiptAutoConfig{
					CalWeekStart:    ws,
					CalShowDailyMin: boolPtr(maxBars == 2),
					CalMaxBars:      maxBars,
				}
				img := renderReadingCalendarGray(root, now, w, h, fs, populatedStats, rc)
				assertGrayImageNonUniform(t, fmt.Sprintf("cal-%s-%d-%dx%d", ws, maxBars, w, h), img, w, h)
			}
		}

		for _, rng := range []string{"16w", "year"} {
			for _, topMode := range []string{"year", "total"} {
				for _, showTW := range []bool{true, false} {
					rc := &ReceiptAutoConfig{
						PulseRange:         rng,
						PulseShowTodayWeek: boolPtr(showTW),
						PulseShowCurrent:   boolPtr(rng == "16w"),
						PulseShowTop:       boolPtr(true),
						PulseTopMode:       topMode,
					}
					img := renderReadingPulseGray(root, now, w, h, fs, activeBook, 62, populatedStats, rc)
					assertGrayImageNonUniform(t, fmt.Sprintf("pulse-%s-%s-tw%v-%dx%d", rng, topMode, showTW, w, h), img, w, h)
				}
			}
		}
	}

	// Verify PulseShowTodayWeek visually differs and reacts to TodaySec / WeekSec changes.
	diffCount := func(a, b *image.Gray) int {
		n := 0
		for i := range a.Pix {
			if a.Pix[i] != b.Pix[i] {
				n++
			}
		}
		return n
	}
	baseRC := &ReceiptAutoConfig{PulseRange: "16w", PulseShowTodayWeek: boolPtr(true), PulseShowCurrent: boolPtr(true), PulseShowTop: boolPtr(true)}
	classicRC := &ReceiptAutoConfig{PulseRange: "16w", PulseShowTodayWeek: boolPtr(false), PulseShowCurrent: boolPtr(true), PulseShowTop: boolPtr(true)}
	imgTW := renderReadingPulseGray(root, now, 1072, 1448, fs, activeBook, 62, populatedStats, baseRC)
	imgClassic := renderReadingPulseGray(root, now, 1072, 1448, fs, activeBook, 62, populatedStats, classicRC)
	if d := diffCount(imgTW, imgClassic); d < 500 {
		t.Fatalf("expected visible diff between pulse today/week and classic layouts, got %d pixels", d)
	}
	statsMoreToday := populatedStats
	statsMoreToday.TodaySec += 3600
	imgMoreToday := renderReadingPulseGray(root, now, 1072, 1448, fs, activeBook, 62, statsMoreToday, baseRC)
	if d := diffCount(imgTW, imgMoreToday); d < 50 {
		t.Fatalf("expected visible diff when TodaySec changes with pulseShowTodayWeek=true, got %d pixels", d)
	}
	statsMoreWeek := populatedStats
	statsMoreWeek.WeekSec += 7200
	imgMoreWeek := renderReadingPulseGray(root, now, 1072, 1448, fs, activeBook, 62, statsMoreWeek, baseRC)
	if d := diffCount(imgTW, imgMoreWeek); d < 50 {
		t.Fatalf("expected visible diff when WeekSec changes with pulseShowTodayWeek=true, got %d pixels", d)
	}

	// Expanded current-book card when top books list is hidden (all sizes & ranges).
	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		for _, rng := range []string{"16w", "year"} {
			rc := &ReceiptAutoConfig{
				PulseRange:         rng,
				PulseShowTodayWeek: boolPtr(true),
				PulseShowCurrent:   boolPtr(true),
				PulseShowTop:       boolPtr(false),
				PulseTopMode:       "total",
			}
			img := renderReadingPulseGray(root, now, w, h, fs, activeBook, 62, populatedStats, rc)
			assertGrayImageNonUniform(t, fmt.Sprintf("pulse-expanded-%s-%dx%d", rng, w, h), img, w, h)
		}
	}

	// Switching year vs total scope affects top KPIs even when book ranking is hidden.
	scopeStats := populatedStats
	scopeStats.TotalSec = 360000
	scopeStats.ActiveDays = 180
	noTopYear := &ReceiptAutoConfig{PulseRange: "16w", PulseShowTodayWeek: boolPtr(true), PulseShowCurrent: boolPtr(true), PulseShowTop: boolPtr(false), PulseTopMode: "year"}
	noTopTotal := &ReceiptAutoConfig{PulseRange: "16w", PulseShowTodayWeek: boolPtr(true), PulseShowCurrent: boolPtr(true), PulseShowTop: boolPtr(false), PulseTopMode: "total"}
	imgNoTopYear := renderReadingPulseGray(root, now, 1072, 1448, fs, activeBook, 62, scopeStats, noTopYear)
	imgNoTopTotal := renderReadingPulseGray(root, now, 1072, 1448, fs, activeBook, 62, scopeStats, noTopTotal)
	if d := diffCount(imgNoTopYear, imgNoTopTotal); d < 300 {
		t.Fatalf("expected visible KPI diff between year and total scope when top books hidden, got %d pixels", d)
	}
	if d := diffCount(imgTW, imgNoTopYear); d < 1000 {
		t.Fatalf("expected visible diff between compact and expanded current-book card, got %d pixels", d)
	}

	// Empty reading stats and empty book must still render cleanly without panicking.
	emptyStats := ReadingStatsResponse{}
	assertGrayImageNonUniform(t, "bill-empty", renderPeriodBillGray(root, now, 1072, 1448, fs, emptyStats, &ReceiptAutoConfig{}), 1072, 1448)
	assertGrayImageNonUniform(t, "cal-empty", renderReadingCalendarGray(root, now, 1072, 1448, fs, emptyStats, &ReceiptAutoConfig{}), 1072, 1448)
	assertGrayImageNonUniform(t, "pulse-empty", renderReadingPulseGray(root, now, 1072, 1448, fs, ShelfBook{}, 0, emptyStats, &ReceiptAutoConfig{}), 1072, 1448)
}

func TestPulseHeatmapColumnMonth(t *testing.T) {
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local)
	startMon := time.Date(2026, 8, 24, 0, 0, 0, 0, time.Local)
	wantTransitions := map[int]time.Month{
		0:  time.August,
		1:  time.September,
		5:  time.October,
		10: time.November,
		14: time.December,
	}
	var lastMonth time.Month
	gotTransitions := make(map[int]time.Month)
	for col := 0; col < 16; col++ {
		colMon := startMon.AddDate(0, 0, col*7)
		m := pulseHeatmapColumnMonth(colMon, today)
		if col == 0 || m != lastMonth {
			gotTransitions[col] = m
			lastMonth = m
		}
	}
	if len(gotTransitions) != len(wantTransitions) {
		t.Fatalf("unexpected transition count: got %v, want %v", gotTransitions, wantTransitions)
	}
	for col, wantM := range wantTransitions {
		if gotTransitions[col] != wantM {
			t.Fatalf("col %d month transition: got %v, want %v (all=%v)", col, gotTransitions[col], wantM, gotTransitions)
		}
	}

	clampCases := []struct {
		name   string
		colMon time.Time
		today  time.Time
		want   time.Month
	}{
		{
			name:   "month-end Monday does not leak next month",
			colMon: time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local),
			today:  time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local),
			want:   time.November,
		},
		{
			name:   "Dec 1 Tuesday clamps to December",
			colMon: time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local),
			today:  time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local),
			want:   time.December,
		},
		{
			name:   "year-end Wednesday does not leak January",
			colMon: time.Date(2025, 12, 29, 0, 0, 0, 0, time.Local),
			today:  time.Date(2025, 12, 31, 0, 0, 0, 0, time.Local),
			want:   time.December,
		},
		{
			name:   "Jan 1 Thursday reaches January",
			colMon: time.Date(2025, 12, 29, 0, 0, 0, 0, time.Local),
			today:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local),
			want:   time.January,
		},
	}
	for _, tc := range clampCases {
		if got := pulseHeatmapColumnMonth(tc.colMon, tc.today); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestReceiptAutoConfigCloneIsolation(t *testing.T) {
	orig := BoxConfig{
		ReceiptAuto: &ReceiptAutoConfig{
			Enabled:          true,
			Style:            receiptStylePeriodReceipt,
			ShowNote:         boolPtr(true),
			ShowEstRemain:    boolPtr(false),
			BillShowExcerpt:  boolPtr(true),
			BillShowProgress: boolPtr(false),
			CalShowDailyMin:  boolPtr(true),
			PulseShowCurrent: boolPtr(false),
			PulseShowTop:     boolPtr(true),
		},
	}
	cloned := cloneBoxConfig(orig)
	if cloned.ReceiptAuto == nil || cloned.ReceiptAuto == orig.ReceiptAuto {
		t.Fatalf("cloneBoxConfig did not deep-copy ReceiptAuto pointer")
	}

	*cloned.ReceiptAuto.ShowNote = false
	*cloned.ReceiptAuto.ShowEstRemain = true
	*cloned.ReceiptAuto.BillShowExcerpt = false
	*cloned.ReceiptAuto.BillShowProgress = true
	*cloned.ReceiptAuto.CalShowDailyMin = false
	*cloned.ReceiptAuto.PulseShowCurrent = true
	*cloned.ReceiptAuto.PulseShowTop = false

	if !*orig.ReceiptAuto.ShowNote || *orig.ReceiptAuto.ShowEstRemain ||
		!*orig.ReceiptAuto.BillShowExcerpt || *orig.ReceiptAuto.BillShowProgress ||
		!*orig.ReceiptAuto.CalShowDailyMin || *orig.ReceiptAuto.PulseShowCurrent ||
		!*orig.ReceiptAuto.PulseShowTop {
		t.Fatalf("mutating cloned bool pointers leaked to original ReceiptAutoConfig: %+v", orig.ReceiptAuto)
	}
}

func TestReceiptAutoHotCacheAndMemoryPNG(t *testing.T) {
	origScreen := detectCalendarScreenSizeFn
	detectCalendarScreenSizeFn = func() (int, int) { return 1072, 1448 }
	defer func() { detectCalendarScreenSizeFn = origScreen }()

	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 5000, 3000, 1800, 5400)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Initial render warms fontSet faces, paper card, state signature, and RAM PNG buffer.
	code, body := postReceiptAutoJSON(t, ts.URL, map[string]any{
		"enabled": true,
		"style":   receiptStylePeriodReceipt,
	})
	if code != http.StatusOK || !body.OK {
		t.Fatalf("initial enable failed: status=%d err=%q", code, body.Error)
	}

	app.receiptFontMu.Lock()
	fs1 := app.receiptFontSet
	faceCount1 := 0
	if fs1 != nil {
		faceCount1 = len(fs1.faces)
	}
	app.receiptFontMu.Unlock()
	if fs1 == nil || !fs1.shared || faceCount1 == 0 {
		t.Fatalf("expected warm shared receiptFontSet with faces, got %+v (faces=%d)", fs1, faceCount1)
	}

	app.receiptAutoMu.Lock()
	sig1 := app.receiptStateSig
	png1 := app.receiptPNGData
	app.receiptAutoMu.Unlock()
	if sig1 == "" || len(png1) == 0 {
		t.Fatalf("expected warm receiptStateSig and receiptPNGData, got sig=%q len=%d", sig1, len(png1))
	}

	receiptPaperCacheMu.Lock()
	cachedPaperW, cachedPaperH := receiptPaperW, receiptPaperH
	hasPaper := receiptPaperImg != nil
	receiptPaperCacheMu.Unlock()
	if !hasPaper || cachedPaperW != 1072 || cachedPaperH != 1448 {
		t.Fatalf("expected cached perforated paper card 1072x1448, got has=%v %dx%d", hasPaper, cachedPaperW, cachedPaperH)
	}

	// 2. Option update reuses shared fontSet and state signature, and updates RAM PNG buffer.
	code, body = postReceiptAutoJSON(t, ts.URL, map[string]any{
		"billLimit":        3,
		"billShowProgress": false,
	})
	if code != http.StatusOK || !body.OK {
		t.Fatalf("option patch failed: status=%d err=%q", code, body.Error)
	}

	app.receiptFontMu.Lock()
	fs2 := app.receiptFontSet
	app.receiptFontMu.Unlock()
	if fs2 != fs1 {
		t.Fatalf("expected shared receiptFontSet pointer reused across renders")
	}

	app.receiptAutoMu.Lock()
	sig2 := app.receiptStateSig
	png2 := app.receiptPNGData
	app.receiptAutoMu.Unlock()
	if sig2 != sig1 || bytes.Equal(png1, png2) {
		t.Fatalf("expected state sig reused and PNG updated (sig1=%q sig2=%q samePNG=%v)", sig1, sig2, bytes.Equal(png1, png2))
	}

	// 3. HTTP wallpaper fetch matches the RAM PNG bytes and sets no-store + image/png.
	resp, err := http.Get(ts.URL + "/api/wallpapers/file?name=" + receiptWallpaperFileName)
	if err != nil {
		t.Fatalf("GET wallpaper file: %v", err)
	}
	gotBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected headers: status=%d ct=%q cc=%q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Cache-Control"))
	}
	if !bytes.Equal(gotBytes, png2) {
		t.Fatalf("HTTP wallpaper bytes mismatch with RAM cache (%d vs %d)", len(gotBytes), len(png2))
	}

	// 4. Disabling clears RAM PNG cache cleanly.
	code, _ = postReceiptAutoJSON(t, ts.URL, map[string]any{"enabled": false})
	if code != http.StatusOK {
		t.Fatalf("disable failed: status=%d", code)
	}
	app.receiptAutoMu.Lock()
	clearedLen := len(app.receiptPNGData)
	app.receiptAutoMu.Unlock()
	if clearedLen != 0 {
		t.Fatalf("expected receiptPNGData cleared on disable, got len=%d", clearedLen)
	}

	// 5. Idle eviction clears shared fontSet, paper cache, state sig, and RAM PNG.
	code, _ = postReceiptAutoJSON(t, ts.URL, map[string]any{
		"enabled": true,
		"style":   receiptStyleReadingPulse,
	})
	if code != http.StatusOK {
		t.Fatalf("re-enable failed: status=%d", code)
	}
	app.maybeEvictReceiptFontCache(time.Now().Add(receiptFontIdleEvictTTL + time.Second))

	app.receiptFontMu.Lock()
	evictedFS := app.receiptFontSet
	app.receiptFontMu.Unlock()
	app.receiptAutoMu.Lock()
	evictedSig := app.receiptStateSig
	evictedPNGLen := len(app.receiptPNGData)
	app.receiptAutoMu.Unlock()
	receiptPaperCacheMu.Lock()
	evictedPaper := receiptPaperImg
	receiptPaperCacheMu.Unlock()

	if evictedFS != nil || evictedSig != "" || evictedPNGLen != 0 || evictedPaper != nil {
		t.Fatalf("expected all hot caches evicted on idle TTL, got fs=%v sig=%q pngLen=%d paper=%v",
			evictedFS != nil, evictedSig, evictedPNGLen, evictedPaper != nil)
	}
}

func TestSelectPulseTopBooksModes(t *testing.T) {
	books := []ReadingBookStat{
		{ID: "monte", Name: "基督山伯爵", TotalSec: 150036, YearSec: 600},
		{ID: "karamazov", Name: "卡拉马佐夫兄弟", TotalSec: 41097, YearSec: 18000},
		{ID: "crime", Name: "罪与罚", TotalSec: 87098, YearSec: 0},
		{ID: "bailu", Name: "白鹿原", TotalSec: 64776, YearSec: 0},
	}

	for _, mode := range []string{"", "year", "unknown"} {
		got := selectPulseTopBooks(books, mode, 3)
		if len(got) != 2 {
			t.Fatalf("mode=%q: expected 2 year-active books, got %+v", mode, got)
		}
		if got[0].name != "卡拉马佐夫兄弟" || got[0].sec != 18000 ||
			got[1].name != "基督山伯爵" || got[1].sec != 600 {
			t.Fatalf("mode=%q: unexpected ranking %+v", mode, got)
		}
	}

	gotTotal := selectPulseTopBooks(books, "total", 3)
	if len(gotTotal) != 3 {
		t.Fatalf("mode=total: expected 3 books, got %+v", gotTotal)
	}
	if gotTotal[0].name != "基督山伯爵" || gotTotal[0].sec != 150036 ||
		gotTotal[1].name != "罪与罚" || gotTotal[1].sec != 87098 ||
		gotTotal[2].name != "白鹿原" || gotTotal[2].sec != 64776 {
		t.Fatalf("mode=total: unexpected ranking %+v", gotTotal)
	}
}

func TestReceiptAutoPulseTopModeAPIAndSig(t *testing.T) {
	origScreen := detectCalendarScreenSizeFn
	detectCalendarScreenSizeFn = func() (int, int) { return 1072, 1448 }
	defer func() { detectCalendarScreenSizeFn = origScreen }()

	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 5000, 3000, 1800, 5400)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if st := app.getReceiptAutoStatus(); st.PulseTopMode != "year" {
		t.Fatalf("expected default PulseTopMode=year, got %q", st.PulseTopMode)
	}

	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	code, body := postReceiptAutoJSON(t, ts.URL, map[string]any{
		"enabled":      true,
		"style":        receiptStyleReadingPulse,
		"pulseTopMode": "total",
	})
	if code != http.StatusOK || !body.OK {
		t.Fatalf("POST pulseTopMode=total failed: status=%d err=%q", code, body.Error)
	}
	if body.ReceiptAuto.PulseTopMode != "total" {
		t.Fatalf("expected response PulseTopMode=total, got %q", body.ReceiptAuto.PulseTopMode)
	}
	if st := app.getReceiptAutoStatus(); st.PulseTopMode != "total" {
		t.Fatalf("expected persisted PulseTopMode=total, got %q", st.PulseTopMode)
	}

	_, _, _, _, _, sigYear, _ := app.gatherReceiptState(now, &ReceiptAutoConfig{
		Style:        receiptStyleReadingPulse,
		PulseTopMode: "year",
	})
	_, _, _, _, _, sigTotal, _ := app.gatherReceiptState(now, &ReceiptAutoConfig{
		Style:        receiptStyleReadingPulse,
		PulseTopMode: "total",
	})
	if sigYear == sigTotal {
		t.Fatalf("expected gatherReceiptState signature to differ between year and total modes, both=%q", sigYear)
	}
}

func TestPeriodBillTotalsWithExternalDaily(t *testing.T) {
	// 4 external import days without per-book daily + 5 local days = 9 active days, 25733s total.
	stats := ReadingStatsResponse{
		Daily: []ReadingDayStat{
			{Date: "20261201", Sec: 709},
			{Date: "20261202", Sec: 3317},
			{Date: "20261203", Sec: 2117},
			{Date: "20261204", Sec: 4236},
			{Date: "20261205", Sec: 1664},
			{Date: "20261206", Sec: 1738},
			{Date: "20261207", Sec: 3487},
			{Date: "20261208", Sec: 8187},
			{Date: "20261209", Sec: 278},
		},
	}
	// Simulate 6 local books whose sum (15354) < global period daily (25733), and truncated top-3 sum is even smaller.
	totalSec, activeDays, avgSec := computePeriodBillTotals(stats, 15354, "20261201", "20261209")
	if activeDays != 9 || totalSec != 25733 || avgSec != 25733/9 {
		t.Fatalf("unexpected period bill totals with external daily: total=%d active=%d avg=%d", totalSec, activeDays, avgSec)
	}
	// When per-book sum exceeds stats.Daily (e.g. stale stats.Daily), keep allBooksSec rather than truncated limit.
	totalSec2, activeDays2, avgSec2 := computePeriodBillTotals(stats, 30000, "20261201", "20261209")
	if activeDays2 != 9 || totalSec2 != 30000 || avgSec2 != 30000/9 {
		t.Fatalf("expected allBooksSec=30000 to win over smaller daily sum, got total=%d active=%d avg=%d", totalSec2, activeDays2, avgSec2)
	}

	// Empty per-book items but external daily present must render cleanly without panicking.
	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	fs, err := app.openReceiptFontSetCached()
	if err != nil {
		t.Fatalf("openReceiptFontSetCached: %v", err)
	}
	defer fs.close()
	now := time.Date(2026, 12, 9, 17, 20, 0, 0, time.Local)
	img := renderPeriodBillGray(root, now, 1072, 1448, fs, stats, &ReceiptAutoConfig{
		BillPeriod: "month",
		BillLimit:  3,
	})
	assertGrayImageNonUniform(t, "bill-external-daily-only", img, 1072, 1448)
}

func TestReadingCalendarFallbackMultiBookAndUnattributed(t *testing.T) {
	now := time.Date(2026, 12, 9, 17, 20, 0, 0, time.Local)

	// 1. Multi-book fallback on day 5 when stats.Daily lacks 20261205, plus global-only day 1.
	statsMulti := ReadingStatsResponse{
		Daily: []ReadingDayStat{
			{Date: "20261201", Sec: 709},
		},
		Books: []ReadingBookStat{
			{ID: "b1", Name: "甲书", Daily: []ReadingDayStat{{Date: "20261205", Sec: 600}}},
			{ID: "b2", Name: "乙书", Daily: []ReadingDayStat{{Date: "20261205", Sec: 900}}},
		},
	}
	daySums, monthBooks, totalSec, activeDays := collectCalendarMonthData(now, statsMulti, map[string]string{})
	if daySums[1] != 709 || daySums[5] != 1500 || totalSec != 2209 || activeDays != 2 || len(monthBooks) != 2 {
		t.Fatalf("unexpected multi-book calendar fallback: day1=%d day5=%d total=%d active=%d books=%d",
			daySums[1], daySums[5], totalSec, activeDays, len(monthBooks))
	}

	// 2. Unattributed global-only month (0 books) must render cleanly.
	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	fs, err := app.openReceiptFontSetCached()
	if err != nil {
		t.Fatalf("openReceiptFontSetCached: %v", err)
	}
	defer fs.close()
	statsGlobalOnly := ReadingStatsResponse{
		Daily: []ReadingDayStat{
			{Date: "20261201", Sec: 709},
			{Date: "20261202", Sec: 3317},
		},
	}
	img := renderReadingCalendarGray(root, now, 1072, 1448, fs, statsGlobalOnly, &ReceiptAutoConfig{})
	assertGrayImageNonUniform(t, "cal-unattributed-only", img, 1072, 1448)
}

func TestReceiptInputWatchSigTracksLedger(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 9, 17, 20, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, now, 5000, 3000, 1800, 5400)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	sig1 := app.receiptInputWatchSig(now)

	if err := saveReadingLedger(root, ReadingLedger{Version: 1, Revision: 2}); err != nil {
		t.Fatalf("saveReadingLedger: %v", err)
	}
	sig2 := app.receiptInputWatchSig(now)
	if sig1 == sig2 {
		t.Fatalf("expected receiptInputWatchSig to change after reading-ledger.json update, both=%q", sig1)
	}
}

func TestChooseReceiptWatchInterval(t *testing.T) {
	cases := []struct {
		name          string
		hasFullWatch  bool
		hasRunWatch   bool
		legadoRunning bool
		want          time.Duration
	}{
		{name: "full watch running relaxes to 30s", hasFullWatch: true, hasRunWatch: true, legadoRunning: true, want: receiptWatchIdleInterval},
		{name: "full watch idle relaxes to 30s", hasFullWatch: true, hasRunWatch: true, legadoRunning: false, want: receiptWatchIdleInterval},
		{name: "run-only watch running keeps 3s", hasFullWatch: false, hasRunWatch: true, legadoRunning: true, want: receiptWatchInterval},
		{name: "run-only watch idle relaxes to 30s", hasFullWatch: false, hasRunWatch: true, legadoRunning: false, want: receiptWatchIdleInterval},
		{name: "no watch running keeps 3s", hasFullWatch: false, hasRunWatch: false, legadoRunning: true, want: receiptWatchInterval},
		{name: "no watch idle keeps 3s", hasFullWatch: false, hasRunWatch: false, legadoRunning: false, want: receiptWatchInterval},
	}
	for _, tc := range cases {
		if got := chooseReceiptWatchInterval(tc.hasFullWatch, tc.hasRunWatch, tc.legadoRunning); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestShouldSkipReceiptWatchCheck(t *testing.T) {
	cases := []struct {
		name           string
		bypassWatchSig bool
		sameSig        bool
		pending        bool
		cooldownArmed  bool
		trigger        string
		want           bool
	}{
		{name: "poll skips while cooldown timer is armed", sameSig: true, pending: true, cooldownArmed: true, trigger: "poll", want: true},
		{name: "poll retries pending render when no cooldown timer", sameSig: true, pending: true, cooldownArmed: false, trigger: "poll", want: false},
		{name: "notify still runs during cooldown for exit handling", sameSig: true, pending: true, cooldownArmed: true, trigger: "notify", want: false},
		{name: "poll runs when disk signature changed", sameSig: false, pending: true, cooldownArmed: true, trigger: "poll", want: false},
		{name: "bypass always runs for inotify", bypassWatchSig: true, sameSig: true, pending: true, cooldownArmed: true, trigger: "inotify", want: false},
		{name: "bypass always runs for cooldown expiry", bypassWatchSig: true, sameSig: true, pending: true, cooldownArmed: false, trigger: "cooldown", want: false},
		{name: "unchanged non-pending skips", sameSig: true, pending: false, cooldownArmed: false, trigger: "poll", want: true},
	}
	for _, tc := range cases {
		if got := shouldSkipReceiptWatchCheck(tc.bypassWatchSig, tc.sameSig, tc.pending, tc.cooldownArmed, tc.trigger); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestReceiptAutoLegacyCooldownMigration(t *testing.T) {
	if got := receiptCooldownSec(nil); got != 600 {
		t.Fatalf("nil config cooldown = %d, want 600", got)
	}
	for _, legacy := range []int{0, 60, 300} {
		if got := receiptCooldownSec(&ReceiptAutoConfig{CooldownSec: legacy}); got != 600 {
			t.Fatalf("legacy cooldown %d = %d, want 600", legacy, got)
		}
	}
	if got := receiptCooldownSec(&ReceiptAutoConfig{CooldownSec: 900}); got != 900 {
		t.Fatalf("custom cooldown 900 = %d, want 900", got)
	}
}

func TestReceiptAutoBookSwitchDebounceCoalesces(t *testing.T) {
	oldBookDeb := receiptBookDebounce
	oldExitDeb := receiptExitDebounce
	receiptBookDebounce = 20 * time.Second
	receiptExitDebounce = 8 * time.Second
	defer func() {
		receiptBookDebounce = oldBookDeb
		receiptExitDebounce = oldExitDeb
	}()

	root := t.TempDir()
	baseNow := time.Date(2026, 12, 11, 18, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, baseNow, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			ShowNote:    boolPtr(true),
			CooldownSec: 600,
		}
		return nil
	})

	// Initial render -> bookA
	if rendered, _, err := app.maybeRenderReceiptAuto(baseNow, false); err != nil || !rendered {
		t.Fatalf("initial render: rendered=%v err=%v", rendered, err)
	}

	// Switch to bookB at +10s -> deferred 20s
	setupTestReceiptFixture(t, root, baseNow, 1000, 6000, 1900, 3700)
	rendered, retryAfter, err := app.maybeRenderReceiptAuto(baseNow.Add(10*time.Second), false)
	if err != nil || rendered || retryAfter != 20*time.Second {
		t.Fatalf("bookB switch at +10s: got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// Switch again to bookC at +20s -> resets debounce to 20s for bookC
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	_ = os.WriteFile(shelfPath, []byte(`[
		{"id":"bookA","name":"A","lastOpened":1000,"progress":10},
		{"id":"bookB","name":"B","lastOpened":6000,"progress":20},
		{"id":"bookC","name":"C","lastOpened":9000,"progress":30}
	]`), 0o644)
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(20*time.Second), false)
	if err != nil || rendered || retryAfter != 20*time.Second {
		t.Fatalf("bookC switch at +20s: got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// At +35s (only 15s on bookC) -> still deferred 5s
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(35*time.Second), false)
	if err != nil || rendered || retryAfter != 5*time.Second {
		t.Fatalf("bookC at +35s: got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// At +40s (20s settled on bookC) -> renders bookC once
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(40*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("bookC at +40s: got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := app.getBoxConfig().ReceiptAuto.LastRenderedBook; got != "bookC" {
		t.Fatalf("expected bookC rendered, got %q", got)
	}
}

func TestReceiptAutoExitDebounceAndReenterCancel(t *testing.T) {
	oldBookDeb := receiptBookDebounce
	oldExitDeb := receiptExitDebounce
	oldLegadoRunning := isLegadoRunningFn
	receiptBookDebounce = 20 * time.Second
	receiptExitDebounce = 8 * time.Second
	defer func() {
		receiptBookDebounce = oldBookDeb
		receiptExitDebounce = oldExitDeb
		isLegadoRunningFn = oldLegadoRunning
	}()

	root := t.TempDir()
	baseNow := time.Date(2026, 12, 11, 18, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, baseNow, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			ShowNote:    boolPtr(true),
			CooldownSec: 600,
		}
		return nil
	})

	running := true
	isLegadoRunningFn = func() bool { return running }

	// Initial render at t0
	if rendered, _, err := app.maybeRenderReceiptAuto(baseNow, false); err != nil || !rendered {
		t.Fatalf("initial render: rendered=%v err=%v", rendered, err)
	}

	// Reading progresses on same book inside 10m cooldown, then Legado exits at +30s
	todayStr := baseNow.Format("20060102")
	writeTestReadingTimeV2(t, root, todayStr, 1980, map[string]int64{"bookA": 3780}, nil)
	running = false
	app.notifyReceiptLegadoExitAt(baseNow.Add(30 * time.Second))

	// At +33s (3s after exit) -> deferred 5s
	rendered, retryAfter, err := app.maybeRenderReceiptAuto(baseNow.Add(33*time.Second), false)
	if err != nil || rendered || retryAfter != 5*time.Second {
		t.Fatalf("exit debounce at +33s: got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// User re-opens Legado at +35s -> cancels exit debounce and returns to 10m reading cooldown
	running = true
	app.notifyReceiptLegadoStart()
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(35*time.Second), false)
	if err != nil || rendered || retryAfter != 565*time.Second {
		t.Fatalf("reenter at +35s should cancel exit debounce and return 565s cooldown, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}

	// Exit again at +40s, wait 8s -> renders final state at +48s
	running = false
	app.notifyReceiptLegadoExitAt(baseNow.Add(40 * time.Second))
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(48*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("exit settled at +48s: got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
}

func TestReceiptAutoCooldownFastPathAndSingleShelfRead(t *testing.T) {
	oldShelfFn := readLegadoShelfFn
	var shelfReads atomic.Int64
	readLegadoShelfFn = func(root string) []ShelfBook {
		shelfReads.Add(1)
		return oldShelfFn(root)
	}
	defer func() { readLegadoShelfFn = oldShelfFn }()

	root := t.TempDir()
	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, baseNow, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			ShowNote:    boolPtr(true),
			CooldownSec: 600,
		}
		return nil
	})

	// Initial render reads shelf exactly once (reused for stats).
	rendered, retryAfter, err := app.maybeRenderReceiptAuto(baseNow, false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("initial render: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := shelfReads.Load(); got != 1 {
		t.Fatalf("expected 1 shelf read on initial render, got %d", got)
	}

	// Unchanged data inside cooldown -> memory cache hit, still 1 shelf read.
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(15*time.Second), false)
	if err != nil || rendered || retryAfter != 0 {
		t.Fatalf("unchanged check at +15s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := shelfReads.Load(); got != 1 {
		t.Fatalf("expected 1 shelf read on unchanged check, got %d", got)
	}

	// Same-book reading-time updates inside cooldown -> fast path skips full shelf scan.
	todayStr := baseNow.Format("20060102")
	writeTestReadingTimeV2(t, root, todayStr, 1860, map[string]int64{"bookA": 3660}, nil)
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(30*time.Second), false)
	if err != nil || rendered || retryAfter != 570*time.Second {
		t.Fatalf("cooldown at +30s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	writeTestReadingTimeV2(t, root, todayStr, 1980, map[string]int64{"bookA": 3780}, nil)
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(60*time.Second), false)
	if err != nil || rendered || retryAfter != 540*time.Second {
		t.Fatalf("cooldown at +60s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	app.receiptAutoMu.Lock()
	pending := app.receiptPendingRender
	app.receiptAutoMu.Unlock()
	if !pending {
		t.Fatalf("expected receiptPendingRender=true during cooldown fast path")
	}
	if got := shelfReads.Load(); got != 1 {
		t.Fatalf("expected 0 extra shelf reads during same-book cooldown, got total=%d", got)
	}

	// After cooldown expires -> performs single shelf read and renders.
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(601*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("post-cooldown render at +601s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := shelfReads.Load(); got != 2 {
		t.Fatalf("expected 2 total shelf reads after post-cooldown render, got %d", got)
	}
}

func TestReceiptAutoCooldownFastPathPreservesBookSwitchConfigAndExit(t *testing.T) {
	oldBookDeb := receiptBookDebounce
	oldExitDeb := receiptExitDebounce
	oldLegadoRunning := isLegadoRunningFn
	oldShelfFn := readLegadoShelfFn
	receiptBookDebounce = 20 * time.Second
	receiptExitDebounce = 8 * time.Second
	var shelfReads atomic.Int64
	readLegadoShelfFn = func(root string) []ShelfBook {
		shelfReads.Add(1)
		return oldShelfFn(root)
	}
	defer func() {
		receiptBookDebounce = oldBookDeb
		receiptExitDebounce = oldExitDeb
		isLegadoRunningFn = oldLegadoRunning
		readLegadoShelfFn = oldShelfFn
	}()

	root := t.TempDir()
	baseNow := time.Date(2026, 12, 25, 11, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, baseNow, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			Style:       receiptStyleCurrentBook,
			ShowNote:    boolPtr(true),
			CooldownSec: 600,
		}
		return nil
	})
	running := true
	isLegadoRunningFn = func() bool { return running }

	// Initial render -> bookA (1 shelf read)
	if rendered, _, err := app.maybeRenderReceiptAuto(baseNow, false); err != nil || !rendered {
		t.Fatalf("initial render: rendered=%v err=%v", rendered, err)
	}

	// Switch book via newer progress/bookB.json while kindle-shelf.json still lists bookA newer.
	progB := filepath.Join(root, "kindle-legado", "data", "progress", "bookB.json")
	if err := os.WriteFile(progB, []byte(`{"context":"B progress","chapter":"ch1/2"}`), 0o644); err != nil {
		t.Fatalf("write bookB progress: %v", err)
	}
	future := time.Now().Add(10 * time.Second)
	_ = os.Chtimes(progB, future, future)

	if id, ok := detectCurrentReceiptBookID(root); !ok || id != "bookB" {
		t.Fatalf("expected detectCurrentReceiptBookID=bookB, got (%q, %v)", id, ok)
	}
	rendered, retryAfter, err := app.maybeRenderReceiptAuto(baseNow.Add(10*time.Second), false)
	if err != nil || rendered || retryAfter != 20*time.Second {
		t.Fatalf("bookB switch inside cooldown: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(30*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("bookB switch settled at +30s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := app.getBoxConfig().ReceiptAuto.LastRenderedBook; got != "bookB" {
		t.Fatalf("expected bookB rendered, got %q", got)
	}

	// Config change inside cooldown bypasses fast path and renders new style immediately.
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto.Style = receiptStyleReadingPulse
		return nil
	})
	if receiptConfigMatchesSignature(app.getBoxConfig().ReceiptAuto) {
		t.Fatalf("expected config mismatch after style change")
	}
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(40*time.Second), false)
	if err != nil || rendered || retryAfter != 590*time.Second {
		// Same bookB inside cooldown -> still observes 600s cooldown once full state check runs.
		t.Fatalf("style change inside same-book cooldown at +40s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	// Legado exit inside cooldown defers 8s without extra shelf reads, then renders after 8s.
	todayStr := baseNow.Format("20060102")
	writeTestReadingTimeV2(t, root, todayStr, 1980, map[string]int64{"bookB": 3780}, nil)
	running = false
	readsBeforeExit := shelfReads.Load()
	app.notifyReceiptLegadoExitAt(baseNow.Add(50 * time.Second))
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(53*time.Second), false)
	if err != nil || rendered || retryAfter != 5*time.Second {
		t.Fatalf("exit debounce at +53s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := shelfReads.Load(); got != readsBeforeExit {
		t.Fatalf("expected 0 shelf reads during exit debounce wait, got %d -> %d", readsBeforeExit, got)
	}
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(58*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("exit render at +58s: rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	if got := app.getBoxConfig().ReceiptAuto.Style; got != receiptStyleReadingPulse {
		t.Fatalf("expected style reading_pulse, got %q", got)
	}
}

func TestReceiptAutoWatchLoopSkipsPollDuringCooldown(t *testing.T) {
	oldInterval := receiptWatchInterval
	oldIdle := receiptWatchIdleInterval
	oldCoalesce := receiptFSNotifyCoalesce
	oldShelfFn := readLegadoShelfFn
	receiptWatchInterval = 25 * time.Millisecond
	receiptWatchIdleInterval = 25 * time.Millisecond
	receiptFSNotifyCoalesce = 10 * time.Millisecond
	var shelfReads atomic.Int64
	readLegadoShelfFn = func(root string) []ShelfBook {
		shelfReads.Add(1)
		return oldShelfFn(root)
	}
	defer func() {
		receiptWatchInterval = oldInterval
		receiptWatchIdleInterval = oldIdle
		receiptFSNotifyCoalesce = oldCoalesce
		readLegadoShelfFn = oldShelfFn
	}()

	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	if _, _, err := validateAndSaveReceiptTemplate(root, makeTestReceiptTemplatePNG(t, 1072, 1448)); err != nil {
		t.Fatalf("save template: %v", err)
	}
	if err := writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Rotate: false, Name: receiptWallpaperFileName}); err != nil {
		t.Fatalf("write wallpaper settings: %v", err)
	}
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.ReceiptAuto = &ReceiptAutoConfig{
			Enabled:     true,
			ShowNote:    boolPtr(true),
			CooldownSec: 600,
		}
		return nil
	})

	// Perform initial render, then advance reading time inside the 600s cooldown.
	if rendered, _, err := app.maybeRenderReceiptAuto(now, false); err != nil || !rendered {
		t.Fatalf("initial render: rendered=%v err=%v", rendered, err)
	}
	writeTestReadingTimeV2(t, root, now.Format("20060102"), 1980, map[string]int64{"bookA": 3780}, nil)
	readsAfterInitial := shelfReads.Load()

	done := make(chan struct{})
	go func() {
		app.watchReceiptAuto()
		close(done)
	}()

	// Trigger first check (arms ~600s cooldownTimer via fast path), then let multiple 25ms poll ticks fire.
	app.notifyReceiptWatch()
	time.Sleep(160 * time.Millisecond)

	app.triggerShutdown()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("watchReceiptAuto did not shut down cleanly")
	}

	if got := shelfReads.Load(); got != readsAfterInitial {
		t.Fatalf("expected 0 extra shelf reads across poll ticks while cooldown armed, before=%d after=%d", readsAfterInitial, got)
	}
}

func TestReceiptPulseShowTodayWeekAPIAndSignature(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	setupTestReceiptFixture(t, root, now, 5000, 1000, 1800, 3600)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	if !app.getReceiptAutoStatus().PulseShowTodayWeek {
		t.Fatalf("expected PulseShowTodayWeek default to true")
	}

	// JSON POST false
	reqJSON := httptest.NewRequest(http.MethodPost, "/api/wallpapers/receipt-auto", strings.NewReader(`{"enabled":true,"style":"reading_pulse","pulseShowTodayWeek":false}`))
	reqJSON.Header.Set("Content-Type", "application/json")
	recJSON := httptest.NewRecorder()
	app.handleWallpaperReceiptAuto(recJSON, reqJSON)
	if recJSON.Code != http.StatusOK {
		t.Fatalf("json POST status=%d body=%s", recJSON.Code, recJSON.Body.String())
	}
	if app.getReceiptAutoStatus().PulseShowTodayWeek {
		t.Fatalf("expected PulseShowTodayWeek=false after JSON POST")
	}
	if !receiptConfigMatchesSignature(app.getBoxConfig().ReceiptAuto) {
		t.Fatalf("expected signature to match after JSON POST")
	}

	// Deep clone independence
	cloned := cloneBoxConfig(app.getBoxConfig())
	*cloned.ReceiptAuto.PulseShowTodayWeek = true
	if app.getReceiptAutoStatus().PulseShowTodayWeek {
		t.Fatalf("cloneBoxConfig did not deep-copy PulseShowTodayWeek")
	}

	// Changing PulseShowTodayWeek invalidates signature match
	cfg := app.getBoxConfig().ReceiptAuto
	cfg.PulseShowTodayWeek = boolPtr(true)
	if receiptConfigMatchesSignature(cfg) {
		t.Fatalf("expected signature mismatch when PulseShowTodayWeek toggled")
	}

	// Multipart POST true
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("enabled", "true")
	_ = mw.WriteField("style", "reading_pulse")
	_ = mw.WriteField("pulseShowTodayWeek", "true")
	_ = mw.Close()
	reqMP := httptest.NewRequest(http.MethodPost, "/api/wallpapers/receipt-auto", &body)
	reqMP.Header.Set("Content-Type", mw.FormDataContentType())
	recMP := httptest.NewRecorder()
	app.handleWallpaperReceiptAuto(recMP, reqMP)
	if recMP.Code != http.StatusOK {
		t.Fatalf("multipart POST status=%d body=%s", recMP.Code, recMP.Body.String())
	}
	if !app.getReceiptAutoStatus().PulseShowTodayWeek {
		t.Fatalf("expected PulseShowTodayWeek=true after multipart POST")
	}
	if !receiptConfigMatchesSignature(app.getBoxConfig().ReceiptAuto) {
		t.Fatalf("expected signature to match after multipart POST")
	}

	// Legacy 28-segment signature must report mismatch so clients re-render automatically.
	legacy := app.getBoxConfig().ReceiptAuto
	legacy.LastSignature = "20261227|b1|1|10|50|false|10|20|reading_pulse|true|true|today|book|week|5|true|true|mon|true|2|16w|true|true|year|100|200|3|2"
	if receiptConfigMatchesSignature(legacy) {
		t.Fatalf("expected legacy signature without pulseShowTodayWeek to mismatch")
	}
}

func TestDrawLegadoLogoMarkGrayMatchesNewIcon(t *testing.T) {
	evictReceiptPaperCardCache()
	canvas := image.NewGray(image.Rect(0, 0, 160, 140))
	for i := range canvas.Pix {
		canvas.Pix[i] = 0xFF
	}

	x, y, size := 50, 50, 46
	drawnW := drawLegadoLogoMarkGray(canvas, x, y, size)
	// Open-book aspect (214/168 ~= 1.2738) with drawH = round(46*0.90) = 41 -> drawW = 52.
	if drawnW <= size || drawnW != 52 {
		t.Fatalf("expected wider Legado Plus open-book drawnW=52 (> %d), got %d", size, drawnW)
	}

	drawH := int(float64(size)*0.90 + 0.5)
	drawY := y + int(float64(size-drawH)*0.80+0.5)
	// Left and right halves must contain dark book ink.
	leftDark, rightDark := 0, 0
	for py := drawY; py < drawY+drawH; py++ {
		for px := x; px < x+drawnW/2-2; px++ {
			if canvas.GrayAt(px, py).Y < 60 {
				leftDark++
			}
		}
		for px := x + drawnW/2 + 2; px < x+drawnW; px++ {
			if canvas.GrayAt(px, py).Y < 60 {
				rightDark++
			}
		}
	}
	if leftDark < 150 || rightDark < 100 {
		t.Fatalf("expected dark ink on both pages, got leftDark=%d rightDark=%d", leftDark, rightDark)
	}

	// Center spine vertical strip must remain clearly lighter than adjacent dark pages (bilinear anti-aliased).
	spineX := x + drawnW/2
	spineLight := 0
	for py := drawY; py < drawY+drawH; py++ {
		if canvas.GrayAt(spineX, py).Y > 180 {
			spineLight++
		}
	}
	if spineLight < drawH-12 {
		t.Fatalf("expected crisp light center spine strip, got spineLight=%d/%d", spineLight, drawH)
	}

	// Right-page upper-center must contain the white '+' cutout surrounded by dark ink.
	rightWhite := 0
	for py := drawY + drawH/5; py < drawY+drawH*3/5; py++ {
		for px := x + drawnW*5/8; px < x+drawnW*7/8; px++ {
			if canvas.GrayAt(px, py).Y > 240 {
				rightWhite++
			}
		}
	}
	if rightWhite < 20 {
		t.Fatalf("expected white '+' cutout on right page, got %d white pixels", rightWhite)
	}

	// evictReceiptPaperCardCache must clear receiptLogoGrayImg and allow re-drawing.
	evictReceiptPaperCardCache()
	receiptLogoCacheMu.Lock()
	cleared := receiptLogoGrayImg == nil
	receiptLogoCacheMu.Unlock()
	if !cleared {
		t.Fatalf("expected evictReceiptPaperCardCache to clear receiptLogoGrayImg")
	}
	canvas2 := image.NewGray(image.Rect(0, 0, 160, 140))
	for i := range canvas2.Pix {
		canvas2.Pix[i] = 0xFF
	}
	if w2 := drawLegadoLogoMarkGray(canvas2, x, y, size); w2 != drawnW {
		t.Fatalf("expected redraw after eviction to return %d, got %d", drawnW, w2)
	}
}

func TestReceiptCurrentBookLegacyTemplateHeaderUpgrade(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 28, 16, 0, 0, 0, time.Local)
	setupTestReceiptFixture(t, root, now, 6000, 2000, 1800, 5400)

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	defer app.triggerShutdown()
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	W, H := 1072, 1448
	cardX := int(float64(W)*0.016 + 0.5)
	cardW := W - cardX*2
	cardTop := int(float64(H)*0.024 + 0.5)
	cardBottom := int(float64(H)*0.976 + 0.5)
	padX := int(float64(cardW)*0.052 + 0.5)
	innerL := cardX + padX
	innerR := cardX + cardW - padX
	logoY := cardTop + 38
	logoSize := 46

	// Build a legacy v2 template with an intentional black marker band in the old header area.
	tmpl := image.NewNRGBA(image.Rect(0, 0, W, H))
	for y := cardTop; y < cardBottom; y++ {
		for x := cardX; x < cardX+cardW; x++ {
			tmpl.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	for y := logoY; y < logoY+logoSize; y++ {
		for x := innerL; x < innerL+340; x++ {
			tmpl.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	var tmplBuf bytes.Buffer
	if err := png.Encode(&tmplBuf, tmpl); err != nil {
		t.Fatalf("encode legacy template: %v", err)
	}

	uploadTemplate := func(ver string) {
		t.Helper()
		var form bytes.Buffer
		mw := multipart.NewWriter(&form)
		_ = mw.WriteField("enabled", "true")
		_ = mw.WriteField("style", receiptStyleCurrentBook)
		_ = mw.WriteField("templateVersion", ver)
		_ = mw.WriteField("templateFont", "")
		fw, err := mw.CreateFormFile("template", "receipt-template.png")
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, _ = fw.Write(tmplBuf.Bytes())
		_ = mw.Close()
		resp, err := http.Post(ts.URL+"/api/wallpapers/receipt-auto", mw.FormDataContentType(), &form)
		if err != nil {
			t.Fatalf("upload template v%s: %v", ver, err)
		}
		var body struct {
			OK          bool              `json:"ok"`
			Error       string            `json:"error"`
			ReceiptAuto ReceiptAutoStatus `json:"receiptAuto"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !body.OK {
			t.Fatalf("upload v%s failed: status=%d err=%q", ver, resp.StatusCode, body.Error)
		}
		wantVer := 2
		if ver == "3" {
			wantVer = 3
		}
		if body.ReceiptAuto.TemplateVersion != wantVer {
			t.Fatalf("expected TemplateVersion=%d, got %d", wantVer, body.ReceiptAuto.TemplateVersion)
		}
	}

	// Uploading legacy v2 must erase the stale marker band and draw the new icon + LEGADO PLUS.
	uploadTemplate("2")
	img := decodeTestGrayPNG(t, receiptWallpaperPath(root))

	// Old marker band to the right of "LEGADO PLUS" (innerL+260..innerL+339) must be pure white.
	for y := logoY + 2; y < logoY+logoSize-2; y++ {
		for x := innerL + 260; x < innerL+340; x++ {
			if got := img.GrayAt(x, y).Y; got != 0xFF {
				t.Fatalf("expected legacy marker band cleared to 0xFF at (%d,%d), got %d", x, y, got)
			}
		}
	}
	// New icon region (innerL..innerL+52) must have dark ink.
	iconDark := 0
	for y := logoY; y < logoY+logoSize; y++ {
		for x := innerL; x < innerL+52; x++ {
			if img.GrayAt(x, y).Y < 60 {
				iconDark++
			}
		}
	}
	if iconDark < 250 {
		t.Fatalf("expected new icon dark pixels in upgraded header, got %d", iconDark)
	}
	// Right-side "NO." date stamp must still be present.
	noDark := 0
	for y := logoY; y < logoY+logoSize; y++ {
		for x := innerR - 180; x < innerR; x++ {
			if img.GrayAt(x, y).Y < 80 {
				noDark++
			}
		}
	}
	if noDark < 40 {
		t.Fatalf("expected right-side NO. text preserved, got %d dark pixels", noDark)
	}

	// Uploading v3 template must persist TemplateVersion=3 cleanly.
	uploadTemplate("3")
	if got := app.getReceiptAutoStatus().TemplateVersion; got != 3 {
		t.Fatalf("expected persisted TemplateVersion=3, got %d", got)
	}
}
