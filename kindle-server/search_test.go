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
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func postSearchJSON(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s: %v", url, err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode response %s (status=%d body=%s): %v", url, resp.StatusCode, string(raw), err)
	}
	return resp.StatusCode, out
}

func TestSearchSourcesEndpoint(t *testing.T) {
	origWorker := runWorkerOpFn
	origRunning := isLegadoRunningFn
	origMem := liveMemAvailableBytesFn
	origBusy := liveLegadoImportBusyFn
	defer func() {
		runWorkerOpFn = origWorker
		isLegadoRunningFn = origRunning
		liveMemAvailableBytesFn = origMem
		liveLegadoImportBusyFn = origBusy
	}()

	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1a. Blocked by Guardrail 1 (low_memory) when kindle-legado is running
	isLegadoRunningFn = func() bool { return true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	liveMemAvailableBytesFn = func() (uint64, bool) { return 32 << 20, true }
	resp, err := http.Get(ts.URL + "/api/search/sources")
	if err != nil {
		t.Fatalf("GET /api/search/sources (low_memory): %v", err)
	}
	var lockedBody map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&lockedBody)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict || lockedBody["code"] != "low_memory" {
		t.Fatalf("expected 409 low_memory, got status=%d body=%v", resp.StatusCode, lockedBody)
	}

	// 1b. Blocked by Guardrail 2 (legado_import_busy) when kindle-legado is running
	liveMemAvailableBytesFn = func() (uint64, bool) { return 256 << 20, true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return true, "开源阅读正在进行内置 Wi-Fi 传书" }
	respBusy, err := http.Get(ts.URL + "/api/search/sources")
	if err != nil {
		t.Fatalf("GET /api/search/sources (busy): %v", err)
	}
	var busyBody map[string]any
	_ = json.NewDecoder(respBusy.Body).Decode(&busyBody)
	respBusy.Body.Close()
	if respBusy.StatusCode != http.StatusConflict || busyBody["code"] != "legado_import_busy" {
		t.Fatalf("expected 409 legado_import_busy, got status=%d body=%v", respBusy.StatusCode, busyBody)
	}

	// 1c. Allowed when kindle-legado is running and guardrails pass
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	liveMemAvailableBytesFn = func() (uint64, bool) { return 128 << 20, true }
	runWorkerOpFn = func(_ context.Context, gotRoot string, req any, _ time.Duration) ([]byte, []byte, error) {
		if gotRoot != root {
			t.Fatalf("unexpected root %q", gotRoot)
		}
		m, _ := req.(map[string]any)
		if m["op"] != "sources" {
			t.Fatalf("expected op=sources, got %v", m)
		}
		return []byte("diag log line\n" + `{"ok":true,"result":[{"source":"s2","name":"Beta","enabled":false,"url":"https://b.test"},{"source":"s3","name":"Zeta","enabled":true,"url":"https://z.test"},{"source":"s1","name":"Alpha","enabled":true,"url":"https://a.test"}]}` + "\n"), nil, nil
	}
	respLive, err := http.Get(ts.URL + "/api/search/sources")
	if err != nil {
		t.Fatalf("GET /api/search/sources (live): %v", err)
	}
	respLive.Body.Close()
	if respLive.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK when running with clear guardrails, got %d", respLive.StatusCode)
	}

	// 2. Array response + enabled-first sorting (not running)
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(_ context.Context, gotRoot string, req any, _ time.Duration) ([]byte, []byte, error) {
		if gotRoot != root {
			t.Fatalf("unexpected root %q", gotRoot)
		}
		m, _ := req.(map[string]any)
		if m["op"] != "sources" {
			t.Fatalf("expected op=sources, got %v", m)
		}
		return []byte("diag log line\n" + `{"ok":true,"result":[{"source":"s2","name":"Beta","enabled":false,"url":"https://b.test"},{"source":"s3","name":"Zeta","enabled":true,"url":"https://z.test"},{"source":"s1","name":"Alpha","enabled":true,"url":"https://a.test"}]}` + "\n"), nil, nil
	}

	resp, err = http.Get(ts.URL + "/api/search/sources")
	if err != nil {
		t.Fatalf("GET /api/search/sources: %v", err)
	}
	var res struct {
		OK           bool               `json:"ok"`
		Total        int                `json:"total"`
		EnabledCount int                `json:"enabledCount"`
		Items        []WorkerSourceItem `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode sources: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !res.OK || res.Total != 3 || res.EnabledCount != 2 {
		t.Fatalf("unexpected sources summary: %+v", res)
	}
	if res.Items[0].Source != "s1" || res.Items[1].Source != "s3" || res.Items[2].Source != "s2" {
		t.Fatalf("expected enabled-first alphabetical order (s1, s3, s2), got %+v", res.Items)
	}

	// 3. Wrapped object response (`result.items`)
	runWorkerOpFn = func(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
		return []byte(`{"ok":true,"result":{"items":[{"source":"wrap1","name":"Wrapped","enabled":true,"url":"https://w.test"}]}}`), nil, nil
	}
	resp, err = http.Get(ts.URL + "/api/search/sources")
	if err != nil {
		t.Fatalf("GET /api/search/sources wrapped: %v", err)
	}
	res = struct {
		OK           bool               `json:"ok"`
		Total        int                `json:"total"`
		EnabledCount int                `json:"enabledCount"`
		Items        []WorkerSourceItem `json:"items"`
	}{}
	_ = json.NewDecoder(resp.Body).Decode(&res)
	resp.Body.Close()
	if res.Total != 1 || len(res.Items) != 1 || res.Items[0].Source != "wrap1" {
		t.Fatalf("unexpected wrapped sources result: %+v", res)
	}
}

func TestBookSearchWireProtocolAndShelfMatching(t *testing.T) {
	origWorker := runWorkerOpFn
	origRunning := isLegadoRunningFn
	defer func() {
		runWorkerOpFn = origWorker
		isLegadoRunningFn = origRunning
	}()
	isLegadoRunningFn = func() bool { return false }

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shelfJSON := `[{"id":"shelf-1","source":"src-a","bookUrl":"https://a.test/book/1","tocUrl":"https://a.test/toc/1","name":"诡秘之主","author":"爱潜水的乌贼"}]`
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	var capturedReqs []string
	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		rawReq, _ := json.Marshal(req)
		capturedReqs = append(capturedReqs, string(rawReq))
		m := req.(map[string]any)
		if m["source"] == nil && m["sourceOffset"] == nil {
			// Batch 0: test total == nextSourceOffset (must keep hasMore=true!)
			return []byte(`{"ok":true,"result":{"books":[{"name":"诡秘之主","author":"爱潜水的乌贼","bookUrl":"https://a.test/book/1","source":"src-a","sourceName":"源A","latestChapter":"终章","wordCount":"446万字","kind":"玄幻"},{"name":"诡秘之主","author":"爱潜水的乌贼","bookUrl":"https://b.test/book/9","source":"src-b","sourceName":"源B","lastChapter":"第100章"}],"total":10,"successful":7,"failed":3,"unfinished":0,"truncated":false,"webViewRequired":1,"jsTimedOut":1,"loginRequired":1,"oversizedResponses":0,"rateLimited":0,"nextSourceOffset":10}}`), nil, nil
		}
		// Batch 1 (sourceOffset=10) or single source
		return []byte(`{"ok":true,"result":{"books":[{"name":"宿命之环","author":"爱潜水的乌贼","bookUrl":"https://a.test/book/2","source":"src-a","sourceName":"源A"}],"total":12,"successful":2,"failed":0,"unfinished":0,"truncated":false,"nextSourceOffset":0}}`), nil, nil
	}

	// 1. Validation errors
	code, body := postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "   "})
	if code != http.StatusBadRequest || body["ok"] != false {
		t.Fatalf("expected 400 for empty key, got %d %v", code, body)
	}
	code, body = postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "诡秘", "sourceOffset": -1})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative offset, got %d %v", code, body)
	}

	// 2. All-sources batch 0: verify "source":null and absence of "sourceOffset"
	code, body = postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "诡秘之主", "source": "", "page": 1, "sourceOffset": 0})
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("batch 0 failed: %d %v", code, body)
	}
	if len(capturedReqs) != 1 || !strings.Contains(capturedReqs[0], `"source":null`) || strings.Contains(capturedReqs[0], `"sourceOffset"`) {
		t.Fatalf("unexpected batch 0 wire JSON: %v", capturedReqs)
	}
	if body["hasMore"] != true || int(body["nextSourceOffset"].(float64)) != 10 {
		t.Fatalf("expected hasMore=true nextSourceOffset=10 even when total==10, got %v", body)
	}
	books := body["books"].([]any)
	if len(books) != 2 {
		t.Fatalf("expected 2 books, got %d", len(books))
	}
	b0 := books[0].(map[string]any)
	b1 := books[1].(map[string]any)
	if b0["onShelf"] != true || b0["shelfId"] != "shelf-1" || b0["lastChapter"] != "终章" {
		t.Fatalf("expected b0 onShelf=true shelfId=shelf-1 normalized lastChapter, got %v", b0)
	}
	if b1["onShelf"] == true {
		t.Fatalf("expected b1 from src-b not to be marked onShelf, got %v", b1)
	}
	stats := body["stats"].(map[string]any)
	if int(stats["webViewRequired"].(float64)) != 1 || int(stats["loginRequired"].(float64)) != 1 || int(stats["jsTimedOut"].(float64)) != 1 {
		t.Fatalf("unexpected stats: %v", stats)
	}

	// 3. Batch 1 with sourceOffset=10 -> hasMore=false
	code, body = postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "诡秘之主", "source": "", "page": 1, "sourceOffset": 10})
	if code != http.StatusOK || body["hasMore"] != false {
		t.Fatalf("expected batch 1 hasMore=false, got %d %v", code, body)
	}
	if !strings.Contains(capturedReqs[1], `"sourceOffset":10`) {
		t.Fatalf("expected sourceOffset:10 in batch 1 wire JSON, got %s", capturedReqs[1])
	}

	// 4. Single-source request
	code, body = postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "宿命之环", "source": "src-a", "page": 2})
	if code != http.StatusOK || !strings.Contains(capturedReqs[2], `"source":"src-a"`) || !strings.Contains(capturedReqs[2], `"page":2`) {
		t.Fatalf("unexpected single-source wire JSON: code=%d req=%v", code, capturedReqs)
	}

	// 5. Unsupported worker op localization (<0.3.0)
	runWorkerOpFn = func(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
		return []byte(`{"ok":false,"error":"unknown variant 'search_sources'"}`), nil, nil
	}
	code, body = postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "test"})
	if code != http.StatusNotImplemented || body["code"] != "unsupported_worker_op" {
		t.Fatalf("expected 501 unsupported_worker_op, got %d %v", code, body)
	}
}

func TestBookSearchCancelPreviousInFlight(t *testing.T) {
	origWorker := runWorkerOpFn
	origRunning := isLegadoRunningFn
	defer func() {
		runWorkerOpFn = origWorker
		isLegadoRunningFn = origRunning
	}()
	isLegadoRunningFn = func() bool { return false }

	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	firstStarted := make(chan struct{})
	firstCancelled := make(chan struct{})

	runWorkerOpFn = func(ctx context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		m := req.(map[string]any)
		if m["key"] == "slow" {
			close(firstStarted)
			<-ctx.Done()
			close(firstCancelled)
			return nil, nil, ctx.Err()
		}
		return []byte(`{"ok":true,"result":{"books":[{"name":"Fast Book","bookUrl":"https://f.test/1","source":"s1"}],"total":1,"successful":1,"nextSourceOffset":0}}`), nil, nil
	}

	var wg sync.WaitGroup
	var firstCode int
	wg.Add(1)
	go func() {
		defer wg.Done()
		firstCode, _ = postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "slow"})
	}()

	<-firstStarted
	secondCode, secondBody := postSearchJSON(t, ts.URL+"/api/search", map[string]any{"key": "fast"})
	<-firstCancelled
	wg.Wait()

	if secondCode != http.StatusOK || secondBody["ok"] != true {
		t.Fatalf("second search should succeed after cancelling slow search, got %d %v", secondCode, secondBody)
	}
	if firstCode == http.StatusOK {
		t.Fatalf("first cancelled search should not return 200 OK")
	}
}

func TestBookSearchDetailTocAndAdd(t *testing.T) {
	origWorker := runWorkerOpFn
	origRunning := isLegadoRunningFn
	defer func() {
		runWorkerOpFn = origWorker
		isLegadoRunningFn = origRunning
	}()
	isLegadoRunningFn = func() bool { return false }

	root := t.TempDir()
	coversDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers")
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coversDir, "cover-abc.jpg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	var ops []map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		m := req.(map[string]any)
		ops = append(ops, m)
		switch m["op"] {
		case "detail":
			return []byte(`{"ok":true,"result":{"name":"三体","author":"刘慈欣","intro":"地球往事三部曲","bookUrl":"https://s.test/3body","tocUrl":"https://s.test/3body/toc","coverFile":"../../cover-abc.jpg","source":"src-1"}}`), nil, nil
		case "toc":
			return []byte(`{"ok":true,"result":{"chapters":[{"title":"第1章 科学边界","url":"https://s.test/c1"},{"title":"第2章 台球","url":"https://s.test/c2"}]}}`), nil, nil
		case "add_book":
			return []byte(`{"ok":true,"result":{"id":"book-3body","added":true,"source":"src-1","bookUrl":"https://s.test/3body","tocUrl":"https://s.test/3body/toc","coverFile":"cover-abc.jpg"}}`), nil, nil
		default:
			t.Fatalf("unexpected worker op: %v", m)
			return nil, nil, nil
		}
	}

	// 1. Detail with sanitized coverFile & verified cover existence
	code, body := postSearchJSON(t, ts.URL+"/api/search/detail", map[string]any{
		"source":  "src-1",
		"bookUrl": "https://s.test/3body",
	})
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("detail failed: %d %v", code, body)
	}
	if ops[0]["fetch_cover"] != true || ops[0]["url"] != "https://s.test/3body" {
		t.Fatalf("unexpected detail worker req: %v", ops[0])
	}
	bookMap := body["book"].(map[string]any)
	if bookMap["coverFile"] != "cover-abc.jpg" || bookMap["hasCover"] != true || bookMap["tocUrl"] != "https://s.test/3body/toc" {
		t.Fatalf("unexpected detail response book: %v", bookMap)
	}

	// 2. TOC
	code, body = postSearchJSON(t, ts.URL+"/api/search/toc", map[string]any{
		"source":  "src-1",
		"tocUrl":  "https://s.test/3body/toc",
		"bookUrl": "https://s.test/3body",
		"refresh": true,
	})
	if code != http.StatusOK || int(body["total"].(float64)) != 2 {
		t.Fatalf("toc failed: %d %v", code, body)
	}
	if ops[1]["book_url"] != "https://s.test/3body" || ops[1]["refresh"] != true {
		t.Fatalf("unexpected toc worker req: %v", ops[1])
	}

	// 3. Add without tocUrl -> auto-detail then add_book
	ops = nil
	code, body = postSearchJSON(t, ts.URL+"/api/search/add", map[string]any{
		"source":  "src-1",
		"name":    "三体",
		"author":  "刘慈欣",
		"bookUrl": "https://s.test/3body",
	})
	if code != http.StatusOK || body["id"] != "book-3body" || body["added"] != true || body["hasCover"] != true {
		t.Fatalf("add_book auto-detail failed: %d %v", code, body)
	}
	if len(ops) != 2 || ops[0]["op"] != "detail" || ops[1]["op"] != "add_book" {
		t.Fatalf("expected detail -> add_book sequence, got %v", ops)
	}
	addBookPayload := ops[1]["book"].(map[string]any)
	if addBookPayload["tocUrl"] != "https://s.test/3body/toc" || addBookPayload["coverFile"] != "cover-abc.jpg" {
		t.Fatalf("unexpected add_book payload after auto-detail: %v", addBookPayload)
	}

	// 4. Add with tocUrl already present -> direct add_book without extra detail call
	ops = nil
	code, body = postSearchJSON(t, ts.URL+"/api/search/add", map[string]any{
		"source":    "src-1",
		"name":      "三体",
		"author":    "刘慈欣",
		"bookUrl":   "https://s.test/3body",
		"tocUrl":    "https://s.test/3body/toc",
		"coverFile": "cover-abc.jpg",
	})
	if code != http.StatusOK || len(ops) != 1 || ops[0]["op"] != "add_book" {
		t.Fatalf("expected single add_book call when tocUrl provided, got code=%d ops=%v", code, ops)
	}
}

func TestBookSearchAssetsAndUIWiring(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	htmlBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	html := string(htmlBytes)

	re := regexp.MustCompile(`/assets/book-search\.js\?v=[0-9a-f]{12}`)
	versionedPath := re.FindString(html)
	if versionedPath == "" {
		t.Fatalf("index.html missing 12-hex-char versioned /assets/book-search.js URL")
	}
	for _, marker := range []string{`id="discoverChanWrap"`, `id="discoverChanRow"`, `id="discoverTuneBtn"`, `id="discoverTuneMenu"`, `id="unifiedSearchBar"`, `id="sourcesSearchPane"`, `id="sourcesManageModal"`, `id="bookSearchDetailModal"`} {
		if !strings.Contains(html, marker) {
			t.Fatalf("index.html missing %s", marker)
		}
	}

	jsResp, err := http.Get(ts.URL + versionedPath)
	if err != nil {
		t.Fatalf("GET %s: %v", versionedPath, err)
	}
	jsBytes, _ := io.ReadAll(jsResp.Body)
	jsResp.Body.Close()
	if jsResp.StatusCode != http.StatusOK || !strings.Contains(jsResp.Header.Get("Content-Type"), "application/javascript") {
		t.Fatalf("unexpected asset response: status=%d ct=%q", jsResp.StatusCode, jsResp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(jsBytes), `id="bsManageSourcesBtn"`) {
		t.Fatalf("book-search.js missing id=\"bsManageSourcesBtn\"")
	}
}
