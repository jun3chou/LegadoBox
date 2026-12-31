package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A full-length file left by another process still needs its digest checked.
// Never discard it on cancellation or an I/O error.
func lanDigest(ctx context.Context, path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, lanReader{ctx: ctx, src: f}); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Caller holds the part lock. Verification is reused only for this inode,
// modification time and size. A bad complete part is replaced on transfer.
func (a *App) partOffset(ctx context.Context, part, sum string, size int64) (int64, error) {
	st, e := os.Stat(part)
	if os.IsNotExist(e) {
		return 0, nil
	}
	if e != nil {
		return 0, e
	}
	if st.Size() > size {
		return 0, nil
	}
	if st.Size() < size {
		return st.Size(), nil
	}
	if !a.verifiedPart(part, st) {
		got, e := lanDigest(ctx, part)
		if e != nil {
			return 0, e
		}
		if got != sum {
			return 0, nil
		}
		a.lan.verified.Store(part, st)
	}
	return size, nil
}

const lanFreeHeader = "X-Box-Free-Bytes"
const lanPartsHeader = "X-Box-Has-Parts"

func (a *App) partHead(w http.ResponseWriter, r *http.Request, part, sum string) {
	off := fileLen(part)
	if raw := r.URL.Query().Get("size"); raw != "" {
		size, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || size < 0 || size > maxWebDavFileBytes {
			w.WriteHeader(400)
			return
		}
		ctx, done := a.lanContext(r.Context())
		defer done()
		unlock, err := a.lockPart(part)
		if err != nil {
			lanHTTPError(w, err)
			return
		}
		defer unlock()
		off, err = a.partOffset(ctx, part, sum, size)
		if err != nil {
			lanHTTPError(w, err)
			return
		}
		if r.URL.Query().Get("space") == "1" {
			// Probe small-file offsets only on a receiver with existing parts.
			if dir, err := os.Open(filepath.Dir(part)); err == nil {
				names, _ := dir.Readdirnames(1)
				dir.Close()
				if len(names) > 0 {
					w.Header().Set(lanPartsHeader, "1")
				}
			}
			if free, total, e := platformDiskUsage(a.root); e == nil && total > 0 {
				w.Header().Set(lanFreeHeader, strconv.FormatUint(free, 10))
			}
		}
	}
	w.Header().Set("X-Box-Offset", strconv.FormatInt(off, 10))
	w.WriteHeader(http.StatusOK)
}

type lanBody struct {
	item WebDavManifestItem
	// An empty source means a pull. Merged JSON may already have a local stage.
	source string
	offset int64
}

// Check the incremental bytes, not the sum of full lengths. The original
// files stay in place until commit. Keep the same reserve as checkSpace.
func lanSpaceError(where string, need int64, free uint64) error {
	if need > 0 && uint64(need)+(1<<20) > free {
		return fmt.Errorf("%s%w，需新增 %d 字节，剩余 %d 字节（预留 1 MiB）", where, errLANSpace, need, free)
	}
	return nil
}

func (p lanPeer) preflight(bodies []lanBody) (int64, error) {
	var incoming, outgoing int64
	var remoteFree uint64
	var remoteKnown, probed, hasParts bool
	for i := range bodies {
		if e := p.ctx.Err(); e != nil {
			return 0, e
		}
		b := &bodies[i]
		b.offset = 0
		it := b.item
		if it.Size == 0 {
			continue
		}
		if b.source == "" {
			part := p.a.partFile(it.RelPath, it.SHA256)
			release, e := p.a.lockPart(part)
			if e != nil {
				return 0, &lanPathError{it.RelPath, e}
			}
			off, e := p.a.partOffset(p.ctx, part, it.SHA256, it.Size)
			release()
			if e != nil {
				return 0, &lanPathError{it.RelPath, e}
			}
			b.offset = off
			incoming += it.Size - off
			continue
		}
		// One capacity probe piggybacks on the existing resumable HEAD. Older
		// peers omit the header and retain their per-file space checks.
		if !probed || hasParts || it.Size >= 1<<20 {
			api := fileAPI(it) + "&size=" + strconv.FormatInt(it.Size, 10)
			if !probed {
				api += "&space=1"
			}
			resp, e := p.request("HEAD", api, nil, -1, 0)
			if e != nil {
				return 0, &lanPathError{it.RelPath, e}
			}
			resp.Body.Close()
			if !probed {
				remoteFree, e = strconv.ParseUint(resp.Header.Get(lanFreeHeader), 10, 64)
				remoteKnown = e == nil
				hasParts = resp.Header.Get(lanPartsHeader) == "1"
				probed = true
			}
			if off, e := strconv.ParseInt(resp.Header.Get("X-Box-Offset"), 10, 64); e == nil && off > 0 && off <= it.Size {
				b.offset = off
			}
		}
		outgoing += it.Size - b.offset
	}

	if incoming > 0 {
		if free, total, e := platformDiskUsage(p.a.root); e == nil && total > 0 {
			if e = lanSpaceError("本机", incoming, free); e != nil {
				return 0, e
			}
		}
	}
	if remoteKnown {
		if e := lanSpaceError("对端", outgoing, remoteFree); e != nil {
			return 0, e
		}
	}

	return incoming + outgoing, nil
}

// Native originals live under LegadoPlus/{Books,Fonts,Dictionaries}/ (or legacy
// leftover V1 stores so upgrades never flood LAN sync with full book/asset copies).
func lanHashedAsset(prefix, key string, exts ...string) bool {
	rest, ok := strings.CutPrefix(key, prefix)
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return false
	}
	stem, ext, ok := strings.Cut(rest, ".")
	if !ok || !validSum(stem) {
		return false
	}
	ext = strings.ToLower(ext)
	for _, want := range exts {
		if ext == want {
			return true
		}
	}
	return false
}

func lanOriginal(key string) bool {
	if strings.HasPrefix(key, davV2BooksDir) {
		name := strings.ToLower(key)
		for _, ext := range supportedLocalBookExts {
			if strings.HasSuffix(name, ext) {
				return true
			}
		}
		return false
	}
	if lanHashedAsset(davV2FontsDir, key, "ttf", "otf", "ttc") || lanHashedAsset(davV2DictsDir, key, "kld") {
		return true
	}
	// Guard legacy V1 leftover originals from being pushed in full across LAN.
	if strings.HasPrefix(key, editsDir+"files_v1/") {
		return true
	}
	_, suffix, ok := strings.Cut(key, "/")
	if !ok || !strings.HasPrefix(suffix, "books/") {
		return false
	}
	name := strings.ToLower(suffix)
	for _, ext := range supportedLocalBookExts {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}
