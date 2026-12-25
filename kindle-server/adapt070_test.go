package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdater070PreservesBackupsExportsAndFiltersDSStore(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	real070 := filepath.Join(home, "Downloads", "kindle-legado-0.7.0.zip")
	if _, err := os.Stat(real070); err != nil {
		t.Skip("real 0.7.0 zip not present in ~/Downloads")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "backups", "latest"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "exports"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "legado-box"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)

	_ = os.WriteFile(filepath.Join(root, "legado-box", "config.json"), []byte(`{"autoStartWithLegado":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\n# LEGADOBOX_AUTOSTART_BEGIN\n# hook\n# LEGADOBOX_AUTOSTART_END\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1"), []byte("1 60\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json"), []byte(`{"library":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "backups", "latest", "ready"), []byte("1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "backups", ".restore-pending"), []byte("pending\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "exports", "notes-20261215.md"), []byte("# 笔记\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-custom-kai"), 0o644)

	res, err := ApplyLegadoUpdate(root, real070)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate real 0.7.0 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.7.0" {
		t.Fatalf("unexpected 0.7.0 UpdateResult: %+v", res)
	}
	if !isLegadoAutoStartHookActive(root) {
		t.Fatalf("expected autostart hook preserved across 0.7.0 upgrade")
	}
	if dirExists(filepath.Join(root, "kindle-legado-backup")) {
		t.Fatalf("expected no kindle-legado-backup directory created")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "backups", "latest", "ready")) {
		t.Fatalf("expected backups/latest/ready preserved across 0.7.0 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "backups", ".restore-pending")) {
		t.Fatalf("expected backups/.restore-pending preserved across 0.7.0 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "exports", "notes-20261215.md")) {
		t.Fatalf("expected exports/ preserved across 0.7.0 upgrade")
	}
	if !dirExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries")) {
		t.Fatalf("expected inbox/dictionaries created")
	}
	if fileExists(filepath.Join(root, "kindle-legado", ".DS_Store")) || fileExists(filepath.Join(root, "fonts", ".DS_Store")) {
		t.Fatalf("expected .DS_Store filtered during 0.7.0 extraction")
	}
	if !fileExists(filepath.Join(root, "fonts", "AlibabaPuHuiTi-3-55-Regular.ttf")) {
		t.Fatalf("expected AlibabaPuHuiTi-3-55-Regular.ttf merged into shared /fonts")
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-custom-kai" {
		t.Fatalf("expected custom font preserved, got %q err=%v", string(b), err)
	}
}

func TestBookUploadLimits070(t *testing.T) {
	root061 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root061, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root061, "kindle-legado", "VERSION"), []byte("0.6.1\n"), 0o644)

	if st, _ := validateBookUploadBudget(root061, "big.txt", 20<<20); st == 0 {
		t.Fatalf("expected 0.6.1 to reject 20 MiB TXT")
	}
	if st, _ := validateBookUploadBudget(root061, "big.mobi", 40<<20); st == 0 {
		t.Fatalf("expected 0.6.1 to reject 40 MiB MOBI")
	}

	root070 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root070, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root070, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)

	if st, msg := validateBookUploadBudget(root070, "big.txt", 200<<20); st != 0 && st != http.StatusInsufficientStorage {
		t.Fatalf("expected 0.7.0 to allow 200 MiB TXT (or only disk-space check), got %d: %s", st, msg)
	}
	if st, _ := validateBookUploadBudget(root070, "huge.txt", 260<<20); st != http.StatusBadRequest {
		t.Fatalf("expected 0.7.0 to reject 260 MiB TXT, got %d", st)
	}
	if st, msg := validateBookUploadBudget(root070, "big.mobi", 400<<20); st != 0 && st != http.StatusInsufficientStorage {
		t.Fatalf("expected 0.7.0 to allow 400 MiB MOBI (or only disk-space check), got %d: %s", st, msg)
	}
	if st, _ := validateBookUploadBudget(root070, "huge.azw3", 520<<20); st != http.StatusBadRequest {
		t.Fatalf("expected 0.7.0 to reject 520 MiB AZW3, got %d", st)
	}
}

