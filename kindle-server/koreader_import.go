package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	maxKOReaderDBBytes  = 32 << 20
	maxKOReaderWalBytes = 16 << 20
)

var koEbookTitleExts = []string{
	".epub", ".mobi", ".azw3", ".azw", ".kfx", ".pdf",
	".txt", ".fb2", ".djvu", ".cbz", ".cbr",
}

func detectLocalKOReaderStats(root string) (absPath, relPath string, info os.FileInfo, hasWal bool) {
	candidates := []struct {
		rel string
		abs string
	}{
		{
			rel: "koreader/settings/statistics.sqlite3",
			abs: filepath.Join(root, "koreader", "settings", "statistics.sqlite3"),
		},
		{
			rel: "extensions/koreader/settings/statistics.sqlite3",
			abs: filepath.Join(root, "extensions", "koreader", "settings", "statistics.sqlite3"),
		},
	}
	for _, c := range candidates {
		st, err := os.Stat(c.abs)
		if err != nil || st.IsDir() {
			continue
		}
		walSt, wErr := os.Stat(c.abs + "-wal")
		walActive := wErr == nil && !walSt.IsDir() && walSt.Size() > 32
		return c.abs, c.rel, st, walActive
	}
	return "", "", nil, false
}

// ==================== Zero-CGO Pure-Go Read-Only SQLite3 Reader ====================

type sqliteValueKind uint8

const (
	sqliteNull sqliteValueKind = iota
	sqliteInt
	sqliteFloat
	sqliteBlob
	sqliteText
)

type sqliteValue struct {
	kind sqliteValueKind
	i64  int64
	f64  float64
	raw  []byte
	str  string
}

func (v sqliteValue) asInt64() (int64, bool) {
	switch v.kind {
	case sqliteInt:
		return v.i64, true
	case sqliteFloat:
		return int64(v.f64), true
	default:
		return 0, false
	}
}

func (v sqliteValue) asString() string {
	switch v.kind {
	case sqliteText:
		return v.str
	case sqliteBlob:
		return string(v.raw)
	default:
		return ""
	}
}

type sqliteReadOnlyDB struct {
	data         []byte
	pageSize     int
	usableSize   int
	textEncoding uint32
	totalPages   uint32
	walPages     map[uint32][]byte
}

func openSQLiteReadOnly(dbBytes, walBytes []byte) (*sqliteReadOnlyDB, error) {
	const sqliteMagic = "SQLite format 3\x00"
	if len(dbBytes) < 100 || string(dbBytes[:16]) != sqliteMagic {
		return nil, errors.New("文件不是有效的 SQLite3 数据库（期望 KOReader 的 statistics.sqlite3）")
	}

	psRaw := binary.BigEndian.Uint16(dbBytes[16:18])
	pageSize := int(psRaw)
	if psRaw == 1 {
		pageSize = 65536
	}
	if pageSize < 512 || pageSize > 65536 || (pageSize&(pageSize-1)) != 0 {
		return nil, fmt.Errorf("SQLite 页大小无效: %d", pageSize)
	}
	if len(dbBytes) < pageSize {
		return nil, errors.New("SQLite 数据库文件不完整")
	}

	reserved := int(dbBytes[20])
	usableSize := pageSize - reserved
	if usableSize < 480 {
		return nil, fmt.Errorf("SQLite 可用页空间无效: %d", usableSize)
	}

	textEnc := binary.BigEndian.Uint32(dbBytes[56:60])
	if textEnc == 0 {
		textEnc = 1
	}

	db := &sqliteReadOnlyDB{
		data:         dbBytes,
		pageSize:     pageSize,
		usableSize:   usableSize,
		textEncoding: textEnc,
		totalPages:   uint32(len(dbBytes) / pageSize),
	}

	if len(walBytes) >= 32 {
		db.applyWALOverlay(walBytes)
	}
	return db, nil
}

