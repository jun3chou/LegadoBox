package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func editTestBook(t *testing.T, id string) *App {
	t.Helper()
	a := testLANApp(t, id)
	data := `[{"id":"` + id + `","name":"旧名","author":"原作者","bookUrl":"local://same","source":"local-book","lastOpened":55,"unknown":9007199254740993},{"id":"other","name":"旧名","source":"local-book","bookUrl":"local://other"}]`
	if e := writeFileAtomic0600(shelfStatePath(a.root), []byte(data)); e != nil {
		t.Fatal(e)
	}
	return a
}

func editTestRead(t *testing.T, a *App) rawShelfEntry {
	t.Helper()
	data, e := os.ReadFile(shelfStatePath(a.root))
	var books []rawShelfEntry
	if e != nil || json.Unmarshal(data, &books) != nil || len(books) != 2 || books[1].Name != "旧名" || books[0].LastOpened != 55 || !bytes.Contains(data, []byte("9007199254740993")) {
		t.Fatalf("unexpected shelf %s %v", data, e)
	}
	return books[0]
}

func testChange(t *testing.T, a *App, name, author string) {
	t.Helper()
	data, _ := json.Marshal(map[string]string{"id": a.getDeviceID(), "name": name, "author": author})
	w := testLANReq(a, "PATCH", "/api/shelf", bytes.NewReader(data))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"syncWarning":""`) {
		t.Fatal(w.Body.String())
	}
}

func editCoverPNG(t *testing.T, shade uint8) []byte {
	im := image.NewRGBA(image.Rect(0, 0, 64, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 64; x++ {
			im.SetRGBA(x, y, color.RGBA{R: shade, A: 255})
		}
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, im); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func testSetCover(t *testing.T, a *App, shade uint8) {
	t.Helper()
	ts := httptest.NewServer(a.routes())
	defer ts.Close()
	r := postMultipartFile(t, ts.URL+"/api/shelf/cover?id="+a.getDeviceID(), "test.png", editCoverPNG(t, shade))
	if r["syncWarning"] != "" || r["ok"] != true {
		t.Fatal(r)
	}
}

func assertChange(t *testing.T, a *App, title, author string, red int) {
	t.Helper()
	b := editTestRead(t, a)
	if b.Name != title || b.Author != author {
		t.Fatalf("wrong metadata %+v", b)
	}
	if red < 0 {
		if b.CoverFile != "" {
			t.Fatal("cover not reset")
		}
		return
	}
	f, e := os.Open(filepath.Join(coverDir(a.root), b.CoverFile))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	im, _, e := image.Decode(f)
	if e != nil {
		t.Fatal(e)
	}
	r, _, _, _ := im.At(0, 0).RGBA()
	if v := int(r>>8) - red; v > 4 || v < -4 {
		t.Fatalf("wrong cover %d, want %d", r>>8, red)
	}
}

func TestEditLANRoundtrip(t *testing.T) {
	a, b, c := editTestBook(t, "AAA"), editTestBook(t, "BBB"), editTestBook(t, "CCC")
	pa, pb, pc := testLANServe(t, a, nil), testLANServe(t, b, nil), testLANServe(t, c, nil)
	testChange(t, a, "第一版", "甲")
	testSetCover(t, a, 201)
	from := editTestRead(t, a).CoverFile
	lanSyncOK(t, a, pb, "auto")
	assertChange(t, b, "第一版", "甲", 201)
	if editTestRead(t, a).CoverFile != from {
		t.Fatal("sender lost full cover")
	}
	testChange(t, a, "第二版", "甲")
	testChange(t, b, "第一版", "乙")
	testSetCover(t, b, 41)
	lanSyncOK(t, b, pa, "auto")
	for _, app := range []*App{a, b} {
		assertChange(t, app, "第二版", "乙", 41)
	}
	lanSyncOK(t, c, pb, "auto")
	assertChange(t, c, "第二版", "乙", 41)
	if r := lanSyncOK(t, a, pc, "auto"); r.PulledFiles+r.PushedFiles != 0 {
		t.Fatal("redundant transfer", r)
	}
	testChange(t, c, "第二版", "")
	lanSyncOK(t, c, pa, "auto")
	assertChange(t, a, "第二版", "", 41)
	if _, e := c.recordEdits(context.Background(), []string{"CCC"}, editFields{reset: true}, false); e != nil {
		t.Fatal(e)
	}
	lanSyncOK(t, a, pc, "auto")
	assertChange(t, a, "第二版", "", -1)
}

func testBackfill(t *testing.T, a *App, want int) {
	t.Helper()
	w := testLANReq(a, "POST", "/api/shelf/batch", strings.NewReader(`{"action":"sync-info","ids":["`+a.getDeviceID()+`"]}`))
	var out struct{ Queued int }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Queued != want {
		t.Fatal(w.Body.String())
	}
}
func TestEditHistoryAndReaderExit(t *testing.T) {
	a, b := editTestBook(t, "AAA"), editTestBook(t, "BBB")
	pb := testLANServe(t, b, nil)
	author := "过去的作者"
	if _, e := UpdateShelfBookMeta(a.root, "AAA", "历史书名", &author); e != nil {
		t.Fatal(e)
	}
	if _, e := UpdateShelfBookCover(a.root, "AAA", "old.png", editCoverPNG(t, 101)); e != nil {
		t.Fatal(e)
	}
	testBackfill(t, a, 1)
	testBackfill(t, a, 0)
	testChange(t, b, "较新书名", "原作者")
	old := isLegadoRunningFn
	defer func() { isLegadoRunningFn = old }()
	var running atomic.Bool
	isLegadoRunningFn = running.Load
	running.Store(true)
	lanSyncOK(t, a, pb, "auto")
	assertChange(t, b, "较新书名", "原作者", -1)
	running.Store(false)
	b.shelfEditsAfterExit(false)
	assertChange(t, b, "较新书名", author, 101)
	lanSyncOK(t, a, pb, "auto")
	assertChange(t, a, "较新书名", author, 101)
}

func TestEditDAVNoOriginal(t *testing.T) {
	a, b, c := editTestBook(t, "AAA"), editTestBook(t, "BBB"), editTestBook(t, "CCC")
	dav := newTestAppNoPin(t.TempDir(), 0, "daemon", "DAV", 0)
	defer dav.triggerShutdown()
	var index, cover, reads atomic.Int32
	var interrupt atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/webdav/")
		if r.Method != "MKCOL" && path != editsPath && !strings.HasPrefix(path, coverPrefix) {
			t.Errorf("unexpected original or reader request %s %s", r.Method, path)
		}
		if r.Method == "PUT" {
			if path == editsPath {
				if interrupt.Swap(false) {
					w.WriteHeader(412)
					return
				}
				index.Add(1)
			} else {
				cover.Add(1)
			}
		}
		if r.Method == "GET" && strings.HasPrefix(path, coverPrefix) {
			reads.Add(1)
		}
		dav.handleWebDav(w, r)
	}))
	defer srv.Close()
	ext := &SavedWebDavSnapshot{URL: srv.URL + "/webdav", AllowHttp: true, AutoSync: true}
	syncBook := func(app *App) {
		t.Helper()
		if e := app.syncShelfEdits(context.Background(), ext); e != nil {
			t.Fatal(e)
		}
	}
	testChange(t, a, "第一次", "甲")
	testSetCover(t, a, 50)
	interrupt.Store(true)
	syncBook(a)
	syncBook(b)
	syncBook(b)
	syncBook(a)
	assertChange(t, b, "第一次", "甲", 50)
	if index.Load() != 1 || cover.Load() != 1 || reads.Load() != 1 {
		t.Fatal("duplicate after retry", index.Load(), cover.Load(), reads.Load())
	}
	testChange(t, b, "第一次", "新作者")
	syncBook(b)
	testChange(t, a, "新书名", "甲")
	syncBook(a)
	assertChange(t, a, "新书名", "新作者", 50)
	if cover.Load() != 1 {
		t.Fatal("title edit uploaded a cover")
	}
	testSetCover(t, a, 200)
	syncBook(a)
	testBackfill(t, c, 1)
	syncBook(c)
	syncBook(b)
	assertChange(t, c, "新书名", "新作者", 200)
	assertChange(t, b, "新书名", "新作者", 200)
	if index.Load() != 4 || cover.Load() != 2 {
		t.Fatal("unexpected uploads", index.Load(), cover.Load())
	}
	// Real API with a stub native worker: a manual sync must never publish books.
	prev := runWorkerOpFn
	defer func() { runWorkerOpFn = prev }()
	runWorkerOpFn = func(_ context.Context, _ string, p any, _ time.Duration) ([]byte, []byte, error) {
		op := decodeTestWorkerPayload(p)["op"]
		if op != "sync_webdav" && op != "shelf_view" {
			t.Errorf("unexpected worker op %v", op)
		}
		return []byte(`{"ok":true,"result":{"status":"synced"}}`), nil, nil
	}
	if e := writeFileAtomic0600(legadoWebDavConfigPath(c.root), []byte(`{"url":"`+ext.URL+`","allowHttp":true,"autoSync":true}`)); e != nil {
		t.Fatal(e)
	}
	testChange(t, c, "手动同步", "新作者")
	w := testLANReq(c, "POST", "/api/webdav/sync", strings.NewReader("{}"))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	syncBook(b)
	assertChange(t, b, "手动同步", "新作者", 200)
	if cover.Load() != 2 {
		t.Fatal("manual sync repeated cover")
	}
}

func TestEditInvalidCloudData(t *testing.T) {
	a := editTestBook(t, "AAA")
	k := editKey(editTestRead(t, a))
	doc := shelfChanges{k: {Name: shelfValue{3, "不应写入", ""}, Cover: shelfValue{3, strings.Repeat("a", 64), ""}}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected mutation", r.Method)
		}
		if r.URL.Path == "/"+editsPath {
			_ = json.NewEncoder(w).Encode(doc)
		} else {
			_, _ = w.Write([]byte("corrupt"))
		}
	}))
	defer s.Close()
	if e := a.syncShelfEdits(context.Background(), &SavedWebDavSnapshot{URL: s.URL, AllowHttp: true}); e == nil {
		t.Fatal("corrupt cover accepted")
	}
	assertChange(t, a, "旧名", "原作者", -1)
	if _, e := decodeEdits([]byte(`{"abc":{}}`)); e == nil {
		t.Fatal("bad key accepted")
	}
}

func TestEditIndependentNativeIndexes(t *testing.T) {
	a, b := editTestBook(t, "AAA"), editTestBook(t, "BBB")
	p := testLANServe(t, b, nil)
	hash := strings.Repeat("c", 64)
	for _, app := range []*App{a, b} {
		raw, e := os.ReadFile(shelfStatePath(app.root))
		if e != nil {
			t.Fatal(e)
		}
		if e = writeFileAtomic0600(shelfStatePath(app.root), bytes.ReplaceAll(raw, []byte("local://same"), []byte("local://"+hash))); e != nil {
			t.Fatal(e)
		}
		id := app.getDeviceID()
		seedLAN(t, app, lanTestBook, `{"version":1,"books":{"book":{"binding":{"source":"local-book","bookUrl":"local://`+hash+`","tocUrl":"local://`+hash+`"},"name":"`+id+`","author":"`+id+`","positions":{"`+id+`":{"chapter":"1","offset":11}}}}}`, 10)
		seedLAN(t, app, editsDir+"shelf_covers_v1.json", `{"`+hash+`":"`+strings.Repeat(strings.ToLower(id[:1]), 64)+`"}`, 10)
	}
	if e := syncTestLAN(a, p); e == nil {
		t.Fatal("independent data overwritten without edits")
	}
	testChange(t, a, "我的书", "新作者")
	testSetCover(t, a, 100)
	// Resolve from the receiver so the edits are staged, not yet committed.
	lanSyncOK(t, b, testLANServe(t, a, nil), "auto")
	assertChange(t, b, "我的书", "新作者", 100)
	for _, app := range []*App{a, b} {
		raw, _, _, e := app.readWebDavLocalFile(lanTestBook)
		if e != nil || !bytes.Contains(raw, []byte("AAA")) || !bytes.Contains(raw, []byte("BBB")) || !bytes.Contains(raw, []byte("我的书")) {
			t.Fatalf("positions lost %v %s", e, raw)
		}
	}
	if r := lanSyncOK(t, a, p, "auto"); r.PulledFiles+r.PushedFiles != 0 {
		t.Fatal("not converged")
	}
}

func TestEditLANPartialAndDisabled(t *testing.T) {
	a, b, c := editTestBook(t, "AAA"), editTestBook(t, "BBB"), editTestBook(t, "CCC")
	p := testLANServe(t, b, nil)
	testSetCover(t, a, 123)
	if e := saveLegadoWebDavSyncContent(b.root, WebDavSyncContentConfig{}); e != nil {
		t.Fatal(e)
	}
	lanSyncOK(t, a, p, "auto")
	if fileExists(b.lanPath(editsPath)) {
		t.Fatal("disabled scope received edits")
	}
	if e := saveLegadoWebDavSyncContent(b.root, WebDavSyncContentConfig{Library: true}); e != nil {
		t.Fatal(e)
	}
	partial := func() {
		if _, e := a.syncLAN(context.Background(), lanBase(p), "", p.DeviceID, "auto", []string{editsPath}); e != nil {
			t.Fatal(e)
		}
	}
	partial()
	assertChange(t, b, "旧名", "原作者", 123)
	testChange(t, b, "对端书名", "原作者")
	testSetCover(t, a, 232)
	partial()
	assertChange(t, b, "对端书名", "原作者", 232)
	assertChange(t, a, "对端书名", "原作者", 232)
	if r := lanSyncOK(t, c, p, "auto"); r.PulledFiles != 2 {
		t.Fatal("obsolete cover transferred", r)
	}
	testSetCover(t, a, 123)
	partial()
	assertChange(t, b, "对端书名", "原作者", 123)
	if e := a.verifyLAN(context.Background(), lanBase(p), "", p.DeviceID, nil); e != nil {
		t.Fatal(e)
	}
}

func TestEditDAVHistoryRetryAndAuto(t *testing.T) {
	a, b := editTestBook(t, "AAA"), editTestBook(t, "BBB")
	author := "旧版修改"
	if _, e := UpdateShelfBookMeta(a.root, "AAA", "旧版书名", &author); e != nil {
		t.Fatal(e)
	}
	if _, e := UpdateShelfBookCover(a.root, "AAA", "old.png", editCoverPNG(t, 174)); e != nil {
		t.Fatal(e)
	}
	testBackfill(t, a, 1)
	dav := newTestAppNoPin(t.TempDir(), 0, "daemon", "DAV", 0)
	defer dav.triggerShutdown()
	var requests atomic.Int32
	var offline atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if offline.Load() {
			w.WriteHeader(503)
			return
		}
		dav.handleWebDav(w, r)
	}))
	defer srv.Close()
	for _, app := range []*App{a, b} {
		if e := writeFileAtomic0600(legadoWebDavConfigPath(app.root), []byte(`{"url":"`+srv.URL+`/webdav","autoSync":true,"allowHttp":true}`)); e != nil {
			t.Fatal(e)
		}
	}
	a.shelfEditsAfterExit(false)
	if requests.Load() != 0 {
		t.Fatal("idle exit made requests")
	}
	offline.Store(true)
	a.shelfEditsAfterExit(true)
	offline.Store(false)
	a.shelfEditsAfterExit(true)
	b.shelfEditsAfterExit(true)
	assertChange(t, b, "旧版书名", "旧版修改", 174)
}

// Exercise the streamed, multi-peer entry point with a historical edit on one
// device, a newer title on another and two versions of the same cover.
func TestEditLANStreamRevisit(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(map[bool]string{false: "historyFirst", true: "newerFirst"}[reverse], func(t *testing.T) {
			a, b, c := editTestBook(t, "AAA"), editTestBook(t, "BBB"), editTestBook(t, "CCC")
			if reverse {
				b, c = c, b
			}
			author := "历史作者"
			if _, err := UpdateShelfBookMeta(b.root, b.getDeviceID(), "历史书名", &author); err != nil {
				t.Fatal(err)
			}
			testBackfill(t, b, 1)
			testChange(t, c, "新版书名", "原作者")
			testSetCover(t, c, 39)
			old, err := c.localEdits()
			if err != nil {
				t.Fatal(err)
			}
			obsolete := coverPath(old[editKey(editTestRead(t, c))].Cover.Value)
			testSetCover(t, c, 183)
			const book = "legado/books/existing.epub"
			for _, app := range []*App{a, b, c} {
				seedLAN(t, app, book, "original", 1)
			}
			var transfers atomic.Int32
			serve := func(x *App) DiscoveredPeer {
				h := x.routes()
				return testLANServe(t, x, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == lanFileAPI && (r.Method == "PUT" || r.Method == "GET") {
						path := r.URL.Query().Get("path")
						if path == obsolete || path == book {
							t.Errorf("unwanted transfer %s", path)
						}
						transfers.Add(1)
					}
					h.ServeHTTP(w, r)
				}))
			}
			testLANPeers(t, serve(b), serve(c))
			run := func() {
				t.Helper()
				req := httptest.NewRequest("POST", "/api/sync/run", strings.NewReader("{}"))
				req.RemoteAddr = "127.0.0.1:1000"
				req.Header.Set("Accept", lanStreamType)
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, req)
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"phase":"核对结果"`) || !strings.Contains(w.Body.String(), `"syncedPeers":2`) || !strings.Contains(w.Body.String(), `"ok":true`) {
					t.Fatal(w.Body)
				}
			}
			run()
			for _, app := range []*App{a, b, c} {
				assertChange(t, app, "新版书名", author, 183)
			}
			testChange(t, b, "新版书名", "更新作者")
			testSetCover(t, c, 88)
			run()
			for _, app := range []*App{a, b, c} {
				assertChange(t, app, "新版书名", "更新作者", 88)
			}
			transfers.Store(0)
			run()
			if transfers.Load() != 0 {
				t.Fatal("repeat transferred files", transfers.Load())
			}
		})
	}
}

