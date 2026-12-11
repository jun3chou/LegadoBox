package main

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

//go:embed assets/calendar-serif.ttf
var embeddedCalendarSerifTTF []byte

const (
	calendarWallpaperFileName = "daily-calendar.png"
	calendarWatchInterval     = 30 * time.Second
)

var (
	calendarLogMu sync.Mutex

	calendarSerifOnce sync.Once
	calendarSerifFont *sfnt.Font
	calendarSerifErr  error

	detectCalendarScreenSizeFn = platformCalendarScreenSize
	pollPowerdStateFn          = platformPollPowerdState
	startCalendarWakeWatcherFn = platformStartCalendarWakeWatcher
)

// CalendarAutoStatus describes the live status of Kindle-side automatic OWSPACE-style daily calendar updates.
type CalendarAutoStatus struct {
	Enabled        bool   `json:"enabled"`
	Active         bool   `json:"active"`
	PausedReason   string `json:"pausedReason,omitempty"`
	RunMode        string `json:"runMode,omitempty"`
	PrevRunMode    string `json:"prevRunMode,omitempty"`
	LastRenderedAt int64  `json:"lastRenderedAt,omitempty"`
	LastDate       string `json:"lastDate,omitempty"`
	LastQuoteHash  string `json:"lastQuoteHash,omitempty"`
	LastBookName   string `json:"lastBookName,omitempty"`
	LastYiJi       string `json:"lastYiJi,omitempty"`
	QuoteCount     int    `json:"quoteCount"`
	LastError      string `json:"lastError,omitempty"`
}

type calendarQuote struct {
	Hash     string
	Text     string
	BookName string
	Author   string
}

var calendarYiJiPool = []string{
	"宜拼凑记忆",
	"宜静心翻页",
	"宜独处沉思",
	"宜记录灵感",
	"宜保持好奇",
	"宜忠于自我",
	"宜向光而行",
	"宜重读旧书",
	"宜漫步街头",
	"宜听雨喝茶",
	"宜整理思绪",
	"宜远离喧嚣",
	"宜慢火煮茶",
	"宜仰望星空",
	"宜温柔待己",
	"宜早睡早起",
	"宜写信给远方",
	"宜发呆十分钟",
	"宜读完一章",
	"宜与自己和解",
	"宜放慢脚步",
	"宜收藏微光",
	"宜翻开新页",
	"宜倾听风声",
	"宜重温经典",
	"宜晒晒太阳",
	"宜写下摘录",
	"宜断舍离",
	"宜留白半日",
	"宜探索未知",
	"宜惜取眼前",
	"宜微醺夜读",
	"宜保持热爱",
	"宜静候花开",
	"宜随手涂鸦",
	"宜安然入梦",
}

func getCalendarSerifFont() (*sfnt.Font, error) {
	calendarSerifOnce.Do(func() {
		calendarSerifFont, calendarSerifErr = opentype.Parse(embeddedCalendarSerifTTF)
	})
	return calendarSerifFont, calendarSerifErr
}

func calendarWallpaperPath(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "wallpapers", calendarWallpaperFileName)
}

func calendarLogPath(root string) string {
	return filepath.Join(root, "legado-box", "calendar-auto.log")
}

func appendCalendarAutoLog(root, msg string) {
	if strings.TrimSpace(root) == "" {
		return
	}
	appendRollingLogLine(&calendarLogMu, calendarLogPath(root), msg)
}

func isCalendarWallpaperActive(root string) bool {
	return isNamedCustomWallpaperActive(root, calendarWallpaperFileName)
}

func calendarPausedReason(root string) string {
	return namedCustomWallpaperPausedReason(root, calendarWallpaperFileName)
}

