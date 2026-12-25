package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	nativeCoverLimit          = 8 << 20
	maxEpubOriginalCoverBytes = 16 << 20
	maxEpubMetaCoverBytes     = 4 << 20
)

func customCoverDir(root string) string {
	return filepath.Join(filepath.Dir(shelfStatePath(root)), "covers")
}
func nativeCoverPath(root, name string) string {
	id, ok := strings.CutSuffix(name, ".img")
	if !ok || !isValidLegadoBookID(id) {
		return ""
	}
	path := filepath.Join(customCoverDir(root), name)
	if fi, e := os.Lstat(path); e == nil && fi.Mode().IsRegular() && fi.Size() > 0 && fi.Size() <= nativeCoverLimit {
		return path
	}
	return ""
}

// Keep the original cover in kindle-shelf.json. The reader overlays its
// custom image and records cover_edits_v1 itself, including resets.
func setNativeCover(ctx context.Context, root, id string, data []byte) error {
	inbox := filepath.Join(root, "kindle-legado", "inbox")
	edit := map[string]any{"action": "reset"}
	want := "reset"
	if data != nil {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (format != "jpeg" && format != "png") || len(data) > nativeCoverLimit || cfg.Height < 2 || cfg.Width < 2 || cfg.Width > nativeCoverLimit/cfg.Height {
			return &workerOpError{Status: 400, Msg: "请使用 8 MiB 以内的 JPG 或 PNG 图片，且不超过 8388608 像素"}
		}
		dir := filepath.Join(inbox, "covers")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		if info, e := os.Lstat(dir); e != nil || !info.IsDir() {
			return liveBlocked("封面目录异常")
		}
		f, err := os.CreateTemp(dir, "box-edit-*."+format)
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		edit = map[string]any{"action": "choose", "name": filepath.Base(f.Name())}
		want = "saved"
	}
	refs, err := resolveWorkerBookRefs(ctx, root, []string{id})
	if err != nil {
		return err
	}
	raw, err := runAndDecodeWorkerOp(ctx, root, map[string]any{"op": "set_shelf_cover", "id": id, "binding": refs[0]["binding"], "inbox": inbox, "edit": edit}, 20*time.Second)
	if err != nil {
		return err
	}
	if ReadLegadoVersion(root) != "0.7.1" {
		return nil
	}
	var result struct{ Status, CoverFile string }
	if json.Unmarshal(raw, &result) != nil {
		return liveBlocked("无法确认封面状态，请刷新书架")
	}
	if result.Status == "invalid_image" {
		return &workerOpError{Status: 400, Msg: "原生阅读无法识别此图片"}
	}
	hasCustom := nativeCoverPath(root, id+".img") != ""
	if result.Status != want || hasCustom != (data != nil) || data != nil && result.CoverFile != id+".img" {
		return liveBlocked("封面未更新，请刷新书架后重试")
	}
	return nil
}

func isValidLocalBookHash(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func isGrayscalePNGFile(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < 26 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [26]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return false
	}
	if !bytes.Equal(hdr[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return false
	}
	if !bytes.Equal(hdr[12:16], []byte("IHDR")) {
		return false
	}
	colorType := hdr[25]
	return colorType == 0 || colorType == 4
}

func normalizeEpubCoverExt(raw string) (string, bool) {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "."))
	switch ext {
	case "jpg", "jpeg":
		return "jpg", true
	case "png":
		return "png", true
	case "webp":
		return "webp", true
	case "gif":
		return "gif", true
	default:
		return "", false
	}
}

