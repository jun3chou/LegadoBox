package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseProcMeminfoLegacyKernel(t *testing.T) {
	// Legacy Kindle kernel (Linux 3.0.35 on KPW3/KV, 502.7 MiB RAM, no MemAvailable:)
	legacyRaw := []byte(strings.Join([]string{
		"MemTotal:         514764 kB",
		"MemFree:           61200 kB",
		"Buffers:           12400 kB",
		"Cached:           142000 kB",
		"SwapCached:            0 kB",
		"SReclaimable:      18400 kB",
		"SUnreclaim:        14200 kB",
	}, "\n"))

	total, avail, ok := parseProcMeminfo(legacyRaw)
	if !ok {
		t.Fatal("expected legacy kernel meminfo fallback to report available memory")
	}
	if total != 514764*1024 {
		t.Fatalf("unexpected total bytes: got %d, want %d", total, 514764*1024)
	}
	wantAvail := uint64(61200+12400+142000+18400) * 1024
	if avail != wantAvail {
		t.Fatalf("unexpected avail bytes: got %d, want %d", avail, wantAvail)
	}
	usedPct := float64(total-avail) * 100.0 / float64(total)
	if usedPct >= 99.0 || usedPct <= 10.0 {
		t.Fatalf("unexpected used percentage %.1f%% for legacy meminfo", usedPct)
	}

	// Modern kernel with explicit MemAvailable:
	modernRaw := []byte("MemTotal: 1017118 kB\nMemFree: 100000 kB\nMemAvailable: 542000 kB\nCached: 300000 kB\n")
	total2, avail2, ok2 := parseProcMeminfo(modernRaw)
	if !ok2 || total2 != 1017118*1024 || avail2 != 542000*1024 {
		t.Fatalf("unexpected modern meminfo parse: ok=%v total=%d avail=%d", ok2, total2, avail2)
	}

	// Clamp fallback sum to MemTotal if kernel accounting overlaps.
	clampRaw := []byte("MemTotal: 100000 kB\nMemFree: 60000 kB\nCached: 60000 kB\n")
	total3, avail3, ok3 := parseProcMeminfo(clampRaw)
	if !ok3 || total3 != 100000*1024 || avail3 != 100000*1024 {
		t.Fatalf("expected clamped avail == total, got ok=%v total=%d avail=%d", ok3, total3, avail3)
	}
}

func TestParseBatteryTempC(t *testing.T) {
	cases := []struct {
		supply string
		raw    int
		want   float64
	}{
		{"max77696-battery", 65, 18.3},
		{"max77696-battery", 650, 18.3},
		{"max77696-battery", 104, 40.0},
		{"max77696-battery", 45, 7.2},
		{"yoshi_battery", 72, 22.2},
		{"max77796-battery", 680, 20.0},
		{"mc13892_bat", 77, 25.0},
		{"battery", 250, 25.0},
		{"bd71827_bat", 385, 38.5},
		{"battery", 25400, 25.4},
		{"legacy-unknown", 68, 20.0},
		{"legacy-unknown", 680, 20.0},
	}
	for _, tc := range cases {
		got := parseBatteryTempC(tc.supply, tc.raw)
		if got != tc.want {
			t.Errorf("parseBatteryTempC(%q, %d) = %.1f, want %.1f", tc.supply, tc.raw, got, tc.want)
		}
	}
}

