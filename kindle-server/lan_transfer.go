package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	lanShelfOrderPath  = "LegadoPlus/Sync/order.json"
	lanTransferTimeout = 30 * time.Minute
	lanFileAPI         = "/api/sync/peer/webdav-file"
	lanListAPI         = "/api/sync/peer/webdav-manifest"
	lanMaxMeta         = 32 << 20
)

// Register requests only while a user/native sync is active. No ticker,
// wakeup, startup scan or reconnect loop is needed.
func (a *App) lanContext(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	a.lan.active.Store(ctx, cancel)
	a.lan.busy.enter(ctx)
	if a.lanProtocol() == 0 {
		cancel()
	}
	return ctx, func() { cancel(); a.lan.active.Delete(ctx); a.lan.busy.leave() }
}
func (a *App) stopLANTransfers() {
	a.lan.active.Range(func(_, v any) bool { v.(context.CancelFunc)(); return true })
}
func (a *App) lanProtocol() int {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	if a.boxCfg.LanSyncEnabled && !a.isDeviceSleeping() {
		return lanProtocol
	}
	return 0
}

type lanListing struct {
	Catalog        bool                 `json:"catalog,omitempty"`
	Unpublished    bool                 `json:"unpublished,omitempty"`
	ApplyReading   bool                 `json:"applyReading,omitempty"`
	ShelfEdits     bool                 `json:"shelfEdits,omitempty"`
	NeedsPeerToken bool                 `json:"needsPeerToken,omitempty"`
	PeerTokenFP    string               `json:"peerTokenFp,omitempty"`
	OK             bool                 `json:"ok"`
	ID             string               `json:"id"`
	Protocol       int                  `json:"protocol"`
	Items          []WebDavManifestItem `json:"items"`
}

func readLANJSON(r io.Reader, v any) error {
	d := json.NewDecoder(io.LimitReader(r, lanMaxMeta+1))
	if e := d.Decode(v); e != nil || d.InputOffset() > lanMaxMeta {
		if e != nil && mayHaveMoved(e) {
			return e
		}
		return errors.New("同步清单损坏或过大")
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("无效的同步清单")
	}
	return nil
}
func (a *App) allowLAN(w http.ResponseWriter, r *http.Request) bool {
	if a.lanProtocol() == 0 {
		writeJSONError(w, 403, "局域网同步已停用")
		return false
	}
	if r.Header.Get("X-Box-LAN") != "2" || r.Header.Get("X-Box-Target") != a.getDeviceID() {
		writeJSONError(w, 409, "请更新两端 LegadoBox 并重新扫描")
		return false
	}
	return true
}
func (a *App) handlePeerWebDavManifest(w http.ResponseWriter, r *http.Request) {
	if !a.allowLAN(w, r) {
		return
	}
	ctx, done := a.lanContext(r.Context())
	defer done()
	var items []WebDavManifestItem
	var e error
	inventory := a.shelfInventory
	catalog := r.Header.Get("X-Box-Catalog") == "1"
	if catalog {
		inventory = a.syncInventory
	}
	enabled := ReadLegadoWebDavSyncContent(a.root).Library
	switch r.Method {
	case "GET":
		items, e = inventory(ctx, nil, enabled)
	case "POST":
		var paths []string
		if readLANJSON(r.Body, &paths) != nil || paths == nil {
			writeJSONError(w, 400, "无效的文件列表")
			return
		}
		items, e = inventory(ctx, paths, enabled)
	default:
		w.WriteHeader(405)
		return
	}
	if e != nil {
		lanHTTPError(w, e)
		return
	}
	a.learnLANCaller(ctx, r)
	w.Header().Set("Content-Type", "application/json")
	senderID := strings.TrimSpace(r.Header.Get("X-Box-Sender"))
	var storedPeerTok string
	if senderID != "" && senderID != a.getDeviceID() {
		storedPeerTok = a.getPeerToken(senderID)
	}
	needsPeerToken := senderID != "" && senderID != a.getDeviceID() && storedPeerTok == ""
	listing := lanListing{
		Catalog:        catalog,
		ApplyReading:   r.Method == http.MethodGet && a.canApplyLANReading(),
		ShelfEdits:     enabled,
		NeedsPeerToken: needsPeerToken,
		PeerTokenFP:    peerTokenFingerprint(storedPeerTok),
		OK:             true, ID: a.getDeviceID(), Protocol: lanProtocol, Items: items,
	}
	if listing.ApplyReading && r.Header.Get("X-Box-Check-Reading") == "1" {
		listing.Unpublished = a.unpublishedReading(ctx)
	}
	_ = json.NewEncoder(w).Encode(listing)
}
func (a *App) partFile(p, sum string) string {
	h := sha256.Sum256([]byte(p))
	return filepath.Join(a.lanDir(), "parts", hex.EncodeToString(h[:])+"-"+sum)
}
func fileLen(p string) int64 {
	if st, e := os.Stat(p); e == nil {
		return st.Size()
	}
	return 0
}
func (a *App) lockPart(path string) (func(), error) {
	// A part may be the last copy on this device. Age alone tells us
	// nothing about its contents. Verified parts move on successful commit.
	if _, busy := a.lan.transfers.LoadOrStore(path, true); busy {
		return nil, errLANChanged
	}
	return func() { a.lan.transfers.Delete(path) }, nil
}

var errLANPartDigest = errors.New("文件校验失败")

