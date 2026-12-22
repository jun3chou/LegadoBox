package main

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	"sync/atomic"
	"testing"
	"time"
)

func enableTestLAN(t *testing.T, a *App) {
	t.Helper()
	if _, e := a.updateBoxConfig(func(c *BoxConfig) error { c.LanSyncEnabled = true; return nil }); e != nil {
		t.Fatal(e)
	}
}
func testLANApp(t *testing.T, id string) *App {
	t.Helper()
	a := newTestAppNoPin(t.TempDir(), 0, "daemon", id, 0)
	t.Cleanup(a.triggerShutdown)
	_, e := a.updateBoxConfig(func(c *BoxConfig) error { c.DeviceID = id; c.LanSyncEnabled = true; return nil })
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func testLANPeers(t *testing.T, peers ...DiscoveredPeer) {
	orig, subnet := discoverAppUDPPeersFn, discoverSubnetPeersFn
	discoverAppUDPPeersFn = func(*App, int, time.Duration) ([]DiscoveredPeer, error) { return peers, nil }
	discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) { return nil, nil }
	t.Cleanup(func() { discoverAppUDPPeersFn = orig; discoverSubnetPeersFn = subnet })
}
func testLANServe(t *testing.T, a *App, h http.Handler) DiscoveredPeer {
	if h == nil {
		h = a.routes()
	}
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	return DiscoveredPeer{DeviceID: a.getDeviceID(), DeviceName: a.getDeviceID(), IP: u.Hostname(), Port: port, LegadoVersion: "0.7.1", LANProtocol: a.lanProtocol()}
}
func seedLAN(t *testing.T, a *App, path, data string, tm int64) {
	t.Helper()
	if e := a.writeWebDavLocalFile(path, []byte(data), tm); e != nil {
		t.Fatal(e)
	}
}
func checkLAN(t *testing.T, a *App, p, want string) {
	t.Helper()
	b, _, ok, e := a.readWebDavLocalFile(p)
	if e != nil || !ok || string(b) != want {
		t.Fatalf("%s %s got %q expected %q (%v)", a.getDeviceID(), p, b, want, e)
	}
}
func testLANReq(a *App, m, p string, b io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(m, p, b)
	req.RemoteAddr = "127.0.0.1:1000"
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	return w
}
func syncTestLAN(a *App, p DiscoveredPeer) error {
	_, e := a.syncLAN(context.Background(), lanBase(p), "", p.DeviceID, "auto", nil)
	return e
}

const lanTestBook = "kindle-legado/legado/library_v1.json"

func TestLANProgress(t *testing.T) {
	a, b := testLANApp(t, "AAA"), testLANApp(t, "BBB")
	p := testLANServe(t, b, nil)
	for _, tm := range []int64{100, 200} {
		path := strconv.FormatInt(tm, 10) + ".json"
		seedLAN(t, a, path, `{"chapter":80,"updatedAt":200}`, 100)
		seedLAN(t, b, path, `{"chapter":10,"updatedAt":100}`, tm)
		if e := syncTestLAN(a, p); e != nil {
			t.Fatal(e)
		}
		checkLAN(t, b, path, `{"chapter":80,"updatedAt":200}`)
	}
	seedLAN(t, a, lanTestBook, `{"books":{"A":{"chapter":80,"updatedAt":200},"B":{"chapter":90,"updatedAt":1}}}`, 100)
	seedLAN(t, b, lanTestBook, `{"books":{"A":{"chapter":20,"updatedAt":100},"B":{"chapter":5,"updatedAt":2}}}`, 200)
	if e := syncTestLAN(a, p); e != nil {
		t.Fatal(e)
	}
	for _, app := range []*App{a, b} {
		checkLAN(t, app, lanTestBook, `{"books":{"A":{"chapter":80,"updatedAt":200},"B":{"chapter":5,"updatedAt":2}}}`)
	}
	if e := syncTestLAN(a, p); e != nil {
		t.Fatal(e)
	}
	seedLAN(t, a, "opaque", "opaque A", 5)
	seedLAN(t, b, "opaque", "opaque B", 200)
	if e := syncTestLAN(a, p); e == nil {
		t.Fatal("unrecognized conflict was accepted")
	}
	checkLAN(t, a, "opaque", "opaque A")
	checkLAN(t, b, "opaque", "opaque B")
}
func TestLANBatchRollback(t *testing.T) {
	a, b := testLANApp(t, "AAA"), testLANApp(t, "BBB")
	for _, file := range []string{"one", "two", "three"} {
		seedLAN(t, a, file, file, 100)
	}
	h := b.routes()
	n := 0
	peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			n++
			if n == 2 {
				w.WriteHeader(507)
				return
			}
		}
		h.ServeHTTP(w, r)
	}))
	if e := syncTestLAN(a, peer); e == nil {
		t.Fatal("failed transfer reported success")
	}
	if list, e := b.listWebDavManifest(); e != nil || len(list) != 0 || n != 2 {
		t.Fatalf("partial batch exposed, %v %v %d", e, list, n)
	}
	if e := syncTestLAN(a, peer); e != nil {
		t.Fatal(e)
	}
	for _, file := range []string{"one", "two", "three"} {
		checkLAN(t, b, file, file)
	}
}
func TestLANMulti(t *testing.T) {
	a, b, c := testLANApp(t, "AAA"), testLANApp(t, "BBB"), testLANApp(t, "CCC")
	bp, cp := testLANServe(t, b, nil), testLANServe(t, c, nil)
	testLANPeers(t, bp, cp)
	seedLAN(t, b, "b", "b", 100)
	seedLAN(t, c, "c", "c", 200)
	w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader("{}"))
	if !strings.Contains(w.Body.String(), `"syncedPeers":2`) {
		t.Fatal(w.Body)
	}
	for _, app := range []*App{a, b, c} {
		checkLAN(t, app, "b", "b")
		checkLAN(t, app, "c", "c")
	}
}

