package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
)

var (
	fontMetaMu    sync.Mutex
	fontMetaCache = make(map[string]string)
)

// ReadFontDisplayName returns the preferred localized display name (Simplified Chinese > Traditional Chinese > English)
// parsed from an OpenType/TrueType `name` table, cached by path, size, and modTime.
func ReadFontDisplayName(path, fileName string, size, modTime int64) string {
	key := fmt.Sprintf("%s|%d|%d", path, size, modTime)
	fontMetaMu.Lock()
	if cached, ok := fontMetaCache[key]; ok {
		fontMetaMu.Unlock()
		return cached
	}
	fontMetaMu.Unlock()

	name := extractSFNTDisplayName(path)
	if name == "" {
		name = stripFontExt(fileName)
	}

	fontMetaMu.Lock()
	fontMetaCache[key] = name
	fontMetaMu.Unlock()
	return name
}

func stripFontExt(fileName string) string {
	ext := filepath.Ext(fileName)
	if ext != "" && len(fileName) > len(ext) {
		return fileName[:len(fileName)-len(ext)]
	}
	return fileName
}

func extractSFNTDisplayName(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	var hdr [12]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return ""
	}

	magic := binary.BigEndian.Uint32(hdr[0:4])
	sfntOffset := int64(0)
	if magic == 0x74746366 { // 'ttcf'
		var ttcOff [4]byte
		if _, err := io.ReadFull(f, ttcOff[:]); err != nil {
			return ""
		}
		sfntOffset = int64(binary.BigEndian.Uint32(ttcOff[:]))
		if _, err := f.Seek(sfntOffset, io.SeekStart); err != nil {
			return ""
		}
		if _, err := io.ReadFull(f, hdr[:]); err != nil {
			return ""
		}
		magic = binary.BigEndian.Uint32(hdr[0:4])
	}

	if magic != 0x00010000 && magic != 0x74727565 && magic != 0x4F54544F { // 1.0 / 'true' / 'OTTO'
		return ""
	}

	numTables := int(binary.BigEndian.Uint16(hdr[4:6]))
	if numTables <= 0 || numTables > 256 {
		return ""
	}

	dirBytes := make([]byte, numTables*16)
	if _, err := io.ReadFull(f, dirBytes); err != nil {
		return ""
	}

	var nameOff, nameLen uint32
	found := false
	for i := 0; i < numTables; i++ {
		rec := dirBytes[i*16 : (i+1)*16]
		if string(rec[0:4]) == "name" {
			nameOff = binary.BigEndian.Uint32(rec[8:12])
			nameLen = binary.BigEndian.Uint32(rec[12:16])
			found = true
			break
		}
	}
	if !found || nameLen < 6 || nameLen > 4*1024*1024 {
		return ""
	}

	if _, err := f.Seek(int64(nameOff), io.SeekStart); err != nil {
		return ""
	}
	data := make([]byte, nameLen)
	if _, err := io.ReadFull(f, data); err != nil {
		return ""
	}

	return parseNameTable(data)
}

func parseNameTable(data []byte) string {
	if len(data) < 6 {
		return ""
	}
	count := int(binary.BigEndian.Uint16(data[2:4]))
	strOff := int(binary.BigEndian.Uint16(data[4:6]))
	if strOff > len(data) || 6+count*12 > len(data) {
		return ""
	}

	bestScore := -1
	bestName := ""

	for i := 0; i < count; i++ {
		rec := data[6+i*12 : 18+i*12]
		pid := binary.BigEndian.Uint16(rec[0:2])
		eid := binary.BigEndian.Uint16(rec[2:4])
		lid := binary.BigEndian.Uint16(rec[4:6])
		nid := binary.BigEndian.Uint16(rec[6:8])
		ln := int(binary.BigEndian.Uint16(rec[8:10]))
		off := int(binary.BigEndian.Uint16(rec[10:12]))

		if nid != 1 && nid != 4 && nid != 16 {
			continue
		}
		start := strOff + off
		end := start + ln
		if start < strOff || end > len(data) || ln <= 0 {
			continue
		}

		decoded := decodeNameBytes(pid, eid, lid, data[start:end])
		cleaned := cleanFontName(decoded, nid)
		if cleaned == "" {
			continue
		}

		score := scoreFontName(pid, eid, lid, nid, cleaned)
		if score > bestScore {
			bestScore = score
			bestName = cleaned
		}
	}
	return bestName
}

func decodeNameBytes(pid, eid, lid uint16, raw []byte) string {
	switch pid {
	case 3, 0:
		if len(raw)%2 != 0 {
			return ""
		}
		u16 := make([]uint16, len(raw)/2)
		for i := 0; i < len(u16); i++ {
			u16[i] = binary.BigEndian.Uint16(raw[i*2 : i*2+2])
		}
		return string(utf16.Decode(u16))
	case 1:
		if eid != 0 || lid != 0 {
			return ""
		}
		for _, b := range raw {
			if b < 0x20 || b >= 0x7F {
				return ""
			}
		}
		return string(raw)
	default:
		return ""
	}
}

func cleanFontName(s string, nid uint16) string {
	s = strings.Map(func(r rune) rune {
		if r == 0 || r < 0x20 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if nid == 4 {
		for _, suf := range []string{" Regular", " regular", " 常规"} {
			if strings.HasSuffix(s, suf) && len(s) > len(suf) {
				s = strings.TrimSpace(strings.TrimSuffix(s, suf))
				break
			}
		}
	}
	return s
}

func scoreFontName(pid, eid, lid, nid uint16, name string) int {
	hasHan := false
	for _, r := range name {
		if unicode.Is(unicode.Han, r) {
			hasHan = true
			break
		}
	}

	var langScore int
	switch {
	case pid == 3 && (eid == 1 || eid == 10):
		switch lid {
		case 0x0804:
			langScore = 100
		case 0x1004:
			langScore = 90
		case 0x0404, 0x0C04, 0x1404:
			langScore = 80
		default:
			if hasHan {
				langScore = 70
			} else if lid == 0x0409 {
				langScore = 50
			} else {
				langScore = 30
			}
		}
	case pid == 0:
		if hasHan {
			langScore = 75
		} else {
			langScore = 40
		}
	case pid == 1:
		langScore = 20
	}

	bonus := 1
	switch nid {
	case 4:
		bonus = 3
	case 16:
		bonus = 2
	case 1:
		bonus = 1
	}
	return langScore + bonus
}