func (a *App) getCalendarAutoStatus() CalendarAutoStatus {
	cfg := a.getBoxConfig()
	a.mu.Lock()
	runMode := a.mode
	a.mu.Unlock()

	quotes := collectCalendarHighlightQuotes(a.root)
	ca := cfg.CalendarAuto
	st := CalendarAutoStatus{
		RunMode:    runMode,
		QuoteCount: len(quotes),
	}
	if ca == nil {
		return st
	}
	st.Enabled = ca.Enabled
	st.PrevRunMode = ca.PrevRunMode
	st.LastRenderedAt = ca.LastRenderedAt
	st.LastDate = ca.LastDate
	st.LastQuoteHash = ca.LastQuoteHash
	st.LastBookName = ca.LastBookName
	st.LastYiJi = ca.LastYiJi
	st.LastError = ca.LastError
	if ca.Enabled {
		if reason := calendarPausedReason(a.root); reason != "" {
			st.PausedReason = reason
		} else {
			st.Active = true
		}
	}
	return st
}

func collectCalendarHighlightQuotes(root string) []calendarQuote {
	all := ReadAllShelfAnnotations(root)
	if len(all.Items) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(all.Items))
	out := make([]calendarQuote, 0, len(all.Items))
	for _, it := range all.Items {
		text := compactReceiptSpace(it.Quote)
		if text == "" {
			text = compactReceiptSpace(it.Note)
		}
		if len([]rune(text)) < 4 {
			continue
		}
		sum := sha256.Sum256([]byte(text))
		hash := hex.EncodeToString(sum[:8])
		if seen[hash] {
			continue
		}
		seen[hash] = true
		out = append(out, calendarQuote{
			Hash:     hash,
			Text:     text,
			BookName: compactReceiptSpace(it.BookName),
			Author:   compactReceiptSpace(it.Author),
		})
	}
	return out
}

func cryptoRandIntn(n int) int {
	if n <= 1 {
		return 0
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err == nil {
		v := binary.BigEndian.Uint64(buf[:])
		return int(v % uint64(n))
	}
	return int((time.Now().UnixNano() & 0x7fffffffffffffff) % int64(n))
}

func pickRandomCalendarQuote(pool []calendarQuote, prevHash string) *calendarQuote {
	if len(pool) == 0 {
		return nil
	}
	cands := pool
	if prevHash != "" && len(pool) >= 2 {
		filtered := make([]calendarQuote, 0, len(pool)-1)
		for _, it := range pool {
			if it.Hash != prevHash {
				filtered = append(filtered, it)
			}
		}
		if len(filtered) > 0 {
			cands = filtered
		}
	}
	idx := cryptoRandIntn(len(cands))
	picked := cands[idx]
	return &picked
}

func pickCalendarYiJi(dateStr string) string {
	h := uint32(2166136261)
	for i := 0; i < len(dateStr); i++ {
		h ^= uint32(dateStr[i])
		h *= 16777619
	}
	return calendarYiJiPool[int(h%uint32(len(calendarYiJiPool)))]
}

func drawEllipseStrokeGray(dst *image.Gray, cx, cy, rx, ry, strokeW float64, shade uint8) {
	if dst == nil || rx <= 1 || ry <= 1 {
		return
	}
	if strokeW < 0.8 {
		strokeW = 0.8
	}
	pad := int(math.Ceil(strokeW)) + 2
	r := image.Rect(int(math.Floor(cx-rx))-pad, int(math.Floor(cy-ry))-pad, int(math.Ceil(cx+rx))+pad, int(math.Ceil(cy+ry))+pad).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	invRx2 := 1.0 / (rx * rx)
	invRy2 := 1.0 / (ry * ry)
	halfW := strokeW / 2.0

	for py := r.Min.Y; py < r.Max.Y; py++ {
		dy := float64(py) + 0.5 - cy
		off := (py-dst.Rect.Min.Y)*dst.Stride + (r.Min.X - dst.Rect.Min.X)
		for px := r.Min.X; px < r.Max.X; px++ {
			dx := float64(px) + 0.5 - cx
			f := dx*dx*invRx2 + dy*dy*invRy2 - 1.0
			g := 2.0 * math.Hypot(dx*invRx2, dy*invRy2)
			if g <= 1e-9 {
				continue
			}
			sd := math.Abs(f / g)
			dist := sd - halfW
			if dist >= 0.5 {
				continue
			}
			cov := 1.0
			if dist > -0.5 {
				cov = 0.5 - dist
			}
			idx := off + (px - r.Min.X)
			dst.Pix[idx] = uint8(math.Round(float64(shade)*cov + float64(dst.Pix[idx])*(1.0-cov)))
		}
	}
}

func drawDoubleOvalGray(dst *image.Gray, cx, cy, rx, ry, outerW, gap, innerW float64, outerShade, innerShade uint8) {
	drawEllipseStrokeGray(dst, cx, cy, rx, ry, outerW, outerShade)
	drawEllipseStrokeGray(dst, cx, cy, rx-gap, ry-gap, innerW, innerShade)
}

func drawCenteredFontText(dst *image.Gray, f *sfnt.Font, text string, cx, cy float64, px int, shade uint8) error {
	if dst == nil || f == nil || text == "" {
		return nil
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    float64(px),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return err
	}
	defer face.Close()

	bounds, _ := font.BoundString(face, text)
	centerX := float64(bounds.Min.X+bounds.Max.X) / 128.0
	centerY := float64(bounds.Min.Y+bounds.Max.Y) / 128.0
	dotX := int(math.Round(cx - centerX))
	dotY := int(math.Round(cy - centerY))

	d := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.Gray{Y: shade}),
		Face: face,
		Dot:  fixed.P(dotX, dotY),
	}
	d.DrawString(text)
	return nil
}

