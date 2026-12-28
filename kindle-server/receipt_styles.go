package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
)

func drawReceiptHLineGray(dst *image.Gray, x1, y, x2 int, shade uint8, thick int) {
	if x2 <= x1 || thick <= 0 {
		return
	}
	fillGrayRect(dst, x1, y-thick/2, x2-x1, thick, shade)
}

func drawReceiptVLineGray(dst *image.Gray, x, y1, y2 int, shade uint8, thick int) {
	if y2 <= y1 || thick <= 0 {
		return
	}
	fillGrayRect(dst, x-thick/2, y1, thick, y2-y1, shade)
}

func drawReceiptDashedHLineGray(dst *image.Gray, x1, y, x2 int, shade uint8, thick, dashLen, gapLen int) {
	if x2 <= x1 || dashLen <= 0 || thick <= 0 {
		return
	}
	if gapLen <= 0 {
		gapLen = dashLen
	}
	for x := x1; x < x2; x += dashLen + gapLen {
		end := minInt(x2, x+dashLen)
		fillGrayRect(dst, x, y-thick/2, end-x, thick, shade)
	}
}

func drawReceiptDashedRectGray(dst *image.Gray, x, y, w, h int, shade uint8) {
	if dst == nil || w <= 4 || h <= 4 {
		return
	}
	step := maxInt(4, minInt(w, h)/6)
	for px := x; px < x+w; px += step * 2 {
		fillGrayRect(dst, px, y, minInt(step, x+w-px), 1, shade)
		fillGrayRect(dst, px, y+h-1, minInt(step, x+w-px), 1, shade)
	}
	for py := y; py < y+h; py += step * 2 {
		fillGrayRect(dst, x, py, 1, minInt(step, y+h-py), shade)
		fillGrayRect(dst, x+w-1, py, 1, minInt(step, y+h-py), shade)
	}
}

func fillGrayCircle(dst *image.Gray, cx, cy, radius float64, shade uint8) {
	if dst == nil || radius <= 0 {
		return
	}
	r := image.Rect(
		int(math.Floor(cx-radius))-1,
		int(math.Floor(cy-radius))-1,
		int(math.Ceil(cx+radius))+2,
		int(math.Ceil(cy+radius))+2,
	).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	for py := r.Min.Y; py < r.Max.Y; py++ {
		off := (py-dst.Rect.Min.Y)*dst.Stride + (r.Min.X - dst.Rect.Min.X)
		for px := r.Min.X; px < r.Max.X; px++ {
			dist := math.Hypot(float64(px)+0.5-cx, float64(py)+0.5-cy)
			cov := radius + 0.5 - dist
			if cov <= 0 {
				continue
			}
			i := off + (px - r.Min.X)
			if cov >= 1 {
				dst.Pix[i] = shade
			} else {
				dst.Pix[i] = clampGrayByte(float64(shade)*cov + float64(dst.Pix[i])*(1-cov))
			}
		}
	}
}

type receiptTicketGeom struct {
	W          int
	H          int
	s          float64
	cardX      int
	cardW      int
	cardTop    int
	cardBottom int
	cardH      int
	innerL     int
	innerR     int
	innerW     int
}

const (
	legadoLogoCropX = 21
	legadoLogoCropY = 44
	legadoLogoCropW = 214
	legadoLogoCropH = 168
)

var (
	receiptPaperCacheMu sync.Mutex
	receiptPaperW       int
	receiptPaperH       int
	receiptPaperImg     *image.Gray
	receiptPaperGeom    receiptTicketGeom

	receiptLogoCacheMu sync.Mutex
	receiptLogoGrayImg *image.Gray
)

func evictReceiptPaperCardCache() {
	receiptPaperCacheMu.Lock()
	receiptPaperW = 0
	receiptPaperH = 0
	receiptPaperImg = nil
	receiptPaperGeom = receiptTicketGeom{}
	receiptPaperCacheMu.Unlock()

	receiptLogoCacheMu.Lock()
	receiptLogoGrayImg = nil
	receiptLogoCacheMu.Unlock()
}

// drawPerforatedPaperCardGray prepares a crisp light-paper backdrop with a subtle shadow and scalloped white receipt card.
func drawPerforatedPaperCardGray(W, H int) (*image.Gray, receiptTicketGeom) {
	receiptPaperCacheMu.Lock()
	if receiptPaperImg != nil && receiptPaperW == W && receiptPaperH == H {
		cached := cloneGrayImage(receiptPaperImg)
		geom := receiptPaperGeom
		receiptPaperCacheMu.Unlock()
		return cached, geom
	}
	receiptPaperCacheMu.Unlock()

	canvas := image.NewGray(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		t := float64(y) / math.Max(1.0, float64(H-1))
		bg := clampGrayByte(230.0 - 12.0*t)
		row := y * canvas.Stride
		for x := 0; x < W; x++ {
			canvas.Pix[row+x] = bg
		}
	}

	s := float64(W) / 1072.0
	cardX := int(math.Round(float64(W) * 0.022))
	cardW := W - cardX*2
	cardTop := int(math.Round(float64(H) * 0.024))
	cardBottom := int(math.Round(float64(H) * 0.976))
	cardH := cardBottom - cardTop
	padX := int(math.Round(float64(cardW) * 0.052))
	innerL := cardX + padX
	innerR := cardX + cardW - padX

	// Subtle soft shadow behind paper ticket.
	shOff := maxInt(2, int(math.Round(4.0*s)))
	fillGrayRect(canvas, cardX+shOff, cardTop+shOff, cardW, cardH, 0xB8)
	fillGrayRect(canvas, cardX+1, cardTop+1, cardW, cardH, 0xC6)
	fillGrayRect(canvas, cardX, cardTop, cardW, cardH, 0xFF)

	// Punch scalloped perforation teeth along top and bottom card edges using backdrop shades.
	teethCount := maxInt(16, int(math.Round(float64(cardW)-20.0*s)/math.Max(1.0, 42.0*s)))
	toothStep := float64(cardW) / float64(teethCount)
	toothR := 12.0 * s
	topBg := clampGrayByte(230.0 - 12.0*(float64(cardTop)/math.Max(1.0, float64(H-1))))
	botBg := clampGrayByte(230.0 - 12.0*(float64(cardBottom)/math.Max(1.0, float64(H-1))))
	for i := 0; i < teethCount; i++ {
		cx := float64(cardX) + (float64(i)+0.5)*toothStep
		fillGrayCircle(canvas, cx, float64(cardTop), toothR, topBg)
		fillGrayCircle(canvas, cx, float64(cardBottom), toothR, botBg)
	}

	geom := receiptTicketGeom{
		W:          W,
		H:          H,
		s:          s,
		cardX:      cardX,
		cardW:      cardW,
		cardTop:    cardTop,
		cardBottom: cardBottom,
		cardH:      cardH,
		innerL:     innerL,
		innerR:     innerR,
		innerW:     innerR - innerL,
	}

	receiptPaperCacheMu.Lock()
	receiptPaperW = W
	receiptPaperH = H
	receiptPaperImg = cloneGrayImage(canvas)
	receiptPaperGeom = geom
	receiptPaperCacheMu.Unlock()

	return canvas, geom
}

