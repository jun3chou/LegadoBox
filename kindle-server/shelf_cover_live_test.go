package main

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func makeTestGrayPNG(t *testing.T, w, h int, withAlpha bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	var img image.Image
	if withAlpha {
		na := image.NewNRGBA(image.Rect(0, 0, w, h))
		_ = na
		// Build a valid PNG color_type=4 (grayscale+alpha) via raw encoding.
		return encodeRawColorTypePNG(t, w, h, 4)
	}
	g := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			g.SetGray(x, y, color.Gray{Y: uint8((x + y) % 256)})
		}
	}
	img = g
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeRawColorTypePNG(t *testing.T, w, h int, colorType byte) []byte {
	t.Helper()
	var g bytes.Buffer
	g.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	// Minimal IHDR chunk (CRC is not checked by isGrayscalePNGFile).
	g.Write([]byte{0, 0, 0, 13})
	g.WriteString("IHDR")
	g.Write([]byte{byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w)})
	g.Write([]byte{byte(h >> 24), byte(h >> 16), byte(h >> 8), byte(h)})
	g.Write([]byte{8, colorType, 0, 0, 0})
	g.Write([]byte{0, 0, 0, 0})
	// Pad to > 26 bytes.
	g.Write([]byte{0, 0, 0, 0, 'I', 'E', 'N', 'D', 0, 0, 0, 0})
	return g.Bytes()
}

func makeTestColorJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 15, G: 120, B: 210, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestEpubWithMember(t *testing.T, memberPath string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(memberPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func seedLocalEpubShelfBook(t *testing.T, root, bookID, seed, cachedCoverName string, cachedBytes []byte, epubCoverMember string, epubCoverBytes []byte, epubImages map[string]string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(seed))
	hash := hex.EncodeToString(sum[:])

	coverDir := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers")
	if err := os.MkdirAll(coverDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coverDir, cachedCoverName), cachedBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	bookDir := filepath.Join(root, "kindle-legado", "data", "books", hash)
	if err := os.MkdirAll(bookDir, 0o755); err != nil {
		t.Fatal(err)
	}
	epubData := makeTestEpubWithMember(t, epubCoverMember, epubCoverBytes)
	if err := os.WriteFile(filepath.Join(bookDir, "book.epub"), epubData, 0o644); err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{
		"title":    "测试书",
		"author":   "作者",
		"cover":    epubCoverMember,
		"images":   epubImages,
		"chapters": []map[string]any{{"path": "ch0.xhtml", "title": "第一章"}},
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "epub.json"), metaBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	shelfPath := shelfStatePath(root)
	if err := os.MkdirAll(filepath.Dir(shelfPath), 0o755); err != nil {
		t.Fatal(err)
	}
	entries := []map[string]any{{
		"id":         bookID,
		"source":     "local-book",
		"bookUrl":    "local://" + hash,
		"tocUrl":     "local://" + hash,
		"name":       "咸的玩笑",
		"author":     "刘震云",
		"coverFile":  cachedCoverName,
		"lastOpened": 1700000000,
	}}
	sb, _ := json.Marshal(entries)
	if err := os.WriteFile(shelfPath, sb, 0o644); err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestEpubGrayscaleCoverReturnsOriginalColorCover(t *testing.T) {
	for _, tc := range []struct {
		name      string
		colorType byte
		alpha     bool
	}{
		{"gray8", 0, false},
		{"grayAlpha", 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			id := "7924740399ebff84154f2c5b1c82b5fc"
			seed := "epub-gray-" + tc.name
			sum := sha256.Sum256([]byte(seed))
			hash := hex.EncodeToString(sum[:])
			md5Sum := md5.Sum([]byte(hash))
			cachedName := hex.EncodeToString(md5Sum[:]) + ".png"

			grayPNG := makeTestGrayPNG(t, 16, 24, tc.alpha)
			colorJPG := makeTestColorJPEG(t, 20, 30)
			seedLocalEpubShelfBook(t, root, id, seed, cachedName, grayPNG, "OEBPS/images/cover.jpeg", colorJPG, map[string]string{
				"OEBPS/images/cover.jpeg": "jpg",
			})

			wantName := "epub-" + hash + ".jpg"

			// ReadLegadoShelf stays unchanged (background/receipt path untouched).
			rawBooks := ReadLegadoShelf(root)
			if len(rawBooks) != 1 || rawBooks[0].CoverFile != cachedName {
				t.Fatalf("expected ReadLegadoShelf to keep cached cover %s, got %+v", cachedName, rawBooks)
			}

			// shelfForDisplay upgrades grayscale PNG to epub-<hash>.jpg.
			books, _ := shelfForDisplay(root)
			if len(books) != 1 || !books[0].HasCover || books[0].CoverFile != wantName {
				t.Fatalf("expected shelfForDisplay cover %s, got %+v", wantName, books)
			}

			// overlayCustomCover upgrades grayscale PNG too.
			ov := rawBooks[0]
			overlayCustomCover(root, &ov)
			if ov.CoverFile != wantName || !ov.HasCover {
				t.Fatalf("expected overlayCustomCover %s, got %+v", wantName, ov)
			}

			app := &App{root: root}

			// /api/shelf returns epub-<hash>.jpg.
			recShelf := httptest.NewRecorder()
			app.handleShelf(recShelf, httptest.NewRequest(http.MethodGet, "/api/shelf", nil))
			if recShelf.Code != http.StatusOK {
				t.Fatalf("/api/shelf status=%d body=%s", recShelf.Code, recShelf.Body.String())
			}
			var shelfResp struct {
				Items []ShelfBook `json:"items"`
			}
			if err := json.Unmarshal(recShelf.Body.Bytes(), &shelfResp); err != nil || len(shelfResp.Items) != 1 || shelfResp.Items[0].CoverFile != wantName {
				t.Fatalf("unexpected /api/shelf items: %s", recShelf.Body.String())
			}

			// /api/reader/bundle returns epub-<hash>.jpg.
			recBundle := httptest.NewRecorder()
			app.handleReaderBundle(recBundle, httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id="+id, nil))
			if recBundle.Code != http.StatusOK {
				t.Fatalf("/api/reader/bundle status=%d body=%s", recBundle.Code, recBundle.Body.String())
			}
			var bundleResp struct {
				Book ShelfBook `json:"book"`
			}
			if err := json.Unmarshal(recBundle.Body.Bytes(), &bundleResp); err != nil || bundleResp.Book.CoverFile != wantName {
				t.Fatalf("unexpected /api/reader/bundle book cover: %s", recBundle.Body.String())
			}

			// /api/shelf/cover returns raw color JPEG bytes with nosniff + ETag + 304 support.
			recCover := httptest.NewRecorder()
			app.handleShelfCover(recCover, httptest.NewRequest(http.MethodGet, "/api/shelf/cover?file="+wantName, nil))
			if recCover.Code != http.StatusOK {
				t.Fatalf("/api/shelf/cover status=%d", recCover.Code)
			}
			if gotCT := recCover.Header().Get("Content-Type"); gotCT != "image/jpeg" {
				t.Fatalf("expected image/jpeg, got %q", gotCT)
			}
			if gotNS := recCover.Header().Get("X-Content-Type-Options"); gotNS != "nosniff" {
				t.Fatalf("expected nosniff, got %q", gotNS)
			}
			etag := recCover.Header().Get("ETag")
			if etag == "" {
				t.Fatalf("expected non-empty ETag")
			}
			if !bytes.Equal(recCover.Body.Bytes(), colorJPG) {
				t.Fatalf("cover bytes mismatch")
			}

			req304 := httptest.NewRequest(http.MethodGet, "/api/shelf/cover?file="+wantName, nil)
			req304.Header.Set("If-None-Match", etag)
			rec304 := httptest.NewRecorder()
			app.handleShelfCover(rec304, req304)
			if rec304.Code != http.StatusNotModified {
				t.Fatalf("expected 304, got %d", rec304.Code)
			}

			// Cloud library also upgrades grayscale PNG coverFile.
			cloud := &cloudLibrary{
				Mode: "dav",
				Books: []cloudBook{{
					File:    "咸的玩笑.epub",
					OnShelf: true,
					shelfID: id,
				}},
			}
			cloud.describe(root, true)
			if len(cloud.Books) != 1 || cloud.Books[0].CoverFile != wantName {
				t.Fatalf("expected cloud coverFile %s, got %+v", wantName, cloud.Books)
			}

			// /api/reading-stats upgrades grayscale PNG to epub-<hash>.jpg, while ReadLegadoReadingStats stays raw.
			now := time.Now()
			today := now.Format("20060102")
			year := now.Format("2006")
			statsV2 := fmt.Sprintf("2 600\n%s 600\nyears\n%s 600\nbooks\n%s 600 \"咸的玩笑\" %s:600\n", today, year, id, today)
			statsPath := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-v2")
			if err := os.WriteFile(statsPath, []byte(statsV2), 0o644); err != nil {
				t.Fatal(err)
			}

			rawStats := ReadLegadoReadingStats(root, now)
			if len(rawStats.Books) != 1 || rawStats.Books[0].CoverFile != cachedName || !rawStats.Books[0].HasCover {
				t.Fatalf("expected ReadLegadoReadingStats to keep cached cover %s, got %+v", cachedName, rawStats.Books)
			}

			recStats := httptest.NewRecorder()
			app.handleReadingStats(recStats, httptest.NewRequest(http.MethodGet, "/api/reading-stats", nil))
			if recStats.Code != http.StatusOK {
				t.Fatalf("/api/reading-stats status=%d body=%s", recStats.Code, recStats.Body.String())
			}
			var statsResp ReadingStatsResponse
			if err := json.Unmarshal(recStats.Body.Bytes(), &statsResp); err != nil {
				t.Fatalf("decode /api/reading-stats: %v body=%s", err, recStats.Body.String())
			}
			for _, tcList := range []struct {
				label string
				list  []ReadingBookStat
			}{
				{"Books", statsResp.Books},
				{"TopBooksTotal", statsResp.TopBooksTotal},
				{"TopBooksRecent", statsResp.TopBooksRecent},
			} {
				if len(tcList.list) != 1 || !tcList.list[0].HasCover || tcList.list[0].CoverFile != wantName {
					t.Fatalf("expected /api/reading-stats %s[0] cover %s, got %+v", tcList.label, wantName, tcList.list)
				}
			}

			// Custom cover <id>.img takes priority over epub-<hash>.jpg.
			customDir := customCoverDir(root)
			if err := os.MkdirAll(customDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(customDir, id+".img"), colorJPG, 0o644); err != nil {
				t.Fatal(err)
			}
			customBooks, _ := shelfForDisplay(root)
			if customBooks[0].CoverFile != id+".img" {
				t.Fatalf("expected custom cover priority %s.img, got %s", id, customBooks[0].CoverFile)
			}
			recCustomStats := httptest.NewRecorder()
			app.handleReadingStats(recCustomStats, httptest.NewRequest(http.MethodGet, "/api/reading-stats", nil))
			if recCustomStats.Code != http.StatusOK {
				t.Fatalf("/api/reading-stats (custom) status=%d body=%s", recCustomStats.Code, recCustomStats.Body.String())
			}
			var customStatsResp ReadingStatsResponse
			if err := json.Unmarshal(recCustomStats.Body.Bytes(), &customStatsResp); err != nil {
				t.Fatalf("decode /api/reading-stats (custom): %v", err)
			}
			for _, tcList := range []struct {
				label string
				list  []ReadingBookStat
			}{
				{"Books", customStatsResp.Books},
				{"TopBooksTotal", customStatsResp.TopBooksTotal},
				{"TopBooksRecent", customStatsResp.TopBooksRecent},
			} {
				if len(tcList.list) != 1 || !tcList.list[0].HasCover || tcList.list[0].CoverFile != id+".img" {
					t.Fatalf("expected /api/reading-stats (custom) %s[0] cover %s.img, got %+v", tcList.label, id, tcList.list)
				}
			}
		})
	}
}

func TestEpubColorPNGAndJPGCachedCoverUnchanged(t *testing.T) {
	root := t.TempDir()
	colorJPG := makeTestColorJPEG(t, 12, 16)

	var rgbaBuf bytes.Buffer
	rgba := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	rgba.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	if err := png.Encode(&rgbaBuf, rgba); err != nil {
		t.Fatal(err)
	}
	rgbPNG := encodeRawColorTypePNG(t, 8, 8, 2)

	for _, tc := range []struct {
		name  string
		file  string
		bytes []byte
	}{
		{"rgba_png", "c1.png", rgbaBuf.Bytes()},
		{"rgb_png", "c2.png", rgbPNG},
		{"jpg", "c3.jpg", colorJPG},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sub := filepath.Join(root, tc.name)
			seedLocalEpubShelfBook(t, sub, "11111111111111111111111111111111", tc.name, tc.file, tc.bytes, "cover.jpeg", colorJPG, map[string]string{
				"cover.jpeg": "jpg",
			})
			books, _ := shelfForDisplay(sub)
			if len(books) != 1 || books[0].CoverFile != tc.file {
				t.Fatalf("expected unchanged cover %s, got %+v", tc.file, books)
			}
		})
	}
}