func waitLANIdle(t *testing.T, a *App) {
	t.Helper()
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
		a.webdavMirrorMu.Lock()
		busy := a.webdavMirrorRunning
		a.webdavMirrorMu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("mirror did not finish")
}
func TestLANDeletionAndReconnect(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	peer := testLANServe(t, b, nil)
	testLANPeers(t)
	seedLAN(t, a, "folder/book", "book", 100)
	seedLAN(t, a, "folder/page", "page", 100)
	if e := syncTestLAN(a, peer); e != nil {
		t.Fatal(e)
	}
	w := testLANReq(a, "DELETE", "/webdav/folder", nil)
	if w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	waitLANIdle(t, a)
	a.lan.index = nil // restart from persistent state
	testLANPeers(t, peer)
	if w = testLANReq(a, "GET", "/webdav/folder/book", nil); w.Code != 404 {
		t.Fatalf("deleted file resurrected %d", w.Code)
	}
	a.mirrorLANBatch(nil)
	for _, app := range []*App{a, b} {
		items, e := app.listWebDavManifest()
		if e != nil || len(items) != 2 || !items[0].Deleted || !items[1].Deleted {
			t.Fatal(items, e)
		}
		if w = testLANReq(app, "GET", "/webdav/folder/page", nil); w.Code != 404 {
			t.Fatal(w.Code)
		}
	}
	seedLAN(t, b, "folder/book", "explicit recreation", 5)
	if e := syncTestLAN(a, peer); e != nil {
		t.Fatal(e)
	}
	checkLAN(t, a, "folder/book", "explicit recreation")
}
func TestLANConcurrentSave(t *testing.T) {
	for _, method := range []string{"GET", "PUT", "heal"} {
		t.Run(method, func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			src, dst := b, a
			if method == "PUT" {
				src, dst = a, b
			}
			seedLAN(t, src, "page", "older", 100)
			h := b.routes()
			peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == lanFileAPI && (r.Method == method || method == "heal" && r.Method == "GET") {
					if e := dst.writeWebDavLocalFile("page", []byte("newer"), 101); e != nil {
						t.Error(e)
					}
				}
				h.ServeHTTP(w, r)
			}))
			if method == "heal" {
				testLANPeers(t, peer)
				testLANReq(a, "GET", "/webdav/page", nil)
			} else if e := syncTestLAN(a, peer); e == nil {
				t.Fatal("stale manifest accepted")
			}
			checkLAN(t, dst, "page", "newer")
		})
	}
}
func TestLANSlowUploadAndNativeCAS(t *testing.T) {
	a := testLANApp(t, "A")
	testLANPeers(t)
	defer waitLANIdle(t, a)
	seedLAN(t, a, "book", "old", 100)
	seedLAN(t, a, "page", "page", 100)
	rd, wr := io.Pipe()
	defer wr.Close()
	done := make(chan int, 1)
	go func() { done <- testLANReq(a, "PUT", "/webdav/book", rd).Code }()
	if _, e := wr.Write([]byte("delayed")); e != nil {
		t.Fatal(e)
	}
	get := make(chan int, 1)
	go func() { get <- testLANReq(a, "GET", "/webdav/page", nil).Code }()
	select {
	case status := <-get:
		if status != 200 {
			t.Fatal(status)
		}
	case <-time.After(time.Second):
		t.Fatal("slow PUT blocked other readers")
	}
	seedLAN(t, a, "book", "new", 101)
	wr.Close()
	if status := <-done; status != 412 {
		t.Fatal(status)
	}
	checkLAN(t, a, "book", "new")
}
func TestLANResumeAndSpace(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	data := strings.Repeat("abcdef", 240000)
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	seedLAN(t, a, "large", data, 100)
	part := b.partFile("large", sum)
	if e := b.receivePart(context.Background(), part, sum, 0, int64(len(data)), strings.NewReader(data[:100000])); e == nil {
		t.Fatal("partial transfer succeeded")
	}
	h := b.routes()
	var offset atomic.Int64
	peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			n, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
			offset.Store(n)
		}
		h.ServeHTTP(w, r)
	}))
	if e := syncTestLAN(a, peer); e != nil {
		t.Fatal(e)
	}
	if offset.Load() != 100000 {
		t.Fatal(offset.Load())
	}
	checkLAN(t, b, "large", data)
	if a.checkSpace(maxWebDavFileBytes+1) != errWebDavPayloadTooLarge {
		t.Fatal("oversize accepted")
	}
	if e := a.checkSpace((512 << 20) + 1); e != nil && e != errLANSpace {
		t.Fatal(e)
	}
	if e := b.receivePart(context.Background(), part, sum, 0, 3, strings.NewReader("bad")); e == nil {
		t.Fatal("bad digest accepted")
	}
}
func TestLANCrashRecovery(t *testing.T) {
	a := testLANApp(t, "A")
	seedLAN(t, a, "old", "before", 100)
	undo := filepath.Join(a.lanDir(), "undo")
	b, _ := json.Marshal(lanUndo{"interrupted", []string{"old", "new"}, []bool{true, false}})
	if e := writeFileAtomic0600(filepath.Join(undo, "journal"), b); e != nil {
		t.Fatal(e)
	}
	if e := os.Rename(a.lanPath("old"), filepath.Join(undo, "0")); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"old", "new"} {
		if e := os.WriteFile(a.lanPath(p), []byte("incomplete"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	a.lan.index = nil
	if _, e := a.listWebDavManifest(); e != nil {
		t.Fatal(e)
	}
	checkLAN(t, a, "old", "before")
	if _, e := os.Stat(a.lanPath("new")); !os.IsNotExist(e) {
		t.Fatal("rollback left new file")
	}
}

func TestLANSyncReportsMissingPeerFile(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	testLANPeers(t, testLANServe(t, b, nil))
	// A file name in a remote error must not trigger re-pairing.
	const path = "进度/HTTP 401.json"
	seedLAN(t, b, path, "{}", 123)
	if err := os.Remove(b.lanPath(path)); err != nil {
		t.Fatal(err)
	}
	w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader("{}"))
	var result struct {
		Outcomes []SyncPeerOutcome `json:"outcomes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || len(result.Outcomes) != 1 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
	if o := result.Outcomes[0]; o.OK || o.NeedsPin || o.Error != "同步失败，对端提示：本地文件缺失，需检查 "+path {
		t.Fatalf("unexpected outcome: %+v", o)
	}
}

func TestLANPeerErrorResponses(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	for _, tt := range []struct {
		name             string
		code             int
		kind, body, want string
	}{
		{"json", 500, "application/json; charset=utf-8", `{"ok":false,"error":"同步索引损坏"}`, "对端提示：同步索引损坏"},
		{"disabled", 403, "application/json", `{"error":"局域网同步已停用"}`, "对端提示：局域网同步已停用"},
		{"empty", 500, "text/plain", "  \n", "对端返回 HTTP 500"},
		{"html", 502, "text/html", "<html>Bad Gateway</html>", "对端返回 HTTP 502"},
		{"malformed", 500, "application/json", "{", "对端返回 HTTP 500"},
		{"oversize", 500, "text/plain", strings.Repeat("x", 4097), "对端返回 HTTP 500"},
		{"long", 500, "text/plain", strings.Repeat("文", 161), "对端提示：" + strings.Repeat("文", 160) + "…"},
		{"version", 409, "", "", "请检查对端同步开关及版本"},
		{"changed", 412, "", "", errLANChanged.Error()},
		{"space", 507, "", "", errLANSpace.Error()},
		{"pin", 401, "", "", errLANUnauthorized.Error()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tt.kind)
				w.WriteHeader(tt.code)
				_, _ = io.WriteString(w, tt.body)
			}))
			out := a.syncSinglePeer(context.Background(), PeerView{
				IP: p.IP, Port: p.Port, DeviceID: p.DeviceID,
				LANProtocol: p.LANProtocol, LegadoVersion: p.LegadoVersion,
			}, "auto")
			if out.OK || out.Error != "同步失败，"+tt.want || out.NeedsPin != (tt.code == 401) {
				t.Fatalf("unexpected outcome: %+v", out)
			}
		})
	}
}

func TestLANPartialAndDisabled(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	bp := testLANServe(t, b, nil)
	cp := testLANServe(t, c, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	testLANPeers(t, bp, cp)
	w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader("{}"))
	if !strings.Contains(w.Body.String(), `"ok":false`) || !strings.Contains(w.Body.String(), "仅同步 1/2") {
		t.Fatal(w.Body)
	}
	_, _ = b.updateBoxConfig(func(c *BoxConfig) error { c.LanSyncEnabled = false; return nil })
	if e := syncTestLAN(a, bp); e == nil {
		t.Fatal("disabled peer participated")
	}
	for _, api := range []string{lanFileAPI, lanListAPI, "/api/sync/run", "/api/sync/peer/reading-merge"} {
		if w = testLANReq(b, "POST", api, bytes.NewReader([]byte("{}"))); w.Code != 403 {
			t.Fatal(api, w.Code)
		}
	}
	b.sleeping.Store(true)
	enableTestLAN(t, b)
	if e := syncTestLAN(a, bp); e == nil || !b.isDeviceSleeping() {
		t.Fatal("sleeping peer participated")
	}
}
func TestLANRemoteWinsAndTies(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	peer := testLANServe(t, b, nil)
	seedLAN(t, a, lanTestBook, `{"chapter":100,"updatedAt":5}`, 100)
	seedLAN(t, b, lanTestBook, `{"chapter":3,"updatedAt":7}`, 2)
	if e := syncTestLAN(a, peer); e != nil {
		t.Fatal(e)
	}
	checkLAN(t, a, lanTestBook, `{"chapter":3,"updatedAt":7}`)
	seedLAN(t, a, lanTestBook, `{"chapter":1,"updatedAt":9}`, 200)
	seedLAN(t, b, lanTestBook, `{"chapter":2,"updatedAt":9}`, 100)
	if e := syncTestLAN(a, peer); e == nil {
		t.Fatal("unresolved tie must be reported")
	}
	checkLAN(t, a, lanTestBook, `{"chapter":1,"updatedAt":9}`)
	checkLAN(t, b, lanTestBook, `{"chapter":2,"updatedAt":9}`)
}

func TestLANUnconditionalPositionAndNativeETag(t *testing.T) {
	a := testLANApp(t, "A")
	testLANPeers(t)
	defer waitLANIdle(t, a)
	seedLAN(t, a, lanTestBook, `{"chapter":80,"updatedAt":200}`, 101)
	w := testLANReq(a, "PUT", "/webdav/"+lanTestBook, strings.NewReader(`{"chapter":10,"updatedAt":100}`))
	if w.Code != 412 {
		t.Fatal("stale unconditional write accepted", w.Code)
	}
	checkLAN(t, a, lanTestBook, `{"chapter":80,"updatedAt":200}`)
	tag := testLANReq(a, "GET", "/webdav/"+lanTestBook, nil).Header().Get("ETag")
	req := httptest.NewRequest("PUT", "/webdav/"+lanTestBook, strings.NewReader(`{"chapter":2,"updatedAt":300}`))
	req.RemoteAddr = "127.0.0.1:101"
	req.Header.Set("If-Match", tag)
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != 204 || w.Header().Get("ETag") == tag {
		t.Fatal(w.Code, w.Body)
	}
	checkLAN(t, a, lanTestBook, `{"chapter":2,"updatedAt":300}`)
}
func TestLANNativeRetryAndSleep(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	seedLAN(t, a, "offline", "offline", 100)
	peer := testLANServe(t, b, nil)
	testLANPeers(t, peer)
	defer waitLANIdle(t, a)
	ctx, done := a.lanContext(context.Background())
	defer done()
	a.setDeviceSleeping(true)
	if ctx.Err() == nil {
		t.Fatal("sleep did not cancel in-flight transfer")
	}
	a.mirrorLANBatch([]string{"offline"})
	if _, _, ok, _ := b.readWebDavLocalFile("offline"); ok {
		t.Fatal("sleep started a mirror")
	}
	a.setDeviceSleeping(false)
	w := testLANReq(a, "PROPFIND", "/webdav/", nil)
	if w.Code != 207 {
		t.Fatal(w.Code, w.Body)
	}
	waitLANIdle(t, a)
	checkLAN(t, b, "offline", "offline")
}
func TestLANReadRepairPrefersDeletion(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	seedLAN(t, b, "page", "old", 100)
	bp := testLANServe(t, b, nil)
	cp := testLANServe(t, c, nil)
	if e := syncTestLAN(c, bp); e != nil {
		t.Fatal(e)
	}
	testLANPeers(t)
	if w := testLANReq(c, "DELETE", "/webdav/page", nil); w.Code != 204 {
		t.Fatal(w.Code)
	}
	waitLANIdle(t, c)
	testLANPeers(t, bp, cp)
	if w := testLANReq(a, "GET", "/webdav/page", nil); w.Code != 404 {
		t.Fatal("resurrected from stale peer", w.Code)
	}
}
