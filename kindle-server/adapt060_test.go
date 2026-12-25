package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestReadingStats060PeersAndNoDoubleCount(t *testing.T) {
	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	stateDir := filepath.Join(klDir, "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(klDir, "VERSION"), []byte("0.6.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"测试书","author":"甲","source":"local-book","bookUrl":"local://h1","lastOpened":200}
	]`), 0o644)

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")
	localV2 := "1 120\n" + today + " 120\nyears\n" + year + " 120\nbooks\nb1 120 \"测试书\" " + today + ":120\n"
	peersV1 := "1 300\n" + today + " 300\nyears\n" + year + " 300\nbooks\nb1 300 \"测试书\" " + today + ":300\n"
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(localV2), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-peers-v1"), []byte(peersV1), 0o644)

	rt := ReadLegadoReadingTime(root, time.Now())
	if !rt.HasData || rt.TodaySec != 420 || rt.TotalSec != 420 {
		t.Fatalf("expected combined reading time 420s, got %+v", rt)
	}
	stats := ReadLegadoReadingStats(root, time.Now())
	if !stats.HasData || stats.TodaySec != 420 || stats.TotalSec != 420 {
		t.Fatalf("expected combined reading stats 420s, got %+v", stats)
	}

	// MergeReadingLedger on 0.6.0 must NOT write peer sums back into reading-time-v2.
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	remote := ReadingLedger{
		Version: 1,
		Devices: map[string]*DeviceReadingContrib{
			"kl-peer": {
				DeviceID:   "kl-peer",
				DeviceName: "PeerKindle",
				Daily:      map[string]int64{today: 300},
			},
		},
	}
	_, _, flushed, err := app.MergeReadingLedger(remote)
	if err != nil {
		t.Fatalf("MergeReadingLedger failed: %v", err)
	}
	if flushed {
		t.Fatalf("expected 0.6.0 MergeReadingLedger NOT to flush merged sums back to reading-time-v2")
	}
	diskAfter, _ := os.ReadFile(filepath.Join(stateDir, "reading-time-v2"))
	if string(diskAfter) != localV2 {
		t.Fatalf("expected local reading-time-v2 untouched, got:\n%s", string(diskAfter))
	}

	mergedRT := app.getMergedReadingTime(time.Now())
	if mergedRT.TodaySec != 420 || mergedRT.TotalSec != 420 {
		t.Fatalf("expected getMergedReadingTime 420s (no double count), got %+v", mergedRT)
	}
}

func TestWebDav060PreserveUnknownFieldsAndSyncContent(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(inboxDir, "webdav.json"), []byte(`{
  "url": "https://dav.example.com/dav",
  "username": "u",
  "password": "p",
  "autoSync": true,
  "allowHttp": false,
  "androidProgress": {
    "directory": "legado",
    "paragraphIndent": "\u3000\u3000",
    "showChapterTitle": true,
    "inlineImages": false,
    "chineseConversion": "t2s",
    "customSubField": "keep-me"
  }
}`), 0o644)

	// Save without setting ChineseConversion (nil) -> must preserve chineseConversion & customSubField.
	err := SaveLegadoWebDavFullConfig(root, SaveLegadoWebDavRequest{
		OnlyAndroidProgress: true,
		AndroidProgress: &AndroidProgressConfig{
			Directory:        "legado2",
			ParagraphIndent:  "\u3000\u3000",
			ShowChapterTitle: false,
			InlineImages:     true,
		},
		SyncContent: &WebDavSyncContentConfig{
			Library:     true,
			ShelfData:   false,
			Annotations: true,
		},
	})
	if err != nil {
		t.Fatalf("SaveLegadoWebDavFullConfig failed: %v", err)
	}

	rawDav, _ := os.ReadFile(filepath.Join(inboxDir, "webdav.json"))
	var davMap map[string]any
	if err := json.Unmarshal(rawDav, &davMap); err != nil {
		t.Fatal(err)
	}
	apMap, _ := davMap["androidProgress"].(map[string]any)
	if apMap["chineseConversion"] != "t2s" || apMap["customSubField"] != "keep-me" || apMap["directory"] != "legado2" {
		t.Fatalf("expected androidProgress unknown fields & chineseConversion preserved, got %+v", apMap)
	}

	cfg := ReadLegadoWebDavFullConfig(root, 9527)
	if cfg.AndroidProgress.ChineseConversion == nil || *cfg.AndroidProgress.ChineseConversion != "t2s" {
		t.Fatalf("expected ChineseConversion=t2s, got %+v", cfg.AndroidProgress.ChineseConversion)
	}
	if !cfg.SyncContent.Library || cfg.SyncContent.ShelfData || !cfg.SyncContent.Annotations {
		t.Fatalf("unexpected SyncContent: %+v", cfg.SyncContent)
	}
}

func TestShelf060CloudOnlyAndDeleteLocal(t *testing.T) {
	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	stateDir := filepath.Join(klDir, "data", "source-state")
	progDir := filepath.Join(klDir, "data", "progress")
	bookDir := filepath.Join(klDir, "data", "books", "h1")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)
	_ = os.WriteFile(filepath.Join(klDir, "VERSION"), []byte("0.6.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(klDir, "inbox", "webdav.json"), []byte(`{"url":"https://dav.example.com/dav"}`), 0o644)
	_ = os.MkdirAll(filepath.Join(klDir, "inbox"), 0o755)
	_ = os.WriteFile(filepath.Join(klDir, "inbox", "webdav.json"), []byte(`{"url":"https://dav.example.com/dav"}`), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "original.epub"), []byte("epub-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"chapter":"0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "b1.json.annotations.json"), []byte(`{"version":1,"items":[]}`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"本地书","author":"甲","source":"local-book","bookUrl":"local://h1","lastOpened":200},
		{"id":"b2","name":"云端书","author":"乙","source":"local-book","bookUrl":"local://h2","cloudOnly":true,"remoteFile":"book_file_h2.epub","lastOpened":100}
	]`), 0o644)

	shelf := ReadLegadoShelf(root)
	if len(shelf) != 2 || !shelf[1].CloudOnly || shelf[1].RemoteFile != "book_file_h2.epub" {
		t.Fatalf("expected cloudOnly & remoteFile parsed, got %+v", shelf)
	}

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var seenOps []map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		seenOps = append(seenOps, p)
		switch p["op"] {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind1"},{"id":"b2","binding":"bind2","cloudOnly":true}]}}`), nil, nil
		case "remove_book":
			return []byte(`{"ok":true,"result":{"deletedLocal":true}}`), nil, nil
		case "transfer_webdav_book":
			return []byte(`{"ok":true,"result":{"downloaded":true}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Delete local copy only via DELETE /api/shelf?id=b1&deleteLocal=1
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/shelf?id=b1&deleteLocal=1", nil)
	delResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on deleteLocal, got %d", delResp.StatusCode)
	}

	// Cloud download via POST /api/shelf/cloud-download
	cdResp, err := http.Post(ts.URL+"/api/shelf/cloud-download", "application/json", strings.NewReader(`{"id":"b2"}`))
	if err != nil {
		t.Fatal(err)
	}
	cdResp.Body.Close()
	if cdResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on cloud-download, got %d", cdResp.StatusCode)
	}

	foundRemoveLocal := false
	foundTransfer := false
	for _, op := range seenOps {
		if op["op"] == "remove_book" && op["delete_local"] == true {
			foundRemoveLocal = true
		}
		if op["op"] == "transfer_webdav_book" && op["upload"] == false && op["temporary"] == false {
			foundTransfer = true
		}
	}
	if !foundRemoveLocal || !foundTransfer {
		t.Fatalf("expected remove_book(delete_local=true) and transfer_webdav_book, got ops=%+v", seenOps)
	}
}

func TestSources060DeleteAndTestAndExchangeHistory(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(inboxDir, "webdav.json"), []byte(`{"url":"https://dav.example.com/dav"}`), 0o644)
	_ = os.WriteFile(filepath.Join(inboxDir, "sources.json"), []byte(`[
		{"bookSourceUrl":"https://s1.example","bookSourceName":"源1","enabled":true},
		{"bookSourceUrl":"https://s2.example","bookSourceName":"源2","enabled":true}
	]`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var ops []string
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		op, _ := p["op"].(string)
		ops = append(ops, op)
		switch op {
		case "delete_sources":
			return []byte(`{"ok":true,"result":{"removed":1,"failed":0}}`), nil, nil
		case "test_source":
			return []byte(`{"ok":true,"result":{"passed":true}}`), nil, nil
		case "download_all_cloud_books":
			return []byte(`{"ok":true,"result":{"downloaded":2,"alreadyLocal":1}}`), nil, nil
		case "sync_webdav":
			return []byte(`{"ok":true,"result":{"status":"synced"}}`), nil, nil
		case "shelf_exchange":
			ex, _ := p["exchange"].(map[string]any)
			if ex["action"] == "export_history" {
				_ = os.WriteFile(filepath.Join(inboxDir, "kindle-reading-history.zip"), []byte("hist-zip"), 0o644)
			}
			return []byte(`{"ok":true,"result":{"ok":true,"token":"tok-h1","records":5}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Delete source
	delResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json", strings.NewReader(`{"action":"delete","sources":["https://s1.example"]}`))
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete sources failed: err=%v resp=%v", err, delResp)
	}
	delResp.Body.Close()
	srcBytes, _ := os.ReadFile(filepath.Join(inboxDir, "sources.json"))
	if strings.Contains(string(srcBytes), "https://s1.example") || !strings.Contains(string(srcBytes), "https://s2.example") {
		t.Fatalf("expected s1 pruned and s2 kept in sources.json, got:\n%s", string(srcBytes))
	}

	// 2. Test source
	testResp, err := http.Post(ts.URL+"/api/sources/test", "application/json", strings.NewReader(`{"source":"https://s2.example","key":"凡人修仙传"}`))
	if err != nil || testResp.StatusCode != http.StatusOK {
		t.Fatalf("test source failed: err=%v resp=%v", err, testResp)
	}
	var testRes struct {
		OK     bool `json:"ok"`
		Passed bool `json:"passed"`
	}
	_ = json.NewDecoder(testResp.Body).Decode(&testRes)
	testResp.Body.Close()
	if !testRes.OK || !testRes.Passed {
		t.Fatalf("expected test_source passed=true, got %+v", testRes)
	}

	// 3. Download all cloud books + manual WebDAV sync
	allResp, err := http.Post(ts.URL+"/api/android-books/download-all", "application/json", strings.NewReader(`{"folder":"books"}`))
	if err != nil || allResp.StatusCode != http.StatusOK {
		t.Fatalf("download-all failed: err=%v resp=%v", err, allResp)
	}
	allResp.Body.Close()

	syncResp, err := http.Post(ts.URL+"/api/webdav/sync", "application/json", strings.NewReader(`{}`))
	if err != nil || syncResp.StatusCode != http.StatusOK {
		t.Fatalf("webdav/sync failed: err=%v resp=%v", err, syncResp)
	}
	syncResp.Body.Close()

	// 4. Exchange reading history export + download
	exResp, err := http.Post(ts.URL+"/api/exchange/export", "application/json", strings.NewReader(`{"mode":"history"}`))
	if err != nil || exResp.StatusCode != http.StatusOK {
		t.Fatalf("exchange export history failed: err=%v resp=%v", err, exResp)
	}
	exResp.Body.Close()

	dlResp, err := http.Get(ts.URL + "/api/exchange/download?file=kindle-reading-history.zip")
	if err != nil || dlResp.StatusCode != http.StatusOK {
		t.Fatalf("exchange download history failed: err=%v resp=%v", err, dlResp)
	}
	dlBody, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if !bytes.Equal(dlBody, []byte("hist-zip")) {
		t.Fatalf("unexpected history zip content: %q", string(dlBody))
	}
}

func TestUpdater060RealPackageAndAutoStartHook(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	real060 := filepath.Join(home, "Downloads", "kindle-legado-0.6.0.zip")
	if _, err := os.Stat(real060); err != nil {
		t.Skip("real 0.6.0 zip not present in ~/Downloads")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "legado-box"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "legado-box", "config.json"), []byte(`{"autoStartWithLegado":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.5.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\n# LEGADOBOX_AUTOSTART_BEGIN\n# hook\n# LEGADOBOX_AUTOSTART_END\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1"), []byte("1 60\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json"), []byte(`{"library":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-custom-kai"), 0o644)

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	res, err := ApplyLegadoUpdate(root, real060)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate real 0.6.0 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.6.0" {
		t.Fatalf("unexpected 0.6.0 UpdateResult: %+v", res)
	}
	if !isLegadoAutoStartHookActive(root) {
		t.Fatalf("expected autostart hook preserved across 0.6.0 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1")) {
		t.Fatalf("expected data/ preserved across 0.6.0 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json")) {
		t.Fatalf("expected inbox/ preserved across 0.6.0 upgrade")
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-custom-kai" {
		t.Fatalf("expected custom font preserved, got %q err=%v", string(b), err)
	}
}

func TestReadingImport060NativeSyncDoesNotPolluteDiskOrDoubleCount(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TEST060IMP01" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	now := time.Now()
	today := now.Format("20060102")
	year := now.Format("2006")
	shelfJSON := `[
		{"id":"id_santi","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://santi.epub","lastOpened":200},
		{"id":"id_principles","name":"原则","author":"瑞·达利欧","source":"local-book","bookUrl":"local://principles.epub","lastOpened":100}
	]`
	localV2 := fmt.Sprintf("1 1200\n%s 1200\nyears\n%s 1200\nbooks\nid_santi 1200 \"三体\"\t%s:1200\n", today, year, today)
	setupKindleData(t, root, shelfJSON, localV2)
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.0\n"), 0o644)
	peersV1 := fmt.Sprintf("1 300\n%s 300\nyears\n%s 300\nbooks\nid_santi 300 \"三体\"\t%s:300\n", today, year, today)
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-peers-v1"), []byte(peersV1), 0o644)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleKT6", 0)
	h := app.routes()

	// 1. Apply external WeRead import (1000s total: 600s on 20261101 + 400s extra)
	code, appRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{
		"data": map[string]any{
			"schema":        "legadobox-reading-import-v1",
			"sourceId":      "weread",
			"sourceName":    "微信读书",
			"totalSec":      1000,
			"extraTotalSec": 400,
			"daily":         map[string]int64{"20261101": 600},
			"books": []map[string]any{
				{"sourceBookId": "3300061190", "title": "三体", "author": "刘慈欣", "totalSec": 600},
				{"sourceBookId": "22781912", "title": "原则", "author": "瑞·达利欧", "totalSec": 400},
			},
		},
		"includeExtra": true,
		"bindings": []map[string]string{
			{"sourceBookId": "3300061190", "target": "shelf:id_santi"},
			{"sourceBookId": "22781912", "target": "standalone"},
		},
	})
	if code != http.StatusOK || appRes["flushed"] != false || appRes["pendingFlush"] != false {
		t.Fatalf("expected 0.6.0 import not to flush to disk or set pendingFlush, got code=%d res=%v", code, appRes)
	}
	diskBytes, _ := os.ReadFile(filepath.Join(stateDir, "reading-time-v2"))
	if string(diskBytes) != localV2 {
		t.Fatalf("expected 0.6.0 reading-time-v2 untouched after apply, got:\n%s", string(diskBytes))
	}

	// Verify combined stats = local(1200) + peers(300) + ext(1000) = 2500 (exact 1x)
	stats, _, pending := app.getMergedReadingStats(now)
	if pending || stats.TotalSec != 2500 || stats.TodaySec != 1500 {
		t.Fatalf("expected TotalSec=2500 TodaySec=1500 pending=false, got total=%d today=%d pending=%v", stats.TotalSec, stats.TodaySec, pending)
	}
	rt := app.getMergedReadingTime(now)
	if rt.TotalSec != 2500 || rt.TodaySec != 1500 {
		t.Fatalf("expected getMergedReadingTime total=2500 today=1500, got %+v", rt)
	}

	// 2. Rematch standalone book -> shelf:id_principles without touching reading-time-v2
	code, rmRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/rematch", map[string]any{
		"sourceId": "weread",
		"bindings": []map[string]string{
			{"sourceBookId": "22781912", "target": "shelf:id_principles"},
		},
	})
	if code != http.StatusOK || rmRes["flushed"] != false || rmRes["pendingFlush"] != false {
		t.Fatalf("unexpected rematch response: code=%d res=%v", code, rmRes)
	}
	diskBytes, _ = os.ReadFile(filepath.Join(stateDir, "reading-time-v2"))
	if string(diskBytes) != localV2 {
		t.Fatalf("expected 0.6.0 reading-time-v2 untouched after rematch, got:\n%s", string(diskBytes))
	}
	statsAfterRematch, _, _ := app.getMergedReadingStats(now)
	if statsAfterRematch.TotalSec != 2500 {
		t.Fatalf("expected TotalSec=2500 after rematch, got %d", statsAfterRematch.TotalSec)
	}

	// 3. Remove external source -> back to local(1200) + peers(300) = 1500, reading-time-v2 still untouched
	code, delRes := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/remove", map[string]any{"sourceId": "weread"})
	if code != http.StatusOK || delRes["flushed"] != false || delRes["pendingFlush"] != false {
		t.Fatalf("unexpected remove response: code=%d res=%v", code, delRes)
	}
	diskBytes, _ = os.ReadFile(filepath.Join(stateDir, "reading-time-v2"))
	if string(diskBytes) != localV2 {
		t.Fatalf("expected 0.6.0 reading-time-v2 untouched after remove, got:\n%s", string(diskBytes))
	}
	statsAfterRemove, _, _ := app.getMergedReadingStats(now)
	if statsAfterRemove.TotalSec != 1500 || statsAfterRemove.TodaySec != 1500 {
		t.Fatalf("expected TotalSec=1500 TodaySec=1500 after remove, got %+v", statsAfterRemove)
	}
}

