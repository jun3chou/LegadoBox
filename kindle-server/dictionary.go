package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"container/heap"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxLegadoDictFileSize      = 32 << 20 // 32 MiB limit enforced by kl_dictionary_lookup
	maxLegadoDictHeadwordBytes = 80       // 80-byte limit in kl_dictionary_lookup
	maxLegadoDictDefBytes      = 4095     // 4095-byte definition buffer in lookup()
	maxDictUploadBytes         = 128 << 20
	maxOnlineDictDownloadBytes = 64 << 20
	maxStarDictIdxBytes        = 32 << 20
	maxStarDictDictBytes       = 128 << 20

	dictExternalSortChunkEntries = 25000
	dictExternalSortChunkBytes   = 4 << 20

	dictWordJSONDefCap  = 750
	dictIdiomJSONDefCap = 650
	dictCiJSONDefCap    = 450
)

var (
	dictMu sync.Mutex

	dictCountCacheMu sync.Mutex
	dictCountCache   = make(map[string]dictFileCountCache)

	dictPresets = []DictPreset{
		{
			ID:     "xinhua-word",
			Name:   "中华新华 · 单字",
			Desc:   "约 1.6 万汉字 · 拼音、部首与释义",
			URL:    "https://raw.githubusercontent.com/pwxcoo/chinese-xinhua/master/data/word.json",
			Format: "json",
		},
		{
			ID:     "xinhua-idiom",
			Name:   "中华新华 · 成语",
			Desc:   "约 3.1 万成语 · 拼音、释义与出处",
			URL:    "https://raw.githubusercontent.com/pwxcoo/chinese-xinhua/master/data/idiom.json",
			Format: "json",
		},
		{
			ID:     "xinhua-ci",
			Name:   "中华新华 · 词语",
			Desc:   "约 26 万常用中文词语释义",
			URL:    "https://raw.githubusercontent.com/pwxcoo/chinese-xinhua/master/data/ci.json",
			Format: "json",
		},
	}

	dictMirrorPrefixes = []string{
		"https://cdn.gh-proxy.org/",
		"https://gh-proxy.org/",
		"https://hk.gh-proxy.org/",
		"https://gh-proxy.com/",
		"https://edgeone.gh-proxy.org/",
	}

	dictBlockTagRe = regexp.MustCompile(`(?i)</?(br|p|div|li|tr|h[1-6]|dd|dt)\b[^>]*>`)
	dictAnyTagRe   = regexp.MustCompile(`<[^>]+>`)
)

type dictFileCountCache struct {
	sig     fileSig
	entries int
}

// DictPack describes a normalized TSV dictionary stored by LegadoBox.
type DictPack struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SourceType string `json:"sourceType"`
	SourceRef  string `json:"sourceRef,omitempty"`
	Entries    int    `json:"entries"`
	Size       int64  `json:"size"`
	CreatedAt  int64  `json:"createdAt"`
}

// DictManifest persists installed dictionary packs and active selection.
type DictManifest struct {
	Packs        []DictPack `json:"packs"`
	ActiveIDs    []string   `json:"activeIds"`
	ActiveLabel  string     `json:"activeLabel"`
	CustomActive bool       `json:"customActive"`
	UpdatedAt    int64      `json:"updatedAt"`
}

// DictPreset describes a built-in downloadable open-source dictionary preset.
type DictPreset struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Desc      string `json:"desc"`
	URL       string `json:"url"`
	Format    string `json:"format"`
	Installed bool   `json:"installed"`
	PackID    string `json:"packId,omitempty"`
	Entries   int    `json:"entries,omitempty"`
	Size      int64  `json:"size,omitempty"`
}

// DictStatus summarizes the active dictionary, packs, and downloadable presets.
type DictStatus struct {
	OK               bool         `json:"ok"`
	Supported        bool         `json:"supported"`
	ActiveExists     bool         `json:"activeExists"`
	ActiveSize       int64        `json:"activeSize"`
	MaxSize          int64        `json:"maxSize"`
	ActiveEntries    int          `json:"activeEntries"`
	ActiveIDs        []string     `json:"activeIds"`
	ActiveLabel      string       `json:"activeLabel"`
	IsCustom         bool         `json:"isCustom"`
	HasBuiltinBackup bool         `json:"hasBuiltinBackup"`
	BuiltinSize      int64        `json:"builtinSize"`
	BuiltinEntries   int          `json:"builtinEntries"`
	LegadoRunning    bool         `json:"legadoRunning"`
	Packs            []DictPack   `json:"packs"`
	Presets          []DictPreset `json:"presets"`
}

// DictLookupSuggestion represents a prefix or adjacent match during web lookup.
type DictLookupSuggestion struct {
	Headword   string `json:"headword"`
	Definition string `json:"definition"`
}

// DictLookupResult returns the result of binary searching the active TSV dictionary.
type DictLookupResult struct {
	OK          bool                   `json:"ok"`
	Available   bool                   `json:"available"`
	Query       string                 `json:"query"`
	Found       bool                   `json:"found"`
	Headword    string                 `json:"headword,omitempty"`
	Definition  string                 `json:"definition,omitempty"`
	Suggestions []DictLookupSuggestion `json:"suggestions,omitempty"`
	Message     string                 `json:"message,omitempty"`
}

func activeDictPath(root string) string {
	return filepath.Join(root, "kindle-legado", "assets", "cedict.tsv")
}

func dictStoreDir(root string) string {
	return filepath.Join(root, "legado-box", "dictionaries")
}

func dictPacksDir(root string) string {
	return filepath.Join(dictStoreDir(root), "packs")
}

func dictPackPath(root, id string) string {
	return filepath.Join(dictPacksDir(root), id+".tsv")
}

func dictBuiltinBackupPath(root string) string {
	return filepath.Join(dictStoreDir(root), "builtin-backup.tsv")
}

func dictManifestPath(root string) string {
	return filepath.Join(dictStoreDir(root), "manifest.json")
}

func dictTempDir(root string) string {
	if strings.TrimSpace(root) == "" {
		return ""
	}
	return filepath.Join(dictStoreDir(root), ".tmp")
}

func readDictManifest(root string) DictManifest {
	var m DictManifest
	data, err := os.ReadFile(dictManifestPath(root))
	if err != nil {
		return m
	}
	_ = json.Unmarshal(data, &m)
	return m
}

func saveDictManifest(root string, m DictManifest) error {
	if err := os.MkdirAll(dictPacksDir(root), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := dictManifestPath(root) + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dictManifestPath(root))
}

func isSafeDictID(id string) bool {
	if id == "" || id == "builtin" || len(id) > 80 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

func generateDictPackID(prefix string) string {
	var rnd [4]byte
	_, _ = rand.Read(rnd[:])
	clean := sanitizeName(prefix)
	if len(clean) > 24 {
		clean = clean[:24]
	}
	return fmt.Sprintf("%s-%d-%s", clean, time.Now().Unix(), hex.EncodeToString(rnd[:]))
}

func countTSVEntriesCached(path string) (int, int64, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, 0, false
	}
	sig := fileSig{
		exists:      true,
		size:        info.Size(),
		modUnixNano: info.ModTime().UnixNano(),
	}
	dictCountCacheMu.Lock()
	if cached, ok := dictCountCache[path]; ok && cached.sig == sig {
		dictCountCacheMu.Unlock()
		return cached.entries, sig.size, true
	}
	dictCountCacheMu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return 0, sig.size, true
	}
	defer f.Close()

	buf := make([]byte, 64*1024)
	lines := 0
	var lastByte byte
	hasData := false
	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			hasData = true
			lastByte = buf[n-1]
			lines += bytes.Count(buf[:n], []byte{'\n'})
		}
		if readErr != nil {
			break
		}
	}
	if hasData && lastByte != '\n' {
		lines++
	}

	dictCountCacheMu.Lock()
	dictCountCache[path] = dictFileCountCache{sig: sig, entries: lines}
	dictCountCacheMu.Unlock()
	return lines, sig.size, true
}

func invalidateDictCountCache(path string) {
	dictCountCacheMu.Lock()
	delete(dictCountCache, path)
	dictCountCacheMu.Unlock()
}

func dictSupported(root string) bool {
	if isLegadoAtLeast(root, 0, 4, 0) {
		return true
	}
	if fileExists(activeDictPath(root)) {
		return true
	}
	return dirExists(filepath.Join(root, "kindle-legado", "assets"))
}

func ensureBuiltinDictBackupLocked(root string) error {
	backupPath := dictBuiltinBackupPath(root)
	if fileExists(backupPath) {
		return nil
	}
	activePath := activeDictPath(root)
	if !fileExists(activePath) {
		return nil
	}
	if err := os.MkdirAll(dictPacksDir(root), 0o755); err != nil {
		return err
	}
	tmp := backupPath + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	if err := copyFile(activePath, tmp, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, backupPath)
}

