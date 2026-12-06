package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type ImportBookOutcome struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type ImportResult struct {
	AutoImported   bool                `json:"autoImported"`
	ImportedCount  int                 `json:"importedCount,omitempty"`
	UnchangedCount int                 `json:"unchangedCount,omitempty"`
	FailedCount    int                 `json:"failedCount,omitempty"`
	FallbackReason string              `json:"fallbackReason,omitempty"`
	Detail         string              `json:"detail,omitempty"`
	Items          []ImportBookOutcome `json:"items,omitempty"`
}

var runLocalBookImportFn = platformImportLocalBooks

func (a *App) runAutoImport() ImportResult {
	if !a.opMu.TryLock() {
		return ImportResult{
			AutoImported:   false,
			FallbackReason: "后台正忙（正在更新或导入），文件已放入待导入书箱，请稍后重试解析或在开源阅读点击「导入 → USB 导入」",
		}
	}
	defer a.opMu.Unlock()
	res := runLocalBookImportFn(a.root)
	if res.AutoImported {
		cleanupImportedInboxBooks(a.root)
	}
	return res
}

func sha256FileHex(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cleanupImportedInboxBooks(root string) int {
	shelf := ReadLegadoShelf(root)
	shelfHashes := make(map[string]bool)
	for _, b := range shelf {
		if strings.HasPrefix(b.BookURL, "local://") {
			h := strings.TrimSpace(strings.TrimPrefix(b.BookURL, "local://"))
			if h != "" {
				shelfHashes[h] = true
			}
		}
	}
	if len(shelfHashes) == 0 {
		return 0
	}

	inboxBooksDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	entries, err := os.ReadDir(inboxBooksDir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, ent := range entries {
		if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		p := filepath.Join(inboxBooksDir, ent.Name())
		h, err := sha256FileHex(p)
		if err != nil || !shelfHashes[h] {
			continue
		}
		bookDataDir := filepath.Join(root, "kindle-legado", "data", "books", h)
		dataEntries, err := os.ReadDir(bookDataDir)
		if err != nil || len(dataEntries) == 0 {
			continue
		}
		if os.Remove(p) == nil {
			removed++
		}
	}
	return removed
}

func readStatInt(m map[string]any, keys ...string) int {
	if m == nil {
		return 0
	}
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return int(v)
		case int:
			return v
		case []any:
			return len(v)
		}
	}
	return 0
}

func parseWorkerImportResponse(rawStdout []byte, pendingBefore int) (ImportResult, error) {
	trimmed := bytes.TrimSpace(rawStdout)
	if len(trimmed) == 0 {
		return ImportResult{}, fmt.Errorf("worker returned empty stdout")
	}
	// Take last non-empty line in case worker prints diagnostics first.
	lines := strings.Split(string(trimmed), "\n")
	var jsonLine string
	for i := len(lines) - 1; i >= 0; i-- {
		s := strings.TrimSpace(lines[i])
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			jsonLine = s
			break
		}
	}
	if jsonLine == "" {
		return ImportResult{}, fmt.Errorf("unexpected worker output: %s", truncateStr(string(trimmed), 160))
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(jsonLine), &obj); err != nil {
		return ImportResult{}, fmt.Errorf("invalid worker JSON: %w", err)
	}
	if errStr, ok := obj["error"].(string); ok && strings.TrimSpace(errStr) != "" {
		return ImportResult{Detail: jsonLine}, fmt.Errorf("worker error: %s", strings.TrimSpace(errStr))
	}
	if okVal, hasOK := obj["ok"].(bool); hasOK && !okVal {
		msg, _ := obj["message"].(string)
		if msg == "" {
			msg = "worker ok=false"
		}
		return ImportResult{Detail: jsonLine}, fmt.Errorf("%s", msg)
	}

	stats := obj
	if resMap, ok := obj["result"].(map[string]any); ok && resMap != nil {
		if errStr, ok := resMap["error"].(string); ok && strings.TrimSpace(errStr) != "" {
			return ImportResult{Detail: jsonLine}, fmt.Errorf("worker error: %s", strings.TrimSpace(errStr))
		}
		stats = resMap
	}

	added := readStatInt(stats, "added", "imported", "importedCount", "count")
	if added == 0 {
		added = readStatInt(stats, "books")
	}
	if added == 0 && stats != nil {
		added = readStatInt(obj, "books")
	}
	unchanged := readStatInt(stats, "unchanged", "skipped")
	failed := readStatInt(stats, "failed", "errors")
	items := extractWorkerImportItems(stats, obj)

	if failed > 0 {
		return ImportResult{
			AutoImported:   false,
			ImportedCount:  added,
			UnchangedCount: unchanged,
			FailedCount:    failed,
			Detail:         jsonLine,
			Items:          items,
		}, fmt.Errorf("自动解析有 %d 本失败，文件已保留在待导入书箱，请在开源阅读手动点击「导入 → USB 导入」", failed)
	}
	if pendingBefore > 0 && added == 0 && unchanged == 0 {
		return ImportResult{
			AutoImported: false,
			Detail:       jsonLine,
			Items:        items,
		}, fmt.Errorf("自动解析未识别到待导入书籍（可能因开源阅读版本更新导致接口变化），文件已保留在待导入书箱，请在开源阅读手动点击「导入 → USB 导入」")
	}

	return ImportResult{
		AutoImported:   true,
		ImportedCount:  added,
		UnchangedCount: unchanged,
		Detail:         jsonLine,
		Items:          items,
	}, nil
}

func extractWorkerImportItems(stats, rootObj map[string]any) []ImportBookOutcome {
	var rawList []any
	for _, src := range []map[string]any{stats, rootObj} {
		if src == nil {
			continue
		}
		for _, key := range []string{"items", "results", "books"} {
			if arr, ok := src[key].([]any); ok && len(arr) > 0 {
				rawList = arr
				break
			}
		}
		if len(rawList) > 0 {
			break
		}
	}
	if len(rawList) == 0 {
		return nil
	}
	var out []ImportBookOutcome
	for _, el := range rawList {
		m, ok := el.(map[string]any)
		if !ok || m == nil {
			continue
		}
		var name string
		for _, nk := range []string{"name", "fileName", "filename", "file", "title"} {
			if s, _ := m[nk].(string); strings.TrimSpace(s) != "" {
				name = strings.TrimSpace(s)
				break
			}
		}
		var status string
		for _, sk := range []string{"status", "state", "result"} {
			if s, _ := m[sk].(string); strings.TrimSpace(s) != "" {
				status = strings.ToLower(strings.TrimSpace(s))
				break
			}
		}
		var reason string
		for _, rk := range []string{"reason", "error", "message"} {
			if s, _ := m[rk].(string); strings.TrimSpace(s) != "" {
				reason = strings.TrimSpace(s)
				break
			}
		}
		if status == "" {
			if reason != "" {
				status = "failed"
			} else {
				status = "imported"
			}
		}
		if name == "" && reason == "" {
			continue
		}
		out = append(out, ImportBookOutcome{
			Name:   name,
			Status: status,
			Reason: reason,
		})
	}
	return out
}

func truncateStr(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
