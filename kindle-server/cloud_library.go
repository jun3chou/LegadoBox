package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Only a freshly enumerated file can be deleted. Never take a WebDAV URL,
// filesystem path, ETag or reader book ID from the browser.
type cloudBook struct {
	ID       string `json:"id"`
	File     string `json:"file"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Name     string `json:"name"`
	Author   string `json:"author,omitempty"`
	Removed  bool   `json:"removed,omitempty"`
	OnShelf  bool   `json:"onShelf,omitempty"`
	Local    bool   `json:"local,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`

	CoverFile  string `json:"coverFile,omitempty"`
	CoverKey   string `json:"coverKey,omitempty"`
	VerifyFile bool   `json:"verifyFile,omitempty"`

	item    WebDavManifestItem
	etag    string
	shelfID string
}

type cloudLibrary struct {
	Mode        string      `json:"mode"`
	Host        string      `json:"host"`
	Directory   string      `json:"directory"`
	Books       []cloudBook `json:"books"`
	CoverSource string      `json:"coverSource,omitempty"`
	source      WebDavBookSource
	client      *http.Client
}

var errCloudChanged = errors.New("书库或文件已变更，请刷新后重新选择")

func (a *App) cloudSource() (cloudLibrary, error) {
	c := cloudLibrary{Mode: "none", Books: []cloudBook{}}
	if a.isDeviceSleeping() {
		return c, errors.New("请在设备唤醒后再管理书库")
	}
	cfg := ReadLegadoWebDavFullConfig(a.root, a.port)
	dir := cfg.AndroidProgress.Directory
	if !validLANPath(dir) || strings.Contains(dir, "/") || strings.Contains(dir, "..") {
		return c, errors.New("同步目录无效，请检查 WebDAV 设置")
	}
	c.Directory = dir + "/books/"
	if a.isLanSyncEnabled() {
		c.Mode, c.Host = "lan", "已配对设备"
		c.source.DeviceRevision = "lan-" + a.getDeviceID()
	} else if cfg.Configured && !cfg.MatchesBox {
		src, err := a.deviceBookSource()
		if err != nil {
			return c, err
		}
		u, _ := url.Parse(src.URL)
		c.Mode, c.Host, c.source = "dav", u.Host, src
	}
	return c, nil
}

func (a *App) cloudCurrent(c *cloudLibrary) bool {
	now, err := a.cloudSource()
	return err == nil && c.Mode == now.Mode && c.Directory == now.Directory && c.source.DeviceRevision == now.source.DeviceRevision
}

func (a *App) listLANCloud(ctx context.Context, c *cloudLibrary) error {
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	catalog, err := a.catalogLocked()
	if err != nil {
		return err
	}
	dir := strings.TrimSuffix(c.Directory, "/")
	items, err := a.bookViewLocked(ctx, dir, catalog)
	if err != nil {
		return err
	}
	localKeys := make(map[string]bool, len(items))
	for key, it := range items {
		if _, inCatalog := catalog[it.RelPath]; !inCatalog {
			localKeys[key] = true
		}
	}
	// Include originals published here as well as remote-only catalogue entries.
	// Never fetch from a peer or hash the reader's own offline copies.
	root := a.lanPath(dir)
	if !a.cloudPathSafe(dir) {
		return errCloudChanged
	}
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			if p == root && os.IsNotExist(e) {
				return nil
			}
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		key := c.Directory + filepath.ToSlash(rel)
		if !validLANPath(key) || !lanOriginal(key) {
			return nil
		}
		// A cold browser visit must not read gigabytes of indexed originals.
		// Verify the actual bytes of selected files again before committing.
		it := WebDavManifestItem{RelPath: key, lanVersion: a.lan.index.Versions[key]}
		if it.SHA256 == "" || it.Deleted {
			it, e = a.itemContextLocked(ctx, key)
			if e != nil {
				return e
			}
		} else {
			st, err := d.Info()
			if err != nil {
				return err
			}
			it.Size, it.ModTimeUnix = st.Size(), st.ModTime().Unix()
		}
		cur, err := catalog.current(it)
		if err != nil {
			return err
		}
		items[key] = cur
		if cur.SHA256 == it.SHA256 {
			localKeys[key] = true
		}
		return nil
	})
	if err != nil {
		return errors.New("本机同步书库读取失败，请检查书库后重试")
	}
	for key, it := range items {
		if it.Deleted || it.SHA256 == "" || !lanOriginal(key) {
			continue
		}
		c.Books = append(c.Books, cloudBook{File: strings.TrimPrefix(key, c.Directory), Size: it.Size, Modified: it.ModTimeUnix, Local: localKeys[key], item: it})
	}
	return nil
}

