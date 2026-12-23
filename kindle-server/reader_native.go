package main

import (
	"bytes"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const nativeMarkLimit = 4 << 20

func nativePrefix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
func nativeSuffix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

// Decode exactly one object. Only absence permits creating a fresh position.
func readPositionObject(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	d.UseNumber()
	if len(data) > 65536 || !utf8.Valid(data) || d.Decode(&obj) != nil || obj == nil || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("进度文件异常，已保留原件")
	}
	for _, key := range []string{"source", "toc", "chapter", "context", "document", "finishedChapter"} {
		if _, exists := obj[key]; exists && !nativeText(obj, key, 4095) {
			return nil, errors.New("进度字段异常，已保留原件")
		}
	}
	if raw, exists := obj["offset"]; exists {
		if n, ok := jsonInt64Val(raw); !ok || n < 0 || n > readerMaxProgressOff {
			return nil, errors.New("进度偏移无效，已保留原件")
		}
	}
	if v, exists := obj["version"]; exists && v != json.Number("1") {
		return nil, errors.New("无法识别的进度版本，已保留原件")
	}
	return obj, nil
}
func positionBelongsTo(m map[string]any, source, toc string) bool {
	for key, expect := range map[string]string{"source": source, "toc": toc} {
		if value, _ := m[key].(string); expect != "" && value != "" && expect != value {
			return false
		}
	}
	return true
}
func nativeText(m map[string]any, k string, limit int) bool {
	s, ok := m[k].(string)
	return ok && len(s) <= limit && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
func validateNativeMark(m map[string]any, url string) error {
	raw := mapEntryToRawAnnotation(m)
	_, sok := jsonInt64Val(m["start"])
	_, eok := jsonInt64Val(m["end"])
	if !sok || !eok || raw.Start < 0 || raw.Start > raw.End || raw.End > readerMaxProgressOff || !isLowerHexLen(raw.Document, 16) || !nativeText(m, "chapter", 4095) || raw.Chapter == "" {
		return errors.New("标注位置或正文指纹无效")
	}
	if strings.HasPrefix(url, "local://") && (!strings.HasPrefix(raw.Chapter, url+"/") || !isAllDigits(strings.TrimPrefix(raw.Chapter, url+"/"))) {
		return errors.New("标注与原书不匹配")
	}
	if !nativeText(m, "note", 256) {
		return errors.New("笔记超过 256 字节或格式异常，请在手机保留全文并调整")
	}
	if !nativeText(m, "quote", 2048) || raw.Start != raw.End && raw.End-raw.Start != int64(len(raw.Quote)) {
		return errors.New("划线超过 2048 字节或与原文范围不符")
	}
	if v, has := m["syncNonce"]; has {
		nonce, _ := v.(string)
		if !isLowerHexLen(nonce, 32) {
			return errors.New("标注版本标识无效")
		}
	}
	_, context := m["uniqueQuote"]
	if _, ok := m["uniqueQuote"].(bool); context && !ok {
		return errors.New("标注定位信息异常")
	}
	for _, key := range []string{"before", "after"} {
		if _, has := m[key]; (context || has) && !nativeText(m, key, 48) {
			return errors.New("标注前后文超过 48 字节或缺失")
		}
	}
	if _, ok := m["androidKey"]; ok && (!nativeText(m, "androidKey", 23) || !nativeText(m, "androidNote", 256)) {
		return errors.New("缺少原安卓笔记或配对异常")
	}
	for _, v := range m {
		switch v.(type) {
		case []any, map[string]any:
			return errors.New("不支持嵌套标注字段")
		}
	}
	return nil
}

func encodeNativeMarks(doc map[string]any, items []map[string]any, url string) ([]byte, error) {
	if v, ok := doc["webdavObserved"]; ok && v != nil {
		seen, ok := v.(map[string]any)
		account, _ := seen["account"].(string)
		ids, has := seen["ids"].([]any)
		if !ok || !isLowerHexLen(account, 64) || !has {
			return nil, errors.New("标注同步来源无效，已保留原件")
		}
		for _, id := range ids {
			if str, _ := id.(string); !isLowerHexLen(str, 64) {
				return nil, errors.New("标注同步记录无效，已保留原件")
			}
		}
	}
	if v, ok := doc["androidImports"]; ok {
		ids, has := v.([]any)
		if !has {
			return nil, errors.New("导入记录无效，已保留原件")
		}
		for _, id := range ids {
			if _, ok := id.(string); !ok {
				return nil, errors.New("导入记录异常，已保留原件")
			}
		}
	}
	if len(items) > 2048 {
		return nil, errors.New("单本书的标注不能超过 2048 条")
	}
	for i, m := range items {
		if err := validateNativeMark(m, url); err != nil {
			return nil, fmt.Errorf("第 %d 条：%w", i+1, err)
		}
	}
	doc["version"] = 1
	doc["items"] = items
	b, err := json.Marshal(doc)
	if len(b) > nativeMarkLimit {
		return nil, errors.New("单本书的标注超过 4 MiB，已保留原件")
	}
	return b, err
}

// Native stores switched sources under the original shelf id and the current
// binding. Restoring the first binding must select the short filename again.
func (e rawShelfEntry) progressID() string {
	id := sanitizeUploadFilename(e.ID)
	if !isLowerHexLen(id, 32) || strings.HasPrefix(e.BookURL, "local://") || e.Source == "" || e.BookURL == "" {
		return id
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode([2]string{e.Source, e.BookURL})
	binding := fmt.Sprintf("%x", md5.Sum(bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})))
	if id != binding {
		return id + "." + binding
	}
	return id
}
func (b ShelfBook) progressID() string {
	if isLowerHexLen(b.Binding, 32) && b.Binding != b.ID && isLowerHexLen(b.ID, 32) && !b.IsLocal {
		return b.ID + "." + b.Binding
	}
	if b.progressStem != "" {
		return b.progressStem
	}
	return sanitizeUploadFilename(b.ID)
}

