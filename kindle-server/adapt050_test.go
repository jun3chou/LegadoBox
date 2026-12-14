package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func decodeTestWorkerPayload(raw any) map[string]any {
	switch v := raw.(type) {
	case map[string]any:
		return v
	case []byte:
		var m map[string]any
		_ = json.Unmarshal(v, &m)
		return m
	case string:
		var m map[string]any
		_ = json.Unmarshal([]byte(v), &m)
		return m
	default:
		b, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
}

func TestUpdater050PackageAndDocumentCover(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	real050 := filepath.Join(home, "Downloads", "kindle-legado-0.5.0.zip")
	if _, err := os.Stat(real050); err != nil {
		t.Skip("real 0.5.0 zip not present in ~/Downloads")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "assets"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "reader-style.conf"), []byte("size=24\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "documents", "开源阅读.sh"), []byte("#!/bin/sh\n# Icon: /mnt/us/kindle-legado/assets/launch-cover.png\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-custom-kai"), 0o644)

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	res, err := ApplyLegadoUpdate(root, real050)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate real 0.5.0 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.5.0" {
		t.Fatalf("unexpected 0.5.0 UpdateResult: %+v", res)
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-custom-kai" {
		t.Fatalf("expected custom font preserved, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "reader-style.conf")); err != nil || string(b) != "size=24\n" {
		t.Fatalf("expected data/reader-style.conf preserved, got %q err=%v", string(b), err)
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "assets", "document-cover-v2.png")) {
		t.Fatalf("expected 0.5.0 assets/document-cover-v2.png installed")
	}
	docBytes, err := os.ReadFile(filepath.Join(root, "documents", "开源阅读.sh"))
	if err != nil || !strings.Contains(string(docBytes), "document-cover-v2.png") {
		t.Fatalf("expected updated documents/开源阅读.sh pointing to document-cover-v2.png, got %q err=%v", string(docBytes), err)
	}
}

func TestShelf050SkipRefreshAndBatchCatalog(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"连载书","author":"甲","source":"s1","bookUrl":"https://ex/1","lastOpened":200,"skipShelfRefresh":false},
		{"id":"b2","name":"完结书","author":"乙","source":"s2","bookUrl":"https://ex/2","lastOpened":100,"skipShelfRefresh":true}
	]`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	skipState := map[string]bool{"b1": false, "b2": true}
	var refreshedIDs []string
	var setRefreshPayload map[string]any

	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		payload := decodeTestWorkerPayload(rawPayload)
		switch payload["op"] {
		case "shelf_view":
			b, _ := json.Marshal(map[string]any{
				"ok": true,
				"result": map[string]any{
					"groups": []any{},
					"books": []map[string]any{
						{"id": "b1", "binding": "bind1", "skipShelfRefresh": skipState["b1"]},
						{"id": "b2", "binding": "bind2", "skipShelfRefresh": skipState["b2"]},
					},
				},
			})
			return b, nil, nil
		case "set_shelf_refresh":
			setRefreshPayload = payload
			id, _ := payload["id"].(string)
			skip, _ := payload["skip"].(bool)
			skipState[id] = skip
			return []byte(`{"ok":true,"result":{"ok":true}}`), nil, nil
		case "refresh_shelf_catalog":
			id, _ := payload["id"].(string)
			refreshedIDs = append(refreshedIDs, id)
			return []byte(`{"ok":true,"result":{"status":"refreshed","unreadChapters":1}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Batch refresh must skip b2 (skipShelfRefresh=true)
	resp, err := http.Post(ts.URL+"/api/shelf/refresh-catalog", "application/json", strings.NewReader(`{"allOnline":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var catRes struct {
		OK      bool `json:"ok"`
		Checked int  `json:"checked"`
		Skipped int  `json:"skipped"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&catRes)
	resp.Body.Close()
	if !catRes.OK || catRes.Checked != 1 || catRes.Skipped != 1 || len(refreshedIDs) != 1 || refreshedIDs[0] != "b1" {
		t.Fatalf("unexpected batch catalog refresh result: %+v refreshedIDs=%v", catRes, refreshedIDs)
	}

	// 2. Toggle skipShelfRefresh on b1 via /api/shelf/refresh-skip
	respSkip, err := http.Post(ts.URL+"/api/shelf/refresh-skip", "application/json", strings.NewReader(`{"id":"b1","skip":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var skipRes struct {
		OK               bool `json:"ok"`
		SkipShelfRefresh bool `json:"skipShelfRefresh"`
	}
	_ = json.NewDecoder(respSkip.Body).Decode(&skipRes)
	respSkip.Body.Close()
	if !skipRes.OK || !skipRes.SkipShelfRefresh || setRefreshPayload["op"] != "set_shelf_refresh" || setRefreshPayload["binding"] != "bind1" {
		t.Fatalf("unexpected set_shelf_refresh result: %+v payload=%+v", skipRes, setRefreshPayload)
	}
}

func TestShelf050ExportCachedAndDownloadSecurity(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"测试网文","author":"甲","source":"s1","bookUrl":"https://ex/1","lastOpened":200}
	]`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		payload := decodeTestWorkerPayload(rawPayload)
		switch payload["op"] {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind1"}]}}`), nil, nil
		case "export_cached_book":
			inbox, _ := payload["inbox"].(string)
			expFile := filepath.Join(inbox, "exports", "测试网文.epub")
			_ = os.MkdirAll(filepath.Dir(expFile), 0o755)
			_ = os.WriteFile(expFile, []byte("PK-dummy-epub"), 0o644)
			return []byte(`{"ok":true,"result":{"ok":true,"file":"exports/测试网文.epub"}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/shelf/export-cached", "application/json", strings.NewReader(`{"id":"b1","format":"epub"}`))
	if err != nil {
		t.Fatal(err)
	}
	var expRes struct {
		OK       bool   `json:"ok"`
		FileName string `json:"fileName"`
		Size     int64  `json:"size"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&expRes)
	resp.Body.Close()
	if !expRes.OK || expRes.FileName != "测试网文.epub" || expRes.Size != int64(len("PK-dummy-epub")) {
		t.Fatalf("unexpected export-cached result: %+v", expRes)
	}

	dlResp, err := http.Get(ts.URL + "/api/shelf/export-cached/download?file=" + expRes.FileName)
	if err != nil {
		t.Fatal(err)
	}
	dlBytes, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || string(dlBytes) != "PK-dummy-epub" {
		t.Fatalf("unexpected export download status=%d body=%q", dlResp.StatusCode, string(dlBytes))
	}

	badResp, err := http.Get(ts.URL + "/api/shelf/export-cached/download?file=../../etc/passwd")
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on path traversal, got %d", badResp.StatusCode)
	}
}

func TestShelf050ExchangeAnnotationsAndProgress(t *testing.T) {
	root := t.TempDir()
	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var captured map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		payload := decodeTestWorkerPayload(rawPayload)
		captured = payload
		if ex, ok := payload["exchange"].(map[string]any); ok && ex["action"] == "export_annotations" {
			inbox, _ := payload["inbox"].(string)
			_ = os.WriteFile(filepath.Join(inbox, "kindle-legado-annotations.zip"), []byte("zip-ann"), 0o644)
			_ = os.WriteFile(filepath.Join(inbox, "kindle-legado-annotations-pending.json"), []byte(`[]`), 0o644)
		}
		return []byte(`{"ok":true,"result":{"ok":true,"annotations":3}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/exchange/export", "application/json", strings.NewReader(`{"annotationsOnly":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var exRes struct {
		OK    bool `json:"ok"`
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&exRes)
	resp.Body.Close()

	wantProg := filepath.Join(root, "kindle-legado", "data", "progress")
	if captured["progress"] != wantProg {
		t.Fatalf("expected progress=%q, got %v", wantProg, captured["progress"])
	}
	exMap, _ := captured["exchange"].(map[string]any)
	if exMap["action"] != "export_annotations" {
		t.Fatalf("expected action=export_annotations, got %v", exMap["action"])
	}
	if !exRes.OK || len(exRes.Files) != 2 {
		t.Fatalf("expected 2 exported annotation files, got %+v", exRes)
	}

	dlResp, err := http.Get(ts.URL + "/api/exchange/download?file=kindle-legado-annotations.zip")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || !bytes.Equal(body, []byte("zip-ann")) {
		t.Fatalf("expected annotation zip download, status=%d body=%q", dlResp.StatusCode, string(body))
	}
}

func TestAndroidWebDavBooks050Handlers(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(inboxDir, "webdav.json"), []byte(`{"url":"https://dav.example.com/legado","username":"u","password":"p","allowHttp":false}`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[{"id":"b1","name":"本地书","source":"local-book","bookUrl":"local://h1"}]`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var ops []string
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		payload := decodeTestWorkerPayload(rawPayload)
		op, _ := payload["op"].(string)
		ops = append(ops, op)
		switch op {
		case "list_android_books":
			return []byte(`{"ok":true,"result":{"entries":[{"name":"三体.epub","path":"books/三体.epub","size":1024}]}}`), nil, nil
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind1"}]}}`), nil, nil
		case "import_android_book":
			return []byte(`{"ok":true,"result":{"ok":true,"status":"downloaded"}}`), nil, nil
		case "upload_android_book":
			return []byte(`{"ok":true,"result":{"ok":true,"status":"uploaded"}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	listResp, err := http.Get(ts.URL + "/api/android-books?folder=books&offset=0")
	if err != nil {
		t.Fatal(err)
	}
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/android-books status=%d", listResp.StatusCode)
	}

	impResp, err := http.Post(ts.URL+"/api/android-books/import", "application/json", strings.NewReader(`{"path":"books/三体.epub"}`))
	if err != nil {
		t.Fatal(err)
	}
	impResp.Body.Close()
	if impResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/android-books/import status=%d", impResp.StatusCode)
	}

	upResp, err := http.Post(ts.URL+"/api/android-books/upload", "application/json", strings.NewReader(`{"id":"b1"}`))
	if err != nil {
		t.Fatal(err)
	}
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/android-books/upload status=%d", upResp.StatusCode)
	}

	joined := strings.Join(ops, ",")
	if !strings.Contains(joined, "list_android_books") || !strings.Contains(joined, "import_android_book") || !strings.Contains(joined, "upload_android_book") {
		t.Fatalf("expected all 3 android book worker ops called, got %v", ops)
	}
}

func TestUpdaterStreamHashSkipFontsAndTamperCheck(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-existing-kai"), 0o644)

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	startBytes := []byte("#!/bin/sh\necho ok\n")
	startSum := sha256.Sum256(startBytes)
	newFontBytes := []byte("new-emoji-font")
	newFontSum := sha256.Sum256(newFontBytes)
	manifestValid, _ := json.Marshal(map[string]any{
		"files": map[string]any{
			"kindle-legado/start.sh": map[string]any{
				"bytes":  len(startBytes),
				"sha256": hex.EncodeToString(startSum[:]),
			},
			"fonts/LXGWWenKai-Regular.ttf": map[string]any{
				"bytes":  999, // intentionally differs from user font, must be skipped cleanly
				"sha256": strings.Repeat("a", 64),
			},
			"fonts/noto/NotoEmoji.ttf": map[string]any{
				"bytes":  len(newFontBytes),
				"sha256": hex.EncodeToString(newFontSum[:]),
			},
		},
	})

	okZip := makeInMemoryZip(t, map[string][]byte{
		"kindle-legado/start.sh":       startBytes,
		"kindle-legado/VERSION":        []byte("0.5.0\n"),
		"fonts/LXGWWenKai-Regular.ttf": []byte("pkg-kai-should-skip"),
		"fonts/noto/NotoEmoji.ttf":     newFontBytes,
		"MANIFEST.json":                manifestValid,
	})
	okPath := filepath.Join(t.TempDir(), "ok.zip")
	_ = os.WriteFile(okPath, okZip, 0o644)

	res, err := ApplyLegadoUpdate(root, okPath)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate with skipped existing font failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.5.0" {
		t.Fatalf("unexpected UpdateResult: %+v", res)
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-existing-kai" {
		t.Fatalf("expected existing font preserved and skipped, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "noto", "NotoEmoji.ttf")); err != nil || string(b) != string(newFontBytes) {
		t.Fatalf("expected missing font extracted & verified, got %q err=%v", string(b), err)
	}

	// Tampered file hash must still be caught by streaming SHA-256 verification.
	manifestBad, _ := json.Marshal(map[string]any{
		"files": map[string]any{
			"kindle-legado/start.sh": map[string]any{
				"bytes":  len(startBytes),
				"sha256": strings.Repeat("0", 64),
			},
		},
	})
	badZip := makeInMemoryZip(t, map[string][]byte{
		"kindle-legado/start.sh": startBytes,
		"kindle-legado/VERSION":  []byte("0.5.0\n"),
		"MANIFEST.json":          manifestBad,
	})
	badPath := filepath.Join(t.TempDir(), "bad.zip")
	_ = os.WriteFile(badPath, badZip, 0o644)
	if _, err := ApplyLegadoUpdate(root, badPath); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 tamper error, got %v", err)
	}
}

func TestAsyncLegadoUpdateAndStatusAPI(t *testing.T) {
	root := t.TempDir()
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	zipBytes := makeInMemoryZip(t, map[string][]byte{
		"kindle-legado/start.sh": []byte("#!/bin/sh\necho 050\n"),
		"kindle-legado/VERSION":  []byte("0.5.0\n"),
	})

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp := postRawMultipart(t, ts.URL+"/api/update?async=1", "kindle-legado-0.5.0.zip", zipBytes)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for async update, got %d", resp.StatusCode)
	}
	var startRes struct {
		OK    bool             `json:"ok"`
		Async bool             `json:"async"`
		Job   *LegadoUpdateJob `json:"job"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&startRes); err != nil {
		t.Fatal(err)
	}
	if !startRes.OK || !startRes.Async || startRes.Job == nil || startRes.Job.ID == "" {
		t.Fatalf("unexpected async start response: %+v", startRes)
	}

	var finalJob *LegadoUpdateJob
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		stResp, err := http.Get(ts.URL + "/api/update/status")
		if err != nil {
			t.Fatal(err)
		}
		var stBody struct {
			OK  bool             `json:"ok"`
			Job *LegadoUpdateJob `json:"job"`
		}
		_ = json.NewDecoder(stResp.Body).Decode(&stBody)
		stResp.Body.Close()
		if stBody.Job != nil && stBody.Job.Status == "done" {
			finalJob = stBody.Job
			break
		}
		if stBody.Job != nil && stBody.Job.Status == "error" {
			t.Fatalf("async update failed: %+v", stBody.Job)
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalJob == nil || finalJob.Progress != 100 || finalJob.Result == nil || finalJob.Result.NewVersion != "0.5.0" {
		t.Fatalf("expected completed 0.5.0 job, got %+v", finalJob)
	}

	// Verify opMu was released after background job completion.
	resp2 := postRawMultipart(t, ts.URL+"/api/update?async=1", "kindle-legado-0.5.0.zip", zipBytes)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusAccepted {
		t.Fatalf("expected opMu released for second update, got status=%d", resp2.StatusCode)
	}
	deadline2 := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline2) {
		stResp, _ := http.Get(ts.URL + "/api/update/status")
		var stBody struct {
			Job *LegadoUpdateJob `json:"job"`
		}
		_ = json.NewDecoder(stResp.Body).Decode(&stBody)
		stResp.Body.Close()
		if stBody.Job != nil && stBody.Job.Status != "running" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestBatteryHistorySamplingAndAPI(t *testing.T) {
	root := t.TempDir()
	origTel := batteryTelemetryFn
	origRun := isLegadoRunningFn
	defer func() {
		batteryTelemetryFn = origTel
		isLegadoRunningFn = origRun
	}()
	procScans := 0
	isLegadoRunningFn = func() bool {
		procScans++
		return false
	}

	curTel := SystemTelemetry{BatteryLevel: 100, BatteryStatus: "Discharging", BatteryTempC: 25.0}
	batteryTelemetryFn = func() SystemTelemetry { return curTel }

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	base := time.Now().Add(-4 * time.Hour)

	if !app.recordBatterySampleWithReadingFn(curTel, isLegadoRunningFn, base) {
		t.Fatal("expected initial sample recorded")
	}
	if procScans != 1 {
		t.Fatalf("expected 1 proc scan on initial sample, got %d", procScans)
	}
	// Identical sample within 15m must be deduplicated without scanning /proc
	if app.recordBatterySampleWithReadingFn(curTel, isLegadoRunningFn, base.Add(5*time.Minute)) {
		t.Fatal("expected duplicate sample within 15m skipped")
	}
	if procScans != 1 {
		t.Fatalf("expected /proc scan skipped on deduplicated sample, got %d", procScans)
	}
	// Discharge 4% over 4 hours -> 1%/hour -> 24%/day
	curTel = SystemTelemetry{BatteryLevel: 96, BatteryStatus: "Discharging", BatteryTempC: 26.2}
	if !app.recordBatterySampleAt(curTel, true, base.Add(4*time.Hour)) {
		t.Fatal("expected discharge sample recorded")
	}
	// Unchanged sample with len >= 2 within 60m must be skipped; past 60m heartbeat must record
	if app.recordBatterySampleWithReadingFn(curTel, isLegadoRunningFn, base.Add(4*time.Hour+30*time.Minute)) {
		t.Fatal("expected unchanged sample within 60m heartbeat skipped")
	}
	if procScans != 1 {
		t.Fatalf("expected /proc scan skipped within 60m heartbeat, got %d", procScans)
	}
	if !app.recordBatterySampleWithReadingFn(curTel, isLegadoRunningFn, base.Add(5*time.Hour+5*time.Minute)) {
		t.Fatal("expected unchanged sample past 60m heartbeat recorded")
	}
	if procScans != 2 {
		t.Fatalf("expected /proc scan called on 60m heartbeat, got %d", procScans)
	}
	app.flushBatteryHistory()
	if !fileExists(batteryHistoryPath(root)) {
		t.Fatal("expected battery-history.json written after flushBatteryHistory")
	}

	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/battery/history?range=24h")
	if err != nil {
		t.Fatal(err)
	}
	var got BatteryHistoryResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if !got.OK || got.Range != "24h" || len(got.Samples) != 3 {
		t.Fatalf("unexpected battery history response: %+v", got)
	}
	if got.AvgDrainPerHour <= 0 || got.AvgDrainPerDay <= 0 || got.EstRemainingHours <= 0 || got.SinceLastFullSec < 0 {
		t.Fatalf("expected positive drain/estimate/sinceLastFull stats, got %+v", got)
	}
}

func TestLegadoAutoStartHookLifecycleAndUpdatePreserve(t *testing.T) {
	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	_ = os.MkdirAll(klDir, 0o755)
	_ = os.WriteFile(filepath.Join(klDir, "start.sh"), []byte("#!/bin/sh\necho legado\n"), 0o755)

	origRun := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRun }()

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Enable autostart via API
	resp, err := http.Post(ts.URL+"/api/legado/autostart", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		OK         bool `json:"ok"`
		Enabled    bool `json:"enabled"`
		HookActive bool `json:"hookActive"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if !st.OK || !st.Enabled || !st.HookActive || !isLegadoAutoStartHookActive(root) {
		t.Fatalf("expected autostart enabled & hook active, got %+v", st)
	}
	hookBytes, _ := os.ReadFile(legadoStartScriptPath(root))
	hookStr := string(hookBytes)
	for _, want := range []string{"[ -f /mnt/us/legado-box/start.sh ]", "start-with-legado", "9>&-", "KL_DOCUMENT_LAUNCH", `[ -z "${1:-}" ]`} {
		if !strings.Contains(hookStr, want) {
			t.Fatalf("expected hook to contain %q, got:\n%s", want, hookStr)
		}
	}
	for _, forbid := range []string{"[ -x ", "start.sh start "} {
		if strings.Contains(hookStr, forbid) {
			t.Fatalf("expected hook NOT to contain %q, got:\n%s", forbid, hookStr)
		}
	}

	// 2. ApplyLegadoUpdate replaces start.sh -> hook must be preserved automatically
	zipBytes := makeInMemoryZip(t, map[string][]byte{
		"kindle-legado/start.sh": []byte("#!/bin/sh\necho upgraded\n"),
		"kindle-legado/VERSION":  []byte("0.5.0\n"),
	})
	zipPath := filepath.Join(t.TempDir(), "up.zip")
	_ = os.WriteFile(zipPath, zipBytes, 0o644)
	if _, err := ApplyLegadoUpdate(root, zipPath); err != nil {
		t.Fatalf("ApplyLegadoUpdate failed: %v", err)
	}
	if !isLegadoAutoStartHookActive(root) {
		t.Fatal("expected autostart hook preserved across ApplyLegadoUpdate")
	}

	// 2.5 RollbackLegado restores an older backup without hook -> hook must be preserved automatically
	backupDir := filepath.Join(root, "kindle-legado-backup", "backup-040", "kindle-legado")
	_ = os.MkdirAll(backupDir, 0o755)
	_ = os.WriteFile(filepath.Join(backupDir, "start.sh"), []byte("#!/bin/sh\necho old-backup\n"), 0o755)
	_ = os.WriteFile(filepath.Join(backupDir, "VERSION"), []byte("0.4.0\n"), 0o644)
	if _, err := RollbackLegado(root, "backup-040"); err != nil {
		t.Fatalf("RollbackLegado failed: %v", err)
	}
	if !isLegadoAutoStartHookActive(root) {
		t.Fatal("expected autostart hook preserved across RollbackLegado")
	}

	// 3. Disable autostart via API -> hook removed cleanly
	respOff, err := http.Post(ts.URL+"/api/legado/autostart", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(respOff.Body).Decode(&st)
	respOff.Body.Close()
	if !st.OK || st.Enabled || st.HookActive || isLegadoAutoStartHookActive(root) {
		t.Fatalf("expected autostart disabled & hook removed, got %+v", st)
	}
}

func TestReconcileLegacyAutoStartHook(t *testing.T) {
	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	_ = os.MkdirAll(klDir, 0o755)
	legacyScript := "#!/bin/sh\n# LEGADOBOX_AUTOSTART_BEGIN\nif [ -x /mnt/us/legado-box/start.sh ]; then\n    nohup /bin/sh /mnt/us/legado-box/start.sh start </dev/null >/dev/null 2>&1 &\nfi\n# LEGADOBOX_AUTOSTART_END\necho legado\n"
	_ = os.WriteFile(filepath.Join(klDir, "start.sh"), []byte(legacyScript), 0o755)

	origRun := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRun }()

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.AutoStartWithLegado = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.reconcileLegadoAutoStartHook()

	gotBytes, _ := os.ReadFile(legadoStartScriptPath(root))
	got := string(gotBytes)
	if !strings.Contains(got, "start-with-legado") || !strings.Contains(got, "9>&-") || strings.Contains(got, "[ -x ") {
		t.Fatalf("expected legacy hook reconciled, got:\n%s", got)
	}
}

// Wait for the watcher to actually observe the reader before simulating its exit.
// The process probe is shared, so restore it only after the watcher has stopped.
func startIdleWatchWithReader(t *testing.T, app *App) *atomic.Bool {
	t.Helper()
	origRun := isLegadoRunningFn
	var running atomic.Bool
	running.Store(true)
	observed := make(chan struct{}, 1)
	isLegadoRunningFn = func() bool {
		active := running.Load()
		select {
		case observed <- struct{}{}:
		default:
		}
		return active
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		app.watchIdle()
	}()
	t.Cleanup(func() {
		app.triggerShutdown()
		<-done
		isLegadoRunningFn = origRun
	})
	select {
	case <-observed:
	case <-time.After(2 * time.Second):
		t.Fatal("watchIdle did not check reader state")
	}
	return &running
}

func TestWatchIdleLegadoExitGraceAndUserActivityCancel(t *testing.T) {
	t.Run("no user activity shuts down after 2m grace", func(t *testing.T) {
		root := t.TempDir()
		app := newTestAppNoPin(root, 0, "manual", "KT6", 10*time.Second)
		app.mu.Lock()
		app.launchedByLegado = true
		app.legadoGraceDuration = 80 * time.Millisecond
		app.legadoPollInterval = 20 * time.Millisecond
		app.mu.Unlock()

		running := startIdleWatchWithReader(t, app)
		select {
		case <-app.shutdownCh:
			t.Fatal("expected watchIdle to stay alive while Legado is running")
		default:
		}

		running.Store(false)
		select {
		case <-app.shutdownCh:
		case <-time.After(1 * time.Second):
			t.Fatal("expected watchIdle to shut down after post-reading grace")
		}
	})

	t.Run("recent user activity cancels grace and keeps 15m mode", func(t *testing.T) {
		root := t.TempDir()
		app := newTestAppNoPin(root, 0, "manual", "KT6", 10*time.Second)
		app.mu.Lock()
		app.launchedByLegado = true
		app.legadoGraceDuration = 80 * time.Millisecond
		app.legadoPollInterval = 20 * time.Millisecond
		app.mu.Unlock()

		running := startIdleWatchWithReader(t, app)
		app.touchActivity()
		running.Store(false)

		select {
		case <-app.shutdownCh:
			t.Fatal("expected user activity to cancel 2m grace and stay alive")
		case <-time.After(180 * time.Millisecond):
		}
	})
}

func TestReadOnlyRequestsDoNotRenewIdleOrCancelGrace(t *testing.T) {
	root := t.TempDir()
	origRun := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRun }()

	app := newTestAppNoPin(root, 0, "manual", "KT6", 15*time.Minute)
	oldActive := time.Now().Add(-5 * time.Minute)
	graceAt := time.Now()
	app.mu.Lock()
	app.lastActive = oldActive
	app.lastUserActive = oldActive
	app.legadoExitedAt = graceAt
	app.mu.Unlock()

	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	for _, path := range []string{"/", "/api/status", "/api/reading-stats", "/api/battery/history?range=24h", "/api/files?path="} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		resp.Body.Close()
	}

	app.mu.Lock()
	gotActive := app.lastActive
	gotExitedAt := app.legadoExitedAt
	app.mu.Unlock()
	if !gotActive.Equal(oldActive) || gotExitedAt.IsZero() {
		t.Fatalf("expected read-only GETs not to renew idle or cancel grace, got lastActive=%v (want %v) exitedAt=%v", gotActive, oldActive, gotExitedAt)
	}

	postResp, err := http.Post(ts.URL+"/api/mode?mode=manual", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	postResp.Body.Close()

	app.mu.Lock()
	gotActiveAfter := app.lastActive
	gotExitedAfter := app.legadoExitedAt
	app.mu.Unlock()
	if !gotActiveAfter.After(oldActive) || !gotExitedAfter.IsZero() {
		t.Fatalf("expected write POST to renew idle and cancel grace, got lastActive=%v exitedAt=%v", gotActiveAfter, gotExitedAfter)
	}
}

func TestWatchIdleDefersWhileLegadoRunningWithAutoStart(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "manual", "KT6", 60*time.Millisecond)
	if _, err := app.updateBoxConfig(func(c *BoxConfig) error {
		c.AutoStartWithLegado = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.lastActive = time.Now().Add(-200 * time.Millisecond)
	app.mu.Unlock()

	running := startIdleWatchWithReader(t, app)
	select {
	case <-app.shutdownCh:
		t.Fatal("expected watchIdle NOT to shut down while Legado is running with AutoStartWithLegado enabled")
	case <-time.After(150 * time.Millisecond):
	}

	running.Store(false)
	select {
	case <-app.shutdownCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected watchIdle to shut down after Legado exits")
	}
}

func TestDiscoveryResponseAndSelfPeerIncludeBattery(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)

	resp := app.buildDiscoveryResponse("n-bat")
	if resp.BatteryLevel < -1 || resp.BatteryLevel > 100 {
		t.Fatalf("expected BatteryLevel in [-1,100] in discovery response, got %d", resp.BatteryLevel)
	}
	peer := app.buildSelfPeerInfo()
	if peer.BatteryLevel != resp.BatteryLevel || peer.BatteryCharging != resp.BatteryCharging {
		t.Fatalf("expected peer battery (%d,%v) to match discovery (%d,%v)",
			peer.BatteryLevel, peer.BatteryCharging, resp.BatteryLevel, resp.BatteryCharging)
	}

	// Ensure 0% battery is not omitted when marshaled to JSON
	resp.BatteryLevel = 0
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"batteryLevel":0`) {
		t.Fatalf("expected batteryLevel:0 in JSON, got %s", string(raw))
	}
}
