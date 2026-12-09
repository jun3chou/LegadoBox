package main

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildTestSQLiteViaPython(t *testing.T, script string, dbPath string) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available to build sqlite3 test fixtures")
	}
	cmd := exec.Command(py, "-c", script, dbPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python3 sqlite fixture failed: %v\n%s", err, string(out))
	}
}

func TestKOReaderSQLiteStandardOverflowMultiPageAndWAL(t *testing.T) {
	now := time.Now()
	loc := time.Local
	dRecent1 := time.Date(now.Year(), now.Month(), now.Day(), 14, 0, 0, 0, loc).AddDate(0, 0, -2)
	dRecent2 := time.Date(now.Year(), now.Month(), now.Day(), 20, 0, 0, 0, loc)

	t.Run("standard + multi-page btree + overflow + edge filtering", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "statistics.sqlite3")
		longNotes := strings.Repeat("笔记摘要内容-", 260) // forces overflow pages (> 3KB)
		script := fmt.Sprintf(`
import sqlite3, sys
conn = sqlite3.connect(sys.argv[1])
cur = conn.cursor()
cur.execute("""
CREATE TABLE book (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT,
	authors TEXT,
	notes INT,
	last_open INT,
	highlights INT,
	pages INT,
	series TEXT,
	language TEXT,
	md5 TEXT,
	total_read_time INT,
	total_read_pages INT
)
""")
cur.execute("""
CREATE TABLE page_stat_data (
	id_book INTEGER,
	page INTEGER,
	start_time INTEGER,
	duration INTEGER,
	total_pages INTEGER,
	UNIQUE(id_book, page, start_time)
)
""")
cur.execute("INSERT INTO book (id, title, authors, series, md5, total_read_time) VALUES (1, '三体.epub', '刘慈欣', ?, 'md5santi111', 3600)", (%q,))
cur.execute("INSERT INTO book (id, title, authors, md5, total_read_time) VALUES (2, '人类简史.azw3', 'N/A', 'md5sapiens222', 900)")
cur.execute("INSERT INTO book (id, title, authors, md5, total_read_time) VALUES (3, '仅总时长旧书', 'Unknown', 'md5legacy333', 1500)")
cur.execute("INSERT INTO book (id, title, authors, md5, total_read_time) VALUES (4, '零时长未读书', '佚名', 'md5zero444', 0)")

# Insert 260 page_stat_data rows for book 1 to force multi-page B-Tree interior node (0x05)
t1 = %d
for i in range(260):
	cur.execute("INSERT INTO page_stat_data (id_book, page, start_time, duration, total_pages) VALUES (1, ?, ?, 15, 300)", (i + 1, t1 + i))

# Book 2: 2 valid entries + invalid outlier & out-of-range timestamp
t2 = %d
cur.execute("INSERT INTO page_stat_data VALUES (2, 1, ?, 300, 400)", (t2,))
cur.execute("INSERT INTO page_stat_data VALUES (2, 2, ?, 120, 400)", (t2 + 600,))
cur.execute("INSERT INTO page_stat_data VALUES (2, 3, ?, 999999, 400)", (t2 + 900,)) # > 86400 ignored
cur.execute("INSERT INTO page_stat_data VALUES (2, 4, 1000, 100, 400)") # pre-1990 ignored
cur.execute("INSERT INTO page_stat_data VALUES (2, 5, ?, 0, 400)", (t2 + 1200,)) # 0 duration ignored

conn.commit()
conn.close()
`, longNotes, dRecent1.Unix(), dRecent2.Unix())
		buildTestSQLiteViaPython(t, script, dbPath)

		dbBytes, err := os.ReadFile(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := ParseKOReaderSQLite(dbBytes, nil, loc, now)
		if err != nil {
			t.Fatalf("ParseKOReaderSQLite failed: %v", err)
		}
		if payload.SourceID != "koreader" || payload.SourceName != "KOReader" {
			t.Fatalf("unexpected source metadata: %+v", payload)
		}
		// Book 1: 260*15 = 3900s on dRecent1, Book 2: 420s on dRecent2, Book 3: 1500s extra
		if payload.ExtraTotalSec != 1500 || payload.TotalSec != 3900+420+1500 {
			t.Fatalf("unexpected totals: total=%d extra=%d daily=%+v", payload.TotalSec, payload.ExtraTotalSec, payload.Daily)
		}
		if len(payload.Books) != 3 {
			t.Fatalf("expected 3 books (skipping 0s book), got %d: %+v", len(payload.Books), payload.Books)
		}
		b0 := payload.Books[0]
		if b0.Title != "三体" || b0.Author != "刘慈欣" || b0.SourceBookID != "ko_md5santi111" || b0.TotalSec != 3900 {
			t.Fatalf("unexpected book[0]: %+v", b0)
		}
		if b0.Daily[dRecent1.Format("20060102")] != 3900 {
			t.Fatalf("expected book[0] daily %s=3900, got %+v", dRecent1.Format("20060102"), b0.Daily)
		}
		if payload.Books[2].Title != "人类简史" || payload.Books[2].Author != "" || payload.Books[2].TotalSec != 420 {
			t.Fatalf("expected cleaned author '' and .azw3 stripped on book[2], got %+v", payload.Books[2])
		}
	})

	t.Run("WAL mode overlay reads uncheckpointed committed frames", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "statistics.sqlite3")
		script := fmt.Sprintf(`
import shutil, sqlite3, sys
p = sys.argv[1]
conn = sqlite3.connect(p)
conn.execute("CREATE TABLE book (id INTEGER PRIMARY KEY, title TEXT, authors TEXT, md5 TEXT, total_read_time INT)")
conn.execute("CREATE TABLE page_stat (id_book INT, page INT, start_time INT, duration INT)")
conn.execute("INSERT INTO book VALUES (1, '百年孤独', '马尔克斯', 'md5gabo', 0)")
conn.commit()
conn.execute("PRAGMA journal_mode=WAL")
conn.execute("PRAGMA wal_autocheckpoint=0")
conn.execute("INSERT INTO page_stat VALUES (1, 10, %d, 1800)")
conn.commit()
shutil.copy2(p, p + ".snap")
shutil.copy2(p + "-wal", p + "-wal.snap")
conn.close()
`, dRecent2.Unix())
		buildTestSQLiteViaPython(t, script, dbPath)

		dbBytes, err := os.ReadFile(dbPath + ".snap")
		if err != nil {
			t.Fatal(err)
		}
		walBytes, err := os.ReadFile(dbPath + "-wal.snap")
		if err != nil || len(walBytes) <= 32 {
			t.Fatalf("expected non-empty -wal file for test, err=%v len=%d", err, len(walBytes))
		}
		payload, err := ParseKOReaderSQLite(dbBytes, walBytes, loc, now)
		if err != nil {
			t.Fatalf("ParseKOReaderSQLite with WAL failed: %v", err)
		}
		if payload.TotalSec != 1800 || len(payload.Books) != 1 || payload.Books[0].Title != "百年孤独" {
			t.Fatalf("expected WAL row 1800s for 百年孤独, got %+v", payload)
		}
	})
}