// Only complete, digest-verified parts participate in a transaction. A short
// network read leaves a resumable prefix outside the published WebDAV tree.
func (a *App) receivePart(ctx context.Context, part, sum string, offset, total int64, r io.Reader) error {
	if offset < 0 || offset > total || total > maxWebDavFileBytes {
		return errWebDavPayloadTooLarge
	}
	if offset != 0 && fileLen(part) != offset {
		return errLANChanged
	}
	if e := a.checkSpace(total - offset); e != nil {
		return e
	}
	if e := os.MkdirAll(filepath.Dir(part), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	a.lan.verified.Delete(part)
	if e = f.Truncate(offset); e != nil {
		return e
	}
	h := sha256.New()
	if offset > 0 {
		if _, e = io.CopyN(h, lanReader{ctx: ctx, src: f}, offset); e != nil {
			return e
		}
	}
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, total-offset+1))
	if e != nil {
		return e
	}
	if n != total-offset {
		return io.ErrUnexpectedEOF
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		_ = os.Remove(part)
		return errLANPartDigest
	}
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	a.lan.verified.Store(part, st)
	return nil
}
func (a *App) handlePeerWebDavFile(w http.ResponseWriter, r *http.Request) {
	if !a.allowLAN(w, r) {
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(lanTransferTimeout))
	if r.Method == "POST" {
		if r.URL.Query().Get("apply") == "reading" {
			ctx, done := a.lanContext(r.Context())
			defer done()
			if !a.lan.run.TryLock() {
				writeJSONError(w, 409, "同步正在进行")
				return
			}
			defer a.lan.run.Unlock()
			if !a.canApplyLANReading() {
				writeJSONError(w, 409, "本机同步配置已更改")
				return
			}
			writeJSON(w, 200, a.applyLANReading(ctx))
			return
		}
		var changes []lanChange
		if e := readLANJSON(r.Body, &changes); e != nil || len(changes) == 0 {
			writeJSONError(w, 400, "无效的同步提交")
			return
		}
		ctx, done := a.lanContext(r.Context())
		defer done()
		defer a.trackInbound("接收提交")()
		if e := a.applyLAN(ctx, changes, true); e != nil {
			lanHTTPError(w, e)
			return
		}
		w.WriteHeader(204)
		return
	}
	q := r.URL.Query()
	p, sum := q.Get("path"), q.Get("sha")
	if !validLANPath(p) || !validSum(sum) {
		writeJSONError(w, 400, "无效的文件版本")
		return
	}
	part := a.partFile(p, sum)
	switch r.Method {
	case "GET":
		ctx, done := a.lanContext(r.Context())
		defer done()
		a.webdavMu.Lock()
		it, e := a.itemContextLocked(ctx, p)
		if e == nil && (it.Deleted || it.SHA256 != sum) {
			e = errLANChanged
		}
		var f *os.File
		if e == nil {
			f, e = os.Open(a.lanPath(p))
		}
		a.webdavMu.Unlock()
		if e != nil {
			lanHTTPError(w, e)
			return
		}
		defer f.Close()
		stop := context.AfterFunc(ctx, func() { _ = f.Close() })
		defer stop()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("ETag", `"`+sum+`"`)
		http.ServeContent(w, r, filepath.Base(p), time.Unix(it.ModTimeUnix, 0), f)
	case "HEAD":
		a.partHead(w, r, part, sum)
	case "PUT":
		if lanOriginal(p) {
			writeJSONError(w, 409, "原书按需下载，请更新发送端 LegadoBox")
			return
		}
		off, e := strconv.ParseInt(q.Get("offset"), 10, 64)
		if e != nil || off < 0 || off > maxWebDavFileBytes || r.ContentLength < 0 || r.ContentLength > maxWebDavFileBytes-off {
			w.WriteHeader(413)
			return
		}
		release, e := a.lockPart(part)
		if e != nil {
			lanHTTPError(w, e)
			return
		}
		defer release()
		ctx, done := a.lanContext(r.Context())
		defer done()
		stop := context.AfterFunc(ctx, func() { _ = r.Body.Close() })
		defer stop()
		if r.ContentLength >= 8<<20 {
			defer a.trackInbound("接收大文件")()
		}
		if e = a.receivePart(ctx, part, sum, off, off+r.ContentLength, r.Body); e != nil {
			lanHTTPError(w, e)
			return
		}
		w.WriteHeader(204)
	default:
		w.WriteHeader(405)
	}
}
func (a *App) applyLAN(ctx context.Context, changes []lanChange, catalog bool) error {
	if e := a.commitLANFiles(ctx, changes, catalog); e != nil {
		return e
	}
	for _, c := range changes {
		if isEditPath(c.Path) {
			return a.applyLANEdits()
		}
	}
	return nil
}

