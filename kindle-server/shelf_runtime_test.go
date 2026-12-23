package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const liveID = "0123456789abcdef0123456789abcdef"

type liveFixture struct {
	a     *App
	h     http.Handler
	mem   uint64
	busy  bool
	op    func(map[string]any) string
	calls []string
}

func newLiveFixture(t *testing.T) *liveFixture {
	t.Helper()
	root := t.TempDir()
	a := newTestAppNoPin(root, 0, "manual", "test", time.Minute)
	f := &liveFixture{a: a, h: a.routes(), mem: 160 << 20}
	prevRun, prevWorker, prevMem, prevBusy := isLegadoRunningFn, runWorkerOpFn, liveMemAvailableBytesFn, liveLegadoImportBusyFn
	t.Cleanup(func() {
		a.triggerShutdown()
		isLegadoRunningFn, runWorkerOpFn, liveMemAvailableBytesFn, liveLegadoImportBusyFn = prevRun, prevWorker, prevMem, prevBusy
	})
	isLegadoRunningFn = func() bool { return true }
	liveMemAvailableBytesFn = func() (uint64, bool) { return f.mem, true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return f.busy, "正在导入" }
	f.write(t, filepath.Join(root, "kindle-legado/VERSION"), "0.7.1")
	f.write(t, shelfStatePath(root), `[{"id":"`+liveID+`","source":"source","bookUrl":"url","name":"书名","author":"作者","lastOpened":111}]`)
	runWorkerOpFn = func(ctx context.Context, root string, raw any, _ time.Duration) ([]byte, []byte, error) {
		if err := checkLiveShelfWorker(ctx, root, raw); err != nil {
			return nil, nil, err
		}
		req := raw.(map[string]any)
		op := req["op"].(string)
		f.calls = append(f.calls, op)
		result := ""
		if op == "shelf_view" {
			result = `{"books":[{"id":"` + liveID + `","bindingId":"ref"}]}`
		} else if f.op != nil {
			result = f.op(req)
		} else {
			t.Fatalf("unexpected worker %v", req)
		}
		return []byte(`{"ok":true,"result":` + result + `}`), nil, nil
	}
	return f
}
func (f *liveFixture) write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}
func (f *liveFixture) post(t *testing.T, path, body string, code int) string {
	t.Helper()
	r := httptest.NewRecorder()
	method := "POST"
	if path == "/api/shelf" {
		method = "PATCH"
	}
	f.h.ServeHTTP(r, httptest.NewRequest(method, path, strings.NewReader(strings.ReplaceAll(body, "BOOK", liveID))))
	if r.Code != code {
		t.Fatalf("%s got %d, want %d: %s", path, r.Code, code, r.Body)
	}
	return r.Body.String()
}

func TestLiveShelfPreferences(t *testing.T) {
	f := newLiveFixture(t)
	const path = "/api/shelf/refresh-skip"
	const body = `{"id":"BOOK","skip":true}`
	result := `{"status":"saved","skipShelfRefresh":true}`
	f.op = func(req map[string]any) string {
		if req["op"] != "set_shelf_refresh" || req["binding"] != "ref" || req["skip"] != true {
			t.Fatal(req)
		}
		return result
	}
	f.post(t, path, body, 200)
	for _, result = range []string{`{}`, `{"status":"changed"}`, `{"status":"local"}`, `{"status":"saved","skipShelfRefresh":false}`} {
		f.post(t, path, body, 409)
	}
	f.calls = nil
	f.mem = 32 << 20
	f.post(t, path, body, 409)
	f.mem = 90 << 20
	f.busy = true
	f.post(t, path, body, 409)
	f.busy = false
	f.a.sleeping.Store(true)
	f.post(t, path, body, 409)
	f.a.sleeping.Store(false)
	f.write(t, filepath.Join(f.a.root, "kindle-legado/VERSION"), "0.7.0")
	f.post(t, path, body, 409)
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}

func TestLiveShelfSyncInfo(t *testing.T) {
	f := newLiveFixture(t)
	const path = "/api/shelf/batch"
	const body = `{"action":"sync-info","ids":["BOOK"]}`
	before, _ := os.ReadFile(shelfStatePath(f.a.root))
	f.busy = true
	f.post(t, path, body, 409)
	f.busy = false
	if out := f.post(t, path, body, 200); !strings.Contains(out, `"queued":1`) {
		t.Fatal(out)
	}
	if out := f.post(t, path, body, 200); !strings.Contains(out, `"queued":0`) {
		t.Fatal(out)
	}
	after, _ := os.ReadFile(shelfStatePath(f.a.root))
	if string(before) != string(after) || len(f.calls) > 0 {
		t.Fatal("mutated native data")
	}
}

