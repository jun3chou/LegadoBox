package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestEpubBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close epub zip: %v", err)
	}
	return buf.Bytes()
}

func TestShelfEpubWeightedProgressUnbalancedChapters(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", "epub1")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(
		`[{"id":"b1","name":"测试长短章EPUB","source":"local-book","bookUrl":"local://epub1","lastOpened":10}]`,
	), 0o644)

	shortIntro := "<html><body><p>序言</p></body></html>"
	longCh1 := "<html><body><p>" + strings.Repeat("a", 8000) + "</p></body></html>"
	shortEnd := "<html><body><p>后记</p></body></html>"
	epubData := buildTestEpubBytes(t, map[string]string{
		"OEBPS/intro.xhtml": shortIntro,
		"OEBPS/ch1.xhtml":   longCh1,
		"OEBPS/end.xhtml":   shortEnd,
	})
	_ = os.WriteFile(filepath.Join(bookDir, "book.epub"), epubData, 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "epub.json"), []byte(
		`{"chapters":[{"title":"序言","path":"OEBPS/intro.xhtml"},{"title":"正文","path":"OEBPS/ch1.xhtml"},{"title":"后记","path":"OEBPS/end.xhtml"}]}`,
	), 0o644)

	// 1. At start of ch0 (offset=0): should be 0% rather than 33%
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"chapter":"local://epub1/0","offset":0}`), 0o644)
	books := ReadLegadoShelf(root)
	if len(books) != 1 || books[0].ProgressPct != 0 {
		t.Fatalf("expected 0%% at ch0 offset=0, got %+v", books)
	}

	// 2. Halfway through ch1 (offset=4000 out of 8000 plain chars): ~50%
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"chapter":"local://epub1/1","offset":4000}`), 0o644)
	books = ReadLegadoShelf(root)
	if books[0].ProgressPct < 48 || books[0].ProgressPct > 52 {
		t.Fatalf("expected ~50%% at ch1 halfway, got %d%%", books[0].ProgressPct)
	}

	// 3. At start of last chapter (offset=0): capped at 99%, not 100%
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"chapter":"local://epub1/2","offset":0}`), 0o644)
	books = ReadLegadoShelf(root)
	if books[0].ProgressPct != 99 {
		t.Fatalf("expected 99%% at start of final chapter, got %d%%", books[0].ProgressPct)
	}

	// 4. Finished chapter -> 100%
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"chapter":"local://epub1/2","finishedChapter":"local://epub1/2"}`), 0o644)
	books = ReadLegadoShelf(root)
	if !books[0].Finished || books[0].ProgressPct != 100 {
		t.Fatalf("expected finished 100%%, got %+v", books[0])
	}
}

func TestShelfIndexTxtStartOffsetProgress(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", "txt1")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(
		`[{"id":"t1","name":"测试TXT","source":"local-book","bookUrl":"local://txt1","lastOpened":10}]`,
	), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "original.txt"), bytes.Repeat([]byte("x"), 10000), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "index.json"), []byte(
		`{"chapters":[{"title":"引子","start":0},{"title":"正文","start":1000}]}`,
	), 0o644)
	// ch1 starts at 1000 (len=9000), offset=3500 -> read 4500 / 10000 = 45%
	_ = os.WriteFile(filepath.Join(progDir, "t1.json"), []byte(`{"chapter":"local://txt1/1","offset":3500}`), 0o644)

	books := ReadLegadoShelf(root)
	if len(books) != 1 || books[0].ProgressPct != 45 {
		t.Fatalf("expected 45%% for TXT start/offset, got %+v", books)
	}
}

func TestShelfEpubAnchorAndFallback(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", "anc1")
	badDir := filepath.Join(root, "kindle-legado", "data", "books", "bad1")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)
	_ = os.MkdirAll(badDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"a1","name":"AnchorBook","source":"local-book","bookUrl":"local://anc1","lastOpened":20},
		{"id":"b1","name":"FakeEpub","source":"local-book","bookUrl":"local://bad1","lastOpened":10}
	]`), 0o644)

	epubData := buildTestEpubBytes(t, map[string]string{
		"Text/sec1.xhtml": "<html><body>" + strings.Repeat("a", 100) + "</body></html>",
		"Text/sec2.xhtml": "<html><body>" + strings.Repeat("b", 900) + "</body></html>",
	})
	_ = os.WriteFile(filepath.Join(bookDir, "book.epub"), epubData, 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "epub.json"), []byte(
		`{"chapters":[{"title":"Part1","path":"Text/sec1.xhtml#p1"},{"title":"Part2","path":"Text/sec2.xhtml#p2"}]}`,
	), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "a1.json"), []byte(`{"chapter":"local://anc1/1","offset":0}`), 0o644)

	// Fake non-zip book.epub -> must fall back to (ChapterIndex*100)/ChapterTotal = 50%
	_ = os.WriteFile(filepath.Join(badDir, "book.epub"), []byte("not-a-zip"), 0o644)
	_ = os.WriteFile(filepath.Join(badDir, "epub.json"), []byte(
		`{"chapters":[{"title":"C1","path":"a.xhtml"},{"title":"C2","path":"b.xhtml"}]}`,
	), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"chapter":"local://bad1/0","offset":0}`), 0o644)

	books := ReadLegadoShelf(root)
	if len(books) != 2 {
		t.Fatalf("expected 2 books, got %d", len(books))
	}
	if books[0].ProgressPct < 9 || books[0].ProgressPct > 15 {
		t.Fatalf("expected ~12%% for anchor book at sec2 start, got %d%%", books[0].ProgressPct)
	}
	if books[1].ProgressPct != 50 {
		t.Fatalf("expected fallback 50%% for invalid epub, got %d%%", books[1].ProgressPct)
	}
}

func TestShelfWeightedProgressCacheInvalidation(t *testing.T) {
	bDir := t.TempDir()
	epubPath := filepath.Join(bDir, "book.epub")
	chapters := []rawBookChapterMeta{
		{Title: "C1", Path: "c1.xhtml"},
		{Title: "C2", Path: "c2.xhtml"},
	}

	// Initially c1=100, c2=900 -> start of c2 ~ 10%
	_ = os.WriteFile(epubPath, buildTestEpubBytes(t, map[string]string{
		"c1.xhtml": strings.Repeat("a", 100),
		"c2.xhtml": strings.Repeat("b", 900),
	}), 0o644)
	p1, ok := computeEpubWeightedProgress(bDir, chapters, 1, 0)
	if !ok || p1 != 10 {
		t.Fatalf("expected 10%%, got ok=%v p=%d", ok, p1)
	}

	// Overwrite epub with c1=900, c2=100 -> start of c2 ~ 90%
	_ = os.WriteFile(epubPath, buildTestEpubBytes(t, map[string]string{
		"c1.xhtml": strings.Repeat("a", 900),
		"c2.xhtml": strings.Repeat("b", 100),
	}), 0o644)
	p2, ok := computeEpubWeightedProgress(bDir, chapters, 1, 0)
	if !ok || p2 != 90 {
		t.Fatalf("expected 90%% after cache invalidation, got ok=%v p=%d", ok, p2)
	}
}