func TestEpubCoverSecurityAndFallback(t *testing.T) {
	if _, ok := parseEpubCoverFilename("epub-nothex.jpg"); ok {
		t.Fatalf("expected invalid hash rejected")
	}
	if _, ok := parseEpubCoverFilename("epub-" + hex.EncodeToString(make([]byte, 32)) + ".svg"); ok {
		t.Fatalf("expected svg rejected")
	}
	if _, ok := parseEpubCoverFilename("../epub-" + hex.EncodeToString(make([]byte, 32)) + ".jpg"); ok {
		t.Fatalf("expected traversal rejected")
	}

	root := t.TempDir()
	id := "22222222222222222222222222222222"
	seed := "epub-bad-payload"
	sum := sha256.Sum256([]byte(seed))
	hash := hex.EncodeToString(sum[:])
	md5Sum := md5.Sum([]byte(hash))
	cachedName := hex.EncodeToString(md5Sum[:]) + ".png"

	grayPNG := makeTestGrayPNG(t, 12, 16, false)
	seedLocalEpubShelfBook(t, root, id, seed, cachedName, grayPNG, "cover.jpg", []byte("<html>not an image</html>"), map[string]string{
		"cover.jpg": "jpg",
	})

	// Non-image bytes inside EPUB fall back to cached grayscale PNG.
	app := &App{root: root}
	rec := httptest.NewRecorder()
	app.handleShelfCover(rec, httptest.NewRequest(http.MethodGet, "/api/shelf/cover?file=epub-"+hash+".jpg", nil))
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), grayPNG) {
		t.Fatalf("expected fallback to cached grayscale PNG, status=%d len=%d", rec.Code, rec.Body.Len())
	}

	// Traversal cover path in epub.json is rejected.
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", hash)
	_ = os.WriteFile(filepath.Join(bookDir, "epub.json"), []byte(`{"cover":"../secret.jpg","images":{"../secret.jpg":"jpg"}}`), 0o644)
	if got := epubOriginalCoverName(root, "local://"+hash, cachedName); got != "" {
		t.Fatalf("expected traversal cover ignored, got %q", got)
	}

	// Missing book.epub falls back cleanly.
	_ = os.Remove(filepath.Join(bookDir, "book.epub"))
	if got := epubOriginalCoverName(root, "local://"+hash, cachedName); got != "" {
		t.Fatalf("expected missing epub ignored, got %q", got)
	}
	rec2 := httptest.NewRecorder()
	app.handleShelfCover(rec2, httptest.NewRequest(http.MethodGet, "/api/shelf/cover?file=epub-"+hash+".jpg", nil))
	if rec2.Code != http.StatusOK || !bytes.Equal(rec2.Body.Bytes(), grayPNG) {
		t.Fatalf("expected missing epub fallback to cached PNG, status=%d", rec2.Code)
	}
}