func drawCenteredSerifLabel(dst *image.Gray, fs *receiptFontSet, text string, cx, cy float64, px int, shade uint8) {
	if dst == nil || fs == nil || text == "" {
		return
	}
	totalW := fs.measureWidth(text, px, false)
	refFace := fs.face(false, px)
	if refFace == nil {
		return
	}
	bounds, _ := font.BoundString(refFace, text)
	centerY := float64(bounds.Min.Y+bounds.Max.Y) / 128.0
	startX := int(math.Round(cx - totalW/2.0))
	baseline := int(math.Round(cy - centerY))
	fs.drawText(dst, text, startX, baseline, px, shade, false, false, "left")
}

func drawTrackedCenteredSerifText(dst *image.Gray, fs *receiptFontSet, text string, cx float64, baseline, px int, track float64, shade uint8) {
	if dst == nil || fs == nil || text == "" {
		return
	}
	runes := []rune(text)
	widths := make([]float64, len(runes))
	totalW := 0.0
	for i, r := range runes {
		w := fs.measureWidth(string(r), px, false)
		widths[i] = w
		totalW += w
		if i > 0 {
			totalW += track
		}
	}
	curX := cx - totalW/2.0
	for i, r := range runes {
		fs.drawText(dst, string(r), int(math.Round(curX)), baseline, px, shade, false, false, "left")
		curX += widths[i] + track
	}
}

func drawTrackedFontLabel(dst *image.Gray, f *sfnt.Font, text string, x float64, cy float64, px int, track float64, shade uint8) {
	if dst == nil || f == nil || text == "" {
		return
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    float64(px),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return
	}
	defer face.Close()

	bounds, _ := font.BoundString(face, text)
	centerY := float64(bounds.Min.Y+bounds.Max.Y) / 128.0
	baseline := int(math.Round(cy - centerY))

	d := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.Gray{Y: shade}),
		Face: face,
	}
	curX := x
	for _, r := range text {
		s := string(r)
		d.Dot = fixed.P(int(math.Round(curX)), baseline)
		d.DrawString(s)
		adv, ok := face.GlyphAdvance(r)
		if ok {
			curX += float64(adv)/64.0 + track
		} else {
			curX += float64(px)*0.55 + track
		}
	}
}