func walChecksum(bigEndian bool, data []byte, s0, s1 uint32) (uint32, uint32) {
	for i := 0; i+8 <= len(data); i += 8 {
		var x0, x1 uint32
		if bigEndian {
			x0 = binary.BigEndian.Uint32(data[i : i+4])
			x1 = binary.BigEndian.Uint32(data[i+4 : i+8])
		} else {
			x0 = binary.LittleEndian.Uint32(data[i : i+4])
			x1 = binary.LittleEndian.Uint32(data[i+4 : i+8])
		}
		s0 += x0 + s1
		s1 += x1 + s0
	}
	return s0, s1
}

func (db *sqliteReadOnlyDB) applyWALOverlay(wal []byte) {
	if len(wal) < 32 {
		return
	}
	magic := binary.BigEndian.Uint32(wal[0:4])
	var bigEndian bool
	switch magic {
	case 0x377f0682:
		bigEndian = false
	case 0x377f0683:
		bigEndian = true
	default:
		return
	}
	ver := binary.BigEndian.Uint32(wal[4:8])
	walPS := int(binary.BigEndian.Uint32(wal[8:12]))
	if ver != 3007000 || walPS != db.pageSize {
		return
	}

	s0, s1 := walChecksum(bigEndian, wal[0:24], 0, 0)
	if s0 != binary.BigEndian.Uint32(wal[24:28]) || s1 != binary.BigEndian.Uint32(wal[28:32]) {
		return
	}

	salt1 := binary.BigEndian.Uint32(wal[16:20])
	salt2 := binary.BigEndian.Uint32(wal[20:24])

	frameSize := 24 + db.pageSize
	committed := make(map[uint32][]byte)
	pending := make(map[uint32][]byte)

	for off := 32; off+frameSize <= len(wal); off += frameSize {
		frame := wal[off : off+frameSize]
		fSalt1 := binary.BigEndian.Uint32(frame[8:12])
		fSalt2 := binary.BigEndian.Uint32(frame[12:16])
		if fSalt1 != salt1 || fSalt2 != salt2 {
			break
		}
		s0, s1 = walChecksum(bigEndian, frame[0:8], s0, s1)
		s0, s1 = walChecksum(bigEndian, frame[24:frameSize], s0, s1)
		c0 := binary.BigEndian.Uint32(frame[16:20])
		c1 := binary.BigEndian.Uint32(frame[20:24])
		if s0 != c0 || s1 != c1 {
			break
		}

		pgNo := binary.BigEndian.Uint32(frame[0:4])
		if pgNo == 0 {
			break
		}
		pending[pgNo] = frame[24:frameSize]

		dbSizeAfterCommit := binary.BigEndian.Uint32(frame[4:8])
		if dbSizeAfterCommit > 0 {
			for k, v := range pending {
				if k <= dbSizeAfterCommit {
					committed[k] = v
				}
			}
			for k := range committed {
				if k > dbSizeAfterCommit {
					delete(committed, k)
				}
			}
			if dbSizeAfterCommit > db.totalPages {
				db.totalPages = dbSizeAfterCommit
			}
			pending = make(map[uint32][]byte)
		}
	}

	if len(committed) > 0 {
		db.walPages = committed
	}
}

func (db *sqliteReadOnlyDB) getPage(pageNo uint32) ([]byte, error) {
	if pageNo == 0 {
		return nil, errors.New("SQLite 页号不能为 0")
	}
	if db.walPages != nil {
		if pg, ok := db.walPages[pageNo]; ok && len(pg) == db.pageSize {
			return pg, nil
		}
	}
	start := int64(pageNo-1) * int64(db.pageSize)
	end := start + int64(db.pageSize)
	if start < 0 || end > int64(len(db.data)) {
		return nil, fmt.Errorf("SQLite 页 %d 超出文件范围", pageNo)
	}
	return db.data[start:end], nil
}

func readSQLiteVarint(b []byte) (int64, int) {
	if len(b) == 0 {
		return 0, 0
	}
	var v uint64
	for i := 0; i < 8 && i < len(b); i++ {
		c := b[i]
		if (c & 0x80) == 0 {
			v = (v << 7) | uint64(c)
			return int64(v), i + 1
		}
		v = (v << 7) | uint64(c&0x7f)
	}
	if len(b) >= 9 {
		v = (v << 8) | uint64(b[8])
		return int64(v), 9
	}
	return int64(v), len(b)
}