func readEpubCoverEntry(root, hash string) (epubPath, memberPath, ext string, ok bool) {
	if !isValidLocalBookHash(hash) {
		return "", "", "", false
	}
	bDir := filepath.Join(root, "kindle-legado", "data", "books", hash)
	epubPath = filepath.Join(bDir, "book.epub")
	if fi, err := os.Lstat(epubPath); err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 {
		return "", "", "", false
	}
	for _, metaName := range []string{"epub.json", "epub-fixed.json"} {
		metaPath := filepath.Join(bDir, metaName)
		fi, err := os.Lstat(metaPath)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > maxEpubMetaCoverBytes {
			continue
		}
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var meta struct {
			Cover  string            `json:"cover"`
			Images map[string]string `json:"images"`
		}
		if json.Unmarshal(raw, &meta) != nil {
			continue
		}
		cover := strings.TrimSpace(meta.Cover)
		if cover == "" || strings.HasPrefix(cover, "/") || strings.Contains(cover, `\`) || strings.Contains(cover, "..") {
			return "", "", "", false
		}
		extRaw := ""
		if meta.Images != nil {
			extRaw = meta.Images[cover]
		}
		if extRaw == "" {
			extRaw = filepath.Ext(cover)
		}
		normExt, valid := normalizeEpubCoverExt(extRaw)
		if !valid {
			return "", "", "", false
		}
		return epubPath, cover, normExt, true
	}
	return "", "", "", false
}

func epubOriginalCoverName(root, bookURL, cachedCoverFile string) string {
	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(cachedCoverFile)), ".png") {
		return ""
	}
	hash, isLocal := strings.CutPrefix(strings.TrimSpace(bookURL), "local://")
	if !isLocal || !isValidLocalBookHash(hash) {
		return ""
	}
	safe := sanitizeUploadFilename(cachedCoverFile)
	if safe == "" {
		return ""
	}
	cachedPath := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", safe)
	if !isGrayscalePNGFile(cachedPath) {
		return ""
	}
	_, _, ext, ok := readEpubCoverEntry(root, hash)
	if !ok {
		return ""
	}
	return "epub-" + hash + "." + ext
}

func parseEpubCoverFilename(name string) (hash string, ok bool) {
	rest, hasPrefix := strings.CutPrefix(name, "epub-")
	if !hasPrefix {
		return "", false
	}
	dot := strings.LastIndexByte(rest, '.')
	if dot <= 0 || dot+1 >= len(rest) {
		return "", false
	}
	h := rest[:dot]
	ext := rest[dot+1:]
	if !isValidLocalBookHash(h) {
		return "", false
	}
	switch ext {
	case "jpg", "png", "webp", "gif":
		return h, true
	default:
		return "", false
	}
}

func detectSafeRasterMIME(data []byte) (string, bool) {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg", true
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
		return "image/png", true
	}
	if len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))) {
		return "image/gif", true
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "image/webp", true
	}
	return "", false
}

func readEpubOriginalCoverBytes(root, hash string) (data []byte, contentType, etag string, ok bool) {
	epubPath, memberPath, _, found := readEpubCoverEntry(root, hash)
	if !found {
		return nil, "", "", false
	}
	st, err := os.Stat(epubPath)
	if err != nil || !st.Mode().IsRegular() {
		return nil, "", "", false
	}
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, "", "", false
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != memberPath || f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > maxEpubOriginalCoverBytes {
			return nil, "", "", false
		}
		rc, err := f.Open()
		if err != nil {
			return nil, "", "", false
		}
		buf, readErr := io.ReadAll(io.LimitReader(rc, maxEpubOriginalCoverBytes+1))
		_ = rc.Close()
		if readErr != nil || len(buf) == 0 || len(buf) > maxEpubOriginalCoverBytes {
			return nil, "", "", false
		}
		ct, safe := detectSafeRasterMIME(buf)
		if !safe {
			return nil, "", "", false
		}
		sum := sha256.Sum256([]byte(formatFileETag(st) + "\x00" + memberPath))
		return buf, ct, fmt.Sprintf("\"%s\"", hex.EncodeToString(sum[:8])), true
	}
	return nil, "", "", false
}

func epubFallbackCachedCoverPath(root, hash string) string {
	if !isValidLocalBookHash(hash) {
		return ""
	}
	sum := md5.Sum([]byte(hash))
	p := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", hex.EncodeToString(sum[:])+".png")
	if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
		return p
	}
	return ""
}

// Status, automatic receipt generation and statistics also read the shelf.
// Only interactive shelf responses need the extra cover directory lookup.
func overlayCustomCover(root string, b *ShelfBook) {
	if name := b.ID + ".img"; nativeCoverPath(root, name) != "" {
		b.CoverFile, b.HasCover = name, true
		return
	}
	if name := epubOriginalCoverName(root, b.BookURL, b.CoverFile); name != "" {
		b.CoverFile, b.HasCover = name, true
	}
}

func shelfForDisplay(root string) ([]ShelfBook, []ShelfGroup) {
	books, groups := ReadLegadoShelfWithMeta(root)
	custom := map[string]bool{}
	if entries, err := os.ReadDir(customCoverDir(root)); err == nil {
		for _, e := range entries {
			custom[e.Name()] = e.Type().IsRegular()
		}
	}
	for i := range books {
		if name := books[i].ID + ".img"; custom[name] && nativeCoverPath(root, name) != "" {
			books[i].CoverFile, books[i].HasCover = name, true
			continue
		}
		if name := epubOriginalCoverName(root, books[i].BookURL, books[i].CoverFile); name != "" {
			books[i].CoverFile, books[i].HasCover = name, true
		}
	}
	return books, groups
}