func drawVerticalColumnText(dst *image.Gray, fs *receiptFontSet, text string, cx float64, centerY float64, px int, stepY, spaceGap float64, shade uint8) {
	if dst == nil || fs == nil || text == "" {
		return
	}
	runes := []rune(text)
	totalH := 0.0
	for i, r := range runes {
		if r == ' ' {
			totalH += spaceGap
		} else if i < len(runes)-1 {
			totalH += stepY
		}
	}
	// Add rough single glyph visual height around centers.
	refFace := fs.face(false, px)
	if refFace == nil {
		return
	}
	curY := centerY - totalH/2.0
	for _, r := range runes {
		if r == ' ' {
			curY += spaceGap
			continue
		}
		ch := string(r)
		useTW := fs.useTypewriterForRune(r, false)
		f := fs.face(useTW, px)
		if f == nil {
			curY += stepY
			continue
		}
		bounds, _ := font.BoundString(f, ch)
		cxOff := float64(bounds.Min.X+bounds.Max.X) / 128.0
		cyOff := float64(bounds.Min.Y+bounds.Max.Y) / 128.0
		d := font.Drawer{
			Dst:  dst,
			Src:  image.NewUniform(color.Gray{Y: shade}),
			Face: f,
			Dot:  fixed.P(int(math.Round(cx-cxOff)), int(math.Round(curY-cyOff))),
		}
		d.DrawString(ch)
		curY += stepY
	}
}

func drawCalendarCornerMarks(dst *image.Gray, W, H int, s float64) {
	m := maxInt(16, int(math.Round(38.0*s)))
	arm := maxInt(18, int(math.Round(42.0*s)))
	thick := maxInt(2, int(math.Round(2.0*s)))
	const shade = uint8(0xC6)

	// Top-left
	fillGrayRect(dst, m, m, arm, thick, shade)
	fillGrayRect(dst, m, m, thick, arm, shade)
	// Top-right
	fillGrayRect(dst, W-m-arm, m, arm, thick, shade)
	fillGrayRect(dst, W-m-thick, m, thick, arm, shade)
	// Bottom-left
	fillGrayRect(dst, m, H-m-thick, arm, thick, shade)
	fillGrayRect(dst, m, H-m-arm, thick, arm, shade)
	// Bottom-right
	fillGrayRect(dst, W-m-arm, H-m-thick, arm, thick, shade)
	fillGrayRect(dst, W-m-thick, H-m-arm, thick, arm, shade)
}

func formatCalendarBookTitle(raw string) string {
	s := compactReceiptSpace(raw)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 26 {
		s = string(runes[:25]) + "…"
	}
	if strings.HasPrefix(s, "《") && strings.HasSuffix(s, "》") {
		return s
	}
	return "《" + s + "》"
}

func truncateCalendarText(raw string, maxRunes int) string {
	s := compactReceiptSpace(raw)
	runes := []rune(s)
	if maxRunes > 1 && len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return s
}