func (db *sqliteReadOnlyDB) tableLeafLocalSize(payloadLen int) int {
	U := db.usableSize
	X := U - 35
	if payloadLen <= X {
		return payloadLen
	}
	M := ((U - 12) * 32 / 255) - 23
	K := M + ((payloadLen - M) % (U - 4))
	if K <= X {
		return K
	}
	return M
}

func (db *sqliteReadOnlyDB) readLeafCellPayload(page []byte, start int, payloadLen int) ([]byte, error) {
	if payloadLen <= 0 {
		return nil, nil
	}
	if payloadLen > maxKOReaderDBBytes {
		return nil, errors.New("SQLite 行负载过大")
	}
	local := db.tableLeafLocalSize(payloadLen)
	if local < 0 || local > payloadLen || start+local > len(page) {
		return nil, errors.New("SQLite 叶子单元本地负载越界")
	}
	if local == payloadLen {
		return page[start : start+local], nil
	}
	if start+local+4 > len(page) {
		return nil, errors.New("SQLite 溢出页指针越界")
	}

	out := make([]byte, 0, payloadLen)
	out = append(out, page[start:start+local]...)
	nextPage := binary.BigEndian.Uint32(page[start+local : start+local+4])

	rem := payloadLen - local
	chunkMax := db.usableSize - 4
	if chunkMax <= 0 {
		return nil, errors.New("SQLite 溢出页空间无效")
	}
	seen := make(map[uint32]bool)
	for rem > 0 {
		if nextPage == 0 || seen[nextPage] {
			return nil, errors.New("SQLite 溢出页链损坏")
		}
		seen[nextPage] = true
		ovPage, err := db.getPage(nextPage)
		if err != nil {
			return nil, err
		}
		take := rem
		if take > chunkMax {
			take = chunkMax
		}
		if 4+take > len(ovPage) {
			return nil, errors.New("SQLite 溢出页长度越界")
		}
		out = append(out, ovPage[4:4+take]...)
		rem -= take
		nextPage = binary.BigEndian.Uint32(ovPage[0:4])
	}
	return out, nil
}

func (db *sqliteReadOnlyDB) scanTableRows(rootPage uint32, fn func(rowid int64, cols []sqliteValue) error) error {
	if rootPage == 0 {
		return nil
	}
	visited := make(map[uint32]bool)

	var walk func(pageNo uint32) error
	walk = func(pageNo uint32) error {
		if visited[pageNo] {
			return errors.New("SQLite B-Tree 存在循环页引用")
		}
		visited[pageNo] = true

		page, err := db.getPage(pageNo)
		if err != nil {
			return err
		}

		hdrOff := 0
		if pageNo == 1 {
			hdrOff = 100
		}
		if hdrOff+8 > len(page) {
			return errors.New("SQLite 页头不完整")
		}

		pageType := page[hdrOff]
		cellCount := int(binary.BigEndian.Uint16(page[hdrOff+3 : hdrOff+5]))

		switch pageType {
		case 0x05: // Interior Table B-Tree
			if hdrOff+12 > len(page) {
				return errors.New("SQLite 内部页头不完整")
			}
			ptrBase := hdrOff + 12
			if ptrBase+cellCount*2 > len(page) {
				return errors.New("SQLite 内部页单元指针越界")
			}
			for i := 0; i < cellCount; i++ {
				ptr := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
				if ptr < hdrOff+12 || ptr+4 > len(page) {
					return errors.New("SQLite 内部页单元偏移越界")
				}
				leftChild := binary.BigEndian.Uint32(page[ptr : ptr+4])
				if err := walk(leftChild); err != nil {
					return err
				}
			}
			rightChild := binary.BigEndian.Uint32(page[hdrOff+8 : hdrOff+12])
			return walk(rightChild)

		case 0x0D: // Leaf Table B-Tree
			ptrBase := hdrOff + 8
			if ptrBase+cellCount*2 > len(page) {
				return errors.New("SQLite 叶子页单元指针越界")
			}
			for i := 0; i < cellCount; i++ {
				ptr := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
				if ptr < hdrOff+8 || ptr >= len(page) {
					return errors.New("SQLite 叶子页单元偏移越界")
				}
				payloadSize, n1 := readSQLiteVarint(page[ptr:])
				if n1 <= 0 || payloadSize < 0 {
					return errors.New("SQLite 单元长度解码失败")
				}
				rowid, n2 := readSQLiteVarint(page[ptr+n1:])
				if n2 <= 0 {
					return errors.New("SQLite rowid 解码失败")
				}
				payload, err := db.readLeafCellPayload(page, ptr+n1+n2, int(payloadSize))
				if err != nil {
					return err
				}
				cols, err := parseSQLiteRecord(payload, db.textEncoding)
				if err != nil {
					return err
				}
				if err := fn(rowid, cols); err != nil {
					return err
				}
			}
			return nil

		default:
			return fmt.Errorf("不支持的 SQLite 表页类型: 0x%02x", pageType)
		}
	}

	return walk(rootPage)
}

