package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWebDavBooksDeviceReference(t *testing.T) {
	root := t.TempDir()
	a := newTestAppNoPin(root, 9527, "manual", "TestKindle", time.Hour)
	defer a.triggerShutdown()
	// An actual loopback WebDAV service checks the account used for each request.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || (u != "demo-reader" && u != "other-reader") || p != "rotated-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != "PROPFIND" {
			w.WriteHeader(405)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(`<D:multistatus xmlns:D="DAV:"><D:response><D:href>/book.epub</D:href><D:propstat><D:prop><D:getcontentlength>64</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
	}))
	defer server.Close()
	write := func(url, user, password string) {
		t.Helper()
		err := SaveLegadoWebDavFullConfig(root, SaveLegadoWebDavRequest{URL: url, Username: user, Password: password, AllowHttp: true})
		if err != nil {
			t.Fatal(err)
		}
	}
	call := func(handler http.HandlerFunc, path string, payload any, want int) map[string]any {
		t.Helper()
		method := "GET"
		if payload != nil {
			method = "POST"
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(method, "/api/webdav-books/"+path, bytes.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s got %d, want %d", path, rec.Code, want)
		}
		if strings.Contains(rec.Body.String(), "-test") || strings.Contains(rec.Body.String(), `"password"`) {
			t.Fatal("device secret in response")
		}
		var data map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	read := func() string {
		t.Helper()
		return call(a.handleWebDavBooksStatus, "status?device=1", nil, 200)["revision"].(string)
	}
	write(server.URL, "demo-reader", "initial-test")
	rev := read()
	form := map[string]string{"deviceRevision": rev, "name": "图书"}
	saved := call(a.handleWebDavBooksSourceSave, "source/save", form, 200)
	id := saved["savedId"].(string)
	stored, err := os.ReadFile(webdavBooksConfigFilePath(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"-test", "demo-reader", server.URL, "password", "username"} {
		if bytes.Contains(stored, []byte(word)) {
			t.Fatal("reference copied account details")
		}
	}
	status := call(a.handleWebDavBooksStatus, "status", nil, 200)
	pub := status["sources"].([]any)[0].(map[string]any)
	if pub["useDevice"] != true || pub["revision"] != rev || pub["url"] != "" || pub["username"] != nil {
		t.Fatal("invalid public reference")
	}
	write(server.URL, "demo-reader", "rotated-test")
	if read() != rev {
		t.Fatal("password change invalidated reference")
	}
	call(a.handleWebDavBooksSourceTest, "source/test", form, 200)
	listing := call(a.handleWebDavBooksList, "list?id="+id+"&revision="+rev, nil, 200)
	if len(listing["items"].([]any)) != 1 {
		t.Fatal("expected sample book")
	}
	// No client overrides of the target, proxy or account.
	for _, field := range []string{"url", "proxyUrl", "username", "password"} {
		call(a.handleWebDavBooksSourceTest, "source/test", map[string]string{"deviceRevision": rev, field: "override"}, 400)
	}
	write(server.URL+"/other", "demo-reader", "rotated-test")
	call(a.handleWebDavBooksList, "list?id="+id, nil, 409)
	call(a.handleWebDavBooksSourceSave, "source/save", form, 400)
	write(server.URL, "other-reader", "rotated-test")
	call(a.handleWebDavBooksList, "list?id="+id, nil, 409)
	call(a.handleWebDavBooksDownload, "download", map[string]string{"id": id, "path": "/book.epub"}, 409)
	next := read()
	if next == rev {
		t.Fatal("account change requires confirmation")
	}
	form["id"], form["revision"], form["deviceRevision"] = id, rev, next
	call(a.handleWebDavBooksSourceTest, "source/test", form, 409)
	call(a.handleWebDavBooksSourceSave, "source/save", form, 200)
	call(a.handleWebDavBooksList, "list?id="+id+"&revision="+rev, nil, 409)
	call(a.handleWebDavBooksList, "list?id="+id+"&revision="+next, nil, 200)
	call(a.handleWebDavBooksSourceDelete, "source/delete", map[string]string{"id": id}, 200)
	if read() != next {
		t.Fatal("removing a library changed device config")
	}
	write("http://127.0.0.1:9527/webdav/", "", "")
	call(a.handleWebDavBooksStatus, "status?device=1", nil, 409)
	write("", "", "")
	call(a.handleWebDavBooksStatus, "status?device=1", nil, 409)
}