func TestEditLANCancelAfterIndex(t *testing.T) {
	a, b := editTestBook(t, "AAA"), editTestBook(t, "BBB")
	testChange(t, b, "书名", "作者")
	testSetCover(t, b, 128)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var indexes atomic.Int32
	var interrupt atomic.Bool
	interrupt.Store(true)
	h := b.routes()
	peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Query().Get("path")
		if r.Method == "GET" && path == editsPath {
			indexes.Add(1)
		}
		if r.Method == "GET" && strings.HasPrefix(path, coverPrefix) && interrupt.Swap(false) {
			cancel()
			return
		}
		h.ServeHTTP(w, r)
	}))
	if _, err := a.syncLAN(ctx, lanBase(peer), "", peer.DeviceID, "auto", nil); err == nil {
		t.Fatal("cancellation reported success")
	}
	assertChange(t, a, "旧名", "原作者", -1)
	if fileExists(a.lanPath(editsPath)) {
		t.Fatal("index published without cover")
	}
	raw, err := os.ReadFile(b.lanPath(editsPath))
	if err != nil {
		t.Fatal(err)
	}
	part := a.partFile(editsPath, editDigest(raw))
	if !fileExists(part) {
		t.Fatal("no reusable index")
	}
	a.lan.verified.Delete(part)
	lanSyncOK(t, a, peer, "auto")
	assertChange(t, a, "书名", "作者", 128)
	if indexes.Load() != 1 {
		t.Fatal("index redownloaded", indexes.Load())
	}
}