func TestReadingStats060LegacyBakedExternalNoDoubleCount(t *testing.T) {
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTBAKED060" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local)
	shelfJSON := `[
		{"id":"b1","name":"历史的温度","author":"张玮","source":"local-book","bookUrl":"local://hist","lastOpened":200}
	]`
	// Local reading-time-v2 already contains WeRead (20261205:7589) + self (20261213:1082),
	// representing a device upgraded from legacy LegadoBox where ext:weread was baked into disk.
	localV2 := "1 8671\n20261205 7589\n20261213 1082\nyears\n2026 8671\nbooks\nb1 8671 \"历史的温度\"\t20261205:7589,20261213:1082\n"
	setupKindleData(t, root, shelfJSON, localV2)
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.0\n"), 0o644)
	peersV1 := "1 5567\n20261213 5567\nyears\n2026 5567\nbooks\nb1 5567 \"历史的温度\"\t20261213:5567\n"
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-peers-v1"), []byte(peersV1), 0o644)

	app := newTestAppNoPin(root, 9527, "daemon", "PW6", 0)
	selfID := app.getDeviceID()
	ledger := ReadingLedger{
		Version:  1,
		Revision: 5,
		Devices: map[string]*DeviceReadingContrib{
			"ext:weread": {
				DeviceID:   "ext:weread",
				DeviceName: "微信读书",
				Daily:      map[string]int64{"20261205": 7589},
				Books: map[string]*BookTimeContrib{
					"local://hist": {
						Key:        "local://hist",
						LastBookID: "b1",
						Name:       "历史的温度",
						Daily:      map[string]int64{"20261205": 7589},
					},
				},
			},
			selfID: {
				DeviceID: selfID,
				Daily:    map[string]int64{"20261213": 1082},
				Books: map[string]*BookTimeContrib{
					"local://hist": {
						Key:        "local://hist",
						LastBookID: "b1",
						Name:       "历史的温度",
						Daily:      map[string]int64{"20261213": 1082},
					},
				},
			},
		},
		LastObserved: &ReadingSnapshot{
			TotalSec: 8671,
			Daily:    map[string]int64{"20261205": 7589, "20261213": 1082},
			Books: map[string]*BookTimeContrib{
				"local://hist": {
					Key:        "local://hist",
					LastBookID: "b1",
					Name:       "历史的温度",
					Daily:      map[string]int64{"20261205": 7589, "20261213": 1082},
				},
			},
		},
	}
	if err := saveReadingLedger(root, ledger); err != nil {
		t.Fatal(err)
	}

	stats, _, _ := app.getMergedReadingStats(now)
	// Must be 8671 (localV2) + 5567 (peers) = 14238, NOT +7589 again!
	if stats.TotalSec != 14238 || stats.TodaySec != 6649 {
		t.Fatalf("expected deduplicated TotalSec=14238 TodaySec=6649, got total=%d today=%d", stats.TotalSec, stats.TodaySec)
	}
	dayMap := map[string]int64{}
	for _, d := range stats.Daily {
		dayMap[d.Date] = d.Sec
	}
	if dayMap["20261205"] != 7589 || dayMap["20261213"] != 6649 {
		t.Fatalf("unexpected daily stats (20261205 double-counted?): %+v", dayMap)
	}
	rt := app.getMergedReadingTime(now)
	if rt.TotalSec != 14238 || rt.TodaySec != 6649 {
		t.Fatalf("expected getMergedReadingTime total=14238 today=6649, got %+v", rt)
	}
}

