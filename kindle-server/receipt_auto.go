package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"math"
	"math/rand"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

//go:embed assets/receipt-typewriter.ttf
var embeddedReceiptTypewriterTTF []byte

const (
	receiptWallpaperFileName = "reading-receipt.png"
	receiptDefaultCooldown   = 600
	receiptFontIdleEvictTTL  = 3 * time.Minute
	receiptLogMaxBytes       = 64 * 1024
	receiptLogKeepBytes      = 32 * 1024

	receiptStyleCurrentBook     = "current_book"
	receiptStylePeriodReceipt   = "period_receipt"
	receiptStyleReadingCalendar = "reading_calendar"
	receiptStyleReadingPulse    = "reading_pulse"
)

var (
	receiptWatchInterval    time.Duration = 3 * time.Second
	receiptWatchIdleInterval time.Duration = 30 * time.Second
	receiptFSNotifyCoalesce time.Duration = 500 * time.Millisecond
	receiptBookDebounce     time.Duration = 20 * time.Second
	receiptExitDebounce     time.Duration = 8 * time.Second
	readLegadoShelfFn                     = ReadLegadoShelf
	receiptLogMu            sync.Mutex

	receiptSerifPrimaryRe   = regexp.MustCompile(`(?i)(汇文|huiwen|明朝|mincho|古籍)`)
	receiptSerifSecondaryRe = regexp.MustCompile(`(?i)(臻宋|书宋|标宋|方正.*宋|思源宋|宋体|song|serif)`)
)

// ReceiptAutoStatus describes the live status of Kindle-side automatic receipt wallpaper updates.
type ReceiptAutoStatus struct {
	Enabled          bool   `json:"enabled"`
	Active           bool   `json:"active"`
	PausedReason     string `json:"pausedReason,omitempty"`
	Style            string `json:"style"`
	TemplateVersion  int    `json:"templateVersion,omitempty"`
	HasTemplate      bool   `json:"hasTemplate"`
	TemplateWidth    int    `json:"templateWidth,omitempty"`
	TemplateHeight   int    `json:"templateHeight,omitempty"`
	TemplateFont     string `json:"templateFont,omitempty"`
	CooldownSec      int    `json:"cooldownSec"`
	ShowNote         bool   `json:"showNote"`
	ShowEstRemain    bool   `json:"showEstRemain"`
	LeftMetric       string `json:"leftMetric"`
	RightMetric      string `json:"rightMetric"`
	BillPeriod       string `json:"billPeriod"`
	BillLimit        int    `json:"billLimit"`
	BillShowExcerpt  bool   `json:"billShowExcerpt"`
	BillShowProgress bool   `json:"billShowProgress"`
	CalWeekStart     string `json:"calWeekStart"`
	CalShowDailyMin  bool   `json:"calShowDailyMin"`
	CalMaxBars       int    `json:"calMaxBars"`
	PulseRange         string `json:"pulseRange"`
	PulseShowTodayWeek bool   `json:"pulseShowTodayWeek"`
	PulseShowCurrent   bool   `json:"pulseShowCurrent"`
	PulseShowTop       bool   `json:"pulseShowTop"`
	PulseTopMode       string `json:"pulseTopMode"`
	NoteCount        int    `json:"noteCount"`
	PrevRunMode      string `json:"prevRunMode,omitempty"`
	RunMode          string `json:"runMode,omitempty"`
	LastRenderedAt   int64  `json:"lastRenderedAt,omitempty"`
	LastNoteQuote    string `json:"lastNoteQuote,omitempty"`
	LastError        string `json:"lastError,omitempty"`
}

type receiptNotePair struct {
	Quote string
	Note  string
}

type receiptFontKey struct {
	stamp bool
	size  int
}

type receiptFontSet struct {
	typewriter *sfnt.Font
	serif      *sfnt.Font
	sfntBuf    sfnt.Buffer
	faces      map[receiptFontKey]font.Face
	shared     bool
}

func receiptTemplatePath(root string) string {
	return filepath.Join(root, "legado-box", "receipt-template.png")
}

func receiptWallpaperPath(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "wallpapers", receiptWallpaperFileName)
}

func receiptLogPath(root string) string {
	return filepath.Join(root, "legado-box", "receipt-auto.log")
}

func appendRollingLogLine(mu *sync.Mutex, path, msg string) {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(msg) == "" {
		return
	}
	line := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), strings.TrimSpace(msg))

	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	info, err := os.Stat(path)
	if err == nil && info.Size()+int64(len(line)) > receiptLogMaxBytes {
		if data, rErr := os.ReadFile(path); rErr == nil {
			combined := append(data, []byte(line)...)
			if len(combined) > receiptLogKeepBytes {
				cut := len(combined) - receiptLogKeepBytes
				if nl := bytes.IndexByte(combined[cut:], '\n'); nl >= 0 && cut+nl+1 < len(combined) {
					cut += nl + 1
				}
				combined = combined[cut:]
			}
			tmp := path + ".tmp"
			if wErr := os.WriteFile(tmp, combined, 0o644); wErr == nil {
				_ = os.Rename(tmp, path)
				return
			}
			_ = os.Remove(tmp)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

func appendReceiptAutoLog(root, msg string) {
	if strings.TrimSpace(root) == "" {
		return
	}
	appendRollingLogLine(&receiptLogMu, receiptLogPath(root), msg)
}

func receiptCacheSuffix(root string) string {
	if clean := filepath.Clean(root); clean == "/mnt/us" {
		return ""
	}
	var sum [4]byte
	// Deterministic short suffix so parallel roots in tests do not collide in /tmp.
	h := uint32(2166136261)
	for i := 0; i < len(root); i++ {
		h ^= uint32(root[i])
		h *= 16777619
	}
	binary.BigEndian.PutUint32(sum[:], h)
	return fmt.Sprintf("-%x", sum)
}

func receiptBaseCachePath(root string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("legado-box-receipt-base%s.raw", receiptCacheSuffix(root)))
}

func receiptTmplCachePath(root string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("legado-box-receipt-tmpl%s.raw", receiptCacheSuffix(root)))
}

func normalizePortraitSize(w, h int) (int, int) {
	if w > h {
		return h, w
	}
	return w, h
}

func isNamedCustomWallpaperActive(root, fileName string) bool {
	wpCfg := readWallpaperSettings(root)
	return wpCfg.Mode == 2 && !wpCfg.Rotate && strings.EqualFold(wpCfg.Name, fileName)
}

func namedCustomWallpaperPausedReason(root, fileName string) string {
	wpCfg := readWallpaperSettings(root)
	switch {
	case wpCfg.Mode != 2:
		return "wallpaper_mode"
	case wpCfg.Rotate:
		return "wallpaper_rotate"
	case !strings.EqualFold(wpCfg.Name, fileName):
		return "wallpaper_other"
	default:
		return ""
	}
}

func isReceiptWallpaperActive(root string) bool {
	return isNamedCustomWallpaperActive(root, receiptWallpaperFileName)
}

func receiptPausedReasonForStyle(root, style string, hasTmpl bool) string {
	if normalizeReceiptStyle(style) == receiptStyleCurrentBook && !hasTmpl {
		return "missing_template"
	}
	return namedCustomWallpaperPausedReason(root, receiptWallpaperFileName)
}

func receiptPausedReason(root string, hasTmpl bool) string {
	return receiptPausedReasonForStyle(root, receiptStyleCurrentBook, hasTmpl)
}

func receiptBoolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func normalizeReceiptStyle(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case receiptStylePeriodReceipt:
		return receiptStylePeriodReceipt
	case receiptStyleReadingCalendar:
		return receiptStyleReadingCalendar
	case receiptStyleReadingPulse:
		return receiptStyleReadingPulse
	default:
		return receiptStyleCurrentBook
	}
}

func normalizeReceiptMetric(s, def string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "today", "book", "week", "total", "streak":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return def
	}
}

func normalizeBillPeriod(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "7d", "month", "week":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return "week"
	}
}

func normalizeBillLimit(n int) int {
	if n == 3 {
		return 3
	}
	return 5
}

func normalizeCalWeekStart(s string) string {
	if strings.ToLower(strings.TrimSpace(s)) == "sun" {
		return "sun"
	}
	return "mon"
}

func normalizeCalMaxBars(n int) int {
	if n == 3 {
		return 3
	}
	return 2
}

func normalizePulseRange(s string) string {
	if strings.ToLower(strings.TrimSpace(s)) == "year" {
		return "year"
	}
	return "16w"
}

func normalizePulseTopMode(s string) string {
	if strings.ToLower(strings.TrimSpace(s)) == "total" {
		return "total"
	}
	return "year"
}

func receiptShowNoteEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.ShowNote, true)
}

func receiptShowEstRemainEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.ShowEstRemain, true)
}

func receiptBillShowExcerptEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.BillShowExcerpt, true)
}

func receiptBillShowProgressEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.BillShowProgress, true)
}

func receiptCalShowDailyMinEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.CalShowDailyMin, true)
}

func receiptPulseShowTodayWeekEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.PulseShowTodayWeek, true)
}

func receiptPulseShowCurrentEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.PulseShowCurrent, true)
}

func receiptPulseShowTopEnabled(rc *ReceiptAutoConfig) bool {
	if rc == nil {
		return true
	}
	return receiptBoolOr(rc.PulseShowTop, true)
}

func receiptCooldownSec(rc *ReceiptAutoConfig) int {
	if rc == nil || rc.CooldownSec <= 0 || rc.CooldownSec == 60 || rc.CooldownSec == 300 {
		return receiptDefaultCooldown
	}
	return rc.CooldownSec
}

var receiptWallpaperExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true}

