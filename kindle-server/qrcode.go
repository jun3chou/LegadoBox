package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strconv"
	"strings"
)

type qrVersionSpec struct {
	version    int
	size       int
	dataCW     int
	blocks     int
	ecPerBlock int
	alignPos   []int
}

// ISO/IEC 18004 Level M specifications for versions 2..7.
var qrVersionsM = []qrVersionSpec{
	{version: 2, size: 25, dataCW: 28, blocks: 1, ecPerBlock: 16, alignPos: []int{6, 18}},
	{version: 3, size: 29, dataCW: 44, blocks: 1, ecPerBlock: 26, alignPos: []int{6, 22}},
	{version: 4, size: 33, dataCW: 64, blocks: 2, ecPerBlock: 18, alignPos: []int{6, 26}},
	{version: 5, size: 37, dataCW: 86, blocks: 2, ecPerBlock: 24, alignPos: []int{6, 30}},
	{version: 6, size: 41, dataCW: 108, blocks: 4, ecPerBlock: 16, alignPos: []int{6, 34}},
	{version: 7, size: 45, dataCW: 124, blocks: 4, ecPerBlock: 18, alignPos: []int{6, 22, 38}},
}

var gfExp [512]byte
var gfLog [256]byte

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func rsGeneratorPoly(degree int) []byte {
	poly := []byte{1}
	for i := 0; i < degree; i++ {
		root := gfExp[i]
		next := make([]byte, len(poly)+1)
		for j, c := range poly {
			next[j] ^= c
			next[j+1] ^= gfMul(c, root)
		}
		poly = next
	}
	return poly
}

func rsRemainder(data []byte, ecCount int) []byte {
	gen := rsGeneratorPoly(ecCount)
	rem := make([]byte, ecCount)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecCount-1] = 0
		for i := 0; i < ecCount; i++ {
			rem[i] ^= gfMul(gen[i+1], factor)
		}
	}
	return rem
}

type bitBuffer struct {
	bytes []byte
	bit   int
}

func (b *bitBuffer) appendBits(val uint32, length int) {
	for i := length - 1; i >= 0; i-- {
		bitVal := (val >> uint(i)) & 1
		if b.bit%8 == 0 {
			b.bytes = append(b.bytes, 0)
		}
		if bitVal == 1 {
			b.bytes[len(b.bytes)-1] |= 1 << uint(7-(b.bit%8))
		}
		b.bit++
	}
}

