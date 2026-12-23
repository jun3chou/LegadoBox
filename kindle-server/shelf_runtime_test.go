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