func listUserWallpapers(root string) []FileEntry {
	dir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	items := listFilesWithExt(dir, receiptWallpaperExts, nil)
	out := make([]FileEntry, 0, len(items))
	for _, it := range items {
		if strings.EqualFold(it.Name, receiptWallpaperFileName) || strings.EqualFold(it.Name, calendarWallpaperFileName) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func resolveRestoredWallpaperSettings(root string, prev *WallpaperSettings) WallpaperSettings {
	if prev == nil {
		return WallpaperSettings{Mode: 0}
	}
	cand := *prev
	if cand.Mode < 0 || cand.Mode > 2 {
		return WallpaperSettings{Mode: 0}
	}
	if cand.Mode == 2 && !cand.Rotate {
		dir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
		safe := sanitizeUploadFilename(cand.Name)
		if safe != "" && !strings.EqualFold(safe, receiptWallpaperFileName) && !strings.EqualFold(safe, calendarWallpaperFileName) && fileExists(filepath.Join(dir, safe)) {
			cand.Name = safe
			return cand
		}
		items := listUserWallpapers(root)
		if len(items) > 0 {
			cand.Name = items[0].Name
			return cand
		}
		return WallpaperSettings{Mode: 0}
	}
	return cand
}

func (a *App) getReceiptAutoStatus() ReceiptAutoStatus {
	cfg := a.getBoxConfig()
	a.mu.Lock()
	runMode := a.mode
	a.mu.Unlock()

	hasTmpl := fileExists(receiptTemplatePath(a.root))
	rc := cfg.ReceiptAuto
	curBook := pickCurrentReceiptBookWithProgress(a.root, ReadLegadoShelf(a.root))
	noteCount := len(extractReceiptNotesForBook(a.root, curBook.ID))

	st := ReceiptAutoStatus{
		Style:            receiptStyleCurrentBook,
		HasTemplate:      hasTmpl,
		CooldownSec:      receiptDefaultCooldown,
		ShowNote:         true,
		ShowEstRemain:    true,
		LeftMetric:       "today",
		RightMetric:      "book",
		BillPeriod:       "week",
		BillLimit:        5,
		BillShowExcerpt:  true,
		BillShowProgress: true,
		CalWeekStart:     "mon",
		CalShowDailyMin:  true,
		CalMaxBars:       2,
		PulseRange:         "16w",
		PulseShowTodayWeek: true,
		PulseShowCurrent:   true,
		PulseShowTop:       true,
		PulseTopMode:       "year",
		NoteCount:        noteCount,
		RunMode:          runMode,
	}
	if rc == nil {
		return st
	}
	st.Enabled = rc.Enabled
	st.Style = normalizeReceiptStyle(rc.Style)
	st.TemplateVersion = rc.TemplateVersion
	st.CooldownSec = receiptCooldownSec(rc)
	st.ShowNote = receiptShowNoteEnabled(rc)
	st.ShowEstRemain = receiptShowEstRemainEnabled(rc)
	st.LeftMetric = normalizeReceiptMetric(rc.LeftMetric, "today")
	st.RightMetric = normalizeReceiptMetric(rc.RightMetric, "book")
	st.BillPeriod = normalizeBillPeriod(rc.BillPeriod)
	st.BillLimit = normalizeBillLimit(rc.BillLimit)
	st.BillShowExcerpt = receiptBillShowExcerptEnabled(rc)
	st.BillShowProgress = receiptBillShowProgressEnabled(rc)
	st.CalWeekStart = normalizeCalWeekStart(rc.CalWeekStart)
	st.CalShowDailyMin = receiptCalShowDailyMinEnabled(rc)
	st.CalMaxBars = normalizeCalMaxBars(rc.CalMaxBars)
	st.PulseRange = normalizePulseRange(rc.PulseRange)
	st.PulseShowTodayWeek = receiptPulseShowTodayWeekEnabled(rc)
	st.PulseShowCurrent = receiptPulseShowCurrentEnabled(rc)
	st.PulseShowTop = receiptPulseShowTopEnabled(rc)
	st.PulseTopMode = normalizePulseTopMode(rc.PulseTopMode)
	st.PrevRunMode = rc.PrevRunMode
	st.TemplateWidth = rc.TemplateWidth
	st.TemplateHeight = rc.TemplateHeight
	st.TemplateFont = rc.TemplateFont
	st.LastRenderedAt = rc.LastRenderedAt
	st.LastNoteQuote = rc.LastNoteQuote
	st.LastError = rc.LastError
	if rc.Enabled {
		if reason := receiptPausedReasonForStyle(a.root, st.Style, hasTmpl); reason != "" {
			st.PausedReason = reason
		} else {
			st.Active = true
		}
	}
	return st
}

func parseSFNTFile(path string) (*sfnt.Font, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(path), ".ttc") {
		col, err := opentype.ParseCollection(b)
		if err != nil {
			return nil, err
		}
		if col.NumFonts() == 0 {
			return nil, errors.New("empty font collection")
		}
		return col.Font(0)
	}
	return opentype.Parse(b)
}

func pickReceiptKindleSerifFontPath(root string) string {
	sharedDir := filepath.Join(root, "fonts")
	items := listAllFonts(root)
	for _, re := range []*regexp.Regexp{receiptSerifPrimaryRe, receiptSerifSecondaryRe} {
		for _, it := range items {
			if re.MatchString(it.DisplayName) || re.MatchString(it.Name) {
				return filepath.Join(sharedDir, it.Name)
			}
		}
	}
	if len(items) > 0 {
		return filepath.Join(sharedDir, items[0].Name)
	}
	for _, sysPath := range []string{
		"/usr/java/lib/fonts/STSongMedium.ttf",
		"/usr/java/lib/fonts/Song_Regular.ttf",
		"/usr/java/lib/fonts/Code2000.ttf",
		"/System/Library/Fonts/Supplemental/Songti.ttc",
	} {
		if fileExists(sysPath) {
			return sysPath
		}
	}
	return ""
}

var (
	receiptTypewriterOnce sync.Once
	receiptTypewriterFont *sfnt.Font
	receiptTypewriterErr  error
)

func getReceiptTypewriterFont() (*sfnt.Font, error) {
	receiptTypewriterOnce.Do(func() {
		receiptTypewriterFont, receiptTypewriterErr = opentype.Parse(embeddedReceiptTypewriterTTF)
	})
	return receiptTypewriterFont, receiptTypewriterErr
}

func (a *App) loadReceiptSerifFontCached() *sfnt.Font {
	p := pickReceiptKindleSerifFontPath(a.root)
	if p == "" {
		return nil
	}
	sig := fileStatSig(p)
	if !sig.exists {
		return nil
	}
	a.receiptFontMu.Lock()
	if a.receiptSerifFont != nil && a.receiptSerifPath == p && a.receiptSerifSig == sig {
		serifFont := a.receiptSerifFont
		a.receiptSerifUsedAt = time.Now()
		a.receiptFontMu.Unlock()
		return serifFont
	}
	a.receiptFontMu.Unlock()

	if f, err := parseSFNTFile(p); err == nil {
		a.receiptFontMu.Lock()
		a.receiptSerifPath = p
		a.receiptSerifSig = sig
		a.receiptSerifFont = f
		a.receiptSerifUsedAt = time.Now()
		a.receiptFontMu.Unlock()
		return f
	}
	return nil
}

func (a *App) openReceiptFontSetCached() (*receiptFontSet, error) {
	twFont, err := getReceiptTypewriterFont()
	if err != nil {
		return nil, fmt.Errorf("解析内置打字机字体失败: %w", err)
	}
	serifFont := a.loadReceiptSerifFontCached()
	return &receiptFontSet{
		typewriter: twFont,
		serif:      serifFont,
		faces:      make(map[receiptFontKey]font.Face),
	}, nil
}

// openReceiptFontSetShared returns the shared font set with cached rasterizer faces.
// Callers must hold a.receiptRenderMu exclusively.
func (a *App) openReceiptFontSetShared() (*receiptFontSet, error) {
	twFont, err := getReceiptTypewriterFont()
	if err != nil {
		return nil, fmt.Errorf("解析内置打字机字体失败: %w", err)
	}
	serifFont := a.loadReceiptSerifFontCached()

	a.receiptFontMu.Lock()
	defer a.receiptFontMu.Unlock()
	if a.receiptFontSet != nil && a.receiptFontSet.typewriter == twFont && a.receiptFontSet.serif == serifFont {
		a.receiptSerifUsedAt = time.Now()
		return a.receiptFontSet, nil
	}
	if a.receiptFontSet != nil {
		a.receiptFontSet.destroy()
	}
	a.receiptFontSet = &receiptFontSet{
		typewriter: twFont,
		serif:      serifFont,
		faces:      make(map[receiptFontKey]font.Face),
		shared:     true,
	}
	a.receiptSerifUsedAt = time.Now()
	return a.receiptFontSet, nil
}

func (a *App) maybeEvictReceiptFontCache(now time.Time) {
	if !a.receiptRenderMu.TryLock() {
		return
	}
	defer a.receiptRenderMu.Unlock()
	a.evictReceiptFontCacheLocked(now, false)
}

func (a *App) evictReceiptCachesOnSleep() {
	a.receiptRenderMu.Lock()
	defer a.receiptRenderMu.Unlock()
	if !a.isDeviceSleeping() {
		return
	}
	a.evictReceiptFontCacheLocked(time.Now(), true)
}

func (a *App) evictReceiptFontCacheLocked(now time.Time, force bool) {
	var evict bool
	var staleFS *receiptFontSet
	a.receiptFontMu.Lock()
	hasFontCache := a.receiptSerifFont != nil || a.receiptFontSet != nil
	if hasFontCache && (force || (!a.receiptSerifUsedAt.IsZero() && now.Sub(a.receiptSerifUsedAt) >= receiptFontIdleEvictTTL)) {
		evict = true
		a.receiptSerifFont = nil
		a.receiptSerifPath = ""
		a.receiptSerifSig = fileSig{}
		a.receiptSerifUsedAt = time.Time{}
		staleFS = a.receiptFontSet
		a.receiptFontSet = nil
	}
	a.receiptFontMu.Unlock()

	if staleFS != nil {
		staleFS.destroy()
	}

	var hadAutoCache bool
	if evict || force {
		a.receiptAutoMu.Lock()
		hadAutoCache = a.receiptStateSig != "" || a.receiptStateBook.ID != "" || len(a.receiptPNGData) > 0 || a.receiptPNGSig.exists
		if evict || (force && hadAutoCache) {
			a.receiptStateSig = ""
			a.receiptStateBook = ShelfBook{}
			a.receiptStateStats = ReadingStatsResponse{}
			a.receiptPNGData = nil
			a.receiptPNGSig = fileSig{}
		}
		a.receiptAutoMu.Unlock()
	}

	if evict || (force && hadAutoCache) {
		evictReceiptPaperCardCache()
		debug.FreeOSMemory()
	}
}

func (a *App) cleanupReceiptRawCache() {
	a.receiptRenderMu.Lock()
	defer a.receiptRenderMu.Unlock()
	a.cleanupReceiptRawCacheLocked()
}

func (a *App) cleanupReceiptRawCacheLocked() {
	_ = os.Remove(receiptBaseCachePath(a.root))
	_ = os.Remove(receiptTmplCachePath(a.root))
	a.receiptAutoMu.Lock()
	a.receiptTmplKey = ""
	a.receiptBaseKey = ""
	a.receiptAutoMu.Unlock()
}

func (fs *receiptFontSet) close() {
	if fs == nil || fs.shared {
		return
	}
	fs.destroy()
}

func (fs *receiptFontSet) destroy() {
	if fs == nil {
		return
	}
	for _, f := range fs.faces {
		_ = f.Close()
	}
	fs.faces = nil
	fs.typewriter = nil
	fs.serif = nil
	fs.shared = false
}

func (fs *receiptFontSet) face(useTypewriter bool, px int) font.Face {
	if px < 6 {
		px = 6
	}
	if useTypewriter || fs.serif == nil {
		useTypewriter = true
	}
	key := receiptFontKey{stamp: useTypewriter, size: px}
	if f, ok := fs.faces[key]; ok {
		return f
	}
	src := fs.serif
	if useTypewriter || src == nil {
		src = fs.typewriter
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    float64(px),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		if src != fs.typewriter {
			if tf, err2 := opentype.NewFace(fs.typewriter, &opentype.FaceOptions{
				Size:    float64(px),
				DPI:     72,
				Hinting: font.HintingFull,
			}); err2 == nil {
				fs.faces[key] = tf
				return tf
			}
		}
		return nil
	}
	fs.faces[key] = f
	return f
}

func (fs *receiptFontSet) hasGlyph(f *sfnt.Font, r rune) bool {
	if f == nil {
		return false
	}
	idx, err := f.GlyphIndex(&fs.sfntBuf, r)
	return err == nil && idx != 0
}

func (fs *receiptFontSet) useTypewriterForRune(r rune, stampMode bool) bool {
	if fs.serif == nil {
		return true
	}
	if stampMode && r >= 0x20 && r <= 0x7E && fs.hasGlyph(fs.typewriter, r) {
		return true
	}
	if fs.hasGlyph(fs.serif, r) {
		return false
	}
	return fs.hasGlyph(fs.typewriter, r)
}

func (fs *receiptFontSet) measureWidth(text string, px int, stampMode bool) float64 {
	if text == "" {
		return 0
	}
	var total fixed.Int26_6
	start := 0
	prevUseTW := false
	for idx, r := range text {
		useTW := fs.useTypewriterForRune(r, stampMode)
		if idx == 0 {
			prevUseTW = useTW
			continue
		}
		if useTW != prevUseTW {
			if f := fs.face(prevUseTW, px); f != nil {
				total += font.MeasureString(f, text[start:idx])
			}
			start = idx
			prevUseTW = useTW
		}
	}
	if f := fs.face(prevUseTW, px); f != nil {
		total += font.MeasureString(f, text[start:])
	}
	return float64(total) / 64.0
}

func (fs *receiptFontSet) drawText(dst *image.Gray, text string, x, baseline, px int, shade uint8, stampMode, bold bool, align string) {
	if text == "" || dst == nil {
		return
	}
	startX := x
	if align == "right" || align == "center" {
		w := fs.measureWidth(text, px, stampMode)
		if align == "right" {
			startX -= int(math.Round(w))
		} else {
			startX -= int(math.Round(w / 2.0))
		}
	}

	d := font.Drawer{
		Dst: dst,
		Src: image.NewUniform(color.Gray{Y: shade}),
	}

	drawPass := func(offsetX int) {
		d.Dot = fixed.Point26_6{
			X: fixed.I(startX + offsetX),
			Y: fixed.I(baseline),
		}
		segStart := 0
		prevUseTW := false
		for idx, r := range text {
			useTW := fs.useTypewriterForRune(r, stampMode)
			if idx == 0 {
				prevUseTW = useTW
				continue
			}
			if useTW != prevUseTW {
				if f := fs.face(prevUseTW, px); f != nil {
					d.Face = f
					d.DrawString(text[segStart:idx])
				}
				segStart = idx
				prevUseTW = useTW
			}
		}
		if f := fs.face(prevUseTW, px); f != nil {
			d.Face = f
			d.DrawString(text[segStart:])
		}
	}

	drawPass(0)
	if bold && px >= 20 {
		drawPass(1)
	}
}

func isReceiptKinHead(r rune) bool {
	switch r {
	case '）', ')', '》', '」', '』', '】', '〕', '〉', ']', '｝', '}',
		'.', ',', '，', '。', '、', '；', ';', '：', ':', '！', '!', '？', '?',
		'…', '—', '·', '～', '~':
		return true
	default:
		return false
	}
}

func isReceiptKinTail(r rune) bool {
	switch r {
	case '（', '(', '《', '「', '『', '【', '〔', '〈', '[', '｛', '{':
		return true
	default:
		return false
	}
}

func wrapReceiptTextGo(text string, maxW float64, maxLines int, measure func(string) float64) []string {
	clean := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", " "), "\n", " ")
	clean = strings.ReplaceAll(clean, "\r", " ")
	chars := []rune(clean)
	var lines []string
	var line []rune

	for i := 0; i < len(chars); i++ {
		ch := chars[i]
		test := append(line, ch)
		if len(line) > 0 && measure(string(test)) > maxW {
			nextLine := []rune{ch}
			if len(line) > 1 {
				if isReceiptKinHead(ch) {
					moved := line[len(line)-1]
					line = line[:len(line)-1]
					nextLine = []rune{moved, ch}
					if len(line) > 1 && isReceiptKinTail(line[len(line)-1]) {
						moved2 := line[len(line)-1]
						line = line[:len(line)-1]
						nextLine = append([]rune{moved2}, nextLine...)
					}
				} else if isReceiptKinTail(line[len(line)-1]) {
					moved := line[len(line)-1]
					line = line[:len(line)-1]
					nextLine = []rune{moved, ch}
				}
			}
			lines = append(lines, string(line))
			line = nextLine
			if maxLines > 0 && len(lines) >= maxLines {
				lastArr := []rune(lines[len(lines)-1])
				for len(lastArr) > 1 && measure(string(lastArr)+"…") > maxW {
					lastArr = lastArr[:len(lastArr)-1]
				}
				lines[len(lines)-1] = string(lastArr) + "…"
				return lines
			}
		} else {
			line = test
		}
	}
	if len(line) > 0 {
		lines = append(lines, string(line))
	}
	return lines
}

func pickCurrentReceiptBook(books []ShelfBook) ShelfBook {
	if len(books) == 0 {
		return ShelfBook{Name: "暂无在读书籍"}
	}
	cp := append([]ShelfBook(nil), books...)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].LastOpened != cp[j].LastOpened {
			return cp[i].LastOpened > cp[j].LastOpened
		}
		if cp[i].Pinned != cp[j].Pinned {
			return cp[i].Pinned
		}
		return cp[i].Name < cp[j].Name
	})
	return cp[0]
}

func findNewestProgressBook(root string) (string, int64, string) {
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	entries, err := os.ReadDir(progressDir)
	if err != nil {
		return "", 0, ""
	}
	var bestStem string
	var bestSize int64
	var bestMod int64
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".annotations.json") || !strings.HasSuffix(name, ".json") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		modNano := info.ModTime().UnixNano()
		if modNano > bestMod || (modNano == bestMod && name > bestStem+".json") {
			bestStem = strings.TrimSuffix(name, ".json")
			bestSize = info.Size()
			bestMod = modNano
		}
	}
	if bestStem == "" {
		return "", 0, ""
	}
	return bestStem, bestMod, fmt.Sprintf("%s:%d:%d", bestStem, bestSize, bestMod)
}

