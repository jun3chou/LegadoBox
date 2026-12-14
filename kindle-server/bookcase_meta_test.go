package main

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBookcaseAssetServing(t *testing.T) {
	a := &App{root: t.TempDir()}

	reqIdx := httptest.NewRequest(http.MethodGet, "/", nil)
	recIdx := httptest.NewRecorder()
	a.handleIndex(recIdx, reqIdx)
	if recIdx.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", recIdx.Code)
	}
	if !strings.Contains(recIdx.Body.String(), "/assets/bookcase.js?v=") {
		t.Fatalf("GET / missing versioned /assets/bookcase.js?v= reference")
	}

	reqAsset := httptest.NewRequest(http.MethodGet, "/assets/bookcase.js", nil)
	recAsset := httptest.NewRecorder()
	a.handleWebAsset(recAsset, reqAsset)
	if recAsset.Code != http.StatusOK {
		t.Fatalf("GET /assets/bookcase.js status = %d, want 200", recAsset.Code)
	}
	if ct := recAsset.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("Content-Type = %q, want application/javascript", ct)
	}
	if !strings.Contains(recAsset.Body.String(), "renderShelfBookcase") {
		t.Fatalf("bookcase.js missing renderShelfBookcase export")
	}
}

func TestReadLegadoShelfWordCountAndFileSize(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")
	epubDir := filepath.Join(booksDir, "epubhash")
	txtDir := filepath.Join(booksDir, "txthash")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(epubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(txtDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Build a minimal valid EPUB zip with one XHTML chapter
	epubPath := filepath.Join(epubDir, "original.epub")
	ef, err := os.Create(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(ef)
	chBody := "<html><body><p>" + strings.Repeat("文字测试", 500) + "</p></body></html>"
	cw, err := zw.Create("OEBPS/ch1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cw.Write([]byte(chBody)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ef.Close(); err != nil {
		t.Fatal(err)
	}
	epubMeta := map[string]any{
		"description": "<p>窗外 &amp; 远方</p>",
		"chapters": []map[string]any{
			{"title": "第一章", "path": "OEBPS/ch1.xhtml"},
		},
	}
	eb, _ := json.Marshal(epubMeta)
	if err := os.WriteFile(filepath.Join(epubDir, "epub.json"), eb, 0o644); err != nil {
		t.Fatal(err)
	}

	// Build a local TXT fixture with index.json
	txtContent := strings.Repeat("天地玄黄宇宙洪荒", 300)
	txtPath := filepath.Join(txtDir, "original.txt")
	if err := os.WriteFile(txtPath, []byte(txtContent), 0o644); err != nil {
		t.Fatal(err)
	}
	txtIdx := map[string]any{
		"intro": "索引简介",
		"chapters": []map[string]any{
			{"title": "序章", "start": 0, "end": len(txtContent)},
		},
	}
	tb, _ := json.Marshal(txtIdx)
	if err := os.WriteFile(filepath.Join(txtDir, "index.json"), tb, 0o644); err != nil {
		t.Fatal(err)
	}

	// Write kindle-shelf.json
	shelf := []map[string]any{
		{"id": "b_epub", "name": "测试EPUB", "author": "甲", "source": "local-book", "bookUrl": "local://epubhash", "lastOpened": 200},
		{"id": "b_txt", "name": "测试TXT", "author": "乙", "source": "local-book", "bookUrl": "local://txthash", "lastOpened": 100, "intro": "书架简介"},
	}
	sb, _ := json.Marshal(shelf)
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), sb, 0o644); err != nil {
		t.Fatal(err)
	}

	books, _ := ReadLegadoShelfWithMeta(root)
	if len(books) != 2 {
		t.Fatalf("got %d books, want 2", len(books))
	}
	byID := map[string]ShelfBook{}
	for _, b := range books {
		byID[b.ID] = b
	}

	ep := byID["b_epub"]
	if ep.FileSize <= 0 || ep.ChapterTotal != 1 || ep.WordCount != 0 {
		t.Fatalf("unread EPUB with paths only should use chapter count, got %+v", ep)
	}
	epubProgressCacheMu.Lock()
	_, indexed := epubProgressCache[epubPath]
	epubProgressCacheMu.Unlock()
	if indexed {
		t.Fatal("reading shelf metadata indexed an unread EPUB")
	}
	tx := byID["b_txt"]
	if ep.Intro != "窗外 & 远方" || tx.Intro != "书架简介" {
		t.Fatalf("unexpected shelf summaries: %q, %q", ep.Intro, tx.Intro)
	}
	if tx.FileSize != int64(len(txtContent)) {
		t.Fatalf("txt book FileSize = %d, want %d", tx.FileSize, len(txtContent))
	}
	if tx.WordCount != 2400 {
		t.Fatalf("txt book WordCount = %d, want 2400", tx.WordCount)
	}
}

func TestBookcaseIntroIsBoundedAndOptional(t *testing.T) {
	var raw []rawShelfEntry
	data := `[{"intro":{},"description":"有效简介"},{"intro":42},{"intro":"` + strings.Repeat("书", 300) + `"}]`
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		t.Fatal(err)
	}
	if raw[0].shortIntro() != "有效简介" || raw[1].shortIntro() != "" || raw[2].shortIntro() != strings.Repeat("书", 160) {
		t.Fatal("incorrect fallback or truncation")
	}
}

func TestBookcaseWordCountCoverage(t *testing.T) {
	mixed := []rawBookChapterMeta{{CharCount: 1200, Length: 3600}, {ByteLength: 270000}}
	if got := estimateChapterWords(mixed, 273600, false); got != 91200 {
		t.Fatalf("mixed TXT count = %d", got)
	}
	if got := estimateChapterWords(mixed, 0, true); got != 55200 {
		t.Fatalf("mixed EPUB count = %d", got)
	}
	mixed[1] = rawBookChapterMeta{Path: "unknown.xhtml"}
	if got := estimateChapterWords(mixed, 0, true); got != 0 {
		t.Fatalf("incomplete metadata gave a partial count = %d", got)
	}
	if got := estimateChapterWords(mixed, 273600, false); got != 91200 {
		t.Fatalf("TXT file size fallback = %d", got)
	}
}