func TestReadingStats060KOReaderOverwriteAfterLegacyImport(t *testing.T) {
	origRunning, origSerial := isLegadoRunningFn, deviceSerialFn
	isLegadoRunningFn = func() bool { return false }
	deviceSerialFn = func() string { return "TESTKOREADER060" }
	defer func() { isLegadoRunningFn, deviceSerialFn = origRunning, origSerial }()

	root := t.TempDir()
	now := time.Now()
	old, today := now.AddDate(0, 0, -8).Format("20060102"), now.Format("20060102")
	setupKindleData(t, root, `[{"id":"b1","name":"测试书","bookUrl":"local://test"}]`,
		fmt.Sprintf("1 120\n%s 120\nbooks\nb1 120 \"测试书\"\t%s:120\n", old, old))
	app := newTestAppNoPin(root, 0, "manual", "Kindle", 0)
	h := app.routes()
	apply := func(past, recent int64) {
		t.Helper()
		daily := map[string]int64{old: past, today: recent}
		data := ReadingImportPayload{
			Schema: readingImportSchemaV1, SourceID: "koreader", SourceName: "KOReader",
			TotalSec: past + recent, Daily: daily,
			Books: []ReadingImportBookInput{{SourceBookID: "ko_test", Title: "测试书", TotalSec: past + recent, Daily: daily}},
		}
		code, resp := doReadingImportJSONReq(t, h, http.MethodPost, "/api/reading-import/apply", map[string]any{"data": data})
		if code != http.StatusOK || resp["importedSec"] != float64(past+recent) {
			t.Fatalf("apply failed: %d %+v", code, resp)
		}
	}

	// Legacy mode writes self + KOReader to disk. Native mode keeps updates in the ledger.
	apply(900, 0)
	kl := filepath.Join(root, "kindle-legado")
	state := filepath.Join(kl, "data", "source-state")
	diskPath := filepath.Join(state, "reading-time-v2")
	before, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kl, "VERSION"), []byte("0.6.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	peer := fmt.Sprintf("1 40\n%s 40\nbooks\nb1 40 \"测试书\"\t%s:40\n", old, old)
	if err := os.WriteFile(filepath.Join(state, "reading-time-peers-v1"), []byte(peer), 0o644); err != nil {
		t.Fatal(err)
	}

	// Cover both sides of the former 50% threshold, including an identical retry.
	for _, recent := range []int64{180, 180, 1500} {
		apply(960, recent)
		want := 120 + 960 + recent + 40
		stats, _, _ := app.getMergedReadingStats(now)
		if stats.TotalSec != want || stats.TodaySec != recent || stats.ActiveDays != 2 {
			t.Errorf("recent=%d: want total=%d today=%d, got total=%d daily=%+v", recent, want, recent, stats.TotalSec, stats.Daily)
		}
		if len(stats.TopBooksTotal) != 1 || stats.TopBooksTotal[0].TotalSec != want ||
			stats.TopBooksTotal[0].LastDate != today || len(stats.TopBooksRecent) != 1 || stats.TopBooksRecent[0].RecentSec != want {
			t.Errorf("recent=%d: unexpected ranking: %+v", recent, stats.TopBooksTotal)
		}
		if rt := app.getMergedReadingTime(now); rt.TotalSec != want || rt.TodaySec != recent {
			t.Errorf("recent=%d: unexpected overview: %+v", recent, rt)
		}
	}
	if after, err := os.ReadFile(diskPath); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("native import changed local reading-time-v2: %v", err)
	}
}