// EncodeQRMatrix encodes text in Byte mode with ECC Level M into a square boolean matrix (true = dark).
func EncodeQRMatrix(text string) ([][]bool, error) {
	payload := []byte(text)
	var spec *qrVersionSpec
	for i := range qrVersionsM {
		neededBits := 4 + 8 + len(payload)*8
		if neededBits <= qrVersionsM[i].dataCW*8 {
			spec = &qrVersionsM[i]
			break
		}
	}
	if spec == nil {
		return nil, errors.New("QR payload too long")
	}

	bb := &bitBuffer{}
	bb.appendBits(0b0100, 4) // Byte mode
	bb.appendBits(uint32(len(payload)), 8)
	for _, c := range payload {
		bb.appendBits(uint32(c), 8)
	}
	totalBits := spec.dataCW * 8
	rem := totalBits - bb.bit
	if rem > 4 {
		rem = 4
	}
	bb.appendBits(0, rem)
	for bb.bit%8 != 0 {
		bb.appendBits(0, 1)
	}
	padBytes := []byte{0xEC, 0x11}
	for i := 0; len(bb.bytes) < spec.dataCW; i++ {
		bb.bytes = append(bb.bytes, padBytes[i%2])
	}

	// Split into blocks and compute Reed-Solomon EC codewords.
	blockLen := spec.dataCW / spec.blocks
	extraBlocks := spec.dataCW % spec.blocks
	dataBlocks := make([][]byte, spec.blocks)
	ecBlocks := make([][]byte, spec.blocks)
	off := 0
	for b := 0; b < spec.blocks; b++ {
		sz := blockLen
		if b >= spec.blocks-extraBlocks {
			sz++
		}
		dataBlocks[b] = bb.bytes[off : off+sz]
		ecBlocks[b] = rsRemainder(dataBlocks[b], spec.ecPerBlock)
		off += sz
	}

	// Interleave data codewords, then EC codewords.
	var finalCW []byte
	maxDataLen := blockLen
	if extraBlocks > 0 {
		maxDataLen++
	}
	for col := 0; col < maxDataLen; col++ {
		for b := 0; b < spec.blocks; b++ {
			if col < len(dataBlocks[b]) {
				finalCW = append(finalCW, dataBlocks[b][col])
			}
		}
	}
	for col := 0; col < spec.ecPerBlock; col++ {
		for b := 0; b < spec.blocks; b++ {
			finalCW = append(finalCW, ecBlocks[b][col])
		}
	}

	n := spec.size
	modules := make([][]bool, n)
	isFunc := make([][]bool, n)
	for y := 0; y < n; y++ {
		modules[y] = make([]bool, n)
		isFunc[y] = make([]bool, n)
	}

	placeFinder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || x >= n || y < 0 || y >= n {
					continue
				}
				dist := absInt(dx)
				if absInt(dy) > dist {
					dist = absInt(dy)
				}
				modules[y][x] = dist != 2 && dist != 4
				isFunc[y][x] = true
			}
		}
	}
	placeFinder(3, 3)
	placeFinder(n-4, 3)
	placeFinder(3, n-4)

	// Alignment patterns
	for _, ay := range spec.alignPos {
		for _, ax := range spec.alignPos {
			if (ax <= 8 && ay <= 8) || (ax >= n-9 && ay <= 8) || (ax <= 8 && ay >= n-9) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					dist := absInt(dx)
					if absInt(dy) > dist {
						dist = absInt(dy)
					}
					modules[ay+dy][ax+dx] = dist != 1
					isFunc[ay+dy][ax+dx] = true
				}
			}
		}
	}

	// Timing patterns
	for i := 8; i < n-8; i++ {
		dark := i%2 == 0
		if !isFunc[6][i] {
			modules[6][i] = dark
			isFunc[6][i] = true
		}
		if !isFunc[i][6] {
			modules[i][6] = dark
			isFunc[i][6] = true
		}
	}

	// Dark module + reserve format info areas
	modules[n-8][8] = true
	isFunc[n-8][8] = true
	for i := 0; i < 9; i++ {
		if i != 6 {
			isFunc[8][i] = true
			isFunc[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		isFunc[8][n-1-i] = true
		isFunc[n-1-i][8] = true
	}

	// Version info for v7+
	if spec.version >= 7 {
		vBits := uint32(0x07C94) // Version 7 BCH(18,6)
		for i := 0; i < 18; i++ {
			bit := ((vBits >> uint(i)) & 1) == 1
			r := i / 3
			c := n - 11 + (i % 3)
			modules[r][c] = bit
			isFunc[r][c] = true
			modules[c][r] = bit
			isFunc[c][r] = true
		}
	}

	// Place codewords in zig-zag order
	bitIdx := 0
	totalDataBits := len(finalCW) * 8
	up := true
	for x := n - 1; x >= 1; x -= 2 {
		if x == 6 {
			x--
		}
		for step := 0; step < n; step++ {
			y := step
			if up {
				y = n - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				cx := x - dx
				if isFunc[y][cx] {
					continue
				}
				var bit bool
				if bitIdx < totalDataBits {
					b := finalCW[bitIdx/8]
					bit = ((b >> uint(7-(bitIdx%8))) & 1) == 1
					bitIdx++
				}
				modules[y][cx] = bit
			}
		}
		up = !up
	}

	// Evaluate all 8 masks and pick lowest penalty
	bestMask := 0
	bestPenalty := 1 << 30
	var bestGrid [][]bool
	for mask := 0; mask < 8; mask++ {
		cand := applyQRMask(modules, isFunc, mask)
		writeFormatBits(cand, mask)
		p := qrPenalty(cand)
		if p < bestPenalty {
			bestPenalty = p
			bestMask = mask
			bestGrid = cand
		}
	}
	_ = bestMask
	return bestGrid, nil
}

func applyQRMask(base, isFunc [][]bool, mask int) [][]bool {
	n := len(base)
	out := make([][]bool, n)
	for y := 0; y < n; y++ {
		out[y] = make([]bool, n)
		for x := 0; x < n; x++ {
			v := base[y][x]
			if !isFunc[y][x] && qrMaskCond(mask, x, y) {
				v = !v
			}
			out[y][x] = v
		}
	}
	return out
}

func qrMaskCond(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (y/2+x/3)%2 == 0
	case 5:
		return ((x*y)%2)+((x*y)%3) == 0
	case 6:
		return (((x*y)%2)+((x*y)%3))%2 == 0
	case 7:
		return (((x+y)%2)+((x*y)%3))%2 == 0
	default:
		return false
	}
}