func TestLiveShelfTransfers(t *testing.T) {
	f := newLiveFixture(t)
	const export = "/api/shelf/export-cached"
	const book = `{"id":"BOOK","format":"txt"}`
	const upload = "/api/android-books/upload"
	f.mem = 68 << 20
	f.post(t, export, book, 409)
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
	f.mem = 128 << 20
	result := `{"status":"empty"}`
	f.op = func(req map[string]any) string {
		if req["binding"] != "ref" || req["id"] != liveID {
			t.Fatal(req)
		}
		return result
	}
	f.post(t, export, book, 409)
	result = `{"status":"exported","file":"../test.txt"}`
	f.post(t, export, book, 502)
	for _, format := range []string{"txt", "epub"} {
		name := "test." + format
		f.write(t, filepath.Join(f.a.root, "kindle-legado/exports", name), "native result")
		result = `{"status":"exported","file":"` + name + `","exported":2,"total":5}`
		out := f.post(t, export, strings.ReplaceAll(book, "txt", format), 200)
		if !strings.Contains(out, `"native":true`) || !strings.Contains(out, `"exported":2`) {
			t.Fatal(out)
		}
		r := httptest.NewRecorder()
		f.h.ServeHTTP(r, httptest.NewRequest("GET", export+"/download?file="+name+"&native=1", nil))
		if r.Code != 200 || r.Body.String() != "native result" {
			t.Fatal(r.Code, r.Body)
		}
	}
	for _, url := range []string{"http://127.0.0.1:9527/webdav", "https://dav.example.org/path"} {
		f.write(t, legadoWebDavConfigPath(f.a.root), `{"url":"`+url+`"}`)
		for _, status := range []string{"uploaded", "already_uploaded", "name_conflict", "original_missing", "changed"} {
			result = `{"status":"` + status + `"}`
			code := map[string]int{"uploaded": 200, "already_uploaded": 200, "name_conflict": 409, "original_missing": 404, "changed": 409}[status]
			if out := f.post(t, upload, book, code); !strings.Contains(out, status) {
				t.Fatal(out)
			}
		}
	}
	ctx, err := f.a.shelfContext(context.Background(), "upload_android_book", liveID)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"sync_webdav", "import_android_book", "upload_android_book", "shelf_edit"} {
		if checkLiveShelfWorker(ctx, f.a.root, map[string]any{"op": op, "id": liveID, "config": "wrong"}) == nil {
			t.Fatal(op)
		}
	}
}

func TestLiveShelfCatalogAndCandidates(t *testing.T) {
	f := newLiveFixture(t)
	const refresh = "/api/shelf/refresh-catalog"
	const body = `{"id":"BOOK"}`
	for _, req := range []string{`{"allOnline":true}`, `{"ids":["BOOK"]}`, `{"id":"BOOK","allOnline":true}`} {
		f.post(t, refresh, req, 409)
	}
	release, err := lockReaderCommit(f.a.root)
	if err != nil {
		t.Fatal(err)
	}
	f.post(t, refresh, body, 409)
	release()
	task := filepath.Join(f.a.root, "kindle-legado/data/progress", liveID+".json.download-task")
	for _, status := range []string{"paused", "check-paused", "running", "unknown"} {
		f.write(t, task, status+" 20 -")
		f.post(t, refresh, body, 409)
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
	f.write(t, task, "cancelled 20 -")
	result := `{"status":"refreshed","unread":3}`
	f.op = func(req map[string]any) string {
		if req["op"] != "refresh_shelf_catalog" || req["binding"] != "ref" || req["batch"] != false {
			t.Fatal(req)
		}
		return result
	}
	if s := f.post(t, refresh, body, 200); !strings.Contains(s, `"updated":1`) {
		t.Fatal(s)
	}
	result = `{"status":"changed"}`
	f.post(t, refresh, body, 409)
	result = `{"status":"limited","retryAfterSeconds":60}`
	if s := f.post(t, refresh, body, 200); !strings.Contains(s, `"limited":1`) {
		t.Fatal(s)
	}
	f.op = func(req map[string]any) string {
		if req["op"] != "switch_sources" || req["sourceOffset"] != 3 {
			t.Fatal(req)
		}
		return `{"books":[{"source":"候选","bookUrl":"next"}]}`
	}
	if s := f.post(t, "/api/shelf/switch-sources", `{"id":"BOOK","sourceOffset":3}`, 200); !strings.Contains(s, "候选") {
		t.Fatal(s)
	}
	f.post(t, "/api/shelf/switch-prepare", `{"id":"BOOK","source":"候选","bookUrl":"next"}`, 409)
	ctx, err := f.a.shelfContext(context.Background(), "switch_sources", liveID)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"prepare_switch", "read_switch", "batch_switch_book", "shelf_view", "refresh_shelf_catalog"} {
		if checkLiveShelfWorker(ctx, f.a.root, map[string]any{"op": op, "id": liveID}) == nil {
			t.Fatal(op)
		}
	}
}

