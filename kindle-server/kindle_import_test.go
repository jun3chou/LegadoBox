package main

import (
	"bytes"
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
		if _, err := ParseKindleReadingSessionCSV([]byte(bad), shanghai, now); err == nil || !strings.Contains(err.Error(), "Kindle.Devices.ReadingSession.csv") {
			t.Fatalf("expected column error mentioning Kindle.Devices.ReadingSession.csv, got %v", err)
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

	// 3. Preview & apply Kindle CSV upload (罪与罚 2400s + B09UNMATCHED 600s)
	csvBody := fmt.Sprintf(
		"ASIN,Title,Author,start_timestamp,total_reading_millis\n"+
			"B07CRIME123,罪与罚.azw3,陀思妥耶夫斯基,%s 20:00:00,2400000\n"+
			"B09UNMATCHED,,,%s 21:00:00,600000\n",
		dKindleTS, dKindleTS,
	)

	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "Kindle.Devices.ReadingSession.csv")
	_, _ = fw.Write([]byte(csvBody))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &mpBuf)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("kindle multipart preview failed: %d %s", rec.Code, rec.Body.String())
	}

	// Invalid CSV returns 400
	var badBuf bytes.Buffer
	mwBad := multipart.NewWriter(&badBuf)
	fwBad, _ := mwBad.CreateFormFile("file", "bad.csv")
	_, _ = fwBad.Write([]byte("col1,col2\na,b\n"))
	_ = mwBad.Close()
	badReq := httptest.NewRequest(http.MethodPost, "/api/reading-import/kindle/preview", &badBuf)
	badReq.RemoteAddr = "127.0.0.1:12345"
	badReq.Header.Set("Content-Type", mwBad.FormDataContentType())
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != 400 {
		t.Fatalf("expected 400 for invalid csv, got %d %s", badRec.Code, badRec.Body.String())
	}

	kdPayload, err := ParseKindleReadingSessionCSV([]byte(csvBody), time.Local, now)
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