func TestReadingStats060SharedImportCoverage(t *testing.T) {
	root := t.TempDir()
	const day = "20261118"
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.Local)
	// Disk holds 100 local + 500 imported seconds on this date, plus
	// 20 local + 80 imported seconds without dates.
	setupKindleData(t, root, `[{"id":"b1","name":"测试书","bookUrl":"local://test"}]`,
		"1 700\n20261118 600\nyears\n2026 600\nbooks\nb1 700 \"测试书\"\t20261118:600\n")
	app := newTestAppNoPin(root, 0, "manual", "Kindle", 0)
	source := func(dated, extra int64) *DeviceReadingContrib {
		return &DeviceReadingContrib{
			Daily: map[string]int64{day: dated}, ExtraTotal: extra,
			Books: map[string]*BookTimeContrib{
				"local://test": {LastBookID: "b1", Daily: map[string]int64{day: dated}, ExtraSec: extra},
			},
		}
	}
	self := source(70, 15)
	self.Daily[day], self.ExtraTotal = 100, 20
	self.Books["id:b1"] = &BookTimeContrib{LastBookID: "b1", Daily: map[string]int64{day: 30}, ExtraSec: 5}
	ledger := ReadingLedger{Devices: map[string]*DeviceReadingContrib{
		app.getDeviceID(): self,
		"ext:koreader":    source(500, 80),
		"ext:weread":      source(250, 50),
	}}
	for i := 0; i < 2; i++ {
		doc, _, ok := app.buildCombinedDiskWithExternalLedger(now, ledger)
		if !ok || doc.TotalSec != 1000 || doc.Daily[day] != 850 || doc.Years[2026] != 850 {
			t.Fatalf("overlapping sources: %+v", doc)
		}
		if book := doc.Books["b1"]; book == nil || book.TotalSec != 1000 || book.Daily[day] != 850 {
			t.Fatalf("overlapping book: %+v", book)
		}
	}
}