func decodeSQLiteText(raw []byte, textEnc uint32) string {
	if len(raw) == 0 {
		return ""
	}
	if textEnc == 2 || textEnc == 3 {
		u16 := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			if textEnc == 2 {
				u16 = append(u16, binary.LittleEndian.Uint16(raw[i:i+2]))
			} else {
				u16 = append(u16, binary.BigEndian.Uint16(raw[i:i+2]))
			}
		}
		return string(utf16.Decode(u16))
	}
	return string(raw)
}

func parseSQLiteRecord(payload []byte, textEnc uint32) ([]sqliteValue, error) {
	if len(payload) == 0 {
		return nil, nil
	}
	hdrSize64, off := readSQLiteVarint(payload)
	if off <= 0 || hdrSize64 <= 0 || int(hdrSize64) > len(payload) {
		return nil, errors.New("SQLite 记录头长度无效")
	}
	hdrSize := int(hdrSize64)

	var serialTypes []int64
	for off < hdrSize {
		st, n := readSQLiteVarint(payload[off:hdrSize])
		if n <= 0 {
			return nil, errors.New("SQLite 记录列类型无效")
		}
		serialTypes = append(serialTypes, st)
		off += n
	}

	vals := make([]sqliteValue, len(serialTypes))
	dataOff := hdrSize
	for i, st := range serialTypes {
		switch {
		case st == 0:
			vals[i] = sqliteValue{kind: sqliteNull}
		case st == 1:
			if dataOff+1 > len(payload) {
				return nil, errors.New("SQLite int8 越界")
			}
			vals[i] = sqliteValue{kind: sqliteInt, i64: int64(int8(payload[dataOff]))}
			dataOff++
		case st == 2:
			if dataOff+2 > len(payload) {
				return nil, errors.New("SQLite int16 越界")
			}
			vals[i] = sqliteValue{kind: sqliteInt, i64: int64(int16(binary.BigEndian.Uint16(payload[dataOff : dataOff+2])))}
			dataOff += 2
		case st == 3:
			if dataOff+3 > len(payload) {
				return nil, errors.New("SQLite int24 越界")
			}
			v := int32(payload[dataOff])<<16 | int32(payload[dataOff+1])<<8 | int32(payload[dataOff+2])
			if (v & 0x800000) != 0 {
				v |= ^0xffffff
			}
			vals[i] = sqliteValue{kind: sqliteInt, i64: int64(v)}
			dataOff += 3
		case st == 4:
			if dataOff+4 > len(payload) {
				return nil, errors.New("SQLite int32 越界")
			}
			vals[i] = sqliteValue{kind: sqliteInt, i64: int64(int32(binary.BigEndian.Uint32(payload[dataOff : dataOff+4])))}
			dataOff += 4
		case st == 5:
			if dataOff+6 > len(payload) {
				return nil, errors.New("SQLite int48 越界")
			}
			v := int64(payload[dataOff])<<40 | int64(payload[dataOff+1])<<32 |
				int64(payload[dataOff+2])<<24 | int64(payload[dataOff+3])<<16 |
				int64(payload[dataOff+4])<<8 | int64(payload[dataOff+5])
			if (v & 0x800000000000) != 0 {
				v |= ^0xffffffffffff
			}
			vals[i] = sqliteValue{kind: sqliteInt, i64: v}
			dataOff += 6
		case st == 6:
			if dataOff+8 > len(payload) {
				return nil, errors.New("SQLite int64 越界")
			}
			vals[i] = sqliteValue{kind: sqliteInt, i64: int64(binary.BigEndian.Uint64(payload[dataOff : dataOff+8]))}
			dataOff += 8
		case st == 7:
			if dataOff+8 > len(payload) {
				return nil, errors.New("SQLite float64 越界")
			}
			bits := binary.BigEndian.Uint64(payload[dataOff : dataOff+8])
			vals[i] = sqliteValue{kind: sqliteFloat, f64: math.Float64frombits(bits)}
			dataOff += 8
		case st == 8:
			vals[i] = sqliteValue{kind: sqliteInt, i64: 0}
		case st == 9:
			vals[i] = sqliteValue{kind: sqliteInt, i64: 1}
		case st == 10 || st == 11:
			vals[i] = sqliteValue{kind: sqliteNull}
		case st >= 12 && st%2 == 0:
			n := int((st - 12) / 2)
			if dataOff+n > len(payload) {
				return nil, errors.New("SQLite blob 越界")
			}
			vals[i] = sqliteValue{kind: sqliteBlob, raw: payload[dataOff : dataOff+n]}
			dataOff += n
		case st >= 13 && st%2 == 1:
			n := int((st - 13) / 2)
			if dataOff+n > len(payload) {
				return nil, errors.New("SQLite text 越界")
			}
			vals[i] = sqliteValue{kind: sqliteText, str: decodeSQLiteText(payload[dataOff:dataOff+n], textEnc)}
			dataOff += n
		default:
			return nil, fmt.Errorf("无效 SQLite 列类型: %d", st)
		}
	}
	return vals, nil
}