func defaultBuiltinPackLabel(root string) string {
	noticePath := filepath.Join(root, "kindle-legado", "assets", "cedict-NOTICE.txt")
	if fileExists(noticePath) {
		return "内置 CC-CEDICT"
	}
	return "原版内置词库"
}

// GetDictionaryStatus returns the current dictionary configuration, packs, and presets.
func GetDictionaryStatus(root string) DictStatus {
	dictMu.Lock()
	defer dictMu.Unlock()

	m := readDictManifest(root)
	activePath := activeDictPath(root)
	activeEntries, activeSize, activeExists := countTSVEntriesCached(activePath)

	backupPath := dictBuiltinBackupPath(root)
	hasBackup := fileExists(backupPath)
	builtinEntries, builtinSize, _ := countTSVEntriesCached(backupPath)
	if !hasBackup && activeExists && !m.CustomActive {
		builtinEntries = activeEntries
		builtinSize = activeSize
	}

	// Filter missing pack files defensively.
	validPacks := make([]DictPack, 0, len(m.Packs))
	packMap := make(map[string]DictPack, len(m.Packs))
	for _, p := range m.Packs {
		if !isSafeDictID(p.ID) {
			continue
		}
		if info, err := os.Stat(dictPackPath(root, p.ID)); err == nil && !info.IsDir() {
			p.Size = info.Size()
			validPacks = append(validPacks, p)
			packMap[p.ID] = p
		}
	}

	activeIDs := make([]string, 0, len(m.ActiveIDs))
	if m.CustomActive {
		for _, id := range m.ActiveIDs {
			if id == "builtin" {
				if hasBackup {
					activeIDs = append(activeIDs, id)
				}
			} else if _, ok := packMap[id]; ok {
				activeIDs = append(activeIDs, id)
			}
		}
	}
	if len(activeIDs) == 0 && (activeExists || hasBackup) {
		activeIDs = []string{"builtin"}
	}

	isCustom := m.CustomActive && !(len(activeIDs) == 1 && activeIDs[0] == "builtin")
	activeLabel := strings.TrimSpace(m.ActiveLabel)
	if !isCustom || activeLabel == "" {
		if activeExists || hasBackup {
			activeLabel = defaultBuiltinPackLabel(root)
		} else {
			activeLabel = "未安装词库"
		}
	} else {
		activeLabel = buildActiveDictLabel(root, activeIDs, packMap)
	}

	presets := make([]DictPreset, len(dictPresets))
	for i, pr := range dictPresets {
		presets[i] = pr
		if p, ok := packMap[pr.ID]; ok {
			presets[i].Installed = true
			presets[i].PackID = p.ID
			presets[i].Entries = p.Entries
			presets[i].Size = p.Size
		}
	}

	return DictStatus{
		OK:               true,
		Supported:        dictSupported(root),
		ActiveExists:     activeExists,
		ActiveSize:       activeSize,
		MaxSize:          maxLegadoDictFileSize,
		ActiveEntries:    activeEntries,
		ActiveIDs:        activeIDs,
		ActiveLabel:      activeLabel,
		IsCustom:         isCustom,
		HasBuiltinBackup: hasBackup,
		BuiltinSize:      builtinSize,
		BuiltinEntries:   builtinEntries,
		LegadoRunning:    isLegadoRunningFn(),
		Packs:            validPacks,
		Presets:          presets,
	}
}

func buildActiveDictLabel(root string, activeIDs []string, packMap map[string]DictPack) string {
	names := make([]string, 0, len(activeIDs))
	for _, id := range activeIDs {
		if id == "builtin" {
			names = append(names, defaultBuiltinPackLabel(root))
		} else if p, ok := packMap[id]; ok {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		return defaultBuiltinPackLabel(root)
	}
	return strings.Join(names, " + ")
}

// normalizeHeadword validates and normalizes a headword for kl_dictionary_lookup.
// kl_dictionary_lookup stops headword scanning at any codepoint < 33 (including space/control chars)
// and rejects headwords longer than 80 bytes.
func normalizeHeadword(raw string) (string, bool) {
	w := strings.TrimSpace(raw)
	if w == "" || len(w) > maxLegadoDictHeadwordBytes || !utf8.ValidString(w) {
		return "", false
	}
	for _, r := range w {
		if r < 33 || r == 0x7f || r == '\u00a0' || r == '\u3000' {
			return "", false
		}
	}
	return w, true
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	const ellipsis = "…"
	if maxBytes <= len(ellipsis)+3 {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		return s[:cut]
	}
	limit := maxBytes - len(ellipsis)
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return strings.TrimRight(s[:limit], " ；;/|") + ellipsis
}

func normalizeDefinition(raw string, maxBytes int) string {
	if maxBytes <= 0 || maxBytes > maxLegadoDictDefBytes {
		maxBytes = maxLegadoDictDefBytes
	}
	raw = strings.ReplaceAll(raw, "\x00", "")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	raw = strings.ReplaceAll(raw, "\t", " ")

	lines := strings.Split(raw, "\n")
	var b strings.Builder
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		part := strings.Join(fields, " ")
		if b.Len() > 0 {
			prev := b.String()
			lastR, _ := utf8.DecodeLastRuneInString(prev)
			if strings.ContainsRune("。；;！!？?：:/|", lastR) {
				b.WriteByte(' ')
			} else {
				b.WriteString("；")
			}
		}
		b.WriteString(part)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return ""
	}
	return truncateUTF8Bytes(out, maxBytes)
}

func mergeDefinitionStrings(existing, incoming string) string {
	if existing == "" {
		return incoming
	}
	if incoming == "" || existing == incoming {
		return existing
	}
	for _, seg := range strings.Split(existing, " | ") {
		if seg == incoming {
			return existing
		}
	}
	if len(existing)+3+len(incoming) <= maxLegadoDictDefBytes {
		return existing + " | " + incoming
	}
	return existing
}

type dictEntry struct {
	Word string
	Def  string
}

type tsvSortWriter struct {
	tempDir     string
	chunkFiles  []string
	chunk       []dictEntry
	chunkBytes  int
	seenInvalid int
}

func newTSVSortWriter() (*tsvSortWriter, error) {
	return newTSVSortWriterIn("")
}

func newTSVSortWriterIn(tempBase string) (*tsvSortWriter, error) {
	if tempBase != "" {
		if err := os.MkdirAll(tempBase, 0o755); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp(tempBase, "kl-dict-sort-*")
	if err != nil {
		return nil, err
	}
	return &tsvSortWriter{tempDir: dir}, nil
}

func (w *tsvSortWriter) Close() {
	if w.tempDir != "" {
		_ = os.RemoveAll(w.tempDir)
	}
}

func (w *tsvSortWriter) Add(rawWord, rawDef string, defCap int) error {
	word, ok := normalizeHeadword(rawWord)
	if !ok {
		w.seenInvalid++
		return nil
	}
	def := normalizeDefinition(rawDef, defCap)
	if def == "" {
		w.seenInvalid++
		return nil
	}
	w.chunk = append(w.chunk, dictEntry{Word: word, Def: def})
	w.chunkBytes += len(word) + len(def) + 32
	if len(w.chunk) >= dictExternalSortChunkEntries || w.chunkBytes >= dictExternalSortChunkBytes {
		return w.flushChunk()
	}
	return nil
}

func sortAndDedupEntries(entries []dictEntry) []dictEntry {
	if len(entries) <= 1 {
		return entries
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Word < entries[j].Word
	})
	out := entries[:0]
	for _, e := range entries {
		if len(out) > 0 && out[len(out)-1].Word == e.Word {
			out[len(out)-1].Def = mergeDefinitionStrings(out[len(out)-1].Def, e.Def)
		} else {
			out = append(out, e)
		}
	}
	return out
}