func (a *App) commitLANFiles(ctx context.Context, changes []lanChange, catalog bool) error {
	hasBooks := false
	for i := range changes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c := &changes[i]
		if !validLANPath(c.Path) || !c.After.valid() || c.Size < 0 || c.Size > maxWebDavFileBytes {
			return errors.New("同步文件参数异常")
		}
		if catalog && lanOriginal(c.Path) {
			hasBooks = true
			continue
		}
		if c.After.Deleted || (!c.Before.Deleted && c.After.SHA256 == c.Before.SHA256) {
			continue
		}
		c.stage = a.partFile(c.Path, c.After.SHA256)
		release, e := a.lockPart(c.stage)
		if e != nil {
			return e
		}
		defer release()
		st, e := os.Stat(c.stage)
		if e != nil || st.Size() != c.Size {
			return errLANChanged
		}
		if isEditPath(c.Path) {
			if !ReadLegadoWebDavSyncContent(a.root).Library {
				return errLANChanged
			}
			raw, e := readLANRecord(c.stage, c.After.SHA256)
			if e != nil {
				return e
			}
			if c.Path == editsPath {
				if _, e = decodeEdits(raw); e != nil {
					return e
				}
			} else if c.Path != coverPath(c.After.SHA256) || checkEditCover(raw, c.After.SHA256) != nil {
				return errLANChanged
			}
			continue
		}
		if a.verifiedPart(c.stage, st) {
			continue
		}
		sum, e := lanDigest(ctx, c.stage)
		if e != nil {
			return e
		}
		if sum != c.After.SHA256 {
			_ = os.Remove(c.stage)
			return errors.New("暂存文件校验失败")
		}
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	if a.lanProtocol() == 0 {
		return errors.New("同步已停用")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if hasBooks {
		return a.commitCatalogLocked(ctx, changes)
	}
	// Another sync could have published a newer edition during the GET.
	if !catalog && len(changes) == 1 && lanOriginal(changes[0].Path) {
		c := changes[0]
		books, err := a.catalogLocked()
		if err != nil {
			return err
		}
		newer := books[c.Path]
		if !c.After.Clock.covers(newer.Clock) || (newer.Clock.covers(c.After.Clock) && !c.After.same(newer.lanVersion)) {
			return errLANChanged
		}
	}
	return a.commitLocked(changes, false)
}

type lanPeer struct {
	catalog, supportsCatalog  bool
	checkReading, unpublished bool
	applyReading              bool
	hasAlternate              bool
	shelfEdits                bool
	needsPeerToken            bool
	peerTokenFP               string
	a                         *App
	ctx                       context.Context
	client                    *http.Client
	base, token, id           string
}

var errLANUnauthorized = errors.New("需要输入目标 Kindle 屏幕上的 4 位验证码")

// lanHTTPError returns plain text, while writeJSONError returns an error field.
// Only read a small diagnostic from the failed request, never a whole error page.
func lanPeerErrorDetail(resp *http.Response) string {
	const limit = 4096
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return ""
	}
	msg := strings.TrimSpace(string(data))
	kind, _, _ := strings.Cut(strings.ToLower(resp.Header.Get("Content-Type")), ";")
	switch {
	case kind == "application/json" || strings.HasPrefix(msg, "{"):
		var result struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &result) != nil {
			return ""
		}
		msg = strings.TrimSpace(result.Error)
	case kind != "" && kind != "text/plain":
		return ""
	}
	if strings.HasPrefix(msg, "<") || strings.ContainsRune(msg, 0) {
		return ""
	}
	if chars := []rune(msg); len(chars) > 160 {
		return string(chars[:160]) + "…"
	}
	return msg
}

func (p lanPeer) request(method, path string, body io.Reader, length int64, offset int64) (*http.Response, error) {
	if p.a.lanProtocol() == 0 || p.a.isDeviceSleeping() {
		return nil, errors.New("同步已暂停")
	}
	r, e := http.NewRequestWithContext(p.ctx, method, p.base+path, body)
	if e != nil {
		return nil, e
	}
	if length >= 0 {
		r.ContentLength = length
	}
	if offset > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	r.Header.Set("X-Box-LAN", "2")
	if p.catalog && (path == lanListAPI || path == lanFileAPI) {
		r.Header.Set("X-Box-Catalog", "1")
	}
	if path == lanListAPI && p.checkReading {
		r.Header.Set("X-Box-Check-Reading", "1")
	}
	if path == lanListAPI && ReadLegadoWebDavSyncContent(p.a.root).Library {
		r.Header.Set("X-Box-Shelf-Edits", "1")
	}
	if path == lanListAPI {
		if selfID := p.a.getDeviceID(); selfID != "" {
			r.Header.Set("X-Box-Sender", selfID)
		}
		if p.a.port > 0 {
			r.Header.Set("X-Box-Port", strconv.Itoa(p.a.port))
		}
	}
	r.Header.Set("X-Box-Target", p.id)
	p.a.setPeerAuthHeaders(r, p.token)
	resp, e := p.client.Do(r)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, errLANUnauthorized
		case 412:
			return nil, errLANChanged
		case 507:
			return nil, errLANSpace
		}
		var failure error = fmt.Errorf("对端返回 HTTP %d", resp.StatusCode)
		if detail := lanPeerErrorDetail(resp); detail != "" {
			failure = fmt.Errorf("对端提示：%s", detail)
		} else if resp.StatusCode == 403 || resp.StatusCode == 409 {
			failure = errors.New("请检查对端同步开关及版本")
		}
		switch resp.StatusCode {
		case 403, 404, 409:
			return nil, lanEndpointError{failure}
		}
		return nil, failure
	}
	return resp, nil
}
func (p *lanPeer) listing(paths []string) ([]WebDavManifestItem, error) {
	method := "GET"
	var body io.Reader
	if paths != nil {
		method = "POST"
		b, _ := json.Marshal(paths)
		body = strings.NewReader(string(b))
	}
	resp, e := p.request(method, lanListAPI, body, -1, 0)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	var m lanListing
	if e = readLANJSON(resp.Body, &m); e != nil {
		return nil, e
	}
	if m.ID != "" && m.ID != p.id {
		return nil, errLANIdentity
	}
	if !m.OK || m.Protocol != lanProtocol || m.ID != p.id {
		return nil, errors.New("对端设备或同步协议不匹配")
	}
	p.supportsCatalog = m.Catalog
	p.applyReading = m.ApplyReading
	p.unpublished = m.Unpublished
	p.shelfEdits = m.ShelfEdits && ReadLegadoWebDavSyncContent(p.a.root).Library
	p.needsPeerToken = m.NeedsPeerToken
	p.peerTokenFP = strings.TrimSpace(m.PeerTokenFP)
	allowed := map[string]bool{}
	for _, path := range paths {
		allowed[path] = true
	}
	seen := map[string]bool{}
	for _, it := range m.Items {
		if strings.HasPrefix(it.RelPath, coverPrefix) {
			if it.Size > coverLimit || it.RelPath != coverPath(it.SHA256) {
				return nil, errLANConflict
			}
			if p.shelfEdits && allowed[editsPath] {
				allowed[it.RelPath] = true
			}
		}
		if isEditPath(it.RelPath) && (!p.shelfEdits || it.Deleted || it.Size > lanMergeLimit) {
			return nil, errLANConflict
		}
		if !validLANPath(it.RelPath) || !it.valid() || it.Size < 0 || it.Size > maxWebDavFileBytes || seen[it.RelPath] || (paths != nil && !allowed[it.RelPath]) {
			return nil, errors.New("对端清单异常")
		}
		seen[it.RelPath] = true
	}
	return m.Items, nil
}
func fileAPI(it WebDavManifestItem) string {
	return lanFileAPI + "?path=" + url.QueryEscape(it.RelPath) + "&sha=" + it.SHA256
}

