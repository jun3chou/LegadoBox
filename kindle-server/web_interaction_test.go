//go:build webtest

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run via npm --prefix tests/web test. Use the embedded page and API on loopback,
// without starting device discovery, background jobs or the update checker.
func TestWebInteractions(t *testing.T) {
	root := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("kindle-legado/VERSION", "0.6.1\n")
	write("kindle-legado/data/source-state/kindle-shelf.json", `[
		{"id":"b1","name":"江南游记","author":"林青","source":"local-book","bookUrl":"local://one","lastOpened":200},
		{"id":"b2","name":"山海笔记","author":"顾明","source":"local-book","bookUrl":"local://two","lastOpened":100}
	]`)
	write("documents/example.txt", "sample")
	app := newTestAppNoPin(root, 9527, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()
	server := httptest.NewServer(app.routes())
	defer server.Close()

	mockDav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "reader" || p != "secret123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == "PROPFIND" {
			w.WriteHeader(http.StatusMultiStatus)
			if strings.HasPrefix(r.URL.Path, "/nas/SciFi") {
				_, _ = w.Write([]byte(`<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/nas/SciFi/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/nas/SciFi/%E4%B8%89%E4%BD%93.epub</D:href><D:propstat><D:prop><D:getcontentlength>4096</D:getcontentlength><D:getlastmodified>Mon, 15 Dec 2026 08:00:00 GMT</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
				return
			}
			if strings.HasPrefix(r.URL.Path, "/alist") {
				_, _ = w.Write([]byte(`<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/alist/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/alist/AlistBook.epub</D:href><D:propstat><D:prop><D:getcontentlength>1024</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
				return
			}
			_, _ = w.Write([]byte(`<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/nas/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/nas/SciFi/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/nas/SlowBook.epub</D:href><D:propstat><D:prop><D:getcontentlength>2048</D:getcontentlength><D:getlastmodified>Mon, 15 Dec 2026 08:00:00 GMT</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/nas/Another.epub</D:href><D:propstat><D:prop><D:getcontentlength>1024</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/nas/SlowBook.epub" {
			w.Header().Set("Content-Length", "2048")
			chunk := strings.Repeat("A", 512)
			for i := 0; i < 4; i++ {
				_, _ = fmt.Fprint(w, chunk)
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
				time.Sleep(250 * time.Millisecond)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockDav.Close()

	cmd := exec.Command("node", "--test",
		"interactions-nav.test.mjs",
		"interactions-shelf.test.mjs",
		"interactions-discover.test.mjs",
		"interactions-device.test.mjs",
		"find-books.test.mjs",
		"local-reader.test.mjs",
	)
	cmd.Dir = filepath.Join("..", "tests", "web")
	cmd.Env = append(os.Environ(), "BOX_TEST_URL="+server.URL, "BOX_WEBDAV_MOCK_URL="+mockDav.URL)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