func (w *tsvSortWriter) flushChunk() error {
	if len(w.chunk) == 0 {
		return nil
	}
	dedup := sortAndDedupEntries(w.chunk)
	chunkPath := filepath.Join(w.tempDir, fmt.Sprintf("chunk-%04d.tsv", len(w.chunkFiles)))
	f, err := os.OpenFile(chunkPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 64*1024)
	for _, e := range dedup {
		if _, err := bw.WriteString(e.Word); err != nil {
			f.Close()
			return err
		}
		if err := bw.WriteByte('\t'); err != nil {
			f.Close()
			return err
		}
		if _, err := bw.WriteString(e.Def); err != nil {
			f.Close()
			return err
		}
		if err := bw.WriteByte('\n'); err != nil {
			f.Close()
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	w.chunkFiles = append(w.chunkFiles, chunkPath)
	w.chunk = nil
	w.chunkBytes = 0
	return nil
}

func (w *tsvSortWriter) Finish(outPath string, maxFileBytes int64) (int, int64, error) {
	if len(w.chunkFiles) == 0 {
		dedup := sortAndDedupEntries(w.chunk)
		if len(dedup) == 0 {
			return 0, 0, errors.New("未解析到有效词条，请确认文件为 UTF-8 编码且包含词头与释义")
		}
		tmp := outPath + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return 0, 0, err
		}
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return 0, 0, err
		}
		bw := bufio.NewWriterSize(f, 64*1024)
		var written int64
		for _, e := range dedup {
			lineLen := int64(len(e.Word) + 1 + len(e.Def) + 1)
			if maxFileBytes > 0 && written+lineLen > maxFileBytes {
				f.Close()
				_ = os.Remove(tmp)
				return 0, 0, fmt.Errorf("词库体积超过 32 MiB 上限（当前已超过 %s）", fmtDictBytes(written+lineLen))
			}
			_, _ = bw.WriteString(e.Word)
			_ = bw.WriteByte('\t')
			_, _ = bw.WriteString(e.Def)
			_ = bw.WriteByte('\n')
			written += lineLen
		}
		if err := bw.Flush(); err != nil {
			f.Close()
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		if err := os.Rename(tmp, outPath); err != nil {
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		w.chunk = nil
		return len(dedup), written, nil
	}

	if err := w.flushChunk(); err != nil {
		return 0, 0, err
	}
	return mergeSortedTSVFiles(w.chunkFiles, outPath, maxFileBytes)
}

type tsvMergeCursor struct {
	word   string
	def    string
	srcIdx int
	reader *bufio.Reader
	file   *os.File
	eof    bool
}

func (c *tsvMergeCursor) next() error {
	for {
		line, err := c.reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimRight(line, "\r\n")
			if line != "" && !strings.HasPrefix(line, "#") {
				if tab := strings.IndexByte(line, '\t'); tab > 0 {
					c.word = line[:tab]
					c.def = line[tab+1:]
					return nil
				}
			}
		}
		if err != nil {
			c.eof = true
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

type tsvMergeHeap []*tsvMergeCursor

func (h tsvMergeHeap) Len() int { return len(h) }
func (h tsvMergeHeap) Less(i, j int) bool {
	if h[i].word != h[j].word {
		return h[i].word < h[j].word
	}
	return h[i].srcIdx < h[j].srcIdx
}
func (h tsvMergeHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *tsvMergeHeap) Push(x any)        { *h = append(*h, x.(*tsvMergeCursor)) }
func (h *tsvMergeHeap) Pop() any          { old := *h; x := old[len(old)-1]; *h = old[:len(old)-1]; return x }

func mergeSortedTSVFiles(srcPaths []string, dstPath string, maxFileBytes int64) (int, int64, error) {
	cursors := make([]*tsvMergeCursor, 0, len(srcPaths))
	closeAll := func() {
		for _, c := range cursors {
			if c.file != nil {
				_ = c.file.Close()
			}
		}
	}
	defer closeAll()

	pq := make(tsvMergeHeap, 0, len(srcPaths))
	for i, p := range srcPaths {
		f, err := os.Open(p)
		if err != nil {
			return 0, 0, err
		}
		cur := &tsvMergeCursor{
			srcIdx: i,
			reader: bufio.NewReaderSize(f, 64*1024),
			file:   f,
		}
		cursors = append(cursors, cur)
		if err := cur.next(); err != nil {
			return 0, 0, err
		}
		if !cur.eof {
			pq = append(pq, cur)
		}
	}
	if len(pq) == 0 {
		return 0, 0, errors.New("词库内容为空")
	}
	heap.Init(&pq)

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return 0, 0, err
	}
	tmp := dstPath + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, 0, err
	}
	bw := bufio.NewWriterSize(out, 64*1024)

	entries := 0
	var written int64
	for pq.Len() > 0 {
		first := heap.Pop(&pq).(*tsvMergeCursor)
		word := first.word
		mergedDef := first.def
		if err := first.next(); err != nil {
			out.Close()
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		if !first.eof {
			heap.Push(&pq, first)
		}

		for pq.Len() > 0 && pq[0].word == word {
			dup := heap.Pop(&pq).(*tsvMergeCursor)
			mergedDef = mergeDefinitionStrings(mergedDef, dup.def)
			if err := dup.next(); err != nil {
				out.Close()
				_ = os.Remove(tmp)
				return 0, 0, err
			}
			if !dup.eof {
				heap.Push(&pq, dup)
			}
		}

		mergedDef = truncateUTF8Bytes(mergedDef, maxLegadoDictDefBytes)
		lineLen := int64(len(word) + 1 + len(mergedDef) + 1)
		if maxFileBytes > 0 && written+lineLen > maxFileBytes {
			out.Close()
			_ = os.Remove(tmp)
			return 0, 0, fmt.Errorf("合并后词库体积超过 32 MiB 上限（已达 %s），请减少勾选的词库数量", fmtDictBytes(written+lineLen))
		}
		if _, err := bw.WriteString(word); err != nil {
			out.Close()
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		if err := bw.WriteByte('\t'); err != nil {
			out.Close()
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		if _, err := bw.WriteString(mergedDef); err != nil {
			out.Close()
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		if err := bw.WriteByte('\n'); err != nil {
			out.Close()
			_ = os.Remove(tmp)
			return 0, 0, err
		}
		written += lineLen
		entries++
	}

	if err := bw.Flush(); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return 0, 0, err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return 0, 0, err
	}
	if err := os.Rename(tmp, dstPath); err != nil {
		_ = os.Remove(tmp)
		return 0, 0, err
	}
	return entries, written, nil
}

func fmtDictBytes(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

type flexString string

func (fs *flexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*fs = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*fs = flexString(s)
		return nil
	}
	*fs = flexString(string(trimmed))
	return nil
}

type dictJSONItem struct {
	Word        flexString `json:"word"`
	OldWord     flexString `json:"oldword"`
	Ci          flexString `json:"ci"`
	Term        flexString `json:"term"`
	Headword    flexString `json:"headword"`
	Key         flexString `json:"key"`
	Title       flexString `json:"title"`
	Pinyin      flexString `json:"pinyin"`
	Radicals    flexString `json:"radicals"`
	Strokes     flexString `json:"strokes"`
	Explanation flexString `json:"explanation"`
	Definition  flexString `json:"definition"`
	Meaning     flexString `json:"meaning"`
	Explains    []string   `json:"explains"`
	Content     flexString `json:"content"`
	Text        flexString `json:"text"`
	Value       flexString `json:"value"`
	Derivation  flexString `json:"derivation"`
	Example     flexString `json:"example"`
}

func firstNonEmptyDictStr(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func formatDictJSONItem(it dictJSONItem) (string, string, int, bool) {
	head := firstNonEmptyDictStr(string(it.Word), string(it.Ci), string(it.Term), string(it.Headword), string(it.Key), string(it.Title))
	if head == "" {
		return "", "", 0, false
	}
	body := firstNonEmptyDictStr(
		string(it.Explanation),
		string(it.Definition),
		string(it.Meaning),
		strings.Join(it.Explains, "；"),
		string(it.Content),
		string(it.Text),
		string(it.Value),
	)
	pinyin := strings.TrimSpace(string(it.Pinyin))
	radicals := strings.TrimSpace(string(it.Radicals))
	strokes := strings.TrimSpace(string(it.Strokes))
	oldword := strings.TrimSpace(string(it.OldWord))
	derivation := strings.TrimSpace(string(it.Derivation))
	example := strings.TrimSpace(string(it.Example))

	var parts []string
	if pinyin != "" {
		parts = append(parts, "["+pinyin+"]")
	}

	capBytes := maxLegadoDictDefBytes
	switch {
	case radicals != "" || strokes != "":
		capBytes = dictWordJSONDefCap
		var meta []string
		if radicals != "" {
			meta = append(meta, "部首:"+radicals)
		}
		if strokes != "" {
			meta = append(meta, strokes+"画")
		}
		if oldword != "" && oldword != head {
			meta = append(meta, "繁:"+oldword)
		}
		if len(meta) > 0 {
			parts = append(parts, "("+strings.Join(meta, "·")+")")
		}
		if body != "" {
			parts = append(parts, body)
		}
	case derivation != "" || example != "":
		capBytes = dictIdiomJSONDefCap
		if body != "" {
			parts = append(parts, body)
		}
		if derivation != "" {
			parts = append(parts, "出处："+derivation)
		}
		if example != "" {
			parts = append(parts, "例："+example)
		}
	case string(it.Ci) != "" && string(it.Word) == "":
		capBytes = dictCiJSONDefCap
		if body != "" {
			parts = append(parts, body)
		}
	default:
		if body != "" {
			parts = append(parts, body)
		}
	}

	def := strings.Join(parts, " ")
	if strings.TrimSpace(def) == "" {
		return "", "", 0, false
	}
	return head, def, capBytes, true
}

func sniffDictFormat(srcPath, origName string) string {
	ext := strings.ToLower(filepath.Ext(origName))
	if ext == ".gz" {
		base := strings.TrimSuffix(origName, filepath.Ext(origName))
		if subExt := strings.ToLower(filepath.Ext(base)); subExt != "" {
			ext = subExt
		}
	}
	switch ext {
	case ".zip":
		return "zip"
	case ".json":
		return "json"
	case ".tsv", ".txt":
		return "tsv"
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return "tsv"
	}
	defer f.Close()

	var buf [64]byte
	n, _ := f.Read(buf[:])
	head := buf[:n]
	if len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04 {
		return "zip"
	}
	if len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b {
		if zr, gerr := gzip.NewReader(io.MultiReader(bytes.NewReader(head), f)); gerr == nil {
			defer zr.Close()
			var gbuf [64]byte
			gn, _ := zr.Read(gbuf[:])
			head = gbuf[:gn]
		}
	}
	trimmed := bytes.TrimPrefix(head, []byte{0xEF, 0xBB, 0xBF})
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{') {
		return "json"
	}
	return "tsv"
}

func openMaybeGzipReader(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var magic [2]byte
	n, err := io.ReadFull(f, magic[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		f.Close()
		return nil, err
	}
	if _, serr := f.Seek(0, io.SeekStart); serr != nil {
		f.Close()
		return nil, serr
	}
	if n == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, gerr := gzip.NewReader(f)
		if gerr != nil {
			f.Close()
			return nil, gerr
		}
		return &multiReadCloser{Reader: gz, closers: []io.Closer{gz, f}}, nil
	}
	return f, nil
}

type multiReadCloser struct {
	io.Reader
	closers []io.Closer
}

func (m *multiReadCloser) Close() error {
	var firstErr error
	for _, c := range m.closers {
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func parseTSVDictionary(r io.Reader, sw *tsvSortWriter) error {
	br := bufio.NewReaderSize(r, 64*1024)
	first := true
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			if first {
				line = strings.TrimPrefix(line, "\xEF\xBB\xBF")
				first = false
			}
			line = strings.TrimRight(line, "\r\n")
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				if tab := strings.IndexByte(line, '\t'); tab > 0 {
					if addErr := sw.Add(line[:tab], line[tab+1:], maxLegadoDictDefBytes); addErr != nil {
						return addErr
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func parseJSONDictionary(r io.Reader, sw *tsvSortWriter) error {
	br := bufio.NewReaderSize(r, 64*1024)
	// Strip UTF-8 BOM if present.
	if bom, err := br.Peek(3); err == nil && len(bom) == 3 && bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF {
		_, _ = br.Discard(3)
	}
	dec := json.NewDecoder(br)
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("JSON 词典格式错误: %w", err)
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return errors.New("JSON 词典根节点须为数组 [...] 或对象 {...}")
	}

	switch delim {
	case '[':
		for dec.More() {
			var it dictJSONItem
			if err := dec.Decode(&it); err != nil {
				return fmt.Errorf("解析 JSON 词条失败: %w", err)
			}
			if word, def, capBytes, valid := formatDictJSONItem(it); valid {
				if err := sw.Add(word, def, capBytes); err != nil {
					return err
				}
			}
		}
		_, _ = dec.Token()
	case '{':
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return fmt.Errorf("解析 JSON 词条键失败: %w", err)
			}
			keyStr, ok := keyTok.(string)
			if !ok {
				return errors.New("JSON 词典键必须为字符串")
			}
			var rawVal json.RawMessage
			if err := dec.Decode(&rawVal); err != nil {
				return fmt.Errorf("解析 JSON 词条值失败: %w", err)
			}
			def := extractDefFromJSONValue(rawVal)
			if def != "" {
				if err := sw.Add(keyStr, def, maxLegadoDictDefBytes); err != nil {
					return err
				}
			}
		}
		_, _ = dec.Token()
	default:
		return errors.New("JSON 词典格式不受支持")
	}
	return nil
}

func extractDefFromJSONValue(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	switch trimmed[0] {
	case '"':
		var s string
		if json.Unmarshal(trimmed, &s) == nil {
			return s
		}
	case '[':
		var list []string
		if json.Unmarshal(trimmed, &list) == nil {
			return strings.Join(list, "；")
		}
	case '{':
		var it dictJSONItem
		if json.Unmarshal(trimmed, &it) == nil {
			it.Word = ""
			_, def, _, ok := formatDictJSONItem(it)
			if ok {
				return def
			}
			return firstNonEmptyDictStr(string(it.Explanation), string(it.Definition), string(it.Meaning), strings.Join(it.Explains, "；"), string(it.Content), string(it.Text), string(it.Value))
		}
	}
	return ""
}

type starDictMeta struct {
	BookName         string
	WordCount        int
	IdxOffsetBits    int
	SameTypeSequence string
}

func parseStarDictIfo(data []byte) starDictMeta {
	meta := starDictMeta{IdxOffsetBits: 32}
	for _, rawLine := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		switch k {
		case "bookname":
			meta.BookName = v
		case "wordcount":
			if n, err := strconv.Atoi(v); err == nil {
				meta.WordCount = n
			}
		case "idxoffsetbits":
			if n, err := strconv.Atoi(v); err == nil && (n == 32 || n == 64) {
				meta.IdxOffsetBits = n
			}
		case "sametypesequence":
			meta.SameTypeSequence = v
		}
	}
	return meta
}

func cleanStarDictEntryBytes(raw []byte, sameType string) string {
	var parts []string
	pos := 0
	n := len(raw)

	appendText := func(typeByte byte, payload []byte) {
		txt := string(payload)
		if !utf8.ValidString(txt) {
			return
		}
		switch typeByte {
		case 'h', 'x', 'k':
			txt = dictBlockTagRe.ReplaceAllString(txt, "\n")
			txt = dictAnyTagRe.ReplaceAllString(txt, "")
			txt = html.UnescapeString(txt)
		case 'W', 'P', 'X', 'r':
			return
		}
		txt = strings.TrimSpace(txt)
		if txt != "" {
			parts = append(parts, txt)
		}
	}

	if sameType != "" {
		for ti := 0; ti < len(sameType) && pos < n; ti++ {
			tb := sameType[ti]
			isLast := ti == len(sameType)-1
			if tb >= 'A' && tb <= 'Z' {
				if isLast {
					appendText(tb, raw[pos:])
					pos = n
				} else if pos+4 <= n {
					sz := int(binary.BigEndian.Uint32(raw[pos : pos+4]))
					pos += 4
					if sz < 0 || pos+sz > n {
						break
					}
					appendText(tb, raw[pos:pos+sz])
					pos += sz
				} else {
					break
				}
				continue
			}
			if isLast {
				payload := bytes.TrimRight(raw[pos:], "\x00")
				appendText(tb, payload)
				pos = n
			} else {
				nul := bytes.IndexByte(raw[pos:], 0)
				if nul < 0 {
					appendText(tb, raw[pos:])
					pos = n
				} else {
					appendText(tb, raw[pos:pos+nul])
					pos += nul + 1
				}
			}
		}
	} else {
		for pos < n {
			tb := raw[pos]
			pos++
			if tb >= 'A' && tb <= 'Z' {
				if pos+4 > n {
					break
				}
				sz := int(binary.BigEndian.Uint32(raw[pos : pos+4]))
				pos += 4
				if sz < 0 || pos+sz > n {
					break
				}
				appendText(tb, raw[pos:pos+sz])
				pos += sz
			} else {
				nul := bytes.IndexByte(raw[pos:], 0)
				if nul < 0 {
					appendText(tb, raw[pos:])
					pos = n
				} else {
					appendText(tb, raw[pos:pos+nul])
					pos += nul + 1
				}
			}
		}
	}
	return strings.Join(parts, "\n")
}

func parseStarDictZip(zipPath string, sw *tsvSortWriter, tempBase string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("无法打开 ZIP 压缩包: %w", err)
	}
	defer zr.Close()

	var ifoFile, idxFile, dictFile *zip.File
	var tsvFile, jsonFile *zip.File

	for _, f := range zr.File {
		if f.FileInfo().IsDir() || isAppleDoubleOrMeta(f.Name) {
			continue
		}
		low := strings.ToLower(f.Name)
		switch {
		case strings.HasSuffix(low, ".ifo") && ifoFile == nil:
			ifoFile = f
		case (strings.HasSuffix(low, ".idx") || strings.HasSuffix(low, ".idx.gz")) && idxFile == nil:
			idxFile = f
		case (strings.HasSuffix(low, ".dict.dz") || strings.HasSuffix(low, ".dict")) && dictFile == nil:
			// Prefer matching .dict.dz/.dict, override if exact .dict.dz found later.
			dictFile = f
		case (strings.HasSuffix(low, ".tsv") || strings.HasSuffix(low, ".txt")) && tsvFile == nil:
			tsvFile = f
		case strings.HasSuffix(low, ".json") && jsonFile == nil:
			jsonFile = f
		}
	}

	// Fallback: if ZIP contains a single TSV/JSON rather than StarDict files.
	if ifoFile == nil || idxFile == nil || dictFile == nil {
		if tsvFile != nil {
			rc, err := tsvFile.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()
			return "", parseTSVDictionary(rc, sw)
		}
		if jsonFile != nil {
			rc, err := jsonFile.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()
			return "", parseJSONDictionary(rc, sw)
		}
		return "", errors.New("ZIP 中未找到完整的 StarDict 词典（.ifo / .idx / .dict）或 TSV/JSON 文件")
	}

	ifoRC, err := ifoFile.Open()
	if err != nil {
		return "", err
	}
	ifoBytes, err := io.ReadAll(io.LimitReader(ifoRC, 1<<20))
	_ = ifoRC.Close()
	if err != nil {
		return "", err
	}
	meta := parseStarDictIfo(ifoBytes)

	idxRC, err := idxFile.Open()
	if err != nil {
		return "", err
	}
	var idxReader io.Reader = idxRC
	var idxGZ *gzip.Reader
	if strings.HasSuffix(strings.ToLower(idxFile.Name), ".gz") {
		idxGZ, err = gzip.NewReader(idxRC)
		if err != nil {
			_ = idxRC.Close()
			return "", fmt.Errorf("解压 StarDict .idx.gz 失败: %w", err)
		}
		idxReader = idxGZ
	}
	idxBytes, err := io.ReadAll(io.LimitReader(idxReader, maxStarDictIdxBytes+1))
	if idxGZ != nil {
		_ = idxGZ.Close()
	}
	_ = idxRC.Close()
	if err != nil {
		return "", err
	}
	if len(idxBytes) > maxStarDictIdxBytes {
		return "", errors.New("StarDict .idx 索引文件过大")
	}

	// Decompress .dict / .dict.dz into a temp file and read entry slices via ReadAt to keep memory bounded.
	if tempBase != "" {
		if err := os.MkdirAll(tempBase, 0o755); err != nil {
			return "", err
		}
	}
	tmpDictFile, err := os.CreateTemp(tempBase, "kl-stardict-*.dict")
	if err != nil {
		return "", err
	}
	tmpDictPath := tmpDictFile.Name()
	defer func() {
		_ = tmpDictFile.Close()
		_ = os.Remove(tmpDictPath)
	}()

	dictRC, err := dictFile.Open()
	if err != nil {
		return "", err
	}
	var dictSrc io.Reader = dictRC
	var dictGZ *gzip.Reader
	if strings.HasSuffix(strings.ToLower(dictFile.Name), ".dz") {
		dictGZ, err = gzip.NewReader(dictRC)
		if err != nil {
			_ = dictRC.Close()
			return "", fmt.Errorf("解压 StarDict .dict.dz 失败: %w", err)
		}
		dictSrc = dictGZ
	}
	dictTotal, copyErr := io.Copy(tmpDictFile, io.LimitReader(dictSrc, maxStarDictDictBytes+1))
	if dictGZ != nil {
		_ = dictGZ.Close()
	}
	_ = dictRC.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if dictTotal > maxStarDictDictBytes {
		return "", errors.New("StarDict .dict 数据体积超过上限")
	}

	offsetLen := 4
	if meta.IdxOffsetBits == 64 {
		offsetLen = 8
	}

	pos := 0
	var readBuf []byte
	for pos < len(idxBytes) {
		nulRel := bytes.IndexByte(idxBytes[pos:], 0)
		if nulRel < 0 {
			break
		}
		word := string(idxBytes[pos : pos+nulRel])
		pos += nulRel + 1
		if pos+offsetLen+4 > len(idxBytes) {
			break
		}
		var off int64
		if offsetLen == 8 {
			off = int64(binary.BigEndian.Uint64(idxBytes[pos : pos+8]))
		} else {
			off = int64(binary.BigEndian.Uint32(idxBytes[pos : pos+4]))
		}
		pos += offsetLen
		sz := int(binary.BigEndian.Uint32(idxBytes[pos : pos+4]))
		pos += 4

		if off < 0 || sz <= 0 || off+int64(sz) > dictTotal {
			continue
		}
		if sz > 512*1024 {
			sz = 512 * 1024
		}
		if cap(readBuf) < sz {
			readBuf = make([]byte, sz)
		}
		slice := readBuf[:sz]
		if _, err := tmpDictFile.ReadAt(slice, off); err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		def := cleanStarDictEntryBytes(slice, meta.SameTypeSequence)
		if def != "" {
			if err := sw.Add(word, def, maxLegadoDictDefBytes); err != nil {
				return "", err
			}
		}
	}

	return strings.TrimSpace(meta.BookName), nil
}

func convertFileToSortedTSV(root, srcPath, origName, formatHint, dstPackPath string) (entries int, size int64, detectedName string, err error) {
	tempBase := dictTempDir(root)
	sw, err := newTSVSortWriterIn(tempBase)
	if err != nil {
		return 0, 0, "", err
	}
	defer sw.Close()

	fmtKind := formatHint
	if fmtKind == "" {
		fmtKind = sniffDictFormat(srcPath, origName)
	}

	switch fmtKind {
	case "zip":
		detectedName, err = parseStarDictZip(srcPath, sw, tempBase)
	case "json":
		var rc io.ReadCloser
		rc, err = openMaybeGzipReader(srcPath)
		if err == nil {
			defer rc.Close()
			err = parseJSONDictionary(rc, sw)
		}
	default:
		var rc io.ReadCloser
		rc, err = openMaybeGzipReader(srcPath)
		if err == nil {
			defer rc.Close()
			err = parseTSVDictionary(rc, sw)
		}
	}
	if err != nil {
		return 0, 0, "", err
	}

	entries, size, err = sw.Finish(dstPackPath, 0)
	if err != nil {
		return 0, 0, "", err
	}
	return entries, size, detectedName, nil
}

func deriveDictDisplayName(explicitName, detectedName, origName string) string {
	if s := strings.TrimSpace(explicitName); s != "" {
		return s
	}
	if s := strings.TrimSpace(detectedName); s != "" {
		return s
	}
	base := strings.TrimSpace(origName)
	for _, suffix := range []string{".gz", ".zip", ".json", ".tsv", ".txt"} {
		if strings.HasSuffix(strings.ToLower(base), suffix) {
			base = base[:len(base)-len(suffix)]
		}
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return "自定义词库"
	}
	return base
}

type DictImportOutcome struct {
	OK              bool       `json:"ok"`
	Pack            DictPack   `json:"pack"`
	Activated       bool       `json:"activated"`
	ActivateWarning string     `json:"activateWarning,omitempty"`
	Status          DictStatus `json:"status"`
	Message         string     `json:"message"`
}

func resolveActivateIDs(m DictManifest, packID, activateMode string) ([]string, bool) {
	switch strings.ToLower(strings.TrimSpace(activateMode)) {
	case "", "none", "false", "0":
		return nil, false
	case "merge":
		if !m.CustomActive || len(m.ActiveIDs) == 0 {
			return []string{packID}, true
		}
		out := make([]string, 0, len(m.ActiveIDs)+1)
		seen := false
		for _, id := range m.ActiveIDs {
			if id == packID {
				seen = true
			}
			out = append(out, id)
		}
		if !seen {
			out = append(out, packID)
		}
		return out, true
	default: // "replace", "true", "1"
		return []string{packID}, true
	}
}

// ImportDictionaryFromFile parses an uploaded or downloaded dictionary file into a sorted TSV pack.
func ImportDictionaryFromFile(root, srcPath, origName, explicitName, sourceType, sourceRef, fixedID, formatHint, activateMode string) (DictImportOutcome, error) {
	if err := os.MkdirAll(dictPacksDir(root), 0o755); err != nil {
		return DictImportOutcome{}, err
	}

	packID := fixedID
	if packID == "" {
		packID = generateDictPackID("dict")
	}
	if !isSafeDictID(packID) {
		return DictImportOutcome{}, errors.New("无效的词库标识")
	}

	tmpPack := dictPackPath(root, packID) + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	entries, size, detectedName, err := convertFileToSortedTSV(root, srcPath, origName, formatHint, tmpPack)
	if err != nil {
		_ = os.Remove(tmpPack)
		return DictImportOutcome{}, err
	}

	displayName := deriveDictDisplayName(explicitName, detectedName, origName)

	dictMu.Lock()
	if err := ensureBuiltinDictBackupLocked(root); err != nil {
		dictMu.Unlock()
		_ = os.Remove(tmpPack)
		return DictImportOutcome{}, fmt.Errorf("备份原版词库失败: %w", err)
	}

	finalPackPath := dictPackPath(root, packID)
	if err := os.Rename(tmpPack, finalPackPath); err != nil {
		dictMu.Unlock()
		_ = os.Remove(tmpPack)
		return DictImportOutcome{}, err
	}
	invalidateDictCountCache(finalPackPath)

	m := readDictManifest(root)
	pack := DictPack{
		ID:         packID,
		Name:       displayName,
		SourceType: sourceType,
		SourceRef:  sourceRef,
		Entries:    entries,
		Size:       size,
		CreatedAt:  time.Now().Unix(),
	}
	replaced := false
	for i := range m.Packs {
		if m.Packs[i].ID == packID {
			m.Packs[i] = pack
			replaced = true
			break
		}
	}
	if !replaced {
		m.Packs = append(m.Packs, pack)
	}
	m.UpdatedAt = time.Now().Unix()
	if err := saveDictManifest(root, m); err != nil {
		dictMu.Unlock()
		return DictImportOutcome{}, err
	}

	targetIDs, wantActivate := resolveActivateIDs(m, packID, activateMode)
	var activateWarn string
	activated := false
	if wantActivate {
		if err := activateDictionaryPacksLocked(root, &m, targetIDs); err != nil {
			activateWarn = err.Error()
		} else {
			activated = true
		}
	}
	dictMu.Unlock()

	st := GetDictionaryStatus(root)
	msg := fmt.Sprintf("已导入词库「%s」（%d 词条，%s）", pack.Name, pack.Entries, fmtDictBytes(pack.Size))
	if activated {
		msg = fmt.Sprintf("已导入并启用「%s」（%d 词条）", pack.Name, pack.Entries)
	} else if activateWarn != "" {
		msg = fmt.Sprintf("已保存词库「%s」（%d 词条），但未立即启用：%s", pack.Name, pack.Entries, activateWarn)
	}
	return DictImportOutcome{
		OK:              true,
		Pack:            pack,
		Activated:       activated,
		ActivateWarning: activateWarn,
		Status:          st,
		Message:         msg,
	}, nil
}

// ActivateDictionaryPacks activates a single pack or merges multiple selected packs into assets/cedict.tsv.
func ActivateDictionaryPacks(root string, ids []string) (DictStatus, error) {
	if len(ids) == 0 {
		return DictStatus{}, errors.New("请至少选择一个词库")
	}
	dictMu.Lock()
	m := readDictManifest(root)
	err := activateDictionaryPacksLocked(root, &m, ids)
	dictMu.Unlock()
	if err != nil {
		return DictStatus{}, err
	}
	return GetDictionaryStatus(root), nil
}

// RestoreBuiltinDictionary restores the original CC-CEDICT backup.
func RestoreBuiltinDictionary(root string) (DictStatus, error) {
	return ActivateDictionaryPacks(root, []string{"builtin"})
}

func activateDictionaryPacksLocked(root string, m *DictManifest, rawIDs []string) error {
	activePath := activeDictPath(root)
	assetsDir := filepath.Dir(activePath)
	if !dirExists(assetsDir) {
		return errors.New("未检测到开源阅读 0.4.0+ 词库目录（kindle-legado/assets），请先更新或安装开源阅读")
	}
	if err := ensureBuiltinDictBackupLocked(root); err != nil {
		return fmt.Errorf("备份原版词库失败: %w", err)
	}

	packMap := make(map[string]DictPack, len(m.Packs))
	for _, p := range m.Packs {
		packMap[p.ID] = p
	}

	seen := make(map[string]bool, len(rawIDs))
	cleanIDs := make([]string, 0, len(rawIDs))
	srcPaths := make([]string, 0, len(rawIDs))
	for _, id := range rawIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if id == "builtin" {
			bp := dictBuiltinBackupPath(root)
			if !fileExists(bp) {
				return errors.New("原版内置词库备份不存在")
			}
			cleanIDs = append(cleanIDs, id)
			srcPaths = append(srcPaths, bp)
			continue
		}
		if !isSafeDictID(id) {
			return fmt.Errorf("无效的词库 ID: %s", id)
		}
		if _, ok := packMap[id]; !ok || !fileExists(dictPackPath(root, id)) {
			return fmt.Errorf("词库不存在或文件已丢失: %s", id)
		}
		cleanIDs = append(cleanIDs, id)
		srcPaths = append(srcPaths, dictPackPath(root, id))
	}
	if len(cleanIDs) == 0 {
		return errors.New("请至少选择一个词库")
	}

	tmpDst := activePath + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	if len(cleanIDs) == 1 {
		st, err := os.Stat(srcPaths[0])
		if err != nil {
			return err
		}
		if st.Size() > maxLegadoDictFileSize {
			return fmt.Errorf("词库体积超过 32 MiB 上限（当前 %s）", fmtDictBytes(st.Size()))
		}
		if err := copyFile(srcPaths[0], tmpDst, 0o644); err != nil {
			_ = os.Remove(tmpDst)
			return fmt.Errorf("写入词库失败: %w", err)
		}
		if err := os.Rename(tmpDst, activePath); err != nil {
			_ = os.Remove(tmpDst)
			return fmt.Errorf("替换词库失败: %w", err)
		}
	} else {
		if _, _, err := mergeSortedTSVFiles(srcPaths, tmpDst, maxLegadoDictFileSize); err != nil {
			_ = os.Remove(tmpDst)
			return err
		}
		if err := os.Rename(tmpDst, activePath); err != nil {
			_ = os.Remove(tmpDst)
			return fmt.Errorf("替换词库失败: %w", err)
		}
	}

	invalidateDictCountCache(activePath)
	isBuiltinOnly := len(cleanIDs) == 1 && cleanIDs[0] == "builtin"
	m.ActiveIDs = cleanIDs
	m.CustomActive = !isBuiltinOnly
	if isBuiltinOnly {
		m.ActiveLabel = defaultBuiltinPackLabel(root)
	} else {
		m.ActiveLabel = buildActiveDictLabel(root, cleanIDs, packMap)
	}
	m.UpdatedAt = time.Now().Unix()
	return saveDictManifest(root, *m)
}

// DeleteDictionaryPack removes an imported pack and re-activates remaining packs or builtin fallback.
func DeleteDictionaryPack(root, id string) (DictStatus, error) {
	if id == "builtin" {
		return DictStatus{}, errors.New("原版内置词库不可删除")
	}
	if !isSafeDictID(id) {
		return DictStatus{}, errors.New("无效的词库 ID")
	}

	dictMu.Lock()
	m := readDictManifest(root)
	idx := -1
	for i, p := range m.Packs {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		dictMu.Unlock()
		return DictStatus{}, errors.New("词库不存在")
	}

	wasActive := false
	remainingActive := make([]string, 0, len(m.ActiveIDs))
	for _, aid := range m.ActiveIDs {
		if aid == id {
			wasActive = true
		} else {
			remainingActive = append(remainingActive, aid)
		}
	}

	m.Packs = append(m.Packs[:idx], m.Packs[idx+1:]...)
	_ = os.Remove(dictPackPath(root, id))
	invalidateDictCountCache(dictPackPath(root, id))

	if wasActive {
		if len(remainingActive) == 0 && fileExists(dictBuiltinBackupPath(root)) {
			remainingActive = []string{"builtin"}
		}
		if len(remainingActive) > 0 {
			if err := activateDictionaryPacksLocked(root, &m, remainingActive); err != nil {
				dictMu.Unlock()
				return DictStatus{}, err
			}
		} else {
			m.ActiveIDs = nil
			m.CustomActive = false
			m.ActiveLabel = ""
			m.UpdatedAt = time.Now().Unix()
			if err := saveDictManifest(root, m); err != nil {
				dictMu.Unlock()
				return DictStatus{}, err
			}
		}
	} else {
		m.UpdatedAt = time.Now().Unix()
		if err := saveDictManifest(root, m); err != nil {
			dictMu.Unlock()
			return DictStatus{}, err
		}
	}
	dictMu.Unlock()

	return GetDictionaryStatus(root), nil
}

func buildDictDownloadCandidates(rawURL string) []string {
	if strings.HasPrefix(rawURL, "https://github.com/") || strings.HasPrefix(rawURL, "https://raw.githubusercontent.com/") {
		out := make([]string, 0, len(dictMirrorPrefixes)+1)
		for _, prefix := range dictMirrorPrefixes {
			if prefix == "" {
				continue
			}
			out = append(out, strings.TrimRight(prefix, "/")+"/"+rawURL)
		}
		out = append(out, rawURL)
		return out
	}
	return []string{rawURL}
}

func dictRedirectGuard(maxRedirects int) func(*http.Request, []*http.Request) error {
	return func(next *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("重定向次数过多")
		}
		scheme := strings.ToLower(next.URL.Scheme)
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("不支持的重定向协议: %s", next.URL.Scheme)
		}
		return nil
	}
}

func rankDictCandidates(ctx context.Context, candidates []string) []string {
	if len(candidates) <= 1 {
		return candidates
	}
	var proxyCands, directCands []string
	for _, u := range candidates {
		if strings.HasPrefix(u, "https://github.com/") ||
			strings.HasPrefix(u, "https://raw.githubusercontent.com/") ||
			strings.HasPrefix(u, "http://github.com/") ||
			strings.HasPrefix(u, "http://raw.githubusercontent.com/") {
			directCands = append(directCands, u)
		} else {
			proxyCands = append(proxyCands, u)
		}
	}
	if len(proxyCands) <= 1 {
		out := make([]string, 0, len(candidates))
		out = append(out, proxyCands...)
		out = append(out, directCands...)
		return out
	}

	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	probeClient := newOutboundHTTPClient(5*time.Second, 5*time.Second, dictRedirectGuard(8))

	type probeRes struct {
		idx     int
		url     string
		ok      bool
		latency time.Duration
	}
	resCh := make(chan probeRes, len(proxyCands))
	for i, u := range proxyCands {
		go func(idx int, cand string) {
			t0 := time.Now()
			req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, cand, nil)
			if err != nil {
				resCh <- probeRes{idx: idx, url: cand}
				return
			}
			req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)
			resp, err := probeClient.Do(req)
			if err != nil {
				resCh <- probeRes{idx: idx, url: cand}
				return
			}
			_ = resp.Body.Close()
			ok := resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent
			resCh <- probeRes{idx: idx, url: cand, ok: ok, latency: time.Since(t0)}
		}(i, u)
	}

	var fast, rest []probeRes
	for i := 0; i < len(proxyCands); i++ {
		r := <-resCh
		if r.ok {
			fast = append(fast, r)
		} else {
			rest = append(rest, r)
		}
	}
	sort.Slice(fast, func(i, j int) bool {
		if fast[i].latency != fast[j].latency {
			return fast[i].latency < fast[j].latency
		}
		return fast[i].idx < fast[j].idx
	})
	sort.Slice(rest, func(i, j int) bool { return rest[i].idx < rest[j].idx })

	out := make([]string, 0, len(candidates))
	for _, r := range fast {
		out = append(out, r.url)
	}
	for _, r := range rest {
		out = append(out, r.url)
	}
	out = append(out, directCands...)
	return out
}

func copyWithStallTimeout(dst *os.File, src io.Reader, limit int64, stallTimeout time.Duration, cancelAttempt context.CancelFunc, hasMoreCandidates bool) (written int64, err error, diskErr bool) {
	buf := make([]byte, 32*1024)
	startedAt := time.Now()
	timer := time.AfterFunc(stallTimeout, cancelAttempt)
	defer timer.Stop()

	limited := io.LimitReader(src, limit)
	for {
		timer.Reset(stallTimeout)
		nr, rerr := limited.Read(buf)
		if nr > 0 {
			timer.Reset(stallTimeout)
			nw, werr := dst.Write(buf[:nr])
			written += int64(nw)
			if werr != nil {
				return written, werr, true
			}
			if nw != nr {
				return written, io.ErrShortWrite, true
			}
			if hasMoreCandidates {
				elapsed := time.Since(startedAt)
				if elapsed >= 12*time.Second {
					elapsedSec := int64(elapsed / time.Second)
					if elapsedSec < 1 {
						elapsedSec = 1
					}
					if written < elapsedSec*(120*1024) {
						cancelAttempt()
						return written, fmt.Errorf("镜像下载过慢 (%d KiB/s)，切换备用源", written/elapsedSec/1024), false
					}
				}
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return written, nil, false
			}
			return written, rerr, false
		}
	}
}

func downloadSingleDictCandidate(ctx context.Context, client *http.Client, cand, fallbackPath, tmpPath string, hasMoreCandidates bool) (fileName string, err error, diskErr bool) {
	attemptCtx, cancelAttempt := context.WithTimeout(ctx, 120*time.Second)
	defer cancelAttempt()

	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, cand, nil)
	if err != nil {
		return "", err, false
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	resp, err := client.Do(req)
	if err != nil {
		return "", err, false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode), false
	}

	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err, true
	}
	written, copyErr, writeErr := copyWithStallTimeout(out, resp.Body, maxOnlineDictDownloadBytes+1, 20*time.Second, cancelAttempt, hasMoreCandidates)
	if closeErr := out.Close(); closeErr != nil && copyErr == nil {
		copyErr = closeErr
		writeErr = true
	}
	if writeErr {
		return "", copyErr, true
	}
	if copyErr != nil {
		return "", copyErr, false
	}
	if written == 0 {
		return "", errors.New("下载内容为空"), false
	}
	if written > maxOnlineDictDownloadBytes {
		return "", fmt.Errorf("在线词库超过 %s 下载上限", fmtDictBytes(maxOnlineDictDownloadBytes)), false
	}

	fn := filepath.Base(fallbackPath)
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if idx := strings.Index(strings.ToLower(cd), "filename="); idx >= 0 {
			v := strings.Trim(cd[idx+len("filename="):], `"' `)
			if semi := strings.IndexByte(v, ';'); semi >= 0 {
				v = strings.Trim(v[:semi], `"' `)
			}
			if v != "" {
				fn = v
			}
		}
	}
	log.Printf("dict-download: ok cand=%s bytes=%d", cand, written)
	return sanitizeUploadFilename(fn), nil, false
}

