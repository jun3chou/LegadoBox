package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// This is a read-only inventory, not an importer. Neither cloudOnly nor
// pending proves a file is missing. Compare the bytes to the local:// digest.
type libraryFinding struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}
type libraryReport struct {
	Books      []libraryFinding `json:"books"`
	Skipped    int              `json:"skipped"`
	Incomplete bool             `json:"incomplete"`
}
type libraryRecord struct {
	Name    string `json:"name"`
	URL     string `json:"bookUrl"`
	Binding struct {
		URL string `json:"bookUrl"`
	} `json:"binding"`
}

// Decode one book at a time, including the reader's pending list and
// library entries not yet materialized in kindle-shelf.json.
func readLibraryRecords(ctx context.Context, path, field string, visit func(libraryRecord)) error {
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > lanMaxMeta {
		return errLANChanged
	}
	d := json.NewDecoder(lanReader{ctx: ctx, src: f})
	start, e := d.Token()
	if e != nil {
		return e
	}
	read := func(keyed bool) error {
		for d.More() {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if keyed {
				if _, e := d.Token(); e != nil {
					return e
				}
			}
			var record libraryRecord
			if e := d.Decode(&record); e != nil {
				return e
			}
			visit(record)
		}
		_, e := d.Token()
		return e
	}
	if field == "" {
		if start != json.Delim('[') {
			return errLANChanged
		}
		if e = read(false); e != nil {
			return e
		}
	} else {
		if start != json.Delim('{') {
			return errLANChanged
		}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return e
			}
			if k != field {
				// Skip unrelated objects, e.g. existing reader positions, incrementally.
				if e = skipLibraryValue(d); e != nil {
					return e
				}
				continue
			}
			t, e := d.Token()
			if e != nil {
				return e
			}
			if t == nil {
				continue
			}
			if t != json.Delim('{') {
				return errLANChanged
			}
			if e = read(true); e != nil {
				return e
			}
		}
		if _, e = d.Token(); e != nil {
			return e
		}
	}
	if _, e = d.Token(); e != io.EOF {
		return errLANChanged
	}
	return nil
}
func skipLibraryValue(d *json.Decoder) error {
	depth := 0
	for {
		t, e := d.Token()
		if e != nil {
			return e
		}
		if delim, ok := t.(json.Delim); ok {
			if delim == '{' || delim == '[' {
				depth++
			} else {
				depth--
			}
		}
		if depth == 0 {
			return nil
		}
	}
}

func (a *App) checkLibrary(ctx context.Context) (libraryReport, error) {
	var out libraryReport
	books := map[string]*libraryFinding{}
	add := func(b libraryRecord) {
		url := b.URL
		if url == "" {
			url = b.Binding.URL
		}
		sum, local := strings.CutPrefix(url, "local://")
		if !local {
			return
		}
		if !validSum(sum) {
			out.Skipped++
			return
		}
		if books[sum] != nil {
			return
		}
		if b.Name == "" {
			b.Name = sum[:12]
		}
		books[sum] = &libraryFinding{Name: b.Name, Source: "missing"}
	}
	shelf := shelfStatePath(a.root)
	for _, input := range []struct{ path, key string }{
		{shelf, ""}, {a.lanPath(editsDir + "library_v1.json"), "books"},
		{filepath.Join(filepath.Dir(shelf), "kindle-webdav.json"), "pending"},
	} {
		if err := readLibraryRecords(ctx, input.path, input.key, add); err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			out.Incomplete = true
		}
	}
	buf := make([]byte, 64<<10)
	progress := lanProgressFrom(ctx)
	// Reuse one read buffer even for very large libraries. Never follow
	// symlinks or pass untrusted filenames to an import or rename operation.
	inspect := func(path string) (string, error) {
		f, e := os.Open(path)
		if e != nil {
			return "", e
		}
		defer f.Close()
		before, e := f.Stat()
		if e != nil || !before.Mode().IsRegular() {
			return "", errLANChanged
		}
		h := sha256.New()
		if _, e = io.CopyBuffer(h, lanReader{ctx: ctx, src: f}, buf); e != nil {
			return "", e
		}
		after, e := os.Lstat(path)
		if e != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return "", errLANChanged
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	remaining := len(books)
	roots := []struct{ dir, source, phase string }{
		{filepath.Join(a.root, "kindle-legado", "data", "books"), "local", "核对本机正文"},
		{webdavStoreDir(a.root), "store", "核对 WebDAV 原件"},
		{filepath.Join(a.lanDir(), "parts"), "part", "核对暂存文件"},
	}
	for _, root := range roots {
		if remaining == 0 {
			break
		}
		markLAN(ctx, root.phase)
		progress.phase(root.phase)
		e := filepath.WalkDir(root.dir, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if path != root.dir || !os.IsNotExist(err) {
					out.Incomplete = true
				}
				return nil
			}
			if d.IsDir() {
				if root.source == "local" && path != root.dir && (filepath.Dir(path) != root.dir || books[d.Name()] == nil) {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			expected := ""
			if root.source == "part" {
				prefix, sum, ok := strings.Cut(d.Name(), "-")
				if !ok || !validSum(prefix) || !validSum(sum) || books[sum] == nil || books[sum].Source != "missing" {
					return nil
				}
				expected = sum
			} else {
				if root.source == "local" {
					expected = filepath.Base(filepath.Dir(path))
					if books[expected] == nil || books[expected].Source != "missing" {
						return nil
					}
				}
				supported := false
				lower := strings.ToLower(d.Name())
				for _, ext := range supportedLocalBookExts {
					if strings.HasSuffix(lower, ext) {
						supported = true
						break
					}
				}
				if !supported && !strings.Contains(filepath.ToSlash(path), "/files_v1/") {
					return nil
				}
			}
			sum, e := inspect(path)
			if e != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				out.Incomplete = true
				return nil
			}
			if expected != "" && sum != expected {
				return nil
			}
			if b := books[sum]; b != nil && b.Source == "missing" {
				b.Source = root.source
				remaining--
				if remaining == 0 {
					return fs.SkipAll
				}
			}
			return nil
		})
		if e != nil {
			return out, e
		}
	}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	for _, b := range books {
		if out.Incomplete && b.Source == "missing" {
			b.Source = "unknown"
		}
		out.Books = append(out.Books, *b)
	}
	sort.Slice(out.Books, func(i, j int) bool { return out.Books[i].Name < out.Books[j].Name })
	return out, nil
}

func (a *App) handleLibraryCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, 405, "仅支持 POST")
		return
	}
	if a.lanProtocol() == 0 {
		writeJSONError(w, 403, "局域网同步已暂停")
		return
	}
	if !a.lan.run.TryLock() {
		writeJSONError(w, 409, "正在同步或检查书库")
		return
	}
	defer a.lan.run.Unlock()
	ctx, done := a.lanContext(r.Context())
	defer done()
	if ctx.Err() != nil {
		return
	}
	ctx, finish := a.trackLAN(ctx, "检查书库", "读取书架")
	defer finish()
	w.Header().Set("Cache-Control", "no-store")
	var progress *lanProgress
	if r.Header.Get("Accept") == lanStreamType {
		w.Header().Set("Content-Type", lanStreamType)
		progress = &lanProgress{out: w}
		ctx = context.WithValue(ctx, lanProgressKey{}, progress)
		progress.start("读取书架", 0, 1)
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	report, e := a.checkLibrary(ctx)
	if progress != nil {
		progress.stop()
	}
	if e != nil {
		msg := "书库检查失败"
		if errors.Is(e, context.Canceled) {
			msg = "检查已取消"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "report": report})
}
