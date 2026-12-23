package main

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

type rawBookChapterMeta struct {
	Title      string `json:"title"`
	Path       string `json:"path"`
	Start      *int64 `json:"start"`
	End        *int64 `json:"end"`
	Length     int64  `json:"length"`
	Size       int64  `json:"size"`
	ByteLength int64  `json:"byteLength"`
	CharCount  int64  `json:"charCount"`
}

type epubProgressCacheEntry struct {
	sig            fileSig
	entrySizes     map[string]int64
	plainTextBytes map[string]int64
}

var (
	epubProgressCacheMu sync.Mutex
	epubProgressCache   = make(map[string]epubProgressCacheEntry)
)

func normalizeZipMemberPath(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "\\", "/")
	s = path.Clean("/" + s)
	s = strings.TrimPrefix(s, "/")
	if s == "." {
		return ""
	}
	return s
}

func findLocalEpubFile(bDir string) string {
	for _, name := range []string{"book.epub", "original.epub"} {
		p := filepath.Join(bDir, name)
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func findLocalTxtFile(bDir string) string {
	for _, name := range []string{"body.txt", "original.txt", "book.txt"} {
		p := filepath.Join(bDir, name)
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func stripXhtmlToPlainBytes(raw []byte) int64 {
	if len(raw) == 0 {
		return 1
	}
	// Strip <script>...</script> and <style>...</style> blocks, then strip HTML tags.
	lower := bytes.ToLower(raw)
	var out bytes.Buffer
	out.Grow(len(raw) / 2)
	i := 0
	inSpace := true
	for i < len(raw) {
		if raw[i] == '<' {
			if bytes.HasPrefix(lower[i:], []byte("<script")) {
				if end := bytes.Index(lower[i:], []byte("</script>")); end >= 0 {
					i += end + len("</script>")
					continue
				}
			}
			if bytes.HasPrefix(lower[i:], []byte("<style")) {
				if end := bytes.Index(lower[i:], []byte("</style>")); end >= 0 {
					i += end + len("</style>")
					continue
				}
			}
			if end := bytes.IndexByte(raw[i:], '>'); end >= 0 {
				i += end + 1
				if !inSpace {
					out.WriteByte(' ')
					inSpace = true
				}
				continue
			}
		}
		b := raw[i]
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' {
			if !inSpace {
				out.WriteByte(' ')
				inSpace = true
			}
		} else {
			out.WriteByte(b)
			inSpace = false
		}
		i++
	}
	n := int64(len(bytes.TrimSpace(out.Bytes())))
	if n < 1 {
		return 1
	}
	return n
}

func getEpubIndexCached(epubPath string) (map[string]int64, fileSig, bool) {
	sig := fileStatSig(epubPath)
	if !sig.exists || sig.size <= 0 {
		return nil, sig, false
	}

	epubProgressCacheMu.Lock()
	if ent, ok := epubProgressCache[epubPath]; ok && ent.sig == sig && len(ent.entrySizes) > 0 {
		sizes := ent.entrySizes
		epubProgressCacheMu.Unlock()
		return sizes, sig, true
	}
	epubProgressCacheMu.Unlock()

	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, sig, false
	}
	defer zr.Close()

	sizes := make(map[string]int64, len(zr.File))
	for _, f := range zr.File {
		norm := normalizeZipMemberPath(f.Name)
		if norm == "" {
			continue
		}
		sz := int64(f.UncompressedSize64)
		if sz <= 0 && f.UncompressedSize > 0 {
			sz = int64(f.UncompressedSize)
		}
		if sz > 0 {
			sizes[norm] = sz
		}
	}
	if len(sizes) == 0 {
		return nil, sig, false
	}

	epubProgressCacheMu.Lock()
	epubProgressCache[epubPath] = epubProgressCacheEntry{
		sig:            sig,
		entrySizes:     sizes,
		plainTextBytes: make(map[string]int64),
	}
	epubProgressCacheMu.Unlock()
	return sizes, sig, true
}

func getEpubChapterPlainBytes(epubPath string, sig fileSig, normPath string) (int64, bool) {
	if normPath == "" {
		return 0, false
	}
	epubProgressCacheMu.Lock()
	if ent, ok := epubProgressCache[epubPath]; ok && ent.sig == sig {
		if v, hit := ent.plainTextBytes[normPath]; hit && v > 0 {
			epubProgressCacheMu.Unlock()
			return v, true
		}
	}
	epubProgressCacheMu.Unlock()

	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return 0, false
	}
	defer zr.Close()

	for _, f := range zr.File {
		if normalizeZipMemberPath(f.Name) != normPath {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return 0, false
		}
		raw, err := io.ReadAll(io.LimitReader(rc, 8<<20))
		_ = rc.Close()
		if err != nil {
			return 0, false
		}
		plainLen := stripXhtmlToPlainBytes(raw)
		epubProgressCacheMu.Lock()
		if ent, ok := epubProgressCache[epubPath]; ok && ent.sig == sig {
			if ent.plainTextBytes == nil {
				ent.plainTextBytes = make(map[string]int64)
			}
			ent.plainTextBytes[normPath] = plainLen
			epubProgressCache[epubPath] = ent
		}
		epubProgressCacheMu.Unlock()
		return plainLen, true
	}
	return 0, false
}

func clampWeightedPct(readWeight, totalWeight float64, curIdx int, offset int64) int {
	if totalWeight <= 0 {
		return 0
	}
	pct := int(math.Round((readWeight * 100.0) / totalWeight))
	if pct >= 100 {
		return 99
	}
	if pct < 0 {
		return 0
	}
	if pct == 0 && (curIdx > 0 || offset > 0) {
		return 1
	}
	return pct
}

// Use reading_bytes only when it covers all flowing chapters. Fixed inserts
// contribute no text, so moving past one must not advance by a whole chapter.
func (m fixedBookMeta) chapterProgress(idx int, offset int64) int {
	fallback := (idx + 1) * 100 / m.total
	var total, before, current int64
	for i, ch := range m.chapters {
		if len(m.fixedPages) == m.total && m.fixedPages[i] != nil {
			continue
		}
		if ch.ReadingBytes <= 0 || ch.ReadingBytes > math.MaxInt64-total {
			return fallback
		}
		total += ch.ReadingBytes
		if i < idx {
			before += ch.ReadingBytes
		} else if i == idx {
			current = ch.ReadingBytes
		}
	}
	if total == 0 {
		return fallback
	}
	offset = min(max(offset, 0), current)
	return clampWeightedPct(float64(before+offset), float64(total), idx, offset)
}

func resolveEpubChapterWeight(entrySizes map[string]int64, rawPath string) (string, int64) {
	norm := normalizeZipMemberPath(rawPath)
	if norm == "" {
		return "", 0
	}
	if sz, ok := entrySizes[norm]; ok && sz > 0 {
		return norm, sz
	}
	// Fallback: match by suffix in case OPF root prefix differs from epub.json path.
	suffix := "/" + norm
	for k, sz := range entrySizes {
		if strings.HasSuffix(k, suffix) && sz > 0 {
			return k, sz
		}
	}
	return norm, 0
}

func computeEpubWeightedProgress(bDir string, chapters []rawBookChapterMeta, curIdx int, offset int64) (int, bool) {
	if curIdx < 0 || curIdx >= len(chapters) || len(chapters) == 0 {
		return 0, false
	}
	epubPath := findLocalEpubFile(bDir)
	if epubPath == "" {
		return 0, false
	}
	entrySizes, sig, ok := getEpubIndexCached(epubPath)
	if !ok {
		return 0, false
	}

	weights := make([]int64, len(chapters))
	normPaths := make([]string, len(chapters))
	matched := 0
	var totalWeight int64
	for i, ch := range chapters {
		np, w := resolveEpubChapterWeight(entrySizes, ch.Path)
		normPaths[i] = np
		if w > 0 {
			weights[i] = w
			totalWeight += w
			matched++
		}
	}
	if matched == 0 || matched*2 < len(chapters) || totalWeight <= 0 {
		return 0, false
	}

	var readBefore int64
	for i := 0; i < curIdx; i++ {
		readBefore += weights[i]
	}

	inChapterRatio := 0.0
	if offset > 0 && weights[curIdx] > 0 {
		curPlainLen, okPlain := getEpubChapterPlainBytes(epubPath, sig, normPaths[curIdx])
		if !okPlain || curPlainLen <= 0 {
			curPlainLen = weights[curIdx]
		}
		inChapterRatio = float64(offset) / float64(curPlainLen)
		if inChapterRatio < 0 {
			inChapterRatio = 0
		} else if inChapterRatio > 1 {
			inChapterRatio = 1
		}
	}

	readWeight := float64(readBefore) + float64(weights[curIdx])*inChapterRatio
	return clampWeightedPct(readWeight, float64(totalWeight), curIdx, offset), true
}

func computeIndexWeightedProgress(bDir string, chapters []rawBookChapterMeta, curIdx int, offset int64) (int, bool) {
	if curIdx < 0 || curIdx >= len(chapters) || len(chapters) == 0 {
		return 0, false
	}
	hasPaths := false
	for _, ch := range chapters {
		if strings.TrimSpace(ch.Path) != "" {
			hasPaths = true
			break
		}
	}
	if hasPaths && findLocalEpubFile(bDir) != "" {
		if pct, ok := computeEpubWeightedProgress(bDir, chapters, curIdx, offset); ok {
			return pct, true
		}
	}

	var txtSize int64
	if txtPath := findLocalTxtFile(bDir); txtPath != "" {
		if st, err := os.Stat(txtPath); err == nil && st.Size() > 0 {
			txtSize = st.Size()
		}
	}

	weights := make([]int64, len(chapters))
	validCount := 0
	var totalWeight int64
	for i, ch := range chapters {
		var w int64
		switch {
		case ch.Length > 0:
			w = ch.Length
		case ch.ByteLength > 0:
			w = ch.ByteLength
		case ch.Size > 0:
			w = ch.Size
		case ch.CharCount > 0:
			w = ch.CharCount
		case ch.Start != nil && ch.End != nil && *ch.End > *ch.Start:
			w = *ch.End - *ch.Start
		case ch.Start != nil:
			if i+1 < len(chapters) && chapters[i+1].Start != nil && *chapters[i+1].Start > *ch.Start {
				w = *chapters[i+1].Start - *ch.Start
			} else if i == len(chapters)-1 && txtSize > *ch.Start {
				w = txtSize - *ch.Start
			}
		}
		if w > 0 {
			weights[i] = w
			totalWeight += w
			validCount++
		}
	}
	if validCount == 0 || validCount*2 < len(chapters) || weights[curIdx] <= 0 || totalWeight <= 0 {
		return 0, false
	}

	var readBefore int64
	for i := 0; i < curIdx; i++ {
		readBefore += weights[i]
	}
	curOff := offset
	if curOff < 0 {
		curOff = 0
	} else if curOff > weights[curIdx] {
		curOff = weights[curIdx]
	}
	readWeight := float64(readBefore + curOff)
	return clampWeightedPct(readWeight, float64(totalWeight), curIdx, offset), true
}

// Use only the already decoded metadata. In particular, an unread EPUB must
// never open a ZIP directory or populate the progress cache for its spine.
func estimateChapterWords(chapters []rawBookChapterMeta, txtSize int64, epub bool) int64 {
	bytesPerChar := int64(3)
	if epub {
		bytesPerChar = 5 // allow for XHTML markup
	}
	var total int64
	for i, ch := range chapters {
		count := ch.CharCount
		if count <= 0 {
			n := ch.Length
			if n <= 0 {
				n = ch.ByteLength
			}
			if n <= 0 {
				n = ch.Size
			}
			if n <= 0 && txtSize > 0 && ch.Start != nil && *ch.Start >= 0 {
				end := txtSize
				if ch.End != nil {
					end = *ch.End
				} else if i+1 < len(chapters) && chapters[i+1].Start != nil {
					end = *chapters[i+1].Start
				} else if i+1 < len(chapters) {
					end = 0
				}
				if end <= txtSize && end > *ch.Start {
					n = end - *ch.Start
				}
			}
			if n <= 0 {
				// Do not present a partial sum as the entire book.
				return txtSize / 3
			}
			count = max(int64(1), n/bytesPerChar)
		}
		if count > math.MaxInt64-total {
			return 0
		}
		total += count
	}
	return total
}
