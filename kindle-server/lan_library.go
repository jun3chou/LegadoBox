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
	if remaining > 0 && a.lanProtocol() != 0 {
		a.webdavMu.Lock()
		catalog, err := a.catalogLocked()
		a.webdavMu.Unlock()
		if err != nil {
			out.Incomplete = true
		}
		for _, it := range catalog {
			if b := books[it.SHA256]; b != nil && b.Source == "missing" {
				b.Source = "cloud"
			}
		}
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
	Removed    map[string]bool `json:"removed,omitempty"`
	Active     map[string]bool `json:"active,omitempty"`
	Unreliable bool            `json:"unreliable,omitempty"`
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
	// A new device can accept removals. A failed or unstable read must
	// veto filtering on either side, even when Active is omitted on the wire.
	path := shelfStatePath(a.root)
	before, err := os.Stat(path)
	if os.IsNotExist(err) && len(state.Removed) == 0 {
		return lanShelfState{}
	}
	if err != nil || !before.Mode().IsRegular() {
		return lanShelfState{Unreliable: true}
	}
	if needActive {
		state.Active = map[string]bool{}
	}
	if err := readLibraryRecords(ctx, path, "", func(b libraryRecord) {
		key := libraryKey(b.ID, b.URL)
		if key == "" {
			state.Unreliable = true
			return
		}
		delete(state.Removed, key)
		if needActive {
			state.Active[key] = true
		}
	}); err != nil || state.Unreliable {
		return lanShelfState{Unreliable: true}
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return lanShelfState{Unreliable: true}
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

// Only remote originals need entries in this private index. Never create a
// placeholder in webdav-store: that would advertise a false download source.
// All reads and writes are protected by webdavMu.
type lanCatalog map[string]WebDavManifestItem

func (a *App) catalogPath() string { return filepath.Join(a.lanDir(), "originals.json") }

func (a *App) catalogLocked() (lanCatalog, error) {
	if err := a.loadIndexLocked(); err != nil {
		return nil, err
	}
	entries := lanCatalog{}
	f, err := os.Open(a.catalogPath())
	if os.IsNotExist(err) {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err = readLANJSON(f, &entries); err != nil || entries == nil {
		return nil, errors.New("原书目录损坏")
	}
	for k, it := range entries {
		if !validLANPath(k) || !lanOriginal(k) || it.RelPath != k || !it.valid() || it.Deleted || it.Size < 0 || it.Size > maxWebDavFileBytes {
			return nil, errors.New("原书目录记录异常")
		}
		// A completed download or deletion wins even after an interrupted
		// catalogue cleanup. The file journal remains the commit point.
		if v := a.lan.index.Versions[k]; v.Clock.covers(it.Clock) {
			delete(entries, k)
		}
	}
	return entries, nil
}

func (books lanCatalog) current(local WebDavManifestItem) (WebDavManifestItem, error) {
	remote, ok := books[local.RelPath]
	if !ok || local.Clock.covers(remote.Clock) {
		return local, nil
	}
	if !remote.Clock.covers(local.Clock) {
		return local, errLANConflict
	}
	return remote, nil
}

// Synchronization and verification see the logical directory. A single-file
// fetch uses the physical inventory only, so an offline copy is never relayed
// through another device that only knows its name.
func (a *App) syncInventory(ctx context.Context, paths []string, edits bool) ([]WebDavManifestItem, error) {
	items, err := a.shelfInventory(ctx, paths, edits)
	if err != nil {
		return nil, err
	}
	if paths != nil {
		anyBook := false
		for _, key := range paths {
			if lanOriginal(key) {
				anyBook = true
				break
			}
		}
		if !anyBook {
			return items, nil
		}
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	books, err := a.catalogLocked()
	if err != nil || len(books) == 0 {
		return items, err
	}
	for i, it := range items {
		if _, ok := books[it.RelPath]; ok {
			if items[i], err = books.current(it); err != nil {
				return nil, err
			}
			delete(books, it.RelPath)
		}
	}
	if paths == nil {
		for _, it := range books {
			items = append(items, it)
		}
	} else {
		for _, key := range paths {
			if it, ok := books[key]; ok {
				items = append(items, it)
				delete(books, key)
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].RelPath < items[j].RelPath })
	return items, nil
}

// Validate logical versions before replacing the directory. Keep deletions
// in the ordinary journal, including tombstones for never-downloaded books.
func (a *App) commitCatalogLocked(ctx context.Context, changes []lanChange) error {
	books, err := a.catalogLocked()
	if err != nil {
		return err
	}
	files := make([]lanChange, 0, len(changes))
	seen := make(map[string]bool)
	dirty := false
	var replaced []WebDavManifestItem
	for _, c := range changes {
		if !lanOriginal(c.Path) {
			files = append(files, c)
			continue
		}
		k := strings.ToLower(c.Path)
		if seen[k] || !c.After.Clock.covers(c.Before.Clock) || c.Before.Clock.covers(c.After.Clock) {
			return errLANChanged
		}
		seen[k] = true
		physical, err := a.itemContextLocked(ctx, c.Path)
		if err != nil {
			return err
		}
		current, err := books.current(physical)
		if err != nil || !current.lanVersion.same(c.Before) {
			return errLANChanged
		}
		if c.After.Deleted || !physical.Deleted && physical.SHA256 == c.After.SHA256 {
			c.Before = physical.lanVersion
			files = append(files, c)
			if _, ok := books[c.Path]; ok {
				delete(books, c.Path)
				dirty = true
			}
		} else {
			if !physical.Deleted && physical.SHA256 != "" && bookCollection(c.Path) != "" {
				replaced = append(replaced, physical)
			}
			books[c.Path] = WebDavManifestItem{RelPath: c.Path, Size: c.Size, ModTimeUnix: c.MTime, lanVersion: c.After}
			dirty = true
		}
	}
	// Stage the directory before committing ordinary reader records, so a
	// full disk cannot publish a batch whose catalogue never fit.
	pending := a.catalogPath() + ".pending"
	if dirty {
		data, err := json.Marshal(books)
		if err != nil {
			return err
		}
		if len(data) > lanMaxMeta {
			return errors.New("原书目录过大")
		}
		if err = a.checkSpace(int64(len(data))); err != nil {
			return err
		}
		if err = writeFileAtomic0600(pending, data); err != nil {
			return err
		}
		defer os.Remove(pending)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(files) > 0 {
		if err = a.commitLocked(files, false); err != nil {
			return err
		}
	}
	if dirty {
		for _, old := range replaced {
			for _, name := range lanBookAlternates(old.RelPath, old.SHA256) {
				alias := books[name]
				if alias.SHA256 == old.SHA256 && alias.Clock["base-"+old.SHA256] > 0 {
					if err := a.moveBookLocked(old, alias); err != nil {
						return err
					}
					break
				}
			}
		}
		if err = os.Rename(pending, a.catalogPath()); err != nil {
			return err
		}
		a.bumpWebDavRev()
	}
	return nil
}

// Project legacy hash-addressed files into the native book browser too.
// Resolve aliases back to their real LAN paths on GET, never create files
// at the alias, and prefer the native filename when both formats exist.
func (a *App) bookViewLocked(ctx context.Context, root string, books lanCatalog) (lanCatalog, error) {
	view := lanCatalog{}
	legacy := lanCatalog{}
	named := map[string]bool{}
	const old = editsDir + "files_v1/"
	for key, it := range books {
		if strings.HasPrefix(key, root+"/") {
			view[key] = it
			named[it.SHA256] = true
		}
		if strings.HasPrefix(key, old) && filepath.Dir(key) == strings.TrimSuffix(old, "/") {
			legacy[key] = it
		}
	}
	for key, v := range a.lan.index.Versions {
		if v.Deleted {
			continue
		}
		if strings.HasPrefix(key, root+"/") {
			named[v.SHA256] = true
		}
		if strings.HasPrefix(key, old) && filepath.Dir(key) == strings.TrimSuffix(old, "/") && legacy[key].SHA256 == "" {
			if st, err := os.Stat(a.lanPath(key)); err == nil && st.Mode().IsRegular() {
				legacy[key] = WebDavManifestItem{RelPath: key, Size: st.Size(), ModTimeUnix: st.ModTime().Unix(), lanVersion: v}
			}
		}
	}
	if len(legacy) == 0 || root != ReadLegadoWebDavFullConfig(a.root, a.port).AndroidProgress.Directory+"/books" {
		return view, nil
	}
	titles := map[string]string{}
	_ = readLibraryRecords(ctx, a.lanPath(lanLibraryPath), "books", func(b libraryRecord) {
		sum, ok := strings.CutPrefix(b.Binding.URL, "local://")
		if ok && validSum(sum) && b.Name != "" {
			titles[sum] = b.Name
		}
	})
	for key, it := range legacy {
		if named[it.SHA256] {
			continue
		}
		name := filepath.Base(key)
		ext := filepath.Ext(name)
		if title := titles[it.SHA256]; title != "" && strings.TrimSuffix(name, ext) == it.SHA256 {
			title = strings.NewReplacer("/", "_", "\\", "_").Replace(title)
			name = strings.TrimLeft(sanitizeAndTruncateBookNameUTF8(title, 160), ".") + "-" + it.SHA256[:12] + ext
		}
		alias := root + "/" + name
		if !lanOriginal(alias) || !validLANPath(alias) || view[alias].SHA256 != "" || a.lan.index.Versions[alias].SHA256 != "" || fileExists(a.lanPath(alias)) {
			continue
		}
		view[alias] = it
	}
	return view, ctx.Err()
}

// Match the native publisher's name_conflict retry. The digest belongs to
// the book being renamed, so the reader's book_file_<hash> lookup stays unique.
func lanBookAlternates(key, sum string) [2]string {
	dir, name := filepath.Split(key)
	ext := filepath.Ext(name)
	stem := sanitizeAndTruncateBookNameUTF8(strings.TrimSuffix(name, ext), 200)
	prefix := dir + stem + "-"
	return [2]string{prefix + sum[:12] + ext, prefix + sum[:24] + ext}
}

// Only independently published, named originals can be split. Updates,
// tombstones and content-addressed files retain normal version resolution.
func lanBookCollision(l, r WebDavManifestItem, direction string) (keep, rename WebDavManifestItem, ok bool) {
	if l.SHA256 == "" || r.SHA256 == "" || l.SHA256 == r.SHA256 || l.Deleted || r.Deleted ||
		!lanOriginal(l.RelPath) || bookCollection(l.RelPath) == "" || l.Clock.covers(r.Clock) || r.Clock.covers(l.Clock) {
		return
	}
	// For one-way sync keep the sender's name so it can serve the book
	// immediately. Bidirectional runs choose the same pair from either end.
	if direction == "pull" || (direction != "push" && l.SHA256 > r.SHA256) {
		l, r = r, l
	}
	l.Clock = l.Clock.join(r.Clock)
	r.Clock = lanClock{"base-" + r.SHA256: 1}
	return l, r, true
}

func bookLocationKey(sum string) string { return editsDir + "book_file_" + sum + ".json" }

func planBookNames(keys []string, lookup func(string) (*WebDavManifestItem, *WebDavManifestItem), direction string) (lanCatalog, map[string]string, error) {
	var split lanCatalog
	var locations map[string]string
	for _, key := range keys {
		l, r := lookup(key)
		keep, other, ok := lanBookCollision(*l, *r, direction)
		if !ok {
			continue
		}
		if split == nil {
			split = lanCatalog{}
			locations = map[string]string{}
		}
		for _, alias := range lanBookAlternates(key, other.SHA256) {
			x, y := lookup(alias)
			available := func(it WebDavManifestItem) bool { return !it.Deleted && (it.SHA256 == "" || it.SHA256 == other.SHA256) }
			if !available(*x) || !available(*y) || !available(split[alias]) {
				continue
			}
			other.RelPath = alias
			other.Clock = other.Clock.join(x.Clock).join(y.Clock)
			split[key], split[alias] = keep, other
			if filepath.Dir(key) == bookCollection(key) {
				locations[bookLocationKey(other.SHA256)] = filepath.Base(alias)
			}
			break
		}
		if other.RelPath == key {
			return nil, nil, &lanPathError{key, errLANConflict}
		}
	}
	return split, locations, nil
}

func (a *App) stageBookLocation(key, filename string, l, r WebDavManifestItem) (WebDavManifestItem, string, error) {
	raw, err := json.Marshal(filename)
	if err != nil {
		return l, "", err
	}
	sum := editDigest(raw)
	it := WebDavManifestItem{RelPath: key, Size: int64(len(raw)), lanVersion: lanVersion{SHA256: sum, Clock: l.Clock.join(r.Clock)}}
	it.lanVersion = it.next("book-name", sum, false)
	stage := a.partFile(key, sum)
	release, err := a.lockPart(stage)
	if err != nil {
		return l, "", err
	}
	defer release()
	if err = writeFileAtomic0600(stage, raw); err != nil {
		return l, "", err
	}
	return it, stage, nil
}

// Move only the device's own bytes, within the same directory. Release the
// old index key first: after an interruption either filename is recoverable
// as an unindexed original with its normal base-<digest> clock.
func (a *App) moveBookLocked(old, alias WebDavManifestItem) error {
	src, dst := a.lanPath(old.RelPath), a.lanPath(alias.RelPath)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return errLANConflict
	}
	idx := a.lan.index
	delete(idx.Versions, old.RelPath)
	if err := a.saveIndexLocked(); err != nil {
		a.lan.index = nil
		return err
	}
	delete(a.webdavETagCache, old.RelPath)
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	idx.Versions[alias.RelPath] = alias.lanVersion
	if err := a.saveIndexLocked(); err != nil {
		a.lan.index = nil
		return err
	}
	return nil
}