func loadReceiptLogoGray() *image.Gray {
	receiptLogoCacheMu.Lock()
	if receiptLogoGrayImg != nil {
		img := receiptLogoGrayImg
		receiptLogoCacheMu.Unlock()
		return img
	}
	receiptLogoCacheMu.Unlock()

	data, err := webAssetsFS.ReadFile("web/legado-logo.png")
	if err != nil {
		return nil
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	crop := image.Rect(legadoLogoCropX, legadoLogoCropY, legadoLogoCropX+legadoLogoCropW, legadoLogoCropY+legadoLogoCropH).Intersect(decoded.Bounds())
	if crop.Empty() {
		crop = decoded.Bounds()
	}
	gray := image.NewGray(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	for py := 0; py < crop.Dy(); py++ {
		for px := 0; px < crop.Dx(); px++ {
			gray.SetGray(px, py, color.GrayModel.Convert(decoded.At(crop.Min.X+px, crop.Min.Y+py)).(color.Gray))
		}
	}

	receiptLogoCacheMu.Lock()
	receiptLogoGrayImg = gray
	receiptLogoCacheMu.Unlock()
	return gray
}

func drawLegadoLogoMarkGray(dst *image.Gray, x, y, size int) int {
	drawH := maxInt(8, int(math.Round(float64(size)*0.90)))
	drawW := maxInt(10, int(math.Round(float64(drawH)*float64(legadoLogoCropW)/float64(legadoLogoCropH))))
	drawY := y + int(math.Round(float64(size-drawH)*0.80))
	if dst == nil {
		return drawW
	}
	if src := loadReceiptLogoGray(); src != nil {
		dstRect := image.Rect(x, drawY, x+drawW, drawY+drawH)
		xdraw.BiLinear.Scale(dst, dstRect, src, src.Bounds(), xdraw.Src, nil)
		return drawW
	}
	// Fallback simplified open-book + white plus mark when embedded PNG is unavailable.
	spineGap := maxInt(2, int(math.Round(float64(drawW)*0.04)))
	pageW := maxInt(4, (drawW-spineGap)/2)
	pageH := maxInt(6, int(math.Round(float64(drawH)*0.88)))
	rad := maxInt(2, int(math.Round(float64(drawH)*0.12)))
	rightX := x + pageW + spineGap
	fillRoundedGrayRect(dst, x, drawY, pageW, pageH, rad, 0x10)
	fillRoundedGrayRect(dst, rightX, drawY, drawW-pageW-spineGap, pageH, rad, 0x10)
	// White plus on right page upper-center.
	rPageW := drawW - pageW - spineGap
	armThick := maxInt(2, int(math.Round(float64(drawH)*0.14)))
	armLen := maxInt(armThick+2, int(math.Round(float64(rPageW)*0.56)))
	plusCX := rightX + rPageW/2
	plusCY := drawY + int(math.Round(float64(pageH)*0.40))
	fillGrayRect(dst, plusCX-armLen/2, plusCY-armThick/2, armLen, armThick, 0xFF)
	fillGrayRect(dst, plusCX-armThick/2, plusCY-armLen/2, armThick, armLen, 0xFF)
	// Center spine white cutout.
	fillGrayRect(dst, x+pageW, drawY, spineGap, drawH, 0xFF)
	return drawW
}

func truncateReceiptLineGo(fs *receiptFontSet, text string, maxW float64, px int, stampMode bool) string {
	lines := wrapReceiptTextGo(text, maxW, 1, func(t string) float64 {
		return fs.measureWidth(t, px, stampMode)
	})
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func fmtShortMinGo(sec int64) string {
	if sec <= 0 {
		return "0m"
	}
	mTotal := int64(math.Round(float64(sec) / 60.0))
	if mTotal < 1 {
		mTotal = 1
	}
	h := mTotal / 60
	m := mTotal % 60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("%dh%dm", h, m)
		}
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", mTotal)
}

func drawReceiptStreakValueGo(dst *image.Gray, fs *receiptFontSet, days, x, baseline int, s float64) {
	numSize := int(math.Round(46.0 * s))
	unitSize := int(math.Round(26.0 * s))
	numStr := fmt.Sprintf("%d", maxInt(0, days))
	fs.drawText(dst, numStr, x, baseline, numSize, 0x0D, true, false, "left")
	w := fs.measureWidth(numStr, numSize, true)
	fs.drawText(dst, " 天", x+int(math.Round(w)), baseline, unitSize, 0x0D, false, true, "left")
}

func receiptMetricLabel(metric string) string {
	switch metric {
	case "book":
		return "本书阅读时长"
	case "week":
		return "本周阅读时长"
	case "total":
		return "累计阅读时长"
	case "streak":
		return "连续阅读天数"
	default:
		return "今日阅读时长"
	}
}

func drawReceiptMetricValueGo(dst *image.Gray, fs *receiptFontSet, metric string, x, baseline, maxW int, s float64, todaySec, bookTotalSec int64, stats ReadingStatsResponse) {
	switch metric {
	case "streak":
		drawReceiptStreakValueGo(dst, fs, stats.CurrentStreak, x, baseline, s)
	case "book":
		drawReceiptDurationValueGo(dst, fs, bookTotalSec, x, baseline, maxW, s)
	case "week":
		drawReceiptDurationValueGo(dst, fs, maxInt64(0, stats.WeekSec), x, baseline, maxW, s)
	case "total":
		drawReceiptDurationValueGo(dst, fs, maxInt64(0, stats.TotalSec), x, baseline, maxW, s)
	default:
		drawReceiptDurationValueGo(dst, fs, todaySec, x, baseline, maxW, s)
	}
}

// =========================================================================
// Style 2: Period Reading Bill (周期账单)
// =========================================================================

type periodBillBookItem struct {
	ID       string
	Name     string
	Author   string
	Sec      int64
	LastDate string
	Pct      int
	Finished bool
	HasPct   bool
	Quote    string
}

func fmtPeriodRangeLabel(start, end time.Time) string {
	if start.Year() != end.Year() {
		return fmt.Sprintf("%s – %s", start.Format("2006.01.02"), end.Format("2006.01.02"))
	}
	return fmt.Sprintf("%s – %s", start.Format("2006.01.02"), end.Format("01.02"))
}

func periodRangeBounds(now time.Time, period string) (startStr, endStr, titleLabel, subLabel string) {
	switch normalizeBillPeriod(period) {
	case "7d":
		start := now.AddDate(0, 0, -6)
		return start.Format("20060102"), now.Format("20060102"), "近七日书单",
			fmtPeriodRangeLabel(start, now)
	case "month":
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		return start.Format("20060102"), now.Format("20060102"), "本月书单",
			fmtPeriodRangeLabel(start, now)
	default: // "week"
		wd := int(now.Weekday())
		if wd == 0 {
			wd = 7
		}
		start := now.AddDate(0, 0, -(wd - 1))
		end := start.AddDate(0, 0, 6)
		return start.Format("20060102"), end.Format("20060102"), "本周书单",
			fmtPeriodRangeLabel(start, end)
	}
}

func computePeriodBillTotals(stats ReadingStatsResponse, allBooksSec int64, startStr, endStr string) (periodTotalSec int64, activeDays int, avgSec int64) {
	var periodDailySec int64
	for _, d := range stats.Daily {
		if d.Date >= startStr && d.Date <= endStr && d.Sec > 0 {
			periodDailySec += d.Sec
			activeDays++
		}
	}
	periodTotalSec = periodDailySec
	if allBooksSec > periodTotalSec {
		periodTotalSec = allBooksSec
	}
	if activeDays > 0 {
		avgSec = periodTotalSec / int64(activeDays)
	}
	return periodTotalSec, activeDays, avgSec
}

func renderPeriodBillGray(root string, now time.Time, W, H int, fs *receiptFontSet, stats ReadingStatsResponse, rc *ReceiptAutoConfig) *image.Gray {
	canvas, g := drawPerforatedPaperCardGray(W, H)
	s := g.s

	period := "week"
	limit := 5
	showExcerpt := true
	showProgress := true
	if rc != nil {
		period = normalizeBillPeriod(rc.BillPeriod)
		limit = normalizeBillLimit(rc.BillLimit)
		showExcerpt = receiptBillShowExcerptEnabled(rc)
		showProgress = receiptBillShowProgressEnabled(rc)
	}

	startStr, endStr, titleLabel, subLabel := periodRangeBounds(now, period)
	shelf := ReadLegadoShelf(root)
	shelfByID := make(map[string]ShelfBook, len(shelf))
	for _, sb := range shelf {
		shelfByID[sb.ID] = sb
	}

	var items []periodBillBookItem
	for _, bs := range stats.Books {
		var pSec int64
		var pLast string
		if len(bs.Daily) > 0 {
			for _, d := range bs.Daily {
				if d.Date >= startStr && d.Date <= endStr && d.Sec > 0 {
					pSec += d.Sec
					if d.Date > pLast {
						pLast = d.Date
					}
				}
			}
		} else if bs.LastDate >= startStr && bs.LastDate <= endStr {
			pSec = bs.RecentSec
			if pSec <= 0 {
				pSec = bs.TotalSec
			}
			pLast = bs.LastDate
		}
		if pSec <= 0 {
			continue
		}
		it := periodBillBookItem{
			ID:       bs.ID,
			Name:     bs.Name,
			Author:   bs.Author,
			Sec:      pSec,
			LastDate: pLast,
			Finished: bs.Finished,
		}
		if sb, ok := shelfByID[bs.ID]; ok {
			if sb.Name != "" {
				it.Name = sb.Name
			}
			if sb.Author != "" {
				it.Author = sb.Author
			}
			it.Finished = sb.Finished
			if sb.Finished {
				it.Pct = 100
				it.HasPct = true
			} else if sb.ProgressPct >= 0 {
				it.Pct = minInt(100, sb.ProgressPct)
				it.HasPct = true
			}
		}
		if showExcerpt {
			notes := extractReceiptNotesForBook(root, bs.ID)
			if len(notes) > 0 {
				if notes[0].Quote != "" {
					it.Quote = notes[0].Quote
				} else if notes[0].Note != "" {
					it.Quote = notes[0].Note
				}
			}
		}
		items = append(items, it)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Sec != items[j].Sec {
			return items[i].Sec > items[j].Sec
		}
		if items[i].LastDate != items[j].LastDate {
			return items[i].LastDate > items[j].LastDate
		}
		return items[i].Name < items[j].Name
	})
	totalBookCount := len(items)
	var allBooksSec int64
	for _, it := range items {
		allBooksSec += it.Sec
	}
	if len(items) > limit {
		items = items[:limit]
	}

	totalBillSec, activeDays, avgSec := computePeriodBillTotals(stats, allBooksSec, startStr, endStr)

	// Header
	topY := g.cardTop + int(math.Round(44.0*s))
	logoSize := int(math.Round(44.0 * s))
	drawnW := drawLegadoLogoMarkGray(canvas, g.innerL, topY, logoSize)
	fs.drawText(canvas, "LEGADO PLUS", g.innerL+drawnW+int(math.Round(12.0*s)), topY+int(math.Round(29.0*s)), int(math.Round(20.0*s)), 0x1E, true, false, "left")

	fs.drawText(canvas, "统计周期："+subLabel, g.innerL, topY+int(math.Round(86.0*s)), int(math.Round(21.0*s)), 0x44, true, false, "left")
	activeBookMeta := fmt.Sprintf("阅读活跃：%d 天  ·  书目 %d 本", activeDays, totalBookCount)
	if totalBookCount == 0 && totalBillSec > 0 {
		activeBookMeta = fmt.Sprintf("阅读活跃：%d 天  ·  未分书统计", activeDays)
	}
	fs.drawText(canvas, activeBookMeta, g.innerL, topY+int(math.Round(120.0*s)), int(math.Round(21.0*s)), 0x44, true, false, "left")

	fs.drawText(canvas, "阅读账单", g.innerR, topY+int(math.Round(62.0*s)), int(math.Round(60.0*s)), 0x0D, false, true, "right")
	fs.drawText(canvas, "READING BILL · "+titleLabel, g.innerR, topY+int(math.Round(102.0*s)), int(math.Round(23.0*s)), 0x33, true, true, "right")

	rule1Y := topY + int(math.Round(150.0*s))
	drawReceiptHLineGray(canvas, g.innerL, rule1Y, g.innerR, 0x14, maxInt(2, int(math.Round(2.5*s))))

	thY := rule1Y + int(math.Round(34.0*s))
	colAuthorR := g.innerR - int(math.Round(176.0*s))
	thPx := int(math.Round(20.0 * s))
	fs.drawText(canvas, "书目明细", g.innerL, thY, thPx, 0x55, false, true, "left")
	fs.drawText(canvas, "作者", colAuthorR, thY, thPx, 0x55, false, true, "right")
	fs.drawText(canvas, "阅读时长", g.innerR, thY, thPx, 0x55, false, true, "right")

	rule2Y := thY + int(math.Round(18.0*s))
	drawReceiptHLineGray(canvas, g.innerL, rule2Y, g.innerR, 0xBD, maxInt(1, int(math.Round(1.5*s))))

	footY := g.cardBottom - int(math.Round(36.0*s))
	botAreaTop := g.cardBottom - int(math.Round(208.0*s))
	drawReceiptHLineGray(canvas, g.innerL, botAreaTop, g.innerR, 0x14, maxInt(2, int(math.Round(2.5*s))))

	listTop := rule2Y + int(math.Round(26.0*s))
	listBot := botAreaTop - int(math.Round(16.0*s))

	if len(items) == 0 {
		midY := (listTop + listBot) / 2
		emptyBillText := titleLabel + "暂无阅读记录"
		if totalBillSec > 0 {
			emptyBillText = "本周期记录均来自未分书外部导入"
		}
		fs.drawText(canvas, emptyBillText, g.cardX+g.cardW/2, midY, int(math.Round(28.0*s)), 0x55, false, true, "center")
	} else {
		slotH := maxInt(int(math.Round(110.0*s)), (listBot-listTop)/len(items))
		quoteMaxLines := 1
		if limit <= 3 {
			quoteMaxLines = 2
		}
		numPx := int(math.Round(24.0 * s))
		titlePx := int(math.Round(28.0 * s))
		authorPx := int(math.Round(20.0 * s))
		quotePx := int(math.Round(20.0 * s))
		progPx := int(math.Round(18.0 * s))

		for idx, bk := range items {
			y0 := listTop + idx*slotH
			numStr := fmt.Sprintf("NO.%d", idx+1)
			fs.drawText(canvas, numStr, g.innerL, y0+int(math.Round(28.0*s)), numPx, 0x0D, true, true, "left")
			numW := int(math.Round(fs.measureWidth(numStr, numPx, true))) + int(math.Round(14.0*s))

			durStr := fmtCompactDurationGo(bk.Sec)
			fs.drawText(canvas, durStr, g.innerR, y0+int(math.Round(28.0*s)), numPx, 0x11, true, true, "right")
			if bk.Author != "" {
				authorTrim := truncateReceiptLineGo(fs, bk.Author, 170.0*s, authorPx, false)
				fs.drawText(canvas, authorTrim, colAuthorR, y0+int(math.Round(27.0*s)), authorPx, 0x55, false, false, "right")
			}

			titleMaxW := float64(colAuthorR - int(math.Round(190.0*s)) - (g.innerL + numW))
			if titleMaxW < 200.0*s {
				titleMaxW = 200.0 * s
			}
			titleTrim := truncateReceiptLineGo(fs, bk.Name, titleMaxW, titlePx, false)
			fs.drawText(canvas, titleTrim, g.innerL+numW, y0+int(math.Round(29.0*s)), titlePx, 0x0D, false, true, "left")

			subY := y0 + int(math.Round(62.0*s))
			if showExcerpt && bk.Quote != "" {
				qLines := wrapReceiptTextGo("摘："+bk.Quote, float64(g.innerW)-24.0*s, quoteMaxLines, func(t string) float64 {
					return fs.measureWidth(t, quotePx, false)
				})
				for li, ln := range qLines {
					fs.drawText(canvas, ln, g.innerL, subY+li*int(math.Round(27.0*s)), quotePx, 0x4A, false, false, "left")
				}
				subY += len(qLines)*int(math.Round(27.0*s)) + int(math.Round(6.0*s))
			}

			if showProgress && bk.HasPct {
				progText := fmt.Sprintf("进度 %d%%", bk.Pct)
				if bk.Finished {
					progText = "进度 100% · 已读完"
				}
				fs.drawText(canvas, progText, g.innerL, subY+int(math.Round(4.0*s)), progPx, 0x44, true, false, "left")
				pw := int(math.Round(fs.measureWidth(progText, progPx, true))) + int(math.Round(14.0*s))
				barW := minInt(int(math.Round(200.0*s)), g.innerW-pw-int(math.Round(20.0*s)))
				if barW > int(math.Round(60.0*s)) {
					barH := maxInt(4, int(math.Round(6.0*s)))
					barY := subY - int(math.Round(4.0*s))
					fillGrayRect(canvas, g.innerL+pw, barY, barW, barH, 0xD8)
					fillW := int(math.Round(float64(barW*bk.Pct) / 100.0))
					if fillW > 0 {
						fillGrayRect(canvas, g.innerL+pw, barY, fillW, barH, 0x18)
					}
				}
			}

			if idx < len(items)-1 {
				drawReceiptDashedHLineGray(canvas, g.innerL, y0+slotH-int(math.Round(12.0*s)), g.innerR, 0xD4, maxInt(1, int(math.Round(1.2*s))), maxInt(3, int(math.Round(5.0*s))), maxInt(3, int(math.Round(5.0*s))))
			}
		}
	}

	// Bottom Barcode + Total
	todayStr := now.Format("20060102")
	bcW := int(math.Round(float64(g.innerW) * 0.48))
	bcH := int(math.Round(74.0 * s))
	bcY := botAreaTop + int(math.Round(34.0*s))
	drawReceiptBarcodeGo(canvas, g.innerL, bcY, bcW, bcH, fmt.Sprintf("%s|%s|%d", todayStr, period, len(items)))
	fs.drawText(canvas, fmt.Sprintf("周期阅读明细 · %s", todayStr), g.innerL, footY, int(math.Round(17.0*s)), 0x44, true, false, "left")

	sumBoxX := g.innerL + bcW + int(math.Round(38.0*s))
	sumBoxW := g.innerR - sumBoxX
	fs.drawText(canvas, "账单合计", sumBoxX, botAreaTop+int(math.Round(48.0*s)), int(math.Round(22.0*s)), 0x44, false, true, "left")
	drawReceiptDurationValueGo(canvas, fs, totalBillSec, sumBoxX, botAreaTop+int(math.Round(108.0*s)), sumBoxW, s)
	fs.drawText(canvas, "活跃日均 "+fmtCompactDurationGo(avgSec), sumBoxX, footY, int(math.Round(19.0*s)), 0x66, false, false, "left")

	return canvas
}

// =========================================================================
// Style 3: Monthly Reading Calendar (月度书历)
// =========================================================================

func drawCalendarContArrowGray(dst *image.Gray, x, y, h int, shade uint8, s float64) int {
	// Borrow left padding for a longer shaft without shifting the book title.
	armW := maxInt(6, int(math.Round(8*s)))
	inset := int(math.Round(3 * s))
	t := maxInt(1, int(math.Round(1.8*s)))
	head := maxInt(2, int(math.Round(4*s)))
	stem := int(math.Round(7 * s))
	top := y + (h-stem-t-head)/2
	mid := top + stem
	fillGrayRect(dst, x-inset, top, t, stem, shade)
	fillGrayRect(dst, x-inset, mid, armW+inset, t, shade)
	for d := 1; d <= head; d++ {
		left := x + armW - d - t
		fillGrayRect(dst, left, mid-d, t, 1, shade)
		fillGrayRect(dst, left, mid+t-1+d, t, 1, shade)
	}
	return armW + int(math.Round(4*s))
}

type calMonthBook struct {
	ID       string
	Name     string
	MonthSec int64
	Daily    []int64
}

func collectCalendarMonthData(now time.Time, stats ReadingStatsResponse, shelfNameByID map[string]string) (daySums []int64, monthBooks []calMonthBook, monthTotalSec int64, monthActiveDays int) {
	yr, mon, _ := now.Date()
	monthPrefix := now.Format("200601")
	daysInMonth := time.Date(yr, mon+1, 0, 0, 0, 0, 0, now.Location()).Day()

	daySums = make([]int64, daysInMonth+1)
	hasGlobalDay := make([]bool, daysInMonth+1)
	for _, d := range stats.Daily {
		if strings.HasPrefix(d.Date, monthPrefix) && len(d.Date) == 8 && d.Sec > 0 {
			dayNum := 0
			_, _ = fmt.Sscanf(d.Date[6:8], "%d", &dayNum)
			if dayNum >= 1 && dayNum <= daysInMonth {
				daySums[dayNum] += d.Sec
				hasGlobalDay[dayNum] = true
			}
		}
	}

	for _, bs := range stats.Books {
		daily := make([]int64, daysInMonth+1)
		var mSec int64
		for _, d := range bs.Daily {
			if strings.HasPrefix(d.Date, monthPrefix) && len(d.Date) == 8 && d.Sec > 0 {
				dayNum := 0
				_, _ = fmt.Sscanf(d.Date[6:8], "%d", &dayNum)
				if dayNum >= 1 && dayNum <= daysInMonth {
					daily[dayNum] += d.Sec
					mSec += d.Sec
					if !hasGlobalDay[dayNum] {
						daySums[dayNum] += d.Sec
					}
				}
			}
		}
		if mSec <= 0 {
			continue
		}
		name := bs.Name
		if sn := shelfNameByID[bs.ID]; sn != "" {
			name = sn
		}
		monthBooks = append(monthBooks, calMonthBook{
			ID:       bs.ID,
			Name:     name,
			MonthSec: mSec,
			Daily:    daily,
		})
	}
	sort.Slice(monthBooks, func(i, j int) bool {
		if monthBooks[i].MonthSec != monthBooks[j].MonthSec {
			return monthBooks[i].MonthSec > monthBooks[j].MonthSec
		}
		return monthBooks[i].Name < monthBooks[j].Name
	})

	for d := 1; d <= daysInMonth; d++ {
		if daySums[d] > 0 {
			monthTotalSec += daySums[d]
			monthActiveDays++
		}
	}
	return daySums, monthBooks, monthTotalSec, monthActiveDays
}

func renderReadingCalendarGray(root string, now time.Time, W, H int, fs *receiptFontSet, stats ReadingStatsResponse, rc *ReceiptAutoConfig) *image.Gray {
	canvas := image.NewGray(image.Rect(0, 0, W, H))
	for i := range canvas.Pix {
		canvas.Pix[i] = 0xFF
	}
	s := float64(W) / 1072.0

	weekStart := "mon"
	showDailyMin := true
	maxBars := 2
	if rc != nil {
		weekStart = normalizeCalWeekStart(rc.CalWeekStart)
		showDailyMin = receiptCalShowDailyMinEnabled(rc)
		maxBars = normalizeCalMaxBars(rc.CalMaxBars)
	}

	yr, mon, todayDay := now.Date()
	daysInMonth := time.Date(yr, mon+1, 0, 0, 0, 0, 0, now.Location()).Day()
	firstWeekdaySun0 := int(time.Date(yr, mon, 1, 0, 0, 0, 0, now.Location()).Weekday())

	shelf := ReadLegadoShelf(root)
	shelfNameByID := make(map[string]string, len(shelf))
	for _, sb := range shelf {
		if sb.Name != "" {
			shelfNameByID[sb.ID] = sb.Name
		}
	}

	daySums, monthBooks, monthTotalSec, monthActiveDays := collectCalendarMonthData(now, stats, shelfNameByID)

	padX := int(math.Round(54.0 * s))
	innerL := padX
	innerR := W - padX
	innerW := innerR - innerL
	topY := int(math.Round(58.0 * s))

	monthEn := strings.ToUpper(mon.String()[:3])
	fs.drawText(canvas, fmt.Sprintf("%d月 · %s %d", int(mon), monthEn, yr), innerL, topY+int(math.Round(48.0*s)), int(math.Round(58.0*s)), 0x0D, false, true, "left")
	fs.drawText(canvas, "LEGADO PLUS  ·  READING CALENDAR", innerL, topY+int(math.Round(86.0*s)), int(math.Round(20.0*s)), 0x55, true, false, "left")

	// Right 3-stat summary box
	statW := int(math.Round(350.0 * s))
	statX := innerR - statW
	statH := int(math.Round(86.0 * s))
	strokeRoundedGrayRect(canvas, statX, topY+int(math.Round(4.0*s)), statW, statH, int(math.Round(8.0*s)), math.Max(1.0, 1.5*s), 0x18)
	statCols := [][2]string{
		{"本月活跃", fmt.Sprintf("%d 天", monthActiveDays)},
		{"本月时长", fmtShortMinGo(monthTotalSec)},
		{"连续阅读", fmt.Sprintf("%d 天", stats.CurrentStreak)},
	}
	for i, sc := range statCols {
		cx := statX + int(math.Round(float64(statW)/3.0*float64(i)+float64(statW)/6.0))
		if i > 0 {
			divX := statX + int(math.Round(float64(statW)/3.0*float64(i)))
			drawReceiptVLineGray(canvas, divX, topY+int(math.Round(18.0*s)), topY+int(math.Round(76.0*s)), 0xD4, maxInt(1, int(math.Round(s))))
		}
		fs.drawText(canvas, sc[0], cx, topY+int(math.Round(34.0*s)), int(math.Round(17.0*s)), 0x66, false, false, "center")
		fs.drawText(canvas, sc[1], cx, topY+int(math.Round(68.0*s)), int(math.Round(24.0*s)), 0x0D, true, true, "center")
	}

	weekLabels := []string{"一", "二", "三", "四", "五", "六", "日"}
	if weekStart == "sun" {
		weekLabels = []string{"日", "一", "二", "三", "四", "五", "六"}
	}
	headerY := topY + int(math.Round(136.0*s))
	colW := float64(innerW) / 7.0
	for idx, lbl := range weekLabels {
		cx := innerL + int(math.Round((float64(idx)+0.5)*colW))
		fs.drawText(canvas, lbl, cx, headerY, int(math.Round(22.0*s)), 0x22, false, true, "center")
	}

	gridTop := headerY + int(math.Round(18.0*s))
	footRuleY := H - int(math.Round(102.0*s))
	gridBot := footRuleY - int(math.Round(22.0*s))

	startOffset := firstWeekdaySun0
	if weekStart == "mon" {
		if firstWeekdaySun0 == 0 {
			startOffset = 6
		} else {
			startOffset = firstWeekdaySun0 - 1
		}
	}
	numRows := (startOffset + daysInMonth + 6) / 7
	totalCells := numRows * 7
	rowH := float64(gridBot-gridTop) / float64(numRows)

	drawReceiptHLineGray(canvas, innerL, gridTop, innerR, 0x14, maxInt(2, int(math.Round(2.5*s))))
	for r := 1; r < numRows; r++ {
		ry := gridTop + int(math.Round(float64(r)*rowH))
		drawReceiptHLineGray(canvas, innerL, ry, innerR, 0xCF, maxInt(1, int(math.Round(1.2*s))))
	}
	drawReceiptHLineGray(canvas, innerL, gridBot, innerR, 0x14, maxInt(2, int(math.Round(2.5*s))))
	for col := 0; col <= 7; col++ {
		gx := innerL + int(math.Round(float64(col)*colW))
		shade := uint8(0xE0)
		if col == 0 || col == 7 {
			shade = 0xD6
		}
		drawReceiptVLineGray(canvas, gx, gridTop, gridBot, shade, maxInt(1, int(math.Round(s))))
	}

	// Day numbers & daily minutes
	for cell := 0; cell < totalCells; cell++ {
		r := cell / 7
		col := cell % 7
		day := cell - startOffset + 1
		if day < 1 || day > daysInMonth {
			continue
		}
		cx := innerL + int(math.Round(float64(col)*colW))
		cy := gridTop + int(math.Round(float64(r)*rowH))
		isToday := day == todayDay
		isFuture := day > todayDay

		if isToday {
			bx := cx + int(math.Round(8.0*s))
			by := cy + int(math.Round(8.0*s))
			bw := int(math.Round(34.0 * s))
			bh := int(math.Round(30.0 * s))
			fillRoundedGrayRect(canvas, bx, by, bw, bh, int(math.Round(6.0*s)), 0x11)
			fs.drawText(canvas, fmt.Sprintf("%d", day), bx+bw/2, cy+int(math.Round(30.0*s)), int(math.Round(20.0*s)), 0xFF, true, true, "center")
		} else {
			shade := uint8(0x11)
			if isFuture {
				shade = 0xAE
			}
			fs.drawText(canvas, fmt.Sprintf("%d", day), cx+int(math.Round(10.0*s)), cy+int(math.Round(30.0*s)), int(math.Round(21.0*s)), shade, true, false, "left")
		}
		if showDailyMin && daySums[day] > 0 {
			rightEdge := innerL + int(math.Round(float64(col+1)*colW)) - int(math.Round(8.0*s))
			fs.drawText(canvas, fmtShortMinGo(daySums[day]), rightEdge, cy+int(math.Round(29.0*s)), int(math.Round(17.0*s)), 0x55, true, false, "right")
		}
	}

	// Book span bars per week row
	type calBarStyle struct {
		bg     uint8
		fg     uint8
		border uint8
		hasBdr bool
	}
	barStyles := []calBarStyle{
		{bg: 0x16, fg: 0xFF, hasBdr: false},
		{bg: 0x66, fg: 0xFF, hasBdr: false},
		{bg: 0xEB, fg: 0x11, border: 0x9E, hasBdr: true},
		{bg: 0x38, fg: 0xFF, hasBdr: false},
		{bg: 0xF7, fg: 0x11, border: 0x33, hasBdr: true},
	}

	barAreaTopOff := int(math.Round(46.0 * s))
	barH := int(math.Round(42.0 * s))
	barGap := int(math.Round(9.0 * s))
	if maxBars == 3 {
		barH = int(math.Round(34.0 * s))
		barGap = int(math.Round(6.0 * s))
	}
	if numRows >= 6 {
		barH = int(math.Round(float64(barH) * 0.84))
		barGap = maxInt(4, int(math.Round(float64(barGap)*0.8)))
	}
	barFontPx := int(math.Round(18.0 * s))
	if maxBars == 3 {
		barFontPx = int(math.Round(17.0 * s))
	}

	type calSegment struct {
		bIdx        int
		name        string
		startCol    int
		endCol      int
		span        int
		isContinued bool
	}

	for r := 0; r < numRows; r++ {
		rowY := gridTop + int(math.Round(float64(r)*rowH))
		var rowDays [7]int
		for col := 0; col < 7; col++ {
			d := r*7 + col - startOffset + 1
			if d >= 1 && d <= daysInMonth {
				rowDays[col] = d
			}
		}

		var segments []calSegment
		for bIdx, bk := range monthBooks {
			startCol := -1
			for col := 0; col <= 7; col++ {
				active := false
				if col < 7 && rowDays[col] > 0 && bk.Daily[rowDays[col]] > 0 {
					active = true
				}
				if active && startCol == -1 {
					startCol = col
				} else if !active && startCol != -1 {
					endCol := col - 1
					firstDay := rowDays[startCol]
					continued := firstDay > 1 && bk.Daily[firstDay-1] > 0
					segments = append(segments, calSegment{
						bIdx:        bIdx,
						name:        bk.Name,
						startCol:    startCol,
						endCol:      endCol,
						span:        endCol - startCol + 1,
						isContinued: continued,
					})
					startCol = -1
				}
			}
		}

		sort.Slice(segments, func(i, j int) bool {
			if segments[i].startCol != segments[j].startCol {
				return segments[i].startCol < segments[j].startCol
			}
			if segments[i].span != segments[j].span {
				return segments[i].span > segments[j].span
			}
			return segments[i].bIdx < segments[j].bIdx
		})

		var laneBusy [7][3]bool
		for _, seg := range segments {
			chosenLane := -1
			for lane := 0; lane < maxBars; lane++ {
				ok := true
				for col := seg.startCol; col <= seg.endCol; col++ {
					if laneBusy[col][lane] {
						ok = false
						break
					}
				}
				if ok {
					chosenLane = lane
					break
				}
			}
			if chosenLane == -1 {
				continue
			}
			for col := seg.startCol; col <= seg.endCol; col++ {
				laneBusy[col][chosenLane] = true
			}

			bx := innerL + int(math.Round(float64(seg.startCol)*colW)) + int(math.Round(4.0*s))
			bxEnd := innerL + int(math.Round(float64(seg.endCol+1)*colW)) - int(math.Round(4.0*s))
			bw := maxInt(int(math.Round(24.0*s)), bxEnd-bx)
			by := rowY + barAreaTopOff + chosenLane*(barH+barGap)
			st := barStyles[seg.bIdx%len(barStyles)]

			fillRoundedGrayRect(canvas, bx, by, bw, barH, maxInt(2, int(math.Round(4.0*s))), st.bg)
			if st.hasBdr {
				strokeRoundedGrayRect(canvas, bx, by, bw, barH, maxInt(2, int(math.Round(4.0*s))), math.Max(1.0, 1.2*s), st.border)
			}

			textX := bx + int(math.Round(7.0*s))
			availTextW := float64(bw) - 14.0*s
			if seg.isContinued {
				arrowW := drawCalendarContArrowGray(canvas, textX, by, barH, st.fg, s)
				textX += arrowW
				availTextW -= float64(arrowW)
			}
			if availTextW > 12.0*s {
				title := truncateReceiptLineGo(fs, seg.name, availTextW, barFontPx, false)
				fs.drawText(canvas, title, textX, by+int(math.Round(float64(barH)*0.68)), barFontPx, st.fg, false, false, "left")
			}
		}
	}

	drawReceiptHLineGray(canvas, innerL, footRuleY, innerR, 0x14, maxInt(2, int(math.Round(2.0*s))))
	var avgMin int64
	if monthActiveDays > 0 {
		avgMin = int64(math.Round(float64(monthTotalSec) / float64(monthActiveDays) / 60.0))
	}
	footSummary := fmt.Sprintf("本月阅读 %d 天  ·  %s  ·  %d 本书  ·  日均 %d 分钟",
		monthActiveDays, fmtCompactDurationGo(monthTotalSec), len(monthBooks), avgMin)
	if len(monthBooks) == 0 && monthTotalSec > 0 {
		footSummary = fmt.Sprintf("本月阅读 %d 天  ·  %s  ·  未分书导入  ·  日均 %d 分钟",
			monthActiveDays, fmtCompactDurationGo(monthTotalSec), avgMin)
	}
	fs.drawText(canvas, footSummary, innerL, footRuleY+int(math.Round(46.0*s)), int(math.Round(22.0*s)), 0x11, false, false, "left")
	fs.drawText(canvas, fmt.Sprintf("%04d.%02d", yr, int(mon)), innerR, footRuleY+int(math.Round(46.0*s)), int(math.Round(20.0*s)), 0x55, true, false, "right")

	return canvas
}

// =========================================================================
// Style 4: Reading Pulse (阅读脉搏)
// =========================================================================

type pulseTopBookEntry struct {
	name string
	sec  int64
}

func selectPulseTopBooks(books []ReadingBookStat, topMode string, limit int) []pulseTopBookEntry {
	mode := normalizePulseTopMode(topMode)
	type rankedEntry struct {
		name         string
		primarySec   int64
		secondarySec int64
	}
	var list []rankedEntry
	for _, bs := range books {
		var primary, secondary int64
		if mode == "total" {
			primary = bs.TotalSec
			secondary = bs.YearSec
		} else {
			primary = bs.YearSec
			secondary = bs.TotalSec
		}
		if primary > 0 {
			list = append(list, rankedEntry{
				name:         bs.Name,
				primarySec:   primary,
				secondarySec: secondary,
			})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].primarySec != list[j].primarySec {
			return list[i].primarySec > list[j].primarySec
		}
		if list[i].secondarySec != list[j].secondarySec {
			return list[i].secondarySec > list[j].secondarySec
		}
		return list[i].name < list[j].name
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	out := make([]pulseTopBookEntry, len(list))
	for i, it := range list {
		out[i] = pulseTopBookEntry{name: it.name, sec: it.primarySec}
	}
	return out
}

// pulseHeatmapColumnMonth returns the calendar month a Mon-Sun heatmap column
// belongs to by its majority-of-week day (Thursday = Monday + 3 days), clamped
// to today so future dashed cells in the last column never leak next month early.
func pulseHeatmapColumnMonth(colMon, today time.Time) time.Month {
	ref := colMon.AddDate(0, 0, 3)
	if ref.After(today) {
		ref = today
	}
	return ref.Month()
}

func computePulseAvgMin(scopeSec int64, scopeActiveDays int, isTotalScope bool, fallbackAvgDailySec int64) int64 {
	if scopeActiveDays > 0 {
		return int64(math.Round(float64(scopeSec) / float64(scopeActiveDays) / 60.0))
	}
	if isTotalScope && fallbackAvgDailySec > 0 {
		return int64(math.Round(float64(fallbackAvgDailySec) / 60.0))
	}
	return 0
}

func renderReadingPulseGray(root string, now time.Time, W, H int, fs *receiptFontSet, book ShelfBook, pct int, stats ReadingStatsResponse, rc *ReceiptAutoConfig) *image.Gray {
	canvas, g := drawPerforatedPaperCardGray(W, H)
	s := g.s

	pulseRange := "16w"
	showTodayWeek := true
	showCurrent := true
	showTop := true
	pulseTopMode := "year"
	if rc != nil {
		pulseRange = normalizePulseRange(rc.PulseRange)
		showTodayWeek = receiptPulseShowTodayWeekEnabled(rc)
		showCurrent = receiptPulseShowCurrentEnabled(rc)
		showTop = receiptPulseShowTopEnabled(rc)
		pulseTopMode = normalizePulseTopMode(rc.PulseTopMode)
	}

	yr := now.Year()
	yrPrefix := fmt.Sprintf("%04d", yr)
	todayStr := now.Format("20060102")
	dateDot := now.Format("2006.01.02")

	dailyMap := make(map[string]int64, len(stats.Daily))
	var yearSec int64
	var totalDailySec int64
	yearActiveDays := 0
	var monthlySec [12]int64
	for _, d := range stats.Daily {
		if d.Sec <= 0 {
			continue
		}
		dailyMap[d.Date] += d.Sec
		totalDailySec += d.Sec
		if strings.HasPrefix(d.Date, yrPrefix) && len(d.Date) == 8 {
			yearSec += d.Sec
			yearActiveDays++
			mIdx := 0
			_, _ = fmt.Sscanf(d.Date[4:6], "%d", &mIdx)
			if mIdx >= 1 && mIdx <= 12 {
				monthlySec[mIdx-1] += d.Sec
			}
		}
	}
	if yearSec == 0 {
		for _, ys := range stats.Years {
			if ys.Year == yr && ys.Sec > 0 {
				yearSec = ys.Sec
				break
			}
		}
	}
	isTotalScope := pulseTopMode == "total"
	totalSec := maxInt64(0, stats.TotalSec)
	if totalSec < totalDailySec {
		totalSec = totalDailySec
	}
	if totalSec < yearSec {
		totalSec = yearSec
	}
	totalActiveDays := stats.ActiveDays
	if totalActiveDays <= 0 {
		totalActiveDays = len(dailyMap)
	}
	if totalActiveDays < yearActiveDays {
		totalActiveDays = yearActiveDays
	}

	scopeSec := yearSec
	scopeActiveDays := yearActiveDays
	scopeBadge := fmt.Sprintf("YEAR %d", yr)
	scopeMidLabel := "今年累计阅读"
	scopeMidSub := fmt.Sprintf("年内活跃 %d 天", yearActiveDays)
	if isTotalScope {
		scopeSec = totalSec
		scopeActiveDays = totalActiveDays
		scopeBadge = "ALL TIME"
		scopeMidLabel = "全部累计阅读"
		scopeMidSub = fmt.Sprintf("累计活跃 %d 天", totalActiveDays)
	}

	avgMin := computePulseAvgMin(scopeSec, scopeActiveDays, isTotalScope, stats.AvgDailySec)
	todaySec := maxInt64(0, stats.TodaySec)
	if todaySec == 0 {
		todaySec = dailyMap[todayStr]
	}
	weekSec := maxInt64(0, stats.WeekSec)
	if weekSec < todaySec {
		weekSec = todaySec
	}
	monthSec := maxInt64(0, stats.MonthSec)
	if monthSec == 0 {
		monthPrefix := now.Format("200601")
		for d, sec := range dailyMap {
			if strings.HasPrefix(d, monthPrefix) {
				monthSec += sec
			}
		}
	}
	if monthSec == 0 && todaySec > 0 {
		monthSec = todaySec
	}

	// Header
	var logoY, logoSize, headTextOff, headTextPx, titleOff, titlePx, subOff, subPx, rule1Off int
	if showTodayWeek {
		logoY = g.cardTop + int(math.Round(28.0*s))
		logoSize = int(math.Round(40.0 * s))
		headTextOff = int(math.Round(27.0 * s))
		headTextPx = int(math.Round(20.0 * s))
		titleOff = int(math.Round(46.0 * s))
		titlePx = int(math.Round(48.0 * s))
		subOff = int(math.Round(32.0 * s))
		subPx = int(math.Round(21.0 * s))
		rule1Off = int(math.Round(20.0 * s))
	} else {
		logoY = g.cardTop + int(math.Round(38.0*s))
		logoSize = int(math.Round(44.0 * s))
		headTextOff = int(math.Round(30.0 * s))
		headTextPx = int(math.Round(21.0 * s))
		titleOff = int(math.Round(54.0 * s))
		titlePx = int(math.Round(52.0 * s))
		subOff = int(math.Round(38.0 * s))
		subPx = int(math.Round(22.0 * s))
		rule1Off = int(math.Round(26.0 * s))
	}
	drawnW := drawLegadoLogoMarkGray(canvas, g.innerL, logoY, logoSize)
	fs.drawText(canvas, "LEGADO PLUS", g.innerL+drawnW+int(math.Round(14.0*s)), logoY+headTextOff, headTextPx, 0x1E, true, false, "left")
	fs.drawText(canvas, scopeBadge, g.innerR, logoY+headTextOff, headTextPx, 0x1E, true, false, "right")

	titleY := logoY + logoSize + titleOff
	fs.drawText(canvas, "READING PULSE", g.innerL, titleY, titlePx, 0x0D, true, true, "left")
	subY := titleY + subOff
	fs.drawText(canvas, "阅读脉搏与长期节奏  ·  截至 "+dateDot, g.innerL, subY, subPx, 0x33, true, false, "left")
	rule1Y := subY + rule1Off
	drawReceiptHLineGray(canvas, g.innerL, rule1Y, g.innerR, 0x18, maxInt(2, int(math.Round(2.0*s))))

	// Top KPI Area: always keep the original 3-column long-term KPI row at full size.
	thirdSub := "本周 " + fmtShortMinGo(stats.WeekSec)
	if showTodayWeek {
		thirdSub = "本月 " + fmtShortMinGo(monthSec)
	}
	kpis := [][3]string{
		{"当前连续阅读", fmt.Sprintf("%d 天", stats.CurrentStreak), fmt.Sprintf("最长连续 %d 天", stats.LongestStreak)},
		{scopeMidLabel, fmtShortMinGo(scopeSec), scopeMidSub},
		{"日均阅读时长", fmt.Sprintf("%d 分钟", avgMin), thirdSub},
	}

	var kpiTop, kpiBot, vLinePad, lblOff, valOff, subKpiOff, rule2Y int
	if showTodayWeek {
		kpiTop = rule1Y + int(math.Round(18.0*s))
		kpiBot = kpiTop + int(math.Round(112.0*s))
		vLinePad = int(math.Round(4.0 * s))
		lblOff = int(math.Round(22.0 * s))
		valOff = int(math.Round(70.0 * s))
		subKpiOff = int(math.Round(100.0 * s))
		rule2Y = kpiBot + int(math.Round(14.0*s))
	} else {
		kpiTop = rule1Y + int(math.Round(24.0*s))
		kpiBot = kpiTop + int(math.Round(120.0*s))
		vLinePad = int(math.Round(6.0 * s))
		lblOff = int(math.Round(26.0 * s))
		valOff = int(math.Round(76.0 * s))
		subKpiOff = int(math.Round(108.0 * s))
		rule2Y = kpiBot + int(math.Round(20.0*s))
	}
	colW := float64(g.innerW) / 3.0
	for idx, kp := range kpis {
		kx := g.innerL + int(math.Round(float64(idx)*colW))
		if idx > 0 {
			drawReceiptVLineGray(canvas, kx, kpiTop+vLinePad, kpiBot-vLinePad, 0xC8, maxInt(1, int(math.Round(1.2*s))))
			kx += int(math.Round(18.0 * s))
		}
		fs.drawText(canvas, kp[0], kx, kpiTop+lblOff, int(math.Round(20.0*s)), 0x4A, false, false, "left")
		fs.drawText(canvas, kp[1], kx, kpiTop+valOff, int(math.Round(40.0*s)), 0x0D, true, true, "left")
		fs.drawText(canvas, kp[2], kx, kpiTop+subKpiOff, int(math.Round(18.0*s)), 0x66, false, false, "left")
	}
	drawReceiptHLineGray(canvas, g.innerL, rule2Y, g.innerR, 0xCC, maxInt(1, int(math.Round(1.5*s))))
	curY := rule2Y + int(math.Round(38.0*s))
	if showTodayWeek {
		curY = rule2Y + int(math.Round(32.0*s))
	}

	if pulseRange == "year" {
		fs.drawText(canvas, fmt.Sprintf("%d 年度月度趋势", yr), g.innerL, curY, int(math.Round(24.0*s)), 0x0D, false, true, "left")
		zw := fs.measureWidth(fmt.Sprintf("%d 年度月度趋势", yr), int(math.Round(24.0*s)), false)
		fs.drawText(canvas, "MONTHLY HOURS", g.innerL+int(math.Round(zw))+int(math.Round(12.0*s)), curY, int(math.Round(20.0*s)), 0x55, true, false, "left")

		curY += int(math.Round(28.0 * s))
		chartH := int(math.Round(264.0 * s))
		baseLineY := curY + chartH
		maxM := int64(3600)
		for _, sec := range monthlySec {
			if sec > maxM {
				maxM = sec
			}
		}
		for _, r := range []float64{0.33, 0.66, 1.0} {
			gy := baseLineY - int(math.Round(float64(chartH)*r))
			drawReceiptDashedHLineGray(canvas, g.innerL, gy, g.innerR, 0xDF, 1, maxInt(3, int(math.Round(4.0*s))), maxInt(3, int(math.Round(5.0*s))))
		}
		drawReceiptHLineGray(canvas, g.innerL, baseLineY, g.innerR, 0x18, maxInt(2, int(math.Round(2.0*s))))

		stepW := float64(g.innerW) / 12.0
		barW := int(math.Round(stepW * 0.56))
		curMonthIdx := int(now.Month()) - 1
		for idx, sec := range monthlySec {
			bh := maxInt(int(math.Round(8.0*s)), int(math.Round(float64(sec)/float64(maxM)*float64(chartH-int(math.Round(34.0*s))))))
			bx := g.innerL + int(math.Round(float64(idx)*stepW+(stepW-float64(barW))/2.0))
			by := baseLineY - bh
			shade := uint8(0x55)
			if idx == curMonthIdx {
				shade = 0x0D
			}
			if sec == 0 {
				shade = 0xD8
				bh = maxInt(4, int(math.Round(6.0*s)))
				by = baseLineY - bh
			}
			fillRoundedGrayRect(canvas, bx, by, barW, bh, maxInt(2, int(math.Round(4.0*s))), shade)
			if sec > 0 {
				lbl := fmt.Sprintf("%dh", int(math.Round(float64(sec)/3600.0)))
				if sec < 3600 {
					lbl = fmt.Sprintf("%dm", maxInt(1, int(sec/60)))
				}
				fs.drawText(canvas, lbl, bx+barW/2, by-int(math.Round(8.0*s)), int(math.Round(15.0*s)), shade, true, false, "center")
			}
			fs.drawText(canvas, fmt.Sprintf("%d月", idx+1), bx+barW/2, baseLineY+int(math.Round(26.0*s)), int(math.Round(17.0*s)), 0x44, false, false, "center")
		}
		curY = baseLineY + int(math.Round(54.0*s))
	} else {
		// 16 Weeks Heatmap
		fs.drawText(canvas, "近 16 周阅读热力", g.innerL, curY, int(math.Round(24.0*s)), 0x0D, false, true, "left")
		zw := fs.measureWidth("近 16 周阅读热力", int(math.Round(24.0*s)), false)
		fs.drawText(canvas, "16 WEEKS HEATMAP", g.innerL+int(math.Round(zw))+int(math.Round(12.0*s)), curY, int(math.Round(20.0*s)), 0x55, true, false, "left")

		shades := []uint8{0xF0, 0xC4, 0x6E, 0x14}
		fs.drawText(canvas, "少", g.innerR-int(math.Round(142.0*s)), curY-int(math.Round(2.0*s)), int(math.Round(17.0*s)), 0x66, false, false, "left")
		boxSz := int(math.Round(17.0 * s))
		for si, sh := range shades {
			bx := g.innerR - int(math.Round(114.0*s)) + si*int(math.Round(23.0*s))
			by := curY - int(math.Round(17.0*s))
			fillRoundedGrayRect(canvas, bx, by, boxSz, boxSz, maxInt(2, int(math.Round(3.0*s))), sh)
			if si == 0 {
				strokeRoundedGrayRect(canvas, bx, by, boxSz, boxSz, maxInt(2, int(math.Round(3.0*s))), 1.0, 0xCF)
			}
		}
		fs.drawText(canvas, "多", g.innerR-int(math.Round(18.0*s)), curY-int(math.Round(2.0*s)), int(math.Round(17.0*s)), 0x66, false, false, "left")

		if showTodayWeek {
			curY += int(math.Round(28.0 * s))
		} else {
			curY += int(math.Round(32.0 * s))
		}
		labelLeftW := int(math.Round(34.0 * s))
		cellGap := int(math.Round(8.0 * s))
		const colsCount = 16
		cellSize := maxInt(16, (g.innerW-labelLeftW-(colsCount-1)*cellGap)/colsCount)
		gridLeft := g.innerL + labelLeftW

		wd := int(now.Weekday())
		if wd == 0 {
			wd = 7
		}
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		curMon := today.AddDate(0, 0, -(wd - 1))
		startMon := curMon.AddDate(0, 0, -(colsCount-1)*7)

		lastLabelX := -1000
		lastMonth := time.Month(0)
		for col := 0; col < colsCount; col++ {
			colMon := startMon.AddDate(0, 0, col*7)
			colMonth := pulseHeatmapColumnMonth(colMon, today)
			if col == 0 || colMonth != lastMonth {
				px := gridLeft + col*(cellSize+cellGap)
				if px-lastLabelX >= int(math.Round(44.0*s)) {
					fs.drawText(canvas, fmt.Sprintf("%d月", int(colMonth)), px, curY, int(math.Round(17.0*s)), 0x66, false, false, "left")
					lastLabelX = px
					lastMonth = colMonth
				}
			}
		}
		if showTodayWeek {
			curY += int(math.Round(12.0 * s))
		} else {
			curY += int(math.Round(14.0 * s))
		}

		dayRowLbls := []string{"一", "", "三", "", "五", "", "日"}
		for row := 0; row < 7; row++ {
			py := curY + row*(cellSize+cellGap)
			if dayRowLbls[row] != "" {
				fs.drawText(canvas, dayRowLbls[row], g.innerL, py+int(math.Round(float64(cellSize)*0.72)), int(math.Round(16.0*s)), 0x66, false, false, "left")
			}
			for col := 0; col < colsCount; col++ {
				px := gridLeft + col*(cellSize+cellGap)
				cellDt := startMon.AddDate(0, 0, col*7+row)
				dStr := cellDt.Format("20060102")
				if dStr > todayStr {
					drawReceiptDashedRectGray(canvas, px+1, py+1, cellSize-2, cellSize-2, 0xDF)
					continue
				}
				sec := dailyMap[dStr]
				shade := uint8(0xF0)
				if sec >= 4200 {
					shade = 0x14
				} else if sec >= 2100 {
					shade = 0x6E
				} else if sec > 0 {
					shade = 0xC4
				}
				fillRoundedGrayRect(canvas, px, py, cellSize, cellSize, maxInt(3, int(math.Round(6.0*s))), shade)
				if sec == 0 {
					strokeRoundedGrayRect(canvas, px, py, cellSize, cellSize, maxInt(3, int(math.Round(6.0*s))), 1.0, 0xD8)
				}
			}
		}
		if showTodayWeek {
			curY += 7*(cellSize+cellGap) + int(math.Round(14.0*s))
		} else {
			curY += 7*(cellSize+cellGap) + int(math.Round(18.0*s))
		}
	}

	var footTextY, barcodeH, barcodeY, maxContentBot, botDashOff int
	if showTodayWeek {
		footTextY = g.cardBottom - int(math.Round(30.0*s))
		barcodeH = int(math.Round(56.0 * s))
		barcodeY = footTextY - int(math.Round(30.0*s)) - barcodeH
		maxContentBot = barcodeY - int(math.Round(26.0*s))
		botDashOff = int(math.Round(16.0 * s))
	} else {
		footTextY = g.cardBottom - int(math.Round(36.0*s))
		barcodeH = int(math.Round(68.0 * s))
		barcodeY = footTextY - int(math.Round(34.0*s)) - barcodeH
		maxContentBot = barcodeY - int(math.Round(34.0*s))
		botDashOff = int(math.Round(18.0 * s))
	}

	// Reserve space at the bottom for the receipt-style "今日摘要 SUMMARY" block when enabled.
	sumBlockH := int(math.Round(154.0 * s))
	midBot := maxContentBot
	sumDashY := 0
	if showTodayWeek {
		if !showCurrent && !showTop {
			sumDashY = curY + maxInt(0, (maxContentBot-curY-sumBlockH)/2)
		} else {
			sumDashY = maxContentBot - sumBlockH
		}
		midBot = sumDashY - int(math.Round(10.0*s))
	}

	curCheckH, curPreGap, cardH, curMetaOff, curTitleOff, curPctOff, curBarOff, curAfterH := 128.0, 22.0, 102.0, 32.0, 68.0, 58.0, 84.0, 124.0
	curMetaPx, curTitlePx, curPctPx, curBarH := 18.0, 26.0, 32.0, 5.0
	if showTodayWeek && showTop {
		curCheckH, curPreGap, cardH, curMetaOff, curTitleOff, curPctOff, curBarOff, curAfterH = 98.0, 14.0, 82.0, 25.0, 55.0, 48.0, 68.0, 94.0
		curMetaPx, curTitlePx, curPctPx, curBarH = 17.0, 24.0, 28.0, 4.0
	} else if showTodayWeek {
		curCheckH, curPreGap, cardH, curMetaOff, curTitleOff, curPctOff, curBarOff, curAfterH = 118.0, 18.0, 96.0, 30.0, 64.0, 56.0, 79.0, 114.0
	}
	expandedCurrent := showCurrent && !showTop && (midBot-curY) >= int(math.Round(216.0*s))
	if expandedCurrent {
		drawReceiptDashedHLineGray(canvas, g.innerL, curY, g.innerR, 0xCC, 1, maxInt(4, int(math.Round(6.0*s))), maxInt(4, int(math.Round(6.0*s))))
		availH := midBot - curY
		maxSecH, minSecH, secPad, barOff, headOff, upperGap, maxCovH := 312.0, 228.0, 28.0, 30.0, 52.0, 44.0, 204.0
		if showTodayWeek {
			maxSecH, minSecH, secPad, barOff, headOff, upperGap, maxCovH = 272.0, 216.0, 22.0, 28.0, 48.0, 38.0, 178.0
		}
		sectionH := minInt(int(math.Round(maxSecH*s)), maxInt(int(math.Round(minSecH*s)), availH-int(math.Round(secPad*s))))
		topY := curY + maxInt(int(math.Round(12.0*s)), (availH-sectionH)/2)
		botY := topY + sectionH

		// Lower band: open full-width progress bar aligned with current_book receipt style.
		progMetaY := botY
		progBarY := botY - int(math.Round(barOff*s))
		progHeadY := botY - int(math.Round(headOff*s))

		fs.drawText(canvas, "阅读进度", g.innerL, progHeadY, int(math.Round(22.0*s)), 0x11, false, true, "left")
		fs.drawText(canvas, fmt.Sprintf("%d%%", pct), g.innerR, progHeadY, int(math.Round(34.0*s)), 0x0D, true, true, "right")

		trackH := maxInt(3, int(math.Round(4.0*s)))
		fillH := maxInt(6, int(math.Round(8.0*s)))
		fillGrayRect(canvas, g.innerL, progBarY+(fillH-trackH)/2, g.innerW, trackH, 0xC8)
		if pct > 0 {
			fillGrayRect(canvas, g.innerL, progBarY, int(math.Round(float64(g.innerW*pct)/100.0)), fillH, 0x0D)
		}

		var bookTotalSec int64
		if book.ID != "" {
			for _, bs := range stats.Books {
				if bs.ID == book.ID {
					bookTotalSec = maxInt64(0, bs.TotalSec)
					break
				}
			}
		}
		var leftParts []string
		if book.PageMode && book.ChapterTotal > 0 && book.ChapterIndex > 0 {
			leftParts = append(leftParts, fmt.Sprintf("%d / %d 页", book.ChapterIndex, book.ChapterTotal))
		} else if book.ChapterTotal > 0 && book.ChapterIndex > 0 {
			leftParts = append(leftParts, fmt.Sprintf("第 %d / %d 章", book.ChapterIndex, book.ChapterTotal))
		}
		if bookTotalSec > 0 {
			leftParts = append(leftParts, "本书已读 "+fmtCompactDurationGo(bookTotalSec))
		}
		metaPx := int(math.Round(18.0 * s))
		if len(leftParts) > 0 {
			fs.drawText(canvas, strings.Join(leftParts, "  ·  "), g.innerL, progMetaY, metaPx, 0x4A, true, false, "left")
		}
		rightMeta := ""
		if book.Finished {
			rightMeta = "已读完"
		} else if bookTotalSec >= 300 && pct >= 5 && pct < 100 {
			estRemain := int64(math.Round(float64(bookTotalSec*int64(100-pct)) / float64(pct)))
			if estRemain > 0 && estRemain < 1000*3600 {
				rightMeta = "预计剩余 " + fmtCompactDurationGo(estRemain)
			}
		}
		if rightMeta != "" {
			fs.drawText(canvas, rightMeta, g.innerR, progMetaY, metaPx, 0x4A, true, false, "right")
		}

		// Upper band: borderless cover + right title/author/quote directly on white paper.
		upperBot := progHeadY - int(math.Round(upperGap*s))
		availUpperH := maxInt(int(math.Round(116.0*s)), upperBot-topY)
		covH := minInt(int(math.Round(maxCovH*s)), availUpperH)
		covW := int(math.Round(float64(covH) / 1.36))
		covX := g.innerL
		covY := topY + maxInt(0, (availUpperH-covH)/2)

		var coverImg image.Image
		if book.HasCover && book.CoverFile != "" {
			safeCover := sanitizeUploadFilename(book.CoverFile)
			if safeCover != "" {
				cand := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", safeCover)
				if img, err := decodeImageFile(cand); err == nil {
					coverImg = img
				}
			}
		}
		covScale := math.Min(s, float64(covW)/240.0)
		drawGrayscaleCoverGo(canvas, coverImg, covX, covY, covW, covH, maxInt(4, int(math.Round(6.0*s))), book, fs, covScale)

		rightX := covX + covW + int(math.Round(30.0*s))
		rightW := float64(g.innerR - rightX)
		eyeSize := int(math.Round(20.0 * s))

		displayTitle := book.Name
		if strings.TrimSpace(displayTitle) == "" {
			displayTitle = "暂无在读书籍"
		}
		titleSize := int(math.Round(34.0 * s))
		var titleLines []string
		rawLen := len([]rune(displayTitle))
		cands := []int{36, 32, 28}
		if showTodayWeek {
			cands = []int{34, 30, 26}
		}
		for _, cand := range cands {
			titleSize = int(math.Round(float64(cand) * s))
			lines := wrapReceiptTextGo(displayTitle, rightW, 2, func(t string) float64 {
				return fs.measureWidth(t, titleSize, false)
			})
			titleLines = lines
			lastLen := 0
			if len(lines) > 0 {
				lastLen = len([]rune(lines[len(lines)-1]))
			}
			clipped := len(lines) >= 2 && strings.HasSuffix(lines[1], "…")
			if len(lines) <= 2 && (rawLen <= 14 || !clipped) && (len(lines) == 1 || lastLen > 2) {
				break
			}
		}
		titleLH := int(math.Round(float64(titleSize) * 1.24))
		authorPx := int(math.Round(20.0 * s))
		authorLine := ""
		if book.Author != "" {
			authorLine = truncateReceiptLineGo(fs, book.Author, rightW, authorPx, false)
		}

		noteQuote := ""
		if book.ID != "" {
			notes := extractReceiptNotesForBook(root, book.ID)
			if len(notes) > 0 {
				if notes[0].Quote != "" {
					noteQuote = notes[0].Quote
				} else if notes[0].Note != "" {
					noteQuote = notes[0].Note
				}
			}
		}

		headH := eyeSize + int(math.Round(14.0*s)) + len(titleLines)*titleLH
		if authorLine != "" {
			headH += int(math.Round(32.0 * s))
		}
		var quoteLines []string
		quotePx := int(math.Round(20.0 * s))
		quoteLH := int(math.Round(28.0 * s))
		if noteQuote != "" && covH-headH >= int(math.Round(48.0*s)) {
			maxLines := 2
			if covH-headH < int(math.Round(80.0*s)) {
				maxLines = 1
			}
			quoteLines = wrapReceiptTextGo("“"+noteQuote+"”", rightW, maxLines, func(t string) float64 {
				return fs.measureWidth(t, quotePx, false)
			})
		}

		totalBlockH := headH
		if len(quoteLines) > 0 {
			totalBlockH += int(math.Round(24.0*s)) + len(quoteLines)*quoteLH
		}
		rightStartTop := covY + maxInt(0, int(math.Round(float64(covH-totalBlockH)*0.42)))
		textY := rightStartTop + eyeSize
		fs.drawText(canvas, "当前在读", rightX, textY, eyeSize, 0x33, false, true, "left")
		textY += int(math.Round(14.0*s)) + titleSize
		for idx, ln := range titleLines {
			fs.drawText(canvas, ln, rightX, textY+idx*titleLH, titleSize, 0x0D, false, true, "left")
		}
		textY += (len(titleLines) - 1) * titleLH
		if authorLine != "" {
			textY += int(math.Round(32.0 * s))
			fs.drawText(canvas, authorLine, rightX, textY, authorPx, 0x55, true, false, "left")
		}
		if len(quoteLines) > 0 {
			textY += int(math.Round(16.0 * s))
			fillGrayRect(canvas, rightX, textY, int(math.Round(30.0*s)), maxInt(2, int(math.Round(2.5*s))), 0x22)
			textY += int(math.Round(26.0 * s))
			for idx, ln := range quoteLines {
				fs.drawText(canvas, ln, rightX, textY+idx*quoteLH, quotePx, 0x22, false, false, "left")
			}
		}

		curY = botY + int(math.Round(12.0*s))
	} else if showCurrent && curY+int(math.Round(curCheckH*s)) < midBot {
		drawReceiptDashedHLineGray(canvas, g.innerL, curY, g.innerR, 0xCC, 1, maxInt(4, int(math.Round(6.0*s))), maxInt(4, int(math.Round(6.0*s))))
		curY += int(math.Round(curPreGap * s))
		cardHInt := int(math.Round(cardH * s))
		fillRoundedGrayRect(canvas, g.innerL, curY, g.innerW, cardHInt, int(math.Round(10.0*s)), 0xF5)
		strokeRoundedGrayRect(canvas, g.innerL, curY, g.innerW, cardHInt, int(math.Round(10.0*s)), math.Max(1.0, 1.2*s), 0xCF)

		metaLine := "当前在读"
		if book.Author != "" {
			metaLine += "  ·  " + book.Author
		}
		if book.PageMode && book.ChapterTotal > 0 && book.ChapterIndex > 0 {
			metaLine += fmt.Sprintf("  ·  %d/%d 页", book.ChapterIndex, book.ChapterTotal)
		} else if book.ChapterTotal > 0 && book.ChapterIndex > 0 {
			metaLine += fmt.Sprintf("  ·  第 %d/%d 章", book.ChapterIndex, book.ChapterTotal)
		}
		fs.drawText(canvas, metaLine, g.innerL+int(math.Round(20.0*s)), curY+int(math.Round(curMetaOff*s)), int(math.Round(curMetaPx*s)), 0x4A, false, false, "left")

		titleTrim := truncateReceiptLineGo(fs, book.Name, float64(g.innerW)-140.0*s, int(math.Round(curTitlePx*s)), false)
		fs.drawText(canvas, titleTrim, g.innerL+int(math.Round(20.0*s)), curY+int(math.Round(curTitleOff*s)), int(math.Round(curTitlePx*s)), 0x0D, false, true, "left")
		fs.drawText(canvas, fmt.Sprintf("%d%%", pct), g.innerR-int(math.Round(20.0*s)), curY+int(math.Round(curPctOff*s)), int(math.Round(curPctPx*s)), 0x0D, true, true, "right")

		barW := g.innerW - int(math.Round(40.0*s))
		barY := curY + int(math.Round(curBarOff*s))
		barH := maxInt(4, int(math.Round(curBarH*s)))
		fillGrayRect(canvas, g.innerL+int(math.Round(20.0*s)), barY, barW, barH, 0xD5)
		if pct > 0 {
			fillGrayRect(canvas, g.innerL+int(math.Round(20.0*s)), barY, int(math.Round(float64(barW*pct)/100.0)), barH, 0x14)
		}
		curY += int(math.Round(curAfterH * s))
	}

	if showTop && curY+int(math.Round(126.0*s)) < midBot {
		drawReceiptDashedHLineGray(canvas, g.innerL, curY, g.innerR, 0xCC, 1, maxInt(4, int(math.Round(6.0*s))), maxInt(4, int(math.Round(6.0*s))))
		if showTodayWeek && showCurrent {
			curY += int(math.Round(24.0 * s))
		} else if showTodayWeek {
			curY += int(math.Round(28.0 * s))
		} else {
			curY += int(math.Round(32.0 * s))
		}
		topHeading := "年度书目排行"
		emptyText := "暂无年度阅读书目记录"
		if pulseTopMode == "total" {
			topHeading = "累计书目排行"
			emptyText = "暂无阅读书目记录"
		}
		fs.drawText(canvas, topHeading, g.innerL, curY, int(math.Round(23.0*s)), 0x0D, false, true, "left")
		zw := fs.measureWidth(topHeading, int(math.Round(23.0*s)), false)
		fs.drawText(canvas, "TOP 3 BOOKS", g.innerL+int(math.Round(zw))+int(math.Round(12.0*s)), curY, int(math.Round(19.0*s)), 0x55, true, false, "left")
		if showTodayWeek && showCurrent {
			curY += int(math.Round(14.0 * s))
		} else if showTodayWeek {
			curY += int(math.Round(20.0 * s))
		} else {
			curY += int(math.Round(22.0 * s))
		}

		topList := selectPulseTopBooks(stats.Books, pulseTopMode, 3)
		if len(topList) == 0 {
			fs.drawText(canvas, emptyText, g.innerL, curY+int(math.Round(24.0*s)), int(math.Round(19.0*s)), 0x66, false, false, "left")
		} else {
			maxTopSec := topList[0].sec
			if maxTopSec < 1 {
				maxTopSec = 1
			}
			spacePerItem := minInt(int(math.Round(54.0*s)), maxInt(int(math.Round(38.0*s)), (midBot-curY)/len(topList)))
			barOff := 32.0
			if spacePerItem < int(math.Round(44.0*s)) {
				barOff = 29.0
			}
			barShades := []uint8{0x11, 0x55, 0x88}
			for idx, bk := range topList {
				y0 := curY + idx*spacePerItem
				fs.drawText(canvas, fmt.Sprintf("%d.", idx+1), g.innerL, y0+int(math.Round(22.0*s)), int(math.Round(20.0*s)), 0x0D, true, true, "left")
				nameTrim := truncateReceiptLineGo(fs, bk.name, float64(g.innerW)-210.0*s, int(math.Round(22.0*s)), false)
				fs.drawText(canvas, nameTrim, g.innerL+int(math.Round(34.0*s)), y0+int(math.Round(22.0*s)), int(math.Round(22.0*s)), 0x0D, false, true, "left")
				fs.drawText(canvas, fmtCompactDurationGo(bk.sec), g.innerR, y0+int(math.Round(22.0*s)), int(math.Round(20.0*s)), 0x33, true, false, "right")

				barLeft := g.innerL + int(math.Round(34.0*s))
				barMaxW := g.innerW - int(math.Round(34.0*s))
				barY := y0 + int(math.Round(barOff*s))
				barH := maxInt(4, int(math.Round(5.0*s)))
				fillGrayRect(canvas, barLeft, barY, barMaxW, barH, 0xEA)
				fillW := maxInt(4, int(math.Round(float64(barMaxW)*float64(bk.sec)/float64(maxTopSec))))
				fillGrayRect(canvas, barLeft, barY, fillW, barH, barShades[idx%len(barShades)])
			}
		}
	}

	if showTodayWeek {
		drawReceiptDashedHLineGray(canvas, g.innerL, sumDashY, g.innerR, 0xCC, 1, maxInt(4, int(math.Round(6.0*s))), maxInt(4, int(math.Round(6.0*s))))
		sumHeadY := sumDashY + int(math.Round(36.0*s))
		fs.drawText(canvas, "今日摘要", g.innerL, sumHeadY, int(math.Round(24.0*s)), 0x0D, false, true, "left")
		sumZhW := fs.measureWidth("今日摘要", int(math.Round(24.0*s)), false)
		fs.drawText(canvas, "SUMMARY", g.innerL+int(math.Round(sumZhW))+int(math.Round(12.0*s)), sumHeadY, int(math.Round(21.0*s)), 0x33, true, false, "left")
		sumRuleY := sumHeadY + int(math.Round(16.0*s))
		drawReceiptHLineGray(canvas, g.innerL, sumRuleY, g.innerR, 0xCC, maxInt(1, int(math.Round(1.5*s))))

		midX := g.cardX + g.cardW/2
		leftMaxW := midX - g.innerL - int(math.Round(22.0*s))
		rightColX := midX + int(math.Round(26.0*s))
		rightMaxW := g.innerR - rightColX
		sumColTop := sumRuleY + int(math.Round(18.0*s))
		drawReceiptVLineGray(canvas, midX, sumColTop, sumColTop+int(math.Round(80.0*s)), 0xB8, maxInt(1, int(math.Round(1.2*s))))
		fs.drawText(canvas, "今日阅读时长", g.innerL, sumColTop+int(math.Round(20.0*s)), int(math.Round(20.0*s)), 0x4A, false, false, "left")
		fs.drawText(canvas, "本周阅读时长", rightColX, sumColTop+int(math.Round(20.0*s)), int(math.Round(20.0*s)), 0x4A, false, false, "left")
		drawReceiptDurationValueSizedGo(canvas, fs, todaySec, g.innerL, sumColTop+int(math.Round(74.0*s)), leftMaxW, int(math.Round(44.0*s)), int(math.Round(26.0*s)), s)
		drawReceiptDurationValueSizedGo(canvas, fs, weekSec, rightColX, sumColTop+int(math.Round(74.0*s)), rightMaxW, int(math.Round(44.0*s)), int(math.Round(26.0*s)), s)
	}

	drawReceiptDashedHLineGray(canvas, g.innerL, barcodeY-botDashOff, g.innerR, 0xCC, 1, maxInt(4, int(math.Round(6.0*s))), maxInt(4, int(math.Round(6.0*s))))
	drawReceiptBarcodeGo(canvas, g.innerL, barcodeY, g.innerW, barcodeH, fmt.Sprintf("pulse|%s|%s", todayStr, pulseRange))
	fs.drawText(canvas, fmt.Sprintf("READING PULSE  ·  LEGADO PLUS  ·  %s", todayStr), g.cardX+g.cardW/2, footTextY, int(math.Round(19.0*s)), 0x33, true, false, "center")

	return canvas
}
