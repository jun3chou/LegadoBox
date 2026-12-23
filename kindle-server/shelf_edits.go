package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/image/draw"
)

// This document is independent of native library_v1 (positions) and
// shelf_edits_v1 (membership). Never write either one to change a title.
const (
	editsDir        = "kindle-legado/legado/"
	editsPath       = editsDir + "box_shelf_v1.json"
	coverPrefix     = editsDir + "box_cover_"
	coverLimit      = 256 << 10
	historyRevision = 1
)

type shelfValue struct {
	Revision int64  `json:"revision"`
	Value    string `json:"value"`
	// Retain the full resolution original on the sender.
	Original string `json:"original,omitempty"`
}
type shelfChange struct {
	Name   shelfValue `json:"name"`
	Author shelfValue `json:"author"`
	Cover  shelfValue `json:"cover"`
}
type shelfChanges map[string]shelfChange

func editDigest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func editKey(b rawShelfEntry) string {
	return editDigest([]byte(shelfBookCanonKey(ShelfBook{ID: b.ID, Source: b.Source, BookURL: b.BookURL})))
}
func coverPath(sum string) string { return coverPrefix + sum + ".jpg" }

func decodeEdits(data []byte) (shelfChanges, error) {
	var doc shelfChanges
	bad := errors.New("书籍信息同步记录无效，已保留原数据")
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > lanMergeLimit || !json.Valid(data) || dec.Decode(&doc) != nil || doc == nil {
		return nil, bad
	}
	for k, b := range doc {
		if !validSum(k) || b == (shelfChange{}) {
			return nil, bad
		}
		for _, f := range []shelfValue{b.Name, b.Author, b.Cover} {
			if f.Revision < 0 || f.Revision > 1<<60 || (f.Revision == 0 && f != (shelfValue{})) {
				return nil, bad
			}
		}
		for _, f := range []shelfValue{b.Name, b.Author} {
			if f.Original != "" || cleanShelfText(f.Value) != f.Value || utf8.RuneCountInString(f.Value) > 200 || len(f.Value) > 255 {
				return nil, bad
			}
		}
		if b.Name.Revision > 0 && b.Name.Value == "" || b.Cover.Value != "" && !validSum(b.Cover.Value) || b.Cover.Original != "" && !validSum(b.Cover.Original) {
			return nil, bad
		}
	}
	return doc, nil
}

func joinEdits(a, b shelfChanges) shelfChanges {
	// The tie-break must be symmetric when both devices edit offline.
	newer := func(x, y shelfValue) shelfValue {
		if y.Revision > x.Revision || y.Revision == x.Revision && (y.Value > x.Value || y.Value == x.Value && y.Original > x.Original) {
			return y
		}
		return x
	}
	out := make(shelfChanges, len(a))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		u := out[k]
		out[k] = shelfChange{newer(u.Name, v.Name), newer(u.Author, v.Author), newer(u.Cover, v.Cover)}
	}
	return out
}

func mergeShelfChanges(left, right []byte) ([]byte, error) {
	a, e := decodeEdits(left)
	if e != nil {
		return nil, e
	}
	b, e := decodeEdits(right)
	if e != nil {
		return nil, e
	}
	return marshalLANMerge(joinEdits(a, b))
}

func shelfStatePath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
}
func coverDir(root string) string {
	return filepath.Join(filepath.Dir(shelfStatePath(root)), "reader", "cache", "covers")
}

func readEditFile(path string, limit int64) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return readLimitedBytes(f, limit, "书籍信息同步文件过大")
}

func (a *App) localEdits() (shelfChanges, error) {
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	if e := a.loadIndexLocked(); e != nil {
		return nil, e
	}
	data, e := readEditFile(a.lanPath(editsPath), lanMergeLimit)
	if os.IsNotExist(e) {
		return shelfChanges{}, nil
	}
	if e != nil {
		return nil, e
	}
	return decodeEdits(data)
}

