package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func doReadingImportJSONReq(t *testing.T, handler http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = "127.0.0.1:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestReadingImportValidation(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{
			name:    "invalid schema",
			raw:     `{"schema":"other-v1","sourceId":"weread","totalSec":100}`,
			wantErr: "不支持的 schema",
		},
		{
			name:    "invalid sourceId",
			raw:     `{"schema":"legadobox-reading-import-v1","sourceId":"self","totalSec":100}`,
			wantErr: "无效的 sourceId",
		},
		{
			name:    "invalid calendar date",
			raw:     `{"schema":"legadobox-reading-import-v1","sourceId":"weread","daily":{"20260230":600}}`,
			wantErr: "非法日历日期",
		},
		{
			name:    "negative daily sec",
			raw:     `{"schema":"legadobox-reading-import-v1","sourceId":"weread","daily":{"20261201":-10}}`,
			wantErr: "不能为负数",
		},
		{
			name:    "daily exceeds 24h unit guard",
			raw:     `{"schema":"legadobox-reading-import-v1","sourceId":"weread","daily":{"20261201":3600000}}`,
			wantErr: "超过单日 24 小时上限",
		},
		{
			name:    "totalSec exceeds max limit",
			raw:     fmt.Sprintf(`{"schema":"legadobox-reading-import-v1","sourceId":"weread","totalSec":%d}`, int64(maxAllTotalSecLimit)+1),
			wantErr: "超出合理上限",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAndValidateReadingImport([]byte(tc.raw))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}

	// Valid payload wrapped in UTF-8 BOM + prose + markdown code fence
	fenced := "\xef\xbb\xbf下面是为你导出的数据：\n```json\n" +
		`{"schema":"legadobox-reading-import-v1","sourceId":"WeRead","totalSec":7200,"daily":{"20261201":3600},"books":[{"sourceBookId":"b1","title":"三体\n","author":"刘慈欣","totalSec":3600}]}` +
		"\n```\n请保存使用。"
	parsed, err := ParseAndValidateReadingImport([]byte(fenced))
	if err != nil {
		t.Fatalf("unexpected error parsing fenced JSON: %v", err)
	}
	if parsed.SourceID != "weread" || parsed.SourceName != "微信读书" {
		t.Fatalf("unexpected normalized source: %+v", parsed)
	}
	if parsed.TotalSec != 7200 || parsed.ExtraTotalSec != 3600 || parsed.Daily["20261201"] != 3600 {
		t.Fatalf("unexpected duration inference: %+v", parsed)
	}
	if len(parsed.Books) != 1 || parsed.Books[0].Title != "三体" {
		t.Fatalf("unexpected cleaned books: %+v", parsed.Books)
	}
}