func writeFormatBits(grid [][]bool, mask int) {
	// ECC Level M = 00
	data := (0b00 << 3) | (mask & 7)
	rem := data << 10
	gen := 0b10100110111
	for i := 14; i >= 10; i-- {
		if (rem & (1 << uint(i))) != 0 {
			rem ^= gen << uint(i-10)
		}
	}
	bits := ((data << 10) | rem) ^ 0b101010000010010

	n := len(grid)
	for i := 0; i <= 5; i++ {
		grid[8][i] = ((bits >> uint(14-i)) & 1) == 1
	}
	grid[8][7] = ((bits >> 8) & 1) == 1
	grid[8][8] = ((bits >> 7) & 1) == 1
	grid[7][8] = ((bits >> 6) & 1) == 1
	for i := 9; i < 15; i++ {
		grid[14-i][8] = ((bits >> uint(14-i)) & 1) == 1
	}
	for i := 0; i < 8; i++ {
		grid[8][n-1-i] = ((bits >> uint(i)) & 1) == 1
	}
	for i := 8; i < 15; i++ {
		grid[n-15+i][8] = ((bits >> uint(i)) & 1) == 1
	}
}

func qrPenalty(g [][]bool) int {
	n := len(g)
	pen := 0
	// Rule 1: adjacent same-color runs >= 5
	for y := 0; y < n; y++ {
		run := 1
		for x := 1; x < n; x++ {
			if g[y][x] == g[y][x-1] {
				run++
				if run == 5 {
					pen += 3
				} else if run > 5 {
					pen++
				}
			} else {
				run = 1
			}
		}
	}
	for x := 0; x < n; x++ {
		run := 1
		for y := 1; y < n; y++ {
			if g[y][x] == g[y-1][x] {
				run++
				if run == 5 {
					pen += 3
				} else if run > 5 {
					pen++
				}
			} else {
				run = 1
			}
		}
	}
	// Rule 2: 2x2 blocks
	for y := 0; y < n-1; y++ {
		for x := 0; x < n-1; x++ {
			c := g[y][x]
			if g[y][x+1] == c && g[y+1][x] == c && g[y+1][x+1] == c {
				pen += 3
			}
		}
	}
	// Rule 3: finder-like 1:1:3:1:1 patterns
	checkPat := func(line []bool) int {
		hits := 0
		for i := 0; i+11 <= len(line); i++ {
			if line[i] && !line[i+1] && line[i+2] && line[i+3] && line[i+4] && !line[i+5] && line[i+6] &&
				!line[i+7] && !line[i+8] && !line[i+9] && !line[i+10] {
				hits++
			}
			if !line[i] && !line[i+1] && !line[i+2] && !line[i+3] && line[i+4] && !line[i+5] && line[i+6] &&
				line[i+7] && line[i+8] && !line[i+9] && line[i+10] {
				hits++
			}
		}
		return hits * 40
	}
	col := make([]bool, n)
	for y := 0; y < n; y++ {
		pen += checkPat(g[y])
	}
	for x := 0; x < n; x++ {
		for y := 0; y < n; y++ {
			col[y] = g[y][x]
		}
		pen += checkPat(col)
	}
	// Rule 4: dark ratio balance
	dark := 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if g[y][x] {
				dark++
			}
		}
	}
	pct := dark * 100 / (n * n)
	k := absInt(pct-50) / 5
	pen += k * 10
	return pen
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// RenderQRCardPNG renders a high-contrast 8-bit grayscale PNG card suitable for Kindle eips -g and web preview.
func RenderQRCardPNG(urlStr, altURL string) ([]byte, error) {
	return RenderQRCardPNGWithPin(urlStr, altURL, "")
}

// RenderQRCardPNGWithPin renders a high-contrast 8-bit grayscale PNG card with an optional 4-digit PIN box.
func RenderQRCardPNGWithPin(urlStr, altURL, pin string) ([]byte, error) {
	return RenderQRCardPNGWithOptions(urlStr, urlStr, altURL, pin)
}

