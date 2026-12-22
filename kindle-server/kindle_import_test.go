package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseKindleReadingSessionCSV(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 12, 9, 14, 0, 0, 0, shanghai)

	t.Run("official Amazon format with BOM UTC-to-local bucketing and missing ASIN", func(t *testing.T) {
		// 2026-12-01T17:30:00Z = 2026-12-02 01:30:00 +08:00 (so bucketed into 20261202!)
		raw := "\xEF\xBB\xBF" + strings.Join([]string{
			"ASIN,start_timestamp,end_timestamp,total_reading_millis,number_of_page_flips",
			"B08N5WRWNW,2026-12-01T17:30:00Z,2026-12-01T18:00:00Z,1800400,22",
			"B08N5WRWNW,2026-12-02T10:00:00Z,2026-12-02T10:20:00Z,1200700,15",
			"Not Available,2026-12-03T10:00:00Z,2026-12-03T10:15:00Z,900000,10",
			"B07BADROW,2026-12-03T11:00:00Z,2026-12-03T11:00:00Z,0,0",
			"B07OUTLIER,2026-12-03T12:00:00Z,2026-12-05T12:00:00Z,999999000,1",
			"B07BADTS,not-a-timestamp,2026-12-03T12:00:00Z,500000,5",
		}, "\n")

		payload, err := ParseKindleReadingSessionCSV([]byte(raw), shanghai, now)
		if err != nil {
			t.Fatalf("ParseKindleReadingSessionCSV failed: %v", err)
		}
		if payload.SourceID != "kindle" || payload.SourceName != "Kindle 原生" {
			t.Fatalf("unexpected source metadata: %+v", payload)
		}
		// 1800400 + 1200700 = 3001100ms -> 3001s on 20261202; 900000ms -> 900s on 20261203; total = 3901s
		if payload.Daily["20261202"] != 3001 || payload.Daily["20261203"] != 900 || payload.TotalSec != 3901 {
			t.Fatalf("unexpected daily/total: total=%d daily=%+v", payload.TotalSec, payload.Daily)
		}
		if len(payload.Books) != 1 {
			t.Fatalf("expected 1 book (missing ASIN row stays daily-only), got %d: %+v", len(payload.Books), payload.Books)
		}
		b := payload.Books[0]
		if b.SourceBookID != "kd_b08n5wrwnw" || b.Title != "B08N5WRWNW" || b.TotalSec != 3001 || b.Daily["20261202"] != 3001 {
			t.Fatalf("unexpected book entry: %+v", b)
		}
	})

	t.Run("alternative headers start-end duration fallback and title cleanup", func(t *testing.T) {
		raw := strings.Join([]string{
			"Title,Author,StartTime,EndTime",
			"三体.azw3,刘慈欣,2026-12-05 20:00:00,2026-12-05 20:40:00",
			"悉达多,N/A,2026/12/06 21:00:00,2026/12/06 21:30:00",
		}, "\n")

		payload, err := ParseKindleReadingSessionCSV([]byte(raw), shanghai, now)
		if err != nil {
			t.Fatalf("ParseKindleReadingSessionCSV fallback failed: %v", err)
		}
		if payload.TotalSec != 4200 || len(payload.Books) != 2 {
			t.Fatalf("expected total=4200 and 2 books, got total=%d books=%+v", payload.TotalSec, payload.Books)
		}
		if payload.Books[0].Title != "三体" || payload.Books[0].Author != "刘慈欣" || payload.Books[0].TotalSec != 2400 {
			t.Fatalf("unexpected first book: %+v", payload.Books[0])
		}
		if payload.Books[1].Title != "悉达多" || payload.Books[1].Author != "" || payload.Books[1].TotalSec != 1800 {
			t.Fatalf("unexpected second book: %+v", payload.Books[1])
		}
	})

	t.Run("invalid or unsupported CSV returns clear error", func(t *testing.T) {
		if _, err := ParseKindleReadingSessionCSV([]byte(""), shanghai, now); err == nil {
			t.Fatalf("expected error on empty csv")
		}
		bad := "foo,bar\n1,2\n"
		if _, err := ParseKindleReadingSessionCSV([]byte(bad), shanghai, now); err == nil || !strings.Contains(err.Error(), "表头") {
			t.Fatalf("expected a header error, got %v", err)
		}
	})
}

