package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWebDavBookConnectionErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&net.DNSError{IsNotFound: true}, "DNS 找不到"},
		{&net.DNSError{IsTimeout: true}, "DNS 超时"},
		{&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, "拒绝连接"},
		{&net.OpError{Op: "dial", Err: context.DeadlineExceeded}, "连接服务器超时"},
		{&net.OpError{Op: "proxyconnect", Err: syscall.ECONNREFUSED}, "代理服务器"},
		{errors.New("net/http: TLS handshake timeout"), "握手超时"},
		{x509.HostnameError{}, "域名不匹配"},
		{x509.CertificateInvalidError{Reason: x509.Expired}, "证书已过期"},
		{x509.UnknownAuthorityError{}, "签发机构"},
		{http.ErrSchemeMismatch, "明文 HTTP"},
		{io.ErrUnexpectedEOF, "关闭了连接"},
		{context.DeadlineExceeded, "等待 WebDAV 服务器响应超时"},
		{errors.New("unrecognized private-detail"), "连接 WebDAV 失败"},
	} {
		err := &url.Error{Op: "PROPFIND", URL: "https://private-detail.invalid/dav", Err: tc.err}
		msg := friendlyWebDavError(0, err).Error()
		if !strings.Contains(msg, tc.want) || strings.Contains(msg, "private-detail") {
			t.Errorf("want %q, got %q", tc.want, msg)
		}
	}
}

func TestWebDavBookTestEndpointErrors(t *testing.T) {
	app := newTestAppNoPin(t.TempDir(), 0, "manual", "test", 0)
	defer app.triggerShutdown()
	for _, tc := range []struct {
		code int
		want string
	}{
		{401, "认证失败（401）"}, {407, "代理认证失败（407）"},
		{504, "网关等待上游响应超时（504）"}, {207, "关闭了连接"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(tc.code)
			_, _ = io.WriteString(w, "private-detail")
		}))
		data, _ := json.Marshal(map[string]string{"url": srv.URL, "username": "reader", "password": "private-detail"})
		w := httptest.NewRecorder()
		app.handleWebDavBooksSourceTest(w, httptest.NewRequest("POST", "/api/webdav-books/source/test", bytes.NewReader(data)))
		srv.Close()
		if w.Code != 502 || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), "private-detail") {
			t.Errorf("WebDAV %d: HTTP %d %s", tc.code, w.Code, w.Body)
		}
	}
}

func TestWebDavBooksPropfindParsingAndFiltering(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)

	xmlBody := `<?xml version="1.0" encoding="utf-8"?>
<multistatus xmlns="DAV:">
  <response>
    <href>/dav/Books/</href>
    <propstat>
      <prop><resourcetype><collection/></resourcetype></prop>
      <status>HTTP/1.1 200 OK</status>
    </propstat>
  </response>
  <response>
    <href>/dav/Books/%E7%A7%91%E5%B9%BB%E5%B0%8F%E8%AF%B4/</href>
    <propstat>
      <prop><displayname>科幻小说</displayname><resourcetype><collection/></resourcetype></prop>
      <status>HTTP/1.1 200 OK</status>
    </propstat>
  </response>
  <response>
    <href>/dav/Books/.hidden/</href>
    <propstat>
      <prop><resourcetype><collection/></resourcetype></prop>
      <status>HTTP/1.1 200 OK</status>
    </propstat>
  </response>
  <response>
    <href>/dav/Books/%E4%B8%89%E4%BD%93.epub</href>
    <propstat>
      <prop><getcontentlength>2048</getcontentlength><getlastmodified>Mon, 15 Dec 2026 08:00:00 GMT</getlastmodified></prop>
      <status>HTTP/1.1 200 OK</status>
    </propstat>
  </response>
  <response>
    <href>/dav/Books/cover.jpg</href>
    <propstat>
      <prop><getcontentlength>512</getcontentlength></prop>
      <status>HTTP/1.1 200 OK</status>
    </propstat>
  </response>
  <response>
    <href>/dav/Books/.DS_Store</href>
    <propstat>
      <prop><getcontentlength>64</getcontentlength></prop>
      <status>HTTP/1.1 200 OK</status>
    </propstat>
  </response>
</multistatus>`

	entries, err := parseWebDavPropfindXML([]byte(xmlBody), "https://nas.local/dav/Books", "/", root)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries (1 dir + 1 epub), got %d: %+v", len(entries), entries)
	}
	if entries[0].Type != "dir" || entries[0].Name != "科幻小说" || entries[0].Path != "/科幻小说" {
		t.Fatalf("unexpected dir entry: %+v", entries[0])
	}
	if entries[1].Type != "file" || entries[1].Name != "三体.epub" || entries[1].Ext != "EPUB" || entries[1].Size != 2048 {
		t.Fatalf("unexpected file entry: %+v", entries[1])
	}

	if _, err := sanitizeWebDavRelPath("../secret.epub"); err == nil {
		t.Fatalf("expected path traversal error")
	}
}