func TestQuestionsMatchMDNS(t *testing.T) {
	host := "legado-a1b2.local"
	inst := "legado-a1b2." + mdnsServiceType

	unrelated := []mdnsQuestion{
		{Name: "_airplay._tcp.local", Type: dnsTypePTR, Class: dnsClassIN},
		{Name: "_ipp._tcp.local", Type: dnsTypePTR, Class: dnsClassIN},
		{Name: "macbook.local", Type: dnsTypeA, Class: dnsClassIN},
	}
	if questionsMatchMDNS(unrelated, host, inst) {
		t.Fatal("expected unrelated LAN mDNS queries to be ignored")
	}

	matching := [][]mdnsQuestion{
		{{Name: host, Type: dnsTypeA, Class: dnsClassIN}},
		{{Name: mdnsServiceType, Type: dnsTypePTR, Class: dnsClassIN}},
		{{Name: mdnsMetaService, Type: dnsTypePTR, Class: dnsClassIN}},
		{{Name: inst, Type: dnsTypeSRV, Class: dnsClassIN}},
		{{Name: inst, Type: dnsTypeTXT, Class: dnsClassIN}},
	}
	for i, qs := range matching {
		if !questionsMatchMDNS(qs, host, inst) {
			t.Fatalf("case %d: expected questionsMatchMDNS to return true for %+v", i, qs)
		}
	}
}

func TestParsePowerEventLine(t *testing.T) {
	if k, ok := parsePowerEventLine("12:00:00 com.lab126.powerd goingToScreenSaver 0"); !ok || k != powerEventSleep {
		t.Fatalf("expected sleep on goingToScreenSaver, got kind=%v ok=%v", k, ok)
	}
	if k, ok := parsePowerEventLine("12:00:01 com.lab126.powerd readyToSuspend"); !ok || k != powerEventSleep {
		t.Fatalf("expected sleep on readyToSuspend, got kind=%v ok=%v", k, ok)
	}
	if k, ok := parsePowerEventLine("12:05:00 com.lab126.powerd outOfScreenSaver"); !ok || k != powerEventWake {
		t.Fatalf("expected wake on outOfScreenSaver, got kind=%v ok=%v", k, ok)
	}
	if _, ok := parsePowerEventLine("12:03:00 com.lab126.powerd wakeupFromSuspend"); ok {
		t.Fatal("expected wakeupFromSuspend (dark-screen RTC wake) to be ignored")
	}
}

func TestSleepModeSkipsAutoSelfUpdate(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 0, "manual", "KindleSleep", time.Hour)

	app.selfUpdateMu.Lock()
	app.autoUpdateEnabled = true
	app.selfUpdateCache.LastCheckedUnix = time.Now().Add(-2 * time.Hour).Unix()
	app.selfUpdateMu.Unlock()

	if app.needsAutoSelfUpdateCheck(time.Now()) {
		t.Fatal("expected needsAutoSelfUpdateCheck false within 24h interval")
	}

	app.selfUpdateMu.Lock()
	app.selfUpdateCache.LastCheckedUnix = time.Now().Add(-25 * time.Hour).Unix()
	app.selfUpdateMu.Unlock()
	if !app.needsAutoSelfUpdateCheck(time.Now()) {
		t.Fatal("expected needsAutoSelfUpdateCheck true after 24h interval")
	}

	app.setDeviceSleeping(true)
	if !app.isDeviceSleeping() {
		t.Fatal("expected device to be marked sleeping")
	}
	app.touchActivity()
	if app.isDeviceSleeping() {
		t.Fatal("expected touchActivity to clear sleeping state")
	}
}

