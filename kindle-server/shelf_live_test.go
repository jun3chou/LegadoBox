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

func TestShelfRemoteFileCompatibility(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(state, "kindle-shelf.json")
	const disk = `[
		{"id":"sync","source":"local-book","cloudOnly":true,"remoteFile":" original.epub "},
		{"id":"local","source":"local-book","remoteFile":true},
		{"id":"flag","remoteFile":false},
		{"id":"empty","remoteFile":null},
		{"id":"missing"}
	]`
	if err := os.WriteFile(path, []byte(disk), 0600); err != nil {
		t.Fatal(err)
	}
	oldRunning, oldWorker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = oldRunning, oldWorker }()
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(context.Context, string, any, time.Duration) ([]byte, []byte, error) {
		return []byte(`{"ok":true,"result":{"books":[` +
			`{"id":"sync","bindingId":"remote","remoteFile":true},` +
			`{"id":"local","bindingId":"device","remoteFile":" local.epub "},` +
			`{"id":"flag","cloudOnly":true,"remoteFile":false},` +
			`{"id":"empty","remoteFile":null}` +
			`]}}`), nil, nil
	}
	ctx := context.Background()
	books, _ := ReadLegadoShelfLive(ctx, root)
	byID := make(map[string]ShelfBook)
	for _, b := range books {
		byID[b.ID] = b
	}
	for id, want := range map[string]string{"sync": "original.epub", "local": "local.epub", "flag": "", "empty": "", "missing": ""} {
		b, ok := byID[id]
		if !ok || b.RemoteFile != want || b.CloudOnly != (id == "sync" || id == "flag") {
			t.Fatalf("%s: present=%t remoteFile=%q cloudOnly=%t", id, ok, b.RemoteFile, b.CloudOnly)
		}
	}
	refs, err := resolveWorkerBookRefs(ctx, root, []string{"sync", "local"})
	if err != nil || len(refs) != 2 || refs[0]["binding"] != "remote" || refs[1]["binding"] != "device" {
		t.Fatalf("refs=%v err=%v", refs, err)
	}
	if _, err := resolveWorkerBookRefs(ctx, root, []string{"flag"}); err == nil {
		t.Fatal("missing binding accepted")
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != disk {
		t.Fatalf("disk shelf changed or unreadable: %v", err)
	}
}

func TestGroupDeleteSnapshot(t *testing.T) {
	root := t.TempDir()
	path := shelfGroupsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, members := range []string{`{"g":["a","b"]}`, `{"a":["g"],"b":["g"]}`} {
		data := `{"groups":[{"id":"g","name":"Trip"},{"id":"empty","name":"Empty"}],"members":` + members + `}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if !currentGroupMatches(root, "g", "Trip", []string{"b", "a"}) ||
			!currentGroupMatches(root, "empty", "Empty", []string{}) ||
			currentGroupMatches(root, "empty", "Empty", nil) {
			t.Fatal("invalid group confirmation", members)
		}
		for _, ids := range [][]string{{}, {"a"}, {"a", "a"}, {"a", "c"}} {
			if currentGroupMatches(root, "g", "Trip", ids) {
				t.Fatal("accepted stale selection", members, ids)
			}
		}
	}
}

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
	write(filepath.Join(state, "kindle-shelf.json"), `[{"id":"b","name":"Book"},{"id":"second","name":"Second"}]`)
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
			return []byte(`{"ok":true,"result":{"books":[` +
				`{"id":"b","bindingId":"binding","remoteFile":false},` +
				`{"id":"sync","bindingId":"sync-ref","cloudOnly":true,"remoteFile":true}` +
				`]}}`), nil, nil
		}
		edit := req["edit"].(map[string]any)
		action := edit["action"].(string)
		if action == "delete" && (edit["group"] != "g" || len(edit) != 2) {
			t.Fatalf("unsafe delete payload: %v", edit)
		}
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
	remove := `{"action":"delete","group":"g","expectedName":"Trip","expectedMembers":["b"],"deferRefresh":true}`
	post(strings.Replace(remove, "Trip", "Old", 1), "")
	post(strings.Replace(remove, `["b"]`, `["other"]`, 1), "")
	post(strings.Replace(remove, `["b"]`, `[]`, 1), "")
	post(strings.Replace(remove, `"g"`, `"other"`, 1), "")
	post(remove, "delete")
	move := `{"action":"move_before","id":"second","before":"b","expectedOrder":[{"id":"second"},{"id":"b","groupIds":["g"]}]}`
	post(move, "move_before")
	post(strings.Replace(move, `["g"]`, "[]", 1), "")
	post(strings.Replace(move, `"id":"second"}`, `"id":"second","manualRank":0}`, 1), "")
	post(strings.Replace(move, `"id":"second"}`, `"id":"second","pinned":true}`, 1), "")
	post(`{"action":"move_before","id":"b","before":"g"}`, "")
	for _, act := range []string{"delete", "remove", "move_to_group", "unknown"} {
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
	post(remove, "")
	post(create, "")
	busy = false
	available = 32 << 20
	post(remove, "")
	post(create, "")
	known = false
	available = 80 << 20
	post(create, "")
	known = true
	for _, v := range []string{"", "0.7.0", "0.7.2"} {
		write(version, v)
		post(remove, "")
		post(create, "")
	}
}
