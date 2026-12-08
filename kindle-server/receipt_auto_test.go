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
	if enableRes.ReceiptAuto.PrevRunMode != "manual" || enableRes.ReceiptAuto.RunMode != "daemon" || enableRes.ReceiptAuto.CooldownSec != 60 {
		t.Fatalf("expected prevRunMode=manual runMode=daemon cooldown=60, got %+v", enableRes.ReceiptAuto)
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

	// 2. Same book data change inside 60s cooldown (+30s) -> skip with retryAfter ~30s and mark pending
	todayStr := baseNow.Format("20060102")
	writeTestReadingTimeV2(t, root, todayStr, 1980, map[string]int64{"bookA": 3780}, nil)

	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(30*time.Second), false)
	if err != nil || rendered || retryAfter != 30*time.Second {
		t.Fatalf("expected cooldown skip at +30s with retryAfter=30s, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	app.receiptAutoMu.Lock()
	pending := app.receiptPendingRender
	app.receiptAutoMu.Unlock()
	if !pending {
		t.Fatalf("expected receiptPendingRender=true during cooldown")
	}

	// 3. After cooldown (+61s) -> renders and preserves existing note for same book & same day
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(61*time.Second), false)
	if err != nil || !rendered || retryAfter != 0 {
		t.Fatalf("expected render after cooldown at +61s, got rendered=%v retry=%v err=%v", rendered, retryAfter, err)
	}
	cfg2 := app.getBoxConfig().ReceiptAuto
	if cfg2.LastNoteQuote != firstNoteQuote || cfg2.LastNoteText != firstNoteText {
		t.Fatalf("expected same note preserved across same-book refresh, got (%q,%q) want (%q,%q)",
			cfg2.LastNoteQuote, cfg2.LastNoteText, firstNoteQuote, firstNoteText)
	}

	// 4. Switching book inside 60s cooldown (+75s) -> renders immediately (0s debounce) and switches note to bookB
	setupTestReceiptFixture(t, root, baseNow, 2000, 3000, 2100, 3900)
	rendered, retryAfter, err = app.maybeRenderReceiptAuto(baseNow.Add(75*time.Second), false)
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
