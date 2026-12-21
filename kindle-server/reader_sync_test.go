package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func seedReaderSyncTestBook(t *testing.T, root string) {
	t.Helper()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", "h_epub1")
	fontsDir := filepath.Join(root, "fonts")
	for _, d := range []string{stateDir, progressDir, bookDir, fontsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	shelfJSON := `[
		{"id":"b_epub","name":"测试流式书","author":"作者甲","source":"local-book","bookUrl":"local://h_epub1","lastOpened":1700000100},
		{"id":"b_online","name":"网文书","author":"作者乙","source":"s1","bookUrl":"https://example.com/1","lastOpened":1700000050},
		{"id":"b_pdf","name":"固定PDF","author":"作者丙","source":"local-book","bookUrl":"local://h_pdf1","lastOpened":1700000010}
	]`
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build minimal valid epub zip
	var epubBuf bytes.Buffer
	zw := zip.NewWriter(&epubBuf)
	w, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = w.Write([]byte(`<html><body><p>第一章测试正文内容，用于定位。</p></body></html>`))
	w2, _ := zw.Create("OEBPS/ch2.xhtml")
	_, _ = w2.Write([]byte(`<html><body><p>第二章测试正文内容。</p></body></html>`))
	_ = zw.Close()
	if err := os.WriteFile(filepath.Join(bookDir, "book.epub"), epubBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	epubMeta := `{"chapters":[{"title":"第一章","path":"OEBPS/ch1.xhtml","length":100},{"title":"第二章","path":"OEBPS/ch2.xhtml","length":120}]}`
	if err := os.WriteFile(filepath.Join(bookDir, "epub.json"), []byte(epubMeta), 0o644); err != nil {
		t.Fatal(err)
	}

	// PDF book directory
	pdfDir := filepath.Join(root, "kindle-legado", "data", "books", "h_pdf1")
	_ = os.MkdirAll(pdfDir, 0o755)
	_ = os.WriteFile(filepath.Join(pdfDir, "book.pdf"), []byte("%PDF-1.4"), 0o644)
	_ = os.WriteFile(filepath.Join(pdfDir, "index.json"), []byte(`{"pageCount":10}`), 0o644)

	// Existing progress with Kindle-specific px/document fields
	prog := `{"version":1,"source":"local-book","chapter":"local://h_epub1/0","offset":12,"context":"第一章测试正文","document":"abcd1234abcd1234","px":38,"updatedAt":1700000100}`
	if err := os.WriteFile(filepath.Join(progressDir, "b_epub.json"), []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}

	// Existing Kindle annotation
	anns := `[{"id":"k_orig_1","kind":"highlight","chapter":"local://h_epub1/0","quote":"第一章测试正文","start":0,"end":7,"updatedAt":1700000090}]`
	if err := os.WriteFile(filepath.Join(progressDir, "b_epub.json.annotations.json"), []byte(anns), 0o644); err != nil {
		t.Fatal(err)
	}

	// Font file
	if err := os.WriteFile(filepath.Join(fontsDir, "TestFont.ttf"), []byte("dummy-ttf"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReaderBundleAndFile(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)

	oldRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = oldRunning }()

	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	h := app.routes()

	// 1. Valid EPUB bundle
	req := httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id=b_epub", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bundle status=%d body=%s", rec.Code, rec.Body.String())
	}
	var bundle struct {
		OK          bool                   `json:"ok"`
		Format      string                 `json:"format"`
		FileEtag    string                 `json:"fileEtag"`
		Chapters    []ReaderChapterMeta    `json:"chapters"`
		Progress    ReaderProgressState    `json:"progress"`
		Annotations []ReaderAnnotationItem `json:"annotations"`
		Fonts       []FileEntry            `json:"fonts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	if !bundle.OK || bundle.Format != "epub" || len(bundle.Chapters) != 2 {
		t.Fatalf("unexpected bundle: %+v", bundle)
	}
	if bundle.Progress.ChapterIndex != 0 || bundle.Progress.Offset != 12 || len(bundle.Annotations) != 1 {
		t.Fatalf("unexpected progress/annotations: %+v", bundle)
	}
	if len(bundle.Fonts) != 1 || bundle.Fonts[0].Name != "TestFont.ttf" {
		t.Fatalf("unexpected fonts: %+v", bundle.Fonts)
	}

	// 2. Online and PDF books rejected with 422
	for _, badID := range []string{"b_online", "b_pdf"} {
		r2 := httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id="+badID, nil)
		w2 := httptest.NewRecorder()
		h.ServeHTTP(w2, r2)
		if w2.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 for %s, got %d", badID, w2.Code)
		}
	}

	// 3. File download + 304 Not Modified
	rFile := httptest.NewRequest(http.MethodGet, "/api/reader/file?id=b_epub", nil)
	wFile := httptest.NewRecorder()
	h.ServeHTTP(wFile, rFile)
	if wFile.Code != http.StatusOK || wFile.Header().Get("ETag") != bundle.FileEtag {
		t.Fatalf("file download code=%d etag=%s want=%s", wFile.Code, wFile.Header().Get("ETag"), bundle.FileEtag)
	}
	r304 := httptest.NewRequest(http.MethodGet, "/api/reader/file?id=b_epub", nil)
	r304.Header.Set("If-None-Match", bundle.FileEtag)
	w304 := httptest.NewRecorder()
	h.ServeHTTP(w304, r304)
	if w304.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", w304.Code)
	}
}

func TestReaderSyncProgressAnnotationsAndIdempotentReadingTime(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)

	running := false
	oldRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = oldRunning }()

	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	h := app.routes()

	today := time.Now().Format("20060102")

	// 1. Live sync succeeds with 200 OK and legadoRunning=true while kindle-legado is running;
	// kindle-shelf.json must NOT be rewritten while running.
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	shelfBefore, err := os.ReadFile(shelfPath)
	if err != nil {
		t.Fatal(err)
	}
	running = true
	body := `{"bookId":"b_epub","clientId":"phone1","clientName":"小米 14","applyProgress":true,"progress":{"chapterIndex":1,"offset":45,"context":"第二章测试","updatedAt":1700000200}}`
	rLive := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(body))
	wLive := httptest.NewRecorder()
	h.ServeHTTP(wLive, rLive)
	if wLive.Code != http.StatusOK {
		t.Fatalf("expected 200 while running, got %d body=%s", wLive.Code, wLive.Body.String())
	}
	var liveRes struct {
		OK            bool `json:"ok"`
		LegadoRunning bool `json:"legadoRunning"`
	}
	if err := json.Unmarshal(wLive.Body.Bytes(), &liveRes); err != nil || !liveRes.OK || !liveRes.LegadoRunning {
		t.Fatalf("unexpected live sync response: err=%v body=%s", err, wLive.Body.String())
	}
	if shelfAfterRun, err := os.ReadFile(shelfPath); err != nil || string(shelfAfterRun) != string(shelfBefore) {
		t.Fatalf("expected kindle-shelf.json untouched while running")
	}
	running = false

	// Seed a native + legacy duplicate annotation to verify dedupe & native schema sanitization.
	dupAnns := `{"version":1,"items":[
		{"chapter":"local://h_epub1/0","document":"abcd1234abcd1234","start":0,"end":7,"quote":"第一章测试正文","note":"","before":"前文","after":"后文","uniqueQuote":true,"syncNonce":"0123456789abcdef0123456789abcdef"},
		{"id":"k_orig_1","kind":"highlight","chapter":"local://h_epub1/0","quote":"第一章测试正文","start":0,"end":7,"updatedAt":1700000090}
	]}`
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json"), []byte(dupAnns), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Sync progress + new note + reading time when stopped
	syncPayload := `{
		"bookId":"b_epub",
		"clientId":"phone1",
		"clientName":"小米 14",
		"applyProgress":true,
		"progress":{"chapterIndex":1,"offset":45,"context":"第二章测试","updatedAt":1700000200},
		"annotations":[
			{"id":"m_note_1","kind":"note","chapter":"local://h_epub1/1","quote":"第二章测试正文","note":"手机想法","start":0,"end":7,"updatedAt":1700000200}
		],
		"readingTime":{"` + today + `":180}
	}`
	rSync := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(syncPayload))
	wSync := httptest.NewRecorder()
	h.ServeHTTP(wSync, rSync)
	if wSync.Code != http.StatusOK {
		t.Fatalf("sync failed status=%d body=%s", wSync.Code, wSync.Body.String())
	}

	// kindle-shelf.json lastOpened should update when kindle-legado is stopped.
	if shelfAfterStop, err := os.ReadFile(shelfPath); err != nil || string(shelfAfterStop) == string(shelfBefore) {
		t.Fatalf("expected kindle-shelf.json updated when stopped")
	}

	// Verify native kindle-legado progress fields: px preserved, document reset for safe relocation.
	pb, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json"))
	if err != nil {
		t.Fatal(err)
	}
	var progMap map[string]any
	if err := json.Unmarshal(pb, &progMap); err != nil {
		t.Fatal(err)
	}
	if progMap["px"] != float64(38) || progMap["document"] != "0000000000000000" || progMap["chapter"] != "local://h_epub1/1" {
		t.Fatalf("progress fields unexpected: %+v", progMap)
	}
	if progMap["toc"] != "local://h_epub1" || progMap["version"] != float64(1) || progMap["source"] != "local-book" {
		t.Fatalf("progress schema missing required fields: %+v", progMap)
	}
	if _, hasUpd := progMap["updatedAt"]; hasUpd {
		t.Fatalf("unexpected non-native updatedAt in progress json: %+v", progMap)
	}
	if progMap["offset"] != float64(0) || progMap["context"] != "第二章测试正文内容。" {
		t.Fatalf("expected snapped offset=0 and verbatim context, got offset=%v context=%q", progMap["offset"], progMap["context"])
	}

	// Verify annotations file uses strictly native schema and deduplicated the Kindle entry.
	annBytes, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var annDoc struct {
		Version int              `json:"version"`
		Items   []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(annBytes, &annDoc); err != nil {
		t.Fatal(err)
	}
	if annDoc.Version != 1 || len(annDoc.Items) != 2 {
		t.Fatalf("expected version=1 and 2 deduped native annotations, got %+v", annDoc)
	}
	for _, it := range annDoc.Items {
		for _, forbidden := range []string{"id", "kind", "type", "text", "comment", "offset", "updatedAt", "deleted"} {
			if _, exists := it[forbidden]; exists {
				t.Fatalf("forbidden non-native field %q present in annotation: %+v", forbidden, it)
			}
		}
		if _, ok := it["syncNonce"].(string); !ok {
			t.Fatalf("missing syncNonce in annotation: %+v", it)
		}
	}
	if annDoc.Items[0]["before"] != "前文" || annDoc.Items[0]["document"] != "abcd1234abcd1234" {
		t.Fatalf("expected richer native annotation preserved on dedupe, got %+v", annDoc.Items[0])
	}

	// Verify reading time reflected in stats
	stats := ReadLegadoReadingStats(root, time.Now())
	if stats.TodaySec != 180 || stats.TotalSec != 180 {
		t.Fatalf("expected 180s reading time, got today=%d total=%d", stats.TodaySec, stats.TotalSec)
	}

	// 3. Re-sync same reported seconds (idempotent) + delete phone annotation by original id via syncNonce
	syncAgain := `{
		"bookId":"b_epub",
		"clientId":"phone1",
		"applyProgress":false,
		"annotations":[
			{"id":"m_note_1","deleted":true}
		],
		"readingTime":{"` + today + `":180}
	}`
	rSync2 := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(syncAgain))
	wSync2 := httptest.NewRecorder()
	h.ServeHTTP(wSync2, rSync2)
	if wSync2.Code != http.StatusOK {
		t.Fatalf("resync failed: %d %s", wSync2.Code, wSync2.Body.String())
	}
	var sync2Resp struct {
		BookTotalReadingSec int64 `json:"bookTotalReadingSec"`
	}
	if err := json.Unmarshal(wSync2.Body.Bytes(), &sync2Resp); err != nil {
		t.Fatalf("decode resync resp: %v", err)
	}
	if sync2Resp.BookTotalReadingSec != 180 {
		t.Fatalf("expected bookTotalReadingSec=180, got %d body=%s", sync2Resp.BookTotalReadingSec, wSync2.Body.String())
	}
	stats2 := ReadLegadoReadingStats(root, time.Now())
	if stats2.TodaySec != 180 || stats2.TotalSec != 180 {
		t.Fatalf("reading time not idempotent: today=%d total=%d", stats2.TodaySec, stats2.TotalSec)
	}
	anns2 := readReaderAnnotations(root, "b_epub")
	if len(anns2) != 1 || anns2[0].Quote != "第一章测试正文" {
		t.Fatalf("expected only original highlight remaining, got %+v", anns2)
	}
}

func TestReaderSyncReadingStatsWebDavAndReadablePhoneDevice(t *testing.T) {
	// Case A: Local Box WebDAV + readable phone device in readingDevices without double-counting.
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "webdav.json"),
		[]byte(`{"url":"http://127.0.0.1:9527/webdav","username":"legadobox","password":"legadobox","autoSync":true,"allowHttp":true,"androidProgress":{"directory":"legado"}}`), 0o644)

	oldRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	defer func() { isLegadoRunningFn = oldRunning }()

	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	kindleDevKey := "087498fff2c242ac890c66c79cbe63b1"
	origStats := `{"` + kindleDevKey + `":{"total":500,"days":{"20261219":500},"years":{"2026":500},"books":{"b_epub":{"title":"测试流式书","seconds":500,"days":{"20261219":500}}}}}`
	if err := app.writeWebDavLocalFile("kindle-legado/legado/reading_stats_v1.json", []byte(origStats), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	// Seed legacy duplicate/non-native annotation and omit annotations in sync request to verify auto-healing.
	legacyDup := `{"version":1,"items":[
		{"chapter":"local://h_epub1/0","document":"abcd1234abcd1234","start":0,"end":7,"quote":"第一章测试正文","note":"","before":"前文","after":"后文","uniqueQuote":true,"syncNonce":"0123456789abcdef0123456789abcdef"},
		{"id":"k_orig_1","kind":"highlight","chapter":"local://h_epub1/0","quote":"第一章测试正文","start":0,"end":7,"updatedAt":1700000090}
	]}`
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json"), []byte(legacyDup), 0o644); err != nil {
		t.Fatal(err)
	}

	h := app.routes()
	today := time.Now().Format("20060102")
	payload := `{"bookId":"b_epub","clientId":"phone1","applyProgress":true,"progress":{"chapterIndex":1,"offset":0,"context":"第二章测试正文内容。","updatedAt":1700000200},"readingTime":{"` + today + `":240}}`
	req := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(payload))
	req.Header.Set("X-LegadoBox-Client-Name", "%E5%B0%8F%E7%B1%B3%2014")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("local webdav sync failed: %d %s", rec.Code, rec.Body.String())
	}

	// Verify local reading_stats_v1.json kept Kindle entry and added 32-hex phone entry.
	rawStats, _, ok, err := app.readWebDavLocalFile("kindle-legado/legado/reading_stats_v1.json")
	if err != nil || !ok {
		t.Fatalf("reading_stats_v1.json missing: ok=%v err=%v", ok, err)
	}
	var statsMap map[string]json.RawMessage
	if err := json.Unmarshal(rawStats, &statsMap); err != nil {
		t.Fatal(err)
	}
	if _, hasKindle := statsMap[kindleDevKey]; !hasKindle {
		t.Fatalf("Kindle entry lost from reading_stats_v1.json: %s", rawStats)
	}
	phoneDevID := phoneReadingStatsDeviceID("phone1")
	if !isLowerHexLen(phoneDevID, 32) {
		t.Fatalf("invalid phone device id: %q", phoneDevID)
	}
	var phoneEntry legadoWebDavReadingDevice
	if err := json.Unmarshal(statsMap[phoneDevID], &phoneEntry); err != nil {
		t.Fatalf("missing/invalid phone entry: %v raw=%s", err, rawStats)
	}
	if phoneEntry.Total != 240 || phoneEntry.Days[today] != 240 || phoneEntry.Books["b_epub"].Seconds != 240 {
		t.Fatalf("unexpected phone reading_stats entry: %+v", phoneEntry)
	}

	// Verify standard bookProgress/<name>_<author>.json mirrored.
	bpRaw, _, bpOK, err := app.readWebDavLocalFile("legado/bookProgress/测试流式书_作者甲.json")
	if err != nil || !bpOK {
		t.Fatalf("expected bookProgress mirror, ok=%v err=%v", bpOK, err)
	}
	var bpMap map[string]any
	if err := json.Unmarshal(bpRaw, &bpMap); err != nil || bpMap["durChapterIndex"] != float64(1) || bpMap["durChapterTitle"] != "第二章" {
		t.Fatalf("unexpected bookProgress mirror: %s err=%v", bpRaw, err)
	}

	// Verify legacy annotations were automatically deduped & sanitized even though request omitted annotations.
	healedBytes, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var healedDoc struct {
		Version int              `json:"version"`
		Items   []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(healedBytes, &healedDoc); err != nil || healedDoc.Version != 1 || len(healedDoc.Items) != 1 {
		t.Fatalf("expected auto-healed 1 native annotation, got err=%v doc=%s", err, healedBytes)
	}
	for _, forbidden := range []string{"id", "kind", "type", "text", "comment", "offset", "updatedAt", "deleted"} {
		if _, exists := healedDoc.Items[0][forbidden]; exists {
			t.Fatalf("expected %q stripped from auto-healed annotation: %s", forbidden, healedBytes)
		}
	}

	// Verify getMergedReadingStats shows readable phone name and does not double-count.
	mergedStats, summaries, _ := app.getMergedReadingStats(time.Now())
	if mergedStats.TodaySec != 240 || mergedStats.TotalSec != 240 {
		t.Fatalf("expected no double count (240s), got today=%d total=%d", mergedStats.TodaySec, mergedStats.TotalSec)
	}
	foundPhone := false
	for _, s := range summaries {
		if s.DeviceID == "phone:phone1" {
			foundPhone = true
			if s.DeviceName != "小米 14" || s.ModelCode != "" || s.TotalSec != 240 || s.TodaySec != 240 {
				t.Fatalf("unexpected readable phone summary: %+v", s)
			}
		}
	}
	if !foundPhone {
		t.Fatalf("missing phone:phone1 in readingDevices: %+v", summaries)
	}

	// Verify GET /api/reader/bundle refreshes legacy phone name/subtitle and heals legacy annotations.
	rLedger := loadReadingLedger(root)
	rLedger.Devices["phone:phone1"].DeviceName = "23127PN0CC（手机）"
	rLedger.Devices["phone:phone1"].ModelCode = "手机阅读"
	if err := saveReadingLedger(root, rLedger); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json"), []byte(legacyDup), 0o644); err != nil {
		t.Fatal(err)
	}
	bundleReq := httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id=b_epub", nil)
	bundleReq.Header.Set("X-LegadoBox-Client-Key", "phone1")
	bundleReq.Header.Set("X-LegadoBox-Client-Name", "Xiaomi%2014")
	bundleRec := httptest.NewRecorder()
	h.ServeHTTP(bundleRec, bundleReq)
	if bundleRec.Code != http.StatusOK {
		t.Fatalf("bundle refresh failed: %d %s", bundleRec.Code, bundleRec.Body.String())
	}
	_, refreshedSummaries, _ := app.getMergedReadingStats(time.Now())
	refreshedPhone := false
	for _, s := range refreshedSummaries {
		if s.DeviceID == "phone:phone1" {
			refreshedPhone = true
			if s.DeviceName != "Xiaomi 14" || s.ModelCode != "" {
				t.Fatalf("expected bundle to refresh phone name to Xiaomi 14, got %+v", s)
			}
		}
	}
	if !refreshedPhone {
		t.Fatalf("missing phone:phone1 after bundle refresh: %+v", refreshedSummaries)
	}
	bundleHealedBytes, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var bundleHealedDoc struct {
		Version int              `json:"version"`
		Items   []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(bundleHealedBytes, &bundleHealedDoc); err != nil || bundleHealedDoc.Version != 1 || len(bundleHealedDoc.Items) != 1 {
		t.Fatalf("expected bundle to auto-heal 1 native annotation, got err=%v doc=%s", err, bundleHealedBytes)
	}
	for _, forbidden := range []string{"id", "kind", "type", "text", "comment", "offset", "updatedAt", "deleted"} {
		if _, exists := bundleHealedDoc.Items[0][forbidden]; exists {
			t.Fatalf("expected %q stripped after bundle heal: %s", forbidden, bundleHealedBytes)
		}
	}

	// Case B: External WebDAV GET/PUT merge with If-Match while preserving Kindle bucket.
	var gotIfMatch string
	var putBody []byte
	var mkcolCount int
	var extServerData = []byte(origStats)
	extSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "MKCOL":
			mkcolCount++
			w.WriteHeader(http.StatusMethodNotAllowed)
		case http.MethodGet:
			if strings.HasSuffix(r.URL.Path, "/kindle-legado/legado/reading_stats_v1.json") {
				w.Header().Set("ETag", `"etag-1"`)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(extServerData)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			gotIfMatch = r.Header.Get("If-Match")
			buf := new(bytes.Buffer)
			_, _ = buf.ReadFrom(r.Body)
			putBody = buf.Bytes()
			extServerData = putBody
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer extSrv.Close()

	rootExt := t.TempDir()
	seedReaderSyncTestBook(t, rootExt)
	_ = os.MkdirAll(filepath.Join(rootExt, "kindle-legado", "inbox"), 0o755)
	_ = os.WriteFile(filepath.Join(rootExt, "kindle-legado", "inbox", "webdav.json"),
		[]byte(`{"url":"`+extSrv.URL+`","username":"u","password":"p","autoSync":true,"allowHttp":true}`), 0o644)

	appExt := newTestAppNoPin(rootExt, 9527, "daemon", "TestKindle", 0)
	hExt := appExt.routes()
	reqExt := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(`{"bookId":"b_epub","clientId":"phone2","clientName":"Pixel","applyProgress":false,"readingTime":{"`+today+`":300}}`))
	recExt := httptest.NewRecorder()
	hExt.ServeHTTP(recExt, reqExt)
	if recExt.Code != http.StatusOK {
		t.Fatalf("external webdav sync failed: %d %s", recExt.Code, recExt.Body.String())
	}
	if gotIfMatch != `"etag-1"` || len(putBody) == 0 {
		t.Fatalf("expected PUT with If-Match=\"etag-1\", got ifMatch=%q len=%d mkcol=%d", gotIfMatch, len(putBody), mkcolCount)
	}
	var extMap map[string]json.RawMessage
	if err := json.Unmarshal(putBody, &extMap); err != nil {
		t.Fatal(err)
	}
	if _, hasK := extMap[kindleDevKey]; !hasK {
		t.Fatalf("Kindle bucket lost on external WebDAV PUT: %s", putBody)
	}
	phone2ID := phoneReadingStatsDeviceID("phone2")
	var p2 legadoWebDavReadingDevice
	if err := json.Unmarshal(extMap[phone2ID], &p2); err != nil || p2.Total != 300 || p2.Days[today] != 300 {
		t.Fatalf("unexpected phone2 bucket on external WebDAV: %v %+v raw=%s", err, p2, putBody)
	}
}

func TestReaderSyncProgressCanonicalizationAndSnapping(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	epubDir := filepath.Join(root, "kindle-legado", "data", "books", "h_multi")
	txtDir := filepath.Join(root, "kindle-legado", "data", "books", "h_txt")
	for _, d := range []string{stateDir, progressDir, epubDir, txtDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	shelfJSON := `[
		{"id":"b_multi","name":"多段EPUB","author":"甲","source":"local-book","bookUrl":"local://h_multi","tocUrl":"local://h_multi","lastOpened":0},
		{"id":"b_txt","name":"中文TXT","author":"乙","source":"local-book","bookUrl":"local://h_txt","tocUrl":"local://h_txt","lastOpened":100}
	]`
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build multi-paragraph EPUB with ruby/aside noise.
	ch0 := `<html><body><p>序言内容。</p></body></html>`
	para1 := "第一段末尾。"
	para2 := "第二段开头的正文内容在这里继续展开。"
	ch1 := `<html><body><p>` + para1 + `<rt>注音</rt></p><aside>脚注内容</aside><p>` + para2 + `</p></body></html>`
	var epubBuf bytes.Buffer
	zw := zip.NewWriter(&epubBuf)
	w0, _ := zw.Create("OEBPS/ch0.xhtml")
	_, _ = w0.Write([]byte(ch0))
	w1, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = w1.Write([]byte(ch1))
	_ = zw.Close()
	if err := os.WriteFile(filepath.Join(epubDir, "book.epub"), epubBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	epubMeta := `{"chapters":[{"title":"序","path":"OEBPS/ch0.xhtml","length":100},{"title":"第一章","path":"OEBPS/ch1.xhtml","length":200}]}`
	if err := os.WriteFile(filepath.Join(epubDir, "epub.json"), []byte(epubMeta), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build UTF-8 multi-chapter TXT.
	txtCh0 := "第一章引子内容。\n"
	txtCh1 := "第二章第一段很长用于测试。\n第二章目标段落从这里开始阅读。\n"
	txtAll := txtCh0 + txtCh1
	if err := os.WriteFile(filepath.Join(txtDir, "original.txt"), []byte(txtAll), 0o644); err != nil {
		t.Fatal(err)
	}
	ch1Start := len(txtCh0)
	txtMeta := `{"chapters":[{"title":"第一章","start":0,"end":` + strings.TrimSpace(string(mustMarshal(t, ch1Start))) + `},{"title":"第二章","start":` + strings.TrimSpace(string(mustMarshal(t, ch1Start))) + `}]}`
	if err := os.WriteFile(filepath.Join(txtDir, "index.json"), []byte(txtMeta), 0o644); err != nil {
		t.Fatal(err)
	}
	// Seed stale progress with fixedPage + old document hash on TXT book.
	if err := os.WriteFile(filepath.Join(progressDir, "b_txt.json"), []byte(`{"version":1,"source":"local-book","toc":"local://h_txt","chapter":"local://h_txt/1","document":"deadbeef12345678","fixedPage":3,"offset":1,"px":40,"context":"旧内容"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	oldRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = oldRunning }()

	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	h := app.routes()

	// 1. Bundle for unopened book returns canonical local:// chapter prefix.
	rBundle := httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id=b_multi", nil)
	wBundle := httptest.NewRecorder()
	h.ServeHTTP(wBundle, rBundle)
	if wBundle.Code != http.StatusOK {
		t.Fatalf("bundle status=%d body=%s", wBundle.Code, wBundle.Body.String())
	}
	var bResp struct {
		Progress ReaderProgressState `json:"progress"`
	}
	if err := json.Unmarshal(wBundle.Body.Bytes(), &bResp); err != nil {
		t.Fatal(err)
	}
	if bResp.Progress.Chapter != "local://h_multi/0" {
		t.Fatalf("expected canonical empty-progress chapter local://h_multi/0, got %q", bResp.Progress.Chapter)
	}

	// 2. Unopened book sync with bare chapter="1", cross-paragraph context, and bare-index annotation.
	payload1 := `{
		"bookId":"b_multi",
		"clientId":"phone1",
		"applyProgress":true,
		"progress":{"chapter":"1","chapterIndex":1,"offset":8,"context":"第一段末尾。 第二段开头的正文内容"},
		"annotations":[
			{"id":"m_bare_1","kind":"highlight","chapter":"1","quote":"第二段开头","start":0,"end":5}
		]
	}`
	r1 := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(payload1))
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, r1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("sync multi failed: %d %s", rec1.Code, rec1.Body.String())
	}
	pb1, err := os.ReadFile(filepath.Join(progressDir, "b_multi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m1 map[string]any
	if err := json.Unmarshal(pb1, &m1); err != nil {
		t.Fatal(err)
	}
	if m1["version"] != float64(1) || m1["source"] != "local-book" || m1["toc"] != "local://h_multi" ||
		m1["chapter"] != "local://h_multi/1" || m1["document"] != "0000000000000000" || m1["px"] != float64(42) {
		t.Fatalf("unexpected unopened progress schema: %+v", m1)
	}
	ctx1, _ := m1["context"].(string)
	if !strings.Contains(para2, ctx1) || strings.Contains(ctx1, " ") {
		t.Fatalf("expected single-paragraph verbatim context from para2, got %q", ctx1)
	}
	wantOff1 := int64(len(para1) + 1)
	if m1["offset"] != float64(wantOff1) {
		t.Fatalf("expected UTF-8 byte offset %d, got %v (ctx=%q)", wantOff1, m1["offset"], ctx1)
	}
	anns1 := readReaderAnnotations(root, "b_multi")
	if len(anns1) != 1 || anns1[0].Chapter != "local://h_multi/1" {
		t.Fatalf("expected canonicalized annotation chapter, got %+v", anns1)
	}

	// 3. Same-chapter TXT sync resets stale document hash, removes fixedPage/updatedAt, computes exact UTF-8 byte offset.
	payload2 := `{
		"bookId":"b_txt",
		"clientId":"phone1",
		"applyProgress":true,
		"progress":{"chapter":"local://h_txt/1","chapterIndex":1,"offset":10,"context":"第二章目标段落从这里"}
	}`
	r2 := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(payload2))
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if w2.Code != http.StatusOK {
		t.Fatalf("sync txt failed: %d %s", w2.Code, w2.Body.String())
	}
	pb2, err := os.ReadFile(filepath.Join(progressDir, "b_txt.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m2 map[string]any
	if err := json.Unmarshal(pb2, &m2); err != nil {
		t.Fatal(err)
	}
	if m2["document"] != "0000000000000000" || m2["px"] != float64(40) {
		t.Fatalf("expected reset document and preserved px=40, got %+v", m2)
	}
	if _, hasFixed := m2["fixedPage"]; hasFixed {
		t.Fatalf("expected fixedPage removed, got %+v", m2)
	}
	if _, hasUpd := m2["updatedAt"]; hasUpd {
		t.Fatalf("expected updatedAt removed, got %+v", m2)
	}
	wantTxtOff := int64(len("第二章第一段很长用于测试。")) + 1
	if m2["offset"] != float64(wantTxtOff) {
		t.Fatalf("expected TXT UTF-8 byte offset %d, got %v (ctx=%q)", wantTxtOff, m2["offset"], m2["context"])
	}
	if m2["context"] != "第二章目标段落从这里开始阅读。" {
		t.Fatalf("unexpected TXT context: %q", m2["context"])
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReaderInvalidAnnotationsPreserved(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	handler := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0).routes()
	path := filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json.annotations.json")
	for _, broken := range []string{`[{"quote":"broken"`, `[{}]garbage`, `{"items":[null]}`, `{"items":"broken"}`, ``} {
		if err := os.WriteFile(path, []byte(broken), 0600); err != nil {
			t.Fatal(err)
		}
		for _, req := range []*http.Request{
			httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id=b_epub", nil),
			httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(`{"bookId":"b_epub","annotations":[{"id":"m_1","quote":"test"}]}`)),
		} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != 500 {
				t.Fatalf("unexpected %d for %q", rec.Code, broken)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != broken {
				t.Fatalf("changed invalid annotations: %q %v", b, err)
			}
		}
	}
}

func TestReaderRecoverInterruptedTimeCommit(t *testing.T) {
	for _, stage := range []string{"before peers", "after peers", "after ledger"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			seedReaderSyncTestBook(t, root)
			app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
			book := ShelfBook{ID: "b_epub", Name: "测试流式书", BookURL: "local://h_epub1"}
			day := time.Now().Format("20060102")
			peers := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1")
			ledger := filepath.Join(root, "legado-box", "reader-peer-ledger.json")
			read := func(path string) []byte {
				t.Helper()
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			write := func(path string, data []byte) {
				t.Helper()
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			send := func(n int64) {
				t.Helper()
				_, _, err := app.applyReaderReadingTimeSync(context.Background(), "phone", "Phone", book, map[string]int64{day: n}, false)
				if err != nil {
					t.Fatal(err)
				}
			}
			send(60)
			beforePeers, beforeLedger := read(peers), read(ledger)
			send(90)
			marker, err := json.Marshal(readerTimeCommit{Client: "phone", Book: book.ID, Days: map[string]int64{day: 90}, Before: sha256.Sum256(beforePeers), After: sha256.Sum256(read(peers))})
			if err != nil {
				t.Fatal(err)
			}
			write(ledger+".pending", marker)
			if stage != "after ledger" {
				write(ledger, beforeLedger)
			}
			if stage == "before peers" {
				write(peers, beforePeers)
			}
			send(90)
			send(105)
			if doc, ok := readPeerReadingV2(root); !ok || doc.TotalSec != 105 || doc.Daily[day] != 105 {
				t.Fatalf("retry counted wrong: %+v", doc)
			}
			if _, err := os.Stat(ledger + ".pending"); !os.IsNotExist(err) {
				t.Fatal("pending marker was not cleared")
			}
			if got := app.readBookTotalReadingSec(book.ID); got != 105 {
				t.Fatalf("book total=%d", got)
			}
		})
	}
}