func TestReadingStats060ImportRestoresTruncatedDays(t *testing.T) {
	start := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
	daily := make(map[string]int64)
	years := make(map[int]int64)
	for i := 0; i <= legadoV2MaxDailyEntries; i++ {
		date := start.AddDate(0, 0, i)
		daily[date.Format("20060102")] = 10
		years[date.Year()] += 10
	}
	before := RawReadingV2{Version: 1, TotalSec: sumDailyMap(daily), Daily: daily, Years: years}
	local, ok := ParseReadingTimeV2Full(FormatReadingTimeV2(before))
	if !ok || local.Daily["20220101"] != 0 {
		t.Fatal("expected oldest day to be omitted on disk")
	}
	daily["20260101"] = 90
	mergeImportedReading(&local, nil, RawReadingV2{TotalSec: before.TotalSec + 90, Daily: daily})
	if local.TotalSec != before.TotalSec+90 || local.Years[2022] != years[2022] ||
		local.Daily["20220101"] != 10 || local.Daily["20260101"] != 90 {
		t.Fatalf("restoring old dates inflated totals: total=%d years=%v", local.TotalSec, local.Years)
	}
}

func TestSyncCrossVersion060SkipsLegacyReadingMerge(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")

	// Peer A: legacy 0.5.0
	rootA := t.TempDir()
	deviceSerialFn = func() string { return "KINDLE_LEGACY_050" }
	v2A := fmt.Sprintf("1 600\n%s 600\nyears\n%s 600\nbooks\na1 600 \"旧版书\"\t%s:600\n", today, year, today)
	setupKindleData(t, rootA, `[{"id":"a1","name":"旧版书","source":"local-book","bookUrl":"local://a1"}]`, v2A)
	_ = os.WriteFile(filepath.Join(rootA, "kindle-legado", "VERSION"), []byte("0.5.0\n"), 0o644)
	appA := newTestAppNoPin(rootA, 0, "daemon", "Kindle050", 0)
	_ = appA.writeWebDavLocalFile("kindle-legado/library_v1/prog.json", []byte(`{"p":1}`), 1700000000)

	// Peer B: 0.6.0 with native WebDAV sync
	rootB := t.TempDir()
	deviceSerialFn = func() string { return "KINDLE_MODERN_060" }
	v2B := fmt.Sprintf("1 900\n%s 900\nyears\n%s 900\nbooks\nb1 900 \"新版书\"\t%s:900\n", today, year, today)
	setupKindleData(t, rootB, `[{"id":"b1","name":"新版书","source":"local-book","bookUrl":"local://b1"}]`, v2B)
	_ = os.WriteFile(filepath.Join(rootB, "kindle-legado", "VERSION"), []byte("0.6.0\n"), 0o644)
	appB := newTestAppNoPin(rootB, 0, "daemon", "Kindle060", 0)
	enableTestLAN(t, appA)
	enableTestLAN(t, appB)
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()
	uB, _ := url.Parse(tsB.URL)
	pB, _ := strconv.Atoi(uB.Port())
	appB.port = pB

	// Direction 1: 0.5.0 client syncSinglePeer -> 0.6.0 peer (target.LegadoVersion = "0.6.0")
	out := appA.syncSinglePeer(context.Background(), PeerView{
		DeviceID:      appB.getDeviceID(),
		DeviceName:    "Kindle060",
		LANProtocol:   lanProtocol,
		IP:            uB.Hostname(),
		Port:          pB,
		LegadoVersion: "0.6.0",
		Online:        true,
	}, "auto")
	if !out.OK || out.ReadingMerged {
		t.Fatalf("expected WebDAV sync OK with ReadingMerged=false across 0.6.0 boundary, got %+v", out)
	}
	if gotB, _, exists, _ := appB.readWebDavLocalFile("kindle-legado/library_v1/prog.json"); !exists || string(gotB) != `{"p":1}` {
		t.Fatalf("expected WebDAV file pushed to 0.6.0 peer, exists=%v got=%q", exists, string(gotB))
	}
	gotV2A, _ := os.ReadFile(filepath.Join(rootA, "kindle-legado", "data", "source-state", "reading-time-v2"))
	gotV2B, _ := os.ReadFile(filepath.Join(rootB, "kindle-legado", "data", "source-state", "reading-time-v2"))
	if string(gotV2A) != v2A || string(gotV2B) != v2B {
		t.Fatalf("expected both reading-time-v2 files untouched!\nA:\n%s\nB:\n%s", string(gotV2A), string(gotV2B))
	}

	// Direction 2: An older LegadoBox client directly POSTs /api/sync/peer/reading-merge to the 0.6.0 peer
	reqBody, _ := json.Marshal(map[string]any{
		"sender": DiscoveredPeer{
			DeviceID:      appA.getDeviceID(),
			DeviceName:    "Kindle050",
			LegadoVersion: "0.5.0",
		},
		"ledger": ReadingLedger{
			Version: 1,
			Devices: map[string]*DeviceReadingContrib{
				appA.getDeviceID(): {
					DeviceID: appA.getDeviceID(),
					Daily:    map[string]int64{today: 600},
				},
			},
		},
	})
	resp, err := http.Post(tsB.URL+"/api/sync/peer/reading-merge", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/sync/peer/reading-merge, got %d", resp.StatusCode)
	}
	var mr struct {
		OK                bool          `json:"ok"`
		Changed           bool          `json:"changed"`
		NativeReadingSync bool          `json:"nativeReadingSync"`
		Ledger            ReadingLedger `json:"ledger"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&mr); err != nil {
		t.Fatal(err)
	}
	if !mr.OK || mr.Changed || !mr.NativeReadingSync || len(mr.Ledger.Devices) != 0 {
		t.Fatalf("expected empty guarded ledger response from 0.6.0 peer, got %+v", mr)
	}
	gotV2BAfter, _ := os.ReadFile(filepath.Join(rootB, "kindle-legado", "data", "source-state", "reading-time-v2"))
	if string(gotV2BAfter) != v2B {
		t.Fatalf("expected 0.6.0 reading-time-v2 still untouched after legacy POST, got:\n%s", string(gotV2BAfter))
	}
}

func TestRepairReadingTimeV2060DoesNotMergePeersIntoDisk(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TESTREPAIR060" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	now := time.Now()
	today := now.Format("20060102")
	year := now.Format("2006")
	// Malformed reading-time-v2 (UTF-8 BOM + CRLF + unsorted/missing trailing newline)
	const bookID = "0123456789abcdef0123456789abcdef"
	badLocalV2 := "\xef\xbb\xbf1 400\r\n" + today + " 400\r\nyears\r\n" + year + " 400\r\nbooks\r\n" + bookID + " 400 \"本地书\"\t" + today + ":400"
	setupKindleData(t, root, `[{"id":"`+bookID+`","name":"本地书","source":"local-book","bookUrl":"local://b1"}]`, badLocalV2)
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-peers-v1"), []byte("1 900\n"+today+" 900\n"), 0o644)

	app := newTestAppNoPin(root, 9527, "daemon", "PW6", 0)
	if err := saveReadingLedger(root, ReadingLedger{
		Version: 1,
		Devices: map[string]*DeviceReadingContrib{
			"ext:weread": {
				DeviceID:   "ext:weread",
				DeviceName: "微信读书",
				Daily:      map[string]int64{"20261101": 5000},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	repaired, err := app.RepairReadingTimeV2IfNeeded()
	if err != nil || !repaired {
		t.Fatalf("expected 0.6.0 repair to succeed, repaired=%v err=%v", repaired, err)
	}

	repairedBytes, _ := os.ReadFile(filepath.Join(stateDir, "reading-time-v2"))
	if err := ValidateKindleLegadoReadingTimeV2(repairedBytes); err != nil {
		t.Fatalf("repaired reading-time-v2 failed validation: %v\n%s", err, string(repairedBytes))
	}
	doc, ok := ParseReadingTimeV2Full(repairedBytes)
	if !ok || doc.TotalSec != 400 || doc.Daily[today] != 400 || doc.Daily["20261101"] != 0 {
		t.Fatalf("expected repaired 0.6.0 reading-time-v2 to keep ONLY local 400s, got %+v", doc)
	}
}

func TestSourceDeleteThenMerge(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "kindle-legado", "inbox")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "VERSION"), []byte("0.6.1"), 0644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sources.json")
	if err := os.WriteFile(path, []byte(`[{"bookSourceUrl":"https://old","bookSourceName":"同名"},{"bookSourceUrl":"https://keep","bookSourceName":"同名"}]`), 0644); err != nil {
		t.Fatal(err)
	}
	running, worker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = running, worker }()
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(_ context.Context, _ string, p any, _ time.Duration) ([]byte, []byte, error) {
		switch decodeTestWorkerPayload(p)["op"] {
		case "sources":
			return []byte(`{"ok":true,"result":{"sources":[{"source":"id-old","url":"https://old","name":"同名"},{"source":"id-keep","url":"https://keep","name":"同名"}]}}`), nil, nil
		case "delete_sources":
			return []byte(`{"ok":true,"result":{"removed":1}}`), nil, nil
		}
		return nil, nil, fmt.Errorf("unexpected request")
	}
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	routes := app.routes()
	request := func(method, url, body string) {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
	}
	request("GET", "/api/sources", "")
	request("POST", "/api/sources/batch", `{"action":"delete","sources":["id-old"]}`)
	request("POST", "/api/sources", `{"rawJson":"[{\"bookSourceUrl\":\"https://new\"}]"}`)
	items := listSourceSummaries(path)
	if len(items) != 2 || items[0].URL != "https://keep" || items[1].URL != "https://new" {
		t.Fatalf("merged sources: %+v", items)
	}
}

func TestRemoveInboxSourcesWriteFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sources.json")
	data := []byte(`[{"bookSourceUrl":"https://old"}]`)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0755); err != nil {
		t.Fatal(err)
	}
	if err := removeInboxSources(path, map[string]bool{"https://old": true}, nil); err == nil {
		t.Fatal("expected write error")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("original changed: %s %v", got, err)
	}
}

func TestSourceDeleteRealWorkerFileIDsThenMerge(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(inboxDir), "VERSION"), []byte("0.7.1"), 0o644); err != nil {
		t.Fatal(err)
	}
	sourcesPath := filepath.Join(inboxDir, "sources.json")
	if err := os.WriteFile(sourcesPath, []byte(`[
		{"bookSourceUrl":"https://old.example","bookSourceName":"同名","bookSourceGroup":"旧组","enabled":true},
		{"bookSourceUrl":"https://keep.example","bookSourceName":"同名","bookSourceGroup":"留组","enabled":true}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldID := "same-" + legadoSourceURLHash12("https://old.example") + ".legado.json"
	keepID := "same-" + legadoSourceURLHash12("https://keep.example") + ".legado.json"

	running, worker, impFn := isLegadoRunningFn, runWorkerOpFn, runBookSourcesImportFn
	defer func() {
		isLegadoRunningFn, runWorkerOpFn, runBookSourcesImportFn = running, worker, impFn
	}()
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(_ context.Context, _ string, p any, _ time.Duration) ([]byte, []byte, error) {
		switch decodeTestWorkerPayload(p)["op"] {
		case "sources":
			// Real kindle-worker omits "url" completely.
			return []byte(fmt.Sprintf(`{"ok":true,"result":[{"source":%q,"name":"同名","enabled":true},{"source":%q,"name":"同名","enabled":true}]}`, oldID, keepID)), nil, nil
		case "delete_sources":
			return []byte(`{"ok":true,"result":{"removed":1,"failed":0}}`), nil, nil
		}
		return nil, nil, fmt.Errorf("unexpected op")
	}

	var capturedDir string
	var capturedItems []SourceSummary
	runBookSourcesImportFn = func(_, importDir string) SourceImportResult {
		capturedDir = importDir
		capturedItems = listSourceSummaries(filepath.Join(importDir, "sources.json"))
		return SourceImportResult{AutoImported: true, ImportedCount: len(capturedItems)}
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	delResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json",
		strings.NewReader(fmt.Sprintf(`{"action":"delete","sources":[%q]}`, oldID)))
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete failed: err=%v resp=%v", err, delResp)
	}
	delResp.Body.Close()

	afterDel := listSourceSummaries(sourcesPath)
	if len(afterDel) != 1 || afterDel[0].URL != "https://keep.example" {
		t.Fatalf("expected only keep.example after deleting %s, got %+v", oldID, afterDel)
	}

	postResp, err := http.Post(ts.URL+"/api/sources?mode=merge", "application/json",
		strings.NewReader(`{"rawJson":"[{\"bookSourceUrl\":\"https://new.example\",\"bookSourceName\":\"新源\"}]"}`))
	if err != nil || postResp.StatusCode != http.StatusOK {
		t.Fatalf("merge import failed: err=%v resp=%v", err, postResp)
	}
	postResp.Body.Close()

	if capturedDir == "" || filepath.Clean(capturedDir) == filepath.Clean(inboxDir) {
		t.Fatalf("expected temp staging dir distinct from inbox %q, got %q", inboxDir, capturedDir)
	}
	if _, err := os.Stat(capturedDir); !os.IsNotExist(err) {
		t.Fatalf("expected staging dir %q removed after import, stat err=%v", capturedDir, err)
	}
	if len(capturedItems) != 1 || capturedItems[0].URL != "https://new.example" {
		t.Fatalf("expected staging import to contain only new.example, got %+v", capturedItems)
	}

	finalItems := listSourceSummaries(sourcesPath)
	if len(finalItems) != 2 || finalItems[0].URL != "https://keep.example" || finalItems[1].URL != "https://new.example" {
		t.Fatalf("unexpected final inbox sources: %+v", finalItems)
	}
}

func TestSourceDeleteByRuleFileWithoutHash12(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	ruleDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "data", "local", "book_sources")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(ruleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1"), 0o644); err != nil {
		t.Fatal(err)
	}
	sourcesPath := filepath.Join(inboxDir, "sources.json")
	if err := os.WriteFile(sourcesPath, []byte(`[
		{"bookSourceUrl":"https://custom.example","bookSourceName":"无哈希源","enabled":true},
		{"bookSourceUrl":"https://stay.example","bookSourceName":"保留源","enabled":true}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ruleDir, "custom.legado.json"), []byte(`{"bookSourceUrl":"https://custom.example","bookSourceName":"无哈希源"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	running, worker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = running, worker }()
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(_ context.Context, _ string, p any, _ time.Duration) ([]byte, []byte, error) {
		switch decodeTestWorkerPayload(p)["op"] {
		case "sources":
			return []byte(`{"ok":true,"result":[{"source":"custom.legado.json","name":"无哈希源","enabled":true},{"source":"stay.legado.json","name":"保留源","enabled":true}]}`), nil, nil
		case "delete_sources":
			return []byte(`{"ok":true,"result":{"removed":1,"failed":0}}`), nil, nil
		}
		return nil, nil, fmt.Errorf("unexpected op")
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	delResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json",
		strings.NewReader(`{"action":"delete","sources":["custom.legado.json"]}`))
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete failed: err=%v resp=%v", err, delResp)
	}
	delResp.Body.Close()

	items := listSourceSummaries(sourcesPath)
	if len(items) != 1 || items[0].URL != "https://stay.example" {
		t.Fatalf("expected custom.example removed via rule file lookup, got %+v", items)
	}
}

func TestSourceMergePrunesLegadoDeletedLedgerAndAllowsReimport(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sourcesPath := filepath.Join(inboxDir, "sources.json")
	if err := os.WriteFile(sourcesPath, []byte(`[
		{"bookSourceUrl":"https://deleted-in-legado.example","bookSourceName":"已删"},
		{"bookSourceUrl":"https://retired-only.example","bookSourceName":"已退役"},
		{"bookSourceUrl":"https://keep.example","bookSourceName":"已恢复"},
		{"bookSourceUrl":"https://pending.example","bookSourceName":"待入库"}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	editsJSON := fmt.Sprintf(`{"account":"acct","entries":{%q:{"revision":1,"value":true},%q:{"revision":2,"value":false}}}`,
		sha256HexString("https://deleted-in-legado.example"),
		sha256HexString("https://keep.example"))
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-source_edits_v1.json"), []byte(editsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	changesJSON := fmt.Sprintf(`{"generation":3,"retired":{%q:"retired.legado.json",%q:"keep.legado.json"}}`,
		sha256HexString("https://retired-only.example"),
		sha256HexString("https://keep.example"))
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-source-changes.json"), []byte(changesJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	origImport := runBookSourcesImportFn
	defer func() { runBookSourcesImportFn = origImport }()
	var captured []SourceSummary
	runBookSourcesImportFn = func(_, importDir string) SourceImportResult {
		captured = listSourceSummaries(filepath.Join(importDir, "sources.json"))
		return SourceImportResult{AutoImported: true, ImportedCount: len(captured)}
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Merging a brand-new source prunes deleted-in-legado & retired-only, keeps keep & pending.
	r1, err := http.Post(ts.URL+"/api/sources?mode=merge", "application/json",
		strings.NewReader(`{"rawJson":"[{\"bookSourceUrl\":\"https://brand-new.example\",\"bookSourceName\":\"全新\"}]"}`))
	if err != nil || r1.StatusCode != http.StatusOK {
		t.Fatalf("first merge failed: err=%v resp=%v", err, r1)
	}
	r1.Body.Close()

	if len(captured) != 1 || captured[0].URL != "https://brand-new.example" {
		t.Fatalf("expected only brand-new passed to worker, got %+v", captured)
	}
	afterFirst := listSourceSummaries(sourcesPath)
	if len(afterFirst) != 3 ||
		afterFirst[0].URL != "https://keep.example" ||
		afterFirst[1].URL != "https://pending.example" ||
		afterFirst[2].URL != "https://brand-new.example" {
		t.Fatalf("unexpected inbox after pruning: %+v", afterFirst)
	}

	// 2. Explicitly re-importing a previously deleted source is still allowed.
	r2, err := http.Post(ts.URL+"/api/sources?mode=merge", "application/json",
		strings.NewReader(`{"rawJson":"[{\"bookSourceUrl\":\"https://deleted-in-legado.example\",\"bookSourceName\":\"重导\"}]"}`))
	if err != nil || r2.StatusCode != http.StatusOK {
		t.Fatalf("explicit re-import failed: err=%v resp=%v", err, r2)
	}
	r2.Body.Close()

	if len(captured) != 1 || captured[0].URL != "https://deleted-in-legado.example" {
		t.Fatalf("expected explicit re-import passed to worker, got %+v", captured)
	}
	afterSecond := listSourceSummaries(sourcesPath)
	if len(afterSecond) != 4 || afterSecond[3].URL != "https://deleted-in-legado.example" {
		t.Fatalf("expected re-imported source present in inbox, got %+v", afterSecond)
	}
}

func TestEnrichAndSyncEnabledByLegadoFileHash12(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sourcesPath := filepath.Join(inboxDir, "sources.json")
	if err := os.WriteFile(sourcesPath, []byte(`[
		{"bookSourceUrl":"https://one.example","bookSourceName":"同名","bookSourceGroup":"第一组","enabled":true},
		{"bookSourceUrl":"https://two.example","bookSourceName":"同名","bookSourceGroup":"第二组","enabled":true}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	idOne := "same-" + legadoSourceURLHash12("https://one.example") + ".legado.json"
	idTwo := "same-" + legadoSourceURLHash12("https://two.example") + ".legado.json"

	running, worker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = running, worker }()
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(_ context.Context, _ string, p any, _ time.Duration) ([]byte, []byte, error) {
		switch decodeTestWorkerPayload(p)["op"] {
		case "sources":
			return []byte(fmt.Sprintf(`{"ok":true,"result":[{"source":%q,"name":"同名","enabled":true},{"source":%q,"name":"同名","enabled":true}]}`, idOne, idTwo)), nil, nil
		case "set_source":
			return []byte(`{"ok":true,"result":{"enabled":false}}`), nil, nil
		}
		return nil, nil, fmt.Errorf("unexpected op")
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	getResp, err := http.Get(ts.URL + "/api/sources")
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/sources failed: err=%v resp=%v", err, getResp)
	}
	var listRes struct {
		Items []SourceSummary `json:"items"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&listRes)
	getResp.Body.Close()

	bySrc := make(map[string]SourceSummary, len(listRes.Items))
	for _, it := range listRes.Items {
		bySrc[it.Source] = it
	}
	if bySrc[idOne].URL != "https://one.example" || bySrc[idOne].Group != "第一组" {
		t.Fatalf("expected %s enriched from one.example, got %+v", idOne, bySrc[idOne])
	}
	if bySrc[idTwo].URL != "https://two.example" || bySrc[idTwo].Group != "第二组" {
		t.Fatalf("expected %s enriched from two.example, got %+v", idTwo, bySrc[idTwo])
	}

	batchResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json",
		strings.NewReader(fmt.Sprintf(`{"action":"disable","sources":[%q]}`, idTwo)))
	if err != nil || batchResp.StatusCode != http.StatusOK {
		t.Fatalf("batch disable failed: err=%v resp=%v", err, batchResp)
	}
	batchResp.Body.Close()

	updated := listSourceSummaries(sourcesPath)
	if len(updated) != 2 || !updated[0].Enabled || updated[1].Enabled {
		t.Fatalf("expected only two.example disabled in inbox, got %+v", updated)
	}
}

func TestReaderStatusPeerFileChanges(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	app := newTestAppNoPin(root, 9527, "manual", "test", 0)
	defer app.triggerShutdown()
	now := time.Now()
	write := func(file string, n int) {
		path := filepath.Join(dir, file)
		data := fmt.Sprintf("1 %d\n%s %d\nyears\n%d %d\nbooks\n", n, now.Format("20060102"), n, now.Year(), n)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(int64(n), 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	write("reading-time-v2", 9)
	const peers = "reading-time-peers-v1"
	write(peers, 1820)
	if got := app.snapshotStatus().ReadingTime.TodaySec; got != 1829 {
		t.Fatal(got)
	}
	write(peers, 1895)
	if got := app.snapshotPeerSummary(false).ReadingTime.TodaySec; got != 1904 {
		t.Fatal(got)
	}
	write(peers, 1940)
	if got := app.snapshotStatus().ReadingTime.TodaySec; got != 1949 {
		t.Fatal(got)
	}
}