type cloudDirectory struct {
	XMLName xml.Name `xml:"multistatus"`
	Entries []struct {
		Href  string `xml:"href"`
		Props []struct {
			Status string `xml:"status"`
			Prop   struct {
				Type   *wdBookResourceType `xml:"resourcetype"`
				Length string              `xml:"getcontentlength"`
				Tag    string              `xml:"getetag"`
				Time   string              `xml:"getlastmodified"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

func (c *cloudLibrary) listExternal(ctx context.Context) error {
	body := []byte(strings.Replace(propfindRequestBody, "<D:displayname/>", "<D:getetag/>", 1))
	headers := map[string]string{"Depth": "1", "Content-Type": "application/xml; charset=utf-8"}
	dirs := []string{""}
	seen := map[string]bool{}
	for i := 0; i < len(dirs); i++ {
		if i >= 256 {
			return errors.New("书库子目录过多，请在 WebDAV 服务器管理")
		}
		dir := dirs[i]
		target, e := buildWebDavTargetURL(c.source.URL, c.Directory+dir, true)
		if e != nil {
			return e
		}
		base, _ := url.Parse(target)
		resp, e := doWebDavRequest(ctx, c.client, c.source, "PROPFIND", target, headers, body)
		if e != nil {
			return webDavConnectionError(e)
		}
		if resp.StatusCode != 207 && resp.StatusCode != 200 {
			resp.Body.Close()
			if i == 0 && resp.StatusCode == 404 {
				return nil
			}
			return friendlyWebDavError(resp.StatusCode, nil)
		}
		raw, e := readLimitedBytes(resp.Body, 8<<20, "目录过大")
		resp.Body.Close()
		var listing cloudDirectory
		if e != nil || xml.Unmarshal(raw, &listing) != nil {
			return errors.New("无法读取 WebDAV 目录，请检查同步地址或目录大小")
		}
		for _, entry := range listing.Entries {
			u, e := url.Parse(strings.TrimSpace(entry.Href))
			if e != nil || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
				continue
			}
			u = base.ResolveReference(u)
			if !sameWebDavOrigin(base, u) {
				continue
			}
			name, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), base.Path)
			if !ok || name == "" || strings.Contains(name, "/") || !validLANPath(name) || isHiddenOrSystemWebDavName(name) {
				continue
			}
			file := dir + name
			if seen[file] || !validLANPath(c.Directory+file) {
				continue
			}
			var folder, found, fileProps bool
			b := cloudBook{File: file}
			for _, p := range entry.Props {
				if fields := strings.Fields(p.Status); len(fields) > 0 && (len(fields) < 2 || fields[1] != "200") {
					continue
				}
				found = true
				if p.Prop.Type != nil && p.Prop.Type.Collection != nil {
					folder = true
				}
				fileProps = fileProps || p.Prop.Type != nil || p.Prop.Length != ""
				if p.Prop.Length != "" {
					b.Size, _ = strconv.ParseInt(p.Prop.Length, 10, 64)
				}
				if p.Prop.Time != "" {
					_, b.Modified = parseWebDavModTime(p.Prop.Time)
				}
				tag := strings.TrimSpace(p.Prop.Tag)
				if len(tag) >= 2 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.ContainsAny(tag[1:len(tag)-1], "\"\n\r") {
					b.etag = tag
				}
			}
			if !found {
				continue
			}
			seen[file] = true
			if len(seen) > 25000 {
				return errors.New("书库过大，请在 WebDAV 服务器管理")
			}
			if folder {
				dirs = append(dirs, file+"/")
				continue
			}
			if !lanOriginal(c.Directory+file) || strings.HasSuffix(u.Path, "/") || b.Size < 0 {
				continue
			}
			b.ReadOnly = !fileProps || b.etag == "" && b.Modified <= 0
			c.Books = append(c.Books, b)
		}
	}
	return nil
}

type cloudBinding struct {
	ID        string          `json:"id"`
	URL       string          `json:"bookUrl"`
	Name      string          `json:"name"`
	Author    string          `json:"author"`
	CoverFile string          `json:"coverFile"`
	File      shelfRemoteFile `json:"remoteFile"`
}

func cloudBindings(file string) []cloudBinding {
	data, e := readEditFile(file, lanMaxMeta)
	if e != nil {
		return nil
	}
	data = bytesTrimSpaceBOM(data)
	var rows []cloudBinding
	if len(data) > 0 && data[0] == '{' {
		var doc struct {
			Items []cloudBinding `json:"items"`
		}
		if json.Unmarshal(data, &doc) == nil {
			return doc.Items
		}
	} else if json.Unmarshal(data, &rows) == nil {
		return rows
	}
	return nil
}

// A matching title alone is never authority to remove a shelf entry.
func (c *cloudLibrary) describe(root string, display bool) {
	candidates := map[string]cloudBinding{}
	var custom map[string]bool
	if display {
		custom = make(map[string]bool)
		entries, _ := os.ReadDir(customCoverDir(root))
		for _, entry := range entries {
			if entry.Type().IsRegular() {
				custom[entry.Name()] = true
			}
		}
	}
	active, removed := map[string]cloudBinding{}, map[string]cloudBinding{}
	counts := map[string]int{}
	if c.Mode == "lan" {
		for _, s := range cloudBindings(shelfRemovedPath(root)) {
			removed[s.URL] = s
		}
	}
	for _, s := range cloudBindings(shelfStatePath(root)) {
		counts[s.ID]++
		if !strings.HasPrefix(s.URL, "local://") {
			continue
		}
		key := s.URL
		if c.Mode == "dav" {
			key = strings.TrimSpace(string(s.File))
			if key == "" {
				// Native 0.7.1 may only store remoteFile=true. A unique title is
				// a lookup hint, never proof of identity or authority to delete.
				if display {
					if _, exists := candidates[s.Name]; exists {
						candidates[s.Name] = cloudBinding{}
					} else {
						candidates[s.Name] = s
					}
				}
				continue
			}
		}
		if _, ok := active[key]; ok {
			s = cloudBinding{}
		}
		active[key] = s
	}
	for i := range c.Books {
		b := &c.Books[i]
		b.shelfID, b.OnShelf, b.Removed = "", false, false
		key := b.File
		if c.Mode == "lan" {
			key = "local://" + b.item.SHA256
		}
		s, ok := active[key]
		if ok && s.ID != "" && counts[s.ID] == 1 {
			b.shelfID = s.ID
			b.OnShelf = true
		} else if !ok && c.Mode == "lan" {
			s, b.Removed = removed[key]
		}
		b.Name, b.Author = s.Name, s.Author
		if b.Name == "" {
			b.Name = strings.TrimSuffix(path.Base(b.File), path.Ext(b.File))
		}
		if display {
			hint := s
			if c.Mode == "lan" {
				b.CoverKey = b.item.SHA256
			} else {
				if !ok {
					hint = candidates[strings.TrimSuffix(b.File, path.Ext(b.File))]
					b.VerifyFile = hint.ID != ""
				}
				if hash, local := strings.CutPrefix(hint.URL, "local://"); local && validSum(hash) {
					b.CoverKey = hash
				}
			}
			if (b.OnShelf || b.VerifyFile) && hint.ID != "" && counts[hint.ID] == 1 && validSum(b.CoverKey) {
				if name := hint.ID + ".img"; custom[name] && nativeCoverPath(root, name) != "" {
					b.CoverFile = name
				} else if ep := epubOriginalCoverName(root, hint.URL, hint.CoverFile); ep != "" {
					b.CoverFile = ep
				} else if f := hint.CoverFile; f != "" && sanitizeUploadFilename(f) == f {
					b.CoverFile = f
				}
			}
		}
		// Bind confirmation to the actual source, file revision and shelf binding.
		version, _ := json.Marshal([]any{c.Mode, c.source.DeviceRevision, c.Directory, b.File, b.Size, b.Modified, b.etag, b.item, b.shelfID, s.URL})
		b.ID = editDigest(version)
	}
	sort.Slice(c.Books, func(i, j int) bool { return c.Books[i].File < c.Books[j].File })
}

// A catalogue-only key may not exist yet. Reject links even if the target
// stays under the Kindle root (for example, a reader's local books folder).
func (a *App) cloudPathSafe(key string) bool {
	p := a.root
	rel, err := filepath.Rel(p, a.lanPath(key))
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		p = filepath.Join(p, part)
		st, err := os.Lstat(p)
		if os.IsNotExist(err) {
			return true
		}
		if err != nil || st.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

func (a *App) deleteLANCloud(ctx context.Context, c *cloudLibrary, books []cloudBook) error {
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	if !a.cloudCurrent(c) {
		return errCloudChanged
	}
	catalog, err := a.catalogLocked()
	if err != nil {
		return err
	}
	deletingPaths := make(map[string]bool, len(books))
	for _, b := range books {
		deletingPaths[b.item.RelPath] = true
	}
	remainingBySHA := map[string]bool{}
	for _, b := range c.Books {
		if !deletingPaths[b.item.RelPath] && b.item.SHA256 != "" {
			remainingBySHA[b.item.SHA256] = true
		}
	}
	cleanedLoc := map[string]bool{}
	dirNoSlash := strings.TrimSuffix(c.Directory, "/")
	changes := make([]lanChange, 0, len(books))
	device := a.getDeviceID()
	for _, b := range books {
		// An alias in books/ may refer to an older, content-addressed original.
		key := b.item.RelPath
		if !a.cloudPathSafe(key) {
			return errCloudChanged
		}
		physical, e := a.itemContextLocked(ctx, key)
		if e != nil {
			return errCloudChanged
		}
		current, e := catalog.current(physical)
		if e != nil || !current.lanVersion.same(b.item.lanVersion) {
			return errCloudChanged
		}
		changes = append(changes, lanChange{Path: key, Before: physical.lanVersion, After: current.next(device, current.SHA256, true)})

		// Also remove dangling book_file_<hash>.json pointers so the reader does
		// not treat a deleted cloud original as already uploaded.
		if sum := current.SHA256; validSum(sum) {
			locKey := bookLocationKey(sum)
			if !cleanedLoc[locKey] && a.cloudPathSafe(locKey) {
				if locItem, err := a.itemContextLocked(ctx, locKey); err == nil && locItem.SHA256 != "" && !locItem.Deleted {
					shouldClean := !remainingBySHA[sum]
					if !shouldClean {
						if raw, err := readEditFile(a.lanPath(locKey), 4096); err == nil {
							var pointed string
							if json.Unmarshal(raw, &pointed) == nil {
								if pointed == b.File || (filepath.Dir(key) == dirNoSlash && pointed == filepath.Base(key)) {
									shouldClean = true
								}
							}
						}
					}
					if shouldClean {
						cleanedLoc[locKey] = true
						changes = append(changes, lanChange{Path: locKey, Before: locItem.lanVersion, After: locItem.next(device, locItem.SHA256, true)})
					}
				}
			}
		}
	}
	if ctx.Err() != nil || !a.cloudCurrent(c) {
		return errCloudChanged
	}
	if e := a.commitLocked(changes, true); e != nil {
		return errors.New("原书删除未完成，请刷新书库检查")
	}
	for _, ch := range changes {
		a.scheduleWebDavFileMirror(ch.Path)
	}
	return nil
}

func (c *cloudLibrary) deleteExternal(ctx context.Context, b cloudBook) error {
	target, err := buildWebDavTargetURL(c.source.URL, c.Directory+b.File, false)
	if err != nil {
		return err
	}
	headers := map[string]string{}
	if b.etag != "" {
		headers["If-Match"] = b.etag
	} else if b.Modified > 0 {
		headers["If-Unmodified-Since"] = time.Unix(b.Modified, 0).UTC().Format(http.TimeFormat)
	} else {
		return errCloudChanged
	}
	resp, err := doWebDavRequest(ctx, c.client, c.source, "DELETE", target, headers, nil)
	if err != nil {
		return webDavConnectionError(err)
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case 200, 204:
		return nil
	case 404, 412:
		return errCloudChanged
	case 405:
		return errors.New("WebDAV 不允许删除原书")
	default:
		return fmt.Errorf("WebDAV 未确认删除（HTTP %d）", resp.StatusCode)
	}
}

type cloudDelete struct {
	IDs    []string `json:"ids"`
	Remove bool     `json:"remove"`
}

func (a *App) deleteCloud(ctx context.Context, c *cloudLibrary, req cloudDelete) ([]string, string) {
	byID := map[string]cloudBook{}
	for _, b := range c.Books {
		byID[b.ID] = b
	}
	chosen := make([]cloudBook, 0, len(req.IDs))
	for _, id := range req.IDs {
		b, ok := byID[id]
		if !ok || b.ReadOnly {
			return nil, errCloudChanged.Error()
		}
		delete(byID, id)
		chosen = append(chosen, b)
	}
	if req.Remove && isLegadoRunningFn() {
		return nil, "请先退出开源阅读，再同时移出书架"
	}
	if c.Mode == "lan" {
		if err := a.deleteLANCloud(ctx, c, chosen); err != nil {
			return nil, err.Error()
		}
	}
	var deleted []string
	shelf := map[string]string{}
	var warning string
	for _, b := range chosen {
		if c.Mode == "dav" {
			if !a.cloudCurrent(c) {
				warning = errCloudChanged.Error()
				break
			}
			if err := c.deleteExternal(ctx, b); err != nil {
				warning = b.File + " 删除未确认：" + err.Error()
				break
			}
		}
		deleted = append(deleted, b.ID)
		if req.Remove && b.OnShelf {
			shelf[b.shelfID] = b.ID
		}
	}
	if len(shelf) > 0 {
		// Use the reader's ordinary shelf edit, never purge or delete_local.
		// A remote batch can take time. Recheck the binding in case the
		// reader has since replaced an entry with the same shelf ID.
		check := cloudLibrary{Mode: c.Mode, Directory: c.Directory, source: c.source, Books: chosen}
		check.describe(a.root, false)
		var ids []string
		for _, b := range check.Books {
			if shelf[b.shelfID] == b.ID {
				ids = append(ids, b.shelfID)
				delete(shelf, b.shelfID)
			}
		}
		var err error
		if len(shelf) == 0 && a.cloudCurrent(c) {
			var count int
			count, err = removeShelfBooksWithOptions(ctx, a.root, ids, false, false)
			if count != len(ids) {
				err = errCloudChanged
			}
		} else {
			err = errCloudChanged
		}
		if err != nil {
			warning = strings.TrimSpace(warning + " 原书已删除，书架未完成移出，请在书架检查。")
		}
		a.invalidateStatusCache()
	}
	return deleted, warning
}

func (a *App) handleCloudLibrary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req cloudDelete
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		raw, e := readLimitedBytes(r.Body, 2<<20, "请求过大")
		if e != nil || json.Unmarshal(raw, &req) != nil || len(req.IDs) == 0 || len(req.IDs) > 25000 {
			writeJSONError(w, 400, "请选择要删除的原书")
			return
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, 409, "设备正忙，请稍后再试")
			return
		}
		defer a.opMu.Unlock()
	default:
		writeJSONError(w, 405, "仅支持 GET 或 POST")
		return
	}
	if a.isDeviceSleeping() {
		writeJSONError(w, 409, "请在设备唤醒后再管理书库")
		return
	}
	a.recordUserActivity()
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	c, err := a.cloudSource()
	if err != nil {
		writeJSONError(w, 409, err.Error())
		return
	}
	switch c.Mode {
	case "lan":
		if !a.lan.run.TryLock() {
			writeJSONError(w, 409, "正在同步或检查书库，请稍后重试")
			return
		}
		defer a.lan.run.Unlock()
		var done func()
		ctx, done = a.lanContext(ctx)
		defer done()
		err = a.listLANCloud(ctx, &c)
	case "dav":
		c.client, err = newWebDavBooksHTTPClient(c.source, 15*time.Second)
		if err == nil {
			defer c.client.CloseIdleConnections()
			// Never follow a redirected DELETE to another resource.
			c.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			err = c.listExternal(ctx)
		}
	}
	if err != nil {
		writeJSONError(w, 502, err.Error())
		return
	}
	if ctx.Err() != nil || !a.cloudCurrent(&c) {
		writeJSONError(w, 409, errCloudChanged.Error())
		return
	}
	if c.Mode != "none" {
		c.describe(a.root, r.Method == http.MethodGet)
	}
	if r.Method == http.MethodGet {
		c.CoverSource = c.coverSourceID()
		writeJSON(w, 200, map[string]any{"ok": true, "library": c})
		return
	}
	deleted, warning := a.deleteCloud(ctx, &c, req)
	if len(deleted) == 0 {
		writeJSONError(w, 409, warning)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "deleted": deleted, "warning": warning})
}

// Cover reads are optional and separate from listing and deleting originals.
// Only fixed sync metadata names are allowed, never browser-provided paths.
func (c *cloudLibrary) coverSourceID() string {
	return editDigest([]byte(c.source.DeviceRevision + "\x00" + c.Directory))
}

func (a *App) cloudCoverData(ctx context.Context, c cloudLibrary, key string, limit int64) ([]byte, error) {
	if c.Mode == "lan" {
		if !a.cloudPathSafe(key) {
			return nil, errCloudChanged
		}
		file := a.lanPath(key)
		if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() || st.Size() > limit {
			return nil, errCloudChanged
		}
		return readEditFile(file, limit)
	}
	target, err := buildWebDavTargetURL(c.source.URL, key, false)
	if err != nil {
		return nil, err
	}
	client, err := newWebDavBooksHTTPClient(c.source, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := doWebDavRequest(ctx, client, c.source, "GET", target, nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errCloudChanged
	}
	return readLimitedBytes(resp.Body, limit, "封面数据过大")
}

func (a *App) handleCloudCover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	c, err := a.cloudSource()
	q := r.URL.Query()
	if err != nil || c.Mode == "none" || q.Get("source") != c.coverSourceID() {
		w.WriteHeader(409)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	image, book := q.Get("image"), q.Get("book")
	key, limit := editsDir+"shelf_covers_v1.json", int64(4<<20)
	const maxPNG = 208 * 1024
	switch {
	case q.Has("image"):
		if !validSum(image) || q.Has("book") {
			w.WriteHeader(400)
			return
		}
		key, limit = editsDir+"cover_thumbnail_"+image+".json", int64(base64.StdEncoding.EncodedLen(maxPNG)+2)
	case q.Has("book"):
		if c.Mode != "dav" || !validSum(book) {
			w.WriteHeader(400)
			return
		}
		key, limit = bookLocationKey(book), 1024
	}
	raw, err := a.cloudCoverData(ctx, c, key, limit)
	if err != nil || !a.cloudCurrent(&c) {
		w.WriteHeader(404)
		return
	}
	if image == "" && book == "" {
		var index map[string]string
		if json.Unmarshal(raw, &index) != nil || index == nil {
			w.WriteHeader(404)
			return
		}
		for k, v := range index {
			if !validSum(k) || !validSum(v) {
				delete(index, k)
			}
		}
		writeJSON(w, 200, index)
		return
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		w.WriteHeader(404)
		return
	}
	if book != "" {
		if !validLANPath(value) || strings.Contains(value, "/") {
			w.WriteHeader(404)
			return
		}
		writeJSON(w, 200, value)
		return
	}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data) > maxPNG || editDigest(data) != image {
		w.WriteHeader(404)
		return
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 360 || cfg.Height > 540 {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}