func TestShelfEdit070GroupPinMoveAndManualOrder(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"Book1","lastOpened":100},
		{"id":"b2","name":"Book2","lastOpened":200}
	]`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf-groups.json"), []byte(`{
		"groups":[{"id":"g1","name":"Normal","pinned":false},{"id":"g2","name":"PinnedGrp","pinned":true}],
		"members":{"g1":["b1"]}
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-manual-order.json"), []byte(`["b1","g1","b2"]`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "shelf-order"), []byte("manual\n"), 0o644)

	books, groups := ReadLegadoShelfWithMeta(root)
	if len(groups) != 2 || groups[0].ID != "g2" || !groups[0].Pinned {
		t.Fatalf("expected pinned group g2 sorted first, got %+v", groups)
	}
	if groups[1].ID != "g1" || groups[1].ManualRank == nil || *groups[1].ManualRank != 2 {
		t.Fatalf("expected group g1 manualRank=2, got %+v", groups[1])
	}
	if len(books) != 2 || books[0].ID != "b1" || books[0].ManualRank == nil || *books[0].ManualRank != 1 {
		t.Fatalf("expected manual order b1 (rank=1) before b2, got %+v", books)
	}
	if books[1].ID != "b2" || books[1].ManualRank == nil || *books[1].ManualRank != 3 {
		t.Fatalf("expected b2 manualRank=3, got %+v", books[1])
	}

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var seenEdits []map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		op, _ := p["op"].(string)
		if op == "shelf_view" {
			return []byte(`{"ok":true,"result":{"groups":[{"id":"g1","name":"Normal"},{"id":"g2","name":"PinnedGrp","pinned":true}],"books":[{"id":"b1","binding":"bind-1"},{"id":"b2","binding":"bind-2"}]}}`), nil, nil
		}
		if op == "shelf_edit" {
			if ed, ok := p["edit"].(map[string]any); ok {
				seenEdits = append(seenEdits, ed)
			}
			return []byte(`{"ok":true,"result":{"ok":true}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	for _, body := range []string{
		`{"action":"set_group_pinned","group":"g1","pinned":true}`,
		`{"action":"move_to_group","group":"g2","ids":["b1"]}`,
		`{"action":"move_before","id":"b2","before":"b1"}`,
	} {
		resp, err := http.Post(ts.URL+"/api/shelf/edit", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST /api/shelf/edit (%s) status=%d body=%s", body, resp.StatusCode, string(b))
		}
	}
	if len(seenEdits) != 3 {
		t.Fatalf("expected 3 shelf_edit worker calls, got %d", len(seenEdits))
	}
	if seenEdits[0]["action"] != "set_group_pinned" || seenEdits[1]["action"] != "move_to_group" || seenEdits[2]["action"] != "move_before" {
		t.Fatalf("unexpected shelf_edit actions: %+v", seenEdits)
	}
}

func TestShelfOrderModesLiveSyncAndMoveBeforeWritesManual(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"z_tie1","name":"Zeta","lastOpened":200},
		{"id":"a_tie2","name":"Alpha","lastOpened":200},
		{"id":"m_pin","name":"Middle","lastOpened":50},
		{"id":"b_new","name":"Beta","lastOpened":300}
	]`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf-groups.json"), []byte(`{
		"groups":[],
		"pins":["m_pin"]
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-manual-order.json"), []byte(`["a_tie2","z_tie1","b_new"]`), 0o644)

	idsOf := func(books []ShelfBook) []string {
		out := make([]string, len(books))
		for i, b := range books {
			out[i] = b.ID
		}
		return out
	}

	// Missing shelf-order defaults to recent and ignores manual order; ties keep shelf file order.
	books, _ := ReadLegadoShelfWithMeta(root)
	if got := strings.Join(idsOf(books), ","); got != "m_pin,b_new,z_tie1,a_tie2" {
		t.Fatalf("default recent order mismatch: %s", got)
	}
	if books[1].RecentOrder != 1 || books[2].RecentOrder != 2 || books[3].RecentOrder != 3 || books[0].RecentOrder != 4 {
		t.Fatalf("unexpected recentOrder values: %+v", books)
	}

	// Explicit recent also ignores manual order.
	_ = os.WriteFile(filepath.Join(stateDir, "shelf-order"), []byte("recent\n"), 0o644)
	books, _ = ReadLegadoShelfWithMeta(root)
	if got := strings.Join(idsOf(books), ","); got != "m_pin,b_new,z_tie1,a_tie2" {
		t.Fatalf("recent order mismatch: %s", got)
	}

	// Title sorts pinned first, then UTF-8 name ascending.
	_ = os.WriteFile(filepath.Join(stateDir, "shelf-order"), []byte("title\n"), 0o644)
	books, _ = ReadLegadoShelfWithMeta(root)
	if got := strings.Join(idsOf(books), ","); got != "m_pin,a_tie2,b_new,z_tie1" {
		t.Fatalf("title order mismatch: %s", got)
	}

	// Manual sorts pinned first, then 1-based manualRank ascending.
	_ = os.WriteFile(filepath.Join(stateDir, "shelf-order"), []byte("manual\n"), 0o644)
	books, _ = ReadLegadoShelfWithMeta(root)
	if got := strings.Join(idsOf(books), ","); got != "m_pin,a_tie2,z_tie1,b_new" {
		t.Fatalf("manual order mismatch: %s", got)
	}

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	// Worker omitting manualRank must clear stale disk manualRank.
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		if p["op"] == "shelf_view" {
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"z_tie1","binding":"b1","manualRank":2},{"id":"a_tie2","binding":"b2"},{"id":"m_pin","binding":"b3","pinned":true},{"id":"b_new","binding":"b4","manualRank":1}]}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{"ok":true}}`), nil, nil
	}
	liveBooks, _ := ReadLegadoShelfLive(context.Background(), root)
	if got := strings.Join(idsOf(liveBooks), ","); got != "m_pin,b_new,z_tie1,a_tie2" {
		t.Fatalf("live manual order mismatch after clearing stale rank: %s", got)
	}
	if liveBooks[3].ManualRank != nil {
		t.Fatalf("expected stale manualRank on a_tie2 to be cleared, got %v", *liveBooks[3].ManualRank)
	}

	// move_before persists manual\n into shelf-order and returns shelfOrder: "manual".
	_ = os.WriteFile(filepath.Join(stateDir, "shelf-order"), []byte("recent\n"), 0o644)
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/shelf/edit", "application/json", strings.NewReader(`{"action":"move_before","id":"z_tie1","before":"b_new"}`))
	if err != nil {
		t.Fatal(err)
	}
	var editRes struct {
		OK         bool   `json:"ok"`
		ShelfOrder string `json:"shelfOrder"`
	}
	err = json.NewDecoder(resp.Body).Decode(&editRes)
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || !editRes.OK || editRes.ShelfOrder != "manual" {
		t.Fatalf("unexpected move_before response: status=%d err=%v body=%+v", resp.StatusCode, err, editRes)
	}
	rawOrder, err := os.ReadFile(shelfOrderPath(root))
	if err != nil || string(rawOrder) != "manual\n" {
		t.Fatalf("expected shelf-order written as manual\\n, got %q (err=%v)", string(rawOrder), err)
	}
}

func TestDictNativeAndVocabulary070(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "dictionaries"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "vocabulary"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "dictionaries"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "dictionaries", "index.json"), []byte(`[{"id":"stardict-1","name":"牛津简明","format":"StarDict","entries":12000,"preferred":true}]`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "vocabulary", "vocab.jsonl"), []byte("{\"term\":\"ephemeral\",\"meaning\":\"短暂的\",\"book\":\"TestBook\",\"hits\":3}\n{\"term\":\"serendipity\",\"meaning\":\"意外发现\",\"hits\":1}\n"), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var actions []string
	var importedID string
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		if p["op"] == "dictionary" {
			act, _ := p["action"].(string)
			actions = append(actions, act)
			switch act {
			case "browse":
				return []byte(`{"ok":true,"result":{"items":[{"id":"abcd1234","name":"现代汉语词典","count":57691}]}}`), nil, nil
			case "import":
				importedID, _ = p["id"].(string)
				return []byte(`{"ok":true,"result":{"items":[{"id":"abcd1234","name":"现代汉语词典","enabled":true,"count":57691}]}}`), nil, nil
			default:
				return []byte(`{"ok":true,"result":{"items":[{"id":"stardict-1","name":"牛津简明","enabled":true}]}}`), nil, nil
			}
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/dictionary/native?refresh=1")
	if err != nil {
		t.Fatal(err)
	}
	var nativeRes NativeDictStatus
	_ = json.NewDecoder(resp.Body).Decode(&nativeRes)
	resp.Body.Close()
	if !nativeRes.Supported || len(nativeRes.Items) != 1 || nativeRes.Items[0].ID != "stardict-1" || !nativeRes.Items[0].Preferred {
		t.Fatalf("unexpected native dict status: %+v actions=%v", nativeRes, actions)
	}
	if len(actions) != 2 || actions[0] != "list" || actions[1] != "browse" {
		t.Fatalf("expected refresh=1 to call list then browse, got %v", actions)
	}

	// Legacy /api/dictionary must return 404 after removal.
	legResp, err := http.Get(ts.URL + "/api/dictionary")
	if err != nil {
		t.Fatal(err)
	}
	legResp.Body.Close()
	if legResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected legacy /api/dictionary to return 404, got %d", legResp.StatusCode)
	}

	// Calling action="import" with empty id must discover candidates via browse and import candidate ID (preventing "missing dictionary").
	actions = nil
	autoResp, err := http.Post(ts.URL+"/api/dictionary/native/action", "application/json", strings.NewReader(`{"action":"import","id":""}`))
	if err != nil {
		t.Fatal(err)
	}
	autoResp.Body.Close()
	if autoResp.StatusCode != http.StatusOK || importedID != "abcd1234" {
		t.Fatalf("expected empty-id import to import candidate abcd1234, status=%d importedID=%q actions=%v", autoResp.StatusCode, importedID, actions)
	}

	actions = nil
	actResp, err := http.Post(ts.URL+"/api/dictionary/native/action", "application/json", strings.NewReader(`{"action":"prefer","id":"stardict-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	actResp.Body.Close()
	if actResp.StatusCode != http.StatusOK || len(actions) == 0 || actions[0] != "prefer" {
		t.Fatalf("expected prefer action OK, status=%d actions=%v", actResp.StatusCode, actions)
	}

	// Upload zip with subdir + README.txt: must extract StarDict files flat into inbox/dictionaries/ (no subdir, no README.txt).
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	wIfo, _ := zw.Create("现代汉语词典/xiandaihanyucidian_fix.ifo")
	_, _ = wIfo.Write([]byte("StarDict's dict ifo file\nbookname=现代汉语词典\n"))
	wIdx, _ := zw.Create("现代汉语词典/xiandaihanyucidian_fix.idx")
	_, _ = wIdx.Write([]byte("idx"))
	wDz, _ := zw.Create("现代汉语词典/xiandaihanyucidian_fix.dict.dz")
	_, _ = wDz.Write([]byte("dz"))
	wReadme, _ := zw.Create("现代汉语词典/README.txt")
	_, _ = wReadme.Write([]byte("ignore me"))
	_ = zw.Close()

	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "现代汉语词典.zip")
	_, _ = fw.Write(zipBuf.Bytes())
	_ = mw.Close()

	// Upload zip while Legado is running (with sufficient memory): must extract flat, index live, and auto-clean inbox source files.
	origBusyFn := liveLegadoImportBusyFn
	origMemFn := liveMemAvailableBytesFn
	isLegadoRunningFn = func() bool { return true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	liveMemAvailableBytesFn = func() (uint64, bool) { return 256 << 20, true }
	defer func() {
		liveLegadoImportBusyFn = origBusyFn
		liveMemAvailableBytesFn = origMemFn
	}()

	actions = nil
	sawFlatFiles := false
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		act, _ := p["action"].(string)
		actions = append(actions, act)
		switch act {
		case "browse":
			if fileExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "xiandaihanyucidian_fix.ifo")) &&
				fileExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "xiandaihanyucidian_fix.idx")) &&
				fileExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "xiandaihanyucidian_fix.dict.dz")) &&
				!fileExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "README.txt")) &&
				!dirExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "现代汉语词典")) {
				sawFlatFiles = true
			}
			return []byte(`{"ok":true,"result":{"items":[{"id":"abcd1234","name":"现代汉语词典","count":57691}]}}`), nil, nil
		case "import":
			return []byte(`{"ok":true,"result":{"items":[{"id":"abcd1234","name":"现代汉语词典","enabled":true,"count":57691}]}}`), nil, nil
		case "list":
			if len(actions) <= 2 {
				return []byte(`{"ok":true,"result":{"items":[]}}`), nil, nil
			}
			return []byte(`{"ok":true,"result":{"items":[{"id":"abcd1234","name":"现代汉语词典","enabled":true,"count":57691}]}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}
	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/dictionary/native/upload", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upResp, err := http.DefaultClient.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	var upRes struct {
		OK     bool             `json:"ok"`
		Staged bool             `json:"staged"`
		Status NativeDictStatus `json:"status"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&upRes)
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusOK || !upRes.OK || upRes.Staged || !sawFlatFiles {
		t.Fatalf("live upload Chinese zip failed: status=%d res=%+v sawFlatFiles=%v", upResp.StatusCode, upRes, sawFlatFiles)
	}
	if len(upRes.Status.Items) != 1 || upRes.Status.Items[0].Name != "现代汉语词典" || !upRes.Status.Items[0].Preferred || len(upRes.Status.PendingFiles) != 0 || len(upRes.Status.InboxEntries) != 0 {
		t.Fatalf("expected installed dict and auto-cleaned inbox after live upload: %+v", upRes.Status)
	}

	// Upload that finds 0 candidates must return 400 and auto-clean uploaded file from inbox.
	var failMp bytes.Buffer
	failMw := multipart.NewWriter(&failMp)
	failFw, _ := failMw.CreateFormFile("file", "bad.txt")
	_, _ = failFw.Write([]byte("not a dict"))
	_ = failMw.Close()
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		return []byte(`{"ok":true,"result":{"items":[]}}`), nil, nil
	}
	failReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/dictionary/native/upload", &failMp)
	failReq.Header.Set("Content-Type", failMw.FormDataContentType())
	failResp, err := http.DefaultClient.Do(failReq)
	if err != nil {
		t.Fatal(err)
	}
	failResp.Body.Close()
	if failResp.StatusCode != http.StatusBadRequest || fileExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "bad.txt")) {
		t.Fatalf("expected 400 and auto-deleted bad.txt, status=%d exists=%v", failResp.StatusCode, fileExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "bad.txt")))
	}

	isLegadoRunningFn = func() bool { return false }

	// Test deleting a leftover directory from inbox/dictionaries/ via DELETE /api/dictionary/native/inbox
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "unknown"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "unknown", "stale.ifo"), []byte("x"), 0o644)

	badDelReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/dictionary/native/inbox?name=../data", nil)
	badDelResp, err := http.DefaultClient.Do(badDelReq)
	if err != nil {
		t.Fatal(err)
	}
	badDelResp.Body.Close()
	if badDelResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on path traversal delete, got %d", badDelResp.StatusCode)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/dictionary/native/inbox?name=unknown", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	var delRes struct {
		OK     bool             `json:"ok"`
		Status NativeDictStatus `json:"status"`
	}
	_ = json.NewDecoder(delResp.Body).Decode(&delRes)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK || !delRes.OK || dirExists(filepath.Join(root, "kindle-legado", "inbox", "dictionaries", "unknown")) {
		t.Fatalf("expected unknown/ deleted via API, status=%d res=%+v", delResp.StatusCode, delRes)
	}
	if len(delRes.Status.InboxEntries) != 0 {
		t.Fatalf("expected 0 remaining inbox entries after deleting unknown/, got %+v", delRes.Status.InboxEntries)
	}

	humErr := humanizeWorkerEnvelopeError(workerEnvelope{Error: "missing dictionary"})
	if !strings.Contains(humErr.Msg, "未找到可索引的词典") {
		t.Fatalf("expected humanized missing dictionary error, got %+v", humErr)
	}

	vResp, err := http.Get(ts.URL + "/api/vocabulary")
	if err != nil {
		t.Fatal(err)
	}
	var vRes struct {
		OK    bool             `json:"ok"`
		Total int              `json:"total"`
		Items []VocabularyItem `json:"items"`
	}
	_ = json.NewDecoder(vResp.Body).Decode(&vRes)
	vResp.Body.Close()
	if !vRes.OK || vRes.Total != 2 || vRes.Items[0].Term != "ephemeral" {
		t.Fatalf("unexpected vocabulary response: %+v", vRes)
	}

	txtResp, err := http.Get(ts.URL + "/api/vocabulary?format=txt")
	if err != nil {
		t.Fatal(err)
	}
	txtBody, _ := io.ReadAll(txtResp.Body)
	txtResp.Body.Close()
	if txtResp.StatusCode != http.StatusOK || !strings.Contains(string(txtBody), "ephemeral\t短暂的") {
		t.Fatalf("unexpected vocabulary txt export: status=%d body=%q", txtResp.StatusCode, string(txtBody))
	}
}

