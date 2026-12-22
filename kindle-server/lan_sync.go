package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The reader owns /webdav. Neither its documents nor PROPFIND expose Box's
// journal, partial downloads, version vectors or deletion records.
const lanProtocol = 2
const maxWebDavFileBytes int64 = 1<<32 - 1 // FAT32 file limit

type lanClock map[string]uint64

func (v lanClock) covers(other lanClock) bool {
	for id, n := range other {
		if v[id] < n {
			return false
		}
	}
	return true
}
func (v lanClock) join(other lanClock) lanClock {
	out := lanClock{}
	for id, n := range v {
		out[id] = n
	}
	for id, n := range other {
		if n > out[id] {
			out[id] = n
		}
	}
	return out
}

type lanVersion struct {
	SHA256  string   `json:"sha256"`
	Clock   lanClock `json:"clock"`
	Deleted bool     `json:"deleted,omitempty"`
}

func (v lanVersion) same(w lanVersion) bool {
	return v.SHA256 == w.SHA256 && v.Deleted == w.Deleted && v.Clock.covers(w.Clock) && w.Clock.covers(v.Clock)
}
func (v lanVersion) next(id, sum string, del bool) lanVersion {
	c := v.Clock.join(nil)
	c[id]++
	return lanVersion{sum, c, del}
}

type WebDavManifestItem struct {
	RelPath     string `json:"relPath"`
	Size        int64  `json:"size"`
	ModTimeUnix int64  `json:"modTimeUnix"`
	lanVersion
}
type lanIndex struct {
	Tx       string
	Versions map[string]lanVersion
	Pending  map[string]bool
}
type lanStore struct {
	nextAddressSearch time.Time // automatic fallback cooldown, guarded by recent.mu

	retryAfter time.Time // guarded by webdavMu, checked only on native requests
	index      *lanIndex // protected by webdavMu
	active     sync.Map  // active requests, cancelled on suspend or disable
	recent     lanRecent
	busy       lanWork
	inbound    sync.Mutex
	transfers  sync.Map
	verified   sync.Map // digest-bound part path -> os.FileInfo
	run        sync.Mutex
}
type lanChange struct {
	Path   string     `json:"path"`
	Before lanVersion `json:"before"`
	After  lanVersion `json:"after"`
	Size   int64      `json:"size"`
	MTime  int64      `json:"mtime"`
	stage  string
}

func (a *App) lanDir() string { return filepath.Join(a.root, "legado-box", "lan-state") }
func (a *App) lanPath(p string) string {
	return filepath.Join(webdavStoreDir(a.root), filepath.FromSlash(p))
}
func validLANPath(p string) bool {
	clean, ok := cleanWebDavRelPath("/webdav/" + p)
	return ok && clean == p && p != "" && len(p) <= 4096 && !isTempWebDavFile(filepath.Base(p))
}
func validSum(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, e := hex.DecodeString(s)
	return e == nil && strings.ToLower(s) == s
}
func (v lanVersion) valid() bool {
	if !validSum(v.SHA256) || len(v.Clock) == 0 || len(v.Clock) > 128 {
		return false
	}
	for k, n := range v.Clock {
		if k == "" || len(k) > 128 || n == 0 || n >= 1<<63 {
			return false
		}
	}
	return true
}
func (a *App) saveIndexLocked() error {
	b, e := json.Marshal(a.lan.index)
	if e != nil {
		return e
	}
	return writeFileAtomic0600(filepath.Join(a.lanDir(), "index.json"), b)
}