func downloadDictToTemp(ctx context.Context, root, rawURL string) (tmpPath string, fileName string, err error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", "", errors.New("请输入有效的 http:// 或 https:// 词库地址")
	}

	tmpBase := dictTempDir(root)
	if tmpBase != "" {
		if err := os.MkdirAll(tmpBase, 0o755); err != nil {
			return "", "", fmt.Errorf("创建词库临时目录失败: %w", err)
		}
	}
	tmpFile, err := os.CreateTemp(tmpBase, "kl-dict-dl-*")
	if err != nil {
		return "", "", err
	}
	tmpPath = tmpFile.Name()
	_ = tmpFile.Close()

	client := newOutboundHTTPClient(0, 12*time.Second, dictRedirectGuard(8))
	candidates := rankDictCandidates(ctx, buildDictDownloadCandidates(parsed.String()))

	var lastErr error
	for i, cand := range candidates {
		fn, derr, diskErr := downloadSingleDictCandidate(ctx, client, cand, parsed.Path, tmpPath, i < len(candidates)-1)
		if derr == nil {
			return tmpPath, fn, nil
		}
		if diskErr {
			_ = os.Remove(tmpPath)
			log.Printf("dict-download: disk error cand=%s err=%v", cand, derr)
			return "", "", fmt.Errorf("保存词库临时文件失败: %w", derr)
		}
		log.Printf("dict-download: failed cand=%s err=%v", cand, derr)
		lastErr = derr
		if ctx.Err() != nil {
			break
		}
	}

	_ = os.Remove(tmpPath)
	if lastErr == nil {
		lastErr = errors.New("下载失败")
	}
	return "", "", fmt.Errorf("在线拉取词库失败: %w", lastErr)
}