func TestEditLANMissingCoverPreflight(t *testing.T) {
	a, b := editTestBook(t, "AAA"), editTestBook(t, "BBB")
	doc := shelfChanges{editKey(editTestRead(t, b)): {Name: shelfValue{Revision: 3, Value: "新名"}, Cover: shelfValue{Revision: 3, Value: strings.Repeat("a", 64)}}}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	seedLAN(t, b, editsPath, string(raw), 1)
	seedLAN(t, b, "book.epub", "body", 1)
	for _, pair := range [][2]*App{{a, b}, {b, a}} {
		h := pair[1].routes()
		var books atomic.Int32
		peer := testLANServe(t, pair[1], http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("path") == "book.epub" && (r.Method == "GET" || r.Method == "PUT") {
				books.Add(1)
			}
			h.ServeHTTP(w, r)
		}))
		if e := syncTestLAN(pair[0], peer); e == nil || !strings.Contains(e.Error(), "同步封面缺失") || books.Load() != 0 || fileExists(a.lanPath(editsPath)) {
			t.Fatalf("broken reference escaped preflight: err=%v, transfers=%d, published=%t", e, books.Load(), fileExists(a.lanPath(editsPath)))
		}
		log, err := os.ReadFile(filepath.Join(pair[0].lanDir(), "last-failure.log"))
		if err != nil || !bytes.Contains(log, []byte("同步封面缺失")) || !bytes.Contains(log, []byte(coverPrefix)) {
			t.Fatalf("missing cover diagnostics: %s %v", log, err)
		}
		assertChange(t, a, "旧名", "原作者", -1)
	}
}