func TestLiveShelfMetadata(t *testing.T) {
	f := newLiveFixture(t)
	const req = `{"id":"BOOK","name":"新名","author":"新作者","expected":{"id":"BOOK","name":"书名","author":"作者","source":"source","bookUrl":"url"}}`
	const path = "/api/shelf"
	f.post(t, path, `{"id":"BOOK","name":"旧请求"}`, 409)
	f.post(t, path, strings.Replace(req, "url", "stale", 1), 409)
	release, err := lockShelfSnapshot(f.a.root)
	if err != nil {
		t.Fatal(err)
	}
	f.post(t, path, req, 409)
	release()
	raw, _ := os.ReadFile(shelfStatePath(f.a.root))
	f.write(t, shelfStatePath(f.a.root), strings.Replace(string(raw), "111}", "222,\"other\":9007199254740993},{\"id\":\"another\",\"name\":\"新书\"}", 1))
	if s := f.post(t, path, req, 200); !strings.Contains(s, `"syncWarning":""`) {
		t.Fatal(s)
	}
	f.post(t, path, req, 409)
	raw, _ = os.ReadFile(shelfStatePath(f.a.root))
	for _, v := range []string{"222", "9007199254740993", "新名", "新作者", "新书"} {
		if !strings.Contains(string(raw), v) {
			t.Fatal(string(raw))
		}
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}

func TestLiveShelfNativeCover(t *testing.T) {
	f := newLiveFixture(t)
	root := f.a.root
	const upload = "/api/shelf/cover?id=" + liveID
	const reset = "/api/shelf/cover/reset"
	raw, _ := os.ReadFile(shelfStatePath(root))
	f.write(t, shelfStatePath(root), strings.Replace(string(raw), "111}", "111,\"coverFile\":\"base.jpg\"}", 1))
	f.write(t, filepath.Join(coverDir(root), "base.jpg"), "base")
	f.post(t, upload, "bad", 400)
	img := string(editCoverPNG(t, 103))
	custom := filepath.Join(customCoverDir(root), liveID+".img")
	var staged string
	stale := true
	f.op = func(req map[string]any) string {
		if req["op"] != "set_shelf_cover" || req["binding"] != "ref" {
			t.Fatal(req)
		}
		edit := req["edit"].(map[string]any)
		if edit["action"] == "reset" {
			if err := os.Remove(custom); err != nil {
				t.Fatal(err)
			}
			return `{"status":"reset","coverFile":"base.jpg"}`
		}
		staged = filepath.Join(req["inbox"].(string), "covers", edit["name"].(string))
		data, err := os.ReadFile(staged)
		if err != nil || string(data) != img {
			t.Fatal(staged, err)
		}
		if stale {
			return `{"status":"changed"}`
		}
		f.write(t, custom, img)
		return `{"status":"saved","coverFile":"` + liveID + `.img"}`
	}
	f.post(t, upload, img, 409)
	if fileExists(staged) {
		t.Fatal("temporary cover retained")
	}
	stale = false
	if out := f.post(t, upload, img, 200); !strings.Contains(out, liveID+".img") || !strings.Contains(out, `"syncWarning":""`) || fileExists(staged) {
		t.Fatal(out)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, httptest.NewRequest("GET", "/api/shelf/cover?file="+liveID+".img", nil))
	if w.Code != 200 || w.Body.String() != img || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code)
	}
	if s := f.post(t, reset, `{"id":"BOOK"}`, 200); !strings.Contains(s, "base.jpg") || !strings.Contains(s, `"syncWarning":""`) {
		t.Fatal(s)
	}
	isLegadoRunningFn = func() bool { return false }
	if err := f.a.applyShelfEdits(); err != nil {
		t.Fatal(err)
	}
	if b := ReadLegadoShelf(root)[0]; b.CoverFile != "base.jpg" || !b.HasCover {
		t.Fatal(b)
	}
}