func renderCalendarGrayImage(now time.Time, W, H int, fs *receiptFontSet, displayFont *sfnt.Font, quote *calendarQuote) (image.Image, LunarDate, string) {
	W, H = normalizePortraitSize(W, H)
	if W < 400 || H < 400 {
		W, H = 1072, 1448
	}
	s := float64(W) / 1072.0
	lunar := ComputeLunarDate(now)
	dateStr := fmt.Sprintf("%04d%02d%02d", lunar.SolarYear, lunar.SolarMonth, lunar.SolarDay)
	yiji := pickCalendarYiJi(dateStr)

	canvas := image.NewGray(image.Rect(0, 0, W, H))
	for i := range canvas.Pix {
		canvas.Pix[i] = 0xFF
	}

	drawCalendarCornerMarks(canvas, W, H, s)

	cx := float64(W) / 2.0

	// 1. Top Month Double-Outline Oval Badge
	topOvalCY := math.Round(108.0 * s)
	monthPx := maxInt(16, int(math.Round(30.0*s)))
	monthW := fs.measureWidth(lunar.SolarMonthCN, monthPx, false)
	topRx := math.Max(math.Round(88.0*s), monthW/2.0+math.Round(32.0*s))
	topRy := math.Round(32.0 * s)
	drawDoubleOvalGray(canvas, cx, topOvalCY, topRx, topRy, math.Max(1.5, 1.8*s), math.Max(4.0, 5.0*s), math.Max(1.0, 1.2*s), 0x8A, 0xB8)
	drawCenteredSerifLabel(canvas, fs, lunar.SolarMonthCN, cx, topOvalCY, monthPx, 0x55)

	// 2. Yi/Ji Line
	yijiPx := maxInt(22, int(math.Round(50.0*s)))
	yijiBaseline := int(math.Round(218.0 * s))
	drawTrackedCenteredSerifText(canvas, fs, yiji, cx, yijiBaseline, yijiPx, 6.0*s, 0x4E)

	// 3. Center Hero Zone (Giant Day Number + Vertical Lunar & GanZhi)
	heroCY := math.Round(float64(H) * 0.43)
	if quote == nil {
		heroCY = math.Round(float64(H) * 0.49)
	}

	dayStr := strconv.Itoa(lunar.SolarDay)
	dayPx := int(math.Round(360.0 * s))
	if len(dayStr) >= 2 {
		dayPx = int(math.Round(292.0 * s))
	}
	numFont := displayFont
	if numFont == nil {
		numFont = fs.serif
		if numFont == nil {
			numFont = fs.typewriter
		}
	}
	_ = drawCenteredFontText(canvas, numFont, dayStr, cx, heroCY, dayPx, 0x45)

	sidePx := maxInt(16, int(math.Round(28.0*s)))
	if lunar.LunarText != "" {
		drawVerticalColumnText(canvas, fs, lunar.LunarText, math.Round(float64(W)*0.145), heroCY, sidePx, 36.0*s, 14.0*s, 0x55)
	}
	if lunar.GanZhiFull != "" {
		drawVerticalColumnText(canvas, fs, lunar.GanZhiFull, math.Round(float64(W)*0.855), heroCY, sidePx, 35.0*s, 12.0*s, 0x55)
	}

	// 4. Lower Quote & Attribution Zone (omitted cleanly if no highlights yet)
	if quote != nil && quote.Text != "" {
		maxQuoteW := float64(W) * 0.72
		quotePx := maxInt(18, int(math.Round(36.0*s)))
		lines := wrapReceiptTextGo(quote.Text, maxQuoteW, 0, func(seg string) float64 {
			return fs.measureWidth(seg, quotePx, false)
		})
		if len(lines) > 3 {
			quotePx = maxInt(16, int(math.Round(32.0*s)))
			lines = wrapReceiptTextGo(quote.Text, maxQuoteW, 0, func(seg string) float64 {
				return fs.measureWidth(seg, quotePx, false)
			})
		}
		if len(lines) > 4 {
			quotePx = maxInt(15, int(math.Round(28.0*s)))
			lines = wrapReceiptTextGo(quote.Text, maxQuoteW, 4, func(seg string) float64 {
				return fs.measureWidth(seg, quotePx, false)
			})
		}

		maxLineW := 0.0
		for _, ln := range lines {
			w := fs.measureWidth(ln, quotePx, false)
			if w > maxLineW {
				maxLineW = w
			}
		}
		blockX := int(math.Round((float64(W) - maxLineW) / 2.0))
		quoteLH := int(math.Round(float64(quotePx) * 1.65))
		footAreaTop := int(math.Round(float64(H) * 0.88))

		attrLines := 0
		bookLabel := formatCalendarBookTitle(quote.BookName)
		if bookLabel != "" {
			attrLines++
		}
		authorLabel := truncateCalendarText(quote.Author, 28)
		if authorLabel != "" {
			attrLines++
		}
		attrH := 0
		if attrLines > 0 {
			attrH = int(math.Round(38.0*s)) + attrLines*int(math.Round(32.0*s))
		}
		blockTotalH := len(lines)*quoteLH + attrH
		quoteZoneTop := int(math.Round(float64(H) * 0.65))
		availZoneH := footAreaTop - quoteZoneTop
		startY := quoteZoneTop + maxInt(0, (availZoneH-blockTotalH)/2) + quotePx

		for i, ln := range lines {
			fs.drawText(canvas, ln, blockX, startY+i*quoteLH, quotePx, 0x1A, false, false, "left")
		}

		curAttrY := startY + (len(lines)-1)*quoteLH + int(math.Round(54.0*s))
		bookPx := maxInt(14, int(math.Round(23.0*s)))
		if bookLabel != "" {
			fs.drawText(canvas, bookLabel, W/2, curAttrY, bookPx, 0x55, false, false, "center")
			curAttrY += int(math.Round(34.0 * s))
		}
		if authorLabel != "" {
			fs.drawText(canvas, authorLabel, W/2, curAttrY, maxInt(13, int(math.Round(22.0*s))), 0x60, false, false, "center")
		}
	}

	// 5. Bottom Bar
	footCY := math.Round(float64(H) * 0.935)
	marginSide := math.Round(72.0 * s)

	brandFont := displayFont
	if brandFont == nil {
		brandFont = fs.typewriter
	}
	drawTrackedFontLabel(canvas, brandFont, "KINDLE LEGADO", marginSide, footCY, maxInt(12, int(math.Round(19.0*s))), 2.5*s, 0x8C)

	wkPx := maxInt(15, int(math.Round(26.0*s)))
	wkW := fs.measureWidth(lunar.WeekdayCN, wkPx, false)
	botRx := math.Max(math.Round(82.0*s), wkW/2.0+math.Round(28.0*s))
	botRy := math.Round(30.0 * s)
	drawDoubleOvalGray(canvas, cx, footCY, botRx, botRy, math.Max(1.5, 1.8*s), math.Max(4.0, 5.0*s), math.Max(1.0, 1.2*s), 0x8A, 0xB8)
	drawCenteredSerifLabel(canvas, fs, lunar.WeekdayCN, cx, footCY, wkPx, 0x3A)

	yearLabel := fmt.Sprintf("阅读日历 %d", lunar.SolarYear)
	yearPx := maxInt(14, int(math.Round(22.0*s)))
	yearW := fs.measureWidth(yearLabel, yearPx, false)
	drawCenteredSerifLabel(canvas, fs, yearLabel, float64(W)-marginSide-yearW/2.0, footCY, yearPx, 0x60)

	return canvas, lunar, yiji
}

