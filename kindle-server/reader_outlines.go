package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Only the phone's WebDAV preparation path needs a fingerprint. Keep normal
// shelf reads, page turns, status probes and reader sync free of file hashing.
func readerFile(root, bookURL string) (dir, path, format string) {
	hash := localBookHash(bookURL)
	if hash == "" || bookURL != "local://"+hash {
		return
	}
	dir = filepath.Join(root, "kindle-legado", "data", "books", hash)
	if path = findLocalEpubFile(dir); path != "" {
		return dir, path, "epub"
	}
	if original := filepath.Join(dir, "original.txt"); fileExists(original) {
		return dir, original, "txt"
	}
	return dir, findLocalTxtFile(dir), "txt"
}

func readerVersion(dir, path string) string {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 {
		return ""
	}
	tag := formatFileETag(st)
	for _, name := range []string{"epub.json", "epub-fixed.json", "index.json", "body.txt"} {
		if meta, e := os.Stat(filepath.Join(dir, name)); e == nil {
			tag += name + formatFileETag(meta)
		}
	}
	return tag
}

func readerDigest(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 32<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// Read the small raw shelf once for a bounded batch. Never accept paths
// supplied by the caller, write cache files or start a background worker.
func (a *App) handleReaderOutlines(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, 405, "仅支持 POST")
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req) != nil || len(req.IDs) == 0 || len(req.IDs) > 6 {
		writeJSONError(w, 400, "每次请选择 1 至 6 本书")
		return
	}
	raw, err := os.ReadFile(filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json"))
	var shelf []rawShelfEntry
	if err != nil || json.Unmarshal(raw, &shelf) != nil {
		writeJSONError(w, 503, "暂时无法读取书架")
		return
	}
	wanted := map[string]bool{}
	for _, id := range req.IDs {
		if id != "" && id == sanitizeUploadFilename(id) {
			wanted[id] = true
		}
	}
	out := map[string]any{}
	for _, book := range shelf {
		if r.Context().Err() != nil {
			return
		}
		if !wanted[book.ID] || !strings.HasPrefix(book.BookURL, "local://") {
			continue
		}
		delete(wanted, book.ID)
		dir, path, format := readerFile(a.root, book.BookURL)
		version := readerVersion(dir, path)
		if version == "" {
			continue
		}
		chapters := readLocalReaderChapters(dir)
		if len(chapters) == 0 {
			continue
		}
		if _, err := readPositionObject(filepath.Join(a.root, "kindle-legado", "data", "progress", book.ID+".json")); err != nil {
			continue
		}
		annotations, err := readReaderAnnotationsChecked(a.root, book.ID)
		if err != nil {
			continue
		}
		var bodySum string
		if body := filepath.Join(dir, "body.txt"); format == "txt" && path != body && fileExists(body) {
			bodySum, err = readerDigest(r.Context(), body)
			if err != nil {
				continue
			}
		}
		sum, err := readerDigest(r.Context(), path)
		if err != nil || readerVersion(dir, path) != version {
			continue
		}
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		out[book.ID] = map[string]any{"version": version, "nativeTxt": format == "txt" && fileExists(filepath.Join(dir, "body.txt")), "bodySha256": bodySum, "sha256": sum, "bookUrl": book.BookURL, "format": format, "fileSize": st.Size(), "chapters": chapters, "progress": readReaderProgressState(a.root, book.ID, book.BookURL), "annotations": annotations}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"ok": true, "outlines": out})
}
