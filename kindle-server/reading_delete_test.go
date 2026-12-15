package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeleteReadingBookPreservesDurationAndSupportsRollback(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")
	keepID := "11111111111111111111111111111111"
	dropID := "22222222222222222222222222222222"

	rawV2 := "1 3600\n" +
		today + " 3600\n" +
		"years\n" +
		year + " 3600\n" +
		"books\n" +
		keepID + " 3000 \"喜欢的书\"\t" + today + ":3000\n" +
		dropID + " 600 \"不喜欢试看的书\"\t" + today + ":600\n"
	v2Path := filepath.Join(stateDir, "reading-time-v2")
	_ = os.WriteFile(v2Path, []byte(rawV2), 0o644)

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	h := app.routes()

	code, res := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": dropID,
		"name":   "不喜欢试看的书",
	})
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("expected 200 ok, got code=%d res=%v", code, res)
	}
	if res["peerResidual"] != false {
		t.Fatalf("expected peerResidual=false, got %v", res["peerResidual"])
	}
	bakMap, _ := res["backup"].(map[string]any)
	backupID, _ := bakMap["id"].(string)
	if backupID == "" {
		t.Fatalf("expected backup id in response, got %v", res["backup"])
	}

	diskBytes, err := os.ReadFile(v2Path)
	if err != nil {
		t.Fatalf("read reading-time-v2 failed: %v", err)
	}
	if err := ValidateKindleLegadoReadingTimeV2(diskBytes); err != nil {
		t.Fatalf("ValidateKindleLegadoReadingTimeV2 failed: %v\n%s", err, string(diskBytes))
	}

	stats := ReadLegadoReadingStats(root, time.Now())
	if stats.TotalSec != 3600 || stats.TodaySec != 3600 {
		t.Fatalf("expected TotalSec=3600 TodaySec=3600 preserved, got %+v", stats)
	}
	if len(stats.Books) != 1 || stats.Books[0].ID != keepID {
		t.Fatalf("expected only keepID remaining, got %+v", stats.Books)
	}

	// Rollback should restore the deleted book record.
	code, rbRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/rollback", map[string]any{
		"backupId": backupID,
	})
	if code != http.StatusOK || rbRes["ok"] != true {
		t.Fatalf("rollback failed code=%d res=%v", code, rbRes)
	}
	restored := ReadLegadoReadingStats(root, time.Now())
	if len(restored.Books) != 2 {
		t.Fatalf("expected 2 books after rollback, got %d", len(restored.Books))
	}
}

func TestDeleteReadingBookBlockedWhileLegadoRunning(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")
	dropID := "33333333333333333333333333333333"
	rawV2 := "1 120\n" + today + " 120\nyears\n" + year + " 120\nbooks\n" + dropID + " 120 \"运行中书籍\"\t" + today + ":120\n"
	v2Path := filepath.Join(stateDir, "reading-time-v2")
	_ = os.WriteFile(v2Path, []byte(rawV2), 0o644)

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	code, _ := doReadingImportJSONReq(t, app.routes(), http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": dropID,
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when legado is running, got %d", code)
	}
	after, _ := os.ReadFile(v2Path)
	if string(after) != rawV2 {
		t.Fatalf("expected reading-time-v2 untouched when blocked")
	}
}

func TestDeleteReadingBookMergesSameNameEntries(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")
	idA := "44444444444444444444444444444444"
	idB := "55555555555555555555555555555555"
	keepID := "66666666666666666666666666666666"

	rawV2 := "1 1500\n" +
		today + " 1500\n" +
		"years\n" +
		year + " 1500\n" +
		"books\n" +
		idA + " 300 \"同名试看书\"\t" + today + ":300\n" +
		idB + " 200 \"同名试看书\"\t" + today + ":200\n" +
		keepID + " 1000 \"保留书籍\"\t" + today + ":1000\n"
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(rawV2), 0o644)

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	code, res := doReadingImportJSONReq(t, app.routes(), http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": idA,
		"name":   "同名试看书",
	})
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("delete failed code=%d res=%v", code, res)
	}
	if cnt, _ := res["removedCount"].(float64); cnt != 2 {
		t.Fatalf("expected removedCount=2, got %v", res["removedCount"])
	}

	stats := ReadLegadoReadingStats(root, time.Now())
	if stats.TotalSec != 1500 || stats.TodaySec != 1500 {
		t.Fatalf("expected durations preserved, got %+v", stats)
	}
	if len(stats.Books) != 1 || stats.Books[0].ID != keepID {
		t.Fatalf("expected only keepID left, got %+v", stats.Books)
	}
}

