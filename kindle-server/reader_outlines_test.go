package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestReaderOutlines(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	h := app.routes()
	request := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	plain := request("GET", "/api/shelf", "")
	if strings.Contains(plain.Body.String(), "readerVersion") || strings.Contains(plain.Body.String(), "readerProgress") {
		t.Fatal("metadata leaked into old shelf")
	}
	shelf := request("GET", "/api/shelf?reader=1", "")
	var s struct{ Items []ShelfBook }
	if json.Unmarshal(shelf.Body.Bytes(), &s) != nil || len(s.Items) != 3 {
		t.Fatal(shelf.Body.String())
	}
	var version string
	for _, b := range s.Items {
		if b.ID == "b_epub" {
			version = b.ReaderVersion
			if b.ReaderProgress == nil || b.ReaderProgress.Offset != 12 {
				t.Fatal("missing position")
			}
		}
	}
	path := "/api/reader/outlines"
	res := request("POST", path, `{"ids":["b_epub","b_online","b_pdf","../b_epub","missing","b_epub"]}`)
	var data struct {
		Outlines map[string]struct {
			Version, Sha256 string
			Chapters        []ReaderChapterMeta
			Annotations     []ReaderAnnotationItem
		}
	}
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &data) != nil || len(data.Outlines) != 1 {
		t.Fatal(res.Body.String())
	}
	b := data.Outlines["b_epub"]
	book := filepath.Join(root, "kindle-legado", "data", "books", "h_epub1", "book.epub")
	sum, _ := sha256FileHex(book)
	if version == "" || b.Version != version || b.Sha256 != sum || len(b.Chapters) != 2 || len(b.Annotations) != 1 {
		t.Fatal(b)
	}
	if request("GET", path, "").Code != 405 || request("POST", path, `{"ids":["a","b","c","d","e","f","g"]}`).Code != 400 {
		t.Fatal("batch limits")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readerDigest(ctx, book); err == nil {
		t.Fatal("digest ignored cancel")
	}
}
