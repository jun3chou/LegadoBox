package main

import (
	"archive/zip"
	"bytes"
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

	// 1. Blocked with 409 when kindle-legado is running
	running = true
	body := `{"bookId":"b_epub","clientId":"phone1","applyProgress":true,"progress":{"chapterIndex":1,"offset":45,"context":"第二章测试","updatedAt":1700000200}}`
	rBlocked := httptest.NewRequest(http.MethodPost, "/api/reader/sync", strings.NewReader(body))
	wBlocked := httptest.NewRecorder()
	h.ServeHTTP(wBlocked, rBlocked)
	if wBlocked.Code != http.StatusConflict {
		t.Fatalf("expected 409 while running, got %d", wBlocked.Code)
	}
	running = false

	// 2. Sync progress + new note + reading time
	syncPayload := `{
		"bookId":"b_epub",
		"clientId":"phone1",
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

	// Verify px/document preserved in progress JSON
	pb, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "progress", "b_epub.json"))
	if err != nil {
		t.Fatal(err)
	}
	var progMap map[string]any
	if err := json.Unmarshal(pb, &progMap); err != nil {
		t.Fatal(err)
	}
	if progMap["px"] != float64(38) || progMap["document"] != "abcd1234abcd1234" || progMap["chapter"] != "local://h_epub1/1" {
		t.Fatalf("progress fields corrupted: %+v", progMap)
	}

	// Verify annotations merged (both Kindle k_orig_1 and phone m_note_1)
	anns := readReaderAnnotations(root, "b_epub")
	if len(anns) != 2 {
		t.Fatalf("expected 2 merged annotations, got %d: %+v", len(anns), anns)
	}

	// Verify reading time reflected in stats
	stats := ReadLegadoReadingStats(root, time.Now())
	if stats.TodaySec != 180 || stats.TotalSec != 180 {
		t.Fatalf("expected 180s reading time, got today=%d total=%d", stats.TodaySec, stats.TotalSec)
	}

	// 3. Re-sync same reported seconds (idempotent) + delete phone annotation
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
	stats2 := ReadLegadoReadingStats(root, time.Now())
	if stats2.TodaySec != 180 || stats2.TotalSec != 180 {
		t.Fatalf("reading time not idempotent: today=%d total=%d", stats2.TodaySec, stats2.TotalSec)
	}
	anns2 := readReaderAnnotations(root, "b_epub")
	if len(anns2) != 1 || anns2[0].ID != "k_orig_1" {
		t.Fatalf("expected only k_orig_1 remaining, got %+v", anns2)
	}
}
