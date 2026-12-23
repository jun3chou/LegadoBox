package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeCommitFences(t *testing.T) {
	r := t.TempDir()
	seedReaderSyncTestBook(t, r)
	h := newTestAppNoPin(r, 9527, "daemon", "test", 0).routes()
	p := filepath.Join(r, "kindle-legado/data/progress/b_epub.json")
	before, _ := os.ReadFile(p)
	check := func(extra string, status int) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/reader/sync", strings.NewReader(`{"bookId":"b_epub","applyProgress":true,"progress":{"chapterIndex":1}`+extra+`}`)))
		b, _ := os.ReadFile(p)
		if rec.Code != status || string(b) != string(before) {
			t.Fatal(rec.Code, rec.Body, string(b))
		}
	}
	release, err := lockReaderCommit(r)
	if err != nil {
		t.Fatal(err)
	}
	check("", 409)
	release()
	check(`,"readerRevision":"stale"`, 409)
	check(`,"annotations":[{"chapter":"1","start":0,"end":3,"quote":"字","note":"`+strings.Repeat("想", 86)+`"}]`, 422)
	before = []byte(`{"chapter":`)
	os.WriteFile(p, before, 0600)
	check("", 422)
	if _, err = SetShelfBooksFinished(r, []string{"b_epub"}, true); err == nil {
		t.Fatal("overwrote corrupt progress")
	}
}
func TestNativeMarkRoundtrip(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	path := filepath.Join(root, "kindle-legado/data/progress/b_epub.json.annotations.json")
	original := `{"version":1,"androidImports":["a"],"items":[{"chapter":"local://h_epub1/0","start":0,"end":0,"document":"0123456789abcdef","quote":"春天来了","note":"","androidKey":"a","androidNote":""}]}`
	os.WriteFile(path, []byte(original), 0600)
	if a := readReaderAnnotations(root, "b_epub"); len(a) != 1 || a[0].Kind != "bookmark" {
		t.Fatal(a)
	}
	incoming := ReaderAnnotationItem{Kind: "highlight", Chapter: "1", End: 8, Quote: " 春天 ", Before: strings.Repeat("花", 20), SyncNonce: strings.Repeat("b", 32)}
	if err := mergeReaderAnnotationsSync(root, "b_epub", "local://h_epub1", []ReaderAnnotationItem{incoming}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	var doc struct {
		Items          []map[string]any
		AndroidImports []string
	}
	if json.Unmarshal(b, &doc) != nil || len(doc.Items) != 2 || len(doc.AndroidImports) != 1 || doc.Items[0]["androidNote"] != "" || doc.Items[1]["quote"] != " 春天 " || len(doc.Items[1]["before"].(string)) != 48 {
		t.Fatal(string(b))
	}
}
