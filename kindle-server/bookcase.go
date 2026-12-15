package main

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxBookcaseBytes = 1 << 20

// Each column is one upright ID or a pile of IDs in top-to-bottom order.
// Empty rows are significant. A null order explicitly restores auto layout.
type bookcaseOrder struct {
	Width int     `json:"width"`
	Rows  [][]any `json:"rows"`
	Sides []int   `json:"sides,omitempty"`
}

func validBookcaseOrder(raw json.RawMessage) bool {
	if string(raw) == "null" {
		return true
	}
	var order bookcaseOrder
	if json.Unmarshal(raw, &order) != nil || order.Width <= 0 || order.Width > 65536 ||
		len(order.Rows) == 0 || len(order.Rows) > 4096 || len(order.Sides) > len(order.Rows) {
		return false
	}
	for _, side := range order.Sides {
		if side < -1 || side > 1 {
			return false
		}
	}
	seen := make(map[string]bool)
	for _, row := range order.Rows {
		if row == nil {
			return false
		}
		for _, col := range row {
			ids, pile := col.([]any)
			if !pile {
				ids = []any{col}
			}
			if len(ids) == 0 {
				return false
			}
			for _, v := range ids {
				id, ok := v.(string)
				if !ok || strings.TrimSpace(id) == "" || len(id) > 4096 || seen[id] {
					return false
				}
				seen[id] = true
			}
		}
	}
	return len(seen) > 0
}

func (a *App) handleBookcase(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	path := filepath.Join(a.root, "legado-box", "bookcase.json")
	device := a.getDeviceID()
	var order json.RawMessage
	switch r.Method {
	case http.MethodGet:
		f, err := os.Open(path)
		if err == nil {
			defer f.Close()
			order, err = io.ReadAll(io.LimitReader(f, maxBookcaseBytes+1))
		}
		if (err != nil && !os.IsNotExist(err)) || (err == nil && (len(order) > maxBookcaseBytes || !validBookcaseOrder(order))) {
			writeJSONError(w, 500, "读取书柜布局失败")
			return
		}
	case http.MethodPost:
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			writeJSONError(w, 415, "需要 JSON")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBookcaseBytes))
		if err != nil {
			writeJSONError(w, 413, "书柜布局过大")
			return
		}
		var req struct {
			Device string          `json:"deviceId"`
			Order  json.RawMessage `json:"order"`
		}
		if json.Unmarshal(data, &req) != nil || !validBookcaseOrder(req.Order) {
			writeJSONError(w, 400, "无效的书柜布局")
			return
		}
		if req.Device != device || device == "" {
			writeJSONError(w, 409, "设备已切换")
			return
		}
		if err := writeFileAtomic0600(path, req.Order); err != nil {
			writeJSONError(w, 500, "保存书柜布局失败")
			return
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSONError(w, 405, "不支持的请求")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "deviceId": device, "order": order})
}