// Array indexes describe the normalized UTF-8 file. Never apply their byte
// ranges to an original in another encoding.
func nativeTXT(dir string, data []byte) []rawBookChapterMeta {
	var rows []struct {
		Name       string
		Start, End *int64
	}
	if len(data) == 0 || data[0] != '[' || json.Unmarshal(data, &rows) != nil || len(rows) == 0 || len(rows) > 16384 {
		return nil
	}
	st, err := os.Stat(filepath.Join(dir, "body.txt"))
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	out := make([]rawBookChapterMeta, len(rows))
	var last int64
	for i, r := range rows {
		if r.Start == nil || r.End == nil || *r.Start < last || *r.End <= *r.Start || *r.End > st.Size() || *r.End-*r.Start > readerMaxProgressOff {
			return nil
		}
		out[i] = rawBookChapterMeta{Title: r.Name, Start: r.Start, End: r.End, Length: *r.End - *r.Start}
		last = *r.End
	}
	return out
}

func nativeChapter(path string, chs []ReaderChapterMeta, i int) (string, error) {
	if i < 0 || i >= len(chs) {
		return "", errors.New("章节目录已变化，请重新取书")
	}
	c := chs[i]
	if c.Start == nil || c.End == nil || *c.Start < 0 || *c.End <= *c.Start || *c.End-*c.Start > readerMaxProgressOff {
		return "", errors.New("TXT 章节范围无效")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b := make([]byte, *c.End-*c.Start)
	if _, err = f.ReadAt(b, *c.Start); err != nil || !utf8.Valid(b) {
		return "", errors.New("TXT 章节不完整或编码异常，请重新取书")
	}
	return string(b), nil
}
func nativeDocument(body string) string {
	h := fnv.New64a()
	_, _ = io.WriteString(h, body)
	return fmt.Sprintf("%016x", h.Sum64())
}
func nativeOffset(body string, off int64, ctx string) (int64, error) {
	valid := off >= 0 && off < int64(len(body)) && utf8.RuneStart(body[off])
	if valid && (ctx == "" || strings.HasPrefix(body[off:], ctx)) {
		return off, nil
	}
	if ctx != "" {
		if i := strings.Index(body, ctx); i >= 0 && strings.LastIndex(body, ctx) == i {
			return int64(i), nil
		}
	}
	return 0, errors.New("无法唯一定位原文，已保留原进度，请重新选择阅读位置")
}

func androidOffset(body, title, name string, off int64, ap AndroidProgressConfig) (int64, bool) {
	if off < 0 || off > int64(len(body)) || !utf8.ValidString(body[:off]) || ap.InlineImages || ap.ReplacementRules || ap.ChineseConversion != nil && *ap.ChineseConversion != "off" {
		return 0, false
	}
	units := func(s string) int64 { return int64(len(utf16.Encode([]rune(s)))) }
	var pos int64
	if ap.ShowChapterTitle {
		pos = units(title) + 1
	}
	start := 0
	fields := strings.Fields(title)
	if len(fields) > 0 {
		for i, f := range fields {
			fields[i] = regexp.QuoteMeta(f)
		}
		prefix := ""
		if name != "" {
			prefix = "|" + regexp.QuoteMeta(name)
		}
		re, err := regexp.Compile("^(?:[\\s　]|\\pP" + prefix + ")*" + strings.Join(fields, "[\\s　]+") + "[\\t\\p{Zs}]*(?:\\n|$)")
		if err != nil {
			return 0, false
		}
		if match := re.FindStringIndex(body); match != nil {
			start = match[1]
		}
	}
	trim := func(r rune) bool { return r <= ' ' || r == '　' }
	for _, line := range strings.SplitAfter(body[start:], "\n") {
		head := strings.TrimLeftFunc(line, trim)
		s := strings.TrimRightFunc(head, trim)
		if s != "" {
			at := int64(start + len(line) - len(head))
			pos += units(ap.ParagraphIndent)
			if off <= at {
				return pos, true
			}
			if off <= at+int64(len(s)) {
				return pos + units(s[:off-at]), true
			}
			pos += units(s) + 1
		}
		start += len(line)
	}
	return 0, false
}
