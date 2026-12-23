package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

func validIndent(s string) bool { return len(s) <= 48 && strings.Trim(s, " 　") == "" }
func nativeConversion(s string) bool {
	return s == "off" || s == "traditional_to_simplified" || s == "simplified_to_traditional"
}
func configWarning(m map[string]any) string {
	const msg = "现有 WebDAV 配置含原生阅读无法识别的字段或格式，已保留原值，请在开源阅读中检查"
	for k, v := range m {
		switch k {
		case "url", "username", "password":
			if _, ok := v.(string); !ok {
				return msg
			}
		case "autoSync", "allowHttp":
			if _, ok := v.(bool); !ok {
				return msg
			}
		case "androidProgress":
			if v == nil {
				continue
			}
			ap, ok := v.(map[string]any)
			if !ok {
				return msg
			}
			for key, x := range ap {
				s, isString := x.(string)
				switch key {
				case "directory":
					if !isString || strings.ContainsAny(s, "/\\\x00") || strings.Contains(s, "..") {
						return msg
					}
				case "paragraphIndent":
					if !isString || !validIndent(s) {
						return msg
					}
				case "chineseConversion":
					if !nativeConversion(s) {
						return msg
					}
				case "inlineImages", "showChapterTitle", "replacementRules", "autoSync":
					if _, ok := x.(bool); !ok {
						return msg
					}
				default:
					return msg
				}
			}
		default:
			return msg
		}
	}
	return ""
}

func (a *App) handleNativePositions(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Binding, Action, Token string }
	if r.Method != "POST" || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil || !isLowerHexLen(req.ID, 32) || !isLowerHexLen(req.Binding, 32) {
		writeJSONError(w, 400, "书籍绑定信息无效")
		return
	}
	if !isLegadoAtLeast(a.root, 0, 7, 1) {
		writeJSONError(w, 422, "当前版本不支持位置检查")
		return
	}
	if nativeOperationPending(a.root) {
		writeJSONError(w, 409, "升级或恢复尚未完成")
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()
	if isLegadoRunningFn() {
		writeJSONError(w, 409, "请先退出开源阅读")
		return
	}
	progress := filepath.Join(a.root, "kindle-legado", "data", "progress")
	op := map[string]any{"progress": progress, "id": req.ID, "binding": req.Binding}
	stem := req.ID
	if req.Binding != req.ID {
		stem += "." + req.Binding
	}
	resume := isLegadoAtLeast(a.root, 0, 7, 2) && fileExists(filepath.Join(progress, stem+".json.resume"))
	switch {
	case req.Action == "preview":
		op["op"] = "sync_positions"
	case req.Action == "choose" && isLowerHexLen(req.Token, 64):
		op["op"] = "choose_sync_position"
		op["revision"] = req.Token
	case req.Action == "restore" && resume && isLowerHexLen(req.Token, 64):
		op["op"] = "restore_reading_position"
		op["token"] = req.Token
	default:
		writeJSONError(w, 422, "版本不支持或位置已变化，请重新检查")
		return
	}
	call := func() (map[string]any, error) {
		raw, err := runAndDecodeWorkerOp(r.Context(), a.root, op, 25*time.Second)
		if err != nil {
			return nil, err
		}
		var res map[string]any
		if json.Unmarshal(raw, &res) != nil || res == nil {
			return nil, errors.New("原生位置返回异常")
		}
		return res, nil
	}
	result, err := call()
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if req.Action == "preview" && resume && result["choices"] == nil && result["status"] != "busy" {
		op["op"] = "shelf_details"
		d, err := call()
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		result["resume"] = d["resume"]
	}
	if req.Action != "preview" {
		if result["status"] != "selected" && result["status"] != "restored" {
			writeJSONError(w, 409, "原文缺失、阅读器忙或位置已变化，请重新检查")
			return
		}
		a.invalidateStatusCache()
	}
	writeJSON(w, 200, map[string]any{"ok": true, "result": result})
}