func TestWebDavBooksRedirectStripsAuthAndDigestFallback(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)

	var cdnSawAuth string
	cdnSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnSawAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Length", "11")
		_, _ = w.Write([]byte("EPUBCONTENT"))
	}))
	defer cdnSrv.Close()

	digestAttempts := 0
	davSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if r.Method == "PROPFIND" {
			if !strings.HasPrefix(auth, "Digest ") {
				digestAttempts++
				w.Header().Set("WWW-Authenticate", `Digest realm="books", nonce="abc123", qop="auth", algorithm=MD5`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response><d:response><d:href>/dav/book.epub</d:href><d:propstat><d:prop><d:getcontentlength>11</d:getcontentlength></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/dav/book.epub" {
			http.Redirect(w, r, cdnSrv.URL+"/dl/book.epub", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer davSrv.Close()

	src := WebDavBookSource{
		ID:       "wd_test",
		Name:     "DigestNAS",
		URL:      davSrv.URL + "/dav",
		Username: "alice",
		Password: "secret",
	}

	entries, _, err := listWebDavBooksDir(context.Background(), root, src, "/")
	if err != nil {
		t.Fatalf("digest list failed: %v", err)
	}
	if digestAttempts != 1 || len(entries) != 1 || entries[0].Name != "book.epub" {
		t.Fatalf("unexpected digest list result: attempts=%d entries=%+v", digestAttempts, entries)
	}

	destDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	book, err := stageWebDavBook(context.Background(), root, src, "/book.epub", 11, destDir, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	written := book.size
	dst, err := book.publish()
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	if cdnSawAuth != "" {
		t.Fatalf("cross-origin 302 redirect leaked Authorization header: %q", cdnSawAuth)
	}
	if written != 11 || filepath.Base(dst) != "book.epub" {
		t.Fatalf("unexpected downloaded file: %s (%d bytes)", dst, written)
	}
}

func TestWebDavBooksHandlersCRUDPasswordReorderAndDownloadCancel(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)

	slowGate := make(chan struct{})
	davSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "reader" || p != "pass123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == "PROPFIND" {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/slow.epub</D:href><D:propstat><D:prop><D:getcontentlength>1024</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/slow.epub" {
			w.Header().Set("Content-Length", "1024")
			_, _ = w.Write([]byte("HEAD"))
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			select {
			case <-slowGate:
			case <-r.Context().Done():
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer func() {
		close(slowGate)
		davSrv.Close()
	}()

	app := newTestAppNoPin(root, 9527, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()

	postJSON := func(handler func(http.ResponseWriter, *http.Request), path string, payload any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		handler(rec, req)
		return rec
	}

	// 1. Save two sources
	r1 := postJSON(app.handleWebDavBooksSourceSave, "/api/webdav-books/source/save", map[string]any{
		"name":     "NAS1",
		"url":      davSrv.URL,
		"username": "reader",
		"password": "pass123",
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("save1 failed: %s", r1.Body.String())
	}
	var res1 struct {
		SavedID string                   `json:"savedId"`
		Sources []WebDavBookSourcePublic `json:"sources"`
	}
	_ = json.Unmarshal(r1.Body.Bytes(), &res1)
	id1 := res1.SavedID

	r2 := postJSON(app.handleWebDavBooksSourceSave, "/api/webdav-books/source/save", map[string]any{
		"name":     "NAS2",
		"url":      davSrv.URL,
		"username": "reader",
		"password": "other",
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("save2 failed: %s", r2.Body.String())
	}
	var res2 struct {
		SavedID string `json:"savedId"`
	}
	_ = json.Unmarshal(r2.Body.Bytes(), &res2)
	id2 := res2.SavedID

	// 2. Status must never expose password
	stRec := httptest.NewRecorder()
	app.handleWebDavBooksStatus(stRec, httptest.NewRequest(http.MethodGet, "/api/webdav-books/status", nil))
	if strings.Contains(stRec.Body.String(), "pass123") || strings.Contains(stRec.Body.String(), `"password"`) {
		t.Fatalf("status leaked password: %s", stRec.Body.String())
	}

	// 3. Edit source1 with keepPassword=true preserves "pass123"
	rEdit := postJSON(app.handleWebDavBooksSourceSave, "/api/webdav-books/source/save", map[string]any{
		"id":           id1,
		"name":         "NAS1-Renamed",
		"url":          davSrv.URL,
		"username":     "reader",
		"password":     "",
		"keepPassword": true,
	})
	if rEdit.Code != http.StatusOK {
		t.Fatalf("edit failed: %s", rEdit.Body.String())
	}
	rTest := postJSON(app.handleWebDavBooksSourceTest, "/api/webdav-books/source/test", map[string]any{
		"id":           id1,
		"url":          davSrv.URL,
		"username":     "reader",
		"password":     "",
		"keepPassword": true,
	})
	if rTest.Code != http.StatusOK {
		t.Fatalf("test with keepPassword failed: %s", rTest.Body.String())
	}

	// 4. Reorder sources: [id2, id1]
	rOrder := postJSON(app.handleWebDavBooksSourceReorder, "/api/webdav-books/source/reorder", map[string]any{
		"ids": []string{id2, id1},
	})
	if rOrder.Code != http.StatusOK {
		t.Fatalf("reorder failed: %s", rOrder.Body.String())
	}
	var orderRes struct {
		Sources []WebDavBookSourcePublic `json:"sources"`
	}
	_ = json.Unmarshal(rOrder.Body.Bytes(), &orderRes)
	if len(orderRes.Sources) != 2 || orderRes.Sources[0].ID != id2 || orderRes.Sources[1].ID != id1 {
		t.Fatalf("unexpected reorder result: %+v", orderRes.Sources)
	}

	// 5. Download & cancel cleans up .part file
	rDl := postJSON(app.handleWebDavBooksDownload, "/api/webdav-books/download", map[string]any{
		"id":   id1,
		"path": "/slow.epub",
		"name": "slow.epub",
		"size": 1024,
	})
	if rDl.Code != http.StatusOK {
		t.Fatalf("download start failed: %s", rDl.Body.String())
	}
	parts := func() int {
		matches, _ := filepath.Glob(filepath.Join(root, "kindle-legado", "inbox", "books", ".webdav-*.part"))
		return len(matches)
	}
	deadline := time.Now().Add(2 * time.Second)
	for parts() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if parts() != 1 {
		t.Fatal("expected one staged book")
	}
	task := app.snapshotWebDavBooksTask()
	cancelURL := "/api/webdav-books/download/cancel?id="
	stale := postJSON(app.handleWebDavBooksDownloadCancel, cancelURL+"stale", map[string]any{})
	if !strings.Contains(stale.Body.String(), `"cancelled":false`) {
		t.Fatal("stale ID should not cancel a newer task")
	}
	rCancel := postJSON(app.handleWebDavBooksDownloadCancel, cancelURL+task.TaskID, map[string]any{})
	if rCancel.Code != http.StatusOK || !strings.Contains(rCancel.Body.String(), `"cancelled":true`) {
		t.Fatal(rCancel.Body.String())
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && app.snapshotWebDavBooksTask().State != "cancelled" {
		time.Sleep(10 * time.Millisecond)
	}
	if parts() != 0 || app.snapshotWebDavBooksTask().State != "cancelled" {
		t.Fatal("cancel should complete only after cleanup")
	}

	// 6. Delete active source falls back to remaining source
	rDel := postJSON(app.handleWebDavBooksSourceDelete, "/api/webdav-books/source/delete", map[string]any{
		"id": id2,
	})
	if rDel.Code != http.StatusOK {
		t.Fatalf("delete failed: %s", rDel.Body.String())
	}
	var delRes struct {
		Sources []WebDavBookSourcePublic `json:"sources"`
	}
	_ = json.Unmarshal(rDel.Body.Bytes(), &delRes)
	if len(delRes.Sources) != 1 || delRes.Sources[0].ID != id1 {
		t.Fatalf("unexpected sources after delete: %+v", delRes.Sources)
	}
}

func TestWebDavBooksListShelfStatusReflectsRemoval(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)

	davSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PROPFIND" {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/mybook.epub</D:href><D:propstat><D:prop><D:getcontentlength>1024</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer davSrv.Close()

	app := newTestAppNoPin(root, 9527, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()

	const bookHash = "deadbeef1234567890"
	if err := saveWebDavBooksConfig(root, WebDavBooksConfig{
		ActiveID: "wd_1",
		Sources: []WebDavBookSource{
			{ID: "wd_1", Name: "NAS", URL: davSrv.URL},
		},
		DownloadedBooks: map[string]string{
			"wd_1:/mybook.epub": bookHash,
		},
	}); err != nil {
		t.Fatal(err)
	}

	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	queryImported := func() bool {
		rec := httptest.NewRecorder()
		app.handleWebDavBooksList(rec, httptest.NewRequest(http.MethodGet, "/api/webdav-books/list?id=wd_1&path=/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("list failed: %s", rec.Body.String())
		}
		var out struct {
			Items []WebDavBookEntry `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Items) != 1 {
			t.Fatalf("expected 1 item, got %d", len(out.Items))
		}
		return out.Items[0].Imported
	}

	// Book present on shelf -> imported: true
	_ = os.WriteFile(shelfPath, []byte(`[{"id":"b1","name":"mybook","bookUrl":"local://`+bookHash+`"}]`), 0o644)
	if !queryImported() {
		t.Fatalf("expected imported=true while book is on shelf")
	}

	// Book removed from shelf -> imported: false
	_ = os.WriteFile(shelfPath, []byte(`[]`), 0o644)
	if queryImported() {
		t.Fatalf("expected imported=false after book removed from shelf")
	}
}

func TestWebDavBooksEndpointChanges(t *testing.T) {
	root := t.TempDir()
	src := WebDavBookSource{ID: "a", URL: "https://example.org/books", Username: "reader", Password: "dummy"}
	cfg := WebDavBooksConfig{ActiveID: src.ID, Sources: []WebDavBookSource{src}, DownloadedBooks: map[string]string{"a:/1.epub": "old"}, InboxNames: map[string]string{"a:/1.epub": "first.epub"}}
	req := webdavBookSourcePayload{ID: src.ID, Username: src.Username, URL: src.URL, KeepPassword: true}
	for _, addr := range []string{"http://example.org/books", "https://other.example.org/books", "https://example.org:444/books", "https://u:pw@example.org/books"} {
		req.URL = addr
		if _, err := resolveSourceFromPayload(cfg, req); err == nil {
			t.Errorf("should reject credential reuse for %s", addr)
		}
	}
	req.URL = src.URL
	req.Username = "other"
	if _, err := resolveSourceFromPayload(cfg, req); err == nil {
		t.Fatal("retained password when account changed")
	}
	req.Username = src.Username
	req.ProxyURL = "http://reader:dummy@proxy.test"
	if _, err := resolveSourceFromPayload(cfg, req); err == nil {
		t.Fatal("accepted proxy credentials in URL")
	}
	public, _ := json.Marshal(buildWebDavBooksPublicStatus(WebDavBooksConfig{Sources: []WebDavBookSource{{URL: "https://a:dummy@example.org", ProxyURL: req.ProxyURL}}}))
	if bytes.Contains(public, []byte("dummy")) {
		t.Fatal("status contains URL credentials")
	}
	if err := saveWebDavBooksConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	app := newTestAppNoPin(root, 9527, "manual", "test", time.Hour)
	defer app.triggerShutdown()
	req.ProxyURL = ""
	req.URL = "https://example.org/new"
	body, _ := json.Marshal(req)
	rec := httptest.NewRecorder()
	app.handleWebDavBooksSourceSave(rec, httptest.NewRequest("POST", "/", bytes.NewReader(body)))
	updated := app.getWebDavBooksConfig()
	if rec.Code != 200 || len(updated.DownloadedBooks) != 0 || len(updated.InboxNames) != 0 || updated.Sources[0].Password != src.Password {
		t.Fatal("root change did not invalidate download history")
	}
	for _, query := range []string{"?id=deleted", "?id=a&revision=" + src.revision()} {
		rec = httptest.NewRecorder()
		app.handleWebDavBooksList(rec, httptest.NewRequest("GET", "/"+query, nil))
		if rec.Code != 409 {
			t.Fatalf("invalid source %s returned %d", query, rec.Code)
		}
	}
	rec = httptest.NewRecorder()
	app.handleWebDavBooksDownload(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"a","revision":"stale","path":"/1.epub"}`)))
	if rec.Code != 409 || app.snapshotWebDavBooksTask() != nil {
		t.Fatal("started download for stale library")
	}
}

func TestWebDavBooksDirectorySemantics(t *testing.T) {
	root := t.TempDir()
	body := `<multistatus xmlns="DAV:"><response><href>https://example.org/books/O%27Reilly%2520vol.epub</href><propstat><prop><displayname>Readable title</displayname></prop></propstat></response><response><href>/books/other/book.txt</href></response></multistatus>`
	items, err := parseWebDavPropfindXML([]byte(body), "https://example.org/books", "/", root)
	if err != nil || len(items) != 1 || items[0].Path != "/O'Reilly%20vol.epub" || items[0].Name != "Readable title" || items[0].Ext != "EPUB" {
		t.Fatalf("unexpected directory %v %v", items, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/denied/" && r.Header.Get("Depth") == "1" {
			w.WriteHeader(403)
			return
		}
		if r.URL.Path == "/portal/" {
			_, _ = w.Write([]byte("<html>Sign in</html>"))
			return
		}
		w.WriteHeader(207)
		_, _ = w.Write([]byte(`<multistatus xmlns="DAV:"/>`))
	}))
	defer srv.Close()
	for _, p := range []string{"/denied", "/portal"} {
		if _, err := testWebDavBookSource(context.Background(), root, WebDavBookSource{URL: srv.URL + p}); err == nil {
			t.Fatalf("false positive %s", p)
		}
	}
}

func TestWebDavBooksStageAndPublish(t *testing.T) {
	root := t.TempDir()
	inbox := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/part.txt":
			w.Header().Set("Content-Range", "bytes 0-3/8192")
			w.WriteHeader(206)
		case "/sign.epub":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>Sign in</html>"))
			return
		case "/chunked.txt":
			w.(http.Flusher).Flush()
		case "/stalled.txt":
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte("data"))
	}))
	defer srv.Close()
	src := WebDavBookSource{URL: srv.URL}
	for _, tt := range []struct {
		path string
		size int64
	}{{"/part.txt", 4}, {"/sign.epub", 0}, {"/short.txt", 5}, {"/chunked.txt", 5}, {"/stalled.txt", 0}} {
		if _, err := stageWebDavBook(context.Background(), root, src, tt.path, tt.size, inbox, 150*time.Millisecond, nil); err == nil {
			t.Errorf("should reject %s", tt.path)
		}
		if files, _ := os.ReadDir(inbox); len(files) != 0 {
			t.Fatalf("leaked files %v", files)
		}
	}
	old := filepath.Join(inbox, "book.fb2.zip")
	if err := os.WriteFile(old, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	book, err := stageWebDavBook(context.Background(), root, src, "/a/book.fb2.zip", 4, inbox, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	dst, err := book.publish()
	if err != nil || filepath.Base(dst) != "book (1).fb2.zip" {
		t.Fatalf("publish %s, %v", dst, err)
	}
	if b, _ := os.ReadFile(old); string(b) != "old" {
		t.Fatal("overwrote pending file")
	}
	if hash, _ := sha256FileHex(dst); hash != book.hash {
		t.Fatal("hash mismatch")
	}
}

func TestWebDavBooksImportHandoff(t *testing.T) {
	root := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("data")) }))
	defer srv.Close()
	src := WebDavBookSource{ID: "src", URL: srv.URL}
	if err := saveWebDavBooksConfig(root, WebDavBooksConfig{Sources: []WebDavBookSource{src}}); err != nil {
		t.Fatal(err)
	}
	app := newTestAppNoPin(root, 9527, "manual", "test", time.Hour)
	defer app.triggerShutdown()
	old := runLocalBookImportFn
	defer func() { runLocalBookImportFn = old }()
	called := false
	runLocalBookImportFn = func(root string) ImportResult {
		called = true
		rec := httptest.NewRecorder()
		app.handleWebDavBooksDownloadCancel(rec, httptest.NewRequest("POST", "/?id=test", nil))
		if !strings.Contains(rec.Body.String(), `"cancelled":false`) {
			t.Fatal("cannot cancel after handoff")
		}
		return ImportResult{FailedCount: 1, Items: []ImportBookOutcome{{Name: "book.txt", Status: "imported"}, {Name: "other.txt", Status: "failed"}}}
	}
	ctx, cancel := context.WithCancel(context.Background())
	app.webdavBooksTask = &WebDavBooksDownloadTask{TaskID: "test", State: "downloading"}
	app.webdavBooksTaskCancel = cancel
	app.runWebDavBooksDownloadTask(ctx, cancel, "test", src, "/book.txt", 4)
	task := app.snapshotWebDavBooksTask()
	if !called || task.State != "done" || task.PendingImport {
		t.Fatalf("unexpected final task %+v", task)
	}
}
