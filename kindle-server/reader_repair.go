package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Only deterministic, reversible transformations. Never infer note text,
// discard invalid items, or regenerate a device's sync identity.
func previewNativeRepair(root string, b rawShelfEntry, raw []byte) ([]byte, int, error) {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !utf8.Valid(raw) || dec.Decode(&doc) != nil || dec.Decode(new(any)) != io.EOF || doc["version"] != json.Number("1") {
		return nil, 0, errors.New("未知标注格式")
	}
	arr, ok := doc["items"].([]any)
	if !ok || len(arr) > 2048 {
		return nil, 0, errors.New("标注列表无效或超过 2048 条")
	}
	items := make([]map[string]any, 0, len(arr))
	count := 0
	var chs []ReaderChapterMeta
	var lastBody string
	last := -1
	for i, v := range arr {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, 0, errors.New("标注格式错误")
		}
		a := mapEntryToRawAnnotation(m)
		after, _ := m["after"].(string)
		changed := false
		if a.Quote == "" && a.Start == a.End && a.Document == "0000000000000000" {
			idx, ok := parseLocalChapterIndex(a.Chapter)
			dir, path, format := readerFile(root, b.BookURL)
			if !ok || dir == "" || after == "" {
				return nil, 0, fmt.Errorf("第 %d 条书签缺少定位依据", i+1)
			}
			if chs == nil {
				chs = readLocalReaderChapters(dir)
			}
			if idx < 0 || idx >= len(chs) {
				return nil, 0, errors.New("原书目录已变化")
			}
			if last != idx {
				last = idx
				if format == "txt" {
					lastBody, _ = nativeChapter(filepath.Join(dir, "body.txt"), chs, idx)
				} else {
					ps, _ := extractEpubChapterParagraphs(path, chs[idx].Path)
					lastBody = strings.Join(ps, "\n")
				}
			}
			at := strings.Index(lastBody, after)
			if at < 0 || at != strings.LastIndex(lastBody, after) {
				return nil, 0, errors.New("书签原文缺失或重复，请手动核对")
			}
			quote := nativePrefix(lastBody[at:], 96)
			if format == "txt" {
				m["document"] = nativeDocument(lastBody)
			} else {
				quote = nativePrefix(strings.SplitN(quote, "\n", 2)[0], 96)
			}
			if quote == "" || strings.Index(lastBody, quote) != strings.LastIndex(lastBody, quote) {
				return nil, 0, errors.New("无法唯一定位书签")
			}
			m["start"], m["end"], m["quote"] = at, at, quote
			m["before"], m["after"], m["uniqueQuote"] = nativeSuffix(lastBody[:at], 48), nativePrefix(lastBody[at+len(quote):], 48), true
			changed = true
		}
		if s, _ := m["before"].(string); len(s) > 48 {
			m["before"] = nativeSuffix(s, 48)
			changed = true
		}
		if s, _ := m["after"].(string); len(s) > 48 {
			m["after"] = nativePrefix(s, 48)
			changed = true
		}
		if changed {
			count++
		}
		items = append(items, m)
	}
	out, err := encodeNativeMarks(doc, items, b.BookURL)
	return out, count, err
}

func (a *App) handleNativeRepair(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Revision string }
	if r.Method != "POST" || json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&req) != nil {
		writeJSONError(w, 400, "无效请求")
		return
	}
	if req.ID != "" {
		if !a.opMu.TryLock() {
			writeJSONError(w, 409, "正在维护，请稍后重试")
			return
		}
		defer a.opMu.Unlock()
		if nativeOperationPending(a.root) {
			writeJSONError(w, 409, "升级或恢复尚未完成")
			return
		}
		release, err := lockReaderCommit(a.root)
		if err != nil {
			writeJSONError(w, 409, "阅读数据正在使用")
			return
		}
		defer release()
	}
	var shelf []rawShelfEntry
	data, err := os.ReadFile(filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json"))
	if err != nil || json.Unmarshal(data, &shelf) != nil {
		writeJSONError(w, 409, "书架暂不可读")
		return
	}
	rows := []map[string]any{}
	for _, b := range shelf {
		if r.Context().Err() != nil {
			return
		}
		if b.ID == "" || b.ID != sanitizeUploadFilename(b.ID) || req.ID != "" && req.ID != b.ID {
			continue
		}
		path := annotationFileCandidates(a.root, b.progressID())[0]
		st, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		row := map[string]any{"id": b.ID, "name": b.Name}
		if err != nil || !st.Mode().IsRegular() || st.Size() > nativeMarkLimit {
			row["error"] = "文件不可读或超过 4 MiB"
			rows = append(rows, row)
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			row["error"] = "读取失败"
			rows = append(rows, row)
			continue
		}
		out, n, err := previewNativeRepair(a.root, b, raw)
		if err != nil {
			row["error"] = err.Error()
			rows = append(rows, row)
			continue
		}
		if n == 0 {
			continue
		}
		rev := fmt.Sprintf("%x-%x", sha256.Sum256(raw), sha256.Sum256(out))
		if req.ID != "" {
			if rev != req.Revision {
				break
			}
			dest := filepath.Join(a.root, "legado-box", "annotation-backups")
			if os.MkdirAll(dest, 0700) != nil || writeFileAtomic0600(filepath.Join(dest, rev[:64]+".json"), raw) != nil || writeFileAtomic0600(path, out) != nil {
				writeJSONError(w, 500, "备份或写入失败")
				return
			}
			a.invalidateStatusCache()
			writeJSON(w, 200, map[string]any{"ok": true})
			return
		}
		row["revision"], row["count"] = rev, n
		rows = append(rows, row)
	}
	if req.ID != "" {
		writeJSONError(w, 409, "标注或目录已变化，请重新检查")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "rows": rows})
}
