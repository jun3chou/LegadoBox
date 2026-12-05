package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

type ImportResult struct {
	AutoImported   bool   `json:"autoImported"`
	ImportedCount  int    `json:"importedCount,omitempty"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	Detail         string `json:"detail,omitempty"`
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
	return runLocalBookImportFn(a.root)
}

func parseWorkerImportResponse(rawStdout []byte) (ImportResult, error) {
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
		return ImportResult{}, fmt.Errorf("worker error: %s", strings.TrimSpace(errStr))
	}
	if okVal, hasOK := obj["ok"].(bool); hasOK && !okVal {
		msg, _ := obj["message"].(string)
		if msg == "" {
			msg = "worker ok=false"
		}
		return ImportResult{}, fmt.Errorf("%s", msg)
	}

	count := 0
	for _, key := range []string{"imported", "importedCount", "count", "added"} {
		if v, ok := obj[key].(float64); ok {
			count = int(v)
			break
		}
	}
	if count == 0 {
		if arr, ok := obj["books"].([]any); ok {
			count = len(arr)
		}
	}
	return ImportResult{
		AutoImported:  true,
		ImportedCount: count,
		Detail:        jsonLine,
	}, nil
}

func truncateStr(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