func pickCurrentReceiptBookWithProgress(root string, books []ShelfBook) ShelfBook {
	top := pickCurrentReceiptBook(books)
	if len(books) <= 1 {
		return top
	}
	shelfSig := fileStatSig(filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json"))
	progStem, progModNano, _ := findNewestProgressBook(root)
	if progStem != "" && progModNano > shelfSig.modUnixNano {
		for _, b := range books {
			if b.progressID() == progStem {
				return b
			}
		}
	}
	return top
}

// detectCurrentReceiptBookID determines the active receipt book ID using only
// kindle-shelf.json and progress mtimes, skipping per-book progress/annotation/EPUB reads.
func detectCurrentReceiptBookID(root string) (string, bool) {
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	shelfSig := fileStatSig(shelfPath)
	b, err := os.ReadFile(shelfPath)
	if err != nil {
		return "", false
	}
	var raw []rawShelfEntry
	if err := json.Unmarshal(b, &raw); err != nil || len(raw) == 0 {
		return "", false
	}
	if len(raw) > 1 {
		progStem, progModNano, _ := findNewestProgressBook(root)
		if progStem != "" && progModNano > shelfSig.modUnixNano {
			for _, e := range raw {
				if e.progressID() == progStem {
					return e.ID, e.ID != ""
				}
			}
		}
	}
	bestIdx := 0
	tie := false
	for i := 1; i < len(raw); i++ {
		if raw[i].LastOpened > raw[bestIdx].LastOpened {
			bestIdx = i
			tie = false
		} else if raw[i].LastOpened == raw[bestIdx].LastOpened {
			tie = true
		}
	}
	if tie {
		return "", false
	}
	return raw[bestIdx].ID, raw[bestIdx].ID != ""
}

var receiptSpaceRe = regexp.MustCompile(`\s+`)

func compactReceiptSpace(s string) string {
	return strings.TrimSpace(receiptSpaceRe.ReplaceAllString(s, " "))
}

func extractReceiptNotesForBook(root, bookID string) []receiptNotePair {
	if strings.TrimSpace(bookID) == "" {
		return nil
	}
	res, err := ReadBookAnnotations(root, bookID)
	if err != nil {
		return nil
	}
	out := make([]receiptNotePair, 0, len(res.Items))
	for _, it := range res.Items {
		if it.Kind == "bookmark" {
			continue
		}
		quote := compactReceiptSpace(it.Quote)
		note := compactReceiptSpace(it.Note)
		if len([]rune(quote)) < 2 && len([]rune(note)) < 2 {
			continue
		}
		out = append(out, receiptNotePair{Quote: quote, Note: note})
	}
	return out
}

func clampGrayByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func fillGrayRect(dst *image.Gray, x, y, w, h int, shade uint8) {
	if dst == nil || w <= 0 || h <= 0 {
		return
	}
	r := image.Rect(x, y, x+w, y+h).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	for py := r.Min.Y; py < r.Max.Y; py++ {
		off := (py-dst.Rect.Min.Y)*dst.Stride + (r.Min.X - dst.Rect.Min.X)
		for px := 0; px < r.Dx(); px++ {
			dst.Pix[off+px] = shade
		}
	}
}

func roundedRectCoverage(px, py, x, y, w, h, rad float64) float64 {
	if rad <= 0 {
		if px >= x && px < x+w && py >= y && py < y+h {
			return 1
		}
		return 0
	}
	if rad > w/2 {
		rad = w / 2
	}
	if rad > h/2 {
		rad = h / 2
	}
	cx := px + 0.5
	cy := py + 0.5
	qx := math.Abs(cx-(x+w/2)) - (w/2 - rad)
	qy := math.Abs(cy-(y+h/2)) - (h/2 - rad)
	sd := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
	if sd <= -0.5 {
		return 1
	}
	if sd >= 0.5 {
		return 0
	}
	return 0.5 - sd
}

func fillRoundedGrayRect(dst *image.Gray, x, y, w, h, radius int, shade uint8) {
	r := image.Rect(x, y, x+w, y+h).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	fx, fy, fw, fh, fr := float64(x), float64(y), float64(w), float64(h), float64(radius)
	for py := r.Min.Y; py < r.Max.Y; py++ {
		off := (py-dst.Rect.Min.Y)*dst.Stride + (r.Min.X - dst.Rect.Min.X)
		for px := r.Min.X; px < r.Max.X; px++ {
			cov := roundedRectCoverage(float64(px), float64(py), fx, fy, fw, fh, fr)
			if cov <= 0 {
				continue
			}
			i := off + (px - r.Min.X)
			if cov >= 1 {
				dst.Pix[i] = shade
			} else {
				dst.Pix[i] = uint8(math.Round(float64(shade)*cov + float64(dst.Pix[i])*(1-cov)))
			}
		}
	}
}

func strokeRoundedGrayRect(dst *image.Gray, x, y, w, h, radius int, strokeW float64, shade uint8) {
	if strokeW < 1 {
		strokeW = 1
	}
	pad := int(math.Ceil(strokeW)) + 1
	r := image.Rect(x-pad, y-pad, x+w+pad, y+h+pad).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	fx, fy, fw, fh, fr := float64(x), float64(y), float64(w), float64(h), float64(radius)
	if fr > fw/2 {
		fr = fw / 2
	}
	if fr > fh/2 {
		fr = fh / 2
	}
	halfW := strokeW / 2.0
	for py := r.Min.Y; py < r.Max.Y; py++ {
		off := (py-dst.Rect.Min.Y)*dst.Stride + (r.Min.X - dst.Rect.Min.X)
		for px := r.Min.X; px < r.Max.X; px++ {
			cx := float64(px) + 0.5
			cy := float64(py) + 0.5
			qx := math.Abs(cx-(fx+fw/2)) - (fw/2 - fr)
			qy := math.Abs(cy-(fy+fh/2)) - (fh/2 - fr)
			sd := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - fr
			dist := math.Abs(sd) - halfW
			if dist >= 0.5 {
				continue
			}
			cov := 1.0
			if dist > -0.5 {
				cov = 0.5 - dist
			}
			i := off + (px - r.Min.X)
			dst.Pix[i] = uint8(math.Round(float64(shade)*cov + float64(dst.Pix[i])*(1-cov)))
		}
	}
}

func aspectFillCropBounds(srcW, srcH, dstW, dstH int) image.Rectangle {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return image.Rect(0, 0, srcW, srcH)
	}
	ir := float64(srcW) / float64(srcH)
	cr := float64(dstW) / float64(dstH)
	if ir > cr {
		cropW := int(math.Round(float64(srcH) * cr))
		if cropW < 1 {
			cropW = 1
		}
		if cropW > srcW {
			cropW = srcW
		}
		x0 := (srcW - cropW) / 2
		return image.Rect(x0, 0, x0+cropW, srcH)
	}
	cropH := int(math.Round(float64(srcW) / cr))
	if cropH < 1 {
		cropH = 1
	}
	if cropH > srcH {
		cropH = srcH
	}
	y0 := (srcH - cropH) / 2
	return image.Rect(0, y0, srcW, y0+cropH)
}

func scaleAspectFillRGBA(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	crop := aspectFillCropBounds(sb.Dx(), sb.Dy(), dstW, dstH)
	crop = crop.Add(sb.Min)
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, crop, xdraw.Src, nil)
	return dst
}

func boxBlurGray(img *image.Gray, radius int) {
	if img == nil || radius <= 0 {
		return
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	tmp := make([]uint8, w*h)

	// Horizontal pass
	for y := 0; y < h; y++ {
		row := y * img.Stride
		for x := 0; x < w; x++ {
			sum := 0
			cnt := 0
			for dx := -radius; dx <= radius; dx++ {
				nx := x + dx
				if nx >= 0 && nx < w {
					sum += int(img.Pix[row+nx])
					cnt++
				}
			}
			tmp[y*w+x] = uint8(sum / cnt)
		}
	}
	// Vertical pass
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sum := 0
			cnt := 0
			for dy := -radius; dy <= radius; dy++ {
				ny := y + dy
				if ny >= 0 && ny < h {
					sum += int(tmp[ny*w+x])
					cnt++
				}
			}
			img.Pix[y*img.Stride+x] = uint8(sum / cnt)
		}
	}
}

func upsampleBilinearGray(small *image.Gray, dst *image.Gray) {
	sw, sh := small.Rect.Dx(), small.Rect.Dy()
	dw, dh := dst.Rect.Dx(), dst.Rect.Dy()
	if sw <= 1 || sh <= 1 {
		return
	}
	scaleX := float64(sw-1) / float64(maxInt(1, dw-1))
	scaleY := float64(sh-1) / float64(maxInt(1, dh-1))
	for y := 0; y < dh; y++ {
		fy := float64(y) * scaleY
		y0 := int(fy)
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		wy := fy - float64(y0)
		row0 := y0 * small.Stride
		row1 := y1 * small.Stride
		dstRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			fx := float64(x) * scaleX
			x0 := int(fx)
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			wx := fx - float64(x0)
			p00 := float64(small.Pix[row0+x0])
			p10 := float64(small.Pix[row0+x1])
			p01 := float64(small.Pix[row1+x0])
			p11 := float64(small.Pix[row1+x1])
			top := p00*(1-wx) + p10*wx
			bot := p01*(1-wx) + p11*wx
			val := top*(1-wy) + bot*wy
			// Apply rgba(18, 18, 18, 0.34) darken overlay.
			dst.Pix[dstRow+x] = clampGrayByte(val*0.66 + 18.0*0.34)
		}
	}
}

func drawBlurredGrayBackdropGo(dst *image.Gray, coverImg image.Image) {
	W, H := dst.Rect.Dx(), dst.Rect.Dy()
	if coverImg == nil || coverImg.Bounds().Empty() {
		half := float64(H) / 2.0
		for y := 0; y < H; y++ {
			var v uint8
			if float64(y) <= half {
				t := float64(y) / math.Max(1.0, half)
				v = clampGrayByte(31.0 + (46.0-31.0)*t)
			} else {
				t := (float64(y) - half) / math.Max(1.0, float64(H)-half)
				v = clampGrayByte(46.0 + (29.0-46.0)*t)
			}
			row := y * dst.Stride
			for x := 0; x < W; x++ {
				dst.Pix[row+x] = v
			}
		}
		return
	}

	dw := maxInt(48, int(math.Round(float64(W)/12.0)))
	dh := maxInt(64, int(math.Round(float64(H)/12.0)))
	smallRGBA := scaleAspectFillRGBA(coverImg, dw, dh)
	smallGray := image.NewGray(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sRow := y * smallRGBA.Stride
		dRow := y * smallGray.Stride
		for x := 0; x < dw; x++ {
			p := smallRGBA.Pix[sRow+x*4:]
			lum := 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
			smallGray.Pix[dRow+x] = clampGrayByte(18.0 + lum*0.42)
		}
	}
	boxBlurGray(smallGray, 2)
	boxBlurGray(smallGray, 2)
	upsampleBilinearGray(smallGray, dst)
}

func drawGrayscaleCoverGo(dst *image.Gray, coverImg image.Image, x, y, w, h, radius int, book ShelfBook, fs *receiptFontSet, s float64) {
	if coverImg != nil && !coverImg.Bounds().Empty() && w > 0 && h > 0 {
		scaled := scaleAspectFillRGBA(coverImg, w, h)
		fx, fy, fw, fh, fr := float64(x), float64(y), float64(w), float64(h), float64(radius)
		for py := 0; py < h; py++ {
			dy := y + py
			if dy < 0 || dy >= dst.Rect.Dy() {
				continue
			}
			sRow := py * scaled.Stride
			dRow := dy * dst.Stride
			for px := 0; px < w; px++ {
				dx := x + px
				if dx < 0 || dx >= dst.Rect.Dx() {
					continue
				}
				cov := roundedRectCoverage(float64(dx), float64(dy), fx, fy, fw, fh, fr)
				if cov <= 0 {
					continue
				}
				p := scaled.Pix[sRow+px*4:]
				lum := 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
				lum = math.Max(0, math.Min(255, math.Round((lum-128.0)*1.12+128.0)))
				if cov >= 1 {
					dst.Pix[dRow+dx] = uint8(lum)
				} else {
					dst.Pix[dRow+dx] = clampGrayByte(lum*cov + float64(dst.Pix[dRow+dx])*(1-cov))
				}
			}
		}
	} else {
		fillRoundedGrayRect(dst, x, y, w, h, radius, 0xF2)
		spineX := x + int(math.Round(20.0*s))
		spineTop := y + int(math.Round(16.0*s))
		spineH := h - int(math.Round(32.0*s))
		spineW := maxInt(1, int(math.Round(1.5*s)))
		fillGrayRect(dst, spineX, spineTop, spineW, spineH, 0xCF)

		title := book.Name
		if title == "" {
			title = "暂无书名"
		}
		titleSize := int(math.Round(28.0 * s))
		maxTextW := float64(w) - math.Round(52.0*s)
		cLines := wrapReceiptTextGo(title, maxTextW, 5, func(t string) float64 {
			return fs.measureWidth(t, titleSize, false)
		})
		for idx, ln := range cLines {
			fs.drawText(dst, ln, x+int(math.Round(32.0*s)), y+int(math.Round(64.0*s))+idx*int(math.Round(38.0*s)), titleSize, 0x18, false, true, "left")
		}
		if book.Author != "" {
			aSize := int(math.Round(18.0 * s))
			aLines := wrapReceiptTextGo(book.Author, maxTextW, 1, func(t string) float64 {
				return fs.measureWidth(t, aSize, false)
			})
			if len(aLines) > 0 {
				fs.drawText(dst, aLines[0], x+int(math.Round(32.0*s)), y+h-int(math.Round(28.0*s)), aSize, 0x66, false, false, "left")
			}
		}
	}
	strokeRoundedGrayRect(dst, x, y, w, h, radius, math.Max(1.0, 1.5*s), 0xC8)
}