func findDictPreset(id string) (DictPreset, bool) {
	for _, p := range dictPresets {
		if p.ID == id {
			return p, true
		}
	}
	return DictPreset{}, false
}

// ImportDictionaryOnline downloads an open-source preset or custom URL dictionary and installs it.
func ImportDictionaryOnline(ctx context.Context, root, presetID, rawURL, explicitName, activateMode string) (DictImportOutcome, error) {
	var fixedID, formatHint, sourceType, sourceRef string
	targetURL := strings.TrimSpace(rawURL)
	name := strings.TrimSpace(explicitName)

	if presetID != "" {
		pr, ok := findDictPreset(presetID)
		if !ok {
			return DictImportOutcome{}, fmt.Errorf("未知的预置词库: %s", presetID)
		}
		fixedID = pr.ID
		targetURL = pr.URL
		formatHint = pr.Format
		if name == "" {
			name = pr.Name
		}
		sourceType = "preset"
		sourceRef = pr.ID
	} else {
		if targetURL == "" {
			return DictImportOutcome{}, errors.New("请提供在线词库链接或选择预置词库")
		}
		sourceType = "url"
		sourceRef = targetURL
	}

	tmpPath, dlName, err := downloadDictToTemp(ctx, root, targetURL)
	if err != nil {
		return DictImportOutcome{}, err
	}
	defer os.Remove(tmpPath)

	if dlName == "" {
		dlName = fixedID + "." + formatHint
	}
	return ImportDictionaryFromFile(root, tmpPath, dlName, name, sourceType, sourceRef, fixedID, formatHint, activateMode)
}

