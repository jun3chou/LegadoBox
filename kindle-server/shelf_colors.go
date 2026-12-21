package main

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Keep Box presentation preferences out of the reader's own group file.
func shelfColorPath(root string) string {
	return filepath.Join(root, "legado-box", "shelf-colors.json")
}

func validShelfColor(color string) bool {
	switch color {
	case "blue", "mint", "honey", "clay", "rose", "iris", "slate":
		return true
	}
	return false
}

func readShelfColors(root string) (map[string]string, error) {
	colors := make(map[string]string)
	data, err := os.ReadFile(shelfColorPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return colors, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &colors); err != nil || colors == nil {
		return nil, errors.New("invalid shelf colors")
	}
	return colors, nil
}

func visibleShelfColors(root string, groups []ShelfGroup) map[string]string {
	result := make(map[string]string)
	if len(groups) == 0 {
		return result
	}
	colors, err := readShelfColors(root)
	if err != nil {
		return nil
	} // do not attempt a legacy import on a read error
	for _, g := range groups {
		if c := colors[g.ID]; validShelfColor(c) {
			result[g.ID] = c
		}
	}
	return result
}

// Writers run under opMu. A failed auxiliary cleanup must never replay a
// successful reader-side group deletion.
func saveShelfColors(root string, colors map[string]string) error {
	data, err := json.Marshal(colors)
	if err != nil {
		return err
	}
	return writeFileAtomic0600(shelfColorPath(root), data)
}

func forgetShelfColor(root, id string) error {
	colors, err := readShelfColors(root)
	if err != nil || colors[id] == "" {
		return err
	}
	delete(colors, id)
	return saveShelfColors(root, colors)
}

func (a *App) handleShelfColors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		writeJSONError(w, http.StatusUnsupportedMediaType, "请使用 JSON")
		return
	}
	var req struct {
		Device string            `json:"device"`
		Colors map[string]string `json:"colors"`
		Legacy map[string]string `json:"legacy"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil || json.Unmarshal(data, &req) != nil || len(req.Colors)+len(req.Legacy) == 0 {
		writeJSONError(w, 400, "无效的书夹颜色请求")
		return
	}
	if req.Device == "" || req.Device != a.getDeviceID() {
		writeJSONError(w, 409, "设备已变化，请重新连接")
		return
	}
	for _, changes := range []map[string]string{req.Colors, req.Legacy} {
		for id, c := range changes {
			if strings.TrimSpace(id) == "" || !validShelfColor(c) {
				writeJSONError(w, 400, "无效的分组或颜色")
				return
			}
		}
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()
	colors, err := readShelfColors(a.root)
	if err != nil {
		writeJSONError(w, 500, "读取书夹颜色失败")
		return
	}
	groups, _, _ := readShelfGroupsDisk(a.root, nil)
	changed := false
	confirmed := make(map[string]string)
	for _, g := range groups {
		c := req.Colors[g.ID]
		if c == "" {
			c = req.Legacy[g.ID]
			if c == "" {
				continue
			}
			// A concurrent editor's choice always wins over an old client cache.
			if validShelfColor(colors[g.ID]) {
				c = colors[g.ID]
			}
		}
		if colors[g.ID] != c {
			colors[g.ID] = c
			changed = true
		}
		confirmed[g.ID] = c
	}
	if len(confirmed) == 0 {
		writeJSONError(w, 409, "书夹已变化，请刷新书架")
		return
	}
	if changed && saveShelfColors(a.root, colors) != nil {
		writeJSONError(w, 500, "保存书夹颜色失败")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "bagColors": confirmed})
}