type receiptLayoutResult struct {
	eyeFontSize    int
	titleSize      int
	titleLH        int
	titleLines     []string
	authorSize     int
	authorLine     string
	noteSize       int
	noteLH         int
	noteLines      []string
	noteExtraLines []string
	noteExtraLH    int
	totalH         int
}

func layoutRightBookBlockGo(fs *receiptFontSet, book ShelfBook, noteObj *receiptNotePair, showNote bool, rightW, maxH int, s float64) receiptLayoutResult {
	eyeSize := int(math.Round(21.0 * s))
	titleSize := int(math.Round(42.0 * s))
	var titleLines []string
	bookTitle := book.Name
	if bookTitle == "" {
		bookTitle = "暂无在读书籍"
	}
	rawLen := len([]rune(bookTitle))
	for _, cand := range []int{42, 36, 32, 28} {
		titleSize = int(math.Round(float64(cand) * s))
		lines := wrapReceiptTextGo(bookTitle, float64(rightW), 2, func(t string) float64 {
			return fs.measureWidth(t, titleSize, false)
		})
		titleLines = lines
		lastLen := 0
		if len(lines) > 0 {
			lastLen = len([]rune(lines[len(lines)-1]))
		}
		line1Clipped := len(lines) >= 2 && strings.HasSuffix(lines[1], "…")
		if len(lines) <= 2 && (rawLen <= 12 || !line1Clipped) && (len(lines) == 1 || lastLen > 2) {
			break
		}
	}
	titleLH := int(math.Round(float64(titleSize) * 1.24))

	authorText := strings.TrimSpace(book.Author)
	authorSize := int(math.Round(20.0 * s))
	authorLine := ""
	if authorText != "" {
		aLines := wrapReceiptTextGo(authorText, float64(rightW), 1, func(t string) float64 {
			return fs.measureWidth(t, authorSize, true)
		})
		if len(aLines) > 0 {
			authorLine = aLines[0]
		}
	}

	var noteLines []string
	var noteExtraLines []string
	noteSize := int(math.Round(21.0 * s))
	noteLH := int(math.Round(31.0 * s))
	noteExtraLH := int(math.Round(26.0 * s))

	if showNote && noteObj != nil {
		quote := noteObj.Quote
		note := noteObj.Note
		mainText := note
		if quote != "" {
			mainText = "“" + quote + "”"
		}
		secondary := ""
		if quote != "" && note != "" {
			secondary = "注：" + note
		}

		usedHeaderH := eyeSize + int(math.Round(14.0*s)) + len(titleLines)*titleLH
		if authorLine != "" {
			usedHeaderH += int(math.Round(34.0 * s))
		} else {
			usedHeaderH += int(math.Round(10.0 * s))
		}
		usedHeaderH += int(math.Round(26.0 * s))

		availNoteH := maxInt(int(math.Round(70.0*s)), maxH-usedHeaderH)
		maxMainLines := 5
		if secondary != "" {
			maxMainLines = 3
		}

		for _, sz := range []int{21, 19, 17} {
			noteSize = int(math.Round(float64(sz) * s))
			noteLH = int(math.Round(float64(noteSize) * 1.46))
			candLines := wrapReceiptTextGo(mainText, float64(rightW), maxMainLines, func(t string) float64 {
				return fs.measureWidth(t, noteSize, false)
			})
			var secLines []string
			if secondary != "" {
				secSz := int(math.Round(float64(noteSize) * 0.9))
				secLines = wrapReceiptTextGo(secondary, float64(rightW), 2, func(t string) float64 {
					return fs.measureWidth(t, secSz, false)
				})
			}
			secLH := int(math.Round(float64(noteSize) * 1.32))
			needH := len(candLines) * noteLH
			if len(secLines) > 0 {
				needH += int(math.Round(6.0*s)) + len(secLines)*secLH
			}
			noteLines = candLines
			noteExtraLines = secLines
			noteExtraLH = secLH
			if needH <= availNoteH || sz == 17 {
				break
			}
		}

		maxAllowedMainH := availNoteH
		if len(noteExtraLines) > 0 {
			maxAllowedMainH -= len(noteExtraLines)*noteExtraLH + int(math.Round(8.0*s))
		}
		for len(noteLines) > 1 && len(noteLines)*noteLH > maxAllowedMainH {
			noteLines = noteLines[:len(noteLines)-1]
			lastArr := []rune(noteLines[len(noteLines)-1])
			if len(lastArr) > 0 && lastArr[len(lastArr)-1] != '…' {
				if len(lastArr) > 1 {
					lastArr = lastArr[:len(lastArr)-1]
				}
				noteLines[len(noteLines)-1] = string(lastArr) + "…"
			}
		}
	}

	totalH := eyeSize + int(math.Round(14.0*s)) + len(titleLines)*titleLH
	if authorLine != "" {
		totalH += int(math.Round(34.0 * s))
	}
	if len(noteLines) > 0 {
		totalH += int(math.Round(28.0*s)) + len(noteLines)*noteLH
		if len(noteExtraLines) > 0 {
			totalH += int(math.Round(6.0*s)) + len(noteExtraLines)*noteExtraLH
		}
	}

	return receiptLayoutResult{
		eyeFontSize:    eyeSize,
		titleSize:      titleSize,
		titleLH:        titleLH,
		titleLines:     titleLines,
		authorSize:     authorSize,
		authorLine:     authorLine,
		noteSize:       noteSize,
		noteLH:         noteLH,
		noteLines:      noteLines,
		noteExtraLines: noteExtraLines,
		noteExtraLH:    noteExtraLH,
		totalH:         totalH,
	}
}

type durationSeg struct {
	text string
	num  bool
}

func getDurationSegmentsGo(sec int64) []durationSeg {
	if sec <= 0 {
		return []durationSeg{{text: "0", num: true}, {text: " 分钟", num: false}}
	}
	if sec < 60 {
		return []durationSeg{{text: fmt.Sprintf("%d", sec), num: true}, {text: " 秒", num: false}}
	}
	totalMin := sec / 60
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 {
		if m > 0 {
			return []durationSeg{
				{text: fmt.Sprintf("%d", h), num: true},
				{text: " 小时 ", num: false},
				{text: fmt.Sprintf("%d", m), num: true},
				{text: " 分", num: false},
			}
		}
		return []durationSeg{{text: fmt.Sprintf("%d", h), num: true}, {text: " 小时", num: false}}
	}
	return []durationSeg{{text: fmt.Sprintf("%d", m), num: true}, {text: " 分钟", num: false}}
}

func drawReceiptDurationValueGo(dst *image.Gray, fs *receiptFontSet, sec int64, x, baseline, maxW int, s float64) {
	drawReceiptDurationValueSizedGo(dst, fs, sec, x, baseline, maxW, int(math.Round(48.0*s)), int(math.Round(28.0*s)), s)
}

func drawReceiptDurationValueSizedGo(dst *image.Gray, fs *receiptFontSet, sec int64, x, baseline, maxW, baseNumPx, minNumPx int, s float64) {
	segs := getDurationSegmentsGo(sec)
	numSize := baseNumPx
	unitSize := int(math.Round(float64(numSize) * 0.56))
	minNumSize := minNumPx

	measureTotal := func(ns, us int) float64 {
		var total float64
		for _, seg := range segs {
			if seg.num {
				total += fs.measureWidth(seg.text, ns, true)
			} else {
				total += fs.measureWidth(seg.text, us, false)
			}
		}
		return total
	}

	step := maxInt(2, int(math.Round(2.0*s)))
	for measureTotal(numSize, unitSize) > float64(maxW) && numSize > minNumSize {
		numSize -= step
		unitSize = int(math.Round(float64(numSize) * 0.56))
	}

	curX := float64(x)
	for _, seg := range segs {
		if seg.num {
			fs.drawText(dst, seg.text, int(math.Round(curX)), baseline, numSize, 0x0D, true, false, "left")
			curX += fs.measureWidth(seg.text, numSize, true)
		} else {
			fs.drawText(dst, seg.text, int(math.Round(curX)), baseline, unitSize, 0x0D, false, true, "left")
			curX += fs.measureWidth(seg.text, unitSize, false)
		}
	}
}

func fmtCompactDurationGo(sec int64) string {
	totalMin := sec / 60
	if totalMin < 1 {
		totalMin = 1
	}
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("%d 小时 %d 分", h, m)
		}
		return fmt.Sprintf("%d 小时", h)
	}
	return fmt.Sprintf("%d 分钟", m)
}

func computeReceiptBarcodeBars(seedStr string, x, w int) [][2]int {
	var hval uint32 = 2166136261
	for _, code := range utf16.Encode([]rune(seedStr)) {
		hval ^= uint32(code)
		hval *= 16777619
	}
	state := hval
	if state == 0 {
		state = 135792468
	}
	nextRand := func() float64 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return float64(state) / 4294967296.0
	}

	modules := make([]int, 0, 108)
	modules = append(modules, 2, 1, 1, 2, 1, 4) // start guard
	for i := 0; i < 48; i++ {
		bar := 1 + int(math.Floor(nextRand()*3.6))
		sp := 1 + int(math.Floor(nextRand()*2.8))
		modules = append(modules, bar, sp)
	}
	modules = append(modules, 2, 3, 1, 1, 1, 2) // stop guard

	totalUnits := 0
	for _, m := range modules {
		totalUnits += m
	}
	unitPx := float64(w) / float64(totalUnits)
	acc := 0
	bars := make([][2]int, 0, len(modules)/2+1)
	for i, m := range modules {
		nextAcc := acc + m
		if i%2 == 0 {
			bx := int(math.Round(float64(x) + float64(acc)*unitPx))
			bxEnd := int(math.Round(float64(x) + float64(nextAcc)*unitPx))
			bw := maxInt(1, bxEnd-bx)
			bars = append(bars, [2]int{bx, bw})
		}
		acc = nextAcc
	}
	return bars
}

func drawReceiptBarcodeGo(dst *image.Gray, x, y, w, h int, seedStr string) {
	for _, b := range computeReceiptBarcodeBars(seedStr, x, w) {
		fillGrayRect(dst, b[0], y, b[1], h, 0x0D)
	}
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

func readImageFileDimensions(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	pw, ph := normalizePortraitSize(cfg.Width, cfg.Height)
	return pw, ph, nil
}

func readRawTemplateCache(path string) ([]byte, int, int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(b) < 12 || string(b[:4]) != "LBRT" {
		return nil, 0, 0, errors.New("invalid raw template magic")
	}
	W := int(binary.BigEndian.Uint32(b[4:8]))
	H := int(binary.BigEndian.Uint32(b[8:12]))
	if W < 400 || H < 400 || W > 3000 || H > 4000 || len(b) != 12+W*H*2 {
		return nil, 0, 0, errors.New("invalid raw template size")
	}
	return b[12:], W, H, nil
}

func encodeRawTemplate(tmpl image.Image) ([]byte, int, int, error) {
	tb := tmpl.Bounds()
	W, H := normalizePortraitSize(tb.Dx(), tb.Dy())
	if W < 400 || H < 400 || W > 3000 || H > 4000 {
		return nil, 0, 0, fmt.Errorf("小票模板尺寸异常: %dx%d", tb.Dx(), tb.Dy())
	}
	if tb.Dx() != W || tb.Dy() != H {
		scaled := image.NewNRGBA(image.Rect(0, 0, W, H))
		xdraw.BiLinear.Scale(scaled, scaled.Bounds(), tmpl, tb, xdraw.Src, nil)
		tmpl = scaled
		tb = tmpl.Bounds()
	}
	buf := make([]byte, 12+W*H*2)
	copy(buf[:4], "LBRT")
	binary.BigEndian.PutUint32(buf[4:8], uint32(W))
	binary.BigEndian.PutUint32(buf[8:12], uint32(H))
	pix := buf[12:]

	if nrgba, ok := tmpl.(*image.NRGBA); ok {
		for y := 0; y < H; y++ {
			sRow := (y + tb.Min.Y - nrgba.Rect.Min.Y) * nrgba.Stride
			dRow := y * W * 2
			for x := 0; x < W; x++ {
				si := sRow + (x+tb.Min.X-nrgba.Rect.Min.X)*4
				di := dRow + x*2
				a := nrgba.Pix[si+3]
				if a == 0 {
					continue
				}
				lum := (299*uint32(nrgba.Pix[si]) + 587*uint32(nrgba.Pix[si+1]) + 114*uint32(nrgba.Pix[si+2]) + 500) / 1000
				pix[di] = uint8(lum)
				pix[di+1] = a
			}
		}
		return buf, W, H, nil
	}

	for y := 0; y < H; y++ {
		dRow := y * W * 2
		for x := 0; x < W; x++ {
			nc := color.NRGBAModel.Convert(tmpl.At(tb.Min.X+x, tb.Min.Y+y)).(color.NRGBA)
			if nc.A == 0 {
				continue
			}
			di := dRow + x*2
			lum := (299*uint32(nc.R) + 587*uint32(nc.G) + 114*uint32(nc.B) + 500) / 1000
			pix[di] = uint8(lum)
			pix[di+1] = nc.A
		}
	}
	return buf, W, H, nil
}

func compositeRawTemplateOverGray(dst *image.Gray, rawPairs []byte, W, H int) {
	if dst == nil || len(rawPairs) < W*H*2 {
		return
	}
	for y := 0; y < H; y++ {
		sRow := y * W * 2
		dRow := y * dst.Stride
		for x := 0; x < W; x++ {
			di := sRow + x*2
			a := uint32(rawPairs[di+1])
			if a == 0 {
				continue
			}
			srcLum := uint32(rawPairs[di])
			if a == 255 {
				dst.Pix[dRow+x] = uint8(srcLum)
			} else {
				dstLum := uint32(dst.Pix[dRow+x])
				dst.Pix[dRow+x] = uint8((srcLum*a + dstLum*(255-a) + 127) / 255)
			}
		}
	}
}

func readRawGrayBase(path string, W, H int) (*image.Gray, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || string(b[:4]) != "LBRB" {
		return nil, errors.New("invalid raw base magic")
	}
	rw := int(binary.BigEndian.Uint32(b[4:8]))
	rh := int(binary.BigEndian.Uint32(b[8:12]))
	if rw != W || rh != H || len(b) != 12+W*H {
		return nil, errors.New("raw base dimension mismatch")
	}
	img := image.NewGray(image.Rect(0, 0, W, H))
	copy(img.Pix, b[12:])
	return img, nil
}

func writeRawGrayBase(path string, img *image.Gray) error {
	if img == nil {
		return errors.New("nil base image")
	}
	W, H := img.Rect.Dx(), img.Rect.Dy()
	buf := make([]byte, 12+W*H)
	copy(buf[:4], "LBRB")
	binary.BigEndian.PutUint32(buf[4:8], uint32(W))
	binary.BigEndian.PutUint32(buf[8:12], uint32(H))
	if img.Stride == W {
		copy(buf[12:], img.Pix)
	} else {
		for y := 0; y < H; y++ {
			copy(buf[12+y*W:12+(y+1)*W], img.Pix[y*img.Stride:y*img.Stride+W])
		}
	}
	return writeBytesAtomic(path, buf, 0o644)
}

func (a *App) loadOrBuildRawTemplate(tmplPath string, tmplSig fileSig) ([]byte, int, int, error) {
	tmplKey := fmt.Sprintf("%d:%d", tmplSig.size, tmplSig.modUnixNano)
	tmplCachePath := receiptTmplCachePath(a.root)

	a.receiptAutoMu.Lock()
	tmplMatch := a.receiptTmplKey == tmplKey
	a.receiptAutoMu.Unlock()
	if tmplMatch {
		if pairs, W, H, err := readRawTemplateCache(tmplCachePath); err == nil {
			return pairs, W, H, nil
		}
	}

	tmplImg, err := decodeImageFile(tmplPath)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("解码小票模板失败: %w", err)
	}
	rawBuf, W, H, err := encodeRawTemplate(tmplImg)
	if err != nil {
		return nil, 0, 0, err
	}
	if err := writeBytesAtomic(tmplCachePath, rawBuf, 0o644); err == nil {
		a.receiptAutoMu.Lock()
		a.receiptTmplKey = tmplKey
		a.receiptAutoMu.Unlock()
	}
	return rawBuf[12:], W, H, nil
}

