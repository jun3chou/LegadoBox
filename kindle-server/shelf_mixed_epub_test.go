package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShelfMixedEpubProgress(t *testing.T) {
	root := t.TempDir()
	setupKindleData(t, root, `[{"id":"sample","source":"local-book","bookUrl":"local://mixed"}]`, "")
	data := filepath.Join(root, "kindle-legado", "data")
	dir := filepath.Join(data, "books", "mixed")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Two fixed entries interleaved with flowing text. No original EPUB is needed.
	write(filepath.Join(dir, "fixed.json"), `{"extension":"epub","pages":5,"epub":{"pages":[{"path":"cover.xhtml"},null,{"path":"title.xhtml"},null,null],"comic":false}}`)
	write(filepath.Join(dir, "epub-fixed.json"), `{"chapters":[
		{"path":"cover.xhtml","title":"封面"},
		{"path":"intro.xhtml","title":"序","reading_bytes":340},
		{"path":"title.xhtml","title":"书名页"},
		{"path":"body.xhtml","title":"正文","reading_bytes":500},
		{"path":"end.xhtml","title":"尾声","reading_bytes":160}
	]}`)
	for _, tc := range []struct {
		name, progress string
		index, pct     int
		title          string
	}{
		{"unread", `{}`, 0, 0, ""},
		{"cover", `{"chapter":"local://mixed/0"}`, 1, 0, "封面"},
		{"chapter start", `{"chapter":"local://mixed/3","offset":0,"px":42,"context":""}`, 4, 34, "正文"},
		{"chapter offset", `{"chapter":"local://mixed/3","offset":100}`, 4, 44, "正文"},
		{"fixed insert", `{"fixedPage":2}`, 3, 34, "书名页"},
		{"offset past end", `{"chapter":"local://mixed/3","offset":600}`, 4, 84, "正文"},
		{"last chapter", `{"chapter":"local://mixed/4","offset":160}`, 5, 99, "尾声"},
		{"finished", `{"finishedChapter":"local://mixed/4"}`, 5, 100, ""},
		{"invalid chapter", `{"chapter":"local://mixed/9"}`, 0, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(filepath.Join(data, "progress", "sample.json"), tc.progress)
			books := ReadLegadoShelf(root)
			if len(books) != 1 {
				t.Fatalf("got %d books", len(books))
			}
			b := books[0]
			if b.PageMode || b.ChapterTotal != 5 || b.ChapterIndex != tc.index || b.ProgressPct != tc.pct || b.ChapterTitle != tc.title {
				t.Fatalf("unexpected progress: %+v", b)
			}
		})
	}
	if got := resolveAnnotationChapterTitle(dir, "local://mixed/3", 0); got != "正文" {
		t.Errorf("annotation title = %q", got)
	}
	if got := resolveLocalBookTotalUnits(dir); got != 5 {
		t.Errorf("total = %d", got)
	}
}

func TestFixedBookProgressFormats(t *testing.T) {
	for _, tc := range []struct {
		name, fixed, epubFixed string
		pageMode               bool
		pct                    int
	}{
		{"numeric PDF", `{"extension":"pdf","pages":4}`, "", true, 50},
		{"array CBZ", `{"pages":[0,1,2,3]}`, "", true, 50},
		{"bare array", `[{}, {}, {}, {}]`, "", true, 50},
		{"fixed EPUB", `{"extension":"epub","pages":4,"epub":{"pages":[{},{},{},{}]}}`, `{"chapters":[{},{},{},{}]}`, true, 50},
		{"comic", `{"extension":"epub","pages":4,"epub":{"comic":true}}`, `{"chapters":[{},{},{},{}]}`, true, 50},
		{"mismatched indexes", `{"extension":"epub","pages":4}`, `{"chapters":[{},{}]}`, true, 50},
		{"legacy fixed EPUB", "", `{"pageCount":4}`, true, 50},
		{"standalone chapters", "", `{"chapters":[{"reading_bytes":100},{"reading_bytes":200},{"reading_bytes":300},{"reading_bytes":400}]}`, false, 10},
		{"incomplete weights", `{"extension":"epub","pages":4,"epub":{"pages":[{},null,null,null]}}`, `{"chapters":[{},{"reading_bytes":40},{},{"reading_bytes":60}]}`, false, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range map[string]string{"fixed.json": tc.fixed, "epub-fixed.json": tc.epubFixed} {
				if content != "" {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			var b ShelfBook
			applyLocalBookMeta(dir, rawProgressEntry{Chapter: "local://sample/1"}, &b, "")
			if b.PageMode != tc.pageMode || b.ChapterTotal != 4 || b.ChapterIndex != 2 || b.ProgressPct != tc.pct {
				t.Errorf("unexpected progress: %+v", b)
			}
			if got := resolveLocalBookTotalUnits(dir); got != 4 {
				t.Errorf("total = %d", got)
			}
		})
	}
}