func TestKOReaderImportHTTPFlowAndCoexistence(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTKOREADER01" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	now := time.Now()
	dRecent := now.AddDate(0, 0, -2)
	dWeRead := now.AddDate(0, 0, -20).Format("20060102")

	shelfJSON := `[
		{"id":"shelf_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub"},
		{"id":"shelf_alive","name":"活着","author":"余华","source":"local-book","bookUrl":"local://alive.epub"}
	]`
	setupKindleData(t, root, shelfJSON, "1 0\nyears\nbooks\n")

	app := newTestAppNoPin(root, 0, "usb", "Kindle", 0)
	h := app.routes()

	// 1. Before creating local DB: local check returns found=false
	code, locResp := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/koreader/local", nil)
	if code != 200 || locResp["found"] != false {
		t.Fatalf("expected found=false initially, got %d %+v", code, locResp)
	}

	// 2. First import WeRead to verify coexistence
	weReadJSON := fmt.Sprintf(`{
		"schema":"legadobox-reading-import-v1",
		"sourceId":"weread",
		"sourceName":"微信读书",
		"totalSec":3600,
		"daily":{"%s":3600},
		"books":[{"sourceBookId":"wr_1","title":"活着","author":"余华","totalSec":3600}]
	}`, dWeRead)
	code, wrPv := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"rawText": weReadJSON})
	if code != 200 {
		t.Fatalf("weread preview failed: %d", code)
	}
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":     wrPv["data"],
		"bindings": []map[string]any{{"sourceBookId": "wr_1", "target": "shelf:shelf_alive"}},
	})
	if code != 200 {
		t.Fatalf("weread apply failed: %d", code)
	}

	// 3. Create local KOReader statistics.sqlite3
	koDir := filepath.Join(root, "koreader", "settings")
	_ = os.MkdirAll(koDir, 0o755)
	koDBPath := filepath.Join(koDir, "statistics.sqlite3")
	script := fmt.Sprintf(`
import sqlite3, sys
conn = sqlite3.connect(sys.argv[1])
conn.execute("CREATE TABLE book (id INTEGER PRIMARY KEY, title TEXT, authors TEXT, md5 TEXT, total_read_time INT)")
conn.execute("CREATE TABLE page_stat_data (id_book INT, page INT, start_time INT, duration INT, total_pages INT)")
conn.execute("INSERT INTO book VALUES (1, '三体.epub', '刘慈欣', 'ko_santi_md5', 2400)")
conn.execute("INSERT INTO book VALUES (2, '悉达多', '赫尔曼·黑塞', 'ko_sidd_md5', 900)")
conn.execute("INSERT INTO book VALUES (3, '活着', '余华', 'ko_alive_md5', 600)")
conn.execute("INSERT INTO page_stat_data VALUES (1, 1, %d, 2400, 300)")
conn.execute("INSERT INTO page_stat_data VALUES (2, 1, %d, 900, 200)")
conn.execute("INSERT INTO page_stat_data VALUES (3, 1, %d, 600, 200)")
conn.commit()
conn.close()
`, dRecent.Unix(), dRecent.Unix(), dRecent.Unix())
	buildTestSQLiteViaPython(t, script, koDBPath)

	// 4. Local check now returns found=true
	code, locResp = doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/koreader/local", nil)
	if code != 200 || locResp["found"] != true || locResp["path"] != "koreader/settings/statistics.sqlite3" {
		t.Fatalf("expected found=true for local db, got %d %+v", code, locResp)
	}

	// 5. Local preview (and verify shelf_alive base duration reflects already-imported WeRead 3600s)
	code, koPv := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/koreader/preview", map[string]any{"useLocal": true})
	if code != 200 || koPv["ok"] != true {
		t.Fatalf("local preview failed: %d %+v", code, koPv)
	}
	var aliveMatchedOK bool
	for _, item := range koPv["books"].([]any) {
		bm := item.(map[string]any)
		if bm["title"] == "活着" {
			if bm["matchedBaseSec"] != float64(3600) {
				t.Fatalf("expected 活着 matchedBaseSec=3600 from WeRead, got %v", bm["matchedBaseSec"])
			}
			cands := bm["candidates"].([]any)
			if len(cands) == 0 || cands[0].(map[string]any)["mergedSec"] != float64(3600) {
				t.Fatalf("expected candidate mergedSec=3600, got %+v", cands)
			}
			aliveMatchedOK = true
		}
	}
	if !aliveMatchedOK {
		t.Fatalf("expected 活着 in KOReader preview books")
	}

	// 6. Multipart upload preview + invalid upload check
	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	fw, _ := mw.CreateFormFile("file", "statistics.sqlite3")
	rawDB, _ := os.ReadFile(koDBPath)
	_, _ = io.Copy(fw, bytes.NewReader(rawDB))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reading-import/koreader/preview", &bodyBuf)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("multipart koreader preview failed: %d %s", rec.Code, rec.Body.String())
	}

	// Invalid file upload -> 400
	var badBuf bytes.Buffer
	mwBad := multipart.NewWriter(&badBuf)
	fwBad, _ := mwBad.CreateFormFile("file", "not-a-db.sqlite3")
	_, _ = fwBad.Write([]byte("not sqlite data at all"))
	_ = mwBad.Close()
	badReq := httptest.NewRequest(http.MethodPost, "/api/reading-import/koreader/preview", &badBuf)
	badReq.RemoteAddr = "127.0.0.1:12345"
	badReq.Header.Set("Content-Type", mwBad.FormDataContentType())
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != 400 {
		t.Fatalf("expected 400 for non-sqlite file, got %d %s", badRec.Code, badRec.Body.String())
	}

	// 7. Apply KOReader import and verify coexistence + TopBooksRecent + reading-time-v2
	code, koApply := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data": koPv["data"],
	})
	if code != 200 || koApply["ok"] != true {
		t.Fatalf("koreader apply failed: %d %+v", code, koApply)
	}

	stats := ReadLegadoReadingStats(root, now)
	if stats.TotalSec != 3600+2400+900+600 {
		t.Fatalf("expected combined total 7500s (weread+koreader), got %d", stats.TotalSec)
	}
	if len(stats.TopBooksRecent) != 3 || stats.TopBooksRecent[0].Name != "三体" || stats.TopBooksRecent[0].RecentSec != 2400 ||
		stats.TopBooksRecent[2].Name != "活着" || stats.TopBooksRecent[2].TotalSec != 4200 || stats.TopBooksRecent[2].RecentSec != 600 {
		t.Fatalf("expected 3 KOReader/merged books in TopBooksRecent, got %+v", stats.TopBooksRecent)
	}

	code, status := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/status", nil)
	if code != 200 {
		t.Fatalf("status failed: %d", code)
	}
	srcs, _ := status["sources"].([]any)
	if len(srcs) != 2 {
		t.Fatalf("expected 2 sources (weread + koreader) coexisting, got %d", len(srcs))
	}
}