func TestStorageAndExports070(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "chapters"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "backups", "latest"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "exports"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "chapters", "c1.txt"), []byte("hello"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "backups", "latest", "ready"), []byte("1"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "exports", "notes.md"), []byte("# Notes"), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var seenStorageAction string
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		if p["op"] == "storage" {
			seenStorageAction, _ = p["action"].(string)
			return []byte(`{"ok":true,"result":{"ok":true}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/legado/storage")
	if err != nil {
		t.Fatal(err)
	}
	var st LegadoStorageStatus
	_ = json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if !st.Supported || !st.BackupReady || st.CacheBytes != 5 || len(st.Exports) != 1 {
		t.Fatalf("unexpected storage status: %+v", st)
	}

	postResp, err := http.Post(ts.URL+"/api/legado/storage", "application/json", strings.NewReader(`{"action":"clear_cache"}`))
	if err != nil {
		t.Fatal(err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK || seenStorageAction != "clear_cache" {
		t.Fatalf("expected clear_cache OK, status=%d action=%q", postResp.StatusCode, seenStorageAction)
	}

	dlResp, err := http.Get(ts.URL + "/api/legado/exports/download?file=notes.md")
	if err != nil {
		t.Fatal(err)
	}
	dlBody, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || string(dlBody) != "# Notes" {
		t.Fatalf("unexpected export download: status=%d body=%q", dlResp.StatusCode, string(dlBody))
	}

	// Refuse clear_backup when .restore-pending exists.
	pendingPath := filepath.Join(root, "kindle-legado", "backups", ".restore-pending")
	_ = os.WriteFile(pendingPath, []byte("1"), 0o644)
	pendResp, err := http.Post(ts.URL+"/api/legado/storage", "application/json", strings.NewReader(`{"action":"clear_backup"}`))
	if err != nil {
		t.Fatal(err)
	}
	pendResp.Body.Close()
	if pendResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 when .restore-pending exists, got %d", pendResp.StatusCode)
	}
	_ = os.Remove(pendingPath)

	// clear_backup removes backups/latest and backups/before-restore.
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "backups", "before-restore"), 0o755)
	clrResp, err := http.Post(ts.URL+"/api/legado/storage", "application/json", strings.NewReader(`{"action":"clear_backup"}`))
	if err != nil {
		t.Fatal(err)
	}
	var clrPayload struct {
		OK      bool                `json:"ok"`
		Storage LegadoStorageStatus `json:"storage"`
	}
	_ = json.NewDecoder(clrResp.Body).Decode(&clrPayload)
	clrResp.Body.Close()
	if clrResp.StatusCode != http.StatusOK || !clrPayload.OK || clrPayload.Storage.BackupReady || clrPayload.Storage.BackupClearable {
		t.Fatalf("expected clear_backup to remove backups, status=%d payload=%+v", clrResp.StatusCode, clrPayload)
	}
}

func TestSourceReviewRuleAndUrlSubscribe070(t *testing.T) {
	if !hasSourceReviewRule(map[string]any{"paragraphReviewUrl": "https://example.com/p"}) {
		t.Fatalf("expected paragraphReviewUrl detected as review rule")
	}
	if !hasSourceReviewRule(map[string]any{"reviewDetailUrl": "https://example.com/d"}) {
		t.Fatalf("expected reviewDetailUrl detected as review rule")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var gotOp, gotURL string
	var gotSub bool
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		gotOp, _ = p["op"].(string)
		gotURL, _ = p["url"].(string)
		gotSub, _ = p["subscribe"].(bool)
		return []byte(`{"ok":true,"result":{"added":3,"updated":1,"total":4}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/sources", "application/json", strings.NewReader(`{"url":"https://example.com/sub.json","subscribe":true}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || gotOp != "import_sources_url" || gotURL != "https://example.com/sub.json" || !gotSub {
		t.Fatalf("expected import_sources_url subscribe=true, status=%d op=%q url=%q sub=%v", resp.StatusCode, gotOp, gotURL, gotSub)
	}
}

func TestRollbackRouteRemoved(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/rollback", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("expected /api/rollback removed, got 200")
	}

	stResp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	stBody, _ := io.ReadAll(stResp.Body)
	stResp.Body.Close()
	if bytes.Contains(stBody, []byte(`"backups"`)) {
		t.Fatalf("expected /api/status not to expose backups field, got %s", string(stBody))
	}
}