// LookupActiveDictionary performs the same byte-offset binary search on cedict.tsv as kl_dictionary_lookup.
func LookupActiveDictionary(root, query string) (DictLookupResult, error) {
	q := strings.TrimSpace(query)
	res := DictLookupResult{OK: true, Query: q}
	activePath := activeDictPath(root)
	info, err := os.Stat(activePath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		res.Available = false
		res.Message = "当前未安装或未找到词库文件"
		return res, nil
	}
	res.Available = true
	if q == "" {
		return res, nil
	}

	f, err := os.Open(activePath)
	if err != nil {
		return DictLookupResult{}, err
	}
	defer f.Close()

	fileSize := info.Size()
	qBytes := []byte(q)
	lo, hi := int64(0), fileSize

	readLineRange := func(start, limit int64) (lineEnd int64, line []byte, err error) {
		const maxLineRead = 16 * 1024
		rem := limit - start
		if rem <= 0 {
			return start, nil, nil
		}
		chunkLen := rem
		if chunkLen > maxLineRead {
			chunkLen = maxLineRead
		}
		buf := make([]byte, chunkLen)
		n, rerr := f.ReadAt(buf, start)
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			return start, nil, rerr
		}
		buf = buf[:n]
		if nl := bytes.IndexByte(buf, '\n'); nl >= 0 {
			return start + int64(nl), bytes.TrimRight(buf[:nl], "\r"), nil
		}
		return start + int64(n), bytes.TrimRight(buf, "\r"), nil
	}

	findLineStart := func(pos, minStart int64) (int64, error) {
		cur := pos
		for cur > minStart {
			step := cur - minStart
			if step > 8192 {
				step = 8192
			}
			buf := make([]byte, step)
			n, rerr := f.ReadAt(buf, cur-step)
			if rerr != nil && !errors.Is(rerr, io.EOF) {
				return minStart, rerr
			}
			buf = buf[:n]
			if nl := bytes.LastIndexByte(buf, '\n'); nl >= 0 {
				return cur - step + int64(nl) + 1, nil
			}
			cur -= step
		}
		return minStart, nil
	}

	var matchedEnd int64 = -1
	for lo < hi {
		mid := lo + (hi-lo)/2
		lineStart, err := findLineStart(mid, lo)
		if err != nil {
			return DictLookupResult{}, err
		}
		lineEnd, line, err := readLineRange(lineStart, hi)
		if err != nil {
			return DictLookupResult{}, err
		}
		tab := bytes.IndexByte(line, '\t')
		if tab < 0 {
			// Skip malformed line if encountered.
			lo = lineEnd + 1
			continue
		}
		hw := line[:tab]
		cmp := bytes.Compare(qBytes, hw)
		if cmp == 0 {
			res.Found = true
			res.Headword = string(hw)
			res.Definition = string(line[tab+1:])
			matchedEnd = lineEnd
			break
		}
		if cmp < 0 {
			hi = lineStart
		} else {
			lo = lineEnd + 1
		}
	}

	scanFrom := lo
	if matchedEnd >= 0 {
		scanFrom = matchedEnd + 1
	} else if scanFrom > 0 && scanFrom < fileSize {
		var prev [1]byte
		if _, err := f.ReadAt(prev[:], scanFrom-1); err == nil && prev[0] != '\n' {
			// Advance to next newline.
			_, line, err := readLineRange(scanFrom, fileSize)
			if err == nil {
				scanFrom += int64(len(line)) + 1
			}
		}
	}

	const maxSuggestions = 6
	for scanFrom < fileSize && len(res.Suggestions) < maxSuggestions {
		lineEnd, line, err := readLineRange(scanFrom, fileSize)
		if err != nil {
			break
		}
		scanFrom = lineEnd + 1
		tab := bytes.IndexByte(line, '\t')
		if tab <= 0 {
			continue
		}
		hw := string(line[:tab])
		if !strings.HasPrefix(hw, q) {
			break
		}
		res.Suggestions = append(res.Suggestions, DictLookupSuggestion{
			Headword:   hw,
			Definition: string(line[tab+1:]),
		})
	}

	if !res.Found {
		if len(res.Suggestions) > 0 {
			res.Message = "未找到精确词条，已列出相近词组"
		} else {
			res.Message = "词库中没有这个词条。"
		}
	}
	return res, nil
}