// Decode one local cover at a time. Bound both source pixels and wire size.
// No book file or native cached chapter is opened here.
func makeSyncCover(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	cfg, format, e := image.DecodeConfig(io.LimitReader(f, 10<<20))
	if e != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 6<<20 {
		return nil, errors.New("封面无效或尺寸过大")
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil, e
	}
	src, _, e := image.Decode(io.LimitReader(f, 10<<20))
	if e != nil {
		return nil, e
	}
	w, h := cfg.Width, cfg.Height
	if m := max(w, h); m > 960 {
		w = max(1, w*960/m)
		h = max(1, h*960/m)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	for _, q := range []int{84, 65, 40, 20} {
		buf.Reset()
		if e = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: q}); e != nil {
			return nil, e
		}
		if buf.Len() <= coverLimit {
			return buf.Bytes(), nil
		}
	}
	return nil, errors.New("封面压缩后过大")
}

func checkEditCover(data []byte, sum string) error {
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
	if e != nil || len(data) > coverLimit || !bytes.HasSuffix(data, []byte{0xff, 0xd9}) || editDigest(data) != sum || cfg.Width > 960 || cfg.Height > 960 || cfg.Width < 1 || cfg.Height < 1 {
		return errors.New("同步封面校验失败")
	}
	return nil
}

