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
	"sync/atomic"
	"testing"
)

const cloudAPI = "/api/sync/cloud-library"

func getCloud(t *testing.T, a *App) cloudLibrary {
	t.Helper()
	w := testLANReq(a, "GET", cloudAPI, nil)
	var data struct{ Library cloudLibrary }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Library.Mode == "" || strings.Contains(w.Body.String(), "secret") {
		t.Fatal(w.Code, w.Body)
	}
	return data.Library
}
func postCloud(t *testing.T, a *App, status int, remove bool, ids ...string) string {
	t.Helper()
	raw, _ := json.Marshal(cloudDelete{IDs: ids, Remove: remove})
	w := testLANReq(a, "POST", cloudAPI, bytes.NewReader(raw))
	if w.Code != status {
		t.Fatal(w.Code, w.Body)
	}
	return w.Body.String()
}

func TestCloudLibraryLAN(t *testing.T) {
	testLANPeers(t)
	src, dst := testLANApp(t, "a"), testLANApp(t, "b")
	peer := testLANServe(t, src, nil)
	const book = "legado/books/推文/春.txt"
	seedLAN(t, src, book, "original", 23)
	seedLAN(t, src, "legado/books/image.jpg", "cover", 23)
	seedLAN(t, src, "elsewhere/books/x.txt", "different directory", 23)
	lanSyncOK(t, dst, peer, "pull")
	seedLAN(t, dst, "legado/books/local.epub", "local", 10)
	write := func(p, data string) {
		t.Helper()
		if err := writeFileAtomic0600(p, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	write(shelfRemovedPath(dst.root), fmt.Sprintf(`{"items":[{"id":"old","bookUrl":"local://%s","name":"旧推文"}]}`, checkDigest("original")))
	shelf := fmt.Sprintf(`[{"id":"book","bookUrl":"local://%s","name":"本机书","author":"作者"}]`, checkDigest("local"))
	write(shelfStatePath(dst.root), shelf)
	copyFile := filepath.Join(dst.root, "kindle-legado/data/books", checkDigest("local"), "book.epub")
	write(copyFile, "local")
	c := getCloud(t, dst)
	if c.Mode != "lan" || len(c.Books) != 2 || fileExists(dst.lanPath(book)) {
		t.Fatal(c)
	}
	one, two := c.Books[0], c.Books[1]
	if !one.OnShelf || one.Author != "作者" || two.File != "推文/春.txt" || !two.Removed || two.Name != "旧推文" {
		t.Fatal(c)
	}
	postCloud(t, dst, 409, false, one.ID, one.ID)
	postCloud(t, dst, 409, false, one.ID, "../legado/books/local.epub")
	checkLAN(t, dst, "legado/books/local.epub", "local")
	postCloud(t, dst, 200, false, one.ID, two.ID)
	waitLANIdle(t, dst)
	if len(getCloud(t, dst).Books) != 0 {
		t.Fatal("deleted originals still listed")
	}
	lanSyncOK(t, dst, peer, "auto")
	if len(getCloud(t, src).Books) != 0 || fileExists(src.lanPath(book)) {
		t.Fatal("tombstone did not propagate")
	}
	checkLAN(t, src, "legado/books/image.jpg", "cover")
	checkLAN(t, src, "elsewhere/books/x.txt", "different directory")
	for p, want := range map[string]string{shelfStatePath(dst.root): shelf, copyFile: "local"} {
		got, e := os.ReadFile(p)
		if e != nil || string(got) != want {
			t.Fatal(p, e)
		}
	}
}

func TestCloudLibraryDetachAndRevision(t *testing.T) {
	testLANPeers(t)
	a := testLANApp(t, "one")
	key := "legado/books/name.epub"
	seedLAN(t, a, key, "old", 1)
	stale := getCloud(t, a).Books[0].ID
	seedLAN(t, a, key, "replacement", 2)
	postCloud(t, a, 409, false, stale)
	checkLAN(t, a, key, "replacement")
	s := fmt.Sprintf(`[{"id":"exact","bookUrl":"local://%s","name":"相同书名"},{"id":"other","name":"相同书名","bookUrl":"local://other"}]`, checkDigest("replacement"))
	if err := writeFileAtomic0600(shelfStatePath(a.root), []byte(s)); err != nil {
		t.Fatal(err)
	}
	current := getCloud(t, a).Books[0]
	old := isLegadoRunningFn
	defer func() { isLegadoRunningFn = old }()
	isLegadoRunningFn = func() bool { return true }
	postCloud(t, a, 409, true, current.ID)
	checkLAN(t, a, key, "replacement")
	isLegadoRunningFn = func() bool { return false }
	body := postCloud(t, a, 200, true, current.ID)
	waitLANIdle(t, a)
	if rows := cloudBindings(shelfStatePath(a.root)); len(rows) != 1 || rows[0].ID != "other" {
		t.Fatal(body, rows)
	}
	if rows := cloudBindings(shelfRemovedPath(a.root)); len(rows) != 1 || rows[0].ID != "exact" {
		t.Fatal(rows)
	}
}

func TestCloudLibraryExternal(t *testing.T) {
	a := newTestAppNoPin(t.TempDir(), 9527, "daemon", "device", 0)
	defer a.triggerShutdown()
	if c := getCloud(t, a); c.Mode != "none" || len(c.Books) > 0 {
		t.Fatal(c)
	}
	var deletes atomic.Int32
	var rev atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "reader" || p != "secret" {
			t.Error("credentials")
			w.WriteHeader(401)
			return
		}
		const dir = "/nas/我的书/books/"
		if r.Method == "DELETE" {
			if r.Header.Get("If-Match") != fmt.Sprintf(`"tag-%d"`, rev.Load()) {
				t.Error("missing revision")
			}
			deletes.Add(1)
			switch r.URL.Path {
			case dir + "A & B#.epub":
				w.WriteHeader(204)
			case dir + "sub/two.pdf":
				w.WriteHeader(412)
			default:
				t.Error("unexpected delete", r.URL.Path)
				w.WriteHeader(400)
			}
			return
		}
		if r.Method != "PROPFIND" || r.Header.Get("Depth") != "1" {
			t.Error("unexpected request", r)
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(207)
		fmt.Fprint(w, `<D:multistatus xmlns:D="DAV:">`)
		item := func(href, kind string) {
			fmt.Fprintf(w, `<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype>%s</D:resourcetype><D:getetag>"tag-%d"</D:getetag><D:getcontentlength>195</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, href, kind, rev.Load())
		}
		switch r.URL.Path {
		case dir:
			item(dir, "<D:collection/>")
			item(dir+"A%20%26%20B%23.epub", "")
			item(dir+"other.json", "")
			item(dir+"sub/", "<D:collection/>")
			item("https://other.example"+dir+"other.txt", "")
			item(dir+"%2e%2e%2Fsecret.txt", "")
			item(dir+"test.epub/", "")
		case dir + "sub/":
			item("two.pdf", "")
		default:
			t.Error("wrong directory", r.URL.Path)
		}
		fmt.Fprint(w, `</D:multistatus>`)
	}))
	defer server.Close()
	cfg := SaveLegadoWebDavRequest{URL: server.URL + "/nas/", Username: "reader", Password: "secret", AllowHttp: true, AndroidProgress: &AndroidProgressConfig{Directory: "我的书"}}
	if err := SaveLegadoWebDavFullConfig(a.root, cfg); err != nil {
		t.Fatal(err)
	}
	c := getCloud(t, a)
	if c.Mode != "dav" || len(c.Books) != 2 || c.Books[0].File != "A & B#.epub" || c.Books[1].File != "sub/two.pdf" {
		t.Fatal(c)
	}
	rev.Add(1)
	postCloud(t, a, 409, false, c.Books[0].ID)
	if deletes.Load() != 0 {
		t.Fatal("stale selection deleted")
	}
	c = getCloud(t, a)
	result := postCloud(t, a, 200, false, c.Books[0].ID, c.Books[1].ID)
	if deletes.Load() != 2 || !strings.Contains(result, c.Books[0].ID) || strings.Contains(result, c.Books[1].ID) || !strings.Contains(result, "未确认") {
		t.Fatal(result)
	}
	_, err := a.updateBoxConfig(func(cfg *BoxConfig) error { cfg.LanSyncEnabled = true; return nil })
	if err != nil {
		t.Fatal(err)
	}
	postCloud(t, a, 409, false, c.Books[1].ID)
	if deletes.Load() != 2 {
		t.Fatal("cross-source deletion")
	}
}

func TestCloudLibraryGuards(t *testing.T) {
	a := testLANApp(t, "guard")
	a.requirePin = true
	for _, method := range []string{"GET", "POST"} {
		if w := testLANReq(a, method, cloudAPI, nil); w.Code != 401 {
			t.Fatal(method, w.Code)
		}
	}
	a.requirePin = false
	a.sleeping.Store(true)
	if w := testLANReq(a, "GET", cloudAPI, nil); w.Code != 409 || !a.isDeviceSleeping() {
		t.Fatal("sleeping device", w.Code)
	}
	a.sleeping.Store(false)
	const file = "legado/books/test.txt"
	seedLAN(t, a, file, "one", 1)
	a.webdavETagCache = nil // simulate first visit after restart
	c := getCloud(t, a)
	if len(c.Books) != 1 || len(a.webdavETagCache) > 0 {
		t.Fatal("browsing hashed indexed bodies")
	}
	if err := os.WriteFile(a.lanPath(file), []byte("two"), 0600); err != nil {
		t.Fatal(err)
	}
	postCloud(t, a, 409, false, c.Books[0].ID)
	checkLAN(t, a, file, "two")
	if err := os.Rename(a.lanPath("legado/books"), a.lanPath("legado/copy")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a.lanPath("legado/copy"), a.lanPath("legado/books")); err != nil {
		t.Fatal(err)
	}
	if w := testLANReq(a, "GET", cloudAPI, nil); w.Code == 200 {
		t.Fatal("followed linked directory")
	}
	index := testLANReq(a, "GET", "/", nil)
	js := testLANReq(a, "GET", "/assets/cloud-library.js", nil)
	if !strings.Contains(index.Body.String(), "/assets/cloud-library.js?v=") || js.Code != 200 || !strings.Contains(js.Body.String(), cloudAPI) {
		t.Fatal("missing versioned asset")
	}
}
