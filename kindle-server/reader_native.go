package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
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
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	d.UseNumber()
	if len(data) > 65536 || !utf8.Valid(data) || d.Decode(&obj) != nil || obj == nil || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("进度文件异常，已保留原件")
	}
	if v, exists := obj["version"]; exists && v != json.Number("1") {
		return nil, errors.New("无法识别的进度版本，已保留原件")
	}
	return obj, nil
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