// If power was lost between renames, the atomically replaced index is the
// commit point. A journal without that transaction ID must be rolled back.
func (a *App) loadIndexLocked() error {
	if a.lan.index != nil {
		return nil
	}
	idx := &lanIndex{Versions: map[string]lanVersion{}, Pending: map[string]bool{}}
	b, e := os.ReadFile(filepath.Join(a.lanDir(), "index.json"))
	if e == nil {
		if json.Unmarshal(b, idx) != nil || idx.Versions == nil || idx.Pending == nil {
			return errors.New("局域网同步索引损坏，已停止覆盖")
		}
		for p, v := range idx.Versions {
			if !validLANPath(p) || !v.valid() {
				return errors.New("局域网同步记录异常")
			}
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	if e = a.recoverLANLocked(idx.Tx); e != nil {
		return e
	}
	a.lan.index = idx
	return nil
}

type lanUndo struct {
	Tx      string
	Paths   []string
	Existed []bool
}

// Extend the original journal without changing older on-disk records.
// Only staged LAN files can be returned to parts on an interrupted commit.
type lanJournal struct {
	lanUndo
	Parts map[int]string `json:",omitempty"`
}

func (a *App) recoverLANLocked(committed string) error {
	dir := filepath.Join(a.lanDir(), "undo")
	b, e := os.ReadFile(filepath.Join(dir, "journal"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var j lanJournal
	if json.Unmarshal(b, &j) != nil || len(j.Paths) != len(j.Existed) || j.Tx == "" {
		return errors.New("同步回滚记录异常")
	}
	if j.Tx != committed {
		for i, p := range j.Paths {
			if !validLANPath(p) {
				return errors.New("回滚路径异常")
			}
			dst := a.lanPath(p)
			if j.Existed[i] {
				old := filepath.Join(dir, fmt.Sprint(i))
				if _, err := os.Stat(old); os.IsNotExist(err) {
					continue
				} else if err != nil {
					return err
				}
			}
			if sum, ok := j.Parts[i]; ok {
				if !validSum(sum) {
					return errors.New("回滚文件校验值异常")
				}
				part := a.partFile(p, sum)
				// A missing stage means it was already moved. Undo that move
				// before replacing/removing the destination. Never overwrite a
				// newer transfer or accept arbitrary paths from the journal.
				if _, e := os.Lstat(part); os.IsNotExist(e) {
					if _, err := os.Lstat(dst); err == nil {
						if err := os.MkdirAll(filepath.Dir(part), 0700); err != nil {
							return err
						}
						if err := os.Rename(dst, part); err != nil {
							return err
						}
					} else if !os.IsNotExist(err) {
						return err
					}
				} else if e != nil {
					return e
				}
			}
			if j.Existed[i] {
				old := filepath.Join(dir, fmt.Sprint(i))
				if e = os.Rename(old, dst); e != nil {
					return e
				}
			} else if e = os.Remove(dst); e != nil && !os.IsNotExist(e) {
				return e
			}
			delete(a.webdavETagCache, p)
		}
	}
	return os.RemoveAll(dir)
}
func (a *App) itemLocked(p string) (WebDavManifestItem, error) {
	return a.itemContextLocked(context.Background(), p)
}
func (a *App) itemContextLocked(ctx context.Context, p string) (WebDavManifestItem, error) {
	it := WebDavManifestItem{RelPath: p}
	if !validLANPath(p) {
		return it, errors.New("无效的同步路径")
	}
	if e := a.loadIndexLocked(); e != nil {
		return it, e
	}
	v := a.lan.index.Versions[p]
	path := a.lanPath(p)
	st, e := os.Stat(path)
	if os.IsNotExist(e) {
		if v.Deleted {
			it.lanVersion = v
		} else if v.SHA256 != "" {
			return it, fmt.Errorf("本地文件缺失，需检查 %s", p)
		}
		return it, nil
	}
	if e != nil {
		return it, e
	}
	if !st.Mode().IsRegular() {
		return it, fmt.Errorf("非普通文件 %s", p)
	}
	_, sum, e := a.strongETagContext(ctx, p, path, st)
	if e != nil {
		return it, e
	}
	if v.Deleted {
		return it, fmt.Errorf("%s 同时存在删除标记和外部文件，已保留现场", p)
	}
	if v.SHA256 != sum {
		// Identical pre-upgrade files have the same ancestor. A restored file
		// with a different digest must never inherit another file's clock.
		v = lanVersion{sum, lanClock{"base-" + sum: 1}, false}
	}
	it.lanVersion = v
	it.Size = st.Size()
	it.ModTimeUnix = st.ModTime().Unix()
	return it, nil
}
func (a *App) itemsForPaths(ctx context.Context, paths []string) ([]WebDavManifestItem, error) {
	sort.Strings(paths)
	var items []WebDavManifestItem
	for i, p := range paths {
		if i > 0 && paths[i-1] == p {
			continue
		}
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		a.webdavMu.Lock()
		it, e := a.itemContextLocked(ctx, p)
		a.webdavMu.Unlock()
		if e != nil {
			return nil, e
		}
		if it.SHA256 != "" {
			items = append(items, it)
		}
	}
	return items, nil
}
func (a *App) listWebDavManifest() ([]WebDavManifestItem, error) {
	return a.lanManifest(context.Background())
}
func (a *App) lanManifest(ctx context.Context) ([]WebDavManifestItem, error) {
	a.webdavMu.Lock()
	if e := a.loadIndexLocked(); e != nil {
		a.webdavMu.Unlock()
		return nil, e
	}
	paths := make([]string, 0, len(a.lan.index.Versions))
	for p := range a.lan.index.Versions {
		paths = append(paths, p)
	}
	a.webdavMu.Unlock()
	root := webdavStoreDir(a.root)
	e := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if p == root && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || isTempWebDavFile(d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if e != nil {
		return nil, e
	}
	return a.itemsForPaths(ctx, paths)
}

var errLANChanged = errors.New("同步期间内容已变更，请再次同步")
var errLANSpace = errors.New("可用空间不足")

func (a *App) commitLocked(changes []lanChange, local bool) error {
	if len(changes) == 0 {
		return nil
	}
	if e := a.loadIndexLocked(); e != nil {
		return e
	}
	seen := map[string]bool{}
	j := lanJournal{lanUndo: lanUndo{Tx: generateHexToken(16)}}
	for _, c := range changes {
		key := strings.ToLower(c.Path)
		if !validLANPath(c.Path) || seen[key] || !c.After.valid() || !c.After.Clock.covers(c.Before.Clock) {
			return errors.New("无效的同步变更")
		}
		seen[key] = true
		it, e := a.itemLocked(c.Path)
		if e != nil {
			return e
		}
		if !it.lanVersion.same(c.Before) {
			return errLANChanged
		}
		if c.Before.Clock.covers(c.After.Clock) && !c.After.same(c.Before) {
			return errLANChanged
		}
		if !c.After.Deleted && c.After.SHA256 == it.SHA256 && !it.Deleted {
			continue
		}
		if !c.After.Deleted {
			if c.stage == "" {
				return errors.New("缺少同步暂存文件")
			}
			if e = os.MkdirAll(filepath.Dir(a.lanPath(c.Path)), 0755); e != nil {
				return e
			}
		}
		if !local && !c.After.Deleted && c.stage == a.partFile(c.Path, c.After.SHA256) {
			if j.Parts == nil {
				j.Parts = map[int]string{}
			}
			j.Parts[len(j.Paths)] = c.After.SHA256
		}
		j.Paths = append(j.Paths, c.Path)
		j.Existed = append(j.Existed, it.SHA256 != "" && !it.Deleted)
	}
	dir := filepath.Join(a.lanDir(), "undo")
	if e := a.recoverLANLocked(a.lan.index.Tx); e != nil {
		return e
	}
	b, _ := json.Marshal(j)
	if e := writeFileAtomic0600(filepath.Join(dir, "journal"), b); e != nil {
		return e
	}
	idx := a.lan.index
	rollback := func(err error) error {
		a.lan.index = nil
		return errors.Join(err, a.loadIndexLocked())
	}
	n := 0
	for _, c := range changes {
		if !c.After.Deleted && c.After.SHA256 == c.Before.SHA256 && !c.Before.Deleted {
			continue
		}
		dst := a.lanPath(c.Path)
		if j.Existed[n] {
			if e := os.Rename(dst, filepath.Join(dir, fmt.Sprint(n))); e != nil {
				return rollback(e)
			}
		}
		n++
		if !c.After.Deleted {
			a.lan.verified.Delete(c.stage)
			if e := os.Rename(c.stage, dst); e != nil {
				return rollback(e)
			}
			if c.MTime > 0 {
				tm := time.Unix(c.MTime, 0)
				_ = os.Chtimes(dst, tm, tm)
			}
		}
		delete(a.webdavETagCache, c.Path)
	}
	for _, c := range changes {
		idx.Versions[c.Path] = c.After
		if local && a.lanProtocol() != 0 {
			idx.Pending[c.Path] = true
		}
	}
	idx.Tx = j.Tx
	if e := a.saveIndexLocked(); e != nil {
		return rollback(e)
	}
	_ = os.RemoveAll(dir)
	for _, c := range changes {
		if !c.After.Deleted {
			if st, e := os.Stat(a.lanPath(c.Path)); e == nil {
				a.webdavETagCache[c.Path] = webdavETagEntry{st.Size(), st.ModTime().UnixNano(), `"` + c.After.SHA256 + `"`}
			}
		}
	}
	a.bumpWebDavRev()
	return nil
}
func (a *App) checkSpace(size int64) error {
	if size > maxWebDavFileBytes {
		return errWebDavPayloadTooLarge
	}
	if size > 0 {
		if free, total, e := platformDiskUsage(a.root); e == nil && total > 0 && free < uint64(size)+(1<<20) {
			return errLANSpace
		}
	}
	return nil
}
func (a *App) stageReader(r io.Reader, size int64) (string, string, int64, error) {
	if e := a.checkSpace(size); e != nil {
		return "", "", 0, e
	}
	if e := os.MkdirAll(a.lanDir(), 0700); e != nil {
		return "", "", 0, e
	}
	f, e := os.CreateTemp(a.lanDir(), "put-*")
	if e != nil {
		return "", "", 0, e
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, maxWebDavFileBytes+1))
	if ce := f.Close(); e == nil {
		e = ce
	}
	if n > maxWebDavFileBytes {
		e = errWebDavPayloadTooLarge
	}
	if e == nil && size >= 0 && n != size {
		e = io.ErrUnexpectedEOF
	}
	if e != nil {
		_ = os.Remove(f.Name())
		return "", "", 0, e
	}
	return f.Name(), hex.EncodeToString(h.Sum(nil)), n, nil
}
func lanHTTPError(w http.ResponseWriter, e error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(e, errLANChanged):
		code = http.StatusPreconditionFailed
	case errors.Is(e, errLANSpace):
		code = http.StatusInsufficientStorage
	case errors.Is(e, errWebDavPayloadTooLarge):
		code = http.StatusRequestEntityTooLarge
	}
	http.Error(w, e.Error(), code)
}