func TestDeleteReadingBook060NativeSyncBoundary(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	stateDir := filepath.Join(klDir, "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(klDir, "VERSION"), []byte("0.6.1\n"), 0o644)

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")
	localKeep := "77777777777777777777777777777777"
	localDrop := "88888888888888888888888888888888"
	peerOnly := "99999999999999999999999999999999"

	localV2 := "1 900\n" + today + " 900\nyears\n" + year + " 900\nbooks\n" +
		localKeep + " 700 \"本地保留\"\t" + today + ":700\n" +
		localDrop + " 200 \"双端都有\"\t" + today + ":200\n"
	peersV1 := "1 500\n" + today + " 500\nyears\n" + year + " 500\nbooks\n" +
		localDrop + " 150 \"双端都有\"\t" + today + ":150\n" +
		peerOnly + " 350 \"仅其他设备\"\t" + today + ":350\n"
	v2Path := filepath.Join(stateDir, "reading-time-v2")
	peersPath := filepath.Join(stateDir, "reading-time-peers-v1")
	_ = os.WriteFile(v2Path, []byte(localV2), 0o644)
	_ = os.WriteFile(peersPath, []byte(peersV1), 0o644)

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	// Seed an unbaked external ledger entry to verify it is NOT baked into reading-time-v2.
	ledger := loadReadingLedger(root)
	ledger.Devices["ext:weread"] = &DeviceReadingContrib{
		DeviceID: "ext:weread",
		Daily:    map[string]int64{today: 1000},
		Books: map[string]*BookTimeContrib{
			"ext:weread:w1": {
				Key:      "ext:weread:w1",
				Name:     "微信导入书",
				ExtraSec: 1000,
			},
		},
	}
	_ = saveReadingLedger(root, ledger)

	h := app.routes()

	// 1. Peer-only book must return 409 Conflict without touching local files.
	code, _ := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": peerOnly,
		"name":   "仅其他设备",
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 for peer-only book, got %d", code)
	}

	// 2. Book present on both local and peer: deletes local, keeps peer untouched, reports peerResidual=true,
	//    and keeps reading-time-v2 strictly local (TotalSec=900, NOT 900+500+1000).
	code, res := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": localDrop,
		"name":   "双端都有",
	})
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("expected 200 ok, got code=%d res=%v", code, res)
	}
	if res["peerResidual"] != true {
		t.Fatalf("expected peerResidual=true, got %v", res["peerResidual"])
	}

	diskV2, _ := os.ReadFile(v2Path)
	doc, ok := ParseReadingTimeV2Full(diskV2)
	if !ok || doc.TotalSec != 900 {
		t.Fatalf("expected local reading-time-v2 TotalSec=900 (no peer/ext bake), got %+v", doc)
	}
	if len(doc.Books) != 1 || doc.Books[localKeep] == nil {
		t.Fatalf("expected only localKeep in reading-time-v2, got %+v", doc.Books)
	}
	diskPeers, _ := os.ReadFile(peersPath)
	if string(diskPeers) != peersV1 {
		t.Fatalf("expected reading-time-peers-v1 untouched")
	}
}

