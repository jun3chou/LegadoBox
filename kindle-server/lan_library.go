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
	ID      string `json:"id"`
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
			var key string
			if keyed {
				k, e := d.Token()
				if e != nil {
					return e
				}
				key, _ = k.(string)
			}
			var record libraryRecord
			if e := d.Decode(&record); e != nil {
				return e
			}
			if keyed {
				record.ID = key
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
	removed := a.lanShelfState(ctx, false).Removed
	books := map[string]*libraryFinding{}
	add := func(b libraryRecord) {
		url := b.URL
		if url == "" {
			url = b.Binding.URL
		}
		if len(removed) > 0 && removed[libraryKey(b.ID, url)] {
			return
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
		{shelf, ""}, {a.lanPath(lanLibraryPath), "books"},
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

const lanLibraryPath = editsDir + "library_v1.json"

// A missing file, an empty cache or an absent shelf row alone is never
// evidence of removal. Bind a native tombstone to both id and book URL.
// The peer only needs digests, never the history, titles or source URLs.
type lanShelfState struct {
	Removed map[string]bool `json:"removed,omitempty"`
	Active  map[string]bool `json:"active,omitempty"`
}

func libraryKey(id, url string) string {
	if id == "" || url == "" {
		return ""
	}
	return editDigest([]byte(id + "\x00" + url))
}

func (a *App) lanShelfState(ctx context.Context, needActive bool) lanShelfState {
	var state lanShelfState
	removals, e := os.Open(shelfRemovedPath(a.root))
	if e == nil {
		defer removals.Close()
		data, err := readLimitedBytes(lanReader{ctx: ctx, src: removals}, lanMergeLimit, "删除记录过大")
		var records []libraryRecord
		if err == nil {
			data = bytesTrimSpaceBOM(data)
			if len(data) > 0 && data[0] == '{' {
				var doc struct {
					Items []libraryRecord `json:"items"`
				}
				err = json.Unmarshal(data, &doc)
				records = doc.Items
			} else {
				err = json.Unmarshal(data, &records)
			}
		}
		if err == nil && len(records) > 0 {
			state.Removed = map[string]bool{}
			for _, r := range records {
				if r.URL == "" {
					r.URL = r.Binding.URL
				}
				if key := libraryKey(r.ID, r.URL); key != "" {
					state.Removed[key] = true
				}
			}
		}
	}
	if len(state.Removed) == 0 && !needActive {
		return state
	}
	// Do not interpret a missing, truncated or malformed shelf as empty.
	path := shelfStatePath(a.root)
	before := fileStatSig(path)
	if !before.exists {
		return lanShelfState{}
	}
	if needActive {
		state.Active = map[string]bool{}
	}
	if err := readLibraryRecords(ctx, path, "", func(b libraryRecord) {
		key := libraryKey(b.ID, b.URL)
		delete(state.Removed, key)
		if needActive && key != "" {
			state.Active[key] = true
		}
	}); err != nil || before != fileStatSig(path) {
		return lanShelfState{}
	}
	return state
}

// Filter only the native sync index. Leave originals, annotations, reading
// history and the reader's own shelf untouched. Preserve unknown fields.
func filterLANLibrary(data []byte, removed map[string]bool) ([]byte, error) {
	var doc map[string]json.RawMessage
	var books map[string]json.RawMessage
	if len(removed) == 0 || json.Unmarshal(data, &doc) != nil || string(doc["version"]) != "1" || json.Unmarshal(doc["books"], &books) != nil {
		return nil, nil
	}
	changed := false
	for id, row := range books {
		var b libraryRecord
		if json.Unmarshal(row, &b) != nil {
			continue
		}
		url := b.Binding.URL
		if url == "" {
			url = b.URL
		}
		if key := libraryKey(id, url); key != "" && removed[key] {
			delete(books, id)
			changed = true
		}
	}
	if !changed {
		return nil, nil
	}
	data, err := json.Marshal(books)
	if err != nil {
		return nil, err
	}
	doc["books"] = data
	return marshalLANMerge(doc)
}

// Bind the filtered bytes to a new version, under the normal batch
// preconditions. A pull of the unmodified index can reuse its staged file.
func (p lanPeer) filterLibrary(it WebDavManifestItem, stage, localSum string) (WebDavManifestItem, string, error) {
	if it.Size > lanMergeLimit {
		return it, stage, errLANConflict
	}
	path := stage
	if path == "" {
		if it.SHA256 == localSum {
			path = p.a.lanPath(it.RelPath)
		} else {
			var err error
			stage, err = p.pull(it)
			if err != nil {
				return it, "", err
			}
			path = stage
		}
	}
	data, err := readLANRecord(path, it.SHA256)
	if err != nil {
		return it, stage, err
	}
	data, err = filterLANLibrary(data, p.removed)
	if data == nil || err != nil {
		return it, stage, err
	}
	sum := editDigest(data)
	dst := p.a.partFile(it.RelPath, sum)
	release, err := p.a.lockPart(dst)
	if err != nil {
		return it, stage, err
	}
	defer release()
	if err = p.a.checkSpace(int64(len(data))); err != nil {
		return it, stage, err
	}
	if err = writeFileAtomic0600(dst, data); err != nil {
		return it, stage, err
	}
	if stage != "" {
		if done, e := p.a.lockPart(stage); e == nil {
			p.a.lan.verified.Delete(stage)
			_ = os.Remove(stage)
			done()
		}
	}
	// A one-way push does not advance the sender's own stored counter.
	// Keep filtering separate from the native writer's next revision.
	it.lanVersion = it.next("removed-"+editDigest([]byte(p.a.getDeviceID())), sum, false)
	it.Size = int64(len(data))
	return it, dst, nil
}
