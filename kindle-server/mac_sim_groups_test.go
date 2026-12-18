//go:build darwin && boxsim

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"unicode/utf8"
)

// The Kindle worker is unavailable on macOS. Keep only the simulator's
// synthetic shelf metadata on disk, in the format read by handleShelf.
// The simulator handler holds s.mu throughout the read-modify-write.
func (s *macSim) editShelfGroups(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Reader == "missing" {
		writeJSONError(w, 409, "开源阅读未安装")
		return
	}
	var req struct {
		Action, Group, Name, ExpectedName string
		IDs                               []string
		ExpectedMembers                   []string
		DeferRefresh                      bool
		Present, Pinned                   bool
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSONError(w, 400, "无效的分组请求")
		return
	}
	if s.cfg.Reader == "running" {
		allowed := s.cfg.version(true) == "0.7.1" && liveGroupAction(req.Action)
		if !allowed {
			writeJSON(w, 409, map[string]any{"ok": false, "code": "legado_running", "error": "请先退出开源阅读"})
			return
		}
	}
	var state struct {
		Groups  []ShelfGroup        `json:"groups"`
		Members map[string][]string `json:"members"`
		Pins    []string            `json:"pins"`
	}
	path := shelfGroupsPath(s.data.root)
	data, err := os.ReadFile(path)
	if !os.IsNotExist(err) && (err != nil || json.Unmarshal(data, &state) != nil) {
		writeJSONError(w, 500, "无法读取模拟分组")
		return
	}
	if state.Members == nil {
		state.Members = make(map[string][]string)
	}
	i := slices.IndexFunc(state.Groups, func(g ShelfGroup) bool { return g.ID == req.Group })
	if req.Action == "create" || req.Action == "rename" {
		req.Name = cleanShelfText(req.Name)
		if req.Name == "" || utf8.RuneCountInString(req.Name) > 40 {
			writeJSONError(w, 400, "分组名称需为 1 至 40 个字")
			return
		}
		for _, g := range state.Groups {
			if g.Name == req.Name && (req.Action == "create" || g.ID != req.Group) {
				writeJSONError(w, 400, "分组名称已存在")
				return
			}
		}
	}
	switch req.Action {
	case "create":
		state.Groups = append(state.Groups, ShelfGroup{ID: "sim-" + batchRandomHex(8), Name: req.Name})
	case "rename", "delete", "set_group_pinned":
		if req.Action == "delete" && (i < 0 || !groupDeleteMatches(req.ExpectedName, req.ExpectedMembers, state.Groups[i].Name, state.Members[req.Group])) {
			groupChanged(w)
			return
		}
		if i < 0 {
			writeJSONError(w, 404, "分组不存在")
			return
		}
		switch req.Action {
		case "rename":
			if s.cfg.Reader == "running" && req.ExpectedName != state.Groups[i].Name {
				writeJSONError(w, 409, "分组已变化，请刷新书架后重试")
				return
			}
			state.Groups[i].Name = req.Name
		case "set_group_pinned":
			state.Groups[i].Pinned = req.Pinned
		case "delete":
			state.Groups = slices.Delete(state.Groups, i, i+1)
			delete(state.Members, req.Group)
		}
	case "set_membership", "move_to_group", "set_pinned":
		if i < 0 && req.Action != "set_pinned" && !(req.Action == "move_to_group" && req.Group == "") {
			writeJSONError(w, 404, "分组不存在")
			return
		}
		if len(req.IDs) == 0 {
			writeJSONError(w, 400, "请先选择书籍")
			return
		}
		books := ReadLegadoShelf(s.data.root)
		for _, id := range req.IDs {
			if !slices.ContainsFunc(books, func(book ShelfBook) bool { return book.ID == id }) {
				writeJSONError(w, 400, fmt.Sprintf("书架不存在书籍 %q", id))
				return
			}
			remove := func(v string) bool { return v == id }
			switch req.Action {
			case "set_membership":
				if req.Present {
					state.Members[req.Group] = appendUniqueStr(state.Members[req.Group], id)
				} else {
					state.Members[req.Group] = slices.DeleteFunc(state.Members[req.Group], remove)
				}
			case "move_to_group":
				for gid, ids := range state.Members {
					state.Members[gid] = slices.DeleteFunc(ids, remove)
				}
				if req.Group != "" {
					state.Members[req.Group] = append(state.Members[req.Group], id)
				}
			case "set_pinned":
				if req.Pinned {
					state.Pins = appendUniqueStr(state.Pins, id)
				} else {
					state.Pins = slices.DeleteFunc(state.Pins, remove)
				}
			}
		}
	default:
		writeJSONError(w, 501, "Mac 模拟器暂不支持此书架操作")
		return
	}
	if err := writeJSONAtomic(path, &state); err != nil {
		writeJSONError(w, 500, "保存模拟分组失败")
		return
	}
	if req.DeferRefresh && (req.Action == "delete" || req.Action == "set_group_pinned") {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	// Return the same items, counts and capabilities as a normal refresh.
	get := r.Clone(r.Context())
	get.Method = http.MethodGet
	get.URL.RawQuery = ""
	s.data.handleShelf(w, get)
}