func (a *App) renderCalendarWallpaperNow(now time.Time, force bool, trigger string) error {
	a.calendarRenderMu.Lock()
	defer a.calendarRenderMu.Unlock()

	tTotal := time.Now()
	cfg := a.getBoxConfig()
	ca := cfg.CalendarAuto
	if trigger != "manual" {
		if ca == nil || !ca.Enabled || !isCalendarWallpaperActive(a.root) {
			return nil
		}
	}

	bt := now.In(beijingLocation())
	todayStr := bt.Format("20060102")
	prevHash := ""
	if ca != nil {
		prevHash = ca.LastQuoteHash
	}

	fs, err := a.openReceiptFontSetCached()
	if err != nil {
		return err
	}
	defer fs.close()

	displayFont, fontErr := getCalendarSerifFont()
	if fontErr != nil {
		displayFont = nil
	}

	quotes := collectCalendarHighlightQuotes(a.root)
	picked := pickRandomCalendarQuote(quotes, prevHash)
	if !force && ca != nil && ca.LastDate == todayStr && fileExists(calendarWallpaperPath(a.root)) {
		if picked == nil || ca.LastQuoteHash != "" {
			return nil
		}
	}

	W, H := detectCalendarScreenSizeFn()
	img, _, yiji := renderCalendarGrayImage(bt, W, H, fs, displayFont, picked)
	grayImg, ok := img.(*image.Gray)
	if !ok {
		return fmt.Errorf("unexpected calendar image type")
	}

	outPath := calendarWallpaperPath(a.root)
	if err := writeGrayPNGAtomic(outPath, grayImg); err != nil {
		return fmt.Errorf("写入日历壁纸失败: %w", err)
	}
	a.syncSystemScreensaverBestEffort()

	quoteHash := ""
	bookName := ""
	if picked != nil {
		quoteHash = picked.Hash
		bookName = picked.BookName
	}

	_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
		if c.CalendarAuto == nil {
			c.CalendarAuto = &CalendarAutoConfig{}
		}
		c.CalendarAuto.LastRenderedAt = time.Now().Unix()
		c.CalendarAuto.LastDate = todayStr
		c.CalendarAuto.LastQuoteHash = quoteHash
		c.CalendarAuto.LastBookName = bookName
		c.CalendarAuto.LastYiJi = yiji
		c.CalendarAuto.LastError = ""
		return nil
	})
	a.invalidateStatusCache()

	if trigger == "" {
		trigger = "manual"
	}
	msg := fmt.Sprintf("rendered date=%s book=%q hash=%s quotes=%d trigger=%s total=%dms",
		todayStr, bookName, quoteHash, len(quotes), trigger, time.Since(tTotal).Milliseconds())
	log.Printf("calendar-auto %s", msg)
	appendCalendarAutoLog(a.root, msg)
	return nil
}