// Commit image objects before their references, using the existing LAN
// transaction and version clocks. A concurrent incoming edit is merged here.
func (a *App) storeEdits(delta shelfChanges, images map[string]string) error {
	if len(delta) == 0 {
		return nil
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	it, e := a.itemLocked(editsPath)
	if e != nil {
		return e
	}
	current := shelfChanges{}
	if it.SHA256 != "" && !it.Deleted {
		raw, e := readEditFile(a.lanPath(editsPath), lanMergeLimit)
		if e != nil {
			return e
		}
		current, e = decodeEdits(raw)
		if e != nil {
			return e
		}
	}
	merged := joinEdits(current, delta)
	var changes []lanChange
	add := func(v WebDavManifestItem, stage, sum string, size int64) {
		changes = append(changes, lanChange{Path: v.RelPath, Before: v.lanVersion, After: v.next(a.getDeviceID(), sum, false), Size: size, stage: stage})
	}
	for sum, tmp := range images {
		v, e := a.itemLocked(coverPath(sum))
		if e != nil {
			return e
		}
		if v.SHA256 == sum && !v.Deleted {
			continue
		}
		st, e := os.Stat(tmp)
		if e != nil {
			return e
		}
		add(v, tmp, sum, st.Size())
	}
	if !reflect.DeepEqual(current, merged) {
		raw, e := json.Marshal(merged)
		if e != nil {
			return e
		}
		if _, e = decodeEdits(raw); e != nil {
			return e
		}
		tmp, sum, n, e := a.stageReader(bytes.NewReader(raw), int64(len(raw)))
		if e != nil {
			return e
		}
		defer os.Remove(tmp)
		add(it, tmp, sum, n)
	}
	return a.commitLocked(changes, true)
}

type editImages map[string]string

func (m editImages) clean() {
	for _, tmp := range m {
		_ = os.Remove(tmp)
	}
}
func (m editImages) stage(a *App, data []byte) error {
	sum := editDigest(data)
	if m[sum] != "" {
		return nil
	}
	tmp, _, _, e := a.stageReader(bytes.NewReader(data), int64(len(data)))
	if e == nil {
		m[sum] = tmp
	}
	return e
}

// New native custom covers travel through cover_edits_v1. Keep an image for
// legacy peers in the Box exchange but never replace a native book's base
// cover with that thumbnail, including on a subsequent reset.
var nativeCoverOrigin = editDigest([]byte("kindle-legado/cover_edits_v1"))

type editFields struct{ name, author, cover, reset bool }

// Older versions didn't record edits. Only selected books may seed missing
// fields, and these values always lose to a normal edit on any device.
func (a *App) recordEdits(ctx context.Context, ids []string, fields editFields, history bool) (int, error) {
	live := ctx.Value(shelfRequestKey{}) != nil || isLegadoRunningFn()
	native := (fields.cover || fields.reset) && ReadLegadoVersion(a.root) == "0.7.1"
	versions := map[string]os.FileInfo{}
	remember := func(path string) error {
		if !live {
			return nil
		}
		fi, err := os.Lstat(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if fi != nil && !fi.Mode().IsRegular() {
			return shelfChanged()
		}
		versions[path] = fi
		return nil
	}
	snapshot := func() ([]byte, error) {
		if live {
			if err := liveReady(a.root, minLiveImportMemAvailBytes); err != nil {
				return nil, err
			}
			release, err := lockShelfSnapshot(a.root)
			if err != nil {
				return nil, fmt.Errorf("%w: 书架正在更新，请稍后重试", ErrShelfConflict)
			}
			defer release()
		}
		return os.ReadFile(shelfStatePath(a.root))
	}
	data, e := snapshot()
	if e != nil {
		return 0, e
	}
	var books []rawShelfEntry
	if e = json.Unmarshal(bytesTrimSpaceBOM(data), &books); e != nil {
		return 0, e
	}
	current, e := a.localEdits()
	if e != nil {
		return 0, e
	}
	byID := make(map[string]rawShelfEntry, len(books))
	for _, b := range books {
		byID[b.ID] = b
	}
	delta := shelfChanges{}
	images := editImages{}
	defer images.clean()
	for _, id := range ids {
		if a.isDeviceSleeping() {
			return 0, errors.New("设备已休眠")
		}
		if e = ctx.Err(); e != nil {
			return 0, e
		}
		b, ok := byID[id]
		if !ok {
			return 0, ErrShelfNotFound
		}
		k := editKey(b)
		old := current[k]
		next := old
		set := func(dst *shelfValue, value, original string) {
			if dst.Revision != 0 && (history || (dst.Value == value && dst.Original == original)) {
				return
			}
			rev := max(time.Now().UnixMilli(), dst.Revision+1)
			if history {
				rev = historyRevision
			}
			*dst = shelfValue{rev, value, original}
		}
		if fields.name {
			set(&next.Name, cleanShelfText(b.Name), "")
		}
		if fields.author {
			set(&next.Author, cleanShelfText(b.Author), "")
		}
		origin := ""
		path := filepath.Join(coverDir(a.root), b.CoverFile)
		if native && isValidLegadoBookID(id) && !(history && old.Cover.Revision > 0) {
			custom := filepath.Join(customCoverDir(a.root), id+".img")
			if err := remember(custom); err != nil {
				return 0, err
			}
			if fields.reset {
				if nativeCoverPath(a.root, id+".img") != "" {
					return 0, shelfChanged()
				}
				origin = nativeCoverOrigin
			} else if fields.cover && nativeCoverPath(a.root, id+".img") != "" {
				b.CoverFile = id + ".img"
				path = custom
				origin = nativeCoverOrigin
			}
		}
		if fields.reset {
			set(&next.Cover, "", origin)
		} else if fields.cover && b.CoverFile != "" && !(history && old.Cover.Revision > 0) {
			if sanitizeUploadFilename(b.CoverFile) != b.CoverFile {
				return 0, ErrShelfBadInput
			}
			if origin == "" {
				origin = editDigest([]byte(b.CoverFile))
				if err := remember(path); err != nil {
					return 0, err
				}
			}
			buf, err := makeSyncCover(path)
			if err != nil {
				if history && os.IsNotExist(err) {
					if next != old {
						delta[k] = next
					}
					continue
				}
				return 0, fmt.Errorf("《%s》封面无法同步，请先重新设置封面", b.Name)
			}
			sum := editDigest(buf)
			if sum != old.Cover.Value || old.Cover.Original != origin {
				if e = images.stage(a, buf); e != nil {
					return 0, e
				}
				set(&next.Cover, sum, origin)
			}
		}
		if next != old {
			delta[k] = next
		}
	}
	if live {
		latest, err := snapshot()
		if err != nil {
			return 0, err
		}
		for path, prev := range versions {
			now, err := os.Lstat(path)
			if prev == nil && os.IsNotExist(err) {
				continue
			}
			if err != nil || prev == nil || !os.SameFile(prev, now) || prev.Size() != now.Size() || !prev.ModTime().Equal(now.ModTime()) {
				return 0, shelfChanged()
			}
		}
		if !bytes.Equal(latest, data) || a.isDeviceSleeping() || ctx.Err() != nil {
			return 0, shelfChanged()
		}
	}
	if e = a.storeEdits(delta, images); e != nil {
		return 0, e
	}
	return len(delta), nil
}

// Called under opMu. Keep the native file intact while the reader is open.
// Newly added books pick up the same records after native sync or on exit.
func (a *App) applyShelfEdits() error {
	if !fileExists(a.lanPath(editsPath)) || a.isDeviceSleeping() || isLegadoRunningFn() || !ReadLegadoWebDavSyncContent(a.root).Library {
		return nil
	}
	changes, e := a.localEdits()
	if e != nil {
		return e
	}
	path := shelfStatePath(a.root)
	data, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var rows []map[string]json.RawMessage
	if e = json.Unmarshal(bytesTrimSpaceBOM(data), &rows); e != nil {
		return e
	}
	var version string
	dirty := false
	for _, row := range rows {
		get := func(k string) string { var s string; _ = json.Unmarshal(row[k], &s); return s }
		b := rawShelfEntry{ID: get("id"), Source: get("source"), BookURL: get("bookUrl")}
		if b.ID == "" {
			continue
		}
		change, ok := changes[editKey(b)]
		if !ok {
			continue
		}
		put := func(key, value string) {
			if get(key) != value {
				row[key], _ = json.Marshal(value)
				dirty = true
			}
		}
		if change.Name.Revision != 0 {
			put("name", change.Name.Value)
		}
		if change.Author.Revision != 0 {
			put("author", change.Author.Value)
		}
		c := change.Cover
		if c.Revision == 0 {
			continue
		}
		if c.Original == nativeCoverOrigin {
			if version == "" {
				version = ReadLegadoVersion(a.root)
			}
			if version == "0.7.1" {
				continue
			}
		}
		if c.Value == "" {
			if get("coverFile") != "" {
				delete(row, "coverFile")
				dirty = true
			}
			continue
		}
		dir := coverDir(a.root)
		old := get("coverFile")
		name := c.Value[:32] + ".jpg"
		if old != "" && sanitizeUploadFilename(old) == old && (old == name || editDigest([]byte(old)) == c.Original) && fileExists(filepath.Join(dir, old)) {
			continue
		}
		img, e := readEditFile(a.lanPath(coverPath(c.Value)), coverLimit)
		if e != nil {
			return errors.New("同步封面尚未到齐，请重试")
		}
		if e = checkEditCover(img, c.Value); e != nil {
			return e
		}
		if e = writeFileAtomic0600(filepath.Join(dir, name), img); e != nil {
			return e
		}
		put("coverFile", name)
	}
	if !dirty {
		return nil
	}
	out, e := json.Marshal(rows)
	if e != nil {
		return e
	}
	latest, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if !bytes.Equal(data, latest) || isLegadoRunningFn() || a.isDeviceSleeping() {
		return errLANChanged
	}
	if e = writeFileAtomic0600(path, out); e != nil {
		return e
	}
	a.invalidateStatusCache()
	return nil
}

func (a *App) applyLANEdits() error {
	if !fileExists(a.lanPath(editsPath)) || !a.opMu.TryLock() {
		return nil
	}
	defer a.opMu.Unlock()
	return a.applyShelfEdits()
}

func editDAV(ext *SavedWebDavSnapshot) (statsDAV, error) {
	base, e := url.Parse(strings.TrimRight(ext.URL, "/"))
	if e != nil || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "https" && !(base.Scheme == "http" && ext.AllowHttp)) {
		return statsDAV{}, errors.New("WebDAV 地址无效")
	}
	client := newOutboundHTTPClient(15*time.Second, 8*time.Second, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
	return statsDAV{client, ext, base.Scheme == "https" && strings.EqualFold(base.Hostname(), "dav.jianguoyun.com")}, nil
}

func (d statsDAV) readEdit(ctx context.Context, path string, limit int64) ([]byte, string, error) {
	r, e := d.request(ctx, "GET", path, nil, nil)
	if e != nil {
		return nil, "", errors.New("读取书籍信息失败，请检查网络")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return nil, "", nil
	}
	if r.StatusCode != 200 {
		return nil, "", fmt.Errorf("读取书籍信息失败 HTTP %d", r.StatusCode)
	}
	data, e := readLimitedBytes(r.Body, limit, "同步数据过大")
	if e != nil || len(data) == 0 {
		return nil, "", errors.New("书籍信息读取不完整")
	}
	return data, strings.TrimSpace(r.Header.Get("ETag")), nil
}

// Nutstore requires an exclusive MOVE for first creation (see statsDAV.create).
func (d statsDAV) putEditIndex(ctx context.Context, body []byte, exists bool, tag string) (int, error) {
	if exists {
		if !readerMatchTag(tag, d.nutstore) {
			return 0, errors.New("同步书籍信息需要有效的 ETag")
		}
		return d.write(ctx, "PUT", editsPath, body, map[string]string{"If-Match": tag})
	}
	if !d.nutstore {
		return d.write(ctx, "PUT", editsPath, body, map[string]string{"If-None-Match": "*"})
	}
	tmp := editsPath + "." + generateHexToken(16) + ".tmp"
	code, e := d.write(ctx, "PUT", tmp, body, map[string]string{"If-None-Match": "*"})
	if e != nil || code != 201 {
		return 0, errors.New("无法暂存书籍信息")
	}
	code, e = d.write(ctx, "MOVE", tmp, nil, map[string]string{"Destination": strings.TrimRight(d.cfg.URL, "/") + "/" + editsPath, "Overwrite": "F"})
	if e != nil || code != 201 {
		_, _ = d.write(ctx, "DELETE", tmp, nil, nil)
	}
	return code, e
}

// Only upload a new content-addressed object if this account doesn't have
// it. A retry after an interrupted index PUT must not upload the cover again.
func (a *App) publishCover(ctx context.Context, d statsDAV, sum string) error {
	path := coverPath(sum)
	code, e := d.write(ctx, "HEAD", path, nil, nil)
	if e != nil {
		return errors.New("查询同步封面失败")
	}
	if code == 200 {
		return nil
	}
	if code == 405 || code == 501 {
		// Some DAV gateways support conditional PUT but reject HEAD.
		b, _, err := d.readEdit(ctx, path, coverLimit)
		if err != nil {
			return err
		}
		if b != nil {
			return checkEditCover(b, sum)
		}
		code = 404
	}
	if code != 404 {
		return fmt.Errorf("查询同步封面失败 HTTP %d", code)
	}
	b, e := readEditFile(a.lanPath(path), coverLimit)
	if e != nil {
		return errors.New("本地缺少同步封面")
	}
	if e = checkEditCover(b, sum); e != nil {
		return e
	}
	code, e = d.write(ctx, "PUT", path, b, map[string]string{"If-None-Match": "*", "Content-Type": "image/jpeg"})
	if e != nil {
		return errors.New("上传同步封面失败")
	}
	if code != 200 && code != 201 && code != 204 && code != 412 {
		return fmt.Errorf("上传同步封面失败 HTTP %d", code)
	}
	return nil
}

func (a *App) exchangeShelfEdits(ctx context.Context, d statsDAV, keys map[string]bool) error {
	for attempt := 0; attempt < 3; attempt++ {
		data, tag, e := d.readEdit(ctx, editsPath, lanMergeLimit)
		if e != nil {
			return e
		}
		remote := shelfChanges{}
		if data != nil {
			remote, e = decodeEdits(data)
			if e != nil {
				return e
			}
		}
		local, e := a.localEdits()
		if e != nil {
			return e
		}
		for k := range local {
			if !keys[k] {
				delete(local, k)
			}
		}
		joined := joinEdits(remote, local)
		changed := !reflect.DeepEqual(remote, joined)
		if changed && data == nil {
			for _, dir := range []string{"kindle-legado", "kindle-legado/legado"} {
				code, e := d.write(ctx, "MKCOL", dir, nil, nil)
				if e != nil || code != 201 && code != 405 && code != 200 && code != 204 {
					return errors.New("无法准备书籍信息同步目录")
				}
			}
		}
		incoming := shelfChanges{}
		images := editImages{}
		defer images.clean()
		known := map[string]bool{}
		for _, v := range remote {
			known[v.Cover.Value] = true
		}
		for k, v := range joined {
			if !keys[k] {
				continue
			}
			incoming[k] = v
			sum := v.Cover.Value
			if sum == "" {
				continue
			}
			if !known[sum] {
				if e = a.publishCover(ctx, d, sum); e != nil {
					return e
				}
				known[sum] = true
			} else if images[sum] == "" && !fileExists(a.lanPath(coverPath(sum))) {
				buf, _, e := d.readEdit(ctx, coverPath(sum), coverLimit)
				if e != nil {
					return e
				}
				if e = checkEditCover(buf, sum); e != nil {
					return e
				}
				if e = images.stage(a, buf); e != nil {
					return e
				}
			}
		}
		if changed {
			body, e := marshalLANMerge(joined)
			if e != nil {
				return e
			}
			code, e := d.putEditIndex(ctx, body, data != nil, tag)
			if e != nil {
				return errors.New("写入书籍信息失败，请重试")
			}
			if code == 409 || code == 412 {
				continue
			}
			if code != 200 && code != 201 && code != 204 {
				return fmt.Errorf("写入书籍信息失败 HTTP %d", code)
			}
		}
		return a.storeEdits(incoming, images)
	}
	return errors.New("书籍信息正在被其他设备修改，请重试")
}

func (a *App) syncShelfEdits(ctx context.Context, ext *SavedWebDavSnapshot) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.lan.active.Store(ctx, cancel)
	defer a.lan.active.Delete(ctx)
	if a.isDeviceSleeping() || !ReadLegadoWebDavSyncContent(a.root).Library {
		return nil
	}
	if ext != nil {
		data, e := os.ReadFile(shelfStatePath(a.root))
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		var books []rawShelfEntry
		if e = json.Unmarshal(bytesTrimSpaceBOM(data), &books); e != nil {
			return e
		}
		if len(books) == 0 {
			return nil
		}
		keys := make(map[string]bool, len(books))
		for _, b := range books {
			if b.ID != "" {
				keys[editKey(b)] = true
			}
		}
		d, e := editDAV(ext)
		if e != nil {
			return e
		}
		defer d.client.CloseIdleConnections()
		if e = a.exchangeShelfEdits(ctx, d, keys); e != nil {
			return e
		}
	}
	return a.applyShelfEdits()
}

// The local save is complete even if indexing fails (e.g. a damaged image).
// Tell the user how to retry instead of reporting a failed local edit.
func (a *App) noteShelfEdit(id string, fields editFields) string {
	if fields == (editFields{}) {
		return ""
	}
	if _, e := a.recordEdits(context.Background(), []string{id}, fields, false); e != nil {
		return "本机已保存，同步记录失败，请在多选中补同步书籍信息"
	}
	return ""
}

// Reuse the existing reader exit event. Only contact a configured external
// account when native sync has actually updated the session state.
func (a *App) shelfEditsAfterExit(synced bool) {
	if a.isDeviceSleeping() || isLegadoRunningFn() || !a.opMu.TryLock() {
		return
	}
	defer a.opMu.Unlock()
	var ext *SavedWebDavSnapshot
	if synced {
		ext = ReadRawExternalWebDav(a.root, a.port)
		if ext != nil && !ext.AutoSync {
			ext = nil
		}
	}
	if ext == nil && !a.isLanSyncEnabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = a.syncShelfEdits(ctx, ext)
}

// An incremental index exchange also needs both peers' immutable cover
// versions. Include inactive hashes in the inventory so reverting to an old
// image reuses its version. Only the winning index's images are transferred.
func (a *App) shelfInventory(ctx context.Context, paths []string, enabled bool) ([]WebDavManifestItem, error) {
	if paths != nil {
		filtered := make([]string, 0, len(paths))
		for _, path := range paths {
			if !enabled && isEditPath(path) {
				continue
			}
			filtered = append(filtered, path)
			if path == editsPath {
				a.webdavMu.Lock()
				if err := a.loadIndexLocked(); err != nil {
					a.webdavMu.Unlock()
					return nil, err
				}
				for name := range a.lan.index.Versions {
					if strings.HasPrefix(name, coverPrefix) {
						filtered = append(filtered, name)
					}
				}
				a.webdavMu.Unlock()
			}
		}
		return a.itemsForPaths(ctx, filtered)
	}
	items, e := a.lanManifest(ctx)
	if enabled || e != nil {
		return items, e
	}
	out := items[:0]
	for _, it := range items {
		if !isEditPath(it.RelPath) {
			out = append(out, it)
		}
	}
	return out, nil
}

func isEditPath(path string) bool { return path == editsPath || strings.HasPrefix(path, coverPrefix) }
func activeCovers(edits shelfChanges) map[string]bool {
	out := map[string]bool{}
	for _, v := range edits {
		if v.Cover.Value != "" {
			out[coverPath(v.Cover.Value)] = true
		}
	}
	return out
}

func currentLANFiles(items []WebDavManifestItem, active map[string]bool) []WebDavManifestItem {
	out := items[:0]
	for _, v := range items {
		if !strings.HasPrefix(v.RelPath, coverPrefix) || active[v.RelPath] {
			out = append(out, v)
		}
	}
	return out
}