// Only arm an idle timeout while this GET has another verified source.
// A slow but continuously progressing book has no additional duration limit.
const lanSourceIdle = 5 * time.Second

type lanBookStream struct {
	io.Reader
	timer *time.Timer
}

func (s lanBookStream) Read(b []byte) (int, error) {
	s.timer.Reset(lanSourceIdle)
	n, err := s.Reader.Read(b)
	s.timer.Stop()
	return n, err
}

func (p lanPeer) pull(it WebDavManifestItem) (string, error) {
	part := p.a.partFile(it.RelPath, it.SHA256)
	release, e := p.a.lockPart(part)
	if e != nil {
		return "", e
	}
	defer release()
	off, e := p.a.partOffset(p.ctx, part, it.SHA256, it.Size)
	if e != nil {
		return "", e
	}
	if off == it.Size && it.Size > 0 {
		return part, nil
	}
	if e = p.a.checkSpace(it.Size - off); e != nil {
		return "", e
	}
	var idle *time.Timer
	if p.hasAlternate {
		var cancel context.CancelFunc
		p.ctx, cancel = context.WithCancel(p.ctx)
		defer cancel()
		idle = time.AfterFunc(lanSourceIdle, cancel)
		defer idle.Stop()
	}
	resp, e := p.request("GET", fileAPI(it), nil, -1, off)
	if e != nil {
		return "", e
	}
	defer resp.Body.Close()
	if off > 0 && resp.StatusCode != 206 || resp.ContentLength != it.Size-off {
		return "", errLANChanged
	}
	var body io.Reader = resp.Body
	if idle != nil {
		idle.Stop()
		body = lanBookStream{body, idle}
	}
	return part, p.a.receivePart(p.ctx, part, it.SHA256, off, it.Size, lanReader{ctx: p.ctx, src: body, progress: lanProgressFrom(p.ctx)})
}
func (p lanPeer) push(it WebDavManifestItem, src string, off int64) error {
	if off == it.Size && it.Size > 0 {
		return nil
	}
	api := fileAPI(it)
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	if _, e = f.Seek(off, io.SeekStart); e != nil {
		return e
	}
	var body io.Reader = lanReader{ctx: p.ctx, src: f, progress: lanProgressFrom(p.ctx)}
	if it.Size == 0 {
		body = http.NoBody
	}
	resp, e := p.request("PUT", api+"&offset="+strconv.FormatInt(off, 10), body, it.Size-off, 0)
	if e != nil {
		return e
	}
	resp.Body.Close()
	return nil
}
func (p lanPeer) commit(cs []lanChange) error {
	if len(cs) == 0 {
		return nil
	}
	b, e := json.Marshal(cs)
	if e != nil {
		return e
	}
	resp, e := p.request("POST", lanFileAPI, strings.NewReader(string(b)), -1, 0)
	if e != nil {
		return e
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		return errLANChanged
	}
	return nil
}

// Native shelf order is independent of positions, membership and reading
// time. Keep both concurrent orders without joining their clocks: neither
// device has incorporated the other's order. Pin the pair for final verification.
type lanKeptOrder struct {
	local, remote lanVersion
}

var errLANKeepOrder = errors.New("书架排序各自保留")