func TestRemoveShelfBooksBatchDeleteLocal(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shelf := `[
		{"id":"b1","name":"本地1","source":"local-book","bookUrl":"local://h1"},
		{"id":"b2","name":"本地2","source":"local-book","bookUrl":"local://h2"},
		{"id":"w1","name":"网文","source":"https://example.com","bookUrl":"https://example.com/1"}
	]`
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelf), 0o644); err != nil {
		t.Fatal(err)
	}
	origRunning, origWorker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = origRunning, origWorker }()
	isLegadoRunningFn = func() bool { return false }

	var seenOps []map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, raw any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(raw)
		seenOps = append(seenOps, p)
		switch p["op"] {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind1"},{"id":"b2","binding":"bind2"},{"id":"w1","binding":"bindw"}]}}`), nil, nil
		case "remove_book":
			return []byte(`{"ok":true,"result":{"deletedLocal":true}}`), nil, nil
		default:
			t.Errorf("unexpected worker op: %+v", p)
			return []byte(`{"ok":false,"error":"unexpected"}`), nil, nil
		}
	}

	// Non-local book must be rejected before calling worker.
	if _, err := removeShelfBooksWithOptions(context.Background(), root, []string{"b1", "w1"}, false, true); !errors.Is(err, ErrShelfBadInput) || len(seenOps) != 0 {
		t.Fatalf("expected ErrShelfBadInput without worker calls, err=%v ops=%+v", err, seenOps)
	}

	n, err := removeShelfBooksWithOptions(context.Background(), root, []string{"b1", "b2"}, false, true)
	if err != nil || n != 2 {
		t.Fatalf("expected 2 deleted locally, n=%d err=%v", n, err)
	}
	var removed []string
	for _, op := range seenOps {
		if op["op"] == "remove_book" && op["delete_local"] == true {
			id, _ := op["id"].(string)
			removed = append(removed, id)
		}
	}
	if strings.Join(removed, ",") != "b1,b2" {
		t.Fatalf("expected sequential remove_book(delete_local=true) for b1,b2, got %+v", seenOps)
	}
}