// ==================== KOReader Schema & Aggregation ====================

func parseSQLiteCreateTableColumns(sqlText string) []string {
	openIdx := strings.IndexByte(sqlText, '(')
	closeIdx := strings.LastIndexByte(sqlText, ')')
	if openIdx < 0 || closeIdx <= openIdx {
		return nil
	}
	body := sqlText[openIdx+1 : closeIdx]

	var defs []string
	depth := 0
	var quote rune
	start := 0
	for i, r := range body {
		if quote != 0 {
			if (quote == '[' && r == ']') || (quote != '[' && r == quote) {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"', '`', '[':
			quote = r
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				defs = append(defs, body[start:i])
				start = i + 1
			}
		}
	}
	defs = append(defs, body[start:])

	cols := make([]string, 0, len(defs))
	for _, seg := range defs {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		colName, quoted := extractLeadingSQLIdent(seg)
		if colName == "" {
			continue
		}
		lower := strings.ToLower(colName)
		if !quoted {
			switch lower {
			case "primary", "unique", "check", "foreign", "constraint":
				continue
			}
		}
		cols = append(cols, lower)
	}
	return cols
}

func extractLeadingSQLIdent(seg string) (ident string, quoted bool) {
	seg = strings.TrimSpace(seg)
	if seg == "" {
		return "", false
	}
	first := seg[0]
	if first == '"' || first == '\'' || first == '`' || first == '[' {
		endChar := first
		if first == '[' {
			endChar = ']'
		}
		if endIdx := strings.IndexByte(seg[1:], endChar); endIdx >= 0 {
			return strings.TrimSpace(seg[1 : 1+endIdx]), true
		}
	}
	for i, r := range seg {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '(' {
			return seg[:i], false
		}
	}
	return seg, false
}