func TestDeleteReadingBookExternalImportCleanup(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	stateDir := filepath.Join(klDir, "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(klDir, "VERSION"), []byte("0.6.1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-peers-v1"), []byte("1 60\n"), 0o644)

	today := time.Now().Format("20060102")
	store := ExternalReadingStore{
		Version: 1,
		Sources: map[string]*ExternalReadingSource{
			"weread": {
				SourceID:   "weread",
				SourceName: "微信读书",
				TotalSec:   1200,
				Daily:      map[string]int64{today: 1200},
				Books: []ExternalReadingBook{
					{
						SourceBookID: "wr-drop",
						Title:        "外部试看书",
						TotalSec:     400,
						Target:       "standalone",
						CanonKey:     "ext:weread:wr-drop",
					},
					{
						SourceBookID: "wr-keep",
						Title:        "外部保留书",
						TotalSec:     800,
						Target:       "standalone",
						CanonKey:     "ext:weread:wr-keep",
					},
				},
			},
		},
	}
	_ = saveExternalReadingStore(root, store)

	ledger := ReadingLedger{
		Version: 1,
		Devices: map[string]*DeviceReadingContrib{
			"ext:weread": {
				DeviceID: "ext:weread",
				Daily:    map[string]int64{today: 1200},
				Books: map[string]*BookTimeContrib{
					"ext:weread:wr-drop": {
						Key:      "ext:weread:wr-drop",
						Name:     "外部试看书",
						ExtraSec: 400,
					},
					"ext:weread:wr-keep": {
						Key:      "ext:weread:wr-keep",
						Name:     "外部保留书",
						ExtraSec: 800,
					},
				},
			},
		},
	}
	_ = saveReadingLedger(root, ledger)

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	statsBefore, _, _ := app.getMergedReadingStats(time.Now())
	var dropBookID string
	for _, b := range statsBefore.Books {
		if b.Name == "外部试看书" {
			dropBookID = b.ID
			break
		}
	}
	if dropBookID == "" {
		t.Fatalf("expected 外部试看书 in merged stats, got %+v", statsBefore.Books)
	}

	code, res := doReadingImportJSONReq(t, app.routes(), http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": dropBookID,
		"name":   "外部试看书",
	})
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("delete external book failed code=%d res=%v", code, res)
	}

	if fileExists(filepath.Join(stateDir, "reading-time-v2")) {
		t.Fatalf("expected reading-time-v2 not to be created when no local file existed")
	}

	afterStore := loadExternalReadingStore(root)
	if len(afterStore.Sources["weread"].Books) != 1 || afterStore.Sources["weread"].Books[0].Title != "外部保留书" {
		t.Fatalf("expected only 外部保留书 left in store, got %+v", afterStore.Sources["weread"].Books)
	}
	if afterStore.Sources["weread"].TotalSec != 1200 {
		t.Fatalf("expected external source TotalSec preserved, got %d", afterStore.Sources["weread"].TotalSec)
	}

	statsAfter, _, _ := app.getMergedReadingStats(time.Now())
	if statsAfter.TodaySec != 1200 || statsAfter.TotalSec != 1260 {
		t.Fatalf("expected durations preserved (today=1200 total=1260), got %+v", statsAfter)
	}
	if len(statsAfter.Books) != 1 || statsAfter.Books[0].Name != "外部保留书" {
		t.Fatalf("expected only 外部保留书 in statsAfter, got %+v", statsAfter.Books)
	}
}

func TestDeleteReadingBookNotFoundAndAuth(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	unauthRes, err := http.Post(ts.URL+"/api/reading-stats/book/delete", "application/json", strings.NewReader(`{"bookId":"missing"}`))
	if err != nil {
		t.Fatal(err)
	}
	unauthRes.Body.Close()
	if unauthRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without PIN, got %d", unauthRes.StatusCode)
	}

	noPinApp := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	code, res := doReadingImportJSONReq(t, noPinApp.routes(), http.MethodPost, "/api/reading-stats/book/delete", map[string]any{
		"bookId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing book, got %d (%v)", code, res)
	}
	_ = json.Marshal
}