// preserveCustomDictionaryAfterUpdate keeps custom assets/cedict.tsv across Legado upgrades
// and refreshes builtin-backup.tsv from the newly installed package.
func preserveCustomDictionaryAfterUpdate(root, newInstalledKL, oldBackupKL string) bool {
	if root == "" || newInstalledKL == "" {
		return false
	}
	dictMu.Lock()
	defer dictMu.Unlock()

	newBuiltin := filepath.Join(newInstalledKL, "assets", "cedict.tsv")
	if !fileExists(newBuiltin) {
		return false
	}

	m := readDictManifest(root)
	if m.CustomActive {
		// Refresh builtin-backup.tsv from the newly installed package first.
		_ = os.MkdirAll(dictPacksDir(root), 0o755)
		tmpBackup := dictBuiltinBackupPath(root) + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
		if err := copyFile(newBuiltin, tmpBackup, 0o644); err == nil {
			_ = os.Rename(tmpBackup, dictBuiltinBackupPath(root))
			invalidateDictCountCache(dictBuiltinBackupPath(root))
		} else {
			_ = os.Remove(tmpBackup)
		}

		if oldBackupKL != "" {
			oldCustom := filepath.Join(oldBackupKL, "assets", "cedict.tsv")
			if fileExists(oldCustom) {
				tmpActive := newBuiltin + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
				if err := copyFile(oldCustom, tmpActive, 0o644); err == nil {
					if os.Rename(tmpActive, newBuiltin) == nil {
						invalidateDictCountCache(newBuiltin)
						return true
					}
				}
				_ = os.Remove(tmpActive)
			}
		}
	} else if fileExists(dictBuiltinBackupPath(root)) {
		tmpBackup := dictBuiltinBackupPath(root) + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
		if err := copyFile(newBuiltin, tmpBackup, 0o644); err == nil {
			_ = os.Rename(tmpBackup, dictBuiltinBackupPath(root))
			invalidateDictCountCache(dictBuiltinBackupPath(root))
		} else {
			_ = os.Remove(tmpBackup)
		}
	}
	return false
}