func TestKindleImportHTTPFlowAndThreeSourceCoexistence(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTKINDLE01" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	now := time.Now()
	dWeRead := now.AddDate(0, 0, -25).Format("20060102")
	dKOReader := now.AddDate(0, 0, -5).Format("20060102")
	dKindleTS := now.AddDate(0, 0, -1).Format("2006-01-02")

	shelfJSON := `[
		{"id":"shelf_alive","name":"活着","author":"余华","source":"local-book","bookUrl":"local://alive.epub"},
		{"id":"shelf_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub"},
		{"id":"shelf_crime","name":"罪与罚","author":"陀思妥耶夫斯基","source":"local-book","bookUrl":"local://crime.epub"}
	]`
	setupKindleData(t, root, shelfJSON, "1 0\nyears\nbooks\n")

	app := newTestAppNoPin(root, 0, "usb", "Kindle", 0)
	h := app.routes()

	// 1. Apply WeRead source (活着 3600s)
	wrPayload := ReadingImportPayload{
		Schema:     readingImportSchemaV1,
		SourceID:   "weread",
		SourceName: "微信读书",
		TotalSec:   3600,
		Daily:      map[string]int64{dWeRead: 3600},
		Books:      []ReadingImportBookInput{{SourceBookID: "wr_alive", Title: "活着", Author: "余华", TotalSec: 3600}},
	}
	code, wrPv := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"data": wrPayload})
	if code != 200 {
		t.Fatalf("weread preview failed: %d", code)
	}
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{"data": wrPv["data"]})
	if code != 200 {
		t.Fatalf("weread apply failed: %d", code)
	}

	// 2. Apply KOReader source (三体 1800s)
	koPayload := ReadingImportPayload{
		Schema:     readingImportSchemaV1,
		SourceID:   "koreader",
		SourceName: "KOReader",
		TotalSec:   1800,
		Daily:      map[string]int64{dKOReader: 1800},
		Books:      []ReadingImportBookInput{{SourceBookID: "ko_santi", Title: "三体", Author: "刘慈欣", TotalSec: 1800, Daily: map[string]int64{dKOReader: 1800}}},
	}
	code, koPv := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"data": koPayload})
	if code != 200 {
		t.Fatalf("koreader preview failed: %d", code)
	}
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{"data": koPv["data"]})
	if code != 200 {
		t.Fatalf("koreader apply failed: %d", code)
	}

	// 3. Preview & apply Kindle ZIP upload (罪与罚 2400s + B09UNMATCHED 600s)
	csvBody := fmt.Sprintf(
		"ASIN,Title,Author,start_timestamp,total_reading_millis\n"+
			"B07CRIME123,罪与罚.azw3,陀思妥耶夫斯基,%s 20:00:00,2400000\n"+
			"B09UNMATCHED,,,%s 21:00:00,600000\n",
		dKindleTS, dKindleTS,
	)
	zipBody := buildTestZIP(t, map[string][]byte{
		"Kindle.Devices.ReadingSession/Kindle.Devices.ReadingSession.csv": []byte(csvBody),
	})

	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "Kindle.zip")
	_, _ = fw.Write(zipBody)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &mpBuf)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("kindle multipart preview failed: %d %s", rec.Code, rec.Body.String())
	}

	// Bare CSV upload returns 400 guiding user to upload Kindle.zip directly.
	var badBuf bytes.Buffer
	mwBad := multipart.NewWriter(&badBuf)
	fwBad, _ := mwBad.CreateFormFile("file", "Kindle.Devices.ReadingSession.csv")
	_, _ = fwBad.Write([]byte(csvBody))
	_ = mwBad.Close()
	badReq := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &badBuf)
	badReq.RemoteAddr = "127.0.0.1:12345"
	badReq.Header.Set("Content-Type", mwBad.FormDataContentType())
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != 400 || !strings.Contains(badRec.Body.String(), "Kindle.zip") {
		t.Fatalf("expected 400 mentioning Kindle.zip for bare csv, got %d %s", badRec.Code, badRec.Body.String())
	}

	kdPayload, err := ParseKindleImportUpload(zipBody, time.Local, now)
	if err != nil {
		t.Fatal(err)
	}
	code, kdApply := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{"data": kdPayload})
	if code != 200 || kdApply["ok"] != true {
		t.Fatalf("kindle apply failed: %d %+v", code, kdApply)
	}

	stats := ReadLegadoReadingStats(root, now)
	wantTotal := int64(3600 + 1800 + 2400 + 600)
	if stats.TotalSec != wantTotal {
		t.Fatalf("expected 3-source total %d, got %d", wantTotal, stats.TotalSec)
	}
	if len(stats.TopBooksRecent) != 3 || stats.TopBooksRecent[0].Name != "罪与罚" || stats.TopBooksRecent[0].RecentSec != 2400 {
		t.Fatalf("expected Kindle book 罪与罚 top in TopBooksRecent, got %+v", stats.TopBooksRecent)
	}

	code, status := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/status", nil)
	if code != 200 {
		t.Fatalf("status failed: %d", code)
	}
	srcs, _ := status["sources"].([]any)
	if len(srcs) != 3 {
		t.Fatalf("expected 3 sources (weread + koreader + kindle), got %d", len(srcs))
	}
}