func (p lanPeer) resolve(l, r WebDavManifestItem, edits func() shelfChanges) (WebDavManifestItem, string, error) {
	if l.SHA256 == "" {
		return r, "", nil
	}
	if r.SHA256 == "" {
		return l, "", nil
	}
	lc, rc := l.Clock.covers(r.Clock), r.Clock.covers(l.Clock)
	if lc && !rc {
		return l, "", nil
	}
	if rc && !lc {
		return r, "", nil
	}
	if lc && rc && !l.lanVersion.same(r.lanVersion) {
		return l, "", errLANConflict
	}
	joined := l.Clock.join(r.Clock)
	if l.SHA256 == r.SHA256 || l.Deleted && r.Deleted {
		if r.Deleted && (!l.Deleted || r.SHA256 < l.SHA256) {
			l = r
		}
		l.Clock = joined
		return l, "", nil
	}
	if l.Deleted || r.Deleted || l.Size > lanMergeLimit || r.Size > lanMergeLimit {
		return l, "", errLANConflict
	}
	if l.RelPath == lanShelfOrderPath {
		return l, "", errLANKeepOrder
	}
	if lanOriginal(l.RelPath) || !strings.HasSuffix(strings.ToLower(l.RelPath), ".json") {
		return l, "", errLANConflict
	}
	b, e := p.pull(r)
	if e != nil {
		return l, "", e
	}
	keep := false
	defer func() {
		if !keep {
			p.a.lan.verified.Delete(b)
			_ = os.Remove(b)
		}
	}()
	first, e := readLANRecord(p.a.lanPath(l.RelPath), l.SHA256)
	if e != nil {
		return l, "", e
	}
	second, e := readLANRecord(b, r.SHA256)
	if e != nil {
		return l, "", e
	}
	data, e := mergeLANJSON(l.RelPath, first, second)
	if e == errLANConflict && (l.RelPath == davV2LibraryPath || l.RelPath == davV2CoverIndex) {
		data, e = reconcileShelfCache(l.RelPath, first, second, edits())
	}
	if e != nil {
		return l, "", e
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	old := l.SHA256
	l.Clock = joined
	l.SHA256 = sum
	l.Size = int64(len(data))
	l.ModTimeUnix = time.Now().Unix()
	if sum == r.SHA256 {
		keep = true
		return l, b, nil
	}
	if sum == old {
		return l, "", nil
	}
	dst := p.a.partFile(l.RelPath, sum)
	release, e := p.a.lockPart(dst)
	if e != nil {
		return l, "", e
	}
	defer release()
	if e = writeFileAtomic0600(dst, data); e != nil {
		return l, "", e
	}
	return l, dst, nil
}
func (a *App) verifiedPart(path string, st os.FileInfo) bool {
	cached, ok := a.lan.verified.Load(path)
	if !ok {
		return false
	}
	old := cached.(os.FileInfo)
	return os.SameFile(old, st) && st.ModTime() == old.ModTime() && st.Size() == old.Size()
}
func readLANRecord(path, expected string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, lanMergeLimit+1))
	if e != nil || len(data) > lanMergeLimit || fmt.Sprintf("%x", sha256.Sum256(data)) != expected {
		return nil, errLANChanged
	}
	return data, nil
}
func (a *App) syncLANOnce(ctx context.Context, base, token, id, direction string, paths []string) (res WebDavSyncResult, failure error) {
	diag := lanFailureLog{phase: "读取清单"}
	markLAN(ctx, diag.phase)
	defer func() { diag.save(a, failure) }()
	progress := lanProgressFrom(ctx)
	ctx, done := a.lanContext(ctx)
	defer done()
	client := lanClient()
	defer client.CloseIdleConnections()
	peer := lanPeer{catalog: true, a: a, ctx: ctx, client: client, base: base, token: token, id: id}
	if moves := movesFor(ctx); paths == nil && moves != nil && !moves.auto && direction != "push" {
		peer.checkReading = true
	}
	remote, e := peer.listing(paths)
	if e == nil && peer.checkReading && peer.applyReading && peer.unpublished {
		progress.phase("整理对端阅读记录")
		res.readingHint = peer.applyReadingData()
		peer.checkReading = false
		remote, e = peer.listing(paths)
	}
	if e != nil {
		return res, e
	}
	moves := movesFor(ctx)
	if a.isPinRequired() && (peer.token != "" || (moves != nil && !moves.auto)) {
		stalePeerToken := peer.peerTokenFP != "" && peer.peerTokenFP != a.trustedPeerTokenFingerprint(peer.id)
		if peer.needsPeerToken || stalePeerToken {
			a.provisionReversePeerToken(ctx, peer.base, peer.token, peer.id)
		}
	}
	res.applyPeer = peer.applyReading
	local, e := a.syncInventory(ctx, paths, peer.shelfEdits)
	if e != nil {
		return res, e
	}
	// Keep one small index into both manifests. Duplicating full records
	// in two hash tables is expensive on devices with little free RAM.
	type pair struct{ local, remote *WebDavManifestItem }
	pairs := make(map[string]pair, max(len(local), len(remote)))
	keys := make([]string, 0, max(len(local), len(remote)))
	for i := range local {
		k := local[i].RelPath
		pairs[k] = pair{local: &local[i]}
		keys = append(keys, k)
	}
	for i := range remote {
		k := remote[i].RelPath
		entry, ok := pairs[k]
		if !ok {
			keys = append(keys, k)
		}
		entry.remote = &remote[i]
		pairs[k] = entry
	}
	empty := WebDavManifestItem{}
	lookup := func(key string) (*WebDavManifestItem, *WebDavManifestItem) {
		entry := pairs[key]
		if entry.local == nil {
			entry.local = &empty
		}
		if entry.remote == nil {
			entry.remote = &empty
		}
		return entry.local, entry.remote
	}
	// Check both the alternate filename and LegadoPlus/Sync/resources.json,
	// even if the mirror batch originally contained just the book.
	if paths != nil {
		var extra []string
		needRes := false
		for _, key := range keys {
			l, r := lookup(key)
			if _, other, ok := lanBookCollision(*l, *r, direction); ok {
				for _, name := range lanBookAlternates(key, other.SHA256) {
					if _, exists := pairs[name]; !exists {
						extra = append(extra, name)
					}
				}
				if filepath.Dir(key) == bookCollection(key) {
					needRes = true
				}
			}
		}
		if needRes {
			if _, exists := pairs[davV2ResourcesPath]; !exists {
				extra = append(extra, davV2ResourcesPath)
			}
		}
		if len(extra) > 0 {
			query := peer
			more, err := query.listing(extra)
			if err != nil {
				return res, err
			}
			here, err := a.syncInventory(ctx, extra, peer.shelfEdits)
			if err != nil {
				return res, err
			}
			for i := range here {
				pairs[here[i].RelPath] = pair{local: &here[i]}
			}
			for i := range more {
				k := more[i].RelPath
				entry := pairs[k]
				entry.remote = &more[i]
				pairs[k] = entry
			}
		}
	}
	split, renames, err := planBookNames(keys, lookup, direction)
	if err != nil {
		return res, err
	}
	if len(split) > 0 {
		seen := make(map[string]bool, len(keys))
		for _, k := range keys {
			seen[k] = true
		}
		start := len(keys)
		for k := range split {
			if !seen[k] {
				keys = append(keys, k)
			}
		}
		if len(renames) > 0 && !seen[davV2ResourcesPath] {
			keys = append(keys, davV2ResourcesPath)
		}
		if paths != nil {
			res.bookPaths = slices.Clone(keys[start:])
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		x, y := keys[i], keys[j]
		if x == editsPath || y == editsPath {
			return x == editsPath && y != editsPath
		}
		xl, xr := lookup(x)
		yl, yr := lookup(y)
		sx, sy := max(xl.Size, xr.Size), max(yl.Size, yr.Size)
		if sx == sy {
			return x < y
		}
		return sx < sy
	})
	diag.phase = "检查冲突"
	markLAN(ctx, diag.phase)
	progress.phase(diag.phase)
	var bodies []lanBody
	// Resolve the Box index first. Its winning fields control native cache conflicts and image transfers.
	localEdit, _ := lookup(editsPath)
	editFile, editSum := a.lanPath(editsPath), localEdit.SHA256
	var edits shelfChanges
	loadEdits := func() shelfChanges {
		if editSum == "" || edits != nil {
			return edits
		}
		raw, e := readLANRecord(editFile, editSum)
		if e != nil {
			return nil
		}
		edits, _ = decodeEdits(raw)
		return edits
	}
	var covers map[string]bool
	var pulls, pushes []lanChange
	var failures []error
	for _, key := range keys {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if strings.HasPrefix(key, coverPrefix) && editSum != "" {
			if covers == nil {
				doc := loadEdits()
				if doc == nil {
					return res, errLANChanged
				}
				covers = activeCovers(doc)
			}
			if !covers[key] {
				continue
			}
		}
		left, right := lookup(key)
		l, r := *left, *right
		updateRes := key == davV2ResourcesPath && len(renames) > 0
		if l.lanVersion.same(r.lanVersion) && split[key].SHA256 == "" && !updateRes {
			res.SkippedFiles++
			continue
		}

		target, renamed := split[key]
		var stage string
		var err error
		if updateRes {
			target, stage, err = peer.stageRenamedResources(l, r, renames)
		} else if !renamed {
			target, stage, err = peer.resolve(l, r, loadEdits)
		}
		if err == errLANKeepOrder {
			res.keptOrder = &lanKeptOrder{l.lanVersion, r.lanVersion}
			res.SkippedFiles++
			continue
		}
		if err != nil {
			diag.add(key, err)
			failures = append(failures, fmt.Errorf("%s：%w", key, err))
			continue
		}
		pull := !target.lanVersion.same(l.lanVersion)
		push := !target.lanVersion.same(r.lanVersion)
		if direction == "pull" {
			push = false
		}
		if direction == "push" {
			pull = false
		}
		if lanOriginal(key) {
			if push && !target.Deleted && !peer.supportsCatalog {
				return res, errors.New("请更新对端 LegadoBox 以同步按需下载书目")
			}
			if !target.Deleted {
				if pull && (l.Deleted || l.SHA256 != target.SHA256) {
					res.catalogIn++
				}
				if push && (r.Deleted || r.SHA256 != target.SHA256) {
					res.catalogOut++
				}
			}
		} else if !target.Deleted {
			if pull && stage == "" && (l.Deleted || l.SHA256 != target.SHA256) {
				// The shelf index is merge input. Stage it before resolving native
				// records, but publish it only with the validated batch.
				if key == editsPath {
					stage, err = peer.pull(target)
					if err != nil {
						return res, &lanPathError{key, err}
					}
				} else {
					bodies = append(bodies, lanBody{item: target})
				}
			}
			if key == editsPath && (pull || push) {
				if stage != "" {
					editFile, editSum = stage, target.SHA256
				}
				doc := loadEdits()
				if doc == nil {
					return res, &lanPathError{key, errLANConflict}
				}
				covers = activeCovers(doc)
				// A locally edited or merged index may reference an object
				// absent from both inventories. Never publish it on its own.
				for path := range covers {
					lc, rc := lookup(path)
					if (lc.SHA256 == "" || lc.Deleted) && (rc.SHA256 == "" || rc.Deleted) {
						err := &lanPathError{path, errors.New("同步封面缺失")}
						diag.add(path, err)
						failures = append(failures, err)
					}
				}
			}
			if push && (r.Deleted || r.SHA256 != target.SHA256) {
				if stage == "" {
					stage = a.lanPath(key)
				}
				bodies = append(bodies, lanBody{item: target, source: stage})
			}
		}
		if key == editsPath && target.Deleted {
			editSum = ""
		}
		c := lanChange{Path: key, After: target.lanVersion, Size: target.Size, MTime: target.ModTimeUnix}
		if pull {
			c.Before = l.lanVersion
			pulls = append(pulls, c)
		}
		if push {
			c.Before = r.lanVersion
			pushes = append(pushes, c)
		}
	}
	// Never publish a partial set after a failed transfer. Completed staged
	// files stay outside the store and can be reused on the next explicit sync.
	if len(failures) > 0 {
		return res, fmt.Errorf("%w（共 %d 项）", errors.Join(failures...), len(failures))
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if len(bodies) > 0 {
		diag.phase = "检查空间与暂存"
		markLAN(ctx, diag.phase)
		progress.phase(diag.phase)
		total, err := peer.preflight(bodies)
		if err != nil {
			return res, err
		}
		diag.phase = "传输"
		markLAN(ctx, diag.phase)
		progress.begin(len(bodies), total)
		for _, body := range bodies {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if body.source == "" {
				_, err = peer.pull(body.item)
			} else {
				err = peer.push(body.item, body.source, body.offset)
			}
			if err != nil {
				diag.add(body.item.RelPath, err)
				return res, fmt.Errorf("%s：%w", body.item.RelPath, err)
			}
			progress.advance(0, true)
		}
	}
	diag.phase = "提交"
	markLAN(ctx, diag.phase)
	progress.phase(diag.phase)
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if len(pushes) > 0 {
		a.webdavMu.Lock()
		var books lanCatalog
		for _, c := range pushes {
			it, err := a.itemContextLocked(ctx, c.Path)
			if err == nil && lanOriginal(c.Path) {
				if books == nil {
					books, err = a.catalogLocked()
				}
				if err == nil {
					it, err = books.current(it)
				}
			}
			original, _ := lookup(c.Path)
			if err != nil || !it.lanVersion.same(original.lanVersion) {
				a.webdavMu.Unlock()
				if err == nil {
					err = errLANChanged
				}
				return res, &lanPathError{c.Path, err}
			}
		}
		a.webdavMu.Unlock()
	}
	if e = peer.commit(pushes); e != nil {
		return res, e
	}
	res.PushedFiles = len(pushes)
	if len(pulls) > 0 {
		if e = a.applyLAN(ctx, pulls, true); e != nil {
			return res, e
		}
		res.PulledFiles = len(pulls)
	}
	if paths == nil && len(pulls) == 0 {
		return res, a.applyLANEdits()
	}
	return res, nil
}
func lanBase(p DiscoveredPeer) string {
	return "http://" + net.JoinHostPort(p.IP, strconv.Itoa(p.Port))
}

// Missing locally is not proof that the first peer to reply has the
// current file. Resolve only a single unambiguous head, including deletes.
func (a *App) healLAN(ctx context.Context, key string) error {
	a.webdavMu.Lock()
	it, e := a.itemLocked(key)
	a.webdavMu.Unlock()
	if e != nil || (it.SHA256 != "" && !lanOriginal(key)) || a.isDeviceSleeping() {
		return e
	}
	ctx, done := a.lanContext(ctx)
	defer done()
	// Fast pass first (UDP + concurrent known-peer probe) without subnet scan.
	peers := a.discoverOnlineWebDavPeers(ctx, "")
	// On-demand download is user-initiated; do not let background mirror cooldown block recovery.
	ctx = withLANMoves(ctx, false)
	client := lanClient()
	defer client.CloseIdleConnections()
	var best WebDavManifestItem
	var owner lanPeer
	original := lanOriginal(key)
	var sources []lanPeer
	var unavailable error
	probePeers := func(candidates []DiscoveredPeer) error {
		// A broken device must not consume the entire reader request while
		// another device has the book. Limit only the small single-file query.
		list := func(remote *lanPeer) ([]WebDavManifestItem, error) {
			if original && len(candidates) > 1 {
				query, cancel := context.WithTimeout(ctx, 4*time.Second)
				defer cancel()
				probe := *remote
				probe.ctx = query
				return probe.listing([]string{key})
			}
			return remote.listing([]string{key})
		}
		for _, p := range candidates {
			remote := lanPeer{a: a, ctx: ctx, client: client, base: lanBase(p), token: a.getPeerToken(p.DeviceID), id: p.DeviceID}
			curIP, curPort := p.IP, p.Port
			items, e := list(&remote)
			if e != nil {
				if moved, ok := a.relocated(ctx, remote.id, remote.base, e); ok {
					remote.base = lanBase(moved)
					curIP, curPort = moved.IP, moved.Port
					items, e = list(&remote)
				}
				if e != nil {
					if errors.Is(e, errLANUnauthorized) {
						a.clearRejectedLANToken(ctx, PeerView{DeviceID: remote.id, IP: curIP, Port: curPort})
					}
					if !original || ctx.Err() != nil {
						return e
					}
					unavailable = e
					continue
				}
			}
			if len(items) == 0 {
				continue
			}
			cand := items[0]
			if !cand.Deleted && cand.SHA256 == best.SHA256 && !best.Deleted && cand.Size == best.Size {
				sources = append(sources, remote)
			}
			if best.SHA256 != "" {
				x, y := best.Clock.covers(cand.Clock), cand.Clock.covers(best.Clock)
				if x && y && !cand.lanVersion.same(best.lanVersion) {
					return errLANConflict
				}
				if x {
					continue
				}
				if !y {
					if best.SHA256 != cand.SHA256 {
						return errLANConflict
					}
					if best.Deleted || !cand.Deleted {
						continue
					}
				}
			}
			if cand.SHA256 != best.SHA256 || cand.Deleted != best.Deleted || cand.Size != best.Size {
				sources = []lanPeer{remote}
			}
			best, owner = cand, remote
		}
		return nil
	}
	if e := probePeers(peers); e != nil {
		return e
	}
	seen := make(map[string]DiscoveredPeer, len(peers))
	for _, p := range peers {
		seen[p.DeviceID] = p
	}
	if best.SHA256 == "" && ctx.Err() == nil && !a.isDeviceSleeping() {
		if retried := a.retryMissingKnownWebDavPeers(ctx, "", seen); len(retried) > 0 {
			for _, p := range retried {
				seen[p.DeviceID] = p
			}
			if e := probePeers(retried); e != nil {
				return e
			}
		}
	}
	if best.SHA256 == "" && ctx.Err() == nil && !a.isDeviceSleeping() {
		if extra := a.discoverMissingWebDavPeers(ctx, "", seen); len(extra) > 0 {
			if e := probePeers(extra); e != nil {
				return e
			}
		}
	}
	if best.SHA256 == "" {
		if original {
			log.Printf("[lan] on-demand fetch missed key=%q peers=%d err=%v", key, len(seen), unavailable)
		}
		return unavailable
	}
	if original {
		a.webdavMu.Lock()
		books, err := a.catalogLocked()
		a.webdavMu.Unlock()
		if err != nil {
			return err
		}
		current, err := books.current(it)
		if err != nil {
			return err
		}
		if !best.Clock.covers(current.Clock) {
			if current.SHA256 != best.SHA256 || current.Deleted || best.Deleted {
				return errLANChanged
			}
			best.Clock = best.Clock.join(current.Clock)
		} else if current.Clock.covers(best.Clock) && !current.lanVersion.same(best.lanVersion) {
			return errLANConflict
		}
		if it.lanVersion.same(best.lanVersion) {
			return nil
		}
	}
	if !best.Deleted && (it.Deleted || it.SHA256 != best.SHA256) {
		if !original {
			sources = []lanPeer{owner}
		}
		for i, source := range sources {
			source.hasAlternate = i+1 < len(sources)
			e = source.pullWithRelocation(best)
			// An interrupted source may have left a corrupt prefix. After
			// verification discarded it, retry the new source once from zero.
			if i > 0 && errors.Is(e, errLANPartDigest) && ctx.Err() == nil {
				e = source.pullWithRelocation(best)
			}
			if e == nil || ctx.Err() != nil {
				break
			}
		}
		if e != nil {
			if original {
				log.Printf("[lan] on-demand pull failed key=%q sources=%d err=%v", key, len(sources), e)
			}
			return e
		}
	}
	return a.applyLAN(ctx, []lanChange{{Path: key, Before: it.lanVersion, After: best.lanVersion, Size: best.Size, MTime: best.ModTimeUnix}}, false)
}

func (p lanPeer) pullWithRelocation(it WebDavManifestItem) error {
	_, err := p.pull(it)
	if err == nil {
		return nil
	}
	moved, ok := p.a.relocated(p.ctx, p.id, p.base, err)
	if !ok {
		return err
	}
	p.base = lanBase(moved)
	items, err := p.listing([]string{it.RelPath})
	if err != nil {
		return err
	}
	if len(items) != 1 || !items[0].lanVersion.same(it.lanVersion) {
		return errLANChanged
	}
	_, err = p.pull(it)
	return err
}

func lanClient() *http.Client {
	client := newWebDavStreamClient(90 * time.Second)
	client.Timeout = lanTransferTimeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

// A later peer may introduce data that earlier devices did not see.
// Verification is bounded to the current interaction and never polls.
func (a *App) verifyLANOnce(ctx context.Context, base, token, id string, kept *lanKeptOrder) (failure error) {
	diag := lanFailureLog{phase: "核对结果"}
	defer func() { diag.save(a, failure) }()
	ctx, done := a.lanContext(ctx)
	defer done()
	client := lanClient()
	defer client.CloseIdleConnections()
	peer := lanPeer{catalog: true, a: a, ctx: ctx, client: client, base: base, token: token, id: id}
	remote, e := peer.listing(nil)
	if e != nil {
		return e
	}
	local, e := a.syncInventory(ctx, nil, peer.shelfEdits)
	if e != nil {
		return e
	}
	if peer.shelfEdits && fileExists(a.lanPath(editsPath)) {
		edits, err := a.localEdits()
		if err != nil {
			return err
		}
		active := activeCovers(edits)
		remote, local = currentLANFiles(remote, active), currentLANFiles(local, active)
	}
	if len(remote) != len(local) {
		return errLANChanged
	}
	for i, it := range local {
		if kept != nil && it.RelPath == lanShelfOrderPath && remote[i].RelPath == lanShelfOrderPath {
			if !it.lanVersion.same(kept.local) || !remote[i].lanVersion.same(kept.remote) {
				return &lanPathError{it.RelPath, errLANChanged}
			}
			kept = nil
			continue
		}
		if it.RelPath != remote[i].RelPath || !it.lanVersion.same(remote[i].lanVersion) {
			return &lanPathError{it.RelPath, errLANChanged}
		}
	}
	if kept != nil {
		return &lanPathError{lanShelfOrderPath, errLANChanged}
	}
	return nil
}

// A native collection listing after reconnect is an opportunity to flush
// pending writes. This is a cooldown, not a timer or a discovery loop.
func (a *App) retryLANPending() {
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	if a.lan.index == nil || time.Now().Before(a.lan.retryAfter) {
		return
	}
	for path := range a.lan.index.Pending {
		a.lan.retryAfter = time.Now().Add(time.Minute)
		a.scheduleWebDavFileMirror(path)
		break
	}
}
func (a *App) mirrorLANBatch(batch []string) {
	if a.lanProtocol() == 0 {
		return
	}
	a.lan.run.Lock()
	defer a.lan.run.Unlock()
	if a.lanProtocol() == 0 {
		return
	}
	ctx, cancel := a.lanContext(context.Background())
	defer cancel()
	ctx = withLANMoves(ctx, true)
	a.webdavMu.Lock()
	if a.loadIndexLocked() != nil {
		a.webdavMu.Unlock()
		return
	}
	a.lan.retryAfter = time.Now().Add(time.Minute)
	pending := map[string]lanVersion{}
	for path := range a.lan.index.Pending {
		pending[path] = a.lan.index.Versions[path]
	}
	for _, path := range batch {
		pending[path] = a.lan.index.Versions[path]
	}
	a.webdavMu.Unlock()
	paths := make([]string, 0, len(pending))
	for path := range pending {
		paths = append(paths, path)
	}
	if len(paths) == 0 || ctx.Err() != nil {
		return
	}
	peers := a.discoverOnlineWebDavPeers(ctx, "")
	if len(peers) == 0 {
		return
	}
	ctx, finish := a.trackLAN(ctx, "自动同步", "读取清单")
	defer finish()
	failed := false
	seen := map[string]bool{}
	for _, p := range peers {
		seen[p.DeviceID] = true
	}
	// Preserve pending paths when only a subset of previously synced
	// devices is online. They are retried by the next native write.
	for _, p := range a.listKnownPeers() {
		if p.LastSyncUnix > 0 && !seen[p.DeviceID] {
			failed = true
		}
	}
	var revisit int
	for i, p := range peers {
		res, e := a.syncLAN(ctx, lanBase(p), a.getPeerToken(p.DeviceID), p.DeviceID, "auto", paths)
		if e != nil {
			failed = true
			continue
		}
		if moved, ok := movedPeer(ctx, p.DeviceID); ok {
			p = moved
		}
		a.rememberMirror(p)
		// Include generated names in the rest of this mirror run, including
		// the return pass to devices visited before the collision.
		for _, key := range res.bookPaths {
			if !slices.Contains(paths, key) {
				paths = append(paths, key)
			}
		}
		if res.PulledFiles > 0 {
			revisit = i
		}
	}
	for _, p := range peers[:revisit] {
		res, e := a.syncLAN(ctx, lanBase(p), a.getPeerToken(p.DeviceID), p.DeviceID, "auto", paths)
		if e != nil || res.PulledFiles > 0 {
			failed = true
		}
	}
	if failed && len(paths) == len(pending) {
		return
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	if a.loadIndexLocked() != nil {
		return
	}
	if failed {
		for _, key := range paths[len(pending):] {
			a.lan.index.Pending[key] = true
		}
		_ = a.saveIndexLocked()
		return
	}
	for path, version := range pending {
		if a.lan.index.Versions[path].same(version) {
			delete(a.lan.index.Pending, path)
		}
	}
	_ = a.saveIndexLocked()
}