func TestLiveShelfSleepAndVersion(t *testing.T) {
	f := newLiveFixture(t)
	for _, asleep := range []bool{true, false} {
		f.a.sleeping.Store(asleep)
		if !asleep {
			f.write(t, filepath.Join(f.a.root, "kindle-legado/VERSION"), "0.7.2")
		}
		for _, path := range []string{"/api/shelf", "/api/shelf/cover?id=" + liveID, "/api/shelf/cover/reset", "/api/shelf/refresh-catalog", "/api/shelf/switch-sources", "/api/shelf/refresh-skip", "/api/shelf/export-cached", "/api/android-books/upload", "/api/shelf/edit", "/api/shelf/batch"} {
			body := `{"id":"BOOK","ids":["BOOK"],"name":"new","expected":{},"format":"txt","action":"sync-info"}`
			if path == "/api/shelf/edit" {
				body = `{"action":"move_before","id":"BOOK","before":"b"}`
			}
			if path == "/api/shelf/refresh-catalog" {
				body = `{"id":"BOOK"}`
			}
			f.post(t, path, body, 409)
			if f.a.isDeviceSleeping() != asleep || len(f.calls) != 0 {
				t.Fatal(path, f.calls)
			}
		}
	}
}

func TestLiveShelfUploadDestinationChange(t *testing.T) {
	f := newLiveFixture(t)
	cfg := legadoWebDavConfigPath(f.a.root)
	f.write(t, cfg, `{"url":"http://127.0.0.1:9527/webdav"}`)
	worker := runWorkerOpFn
	runWorkerOpFn = func(ctx context.Context, root string, payload any, d time.Duration) ([]byte, []byte, error) {
		result, stderr, err := worker(ctx, root, payload, d)
		f.write(t, cfg, `{"url":"https://dav.example.org/other"}`)
		return result, stderr, err
	}
	f.post(t, "/api/android-books/upload", `{"id":"BOOK"}`, 409)
	if strings.Join(f.calls, ",") != "shelf_view" {
		t.Fatal(f.calls)
	}
}

func TestLiveShelfCoverPeers(t *testing.T) {
	const peerID = "43214321432143214321432143214321"
	a, b, legacy := editTestBook(t, liveID), editTestBook(t, peerID), editTestBook(t, "legacy")
	pb, pc := testLANServe(t, b, nil), testLANServe(t, legacy, nil)
	for _, app := range []*App{a, b} {
		if err := writeFileAtomic0600(filepath.Join(app.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(shelfStatePath(app.root))
		data = []byte(strings.Replace(string(data), `"lastOpened":55`, `"lastOpened":55,"coverFile":"base.jpg"`, 1))
		if err := writeFileAtomic0600(shelfStatePath(app.root), data); err != nil {
			t.Fatal(err)
		}
		if err := writeFileAtomic0600(filepath.Join(coverDir(app.root), "base.jpg"), editCoverPNG(t, 15)); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate native cover_edits_v1 files arriving independently of Box's
	// LAN transfer. Box must not replace a full-size image or its fallback.
	for _, app := range []*App{a, b} {
		if err := writeFileAtomic0600(filepath.Join(customCoverDir(app.root), app.getDeviceID()+".img"), editCoverPNG(t, 188)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.recordEdits(context.Background(), []string{liveID}, editFields{cover: true}, false); err != nil {
		t.Fatal(err)
	}
	lanSyncOK(t, a, pb, "auto")
	lanSyncOK(t, b, pc, "auto")
	assertChange(t, legacy, "旧名", "原作者", 188)
	for _, app := range []*App{a, b} {
		items, _ := shelfForDisplay(app.root)
		if editTestRead(t, app).CoverFile != "base.jpg" || items[0].CoverFile != app.getDeviceID()+".img" {
			t.Fatal(items)
		}
		if err := os.Remove(filepath.Join(customCoverDir(app.root), app.getDeviceID()+".img")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.recordEdits(context.Background(), []string{peerID}, editFields{reset: true}, false); err != nil {
		t.Fatal(err)
	}
	lanSyncOK(t, a, pb, "auto")
	lanSyncOK(t, a, pc, "auto")
	assertChange(t, legacy, "旧名", "原作者", -1)
	for _, app := range []*App{a, b} {
		items, _ := shelfForDisplay(app.root)
		if editTestRead(t, app).CoverFile != "base.jpg" || items[0].CoverFile != "base.jpg" || !items[0].HasCover {
			t.Fatal(items)
		}
	}
}
