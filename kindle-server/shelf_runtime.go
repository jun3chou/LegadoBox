package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Permissions are issued by an individual handler. Never allow a whole family
// of worker requests just because one subcommand can run alongside the reader.
type shelfRequestKey struct{}
type shelfRequest struct {
	op, id string
	app    *App
}

func liveBlocked(msg string) error {
	return &workerOpError{Status: http.StatusConflict, Code: "busy", Msg: msg}
}

func liveReady(root string, minBytes uint64) error {
	if ReadLegadoVersion(root) != "0.7.1" {
		return &workerOpError{Status: 409, Code: "legado_running", Msg: "当前版本请先退出开源阅读后再操作"}
	}
	if nativeOperationPending(root) {
		return liveBlocked("升级或恢复尚未结束，请稍后再试")
	}
	if avail, ok := liveMemAvailableBytesFn(); !ok || avail < minBytes {
		return &workerOpError{Status: 409, Code: "low_memory", Msg: "Kindle 可用内存不足或无法确认，请稍后再试"}
	}
	if busy, detail := liveLegadoImportBusyFn(root); busy {
		return &workerOpError{Status: 409, Code: "legado_import_busy", Msg: detail + "，请稍后再试"}
	}
	return nil
}

func (a *App) shelfContext(ctx context.Context, op, id string) (context.Context, error) {
	if !isLegadoRunningFn() {
		return ctx, nil
	}
	request := shelfRequest{op, id, a}
	if err := request.ready(); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, shelfRequestKey{}, request), nil
}

func (p shelfRequest) ready() error {
	if p.app.isDeviceSleeping() {
		return liveBlocked("设备已休眠")
	}
	minBytes := minLiveImportMemAvailBytes
	if p.op == "export_cached_book" {
		// Leave room for EPUB assembly, the reader and filesystem staging.
		minBytes = 96 << 20
		free, _, err := platformDiskUsage(p.app.root)
		if err != nil || free < 64<<20 {
			return liveBlocked("导出至少需要 64 MiB 可用空间")
		}
	}
	if err := liveReady(p.app.root, minBytes); err != nil {
		return err
	}
	if p.op == "refresh_shelf_catalog" && !catalogIdle(p.app.root) {
		return liveBlocked("正在阅读、下载或刷新目录，请结束相关操作后再试")
	}
	return nil
}

func (p shelfRequest) authorize(root string, payload map[string]any) error {
	if p.app == nil || p.app.root != root || p.id == "" {
		return liveBlocked("无效的书架请求")
	}
	view := payload["op"] == "shelf_view" && len(payload) == 1
	allowed := false
	switch p.op {
	case "refresh_shelf_catalog":
		allowed = view || payload["batch"] == false
	case "switch_sources":
		offset, ok := payload["sourceOffset"].(int)
		allowed = len(payload) == 2 || (len(payload) == 3 && ok && offset > 0)
	case "set_shelf_cover":
		edit, _ := payload["edit"].(map[string]any)
		name, _ := edit["name"].(string)
		choose := edit["action"] == "choose" && strings.HasPrefix(name, "box-edit-") && filepath.Base(name) == name && len(edit) == 2
		reset := edit["action"] == "reset" && len(edit) == 1
		allowed = view || ((choose || reset) && payload["inbox"] == filepath.Join(root, "kindle-legado", "inbox"))
	case "export_cached_book":
		allowed = view || ((payload["format"] == "epub" || payload["format"] == "txt") && payload["inbox"] == filepath.Join(root, "kindle-legado", "inbox"))
	case "upload_android_book":
		allowed = view || payload["config"] == legadoWebDavConfigPath(root)
	case "set_shelf_refresh":
		_, ok := payload["skip"].(bool)
		allowed = view || ok
	}
	if !view && p.op != "switch_sources" {
		binding, _ := payload["binding"].(string)
		allowed = allowed && binding != ""
	}
	if !allowed || (!view && (payload["op"] != p.op || payload["id"] != p.id)) {
		return liveBlocked("阅读中不能执行此操作")
	}
	return p.ready()
}

// Compare both endpoints of a move with the ordering shown by the browser.
// The worker will recheck IDs under its own lock before publishing the order.
type shelfOrderItem struct {
	ID         string   `json:"id"`
	Pinned     bool     `json:"pinned"`
	ManualRank *int     `json:"manualRank"`
	LastOpened int64    `json:"lastOpened"`
	GroupIDs   []string `json:"groupIds"`
}

func liveOrderTargets(root, id, before, group string, expected []shelfOrderItem) bool {
	if id == before || len(expected) != 2 || expected[0].ID != id || expected[1].ID != before || expected[0].Pinned != expected[1].Pinned {
		return false
	}
	raw, err := os.ReadFile(shelfStatePath(root))
	var books []shelfOrderItem
	if err != nil || json.Unmarshal(bytesTrimSpaceBOM(raw), &books) != nil {
		return false
	}
	_, members, pins := readShelfGroupsDisk(root, nil)
	ranks := readShelfManualOrderDisk(root)
	found := map[string]bool{}
	for _, b := range books {
		if b.ID != id && b.ID != before {
			continue
		}
		prev := expected[0]
		if b.ID == before {
			prev = expected[1]
		}
		rank, has := ranks[b.ID]
		if pins[b.ID] != prev.Pinned || has != (prev.ManualRank != nil) || has && rank != *prev.ManualRank || !has && b.LastOpened != prev.LastOpened {
			return false
		}
		groups := members[b.ID]
		if group != "" && !slices.Contains(groups, group) {
			return false
		}
		slices.Sort(groups)
		slices.Sort(prev.GroupIDs)
		if !slices.Equal(groups, prev.GroupIDs) {
			return false
		}
		found[b.ID] = true
	}
	return found[id] && found[before]
}

func shelfChanged() error {
	return fmt.Errorf("%w: 书籍信息已变化，请刷新书架后重试", ErrShelfConflict)
}

// A stale browser tab must not clear the sleeping flag via touchActivity.
func (a *App) beginShelfAction(w http.ResponseWriter) bool {
	if a.isDeviceSleeping() {
		writeJSONError(w, 409, "设备已休眠，请唤醒后重试")
		return false
	}
	a.recordUserActivity()
	return true
}
