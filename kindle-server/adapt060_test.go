package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		AndroidProgress: AndroidProgressConfig{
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