func buildTestZIP(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestParseKindleArchiveZIPAndInsightsCSV(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, shanghai)

	docUUID1 := "11111111222243338444555555555551"
	docUUID2 := "AAAAAAAA11114BBB8CCC222222222222"
	storeASIN := "B0SYNTH123"

	rsCSV := strings.Join([]string{
		"start_timestamp,end_timestamp,ASIN,total_reading_millis",
		"2026-12-01T10:00:00Z,2026-12-01T10:30:00Z," + docUUID1 + ",1800000",
		"2026-12-02T10:00:00Z,2026-12-02T10:20:00Z," + strings.ToLower(docUUID2) + ",1200000",
		"2026-12-03T10:00:00Z,2026-12-03T10:10:00Z," + storeASIN + ",600000",
	}, "\n")

	docMetaCSV := strings.Join([]string{
		"DocumentId,Title,Filename",
		docUUID1 + ",测试文档甲,测试文档甲.azw8",
		docUUID2 + ",Not Available,测试文档乙.azw8",
	}, "\n")

	libIndexCSV := strings.Join([]string{
		`"Product Name","ASIN","Sortable Author Name"`,
		`"合成商店书","` + storeASIN + `","Not Available"`,
	}, "\n")

	// Intentionally shorter than ReadingSession.csv to confirm ReadingSession takes precedence.
	insightsCSV := strings.Join([]string{
		"ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds",
		"Not Available,2026-12-01T11:00:00Z," + docUUID1 + ",洞察旧名甲,2026-12-01T10:00:00Z,900000",
		"Not Available,2026-12-02T10:20:00Z," + docUUID2 + ",Not Available,2026-12-02T10:00:00Z,300000",
	}, "\n")

	innerZip := buildTestZIP(t, map[string][]byte{
		"Kindle.Devices.ReadingSession/Kindle.Devices.ReadingSession.csv":                                                                         []byte(rsCSV),
		"Kindle.KindleDocs/datasets/Kindle.KindleDocs.DocumentMetadata/Kindle.KindleDocs.DocumentMetadata.csv":                                    []byte(docMetaCSV),
		"Kindle.UnifiedLibraryIndex/datasets/CustomerRelationshipIndex.1.1/CustomerRelationshipIndex.1.1.csv":                                     []byte(libIndexCSV),
		"Kindle.ReadingInsights/datasets/Kindle.reading-insights-sessions_with_adjustments/Kindle.reading-insights-sessions_with_adjustments.csv": []byte(insightsCSV),
	})

	t.Run("direct Kindle.zip resolves UUIDs filename fallback and store ASIN while preferring ReadingSession totals", func(t *testing.T) {
		payload, err := ParseKindleImportUpload(innerZip, shanghai, now)
		if err != nil {
			t.Fatalf("ParseKindleImportUpload(innerZip) failed: %v", err)
		}
		if payload.TotalSec != 3600 || len(payload.Daily) != 3 || len(payload.Books) != 3 {
			t.Fatalf("unexpected totals: total=%d daily=%+v books=%+v", payload.TotalSec, payload.Daily, payload.Books)
		}
		if payload.Books[0].Title != "测试文档甲" || payload.Books[0].TotalSec != 1800 {
			t.Fatalf("expected doc1 title from DocumentMetadata, got %+v", payload.Books[0])
		}
		if payload.Books[1].Title != "测试文档乙" || payload.Books[1].TotalSec != 1200 {
			t.Fatalf("expected doc2 title from filename fallback without .azw8, got %+v", payload.Books[1])
		}
		if payload.Books[2].Title != "合成商店书" || payload.Books[2].Author != "" || payload.Books[2].TotalSec != 600 {
			t.Fatalf("expected store ASIN title with Not Available author stripped, got %+v", payload.Books[2])
		}
	})

	t.Run("nested wrapper zip containing Kindle.zip yields identical result", func(t *testing.T) {
		outerZip := buildTestZIP(t, map[string][]byte{
			"FileDescriptions.csv": []byte("File,Description\nKindle.Devices.ReadingSession.csv,sessions\n"),
			"Kindle.zip":           innerZip,
		})
		direct, err := ParseKindleImportUpload(innerZip, shanghai, now)
		if err != nil {
			t.Fatal(err)
		}
		nested, err := ParseKindleImportUpload(outerZip, shanghai, now)
		if err != nil {
			t.Fatalf("ParseKindleImportUpload(outerZip) failed: %v", err)
		}
		if nested.TotalSec != direct.TotalSec || len(nested.Daily) != len(direct.Daily) || len(nested.Books) != len(direct.Books) {
			t.Fatalf("nested mismatch: direct=%+v nested=%+v", direct, nested)
		}
		for i := range direct.Books {
			if nested.Books[i].SourceBookID != direct.Books[i].SourceBookID ||
				nested.Books[i].Title != direct.Books[i].Title ||
				nested.Books[i].TotalSec != direct.Books[i].TotalSec {
				t.Fatalf("book[%d] mismatch: direct=%+v nested=%+v", i, direct.Books[i], nested.Books[i])
			}
		}
	})

	t.Run("zip containing only reading-insights sessions falls back cleanly", func(t *testing.T) {
		onlyInsightsZip := buildTestZIP(t, map[string][]byte{
			"Kindle.ReadingInsights/datasets/Kindle.reading-insights-sessions_with_adjustments.csv": []byte(insightsCSV),
		})
		payload, err := ParseKindleImportUpload(onlyInsightsZip, shanghai, now)
		if err != nil {
			t.Fatalf("only-insights zip failed: %v", err)
		}
		if payload.TotalSec != 1200 || len(payload.Books) != 2 {
			t.Fatalf("unexpected fallback totals: total=%d books=%+v", payload.TotalSec, payload.Books)
		}
		if payload.Books[0].Title != "洞察旧名甲" || payload.Books[0].TotalSec != 900 {
			t.Fatalf("expected insights title and millis duration, got %+v", payload.Books[0])
		}
		if payload.Books[1].Title != docUUID2 || payload.Books[1].TotalSec != 300 {
			t.Fatalf("expected Not Available product_name to fall back to personal_document_id, got %+v", payload.Books[1])
		}
	})

	t.Run("standalone reading-insights CSV parser uses total_reading_milliseconds while upload rejects bare CSV", func(t *testing.T) {
		if _, err := ParseKindleImportUpload([]byte(insightsCSV), shanghai, now); err == nil || !strings.Contains(err.Error(), "Kindle.zip") {
			t.Fatalf("expected ParseKindleImportUpload to reject bare csv, got %v", err)
		}
		payload, err := ParseKindleReadingSessionCSV([]byte(insightsCSV), shanghai, now)
		if err != nil {
			t.Fatalf("ParseKindleReadingSessionCSV insights failed: %v", err)
		}
		// Must use 900000ms (900s), NOT end_time - start_time (3600s).
		if payload.TotalSec != 1200 || payload.Books[0].TotalSec != 900 || payload.Books[0].Title != "洞察旧名甲" {
			t.Fatalf("unexpected standalone insights parse: total=%d books=%+v", payload.TotalSec, payload.Books)
		}
		if payload.Books[1].Title != docUUID2 || strings.EqualFold(payload.Books[1].Title, "Not Available") {
			t.Fatalf("expected fallback to ASIN instead of Not Available, got %+v", payload.Books[1])
		}
	})

	t.Run("empty or irrelevant zip returns clear error", func(t *testing.T) {
		badZip := buildTestZIP(t, map[string][]byte{
			"FileDescriptions.csv": []byte("File,Description\nfoo,bar\n"),
			"notes.txt":            []byte("hello"),
		})
		if _, err := ParseKindleImportUpload(badZip, shanghai, now); err == nil || !strings.Contains(err.Error(), "Kindle.zip") {
			t.Fatalf("expected clear zip error, got %v", err)
		}
	})
}