func TestReconcileDocumentLauncher(t *testing.T) {
	// 1. Missing LegadoBox.sh when 开源阅读.sh exists -> auto-create with LF + Author + document-cover-v2.png
	root1 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root1, "documents"), 0o755)
	_ = os.MkdirAll(filepath.Join(root1, "legado-box", "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(root1, "legado-box", "assets", "document-cover-v2.png"), []byte("png"), 0o644)
	_ = os.WriteFile(filepath.Join(root1, "documents", "开源阅读.sh"), []byte("#!/bin/sh\n"), 0o755)

	if !reconcileDocumentLauncher(root1) {
		t.Fatal("expected reconcileDocumentLauncher to create missing LegadoBox.sh")
	}
	b1, err := os.ReadFile(filepath.Join(root1, "documents", "LegadoBox.sh"))
	if err != nil {
		t.Fatalf("read LegadoBox.sh: %v", err)
	}
	s1 := string(b1)
	if strings.Contains(s1, "\r") || !strings.HasSuffix(s1, "\n") || !strings.Contains(s1, "# Author: LegadoBox") || !strings.Contains(s1, "document-cover-v2.png") {
		t.Fatalf("unexpected generated LegadoBox.sh content: %q", s1)
	}

	// 2. Stray LegadoBox.sh.txt (from Android SAF text/plain) -> cleaned up & LegadoBox.sh created
	root2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root2, "documents"), 0o755)
	_ = os.WriteFile(filepath.Join(root2, "documents", "LegadoBox.sh.txt"), []byte("stray"), 0o644)
	if !reconcileDocumentLauncher(root2) {
		t.Fatal("expected reconcileDocumentLauncher to replace LegadoBox.sh.txt")
	}
	if fileExists(filepath.Join(root2, "documents", "LegadoBox.sh.txt")) {
		t.Fatal("expected LegadoBox.sh.txt to be removed")
	}
	if !fileExists(filepath.Join(root2, "documents", "LegadoBox.sh")) {
		t.Fatal("expected LegadoBox.sh to exist after cleaning .sh.txt")
	}

	// 3. Stale launch-cover.png reference -> updated to document-cover-v2.png
	root3 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root3, "documents"), 0o755)
	_ = os.MkdirAll(filepath.Join(root3, "legado-box", "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(root3, "legado-box", "assets", "document-cover-v2.png"), []byte("png"), 0o644)
	_ = os.WriteFile(filepath.Join(root3, "documents", "LegadoBox.sh"), []byte("#!/bin/sh\n# Icon: /mnt/us/legado-box/assets/launch-cover.png\n"), 0o755)
	if !reconcileDocumentLauncher(root3) {
		t.Fatal("expected stale launch-cover.png LegadoBox.sh to be updated")
	}
	b3, _ := os.ReadFile(filepath.Join(root3, "documents", "LegadoBox.sh"))
	if !strings.Contains(string(b3), "document-cover-v2.png") {
		t.Fatalf("expected updated icon in LegadoBox.sh, got %q", string(b3))
	}

	// 4. KT7 Véra patch present -> must NOT create LegadoBox.sh
	root4 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root4, "documents"), 0o755)
	_ = os.MkdirAll(filepath.Join(root4, "legado-box"), 0o755)
	_ = os.WriteFile(filepath.Join(root4, "legado-box", "LegadoBox.run_legadobox"), []byte("kt7"), 0o644)
	_ = os.WriteFile(filepath.Join(root4, "documents", "开源阅读.sh"), []byte("#!/bin/sh\n"), 0o755)
	if reconcileDocumentLauncher(root4) {
		t.Fatal("expected KT7 device to skip creating LegadoBox.sh")
	}
	if fileExists(filepath.Join(root4, "documents", "LegadoBox.sh")) {
		t.Fatal("expected no LegadoBox.sh on KT7 device")
	}
}