func cloneGrayImage(src *image.Gray) *image.Gray {
	cp := image.NewGray(src.Bounds())
	copy(cp.Pix, src.Pix)
	return cp
}

func encodeGrayPNGBytes(img *image.Gray) ([]byte, error) {
	if img == nil {
		return nil, errors.New("空图像")
	}
	var buf bytes.Buffer
	buf.Grow(128 * 1024)
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeGrayPNGAtomic(path string, img *image.Gray) error {
	pngBytes, err := encodeGrayPNGBytes(img)
	if err != nil {
		return err
	}
	return writeBytesAtomic(path, pngBytes, 0o644)
}

func (a *App) getCachedReceiptPNG(diskSig fileSig) []byte {
	if !diskSig.exists {
		return nil
	}
	a.receiptAutoMu.Lock()
	defer a.receiptAutoMu.Unlock()
	if len(a.receiptPNGData) == 0 || a.receiptPNGSig != diskSig {
		return nil
	}
	return a.receiptPNGData
}

func (a *App) clearCachedReceiptPNG() {
	a.receiptAutoMu.Lock()
	a.receiptPNGData = nil
	a.receiptPNGSig = fileSig{}
	a.receiptAutoMu.Unlock()
}

func writeBytesAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".tmp-%s-%d", filepath.Base(path), time.Now().UnixNano()))
	if err := os.WriteFile(tmp, data, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func validateAndSaveReceiptTemplate(root string, data []byte) (int, int, error) {
	if len(data) == 0 {
		return 0, 0, errors.New("缺少小票模板图片")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("小票模板必须为有效 PNG 图片: %w", err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 400 || h < 400 || w > 3000 || h > 4000 {
		return 0, 0, fmt.Errorf("小票模板尺寸超出范围: %dx%d", w, h)
	}
	pw, ph := normalizePortraitSize(w, h)
	if err := writeBytesAtomic(receiptTemplatePath(root), data, 0o644); err != nil {
		return 0, 0, fmt.Errorf("保存小票模板失败: %w", err)
	}
	return pw, ph, nil
}

func parseReceiptAutoBoolField(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

type receiptAutoPostReq struct {
	Enabled          bool
	HasEnabled       bool
	Style            *string
	TemplateVersion  *int
	ShowNote         *bool
	ShowEstRemain    *bool
	LeftMetric       *string
	RightMetric      *string
	BillPeriod       *string
	BillLimit        *int
	BillShowExcerpt  *bool
	BillShowProgress *bool
	CalWeekStart     *string
	CalShowDailyMin  *bool
	CalMaxBars       *int
	PulseRange         *string
	PulseShowTodayWeek *bool
	PulseShowCurrent   *bool
	PulseShowTop       *bool
	PulseTopMode       *string
	CycleNote        bool
	Refresh          bool
	TemplateData     []byte
	TemplateFont     string
}

func (req receiptAutoPostReq) hasOptionPatch() bool {
	return req.Style != nil ||
		req.TemplateVersion != nil ||
		req.ShowNote != nil ||
		req.ShowEstRemain != nil ||
		req.LeftMetric != nil ||
		req.RightMetric != nil ||
		req.BillPeriod != nil ||
		req.BillLimit != nil ||
		req.BillShowExcerpt != nil ||
		req.BillShowProgress != nil ||
		req.CalWeekStart != nil ||
		req.CalShowDailyMin != nil ||
		req.CalMaxBars != nil ||
		req.PulseRange != nil ||
		req.PulseShowTodayWeek != nil ||
		req.PulseShowCurrent != nil ||
		req.PulseShowTop != nil ||
		req.PulseTopMode != nil
}

func applyReceiptAutoReqOptions(dst *ReceiptAutoConfig, req receiptAutoPostReq) {
	if dst == nil {
		return
	}
	if req.Style != nil {
		dst.Style = normalizeReceiptStyle(*req.Style)
	} else {
		dst.Style = normalizeReceiptStyle(dst.Style)
	}
	if req.ShowNote != nil {
		dst.ShowNote = boolPtr(*req.ShowNote)
	}
	if req.ShowEstRemain != nil {
		dst.ShowEstRemain = boolPtr(*req.ShowEstRemain)
	}
	if req.LeftMetric != nil {
		dst.LeftMetric = normalizeReceiptMetric(*req.LeftMetric, "today")
	}
	if req.RightMetric != nil {
		dst.RightMetric = normalizeReceiptMetric(*req.RightMetric, "book")
	}
	if req.BillPeriod != nil {
		dst.BillPeriod = normalizeBillPeriod(*req.BillPeriod)
	}
	if req.BillLimit != nil {
		dst.BillLimit = normalizeBillLimit(*req.BillLimit)
	}
	if req.BillShowExcerpt != nil {
		dst.BillShowExcerpt = boolPtr(*req.BillShowExcerpt)
	}
	if req.BillShowProgress != nil {
		dst.BillShowProgress = boolPtr(*req.BillShowProgress)
	}
	if req.CalWeekStart != nil {
		dst.CalWeekStart = normalizeCalWeekStart(*req.CalWeekStart)
	}
	if req.CalShowDailyMin != nil {
		dst.CalShowDailyMin = boolPtr(*req.CalShowDailyMin)
	}
	if req.CalMaxBars != nil {
		dst.CalMaxBars = normalizeCalMaxBars(*req.CalMaxBars)
	}
	if req.PulseRange != nil {
		dst.PulseRange = normalizePulseRange(*req.PulseRange)
	}
	if req.PulseShowTodayWeek != nil {
		dst.PulseShowTodayWeek = boolPtr(*req.PulseShowTodayWeek)
	}
	if req.PulseShowCurrent != nil {
		dst.PulseShowCurrent = boolPtr(*req.PulseShowCurrent)
	}
	if req.PulseShowTop != nil {
		dst.PulseShowTop = boolPtr(*req.PulseShowTop)
	}
	if req.PulseTopMode != nil {
		dst.PulseTopMode = normalizePulseTopMode(*req.PulseTopMode)
	}
	if len(req.TemplateData) > 0 {
		dst.TemplateFont = req.TemplateFont
		if req.TemplateVersion != nil && *req.TemplateVersion > 0 {
			dst.TemplateVersion = *req.TemplateVersion
		} else {
			dst.TemplateVersion = 1
		}
	} else if req.TemplateVersion != nil && *req.TemplateVersion > 0 {
		dst.TemplateVersion = *req.TemplateVersion
	}
}

func readReceiptAutoRequest(r *http.Request) (receiptAutoPostReq, error) {
	var out receiptAutoPostReq
	ct := r.Header.Get("Content-Type")
	mediaType, params, mErr := mime.ParseMediaType(ct)
	if mErr == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return out, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		const maxTmplBytes = 16 << 20
		for {
			part, pErr := mr.NextPart()
			if pErr == io.EOF {
				break
			}
			if pErr != nil {
				return out, fmt.Errorf("读取表单失败: %w", pErr)
			}
			name := part.FormName()
			if name == "template" || name == "file" || part.FileName() != "" {
				data, rErr := io.ReadAll(io.LimitReader(part, maxTmplBytes+1))
				_ = part.Close()
				if rErr != nil {
					return out, rErr
				}
				if int64(len(data)) > maxTmplBytes {
					return out, errors.New("模板文件过大")
				}
				if len(data) > 0 {
					out.TemplateData = data
				}
				continue
			}
			valBytes, rErr := io.ReadAll(io.LimitReader(part, 1024))
			_ = part.Close()
			if rErr != nil {
				return out, rErr
			}
			val := string(valBytes)
			switch name {
			case "enabled":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.Enabled = b
					out.HasEnabled = true
				}
			case "style":
				v := strings.TrimSpace(val)
				out.Style = &v
			case "templateVersion":
				if n, nErr := strconv.Atoi(strings.TrimSpace(val)); nErr == nil {
					out.TemplateVersion = &n
				}
			case "showNote":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.ShowNote = boolPtr(b)
				}
			case "showEstRemain":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.ShowEstRemain = boolPtr(b)
				}
			case "leftMetric":
				v := strings.TrimSpace(val)
				out.LeftMetric = &v
			case "rightMetric":
				v := strings.TrimSpace(val)
				out.RightMetric = &v
			case "billPeriod":
				v := strings.TrimSpace(val)
				out.BillPeriod = &v
			case "billLimit":
				if n, nErr := strconv.Atoi(strings.TrimSpace(val)); nErr == nil {
					out.BillLimit = &n
				}
			case "billShowExcerpt":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.BillShowExcerpt = boolPtr(b)
				}
			case "billShowProgress":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.BillShowProgress = boolPtr(b)
				}
			case "calWeekStart":
				v := strings.TrimSpace(val)
				out.CalWeekStart = &v
			case "calShowDailyMin":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.CalShowDailyMin = boolPtr(b)
				}
			case "calMaxBars":
				if n, nErr := strconv.Atoi(strings.TrimSpace(val)); nErr == nil {
					out.CalMaxBars = &n
				}
			case "pulseRange":
				v := strings.TrimSpace(val)
				out.PulseRange = &v
			case "pulseShowTodayWeek":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.PulseShowTodayWeek = boolPtr(b)
				}
			case "pulseShowCurrent":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.PulseShowCurrent = boolPtr(b)
				}
			case "pulseShowTop":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.PulseShowTop = boolPtr(b)
				}
			case "pulseTopMode":
				v := strings.TrimSpace(val)
				out.PulseTopMode = &v
			case "cycleNote":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.CycleNote = b
				}
			case "refresh":
				if b, ok := parseReceiptAutoBoolField(val); ok {
					out.Refresh = b
				}
			case "templateFont":
				out.TemplateFont = strings.TrimSpace(val)
			}
		}
		if !out.HasEnabled && len(out.TemplateData) > 0 {
			out.Enabled = true
			out.HasEnabled = true
		}
		return out, nil
	}

	var req struct {
		Enabled          *bool   `json:"enabled"`
		Style            *string `json:"style"`
		TemplateVersion  *int    `json:"templateVersion"`
		ShowNote         *bool   `json:"showNote"`
		ShowEstRemain    *bool   `json:"showEstRemain"`
		LeftMetric       *string `json:"leftMetric"`
		RightMetric      *string `json:"rightMetric"`
		BillPeriod       *string `json:"billPeriod"`
		BillLimit        *int    `json:"billLimit"`
		BillShowExcerpt  *bool   `json:"billShowExcerpt"`
		BillShowProgress *bool   `json:"billShowProgress"`
		CalWeekStart     *string `json:"calWeekStart"`
		CalShowDailyMin  *bool   `json:"calShowDailyMin"`
		CalMaxBars       *int    `json:"calMaxBars"`
		PulseRange         *string `json:"pulseRange"`
		PulseShowTodayWeek *bool   `json:"pulseShowTodayWeek"`
		PulseShowCurrent   *bool   `json:"pulseShowCurrent"`
		PulseShowTop       *bool   `json:"pulseShowTop"`
		PulseTopMode       *string `json:"pulseTopMode"`
		CycleNote        bool    `json:"cycleNote"`
		Refresh          bool    `json:"refresh"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		return out, errors.New("无效的 JSON 请求体")
	}
	if req.Enabled != nil {
		out.Enabled = *req.Enabled
		out.HasEnabled = true
	}
	out.Style = req.Style
	out.TemplateVersion = req.TemplateVersion
	out.ShowNote = req.ShowNote
	out.ShowEstRemain = req.ShowEstRemain
	out.LeftMetric = req.LeftMetric
	out.RightMetric = req.RightMetric
	out.BillPeriod = req.BillPeriod
	out.BillLimit = req.BillLimit
	out.BillShowExcerpt = req.BillShowExcerpt
	out.BillShowProgress = req.BillShowProgress
	out.CalWeekStart = req.CalWeekStart
	out.CalShowDailyMin = req.CalShowDailyMin
	out.CalMaxBars = req.CalMaxBars
	out.PulseRange = req.PulseRange
	out.PulseShowTodayWeek = req.PulseShowTodayWeek
	out.PulseShowCurrent = req.PulseShowCurrent
	out.PulseShowTop = req.PulseShowTop
	out.PulseTopMode = req.PulseTopMode
	out.CycleNote = req.CycleNote
	out.Refresh = req.Refresh
	return out, nil
}

func (a *App) buildOrLoadReceiptBase(tmplPath string, tmplSig fileSig, book ShelfBook, fs *receiptFontSet) (*image.Gray, int, int, error) {
	var coverPath string
	var coverSig fileSig
	if book.HasCover && book.CoverFile != "" {
		safeCover := sanitizeUploadFilename(book.CoverFile)
		if safeCover != "" {
			cand := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", safeCover)
			if sig := fileStatSig(cand); sig.exists {
				coverPath = cand
				coverSig = sig
			}
		}
	}

	rawTmpl, W, H, err := a.loadOrBuildRawTemplate(tmplPath, tmplSig)
	if err != nil {
		return nil, 0, 0, err
	}

	baseKey := fmt.Sprintf("%d:%d|%s|%s|%s|%d:%d|%dx%d",
		tmplSig.size, tmplSig.modUnixNano, book.ID, book.Name, book.Author,
		coverSig.size, coverSig.modUnixNano, W, H)

	baseCachePath := receiptBaseCachePath(a.root)
	a.receiptAutoMu.Lock()
	cachedMatch := a.receiptBaseKey == baseKey
	a.receiptAutoMu.Unlock()
	if cachedMatch {
		if baseImg, err := readRawGrayBase(baseCachePath, W, H); err == nil {
			return baseImg, W, H, nil
		}
	}

	var coverImg image.Image
	if coverPath != "" {
		if img, err := decodeImageFile(coverPath); err == nil {
			coverImg = img
		}
	}

	base := image.NewGray(image.Rect(0, 0, W, H))
	drawBlurredGrayBackdropGo(base, coverImg)
	compositeRawTemplateOverGray(base, rawTmpl, W, H)

	s := float64(W) / 1072.0
	cardX := int(math.Round(float64(W) * 0.016))
	cardW := W - cardX*2
	cardTop := int(math.Round(float64(H) * 0.024))
	cardBottom := int(math.Round(float64(H) * 0.976))
	cardH := cardBottom - cardTop
	notchY := int(math.Round(float64(cardTop) + float64(cardH)*0.625))
	padX := int(math.Round(float64(cardW) * 0.052))
	innerL := cardX + padX
	innerR := cardX + cardW - padX
	innerW := innerR - innerL

	logoY := cardTop + int(math.Round(38.0*s))
	logoSize := int(math.Round(46.0 * s))
	titleY := logoY + logoSize + int(math.Round(58.0*s))
	subY := titleY + int(math.Round(40.0*s))
	headRuleY := subY + int(math.Round(28.0*s))
	progHeadY := notchY - int(math.Round(92.0*s))

	midTop := headRuleY + int(math.Round(30.0*s))
	midBottom := progHeadY - int(math.Round(52.0*s))
	availMidH := maxInt(int(math.Round(240.0*s)), midBottom-midTop)

	covW := int(math.Round(float64(innerW) * 0.32))
	covH := int(math.Round(float64(covW) * 1.36))
	if covH > availMidH {
		covH = availMidH
		covW = int(math.Round(float64(covH) / 1.36))
	}
	covX := innerL
	covY := midTop + maxInt(0, int(math.Round(float64(availMidH-covH)/2.0)))

	drawGrayscaleCoverGo(base, coverImg, covX, covY, covW, covH, int(math.Round(4.0*s)), book, fs, s)

	if err := writeRawGrayBase(baseCachePath, base); err == nil {
		a.receiptAutoMu.Lock()
		a.receiptBaseKey = baseKey
		a.receiptAutoMu.Unlock()
	}

	return cloneGrayImage(base), W, H, nil
}

func (a *App) computeReceiptDataSig(now time.Time) string {
	stateDir := filepath.Join(a.root, "kindle-legado", "data", "source-state")
	shelfSig := fileStatSig(filepath.Join(stateDir, "kindle-shelf.json"))
	rt2Sig := fileStatSig(filepath.Join(stateDir, "reading-time-v2"))
	rt1Sig := fileStatSig(filepath.Join(stateDir, "reading-time"))
	ledgerSig := fileStatSig(readingLedgerPath(a.root))
	_, _, progSig := findNewestProgressBook(a.root)
	return fmt.Sprintf("%s|%d:%d|%d:%d|%d:%d|%d:%d|%s",
		now.Format("20060102"),
		shelfSig.size, shelfSig.modUnixNano,
		rt2Sig.size, rt2Sig.modUnixNano,
		rt1Sig.size, rt1Sig.modUnixNano,
		ledgerSig.size, ledgerSig.modUnixNano,
		progSig)
}

func receiptConfigSigFragment(rc *ReceiptAutoConfig) string {
	style := receiptStyleCurrentBook
	showNote := true
	showEst := true
	leftM, rightM := "today", "book"
	billP, billL, billEx, billPr := "week", 5, true, true
	calStart, calDailyMin, calBars := "mon", true, 2
	pulseR, pulseTodayWeek, pulseCur, pulseTop, pulseTopMode := "16w", true, true, true, "year"
	if rc != nil {
		style = normalizeReceiptStyle(rc.Style)
		showNote = receiptShowNoteEnabled(rc)
		showEst = receiptShowEstRemainEnabled(rc)
		leftM = normalizeReceiptMetric(rc.LeftMetric, "today")
		rightM = normalizeReceiptMetric(rc.RightMetric, "book")
		billP = normalizeBillPeriod(rc.BillPeriod)
		billL = normalizeBillLimit(rc.BillLimit)
		billEx = receiptBillShowExcerptEnabled(rc)
		billPr = receiptBillShowProgressEnabled(rc)
		calStart = normalizeCalWeekStart(rc.CalWeekStart)
		calDailyMin = receiptCalShowDailyMinEnabled(rc)
		calBars = normalizeCalMaxBars(rc.CalMaxBars)
		pulseR = normalizePulseRange(rc.PulseRange)
		pulseTodayWeek = receiptPulseShowTodayWeekEnabled(rc)
		pulseCur = receiptPulseShowCurrentEnabled(rc)
		pulseTop = receiptPulseShowTopEnabled(rc)
		pulseTopMode = normalizePulseTopMode(rc.PulseTopMode)
	}
	return fmt.Sprintf("%s|%v|%v|%s|%s|%s|%d|%v|%v|%s|%v|%d|%s|%v|%v|%v|%s",
		style, showNote, showEst, leftM, rightM, billP, billL, billEx, billPr, calStart, calDailyMin, calBars, pulseR, pulseTodayWeek, pulseCur, pulseTop, pulseTopMode)
}

func receiptConfigMatchesSignature(rc *ReceiptAutoConfig) bool {
	if rc == nil || rc.LastSignature == "" {
		return false
	}
	frag := receiptConfigSigFragment(rc)
	fragCount := strings.Count(frag, "|") + 1
	parts := strings.Split(rc.LastSignature, "|")
	if len(parts) != 12+fragCount {
		return false
	}
	return strings.Join(parts[8:8+fragCount], "|") == frag
}

func (a *App) gatherReceiptState(now time.Time, rc *ReceiptAutoConfig) (ShelfBook, ReadingStatsResponse, string, int64, int64, string, int) {
	dataSig := a.computeReceiptDataSig(now)

	var book ShelfBook
	var stats ReadingStatsResponse
	a.receiptAutoMu.Lock()
	cacheHit := a.receiptStateSig == dataSig && a.receiptStateSig != ""
	if cacheHit {
		book = a.receiptStateBook
		stats = a.receiptStateStats
	}
	a.receiptAutoMu.Unlock()

	if !cacheHit {
		shelf := readLegadoShelfFn(a.root)
		book = pickCurrentReceiptBookWithProgress(a.root, shelf)
		stats, _, _ = a.getMergedReadingStatsWithShelf(now, shelf)

		a.receiptAutoMu.Lock()
		a.receiptStateSig = dataSig
		a.receiptStateBook = book
		a.receiptStateStats = stats
		a.receiptAutoMu.Unlock()
	}
	todayStr := stats.Today
	if len(todayStr) != 8 {
		todayStr = now.Format("20060102")
	}
	todaySec := maxInt64(0, stats.TodaySec)

	var bookTotalSec int64
	if book.ID != "" {
		for _, bs := range stats.Books {
			if bs.ID == book.ID {
				bookTotalSec = maxInt64(0, bs.TotalSec)
				break
			}
		}
	}

	pct := book.ProgressPct
	if book.Finished {
		pct = 100
	} else {
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
	}

	// Signature tracks display fields (durations counted in whole minutes so minor second ticks do not churn).
	sig := fmt.Sprintf("%s|%s|%d|%d|%d|%v|%d|%d|%s|%d|%d|%d|%d",
		todayStr, book.ID, book.ChapterIndex, book.ChapterTotal, pct, book.Finished, todaySec/60, bookTotalSec/60,
		receiptConfigSigFragment(rc),
		stats.WeekSec/60, stats.TotalSec/60, stats.CurrentStreak, len(stats.Books))

	return book, stats, todayStr, todaySec, bookTotalSec, sig, pct
}

func pickReceiptNoteForRender(root, bookID, todayStr string, rc *ReceiptAutoConfig, force, showNote bool) *receiptNotePair {
	if !showNote || strings.TrimSpace(bookID) == "" {
		return nil
	}
	sameBookSameDay := rc != nil && rc.LastRenderedBook == bookID && rc.LastRenderedDate == todayStr
	if !force && sameBookSameDay && (rc.LastNoteQuote != "" || rc.LastNoteText != "") {
		return &receiptNotePair{Quote: rc.LastNoteQuote, Note: rc.LastNoteText}
	}
	notes := extractReceiptNotesForBook(root, bookID)
	if len(notes) == 0 {
		return nil
	}
	if len(notes) > 1 && rc != nil && rc.LastRenderedBook == bookID {
		// When user forces refresh or cross-day refresh picks a note, pick a different item if possible.
		others := make([]receiptNotePair, 0, len(notes))
		for _, cand := range notes {
			if cand.Quote != rc.LastNoteQuote || cand.Note != rc.LastNoteText {
				others = append(others, cand)
			}
		}
		if len(others) > 0 {
			rng := rand.New(rand.NewSource(time.Now().UnixNano()))
			cand := others[rng.Intn(len(others))]
			return &cand
		}
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	cand := notes[rng.Intn(len(notes))]
	return &cand
}

type receiptGatheredState struct {
	book         ShelfBook
	stats        ReadingStatsResponse
	todayStr     string
	todaySec     int64
	bookTotalSec int64
	sig          string
	pct          int
}

func (a *App) renderReceiptWallpaperNow(now time.Time, force bool, trigger string) error {
	return a.renderReceiptWallpaperWithConfig(now, force, trigger, nil, "")
}

func (a *App) renderReceiptWallpaperWithConfig(now time.Time, force bool, trigger string, overrideCfg *ReceiptAutoConfig, persistMode string) error {
	return a.renderReceiptWallpaperWithState(now, force, trigger, overrideCfg, persistMode, nil)
}

func (a *App) renderReceiptWallpaperWithState(now time.Time, force bool, trigger string, overrideCfg *ReceiptAutoConfig, persistMode string, preGathered *receiptGatheredState) error {
	a.receiptRenderMu.Lock()
	defer a.receiptRenderMu.Unlock()

	tTotal := time.Now()
	var rc *ReceiptAutoConfig
	if overrideCfg != nil {
		cp := *overrideCfg
		rc = &cp
	} else {
		cfg := a.getBoxConfig()
		rc = cfg.ReceiptAuto
	}
	style := receiptStyleCurrentBook
	if rc != nil {
		style = normalizeReceiptStyle(rc.Style)
	}
	showNote := receiptShowNoteEnabled(rc)

	var book ShelfBook
	var stats ReadingStatsResponse
	var todayStr string
	var todaySec, bookTotalSec int64
	var sig string
	var pct int
	if preGathered != nil {
		book = preGathered.book
		stats = preGathered.stats
		todayStr = preGathered.todayStr
		todaySec = preGathered.todaySec
		bookTotalSec = preGathered.bookTotalSec
		sig = preGathered.sig
		pct = preGathered.pct
	} else {
		book, stats, todayStr, todaySec, bookTotalSec, sig, pct = a.gatherReceiptState(now, rc)
	}

	tFontStart := time.Now()
	fs, err := a.openReceiptFontSetShared()
	if err != nil {
		return err
	}
	defer fs.close()
	fontMs := time.Since(tFontStart).Milliseconds()

	var canvas *image.Gray
	var W, H int
	var baseMs int64
	var drawMs int64
	var noteObj *receiptNotePair

	if style == receiptStyleCurrentBook {
		tmplPath := receiptTemplatePath(a.root)
		tmplSig := fileStatSig(tmplPath)
		if !tmplSig.exists {
			return errors.New("缺少小票模板")
		}

		tBaseStart := time.Now()
		var baseErr error
		canvas, W, H, baseErr = a.buildOrLoadReceiptBase(tmplPath, tmplSig, book, fs)
		if baseErr != nil {
			return baseErr
		}
		baseMs = time.Since(tBaseStart).Milliseconds()

		tDrawStart := time.Now()
		noteObj = pickReceiptNoteForRender(a.root, book.ID, todayStr, rc, force, showNote)

		s := float64(W) / 1072.0
		cardX := int(math.Round(float64(W) * 0.016))
		cardW := W - cardX*2
		cardTop := int(math.Round(float64(H) * 0.024))
		cardBottom := int(math.Round(float64(H) * 0.976))
		cardH := cardBottom - cardTop
		notchY := int(math.Round(float64(cardTop) + float64(cardH)*0.625))
		padX := int(math.Round(float64(cardW) * 0.052))
		innerL := cardX + padX
		innerR := cardX + cardW - padX
		innerW := innerR - innerL

		// --- A. Header Dynamic Text ---
		dateDot := todayStr
		if len(todayStr) == 8 {
			dateDot = todayStr[:4] + "." + todayStr[4:6] + "." + todayStr[6:8]
		}
		logoY := cardTop + int(math.Round(38.0*s))
		logoSize := int(math.Round(46.0 * s))
		// Upgrade legacy v1/v2 baked header logo & old brand text to Legado Plus branding.
		if rc == nil || rc.TemplateVersion < 3 {
			eraseX := maxInt(cardX+2, innerL-int(math.Round(4.0*s)))
			eraseY := maxInt(cardTop+2, logoY-int(math.Round(6.0*s)))
			noWidth := int(math.Round(fs.measureWidth("NO."+todayStr, int(math.Round(21.0*s)), true)))
			eraseRight := minInt(innerL+int(math.Round(460.0*s)), innerR-noWidth-int(math.Round(20.0*s)))
			if eraseRight > eraseX {
				fillGrayRect(canvas, eraseX, eraseY, eraseRight-eraseX, logoSize+int(math.Round(12.0*s)), 0xFF)
			}
			drawnLogoW := drawLegadoLogoMarkGray(canvas, innerL, logoY, logoSize)
			fs.drawText(canvas, "LEGADO PLUS", innerL+drawnLogoW+int(math.Round(14.0*s)), logoY+int(math.Round(31.0*s)), int(math.Round(21.0*s)), 0x1E, true, false, "left")
		}
		fs.drawText(canvas, "NO."+todayStr, innerR, logoY+int(math.Round(31.0*s)), int(math.Round(21.0*s)), 0x1E, true, false, "right")

		titleY := logoY + logoSize + int(math.Round(58.0*s))
		subY := titleY + int(math.Round(40.0*s))
		fs.drawText(canvas, "今日阅读轨迹  ·  "+dateDot, innerL, subY, int(math.Round(22.0*s)), 0x2B, true, false, "left")

		headRuleY := subY + int(math.Round(28.0*s))

		// --- B. Progress Zone ---
		progSubY := notchY - int(math.Round(36.0*s))
		progBarY := notchY - int(math.Round(66.0*s))
		progHeadY := notchY - int(math.Round(92.0*s))

		fs.drawText(canvas, fmt.Sprintf("%d%%", pct), innerR, progHeadY, int(math.Round(36.0*s)), 0x0D, true, false, "right")

		fillH := maxInt(6, int(math.Round(9.0*s)))
		if pct > 0 {
			fillW := int(math.Round(float64(innerW*pct) / 100.0))
			if fillW > 0 {
				fillGrayRect(canvas, innerL, progBarY, fillW, fillH, 0x0D)
			}
		}

		leftMeta := ""
		if book.PageMode && book.ChapterTotal > 0 && book.ChapterIndex > 0 {
			leftMeta = fmt.Sprintf("%d / %d 页", book.ChapterIndex, book.ChapterTotal)
		} else if book.ChapterTotal > 0 && book.ChapterIndex > 0 {
			leftMeta = fmt.Sprintf("第 %d / %d 章", book.ChapterIndex, book.ChapterTotal)
		}

		rightMeta := ""
		if book.Finished {
			rightMeta = "已读完"
		} else if receiptShowEstRemainEnabled(rc) && bookTotalSec >= 300 && pct >= 5 && pct < 100 {
			estRemain := int64(math.Round(float64(bookTotalSec*int64(100-pct)) / float64(pct)))
			if estRemain > 0 && estRemain < 1000*3600 {
				rightMeta = "预计剩余 " + fmtCompactDurationGo(estRemain)
			}
		}

		metaSize := int(math.Round(19.0 * s))
		if leftMeta != "" {
			fs.drawText(canvas, leftMeta, innerL, progSubY, metaSize, 0x4A, true, false, "left")
		}
		if rightMeta != "" {
			fs.drawText(canvas, rightMeta, innerR, progSubY, metaSize, 0x4A, true, false, "right")
		}

		// --- C. Middle Book Block (Right Side Dynamic Details) ---
		midTop := headRuleY + int(math.Round(30.0*s))
		midBottom := progHeadY - int(math.Round(52.0*s))
		availMidH := maxInt(int(math.Round(240.0*s)), midBottom-midTop)

		covW := int(math.Round(float64(innerW) * 0.32))
		covH := int(math.Round(float64(covW) * 1.36))
		if covH > availMidH {
			covH = availMidH
			covW = int(math.Round(float64(covH) / 1.36))
		}
		covX := innerL
		covY := midTop + maxInt(0, int(math.Round(float64(availMidH-covH)/2.0)))

		rightX := covX + covW + int(math.Round(34.0*s))
		rightW := innerR - rightX
		rightMaxH := minInt(covH+int(math.Round(10.0*s)), midBottom-covY)
		rl := layoutRightBookBlockGo(fs, book, noteObj, showNote, rightW, rightMaxH, s)

		rightStartTop := covY + maxInt(0, int(math.Round(float64(covH-rl.totalH)*0.42)))
		curY := rightStartTop + rl.eyeFontSize
		fs.drawText(canvas, "当前阅读", rightX, curY, rl.eyeFontSize, 0x33, false, true, "left")
		curY += int(math.Round(14.0*s)) + rl.titleSize

		for idx, ln := range rl.titleLines {
			fs.drawText(canvas, ln, rightX, curY+idx*rl.titleLH, rl.titleSize, 0x0D, false, true, "left")
		}
		curY += (len(rl.titleLines) - 1) * rl.titleLH

		if rl.authorLine != "" {
			curY += int(math.Round(34.0 * s))
			fs.drawText(canvas, rl.authorLine, rightX, curY, rl.authorSize, 0x55, true, false, "left")
		}

		if len(rl.noteLines) > 0 {
			curY += int(math.Round(18.0 * s))
			fillGrayRect(canvas, rightX, curY, int(math.Round(32.0*s)), maxInt(2, int(math.Round(2.5*s))), 0x22)
			curY += int(math.Round(26.0*s)) + int(math.Round(float64(rl.noteSize)*0.25))
			for idx, ln := range rl.noteLines {
				fs.drawText(canvas, ln, rightX, curY+idx*rl.noteLH, rl.noteSize, 0x22, false, false, "left")
			}
			curY += (len(rl.noteLines) - 1) * rl.noteLH
			if len(rl.noteExtraLines) > 0 {
				curY += int(math.Round(8.0 * s))
				extraSize := int(math.Round(float64(rl.noteSize) * 0.9))
				for idx, ln := range rl.noteExtraLines {
					fs.drawText(canvas, ln, rightX, curY+(idx+1)*rl.noteExtraLH-int(math.Round(6.0*s)), extraSize, 0x4A, false, false, "left")
				}
			}
		}

		// --- E. Today Summary Durations (configurable metrics) ---
		sumHeadY := notchY + int(math.Round(58.0*s))
		sumRuleY := sumHeadY + int(math.Round(20.0*s))
		midX := int(math.Round(float64(cardX) + float64(cardW)/2.0))
		colTop := sumRuleY + int(math.Round(30.0*s))
		labelY := colTop + int(math.Round(24.0*s))
		valY := colTop + int(math.Round(104.0*s))
		leftMaxW := midX - innerL - int(math.Round(24.0*s))
		rightColX := midX + int(math.Round(34.0*s))
		rightMaxW := innerR - rightColX

		leftMetric := "today"
		rightMetric := "book"
		if rc != nil {
			leftMetric = normalizeReceiptMetric(rc.LeftMetric, "today")
			rightMetric = normalizeReceiptMetric(rc.RightMetric, "book")
		}

		// Erase legacy v1 baked column labels cleanly before drawing configured labels.
		if rc == nil || rc.TemplateVersion < 2 {
			eraseH := int(math.Round(38.0 * s))
			fillGrayRect(canvas, innerL, colTop, maxInt(10, midX-innerL-int(math.Round(10.0*s))), eraseH, 0xFF)
			fillGrayRect(canvas, rightColX, colTop, maxInt(10, innerR-rightColX), eraseH, 0xFF)
		}

		labelPx := int(math.Round(21.0 * s))
		fs.drawText(canvas, receiptMetricLabel(leftMetric), innerL, labelY, labelPx, 0x33, false, false, "left")
		fs.drawText(canvas, receiptMetricLabel(rightMetric), rightColX, labelY, labelPx, 0x33, false, false, "left")

		drawReceiptMetricValueGo(canvas, fs, leftMetric, innerL, valY, leftMaxW, s, todaySec, bookTotalSec, stats)
		drawReceiptMetricValueGo(canvas, fs, rightMetric, rightColX, valY, rightMaxW, s, todaySec, bookTotalSec, stats)

		// --- F. Barcode & Footer ---
		footTextY := cardBottom - int(math.Round(42.0*s))
		barcodeH := int(math.Round(76.0 * s))
		barcodeY := footTextY - int(math.Round(40.0*s)) - barcodeH
		seed := book.ID
		if seed == "" {
			seed = book.Name
		}
		if seed == "" {
			seed = "legado"
		}
		drawReceiptBarcodeGo(canvas, innerL, barcodeY, innerW, barcodeH, todayStr+"|"+seed)
		fs.drawText(canvas, fmt.Sprintf("阅读记录  ·  READING LOG  ·  %s", todayStr), cardX+cardW/2, footTextY, int(math.Round(19.0*s)), 0x33, true, false, "center")
		drawMs = time.Since(tDrawStart).Milliseconds()
	} else {
		if rc != nil && rc.TemplateWidth > 0 && rc.TemplateHeight > 0 {
			W, H = normalizePortraitSize(rc.TemplateWidth, rc.TemplateHeight)
		} else {
			W, H = normalizePortraitSize(detectCalendarScreenSizeFn())
		}
		if W < 400 || H < 400 {
			W, H = 1072, 1448
		}
		tDrawStart := time.Now()
		switch style {
		case receiptStylePeriodReceipt:
			canvas = renderPeriodBillGray(a.root, now, W, H, fs, stats, rc)
		case receiptStyleReadingCalendar:
			canvas = renderReadingCalendarGray(a.root, now, W, H, fs, stats, rc)
		default:
			canvas = renderReadingPulseGray(a.root, now, W, H, fs, book, pct, stats, rc)
		}
		drawMs = time.Since(tDrawStart).Milliseconds()
	}

	// Encode once in RAM, write atomically, and keep PNG bytes warm for instant preview fetches.
	tEncodeStart := time.Now()
	outPath := receiptWallpaperPath(a.root)
	pngBytes, encErr := encodeGrayPNGBytes(canvas)
	if encErr != nil {
		return fmt.Errorf("编码阅读小票壁纸失败: %w", encErr)
	}
	if err := writeBytesAtomic(outPath, pngBytes, 0o644); err != nil {
		return fmt.Errorf("写入阅读小票壁纸失败: %w", err)
	}
	if trigger == "manual" {
		a.scheduleSystemScreensaverSync(400 * time.Millisecond)
	} else {
		a.syncSystemScreensaverBestEffort()
	}
	diskSig := fileStatSig(outPath)
	a.receiptAutoMu.Lock()
	a.receiptPNGData = pngBytes
	a.receiptPNGSig = diskSig
	a.receiptAutoMu.Unlock()
	encodeMs := time.Since(tEncodeStart).Milliseconds()

	_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
		if overrideCfg != nil {
			cp := *overrideCfg
			c.ReceiptAuto = &cp
			if c.CalendarAuto != nil {
				c.CalendarAuto.Enabled = false
				c.CalendarAuto.PrevRunMode = ""
				c.CalendarAuto.PrevWallpaper = nil
				c.CalendarAuto.LastError = ""
			}
		} else if c.ReceiptAuto == nil {
			c.ReceiptAuto = &ReceiptAutoConfig{}
		}
		if persistMode != "" && c.RunMode != persistMode {
			c.RunMode = persistMode
		}
		c.ReceiptAuto.TemplateWidth = W
		c.ReceiptAuto.TemplateHeight = H
		c.ReceiptAuto.LastRenderedAt = now.Unix()
		c.ReceiptAuto.LastRenderedBook = book.ID
		c.ReceiptAuto.LastRenderedDate = todayStr
		c.ReceiptAuto.LastSignature = sig
		if style == receiptStyleCurrentBook {
			if noteObj != nil {
				c.ReceiptAuto.LastNoteQuote = noteObj.Quote
				c.ReceiptAuto.LastNoteText = noteObj.Note
			} else {
				c.ReceiptAuto.LastNoteQuote = ""
				c.ReceiptAuto.LastNoteText = ""
			}
		}
		c.ReceiptAuto.LastError = ""
		return nil
	})
	if style != receiptStyleCurrentBook {
		a.cleanupReceiptRawCacheLocked()
	}
	a.invalidateWallpaperStatusCache()
	watchSig := a.receiptInputWatchSig(now)
	a.receiptAutoMu.Lock()
	a.receiptWatchSig = watchSig
	a.receiptAutoMu.Unlock()
	if trigger == "" {
		trigger = "manual"
	}
	msg := fmt.Sprintf("rendered style=%s book=%s trigger=%s total=%dms (font=%dms base=%dms draw=%dms encode=%dms)",
		style, book.ID, trigger, time.Since(tTotal).Milliseconds(), fontMs, baseMs, drawMs, encodeMs)
	log.Printf("receipt-auto %s", msg)
	appendReceiptAutoLog(a.root, msg)
	return nil
}

func (a *App) notifyReceiptLegadoExitAt(now time.Time) {
	if a == nil {
		return
	}
	a.receiptAutoMu.Lock()
	a.receiptExitPending = true
	a.receiptExitAt = now
	a.receiptPendingRender = true
	a.receiptAutoMu.Unlock()
	a.notifyReceiptWatch()
}

func (a *App) notifyReceiptLegadoExit() {
	a.notifyReceiptLegadoExitAt(time.Now())
}

func (a *App) notifyReceiptLegadoStart() {
	if a == nil {
		return
	}
	a.receiptAutoMu.Lock()
	a.receiptExitPending = false
	a.receiptExitAt = time.Time{}
	a.receiptAutoMu.Unlock()
	a.notifyReceiptWatch()
}

func (a *App) clearReceiptPendingStateLocked() {
	a.receiptPendingRender = false
	a.receiptBookPendingID = ""
	a.receiptBookPendingSince = time.Time{}
	a.receiptExitPending = false
	a.receiptExitAt = time.Time{}
}

func (a *App) maybeRenderReceiptAuto(now time.Time, force bool) (bool, time.Duration, error) {
	return a.maybeRenderReceiptAutoWithTrigger(now, force, "manual")
}

func (a *App) maybeRenderReceiptAutoWithTrigger(now time.Time, force bool, trigger string) (bool, time.Duration, error) {
	cfg := a.getBoxConfig()
	rc := cfg.ReceiptAuto
	if rc == nil || !rc.Enabled {
		return false, 0, nil
	}
	style := normalizeReceiptStyle(rc.Style)
	if style == receiptStyleCurrentBook && !fileExists(receiptTemplatePath(a.root)) {
		return false, 0, nil
	}
	if !isReceiptWallpaperActive(a.root) {
		return false, 0, nil
	}

	// The existing receipt watcher will revisit pending work on its next
	// normal event. Don't add a timer, or hold sync locks while rendering.
	if !force {
		if !a.lan.busy.beginReceipt() {
			a.receiptAutoMu.Lock()
			a.receiptPendingRender = true
			a.receiptAutoMu.Unlock()
			return false, 0, nil
		}
		defer a.lan.busy.endReceipt()
	}
	exitReady := false
	if !force {
		a.receiptAutoMu.Lock()
		if a.receiptExitPending {
			if isLegadoRunningFn() {
				a.receiptExitPending = false
				a.receiptExitAt = time.Time{}
			} else if receiptExitDebounce > 0 {
				elapsed := now.Sub(a.receiptExitAt)
				if elapsed < 0 {
					elapsed = 0
				}
				if elapsed < receiptExitDebounce {
					a.receiptPendingRender = true
					a.receiptAutoMu.Unlock()
					return false, receiptExitDebounce - elapsed, nil
				}
				exitReady = true
				a.receiptExitPending = false
				a.receiptExitAt = time.Time{}
			} else {
				exitReady = true
				a.receiptExitPending = false
				a.receiptExitAt = time.Time{}
			}
		}
		a.receiptAutoMu.Unlock()

		if !exitReady && rc.LastRenderedAt > 0 && rc.LastRenderedBook != "" && rc.LastSignature != "" {
			cooldownSec := int64(receiptCooldownSec(rc))
			elapsed := now.Unix() - rc.LastRenderedAt
			todayStr := now.Format("20060102")
			if elapsed >= 0 && elapsed < cooldownSec && rc.LastRenderedDate == todayStr && receiptConfigMatchesSignature(rc) {
				dataSig := a.computeReceiptDataSig(now)
				a.receiptAutoMu.Lock()
				stateCacheHit := a.receiptStateSig == dataSig && a.receiptStateSig != ""
				a.receiptAutoMu.Unlock()
				if !stateCacheHit {
					if curBookID, ok := detectCurrentReceiptBookID(a.root); ok && curBookID == rc.LastRenderedBook {
						a.receiptAutoMu.Lock()
						a.receiptBookPendingID = ""
						a.receiptBookPendingSince = time.Time{}
						a.receiptPendingRender = true
						a.receiptAutoMu.Unlock()
						rem := cooldownSec - elapsed
						if rem < 1 {
							rem = 1
						}
						return false, time.Duration(rem) * time.Second, nil
					}
				}
			}
		}
	}

	book, stats, todayStr, todaySec, bookTotalSec, sig, pct := a.gatherReceiptState(now, rc)
	if !force && sig == rc.LastSignature {
		a.receiptAutoMu.Lock()
		a.clearReceiptPendingStateLocked()
		a.receiptAutoMu.Unlock()
		return false, 0, nil
	}

	// Midnight 0-min guard for current-book mode: preserve last night's receipt until reading begins or book changes.
	if style == receiptStyleCurrentBook && !force && rc.LastRenderedDate != "" && todayStr != rc.LastRenderedDate && todaySec < 60 && book.ID == rc.LastRenderedBook {
		return false, 0, nil
	}

	if !force {
		if !exitReady {
			bookChanged := book.ID != rc.LastRenderedBook
			if bookChanged && rc.LastRenderedBook != "" {
				if receiptBookDebounce > 0 {
					a.receiptAutoMu.Lock()
					if a.receiptBookPendingID != book.ID {
						a.receiptBookPendingID = book.ID
						a.receiptBookPendingSince = now
						a.receiptPendingRender = true
						a.receiptAutoMu.Unlock()
						return false, receiptBookDebounce, nil
					}
					elapsed := now.Sub(a.receiptBookPendingSince)
					if elapsed < 0 {
						elapsed = 0
					}
					if elapsed < receiptBookDebounce {
						a.receiptPendingRender = true
						a.receiptAutoMu.Unlock()
						return false, receiptBookDebounce - elapsed, nil
					}
					a.receiptAutoMu.Unlock()
				}
			} else {
				a.receiptAutoMu.Lock()
				a.receiptBookPendingID = ""
				a.receiptBookPendingSince = time.Time{}
				a.receiptAutoMu.Unlock()

				cooldownSec := int64(receiptCooldownSec(rc))
				if rc.LastRenderedAt > 0 {
					elapsed := now.Unix() - rc.LastRenderedAt
					if elapsed < cooldownSec {
						a.receiptAutoMu.Lock()
						a.receiptPendingRender = true
						a.receiptAutoMu.Unlock()
						rem := cooldownSec - elapsed
						if rem < 1 {
							rem = 1
						}
						return false, time.Duration(rem) * time.Second, nil
					}
				}
			}
		}
	}

	gathered := receiptGatheredState{
		book:         book,
		stats:        stats,
		todayStr:     todayStr,
		todaySec:     todaySec,
		bookTotalSec: bookTotalSec,
		sig:          sig,
		pct:          pct,
	}
	if err := a.renderReceiptWallpaperWithState(now, force, trigger, nil, "", &gathered); err != nil {
		errMsg := err.Error()
		_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
			if c.ReceiptAuto != nil {
				c.ReceiptAuto.LastError = errMsg
			}
			return nil
		})
		return false, 0, err
	}
	a.receiptAutoMu.Lock()
	a.clearReceiptPendingStateLocked()
	a.receiptAutoMu.Unlock()
	return true, 0, nil
}

func (a *App) receiptInputWatchSig(now time.Time) string {
	stateDir := filepath.Join(a.root, "kindle-legado", "data", "source-state")
	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")

	shelfSig := fileStatSig(filepath.Join(stateDir, "kindle-shelf.json"))
	rtSig := fileStatSig(filepath.Join(stateDir, "reading-time"))
	rtV2Sig := fileStatSig(filepath.Join(stateDir, "reading-time-v2"))
	ledgerSig := fileStatSig(readingLedgerPath(a.root))
	progDirSig := fileStatSig(progressDir)
	wpSig := fileStatSig(wallpaperSettingsPath(a.root))
	tmplSig := fileStatSig(receiptTemplatePath(a.root))
	newestStem, _, newestProgSig := findNewestProgressBook(a.root)

	var bookProgSig fileSig
	var bookAnnSig fileSig
	if rc := a.getBoxConfig().ReceiptAuto; rc != nil && rc.LastRenderedBook != "" {
		if safeID := sanitizeUploadFilename(rc.LastRenderedBook); safeID != "" {
			if strings.HasPrefix(newestStem, safeID+".") {
				safeID = newestStem
			}
			bookProgSig = fileStatSig(filepath.Join(progressDir, safeID+".json"))
			bookAnnSig = annotationFileStatSig(a.root, safeID)
		}
	}

	return fmt.Sprintf("%s|%d:%d|%d:%d|%d:%d|%d:%d|%d:%d|%d:%d|%d:%d|%d:%d|%d:%d|%s",
		now.Format("20060102"),
		shelfSig.size, shelfSig.modUnixNano,
		rtSig.size, rtSig.modUnixNano,
		rtV2Sig.size, rtV2Sig.modUnixNano,
		ledgerSig.size, ledgerSig.modUnixNano,
		progDirSig.size, progDirSig.modUnixNano,
		wpSig.size, wpSig.modUnixNano,
		tmplSig.size, tmplSig.modUnixNano,
		bookProgSig.size, bookProgSig.modUnixNano,
		bookAnnSig.size, bookAnnSig.modUnixNano,
		newestProgSig,
	)
}

func chooseReceiptWatchInterval(hasFullWatch, hasRunWatch, legadoRunning bool) time.Duration {
	if hasFullWatch || (hasRunWatch && !legadoRunning) {
		return receiptWatchIdleInterval
	}
	return receiptWatchInterval
}

func shouldSkipReceiptWatchCheck(bypassWatchSig, sameSig, pending, cooldownArmed bool, trigger string) bool {
	if bypassWatchSig || !sameSig {
		return false
	}
	if !pending {
		return true
	}
	return trigger == "poll" && cooldownArmed
}

func (a *App) watchReceiptAuto() {
	var fsw *receiptFSWatcher
	var fsCh <-chan struct{}
	var ticker *time.Ticker
	var tickerCh <-chan time.Time
	var tickerInterval time.Duration

	var cooldownTimer *time.Timer
	var cooldownCh <-chan time.Time
	clearCooldown := func() {
		if cooldownTimer != nil {
			cooldownTimer.Stop()
			cooldownTimer = nil
		}
		cooldownCh = nil
	}
	defer clearCooldown()

	armCooldown := func(d time.Duration) {
		clearCooldown()
		if d > 0 {
			cooldownTimer = time.NewTimer(d)
			cooldownCh = cooldownTimer.C
		}
	}

	var fsCoalesceTimer *time.Timer
	var fsCoalesceCh <-chan time.Time
	clearFSCoalesce := func() {
		if fsCoalesceTimer != nil {
			fsCoalesceTimer.Stop()
			fsCoalesceTimer = nil
		}
		fsCoalesceCh = nil
	}
	defer clearFSCoalesce()

	stopWatcher := func() {
		if fsw != nil {
			fsw.close()
			fsw = nil
		}
		fsCh = nil
		if ticker != nil {
			ticker.Stop()
			ticker = nil
		}
		tickerCh = nil
		tickerInterval = 0
		clearFSCoalesce()
		clearCooldown()
	}
	defer stopWatcher()

	loggedWatcher := false
	logWatcherOnce := func() {
		if loggedWatcher {
			return
		}
		loggedWatcher = true
		msg := "watcher ready " + fsw.watchedSummary()
		log.Printf("receipt-auto %s", msg)
		appendReceiptAutoLog(a.root, msg)
	}

	syncWatcher := func() bool {
		rc := a.getBoxConfig().ReceiptAuto
		enabled := rc != nil && rc.Enabled
		if !enabled {
			if fsw != nil || ticker != nil {
				stopWatcher()
				loggedWatcher = false
			}
			return false
		}
		if fsw == nil {
			fsw = startReceiptFSWatcher(a.root)
			fsCh = fsw.chanEvents()
		} else {
			fsw.ensureWatches()
		}
		wantInterval := chooseReceiptWatchInterval(fsw.hasFullWatch(), fsw.hasRunWatch(), isLegadoRunningFn())
		if a.isDeviceSleeping() && wantInterval < receiptWatchIdleInterval {
			wantInterval = receiptWatchIdleInterval
		}
		if ticker == nil || tickerInterval != wantInterval {
			if ticker != nil {
				ticker.Stop()
			}
			ticker = time.NewTicker(wantInterval)
			tickerCh = ticker.C
			tickerInterval = wantInterval
		}
		logWatcherOnce()
		return true
	}

	checkNow := func(now time.Time, bypassWatchSig bool, trigger string) {
		if !syncWatcher() {
			return
		}
		watchSig := a.receiptInputWatchSig(now)
		a.receiptAutoMu.Lock()
		sameSig := watchSig == a.receiptWatchSig
		pending := a.receiptPendingRender
		a.receiptAutoMu.Unlock()

		if shouldSkipReceiptWatchCheck(bypassWatchSig, sameSig, pending, cooldownTimer != nil, trigger) {
			return
		}
		_, retryAfter, err := a.maybeRenderReceiptAutoWithTrigger(now, false, trigger)
		if err != nil {
			msg := fmt.Sprintf("render error trigger=%s: %v", trigger, err)
			log.Printf("receipt-auto %s", msg)
			appendReceiptAutoLog(a.root, msg)
		}
		a.receiptAutoMu.Lock()
		a.receiptWatchSig = watchSig
		a.receiptAutoMu.Unlock()

		if retryAfter > 0 {
			armCooldown(retryAfter)
		} else {
			clearCooldown()
		}
	}

	armFSCoalesce := func() {
		if fsCoalesceTimer != nil {
			return
		}
		if receiptFSNotifyCoalesce <= 0 {
			checkNow(time.Now(), true, "inotify")
			return
		}
		fsCoalesceTimer = time.NewTimer(receiptFSNotifyCoalesce)
		fsCoalesceCh = fsCoalesceTimer.C
	}

	syncWatcher()

	for {
		select {
		case <-a.shutdownCh:
			return
		case <-a.receiptWakeCh:
			checkNow(time.Now(), false, "notify")
		case <-fsCh:
			a.notifySyncLifecycle()
			armFSCoalesce()
		case <-fsCoalesceCh:
			fsCoalesceTimer = nil
			fsCoalesceCh = nil
			checkNow(time.Now(), true, "inotify")
		case <-cooldownCh:
			cooldownTimer = nil
			cooldownCh = nil
			checkNow(time.Now(), true, "cooldown")
		case now := <-tickerCh:
			a.maybeEvictReceiptFontCache(now)
			if a.isDeviceSleeping() {
				continue
			}
			checkNow(now, false, "poll")
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