func cleanKOReaderTitle(raw string) string {
	s := sanitizeImportText(raw, 120)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	for _, ext := range koEbookTitleExts {
		if strings.HasSuffix(lower, ext) && len(s) > len(ext) {
			s = strings.TrimSpace(s[:len(s)-len(ext)])
			break
		}
	}
	return s
}

func cleanKOReaderAuthor(raw string) string {
	s := sanitizeImportText(raw, 80)
	switch strings.ToLower(s) {
	case "", "n/a", "unknown", "未知", "未知作者":
		return ""
	default:
		return s
	}
}

// ParseKOReaderSQLite parses a KOReader statistics.sqlite3 (with optional WAL bytes)
// into a canonical legadobox-reading-import-v1 payload including per-book daily logs.
func ParseKOReaderSQLite(dbBytes, walBytes []byte, loc *time.Location, now time.Time) (*ReadingImportPayload, error) {
	if loc == nil {
		loc = time.Local
	}
	db, err := openSQLiteReadOnly(dbBytes, walBytes)
	if err != nil {
		return nil, err
	}

	type tableMeta struct {
		rootPage uint32
		colIndex map[string]int
	}
	tables := make(map[string]tableMeta)

	// sqlite_master lives at page 1: (type, name, tbl_name, rootpage, sql)
	err = db.scanTableRows(1, func(_ int64, cols []sqliteValue) error {
		if len(cols) < 5 {
			return nil
		}
		typ := strings.ToLower(strings.TrimSpace(cols[0].asString()))
		name := strings.ToLower(strings.TrimSpace(cols[1].asString()))
		if typ != "table" || name == "" {
			return nil
		}
		rp, ok := cols[3].asInt64()
		if !ok || rp <= 0 {
			return nil
		}
		colList := parseSQLiteCreateTableColumns(cols[4].asString())
		colIdx := make(map[string]int, len(colList))
		for i, c := range colList {
			colIdx[c] = i
		}
		tables[name] = tableMeta{rootPage: uint32(rp), colIndex: colIdx}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("解析 SQLite 目录表失败: %w", err)
	}

	bookTbl, hasBook := tables["book"]
	statName := ""
	var statTbl tableMeta
	if tm, ok := tables["page_stat_data"]; ok {
		statName = "page_stat_data"
		statTbl = tm
	} else if tm, ok := tables["page_stat"]; ok {
		statName = "page_stat"
		statTbl = tm
	}

	if !hasBook || statName == "" {
		return nil, errors.New("未在数据库中找到 KOReader 的 book / page_stat_data 表，请确认选择了 statistics.sqlite3")
	}

	type koBook struct {
		id            int64
		title         string
		author        string
		md5           string
		totalReadTime int64
	}

	booksByID := make(map[int64]*koBook)
	getCol := func(cols []sqliteValue, idx int, ok bool) (sqliteValue, bool) {
		if !ok || idx < 0 || idx >= len(cols) {
			return sqliteValue{}, false
		}
		return cols[idx], true
	}

	idCol, hasIDCol := bookTbl.colIndex["id"]
	titleCol, hasTitleCol := bookTbl.colIndex["title"]
	authorsCol, hasAuthorsCol := bookTbl.colIndex["authors"]
	if !hasAuthorsCol {
		authorsCol, hasAuthorsCol = bookTbl.colIndex["author"]
	}
	md5Col, hasMD5Col := bookTbl.colIndex["md5"]
	totalCol, hasTotalCol := bookTbl.colIndex["total_read_time"]

	err = db.scanTableRows(bookTbl.rootPage, func(rowid int64, cols []sqliteValue) error {
		bkID := rowid
		if v, ok := getCol(cols, idCol, hasIDCol); ok {
			if idVal, ok2 := v.asInt64(); ok2 && idVal > 0 {
				bkID = idVal
			}
		}
		var title, author, md5 string
		var tot int64
		if v, ok := getCol(cols, titleCol, hasTitleCol); ok {
			title = cleanKOReaderTitle(v.asString())
		}
		if v, ok := getCol(cols, authorsCol, hasAuthorsCol); ok {
			author = cleanKOReaderAuthor(v.asString())
		}
		if v, ok := getCol(cols, md5Col, hasMD5Col); ok {
			md5 = strings.ToLower(strings.TrimSpace(v.asString()))
		}
		if v, ok := getCol(cols, totalCol, hasTotalCol); ok {
			if tVal, ok2 := v.asInt64(); ok2 && tVal > 0 {
				tot = tVal
			}
		}
		if title == "" {
			title = fmt.Sprintf("KOReader 书籍 #%d", bkID)
		}
		booksByID[bkID] = &koBook{
			id:            bkID,
			title:         title,
			author:        author,
			md5:           md5,
			totalReadTime: tot,
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取 KOReader book 表失败: %w", err)
	}

	minUnix := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	maxUnix := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

	bookDaily := make(map[int64]map[string]int64)
	allDaily := make(map[string]int64)

	statBookCol, hasStatBook := statTbl.colIndex["id_book"]
	statStartCol, hasStatStart := statTbl.colIndex["start_time"]
	statDurCol, hasStatDur := statTbl.colIndex["duration"]
	if !hasStatBook || !hasStatStart || !hasStatDur {
		return nil, fmt.Errorf("KOReader %s 表缺少必要字段（id_book / start_time / duration）", statName)
	}

	err = db.scanTableRows(statTbl.rootPage, func(_ int64, cols []sqliteValue) error {
		vBook, ok1 := getCol(cols, statBookCol, true)
		vStart, ok2 := getCol(cols, statStartCol, true)
		vDur, ok3 := getCol(cols, statDurCol, true)
		if !ok1 || !ok2 || !ok3 {
			return nil
		}
		idBook, okB := vBook.asInt64()
		startUnix, okS := vStart.asInt64()
		dur, okD := vDur.asInt64()
		if !okB || !okS || !okD {
			return nil
		}
		if dur <= 0 || dur > maxDailySecLimit || startUnix < minUnix || startUnix > maxUnix {
			return nil
		}
		dateKey := time.Unix(startUnix, 0).In(loc).Format("20060102")
		if booksByID[idBook] != nil {
			dm := bookDaily[idBook]
			if dm == nil {
				dm = make(map[string]int64)
				bookDaily[idBook] = dm
			}
			dm[dateKey] += dur
		}
		allDaily[dateKey] += dur
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取 KOReader %s 表失败: %w", statName, err)
	}

	var sumAllDaily int64
	for d, sec := range allDaily {
		if sec > maxDailySecLimit {
			sec = maxDailySecLimit
			allDaily[d] = sec
		}
		if sec > 0 {
			sumAllDaily += sec
		} else {
			delete(allDaily, d)
		}
	}

	var extraTotalSec int64
	books := make([]ReadingImportBookInput, 0, len(booksByID))
	for id, bk := range booksByID {
		dm := bookDaily[id]
		var sumBkDaily int64
		if len(dm) > 0 {
			cleanDM := make(map[string]int64, len(dm))
			for d, sec := range dm {
				if sec <= 0 {
					continue
				}
				if sec > maxDailySecLimit {
					sec = maxDailySecLimit
				}
				cleanDM[d] = sec
				sumBkDaily += sec
			}
			dm = cleanDM
		}

		bkTotal := sumBkDaily
		if bkTotal <= 0 && bk.totalReadTime > 0 {
			bkTotal = bk.totalReadTime
			extraTotalSec += bk.totalReadTime
		}
		if bkTotal <= 0 {
			continue
		}

		srcBookID := fmt.Sprintf("ko_id_%d", bk.id)
		if bk.md5 != "" {
			srcBookID = "ko_" + bk.md5
		}

		books = append(books, ReadingImportBookInput{
			SourceBookID: srcBookID,
			Title:        bk.title,
			Author:       bk.author,
			TotalSec:     bkTotal,
			Daily:        dm,
		})
	}

	sort.Slice(books, func(i, j int) bool {
		if books[i].TotalSec != books[j].TotalSec {
			return books[i].TotalSec > books[j].TotalSec
		}
		if books[i].Title != books[j].Title {
			return books[i].Title < books[j].Title
		}
		return books[i].SourceBookID < books[j].SourceBookID
	})

	if len(books) > maxImportBooks {
		books = books[:maxImportBooks]
	}

	if sumAllDaily == 0 && extraTotalSec == 0 && len(books) == 0 {
		return nil, errors.New("未在 KOReader 数据库中找到有效的阅读时长记录")
	}

	payload := ReadingImportPayload{
		Schema:        readingImportSchemaV1,
		SourceID:      "koreader",
		SourceName:    "KOReader",
		ExportedAt:    now.Format(time.RFC3339),
		TotalSec:      sumAllDaily + extraTotalSec,
		ExtraTotalSec: extraTotalSec,
		Daily:         allDaily,
		Books:         books,
	}
	return ValidateReadingImportPayload(payload)
}

// ==================== HTTP Handlers ====================

func (a *App) handleReadingImportKOReaderLocal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	w.Header().Set("Cache-Control", "no-store")

	_, relPath, info, hasWal := detectLocalKOReaderStats(a.root)
	if info == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"found": false,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"found":       true,
		"path":        relPath,
		"sizeBytes":   info.Size(),
		"modTimeUnix": info.ModTime().Unix(),
		"hasWal":      hasWal,
	})
}

func readLimitedBytes(r io.Reader, limit int64, tooBigMsg string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New(tooBigMsg)
	}
	return b, nil
}

func (a *App) handleReadingImportKOReaderPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var dbBytes, walBytes []byte
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))

	switch {
	case strings.HasPrefix(ct, "application/json"):
		var req struct {
			UseLocal bool `json:"useLocal"`
		}
		body, err := readLimitedBytes(r.Body, 64<<10, "请求体过大")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := json.Unmarshal(bytes.TrimSpace(body), &req); err != nil || !req.UseLocal {
			writeJSONError(w, http.StatusBadRequest, "无效的 KOReader 本地读取请求")
			return
		}
		absPath, _, info, hasWal := detectLocalKOReaderStats(a.root)
		if info == nil || absPath == "" {
			writeJSONError(w, http.StatusNotFound, "本机未检测到 KOReader 的 statistics.sqlite3，请改用上传文件")
			return
		}
		if info.Size() > maxKOReaderDBBytes {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "本机 statistics.sqlite3 体积超过 32 MB 上限")
			return
		}
		dbBytes, err = os.ReadFile(absPath)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取本机 KOReader 数据库失败: %v", err))
			return
		}
		if hasWal {
			if wst, err := os.Stat(absPath + "-wal"); err == nil && !wst.IsDir() && wst.Size() <= maxKOReaderWalBytes {
				walBytes, _ = os.ReadFile(absPath + "-wal")
			}
		}

	case strings.HasPrefix(ct, "multipart/form-data"):
		if err := r.ParseMultipartForm(maxKOReaderDBBytes + (2 << 20)); err != nil {
			writeJSONError(w, http.StatusBadRequest, "上传表单解析失败，请确认文件大小不超过 32 MB")
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "请先选择 KOReader 的 statistics.sqlite3 文件")
			return
		}
		defer f.Close()
		dbBytes, err = readLimitedBytes(f, maxKOReaderDBBytes, "上传的 SQLite 文件超过 32 MB 上限")
		if err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
		if wf, _, wErr := r.FormFile("wal"); wErr == nil && wf != nil {
			defer wf.Close()
			if wb, err2 := readLimitedBytes(wf, maxKOReaderWalBytes, "WAL 文件过大"); err2 == nil {
				walBytes = wb
			}
		}

	default:
		var err error
		dbBytes, err = readLimitedBytes(r.Body, maxKOReaderDBBytes, "上传的 SQLite 文件超过 32 MB 上限")
		if err != nil {
			writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
	}

	payload, err := ParseKOReaderSQLite(dbBytes, walBytes, time.Local, time.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp := a.buildReadingImportPreviewResponse(payload)
	writeJSON(w, http.StatusOK, resp)
}