func TestSleepEvictsReceiptCachesAndWorkerCache(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 0, "manual", "KindleSleep", time.Hour)

	var cleaned int32
	origCleanup := cleanupWorkerCacheFn
	cleanupWorkerCacheFn = func() {
		atomic.AddInt32(&cleaned, 1)
	}
	defer func() { cleanupWorkerCacheFn = origCleanup }()

	app.receiptAutoMu.Lock()
	app.receiptStateSig = "sig-1"
	app.receiptPNGData = []byte{1, 2, 3}
	app.receiptPNGSig = fileSig{exists: true, size: 3}
	app.receiptAutoMu.Unlock()

	app.setDeviceSleeping(true)

	if atomic.LoadInt32(&cleaned) != 1 {
		t.Fatalf("expected cleanupWorkerCacheFn called once on sleep, got %d", atomic.LoadInt32(&cleaned))
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		app.receiptAutoMu.Lock()
		empty := app.receiptStateSig == "" && len(app.receiptPNGData) == 0 && !app.receiptPNGSig.exists
		app.receiptAutoMu.Unlock()
		if empty {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected receipt caches to be evicted on sleep")
}

func TestCleanupReceiptRawCache(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 0, "manual", "KindleRaw", time.Hour)

	basePath := receiptBaseCachePath(root)
	tmplPath := receiptTmplCachePath(root)
	if err := os.WriteFile(basePath, []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmplPath, []byte("tmpl"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.receiptAutoMu.Lock()
	app.receiptTmplKey = "tmpl-key"
	app.receiptBaseKey = "base-key"
	app.receiptAutoMu.Unlock()

	app.cleanupReceiptRawCache()

	if fileExists(basePath) || fileExists(tmplPath) {
		t.Fatal("expected .raw cache files to be removed by cleanupReceiptRawCache")
	}
	app.receiptAutoMu.Lock()
	defer app.receiptAutoMu.Unlock()
	if app.receiptTmplKey != "" || app.receiptBaseKey != "" {
		t.Fatalf("expected receipt raw cache keys cleared, got tmpl=%q base=%q", app.receiptTmplKey, app.receiptBaseKey)
	}
}

func TestPeerSummarySkipsHeavyDirectoryScans(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.5.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json"),
		[]byte(`[{"bookUrl":"b1","name":"TestBook","author":"Author"}]`), 0o644)

	app := NewApp(root, 9527, "manual", "KindlePeer", time.Hour)
	peer := app.buildSelfPeerInfo()
	if peer.LegadoVersion != "0.5.0" || peer.ShelfCount != 1 || peer.RecentBookName != "TestBook" {
		t.Fatalf("unexpected peer summary fields: %+v", peer)
	}
	disc := app.buildDiscoveryResponse("nonce-1")
	if disc.LegadoVersion != "0.5.0" || disc.ShelfCount != 1 || disc.RecentBookName != "TestBook" || disc.Nonce != "nonce-1" {
		t.Fatalf("unexpected discovery response fields: %+v", disc)
	}

	app.statusCacheMu.Lock()
	docsAt := app.statusCache.docsAt
	backupsAt := app.statusCache.backupsAt
	wpAt := app.statusCache.wpAt
	fontsAt := app.statusCache.fontsAt
	app.statusCacheMu.Unlock()
	if !docsAt.IsZero() || !backupsAt.IsZero() || !wpAt.IsZero() || !fontsAt.IsZero() {
		t.Fatalf("expected peer/discovery summary to skip heavy dir scans, got docs=%v backups=%v wp=%v fonts=%v",
			docsAt, backupsAt, wpAt, fontsAt)
	}
}

func TestManualReceiptEnableRefreshesWatchSig(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "wallpapers"), 0o755)
	app := NewApp(root, 0, "manual", "KindleSig", time.Hour)
	defer app.triggerShutdown()

	body, _ := json.Marshal(map[string]any{
		"enabled": true,
		"style":   receiptStyleReadingCalendar,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/wallpapers/receipt-auto", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	app.handleWallpaperReceiptAuto(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	wantSig := app.receiptInputWatchSig(time.Now())
	app.receiptAutoMu.Lock()
	gotSig := app.receiptWatchSig
	app.receiptAutoMu.Unlock()
	if gotSig == "" || gotSig != wantSig {
		t.Fatalf("expected receiptWatchSig refreshed after writeWallpaperSettings: got %q, want %q", gotSig, wantSig)
	}
}

func TestWatchIdleShutsDownWhileSleepingWithLegadoRunning(t *testing.T) {
	root := t.TempDir()
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	defer func() { isLegadoRunningFn = origRunning }()

	app := NewApp(root, 0, "manual", "KindleIdle", 80*time.Millisecond)
	_, _ = app.updateBoxConfig(func(c *BoxConfig) error {
		c.AutoStartWithLegado = true
		return nil
	})
	app.launchedByLegado = true
	go app.watchIdle()
	defer app.triggerShutdown()

	// Awake with Legado running: should remain alive past idleTimeout.
	time.Sleep(150 * time.Millisecond)
	select {
	case <-app.shutdownCh:
		t.Fatal("expected watchIdle to keep alive while awake and Legado running")
	default:
	}

	// Sleeping with Legado still open: should shut down cleanly after idleTimeout.
	app.setDeviceSleeping(true)
	select {
	case <-app.shutdownCh:
	case <-time.After(1 * time.Second):
		t.Fatal("expected watchIdle to shut down after idleTimeout while sleeping")
	}
}

func TestManualReceiptUpdateFastPath(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "wallpapers"), 0o755)

	origSupported := screensaverSupportedFn
	origIsMounted := screensaverIsMountedFn
	origWorkRoot := screensaverWorkRoot
	origTargetDir := screensaverTargetDir
	defer func() {
		screensaverSupportedFn = origSupported
		screensaverIsMountedFn = origIsMounted
		screensaverWorkRoot = origWorkRoot
		screensaverTargetDir = origTargetDir
	}()

	var syncCalls int32
	screensaverWorkRoot = filepath.Join(root, "work-ss")
	screensaverTargetDir = filepath.Join(root, "target-ss")
	screensaverSupportedFn = func() bool { return true }
	screensaverIsMountedFn = func(string) bool {
		atomic.AddInt32(&syncCalls, 1)
		return false
	}

	app := NewApp(root, 0, "manual", "KindleFast", time.Hour)
	defer app.triggerShutdown()

	warmAt := time.Now()
	app.statusCacheMu.Lock()
	app.statusCache.docsAt = warmAt
	app.statusCache.backupsAt = warmAt
	app.statusCache.fontsAt = warmAt
	app.statusCache.wpAt = warmAt
	app.statusCacheMu.Unlock()

	body, _ := json.Marshal(map[string]any{
		"enabled": true,
		"style":   receiptStyleReadingCalendar,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/wallpapers/receipt-auto?inlinePreview=1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	app.handleWallpaperReceiptAuto(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		OK             bool   `json:"ok"`
		PreviewDataURL string `json:"previewDataUrl"`
		Status         struct {
			Mode string `json:"mode"`
		} `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK || resp.Status.Mode != "daemon" {
		t.Fatalf("unexpected status response: %+v", resp)
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(resp.PreviewDataURL, prefix) {
		t.Fatalf("expected inline PNG data URL, got %q", resp.PreviewDataURL)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(resp.PreviewDataURL, prefix))
	if err != nil {
		t.Fatalf("decode base64 preview: %v", err)
	}
	diskBytes, err := os.ReadFile(receiptWallpaperPath(root))
	if err != nil {
		t.Fatalf("read disk receipt wallpaper: %v", err)
	}
	if !bytes.Equal(decoded, diskBytes) {
		t.Fatalf("inline preview bytes (%d) != disk receipt bytes (%d)", len(decoded), len(diskBytes))
	}

	app.statusCacheMu.Lock()
	docsAt := app.statusCache.docsAt
	backupsAt := app.statusCache.backupsAt
	fontsAt := app.statusCache.fontsAt
	wpAt := app.statusCache.wpAt
	app.statusCacheMu.Unlock()
	if docsAt.IsZero() || backupsAt.IsZero() || fontsAt.IsZero() {
		t.Fatalf("expected non-wallpaper status cache preserved, got docs=%v backups=%v fonts=%v", docsAt, backupsAt, fontsAt)
	}
	if !wpAt.IsZero() {
		t.Fatalf("expected wallpaper status cache invalidated, got wpAt=%v", wpAt)
	}

	// Synchronous handler return must not block on screensaver mount sync; debounced timer runs once after 400ms.
	if got := atomic.LoadInt32(&syncCalls); got != 0 {
		t.Fatalf("expected 0 synchronous screensaver sync calls on manual return, got %d", got)
	}
	time.Sleep(550 * time.Millisecond)
	if got := atomic.LoadInt32(&syncCalls); got != 1 {
		t.Fatalf("expected exactly 1 debounced screensaver sync call, got %d", got)
	}
}
