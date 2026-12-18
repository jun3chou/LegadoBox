package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveShelfGroups(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	version := filepath.Join(root, "kindle-legado", "VERSION")
	write(version, "0.7.1\n")
	write(filepath.Join(state, "kindle-shelf.json"), `[{"id":"b","name":"Book"}]`)
	write(shelfGroupsPath(root), `{"groups":{"g":{"value":"Trip","revision":1}},"members":{"g":{"b":{"value":true,"revision":2}}},"pins":{"g":{"value":true,"revision":3}}}`)
	oldRunning, oldWorker := isLegadoRunningFn, runWorkerOpFn
	oldMemory, oldBusy := liveMemAvailableBytesFn, liveLegadoImportBusyFn
	defer func() {
		isLegadoRunningFn, runWorkerOpFn = oldRunning, oldWorker
		liveMemAvailableBytesFn, liveLegadoImportBusyFn = oldMemory, oldBusy
	}()
	isLegadoRunningFn = func() bool { return true }
	available, known, busy := uint64(80<<20), true, false
	liveMemAvailableBytesFn = func() (uint64, bool) { return available, known }
	liveLegadoImportBusyFn = func(string) (bool, string) { return busy, "正在导入" }
	var calls []string
	runWorkerOpFn = func(ctx context.Context, root string, raw any, _ time.Duration) ([]byte, []byte, error) {
		if err := checkLiveShelfWorker(ctx, root, raw); err != nil {
			return nil, nil, err
		}
		req := raw.(map[string]any)
		if req["op"] == "shelf_view" {
			calls = append(calls, "view")
			return []byte(`{"ok":true,"result":{"books":[{"id":"b","bindingId":"binding"}]}}`), nil, nil
		}
		edit := req["edit"].(map[string]any)
		action := edit["action"].(string)
		if action == "set_membership" || action == "set_pinned" {
			refs := edit["books"].([]map[string]string)
			if len(refs) != 1 || refs[0]["binding"] != "binding" {
				t.Fatal(refs)
			}
		}
		calls = append(calls, action)
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	defer app.triggerShutdown()
	post := func(body, want string) {
		t.Helper()
		calls = nil
		rr := httptest.NewRecorder()
		app.handleShelfEdit(rr, httptest.NewRequest(http.MethodPost, "/api/shelf/edit", strings.NewReader(body)))
		status := http.StatusOK
		if want == "" {
			status = http.StatusConflict
		}
		if rr.Code != status || strings.Join(calls, ",") != want {
			t.Fatalf("body=%s status=%d calls=%v response=%s", body, rr.Code, calls, rr.Body.String())
		}
	}
	create := `{"action":"create","name":"Next"}`
	post(create, "create")
	post(`{"action":"rename","group":"g","expectedName":"Trip","name":"New"}`, "rename")
	post(`{"action":"rename","group":"g","expectedName":"Old","name":"New"}`, "")
	post(`{"action":"rename","group":"g","name":"New"}`, "")
	post(`{"action":"set_group_pinned","group":"g","pinned":false}`, "set_group_pinned")
	post(`{"action":"set_pinned","ids":["b"],"pinned":true}`, "view,set_pinned")
	post(`{"action":"set_membership","ids":["b"],"group":"g","present":true}`, "view,set_membership")
	post(`{"action":"set_membership","ids":["b"],"group":"g","present":false}`, "view,set_membership")
	for _, act := range []string{"delete", "remove", "move_to_group", "move_before", "unknown"} {
		post(`{"action":"`+act+`","group":"g","ids":["b"]}`, "")
	}
	ctx := context.WithValue(context.Background(), liveShelfEditKey{}, "set_pinned")
	for _, bad := range []map[string]any{
		{"op": "shelf_edit", "edit": map[string]any{"action": "remove"}},
		{"op": "shelf_edit", "edit": map[string]any{"action": "set_membership"}},
		{"op": "remove_book"}, {"op": "shelf_edit"},
	} {
		if err := checkLiveShelfWorker(ctx, root, bad); err == nil {
			t.Fatalf("unguarded payload %v", bad)
		}
	}
	if err := checkLiveShelfWorker(context.Background(), root, map[string]any{"op": "shelf_view"}); err == nil {
		t.Fatal("worker view allowed outside an edit")
	}
	busy = true
	post(create, "")
	busy = false
	available = 32 << 20
	post(create, "")
	known = false
	available = 80 << 20
	post(create, "")
	known = true
	for _, v := range []string{"", "0.7.0", "0.7.2"} {
		write(version, v)
		post(create, "")
	}
}