func TestReadingImportApplyMergeAndLocalPreservation(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTIMPORT001" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelfJSON := `[
		{"id":"id_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub","lastOpened":200},
		{"id":"id_hist","name":"历史的温度（6本套装）","author":"张玮","source":"local-book","bookUrl":"local://history.epub","lastOpened":100}
	]`
	v2Initial := "1 2400\n20261205 1500\n20261208 900\nyears\n2026 2400\nbooks\nid_santi 1500 \"三体\"\t20261205:1500\nid_hist 900 \"历史的温度（6本套装）\"\t20261208:900\n"
	setupKindleData(t, root, shelfJSON, v2Initial)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleKT6", 0)
	h := app.routes()

	sampleRaw := `{
		"schema": "legadobox-reading-import-v1",
		"sourceId": "weread",
		"sourceName": "微信读书",
		"totalSec": 10000,
		"extraTotalSec": 2000,
		"daily": {"20261101": 5000, "20261205": 1000, "20261207": 2000},
		"books": [
			{"sourceBookId": "3300061190", "title": "三体", "author": "刘慈欣", "totalSec": 3000},
			{"sourceBookId": "3300210401", "title": "历史的温度", "author": "张玮", "totalSec": 2000},
			{"sourceBookId": "22781912", "title": "原则", "author": "瑞·达利欧", "totalSec": 4000}
		]
	}`

	code, prev := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"rawText": sampleRaw})
	if code != http.StatusOK {
		t.Fatalf("preview failed (%d): %v", code, prev)
	}
	rawBooks := prev["books"].([]any)
	if len(rawBooks) != 3 {
		t.Fatalf("expected 3 preview books, got %d", len(rawBooks))
	}
	b0 := rawBooks[0].(map[string]any)
	b1 := rawBooks[1].(map[string]any)
	b2 := rawBooks[2].(map[string]any)
	if b0["matchType"] != "exact" || b0["target"] != "shelf:id_santi" || int64(b0["matchedBaseSec"].(float64)) != 1500 {
		t.Fatalf("unexpected match for 三体: %v", b0)
	}
	if b1["matchType"] != "fuzzy" || b1["target"] != "shelf:id_hist" || int64(b1["matchedBaseSec"].(float64)) != 900 {
		t.Fatalf("unexpected match for 历史的温度: %v", b1)
	}
	if b2["matchType"] != "standalone" || b2["target"] != "standalone" {
		t.Fatalf("unexpected match for 原则: %v", b2)
	}

	// Apply full import
	code, appRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         prev["data"],
		"includeExtra": true,
		"cutoffDate":   "",
		"bindings": []map[string]string{
			{"sourceBookId": "3300061190", "target": "shelf:id_santi"},
			{"sourceBookId": "3300210401", "target": "shelf:id_hist"},
			{"sourceBookId": "22781912", "target": "standalone"},
		},
	})
	if code != http.StatusOK || appRes["flushed"] != true {
		t.Fatalf("apply failed (%d): %v", code, appRes)
	}

	// Verify merged reading-time-v2 on disk: 2400 + 10000 = 12400
	st := ReadLegadoReadingStats(root, time.Now())
	if st.TotalSec != 12400 {
		t.Fatalf("expected total 12400s, got %d", st.TotalSec)
	}
	bookSecs := map[string]int64{}
	for _, b := range st.Books {
		bookSecs[b.Name] = b.TotalSec
	}
	if bookSecs["三体"] != 4500 || bookSecs["历史的温度（6本套装）"] != 2900 || bookSecs["原则"] != 4000 {
		t.Fatalf("unexpected merged book totals: %v", bookSecs)
	}

	// Simulate subsequent Kindle local reading (+120s on 20261209 for 三体)
	v2Path := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-v2")
	v2Bytes, err := os.ReadFile(v2Path)
	if err != nil {
		t.Fatal(err)
	}
	doc, ok := ParseReadingTimeV2Full(v2Bytes)
	if !ok {
		t.Fatal("failed to parse merged reading-time-v2")
	}
	doc.TotalSec += 120
	doc.Daily["20261209"] += 120
	doc.Books["id_santi"].TotalSec += 120
	doc.Books["id_santi"].Daily["20261209"] += 120
	if err := os.WriteFile(v2Path, FormatReadingTimeV2(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}

	// Re-import same sourceId with cutoffDate=2026-12-06 and includeExtra=false -> should replace cleanly, NOT stack!
	code, appRes2 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         prev["data"],
		"includeExtra": false,
		"cutoffDate":   "2026-12-06",
		"bindings": []map[string]string{
			{"sourceBookId": "3300061190", "target": "shelf:id_santi"},
			{"sourceBookId": "3300210401", "target": "shelf:id_hist"},
			{"sourceBookId": "22781912", "target": "standalone"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("re-import failed (%d): %v", code, appRes2)
	}
	// Local = 2400 + 120 = 2520; WeRead with cutoff < 20261206 & no extra = 5000 + 1000 = 6000; Total = 8520
	st2 := ReadLegadoReadingStats(root, time.Now())
	if st2.TotalSec != 8520 {
		t.Fatalf("expected 8520s after idempotent re-import (preserving +120s local), got %d", st2.TotalSec)
	}
}

func TestReadingImportRematchNewShelfBookAndRemove(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTREMATCH02" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelf1 := `[{"id":"id_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub"}]`
	v2Initial := "1 1000\n20261208 1000\nyears\n2026 1000\nbooks\nid_santi 1000 \"三体\"\t20261208:1000\n"
	setupKindleData(t, root, shelf1, v2Initial)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleKT6", 0)
	h := app.routes()

	// Import WeRead with standalone book 原则
	importPayload := map[string]any{
		"data": map[string]any{
			"schema":        "legadobox-reading-import-v1",
			"sourceId":      "weread",
			"sourceName":    "微信读书",
			"totalSec":      5000,
			"extraTotalSec": 1000,
			"daily":         map[string]int64{"20261110": 4000},
			"books": []map[string]any{
				{"sourceBookId": "22781912", "title": "原则", "author": "瑞·达利欧", "totalSec": 4000},
			},
		},
		"includeExtra": true,
	}
	code, res := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", importPayload)
	if code != http.StatusOK {
		t.Fatalf("apply failed (%d): %v", code, res)
	}

	// Initially no rematchable books
	_, stResp0 := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/status", nil)
	if int(stResp0["totalRematchable"].(float64)) != 0 {
		t.Fatalf("expected 0 rematchable before adding 原则, got %v", stResp0["totalRematchable"])
	}

	// Add 原则 to shelf later
	shelf2 := `[
		{"id":"id_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub"},
		{"id":"id_principles","name":"原则","author":"瑞·达利欧","source":"local-book","bookUrl":"local://principles.epub"}
	]`
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	if err := os.WriteFile(shelfPath, []byte(shelf2), 0o644); err != nil {
		t.Fatal(err)
	}

	_, stResp1 := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/status", nil)
	if int(stResp1["totalRematchable"].(float64)) != 1 {
		t.Fatalf("expected 1 rematchable after adding 原则, got %v", stResp1["totalRematchable"])
	}

	beforeRematchTotal := ReadLegadoReadingStats(root, time.Now()).TotalSec

	// Rematch 原则 -> shelf:id_principles
	code, rmRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/rematch", map[string]any{
		"sourceId": "weread",
		"bindings": []map[string]string{
			{"sourceBookId": "22781912", "target": "shelf:id_principles"},
		},
	})
	if code != http.StatusOK || int(rmRes["changedCount"].(float64)) != 1 {
		t.Fatalf("rematch failed (%d): %v", code, rmRes)
	}

	afterStats := ReadLegadoReadingStats(root, time.Now())
	if afterStats.TotalSec != beforeRematchTotal {
		t.Fatalf("total duration changed after rematch! before=%d after=%d", beforeRematchTotal, afterStats.TotalSec)
	}
	foundShelfPrinciples := false
	for _, b := range afterStats.Books {
		if b.ID == "id_principles" && b.InShelf && b.TotalSec == 4000 {
			foundShelfPrinciples = true
		}
	}
	if !foundShelfPrinciples {
		t.Fatalf("expected id_principles merged in shelf with 4000s, got %+v", afterStats.Books)
	}

	// Simulate user reading 原则 locally for +300s after rematch
	v2Path := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-v2")
	b, _ := os.ReadFile(v2Path)
	doc, _ := ParseReadingTimeV2Full(b)
	doc.TotalSec += 300
	doc.Daily["20261209"] += 300
	doc.Books["id_principles"].TotalSec += 300
	doc.Books["id_principles"].Daily["20261209"] += 300
	if err := os.WriteFile(v2Path, FormatReadingTimeV2(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	// Remove WeRead source -> local 1000s + post-import 300s = 1300s must be preserved
	code, remRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/remove", map[string]any{"sourceId": "weread"})
	if code != http.StatusOK {
		t.Fatalf("remove failed (%d): %v", code, remRes)
	}
	finalStats := ReadLegadoReadingStats(root, time.Now())
	if finalStats.TotalSec != 1300 {
		t.Fatalf("expected 1300s preserved after removing WeRead, got %d", finalStats.TotalSec)
	}
}

func TestReadingImportRollbackAndRunningGuard(t *testing.T) {
	origRunning := isLegadoRunningFn
	running := false
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTROLLBACK3" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelf := `[{"id":"id_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub"}]`
	v2Initial := "1 1200\n20261208 1200\nyears\n2026 1200\nbooks\nid_santi 1200 \"三体\"\t20261208:1200\n"
	setupKindleData(t, root, shelf, v2Initial)

	v2Path := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-v2")
	origBytes, err := os.ReadFile(v2Path)
	if err != nil {
		t.Fatal(err)
	}

	app := newTestAppNoPin(root, 9527, "daemon", "KindleKT6", 0)
	h := app.routes()

	// Apply while kindle-legado IS running -> pendingFlush=true, disk untouched
	running = true
	code, appRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data": map[string]any{
			"schema":   "legadobox-reading-import-v1",
			"sourceId": "weread",
			"totalSec": 3600,
			"daily":    map[string]int64{"20261101": 3600},
		},
		"includeExtra": true,
	})
	if code != http.StatusOK || appRes["pendingFlush"] != true || appRes["flushed"] != false {
		t.Fatalf("expected pendingFlush=true while running, got code=%d res=%v", code, appRes)
	}
	diskWhileRunning, _ := os.ReadFile(v2Path)
	if !bytes.Equal(diskWhileRunning, origBytes) {
		t.Fatalf("expected disk reading-time-v2 untouched while kindle-legado running")
	}

	// Backup ID from response
	backupObj := appRes["backup"].(map[string]any)
	backupID := backupObj["id"].(string)

	// Attempt rollback while running -> must reject with 409 Conflict
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/rollback", map[string]any{"backupId": backupID})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for rollback while running, got %d", code)
	}

	// Stop kindle-legado and flush pending import
	running = false
	didFlush, err := app.FlushPendingReadingTime()
	if err != nil || !didFlush {
		t.Fatalf("FlushPendingReadingTime failed: didFlush=%v err=%v", didFlush, err)
	}
	if st := ReadLegadoReadingStats(root, time.Now()); st.TotalSec != 4800 {
		t.Fatalf("expected flushed total 4800s, got %d", st.TotalSec)
	}

	// Rollback -> restores exact pre-import reading-time-v2 bytes
	code, rbRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/rollback", map[string]any{"backupId": backupID})
	if code != http.StatusOK {
		t.Fatalf("rollback failed (%d): %v", code, rbRes)
	}
	restoredBytes, err := os.ReadFile(v2Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restoredBytes, origBytes) {
		t.Fatalf("restored reading-time-v2 differs from original!\nwant:\n%s\ngot:\n%s", string(origBytes), string(restoredBytes))
	}
	rbStatus := rbRes["status"].(map[string]any)
	if len(rbStatus["sources"].([]any)) != 0 {
		t.Fatalf("expected 0 external sources after rollback, got %v", rbStatus["sources"])
	}
	if len(rbStatus["backups"].([]any)) != 2 {
		t.Fatalf("expected 2 backups after apply+rollback, got %d", len(rbStatus["backups"].([]any)))
	}

	// Trigger a 3rd snapshot via apply -> snapshot retention must cap at 2
	code, appRes2 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data": map[string]any{
			"schema":   "legadobox-reading-import-v1",
			"sourceId": "weread",
			"totalSec": 1800,
			"daily":    map[string]int64{"20261102": 1800},
		},
		"includeExtra": true,
	})
	if code != http.StatusOK {
		t.Fatalf("2nd apply failed (%d): %v", code, appRes2)
	}
	st2 := appRes2["status"].(map[string]any)
	backups2 := st2["backups"].([]any)
	if len(backups2) != 2 {
		t.Fatalf("expected backups pruned to max 2, got %d", len(backups2))
	}

	// Delete snapshot validation & removal
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/delete-backup", map[string]any{"backupId": "../bad"})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid backupId, got %d", code)
	}
	delID := backups2[0].(map[string]any)["id"].(string)
	code, delRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/delete-backup", map[string]any{"backupId": delID})
	if code != http.StatusOK {
		t.Fatalf("delete-backup failed (%d): %v", code, delRes)
	}
	delStatus := delRes["status"].(map[string]any)
	if len(delStatus["backups"].([]any)) != 1 {
		t.Fatalf("expected 1 backup remaining after delete, got %d", len(delStatus["backups"].([]any)))
	}
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/delete-backup", map[string]any{"backupId": delID})
	if code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting removed backupId, got %d", code)
	}
}

func TestReadingImportMultiEditionMergeAndSkipKeepsTotal(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTMULTIED04" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelf := `[{"id":"id_zuif","name":"罪与罚 (名著名译丛书)","author":"[俄]陀思妥耶夫斯基","source":"local-book","bookUrl":"local://zuif.epub"}]`
	v2Initial := "1 600\n20261208 600\nyears\n2026 600\nbooks\nid_zuif 600 \"罪与罚 (名著名译丛书)\"\t20261208:600\n"
	setupKindleData(t, root, shelf, v2Initial)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleKT6", 0)
	h := app.routes()

	raw := `{
		"schema": "legadobox-reading-import-v1",
		"sourceId": "weread",
		"sourceName": "微信读书",
		"totalSec": 120000,
		"extraTotalSec": 20000,
		"daily": {"20261101": 50000, "20261102": 50000},
		"books": [
			{"sourceBookId": "z1", "title": "罪与罚", "author": "[俄]陀思妥耶夫斯基", "totalSec": 85260},
			{"sourceBookId": "z2", "title": "罪与罚（译文名著精选）", "author": "[俄罗斯]陀思妥耶夫斯基", "totalSec": 1800},
			{"sourceBookId": "b1", "title": "白鹿原", "author": "陈忠实", "totalSec": 64740},
			{"sourceBookId": "w1", "title": "战争与和平", "author": "[俄]列夫·托尔斯泰", "totalSec": 5000},
			{"sourceBookId": "w2", "title": "战争与和平（全四册）", "author": "[俄罗斯]列夫·托尔斯泰", "totalSec": 1200}
		]
	}`

	code, prev := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"rawText": raw})
	if code != http.StatusOK {
		t.Fatalf("preview failed (%d): %v", code, prev)
	}
	books := prev["books"].([]any)
	if len(books) != 3 {
		t.Fatalf("expected 3 consolidated preview books, got %d: %v", len(books), books)
	}

	bZuif := books[0].(map[string]any)
	bBailu := books[1].(map[string]any)
	bWar := books[2].(map[string]any)

	if int(bZuif["editionCount"].(float64)) != 2 || int64(bZuif["totalSec"].(float64)) != 87060 {
		t.Fatalf("expected merged 罪与罚 editionCount=2 totalSec=87060, got %v", bZuif)
	}
	if bZuif["target"] != "shelf:id_zuif" {
		t.Fatalf("expected 罪与罚 matched to shelf:id_zuif, got %v", bZuif["target"])
	}
	zuifCands, _ := bZuif["candidates"].([]any)
	if len(zuifCands) == 0 {
		t.Fatalf("expected non-empty backend candidates for 罪与罚")
	}

	if bBailu["target"] != "standalone" {
		t.Fatalf("expected 白鹿原 standalone, got %v", bBailu["target"])
	}
	if cands, exists := bBailu["candidates"]; exists && len(cands.([]any)) > 0 {
		t.Fatalf("expected empty backend candidates for 白鹿原, got %v", cands)
	}

	if int(bWar["editionCount"].(float64)) != 2 || int64(bWar["totalSec"].(float64)) != 6200 {
		t.Fatalf("expected merged 战争与和平 editionCount=2 totalSec=6200, got %v", bWar)
	}

	code, appRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         prev["data"],
		"includeExtra": true,
		"bindings": []map[string]string{
			{"sourceBookId": bZuif["sourceBookId"].(string), "target": "shelf:id_zuif"},
			{"sourceBookId": "b1", "target": "skip"},
			{"sourceBookId": bWar["sourceBookId"].(string), "target": "standalone"},
		},
	})
	if code != http.StatusOK || appRes["flushed"] != true {
		t.Fatalf("apply failed (%d): %v", code, appRes)
	}

	st := ReadLegadoReadingStats(root, time.Now())
	if st.TotalSec != 120600 {
		t.Fatalf("expected total 120600s unchanged when skipping 白鹿原, got %d", st.TotalSec)
	}
	foundZuif := int64(0)
	foundWar := int64(0)
	foundBailu := false
	for _, b := range st.Books {
		switch b.ID {
		case "id_zuif":
			foundZuif = b.TotalSec
		default:
			if b.Name == "战争与和平" {
				foundWar = b.TotalSec
			}
			if b.Name == "白鹿原" {
				foundBailu = true
			}
		}
	}
	if foundZuif != 87660 || foundWar != 6200 || foundBailu {
		t.Fatalf("unexpected books after apply: zuif=%d war=%d bailu=%v books=%+v", foundZuif, foundWar, foundBailu, st.Books)
	}

	// Status should preserve editionCount and populate live candidates on standalone entries
	_, stResp := doReadingImportJSONReq(t, h, http.MethodGet, "/api/reading-import/status", nil)
	srcs := stResp["sources"].([]any)
	src0 := srcs[0].(map[string]any)
	srcBooks := src0["books"].([]any)
	if len(srcBooks) != 3 {
		t.Fatalf("expected 3 stored books in status, got %d", len(srcBooks))
	}
	// Verify reading-imports.json did NOT persist candidates on disk
	importsRaw, err := os.ReadFile(readingImportsPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(importsRaw), `"candidates"`) {
		t.Fatalf("reading-imports.json should not persist transient candidates: %s", string(importsRaw))
	}
}

func TestReadingStatsMergeDuplicateNames(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	d1 := now.AddDate(0, 0, -1).Format("20060102")
	d0 := now.Format("20060102")
	yCur := now.Year()

	shelf := `[
		{"id":"id_santi_active","name":"三体","author":"刘慈欣","coverFile":"santi.jpg","source":"local-book","bookUrl":"local://santi.epub"},
		{"id":"id_same1","name":"同名异作","author":"作者甲","source":"local-book","bookUrl":"local://same1.epub"},
		{"id":"id_same2","name":"同名异作","author":"作者乙","source":"local-book","bookUrl":"local://same2.epub"}
	]`
	v2 := fmt.Sprintf(
		"1 5000\n%s 2005\n%s 2995\nyears\n%d 5000\nbooks\n"+
			"yun_old1 5 \"云飘遥\"\t%s:5\n"+
			"yun_old2 5 \"云飘遥\"\t%s:5\n"+
			"santi_old 1200 \"三体\"\t%s:1200\n"+
			"id_santi_active 800 \"三体\"\t%s:800\n"+
			"id_same1 100 \"同名异作\"\t%s:100\n"+
			"id_same2 200 \"同名异作\"\t%s:200\n",
		d1, d0, yCur, d1, d0, d1, d0, d0, d0,
	)
	setupKindleData(t, root, shelf, v2)
	coversDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers")
	_ = os.MkdirAll(coversDir, 0o755)
	_ = os.WriteFile(filepath.Join(coversDir, "santi.jpg"), []byte("img"), 0o644)

	st := ReadLegadoReadingStats(root, now)
	if len(st.Books) != 4 || len(st.TopBooksTotal) != 4 || len(st.TopBooksRecent) != 4 {
		t.Fatalf("expected 4 merged books in Books/TopBooksTotal/TopBooksRecent, got %d/%d/%d: %+v",
			len(st.Books), len(st.TopBooksTotal), len(st.TopBooksRecent), st.Books)
	}

	byNameCount := map[string]int{}
	var yun, santi *ReadingBookStat
	for i := range st.TopBooksTotal {
		b := &st.TopBooksTotal[i]
		byNameCount[b.Name]++
		if b.Name == "云飘遥" {
			yun = b
		}
		if b.Name == "三体" {
			santi = b
		}
	}
	if byNameCount["云飘遥"] != 1 || yun == nil || yun.TotalSec != 10 || yun.RecentSec != 10 || len(yun.Daily) != 2 {
		t.Fatalf("expected merged 云飘遥 total=10 recent=10 2 days, got count=%d book=%+v", byNameCount["云飘遥"], yun)
	}
	if byNameCount["三体"] != 1 || santi == nil || !santi.InShelf || santi.ID != "id_santi_active" || santi.CoverFile != "santi.jpg" || santi.TotalSec != 2000 || santi.RecentSec != 2000 || len(santi.Daily) != 2 {
		t.Fatalf("expected merged shelf 三体 total=2000 recent=2000 id=id_santi_active, got count=%d book=%+v", byNameCount["三体"], santi)
	}
	if byNameCount["同名异作"] != 2 {
		t.Fatalf("expected same-title different-author books kept separate, got %d", byNameCount["同名异作"])
	}
}

func TestReadingImportBookDailySupport(t *testing.T) {
	now := time.Now()
	dOld := now.AddDate(0, 0, -40).Format("20060102")
	dRecent1 := now.AddDate(0, 0, -3).Format("20060102")
	dRecent2 := now.AddDate(0, 0, -1).Format("20060102")
	dCut := now.AddDate(0, 0, -1).Format("2006-01-02")

	// Validation error cases for books[].daily
	badCases := []struct {
		name    string
		payload ReadingImportPayload
		wantErr string
	}{
		{
			name: "invalid book daily key",
			payload: ReadingImportPayload{
				Schema:   readingImportSchemaV1,
				SourceID: "koreader",
				Daily:    map[string]int64{dRecent1: 100},
				Books: []ReadingImportBookInput{
					{SourceBookID: "b1", Title: "A", TotalSec: 100, Daily: map[string]int64{"2026-01-01": 100}},
				},
			},
			wantErr: "无效日期键",
		},
		{
			name: "book daily exceeds 86400",
			payload: ReadingImportPayload{
				Schema:   readingImportSchemaV1,
				SourceID: "koreader",
				Daily:    map[string]int64{dRecent1: 100},
				Books: []ReadingImportBookInput{
					{SourceBookID: "b1", Title: "A", TotalSec: 90000, Daily: map[string]int64{dRecent1: 90000}},
				},
			},
			wantErr: "超过单日 24 小时上限",
		},
		{
			name: "book daily sum greater than totalSec",
			payload: ReadingImportPayload{
				Schema:   readingImportSchemaV1,
				SourceID: "koreader",
				Daily:    map[string]int64{dRecent1: 500},
				Books: []ReadingImportBookInput{
					{SourceBookID: "b1", Title: "A", TotalSec: 100, Daily: map[string]int64{dRecent1: 200}},
				},
			},
			wantErr: "按日时长之和",
		},
	}
	for _, tc := range badCases {
		if _, err := ValidateReadingImportPayload(tc.payload); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: expected error containing %q, got %v", tc.name, tc.wantErr, err)
		}
	}

	// Valid multi-edition consolidation + auto totalSec
	validated, err := ValidateReadingImportPayload(ReadingImportPayload{
		Schema:     readingImportSchemaV1,
		SourceID:   "koreader",
		SourceName: "KOReader",
		Daily:      map[string]int64{dOld: 600, dRecent1: 1200, dRecent2: 900},
		Books: []ReadingImportBookInput{
			{
				SourceBookID: "ed1",
				Title:        "卡拉马佐夫兄弟",
				Author:       "[俄] 陀思妥耶夫斯基",
				TotalSec:     0, // auto-derived from Daily
				Daily:        map[string]int64{dOld: 600, dRecent1: 700},
			},
			{
				SourceBookID: "ed2",
				Title:        "卡拉马佐夫兄弟（精装）",
				Author:       "陀思妥耶夫斯基",
				TotalSec:     1400, // 500 daily + 900 extra
				Daily:        map[string]int64{dRecent1: 500, dRecent2: 900},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if len(validated.Books) != 1 || validated.Books[0].TotalSec != 2700 {
		t.Fatalf("expected consolidated book total=2700, got %+v", validated.Books)
	}
	if validated.Books[0].Daily[dRecent1] != 1200 || validated.Books[0].Daily[dRecent2] != 900 {
		t.Fatalf("expected merged book daily, got %+v", validated.Books[0].Daily)
	}

	// End-to-end apply with cutoffDate excluding dRecent2, keeping dOld and dRecent1
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTDAILY001" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	setupKindleData(t, root, `[{"id":"k1","name":"卡拉马佐夫兄弟","author":"陀思妥耶夫斯基","source":"local-book","bookUrl":"local://karamazov.epub"}]`, "1 0\nyears\nbooks\n")
	app := newTestAppNoPin(root, 0, "usb", "Kindle", 0)
	h := app.routes()

	code, pv := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"data": validated})
	if code != 200 {
		t.Fatalf("preview failed: %d %+v", code, pv)
	}

	code, ap := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         pv["data"],
		"includeExtra": false,
		"cutoffDate":   dCut,
		"bindings": []map[string]any{
			{"sourceBookId": validated.Books[0].SourceBookID, "target": "shelf:k1"},
		},
	})
	if code != 200 || ap["ok"] != true {
		t.Fatalf("apply failed: %d %+v", code, ap)
	}

	stats := ReadLegadoReadingStats(root, now)
	if len(stats.TopBooksRecent) != 1 || stats.TopBooksRecent[0].Name != "卡拉马佐夫兄弟" || stats.TopBooksRecent[0].RecentSec != 1200 {
		t.Fatalf("expected imported book recentSec=1200 in TopBooksRecent, got %+v", stats.TopBooksRecent)
	}
	if len(stats.Books) != 1 || len(stats.Books[0].Daily) != 2 {
		t.Fatalf("expected 2 daily buckets on stats.Books[0] after cutoff, got %+v", stats.Books)
	}
}

func TestReadingImportExportRoundTrip(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTEXPORT01" }
	defer func() { deviceSerialFn = origSerial }()

	// 1. Empty state returns 400
	emptyRoot := t.TempDir()
	setupKindleData(t, emptyRoot, `[]`, "1 0\nyears\nbooks\n")
	emptyApp := newTestAppNoPin(emptyRoot, 0, "usb", "Kindle", 0)
	eh := emptyApp.routes()
	emptyReq := httptest.NewRequest(http.MethodGet, "/api/reading-import/export", nil)
	emptyReq.RemoteAddr = "127.0.0.1:12345"
	emptyRec := httptest.NewRecorder()
	eh.ServeHTTP(emptyRec, emptyReq)
	if emptyRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty export, got %d %s", emptyRec.Code, emptyRec.Body.String())
	}

	// 2. Populated local + external data round-trips cleanly
	root := t.TempDir()
	now := time.Now()
	dLocal := now.AddDate(0, 0, -2).Format("20060102")
	dExt := now.AddDate(0, 0, -10).Format("20060102")
	yCur := now.Year()

	shelfJSON := `[{"id":"k1","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub"}]`
	v2 := fmt.Sprintf("1 1200\n%s 1200\nyears\n%d 1200\nbooks\nk1 1200 \"三体\"\t%s:1200\n", dLocal, yCur, dLocal)
	setupKindleData(t, root, shelfJSON, v2)

	app := newTestAppNoPin(root, 0, "usb", "Kindle", 0)
	h := app.routes()

	extPayload := ReadingImportPayload{
		Schema:        readingImportSchemaV1,
		SourceID:      "weread",
		SourceName:    "微信读书",
		TotalSec:      5400,
		ExtraTotalSec: 1800,
		Daily:         map[string]int64{dExt: 3600},
		Books: []ReadingImportBookInput{
			{SourceBookID: "wr_santi", Title: "三体", Author: "刘慈欣", TotalSec: 1800},
			{SourceBookID: "wr_alone", Title: "白鹿原", Author: "陈忠实", TotalSec: 2400},
		},
	}
	code, pv := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"data": extPayload})
	if code != 200 {
		t.Fatalf("preview failed: %d", code)
	}
	code, _ = doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         pv["data"],
		"includeExtra": true,
	})
	if code != 200 {
		t.Fatalf("apply failed: %d", code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/reading-import/export", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on export, got %d %s", rec.Code, rec.Body.String())
	}
	disp := rec.Header().Get("Content-Disposition")
	if !strings.Contains(disp, "legadobox-reading-") || !strings.Contains(disp, ".json") {
		t.Fatalf("unexpected Content-Disposition: %q", disp)
	}

	exported, err := ParseAndValidateReadingImport(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("exported JSON failed schema validation: %v\n%s", err, rec.Body.String())
	}
	if exported.SourceID != "legadobox-backup" || exported.TotalSec != 6600 || exported.ExtraTotalSec != 1800 {
		t.Fatalf("unexpected exported totals: %+v", exported)
	}
	if exported.Daily[dLocal] != 1200 || exported.Daily[dExt] != 3600 {
		t.Fatalf("unexpected exported daily: %+v", exported.Daily)
	}
	if len(exported.Books) != 2 {
		t.Fatalf("expected 2 exported books, got %+v", exported.Books)
	}
	byTitle := map[string]ReadingImportBookInput{}
	for _, b := range exported.Books {
		byTitle[b.Title] = b
	}
	if byTitle["三体"].TotalSec != 3000 || byTitle["三体"].Author != "刘慈欣" || byTitle["三体"].Daily[dLocal] != 1200 {
		t.Fatalf("unexpected exported shelf book 三体: %+v", byTitle["三体"])
	}
	if byTitle["白鹿原"].TotalSec != 2400 || byTitle["白鹿原"].Author != "陈忠实" {
		t.Fatalf("unexpected exported standalone book 白鹿原: %+v", byTitle["白鹿原"])
	}

	// 3. Re-submit exported JSON text directly to /api/reading-import/preview
	code, pv2 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"rawText": rec.Body.String()})
	if code != 200 || pv2["ok"] != true {
		t.Fatalf("round-trip preview failed: %d %+v", code, pv2)
	}
}

func TestReadingImportYearlyAndReimportBindings(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001YEARLY001" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelfJSON := `[
		{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1","name":"卡拉马佐夫兄弟","author":"陀思妥耶夫斯基","source":"local-book","bookUrl":"local://k.epub","lastOpened":200},
		{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb2","name":"罪与罚 (名著名译丛书)","author":"陀思妥耶夫斯基","source":"local-book","bookUrl":"local://z.epub","lastOpened":100}
	]`
	v2Initial := "1 3600\n20261208 3600\nyears\n2026 3600\nbooks\naaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1 3600 \"卡拉马佐夫兄弟\"\t20261208:3600\n"
	setupKindleData(t, root, shelfJSON, v2Initial)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleKT6", 0)
	h := app.routes()

	// 1. First import: includes multi-edition merge summing yearly, yearly > totalSec clamping, bound shelf book, standalone, and skip.
	raw1 := `{
		"schema": "legadobox-reading-import-v1",
		"sourceId": "weread",
		"sourceName": "微信读书",
		"totalSec": 20000,
		"extraTotalSec": 16400,
		"daily": {"20261201": 3600},
		"books": [
			{"sourceBookId": "wr_k", "title": "卡拉马佐夫兄弟", "author": "陀思妥耶夫斯基", "totalSec": 5000, "yearly": {"2026": 5200}},
			{"sourceBookId": "wr_z1", "title": "罪与罚", "author": "陀思妥耶夫斯基", "totalSec": 4000, "yearly": {"2026": 3000}},
			{"sourceBookId": "wr_z2", "title": "罪与罚（新版）", "author": "陀思妥耶夫斯基", "totalSec": 1000, "yearly": {"2026": 1000}},
			{"sourceBookId": "wr_solo", "title": "基督山伯爵", "author": "大仲马", "totalSec": 9000, "yearly": {"2026": 8000, "2025": 1000}},
			{"sourceBookId": "wr_skip", "title": "跳过测试书", "author": "甲", "totalSec": 1200, "yearly": {"2026": 1200}}
		]
	}`
	code, pv1 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"rawText": raw1})
	if code != 200 || pv1["ok"] != true {
		t.Fatalf("first preview failed: %d %+v", code, pv1)
	}
	if pv1["isReimport"] != false {
		t.Fatalf("expected isReimport=false on first preview, got %+v", pv1["isReimport"])
	}
	var pvData1 ReadingImportPayload
	bData1, _ := json.Marshal(pv1["data"])
	if err := json.Unmarshal(bData1, &pvData1); err != nil {
		t.Fatalf("decode pv1 data: %v", err)
	}

	code, ap1 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         pvData1,
		"includeExtra": true,
		"bindings": []map[string]string{
			{"sourceBookId": "wr_k", "target": "shelf:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1"},
			{"sourceBookId": "wr_z1", "target": "shelf:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb2"},
			{"sourceBookId": "wr_solo", "target": "standalone"},
			{"sourceBookId": "wr_skip", "target": "skip"},
		},
	})
	if code != 200 || ap1["ok"] != true {
		t.Fatalf("first apply failed: %d %+v", code, ap1)
	}

	now := time.Date(2026, 12, 9, 17, 30, 0, 0, time.Local)
	stats, _, _ := app.getMergedReadingStats(now)
	if len(stats.Daily) != 2 {
		t.Fatalf("expected strictly 2 dated days (no fake dates added), got %+v", stats.Daily)
	}
	v2Disk, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-v2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateKindleLegadoReadingTimeV2(v2Disk); err != nil {
		t.Fatalf("reading-time-v2 validation failed: %v", err)
	}

	byName := map[string]ReadingBookStat{}
	for _, b := range stats.Books {
		byName[b.Name] = b
	}
	if bk := byName["卡拉马佐夫兄弟"]; bk.YearSec != 8800 || bk.TotalSec != 8800 {
		t.Fatalf("expected 卡拉马佐夫兄弟 YearSec=8800 TotalSec=8800 (3600 local + 5200 clamped), got %+v", bk)
	}
	if bk := byName["罪与罚 (名著名译丛书)"]; bk.YearSec != 4000 || bk.TotalSec != 5000 {
		t.Fatalf("expected 罪与罚 merged YearSec=4000 TotalSec=5000, got %+v", bk)
	}
	if bk := byName["基督山伯爵"]; bk.YearSec != 8000 || bk.TotalSec != 9000 {
		t.Fatalf("expected 基督山伯爵 standalone YearSec=8000 TotalSec=9000, got %+v", bk)
	}
	if _, hasSkipped := byName["跳过测试书"]; hasSkipped {
		t.Fatalf("expected skipped book excluded from stats")
	}

	topYear := selectPulseTopBooks(stats.Books, "year", 3)
	if len(topYear) != 3 || topYear[0].name != "卡拉马佐夫兄弟" || topYear[0].sec != 8800 ||
		topYear[1].name != "基督山伯爵" || topYear[1].sec != 8000 ||
		topYear[2].name != "罪与罚 (名著名译丛书)" || topYear[2].sec != 4000 {
		t.Fatalf("unexpected year top 3 ranking: %+v", topYear)
	}

	// 2. Re-import same sourceId: preview preserves manual binding + skip, apply replaces without doubling.
	raw2 := `{
		"schema": "legadobox-reading-import-v1",
		"sourceId": "weread",
		"sourceName": "微信读书",
		"totalSec": 21000,
		"extraTotalSec": 17400,
		"daily": {"20261201": 3600},
		"books": [
			{"sourceBookId": "wr_k", "title": "卡拉马佐夫兄弟", "author": "陀思妥耶夫斯基", "totalSec": 6000, "yearly": {"2026": 6000}},
			{"sourceBookId": "wr_z1", "title": "罪与罚", "author": "陀思妥耶夫斯基", "totalSec": 4000, "yearly": {"2026": 3000}},
			{"sourceBookId": "wr_skip", "title": "跳过测试书", "author": "甲", "totalSec": 1200, "yearly": {"2026": 1200}}
		]
	}`
	code, pv2 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/preview", map[string]any{"rawText": raw2})
	if code != 200 || pv2["ok"] != true {
		t.Fatalf("reimport preview failed: %d %+v", code, pv2)
	}
	if pv2["isReimport"] != true {
		t.Fatalf("expected isReimport=true on second preview, got %+v", pv2["isReimport"])
	}
	if preserved, _ := pv2["preservedBindings"].(float64); preserved < 3 {
		t.Fatalf("expected >=3 preservedBindings, got %v", pv2["preservedBindings"])
	}
	pvBooks2 := pv2["books"].([]any)
	pvByID := map[string]map[string]any{}
	var bindings2 []map[string]string
	for _, it := range pvBooks2 {
		m := it.(map[string]any)
		sid := m["sourceBookId"].(string)
		pvByID[sid] = m
		bindings2 = append(bindings2, map[string]string{
			"sourceBookId": sid,
			"target":       m["target"].(string),
		})
	}
	if pvByID["wr_z1"]["target"] != "shelf:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb2" || pvByID["wr_skip"]["target"] != "skip" {
		t.Fatalf("expected manual shelf binding & skip preserved in preview, got z1=%+v skip=%+v", pvByID["wr_z1"], pvByID["wr_skip"])
	}

	var pvData2 ReadingImportPayload
	bData2, _ := json.Marshal(pv2["data"])
	_ = json.Unmarshal(bData2, &pvData2)
	code, ap2 := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data":         pvData2,
		"includeExtra": true,
		"bindings":     bindings2,
	})
	if code != 200 || ap2["ok"] != true {
		t.Fatalf("reimport apply failed: %d %+v", code, ap2)
	}

	stats2, _, _ := app.getMergedReadingStats(now)
	byName2 := map[string]ReadingBookStat{}
	for _, b := range stats2.Books {
		byName2[b.Name] = b
	}
	if bk := byName2["卡拉马佐夫兄弟"]; bk.YearSec != 9600 || bk.TotalSec != 9600 {
		t.Fatalf("expected non-additive overwrite YearSec=9600 TotalSec=9600 (3600 local + 6000 new), got %+v", bk)
	}
	if _, stillStandalone := byName2["基督山伯爵"]; stillStandalone {
		t.Fatalf("expected removed book from second import to disappear after overwrite")
	}

	// 3. Export round-trip preserves Yearly.
	app.readingMu.Lock()
	exported, err := app.buildReadingExportPayloadLocked(now)
	app.readingMu.Unlock()
	if err != nil {
		t.Fatalf("buildReadingExportPayloadLocked: %v", err)
	}
	expByTitle := map[string]ReadingImportBookInput{}
	for _, b := range exported.Books {
		expByTitle[b.Title] = b
	}
	if expByTitle["卡拉马佐夫兄弟"].Yearly["2026"] != 9600 {
		t.Fatalf("expected exported 卡拉马佐夫兄弟 yearly[2026]=9600, got %+v", expByTitle["卡拉马佐夫兄弟"])
	}
}