func (a *App) handleDictionary(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, GetDictionaryStatus(a.root))
	case http.MethodDelete:
		a.touchActivity()
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少词库 id 参数")
			return
		}
		st, err := DeleteDictionaryPack(a.root, id)
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "正在运行") {
				status = http.StatusConflict
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"status":  st,
			"message": "词库已删除",
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleDictionaryLookup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	q := r.URL.Query().Get("q")
	res, err := LookupActiveDictionary(a.root, q)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleDictionaryImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	if err := os.MkdirAll(dictPacksDir(a.root), 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDictUploadBytes)

	tmpUpload := filepath.Join(dictPacksDir(a.root), fmt.Sprintf(".dict-upload-%d.tmp", time.Now().UnixNano()))
	origName, _, err := streamUploadToFile(r, tmpUpload)
	if err != nil {
		_ = os.Remove(tmpUpload)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer os.Remove(tmpUpload)

	safeName := sanitizeUploadFilename(origName)
	if safeName == "" {
		safeName = "dictionary.tsv"
	}
	explicitName := strings.TrimSpace(r.URL.Query().Get("name"))
	if explicitName == "" {
		explicitName = strings.TrimSpace(r.Header.Get("X-Dict-Name"))
	}
	activateMode := strings.TrimSpace(r.URL.Query().Get("activate"))
	if activateMode == "" {
		activateMode = strings.TrimSpace(r.Header.Get("X-Dict-Activate"))
	}
	if activateMode == "" {
		activateMode = "replace"
	}

	out, err := ImportDictionaryFromFile(a.root, tmpUpload, safeName, explicitName, "upload", safeName, "", "", activateMode)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, out)
}

func (a *App) handleDictionaryOnline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		PresetID     string `json:"presetId"`
		URL          string `json:"url"`
		Name         string `json:"name"`
		ActivateMode string `json:"activateMode"`
		Activate     *bool  `json:"activate"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数解析失败")
		return
	}
	mode := strings.TrimSpace(req.ActivateMode)
	if mode == "" {
		if req.Activate != nil && !*req.Activate {
			mode = "none"
		} else {
			mode = "replace"
		}
	}
	out, err := ImportDictionaryOnline(r.Context(), a.root, strings.TrimSpace(req.PresetID), strings.TrimSpace(req.URL), strings.TrimSpace(req.Name), mode)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, out)
}

func (a *App) handleDictionaryActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数解析失败")
		return
	}
	st, err := ActivateDictionaryPacks(a.root, req.IDs)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "正在运行") {
			status = http.StatusConflict
		}
		writeJSONError(w, status, err.Error())
		return
	}
	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"status":  st,
		"message": fmt.Sprintf("已应用词库：%s", st.ActiveLabel),
	})
}

func (a *App) handleDictionaryRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	st, err := RestoreBuiltinDictionary(a.root)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "正在运行") {
			status = http.StatusConflict
		}
		writeJSONError(w, status, err.Error())
		return
	}
	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"status":  st,
		"message": "已恢复原版内置词库",
	})
}