func TestKindleZIPHTTPPreviewMatchesShelfBook(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTKINDLE02" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelfJSON := `[
		{"id":"shelf_synth","name":"合成测试书","author":"测试作者","source":"local-book","bookUrl":"local://synth.epub"}
	]`
	setupKindleData(t, root, shelfJSON, "1 0\nyears\nbooks\n")
	app := newTestAppNoPin(root, 0, "usb", "Kindle", 0)
	h := app.routes()

	docUUID := "99999999888847776666555555555559"
	dayStr := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	zipBytes := buildTestZIP(t, map[string][]byte{
		"Kindle.Devices.ReadingSession/Kindle.Devices.ReadingSession.csv": []byte(
			"start_timestamp,end_timestamp,ASIN,total_reading_millis\n" +
				dayStr + " 20:00:00," + dayStr + " 20:30:00," + docUUID + ",1800000\n",
		),
		"Kindle.KindleDocs/datasets/Kindle.KindleDocs.DocumentMetadata.csv": []byte(
			"DocumentId,Title,Filename\n" + docUUID + ",合成测试书,合成测试书.azw8\n",
		),
	})

	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "Kindle.zip")
	_, _ = fw.Write(zipBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &mpBuf)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("kindle zip multipart preview failed: %d %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode preview response: %v", err)
	}
	books, _ := resp["books"].([]any)
	if len(books) != 1 {
		t.Fatalf("expected 1 preview book, got %d: %+v", len(books), resp)
	}
	bk, _ := books[0].(map[string]any)
	if bk["title"] != "合成测试书" || bk["matchType"] != "exact" || bk["target"] != "shelf:shelf_synth" {
		t.Fatalf("expected exact shelf match via resolved zip title, got %+v", bk)
	}

	// Irrelevant zip returns HTTP 400.
	badZip := buildTestZIP(t, map[string][]byte{"readme.txt": []byte("not kindle")})
	var badBuf bytes.Buffer
	mwBad := multipart.NewWriter(&badBuf)
	fwBad, _ := mwBad.CreateFormFile("file", "bad.zip")
	_, _ = fwBad.Write(badZip)
	_ = mwBad.Close()
	badReq := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &badBuf)
	badReq.RemoteAddr = "127.0.0.1:12345"
	badReq.Header.Set("Content-Type", mwBad.FormDataContentType())
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != 400 {
		t.Fatalf("expected 400 for invalid zip, got %d %s", badRec.Code, badRec.Body.String())
	}
}

func buildOrderedTestZIP(t *testing.T, entries []struct {
	name string
	data []byte
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatalf("zip create %s: %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("zip write %s: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestKindleImportReviewRegressions(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, shanghai)

	t.Run("zip without ReadingSession or Insights rejects ApplicationSession CSV", func(t *testing.T) {
		appSessZIP := buildTestZIP(t, map[string][]byte{
			"Kindle.Devices.ApplicationSession/Kindle.Devices.ApplicationSession.csv": []byte(
				"start_timestamp,end_timestamp,device_serial_number\n" +
					"2026-12-01T10:00:00Z,2026-12-01T12:00:00Z,G001TEST\n" +
					"2026-12-02T10:00:00Z,2026-12-02T11:30:00Z,G001TEST\n",
			),
			"Kindle.KindleDocs/datasets/Kindle.KindleDocs.DocumentMetadata.csv": []byte(
				"DocumentId,Title,Filename\n11111111222243338444555555555551,测试文档,测试文档.azw8\n",
			),
		})
		if p, err := ParseKindleImportUpload(appSessZIP, shanghai, now); err == nil {
			t.Fatalf("expected error when archive lacks ReadingSession/Insights, got payload: %+v", p)
		}
	})

	t.Run("sharded ReadingSession CSVs merge deterministically with dedup and never add Insights", func(t *testing.T) {
		docID := "11111111222243338444555555555551"
		dupRow := "2026-12-01T10:00:00Z,2026-12-01T10:01:00Z," + docID + ",60000\n"
		shard1 := []byte("start_timestamp,end_timestamp,ASIN,total_reading_millis\n" + dupRow)
		shard2 := []byte(
			"start_timestamp,end_timestamp,ASIN,total_reading_millis\n" +
				dupRow +
				"2026-12-01T11:00:00Z,2026-12-01T11:02:00Z," + docID + ",120000\n",
		)
		insights := []byte(
			"ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds\n" +
				"Not Available,2026-12-01T12:05:00Z," + docID + ",分片书名,2026-12-01T12:00:00Z,300000\n",
		)

		forward := buildOrderedTestZIP(t, []struct {
			name string
			data []byte
		}{
			{"Kindle.Devices.ReadingSession/ReadingSession.1.csv", shard1},
			{"Kindle.Devices.ReadingSession/ReadingSession.2.csv", shard2},
			{"Kindle.ReadingInsights/Kindle.reading-insights-sessions_with_adjustments.csv", insights},
		})
		reverse := buildOrderedTestZIP(t, []struct {
			name string
			data []byte
		}{
			{"Kindle.ReadingInsights/Kindle.reading-insights-sessions_with_adjustments.csv", insights},
			{"Kindle.Devices.ReadingSession/ReadingSession.2.csv", shard2},
			{"Kindle.Devices.ReadingSession/ReadingSession.1.csv", shard1},
		})

		for label, z := range map[string][]byte{"forward": forward, "reverse": reverse} {
			p, err := ParseKindleImportUpload(z, shanghai, now)
			if err != nil {
				t.Fatalf("%s failed: %v", label, err)
			}
			// 60s (deduped) + 120s = 180s; must NOT add Insights 300s.
			if p.TotalSec != 180 || len(p.Books) != 1 || p.Books[0].TotalSec != 180 || p.Books[0].Title != "分片书名" {
				t.Fatalf("%s unexpected result: total=%d books=%+v", label, p.TotalSec, p.Books)
			}
		}

		// Two Insights shards without ReadingSession also merge & deduplicate cleanly.
		inDup := "Not Available,2026-12-02T10:01:00Z," + docID + ",洞察分片,2026-12-02T10:00:00Z,60000\n"
		inShard1 := []byte("ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds\n" + inDup)
		inShard2 := []byte(
			"ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds\n" +
				inDup +
				"Not Available,2026-12-02T11:02:00Z," + docID + ",洞察分片,2026-12-02T11:00:00Z,120000\n",
		)
		inZip := buildOrderedTestZIP(t, []struct {
			name string
			data []byte
		}{
			{"Kindle.ReadingInsights/sessions_with_adjustments.2.csv", inShard2},
			{"Kindle.ReadingInsights/sessions_with_adjustments.1.csv", inShard1},
		})
		inPayload, err := ParseKindleImportUpload(inZip, shanghai, now)
		if err != nil {
			t.Fatalf("insights shards failed: %v", err)
		}
		if inPayload.TotalSec != 180 || len(inPayload.Books) != 1 || inPayload.Books[0].TotalSec != 180 {
			t.Fatalf("unexpected insights shards result: total=%d books=%+v", inPayload.TotalSec, inPayload.Books)
		}
	})

	t.Run("explicit zero duration is not replaced by end-start span while empty cell still falls back", func(t *testing.T) {
		docID := "22222222333344445555666666666662"
		insightsZero := strings.Join([]string{
			"ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds",
			"Not Available,2026-12-03T10:10:00Z," + docID + ",零时长测试,2026-12-03T10:00:00Z,0",
			"Not Available,2026-12-03T11:01:00Z," + docID + ",零时长测试,2026-12-03T11:00:00Z,60000",
		}, "\n")
		zeroZip := buildTestZIP(t, map[string][]byte{
			"Kindle.ReadingInsights/Kindle.reading-insights-sessions_with_adjustments.csv": []byte(insightsZero),
		})
		p, err := ParseKindleImportUpload(zeroZip, shanghai, now)
		if err != nil {
			t.Fatalf("insightsZero failed: %v", err)
		}
		if p.TotalSec != 60 || len(p.Books) != 1 || p.Books[0].TotalSec != 60 {
			t.Fatalf("expected explicit 0ms row to be skipped (total 60s), got total=%d books=%+v", p.TotalSec, p.Books)
		}

		// Empty duration cell should still fall back to end_time - start_time (600s).
		insightsEmpty := strings.Join([]string{
			"ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds",
			"Not Available,2026-12-03T10:10:00Z," + docID + ",空时长回退,2026-12-03T10:00:00Z,",
			"Not Available,2026-12-03T11:01:00Z," + docID + ",空时长回退,2026-12-03T11:00:00Z,60000",
		}, "\n")
		emptyZip := buildTestZIP(t, map[string][]byte{
			"Kindle.ReadingInsights/Kindle.reading-insights-sessions_with_adjustments.csv": []byte(insightsEmpty),
		})
		pEmpty, err := ParseKindleImportUpload(emptyZip, shanghai, now)
		if err != nil {
			t.Fatalf("insightsEmpty failed: %v", err)
		}
		if pEmpty.TotalSec != 660 || len(pEmpty.Books) != 1 || pEmpty.Books[0].TotalSec != 660 {
			t.Fatalf("expected empty ms cell to fall back to end-start (total 660s), got total=%d books=%+v", pEmpty.TotalSec, pEmpty.Books)
		}
	})

	t.Run("corrupted shard fails fast naming file and does not silently degrade or fall back to Insights", func(t *testing.T) {
		doc1 := "33333333444445555666677777777771"
		doc2 := "33333333444445555666677777777772"
		shard1 := []byte(
			"start_timestamp,end_timestamp,ASIN,total_reading_millis\n" +
				"2026-12-04T10:00:00Z,2026-12-04T10:01:00Z," + doc1 + ",60000\n",
		)
		corruptShard2 := []byte("bad_col1,bad_col2\nx,y\n")
		insights := []byte(
			"ASIN,end_time,personal_document_id,product_name,start_time,total_reading_milliseconds\n" +
				"Not Available,2026-12-04T10:05:00Z," + doc2 + ",不应悄悄切换,2026-12-04T10:00:00Z,300000\n",
		)

		// Corrupted ReadingSession shard 2 must fail and name ReadingSession.2.csv, even when Insights is present.
		badPrimaryZip := buildOrderedTestZIP(t, []struct {
			name string
			data []byte
		}{
			{"Kindle.Devices.ReadingSession/ReadingSession.1.csv", shard1},
			{"Kindle.Devices.ReadingSession/ReadingSession.2.csv", corruptShard2},
			{"Kindle.ReadingInsights/Kindle.reading-insights-sessions_with_adjustments.csv", insights},
		})
		if p, err := ParseKindleImportUpload(badPrimaryZip, shanghai, now); err == nil {
			t.Fatalf("expected error on corrupted ReadingSession.2.csv, got payload: %+v", p)
		} else if !strings.Contains(err.Error(), "ReadingSession.2.csv") {
			t.Fatalf("expected error to name ReadingSession.2.csv, got: %v", err)
		}

		// Truncated 0-byte ReadingSession shard 2 must also fail naming the file.
		emptyShardZip := buildOrderedTestZIP(t, []struct {
			name string
			data []byte
		}{
			{"Kindle.Devices.ReadingSession/ReadingSession.1.csv", shard1},
			{"Kindle.Devices.ReadingSession/ReadingSession.2.csv", []byte{}},
		})
		if p, err := ParseKindleImportUpload(emptyShardZip, shanghai, now); err == nil {
			t.Fatalf("expected error on 0-byte ReadingSession.2.csv, got payload: %+v", p)
		} else if !strings.Contains(err.Error(), "ReadingSession.2.csv") {
			t.Fatalf("expected error to name empty ReadingSession.2.csv, got: %v", err)
		}

		// Corrupted Insights shard 2 (without ReadingSession) must also fail naming the file.
		badInsightsZip := buildOrderedTestZIP(t, []struct {
			name string
			data []byte
		}{
			{"Kindle.ReadingInsights/sessions_with_adjustments.1.csv", insights},
			{"Kindle.ReadingInsights/sessions_with_adjustments.2.csv", corruptShard2},
		})
		if p, err := ParseKindleImportUpload(badInsightsZip, shanghai, now); err == nil {
			t.Fatalf("expected error on corrupted insights shard 2, got payload: %+v", p)
		} else if !strings.Contains(err.Error(), "sessions_with_adjustments.2.csv") {
			t.Fatalf("expected error to name sessions_with_adjustments.2.csv, got: %v", err)
		}
	})
}

func TestKindleZIPCorruptedShardBlocksFirstAndReimportOverwrite(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTKINDLE03" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	setupKindleData(t, root, `[]`, "1 0\nyears\nbooks\n")
	app := newTestAppNoPin(root, 0, "usb", "Kindle", 0)
	h := app.routes()

	uploadPreview := func(zipBytes []byte) *httptest.ResponseRecorder {
		var mpBuf bytes.Buffer
		mw := multipart.NewWriter(&mpBuf)
		fw, _ := mw.CreateFormFile("file", "Kindle.zip")
		_, _ = fw.Write(zipBytes)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &mpBuf)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	dayStr := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	doc1 := "44444444555546666777788888888881"
	doc2 := "44444444555546666777788888888882"
	const header = "start_timestamp,end_timestamp,ASIN,total_reading_millis\n"
	shard1 := header + dayStr + " 20:00:00," + dayStr + " 20:01:00," + doc1 + ",60000\n"
	// The elapsed time is deliberately longer than the recorded reading time.
	start := dayStr + " 21:00:00"
	prefix := start + "," + dayStr + " 21:10:00," + doc2
	archive := func(second string) []byte {
		return buildTestZIP(t, map[string][]byte{
			"Kindle.Devices.ReadingSession/ReadingSession.1.csv":    []byte(shard1),
			"Kindle.Devices.ReadingSession/ReadingSession.2.csv":    []byte(second),
			"Kindle.KindleDocs.DocumentMetadata.csv":                []byte("DocumentId,Title\n" + doc1 + ",分片书一\n" + doc2 + ",分片书二\n"),
			"Kindle.reading-insights-sessions_with_adjustments.csv": []byte("start_time,personal_document_id,total_reading_milliseconds\n" + start + "," + doc2 + ",300000\n"),
		})
	}
	checkRejected := func(stage string) {
		t.Helper()
		for _, tc := range []struct{ name, data, want string }{
			{"header", "bad_header,bad_col\n1,2\n", "表头"},
			{"empty", "", "为空"},
			{"only start", header + start, "第 2 行"},
			{"missing duration column", header + prefix, "第 2 行"},
			{"extra column", header + prefix + ",120000,extra", "第 2 行"},
			{"broken quote", header + prefix + ",\"120000", "第 2 行"},
			{"after valid row", "\ufeff\n" + header + prefix + ",120000\n\n" + start, "第 5 行"},
		} {
			t.Run(stage+"/"+tc.name, func(t *testing.T) {
				rec := uploadPreview(archive(tc.data))
				var resp struct {
					Error string          `json:"error"`
					Data  json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatal(err)
				}
				if rec.Code != http.StatusBadRequest || len(resp.Data) != 0 ||
					!strings.Contains(resp.Error, "ReadingSession.2.csv") ||
					!strings.Contains(resp.Error, tc.want) ||
					!strings.Contains(resp.Error, "上传完整的 Kindle.zip") ||
					strings.Contains(resp.Error, "请上传包含") {
					t.Fatalf("expected rejection with file, reason and ZIP guidance, got %d %q", rec.Code, resp.Error)
				}
			})
		}
	}

	checkRejected("first")
	if loadExternalReadingStore(root).Sources["kindle"] != nil {
		t.Fatal("rejected first import created a Kindle source")
	}

	recGood := uploadPreview(archive(header + prefix + ",120000\n"))
	if recGood.Code != http.StatusOK {
		t.Fatalf("valid 2-shard preview failed: %d %s", recGood.Code, recGood.Body.String())
	}
	var pvResp map[string]any
	if err := json.Unmarshal(recGood.Body.Bytes(), &pvResp); err != nil {
		t.Fatalf("decode valid preview: %v", err)
	}
	code, applyResp := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{"data": pvResp["data"]})
	if code != http.StatusOK || applyResp["ok"] != true {
		t.Fatalf("apply 2-shard import failed: %d %+v", code, applyResp)
	}

	statsBefore := ReadLegadoReadingStats(root, time.Now())
	if statsBefore.TotalSec != 180 {
		t.Fatalf("expected persisted totalSec=180 before bad re-import, got %d", statsBefore.TotalSec)
	}

	checkRejected("reimport")
	statsAfter := ReadLegadoReadingStats(root, time.Now())
	if statsAfter.TotalSec != 180 {
		t.Fatalf("persisted totalSec should remain 180 after rejected re-import, got %d", statsAfter.TotalSec)
	}
	code, stResp := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/status", nil)
	if code != http.StatusOK {
		t.Fatalf("status check failed: %d", code)
	}
	srcs, _ := stResp["sources"].([]any)
	if len(srcs) != 1 {
		t.Fatalf("expected 1 persisted kindle source, got %d", len(srcs))
	}
	src0, _ := srcs[0].(map[string]any)
	if int64(src0["totalSec"].(float64)) != 180 || int(src0["standaloneCount"].(float64)) != 2 {
		t.Fatalf("persisted kindle source degraded after bad re-import: %+v", src0)
	}
}

func TestKindleZIPReadingRowStructure(t *testing.T) {
	const file = "Kindle.reading-insights-sessions_with_adjustments.csv"
	const header = "start_time,end_time,personal_document_id,product_name,total_reading_milliseconds\r\n"
	const row = "2026-12-01 10:00:00,2026-12-01 10:10:00,doc1,\"甲,乙\r\n丙\""
	parse := func(data string) (*ReadingImportPayload, error) {
		inner := buildTestZIP(t, map[string][]byte{file: []byte(header + data)})
		return ParseKindleImportUpload(buildTestZIP(t, map[string][]byte{"Kindle.zip": inner}), time.UTC, time.Now())
	}
	// Quoted commas and line breaks belong to the title. A trailing comma
	// represents an empty duration (elapsed time); explicit zero stays zero.
	p, err := parse(row + ",\r\n" + row + ",0\r\n")
	if err != nil || p.TotalSec != 600 || len(p.Books) != 1 {
		t.Fatalf("valid empty and zero durations: %+v, %v", p, err)
	}
	_, err = parse(row + ",60000\r\n" + row)
	if err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "第 4 行") {
		t.Fatalf("expected missing column in nested Insights after multiline title, got %v", err)
	}
}
