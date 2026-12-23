package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	return liveReady(p.app.root, minBytes)
}

func (p shelfRequest) authorize(root string, payload map[string]any) error {
	if p.app == nil || p.app.root != root || p.id == "" {
		return liveBlocked("无效的书架请求")
	}
	view := payload["op"] == "shelf_view" && len(payload) == 1
	allowed := false
	switch p.op {
	case "export_cached_book":
		allowed = view || ((payload["format"] == "epub" || payload["format"] == "txt") && payload["inbox"] == filepath.Join(root, "kindle-legado", "inbox"))
	case "upload_android_book":
		allowed = view || payload["config"] == legadoWebDavConfigPath(root)
	case "set_shelf_refresh":
		_, ok := payload["skip"].(bool)
		allowed = view || ok
	}
	if !allowed || (!view && (payload["op"] != p.op || payload["id"] != p.id)) {
		return liveBlocked("阅读中不能执行此操作")
	}
	return p.ready()
}

// The native worker also validates both IDs under its shelf lock. Do not
// accept a group ID here: sorting from the book menu only reorders books.
func liveOrderTargets(root, id, before string) bool {
	raw, err := os.ReadFile(shelfStatePath(root))
	var books []struct {
		ID string `json:"id"`
	}
	if err != nil || id == before || json.Unmarshal(bytesTrimSpaceBOM(raw), &books) != nil {
		return false
	}
	var from, to bool
	for _, b := range books {
		from = from || b.ID == id
		to = to || b.ID == before
	}
	return from && to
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
	a.touchActivity()
	return true
}