func (a *App) watchCalendarAuto() {
	var wakeStopCh chan struct{}
	var wakeCh <-chan struct{}
	var ticker *time.Ticker
	var tickerCh <-chan time.Time

	stopWake := func() {
		if wakeStopCh != nil {
			close(wakeStopCh)
			wakeStopCh = nil
		}
		wakeCh = nil
		if ticker != nil {
			ticker.Stop()
			ticker = nil
		}
		tickerCh = nil
	}
	defer stopWake()

	lastPowerdState := ""
	loggedReady := false
	logReadyOnce := func() {
		if loggedReady {
			return
		}
		loggedReady = true
		msg := fmt.Sprintf("watcher ready wakeEvent=%v", wakeCh != nil)
		log.Printf("calendar-auto %s", msg)
		appendCalendarAutoLog(a.root, msg)
	}

	syncActive := func() bool {
		cfg := a.getBoxConfig()
		ca := cfg.CalendarAuto
		active := ca != nil && ca.Enabled && isCalendarWallpaperActive(a.root)
		if !active {
			if wakeStopCh != nil || ticker != nil {
				stopWake()
				lastPowerdState = ""
				loggedReady = false
			}
			return false
		}
		if wakeStopCh == nil {
			wakeStopCh = make(chan struct{})
			wakeCh = startCalendarWakeWatcherFn(wakeStopCh)
		}
		if ticker == nil {
			ticker = time.NewTicker(calendarWatchInterval)
			tickerCh = ticker.C
		}
		logReadyOnce()
		return true
	}

	handleTrigger := func(now time.Time, force bool, trigger string) {
		if !syncActive() {
			return
		}
		if err := a.renderCalendarWallpaperNow(now, force, trigger); err != nil {
			errMsg := err.Error()
			_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
				if c.CalendarAuto != nil {
					c.CalendarAuto.LastError = errMsg
				}
				return nil
			})
			appendCalendarAutoLog(a.root, fmt.Sprintf("render error trigger=%s: %v", trigger, err))
		}
	}

	syncActive()

	for {
		select {
		case <-a.shutdownCh:
			return
		case <-a.calendarCfgCh:
			if syncActive() {
				now := time.Now()
				todayStr := now.In(beijingLocation()).Format("20060102")
				ca := a.getBoxConfig().CalendarAuto
				if ca != nil && (ca.LastDate != todayStr || !fileExists(calendarWallpaperPath(a.root))) {
					handleTrigger(now, true, "notify")
				}
			}
		case <-wakeCh:
			handleTrigger(time.Now(), true, "wake")
		case now := <-tickerCh:
			a.maybeEvictReceiptFontCache(now)
			if !syncActive() {
				continue
			}
			ca := a.getBoxConfig().CalendarAuto

			// Fallback wake detection via powerd state polling (only when lipc-wait-event is unavailable).
			if wakeCh == nil {
				curPowerd := pollPowerdStateFn()
				wokeFromPoll := false
				if curPowerd != "" {
					if lastPowerdState != "" && !strings.EqualFold(lastPowerdState, "Active") && strings.EqualFold(curPowerd, "Active") {
						wokeFromPoll = true
					}
					lastPowerdState = curPowerd
				}

				if wokeFromPoll {
					handleTrigger(now, true, "wake-poll")
					continue
				}
			}

			todayStr := now.In(beijingLocation()).Format("20060102")
			if ca.LastDate != todayStr || !fileExists(calendarWallpaperPath(a.root)) {
				handleTrigger(now, true, "date")
				continue
			}
			if ca.LastQuoteHash == "" && len(collectCalendarHighlightQuotes(a.root)) > 0 {
				handleTrigger(now, true, "quotes-ready")
			}
		}
	}
}