// RenderQRCardPNGWithOptions renders a 420x520 grayscale QR card where qrData can carry a one-time pair parameter while displayURL stays concise.
func RenderQRCardPNGWithOptions(qrData, displayURL, altURL, pin string) ([]byte, error) {
	if strings.TrimSpace(qrData) == "" {
		qrData = displayURL
	}
	if strings.TrimSpace(displayURL) == "" {
		displayURL = qrData
	}
	matrix, err := EncodeQRMatrix(qrData)
	if err != nil {
		return nil, err
	}
	const cardW = 420
	const cardH = 520
	img := image.NewGray(image.Rect(0, 0, cardW, cardH))
	white := color.Gray{Y: 255}
	black := color.Gray{Y: 0}
	muted := color.Gray{Y: 96}
	pinFill := color.Gray{Y: 240}

	for y := 0; y < cardH; y++ {
		for x := 0; x < cardW; x++ {
			img.SetGray(x, y, white)
		}
	}

	// Crisp 2px outer border
	for i := 0; i < 2; i++ {
		for x := i; x < cardW-i; x++ {
			img.SetGray(x, i, black)
			img.SetGray(x, cardH-1-i, black)
		}
		for y := i; y < cardH-i; y++ {
			img.SetGray(i, y, black)
			img.SetGray(cardW-1-i, y, black)
		}
	}

	pin = strings.TrimSpace(pin)
	altURL = strings.TrimSpace(altURL)
	if pin != "" {
		drawCenteredText(img, 16, "LEGADOBOX", 3, black)

		maxBox := 340
		qrTop := 54
		displayY := 406
		if altURL != "" {
			maxBox = 312
			qrTop = 48
			displayY = 374
		}

		n := len(matrix)
		quiet := 4
		totalModules := n + quiet*2
		cell := maxBox / totalModules
		if cell < 5 {
			cell = 5
		}
		qrPx := n * cell
		startX := (cardW - qrPx) / 2
		startY := qrTop + (maxBox-qrPx)/2

		for my := 0; my < n; my++ {
			for mx := 0; mx < n; mx++ {
				if !matrix[my][mx] {
					continue
				}
				px := startX + mx*cell
				py := startY + my*cell
				for dy := 0; dy < cell; dy++ {
					for dx := 0; dx < cell; dx++ {
						img.SetGray(px+dx, py+dy, black)
					}
				}
			}
		}

		drawCenteredText(img, displayY, displayURL, 2, black)
		if altURL != "" {
			drawCenteredText(img, 400, altURL, 2, muted)
		}

		// Bordered high-contrast PIN box at x=64..356, y=438..494
		const boxX0, boxX1 = 64, 356
		const boxY0, boxY1 = 438, 494
		for y := boxY0; y <= boxY1; y++ {
			for x := boxX0; x <= boxX1; x++ {
				if x < boxX0+2 || x > boxX1-2 || y < boxY0+2 || y > boxY1-2 {
					img.SetGray(x, y, black)
				} else {
					img.SetGray(x, y, pinFill)
				}
			}
		}
		spacedPin := strings.Join(strings.Split(pin, ""), " ")
		drawCenteredText(img, 456, "PIN: "+spacedPin, 3, black)
	} else {
		drawCenteredText(img, 24, "LEGADOBOX", 3, black)

		// QR with quiet zone >= 4 modules
		n := len(matrix)
		quiet := 4
		totalModules := n + quiet*2
		cell := 340 / totalModules
		if cell < 5 {
			cell = 5
		}
		qrPx := n * cell
		startX := (cardW - qrPx) / 2
		startY := 72 + (350-qrPx)/2

		for my := 0; my < n; my++ {
			for mx := 0; mx < n; mx++ {
				if !matrix[my][mx] {
					continue
				}
				px := startX + mx*cell
				py := startY + my*cell
				for dy := 0; dy < cell; dy++ {
					for dx := 0; dx < cell; dx++ {
						img.SetGray(px+dx, py+dy, black)
					}
				}
			}
		}

		drawCenteredText(img, 444, displayURL, 2, black)
		if altURL != "" {
			drawCenteredText(img, 474, altURL, 2, muted)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawCenteredText(img *image.Gray, y int, text string, scale int, col color.Gray) {
	if text == "" {
		return
	}
	charW := 6 * scale
	totalW := len(text) * charW
	x := (img.Bounds().Dx() - totalW) / 2
	if x < 8 {
		x = 8
	}
	for _, r := range text {
		glyph := glyph5x7(r)
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for c := 0; c < 5; c++ {
				if (bits>>uint(4-c))&1 == 1 {
					for dy := 0; dy < scale; dy++ {
						for dx := 0; dx < scale; dx++ {
							px := x + c*scale + dx
							py := y + row*scale + dy
							if px >= 0 && px < img.Bounds().Dx() && py >= 0 && py < img.Bounds().Dy() {
								img.SetGray(px, py, col)
							}
						}
					}
				}
			}
		}
		x += charW
	}
}

// Compact 5x7 ASCII bitmap font for crisp e-ink captions.
func glyph5x7(r rune) [7]byte {
	if g, ok := font5x7[r]; ok {
		return g
	}
	if r >= 'a' && r <= 'z' {
		if g, ok := font5x7[r-'a'+'A']; ok {
			return g
		}
	}
	return [7]byte{}
}

var font5x7 = map[rune][7]byte{
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	':': {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	'/': {0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F},
	'3': {0x1F, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'a': {0x00, 0x00, 0x0E, 0x01, 0x0F, 0x11, 0x0F},
	'c': {0x00, 0x00, 0x0E, 0x11, 0x10, 0x11, 0x0E},
	'd': {0x01, 0x01, 0x0D, 0x13, 0x11, 0x13, 0x0D},
	'e': {0x00, 0x00, 0x0E, 0x11, 0x1F, 0x10, 0x0E},
	'g': {0x00, 0x00, 0x0F, 0x11, 0x0F, 0x01, 0x0E},
	'h': {0x10, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'i': {0x04, 0x00, 0x0C, 0x04, 0x04, 0x04, 0x0E},
	'k': {0x10, 0x10, 0x12, 0x14, 0x18, 0x14, 0x12},
	'l': {0x0C, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'n': {0x00, 0x00, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'o': {0x00, 0x00, 0x0E, 0x11, 0x11, 0x11, 0x0E},
	'p': {0x00, 0x00, 0x1E, 0x11, 0x1E, 0x10, 0x10},
	't': {0x08, 0x08, 0x1E, 0x08, 0x08, 0x09, 0x06},
}

func trimLowerHost(s string) string {
	return strings.TrimSpace(strings.ToLower(s))
}

var (
	reEipsXres  = regexp.MustCompile(`(?i)\bxres\s*:\s*(\d+)`)
	reEipsYres  = regexp.MustCompile(`(?i)\byres\s*:\s*(\d+)`)
	reFbModeRes = regexp.MustCompile(`(\d{3,4})x(\d{3,4})`)
)

func validScreenDims(w, h int) bool {
	return w >= 200 && w <= 4096 && h >= 200 && h <= 4096
}

// parseEipsInfoResolution extracts visible xres/yres from `eips -i` output (ignoring xres_virtual/yres_virtual).
func parseEipsInfoResolution(out string) (int, int, bool) {
	xm := reEipsXres.FindStringSubmatch(out)
	ym := reEipsYres.FindStringSubmatch(out)
	if len(xm) != 2 || len(ym) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(xm[1])
	h, err2 := strconv.Atoi(ym[1])
	if err1 != nil || err2 != nil || !validScreenDims(w, h) {
		return 0, 0, false
	}
	return w, h, true
}

// parseFbModesResolution extracts WxH from `/sys/class/graphics/fb0/modes` (e.g. "U:1072x1448p-0").
func parseFbModesResolution(s string) (int, int, bool) {
	for _, line := range strings.Split(s, "\n") {
		m := reFbModeRes.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) != 3 {
			continue
		}
		w, err1 := strconv.Atoi(m[1])
		h, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && validScreenDims(w, h) {
			return w, h, true
		}
	}
	return 0, 0, false
}

// parseVirtualSizeFallback parses `/sys/class/graphics/fb0/virtual_size` (w,h) when fb0 ioctl, eips -i, and modes fail.
func parseVirtualSizeFallback(s string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w < 200 || w > 4096 || h < 200 {
		return 0, 0, false
	}
	for h > w*2 && h%2 == 0 {
		h /= 2
	}
	if h > w*2 && h%3 == 0 {
		h /= 3
	}
	if !validScreenDims(w, h) {
		return 0, 0, false
	}
	return w, h, true
}

// computeCenteredQRPosition returns even-aligned top-left coordinates to center a QR card on screen.
func computeCenteredQRPosition(screenW, screenH, cardW, cardH int) (int, int) {
	if screenW <= 0 || screenH <= 0 {
		screenW, screenH = 1072, 1448
	}
	if cardW <= 0 || cardH <= 0 {
		cardW, cardH = 420, 520
	}
	x := (screenW - cardW) / 2
	y := (screenH - cardH) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	x = x &^ 1
	return x, y
}
