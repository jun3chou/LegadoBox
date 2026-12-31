package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdater040FontsAndInboxCoversP0(t *testing.T) {
	root := t.TempDir()
	// Existing installation (0.3.0) with user-customized /fonts/LXGWWenKai-Regular.ttf and legacy custom font
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "fonts"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.3.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho old\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "keep.txt"), []byte("keep-me"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "fonts", "OldUserFont.otf"), []byte("old-otf"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "fonts", "LXGW-WenKai-OFL.txt"), []byte("license"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-custom-kai"), 0o644)

	zipBytes := makeInMemoryZip(t, map[string][]byte{
		"kindle-legado/start.sh":              []byte("#!/bin/sh\necho 040\n"),
		"kindle-legado/VERSION":               []byte("0.4.0\n"),
		"fonts/LXGWWenKai-Regular.ttf":        []byte("pkg-kai"),
		"fonts/noto/NotoEmoji.ttf":            []byte("pkg-emoji"),
		"fonts/.DS_Store":                     []byte("junk"),
		"fonts/noto/.DS_Store":                []byte("junk"),
		"__MACOSX/fonts/._LXGWWenKai-Regular": []byte("junk"),
	})
	zipPath := filepath.Join(t.TempDir(), "kindle-legado-0.4.0.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	res, err := ApplyLegadoUpdate(root, zipPath)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate 0.4.0 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.4.0" {
		t.Fatalf("unexpected UpdateResult: %+v", res)
	}

	// Existing /fonts/LXGWWenKai-Regular.ttf must not be overwritten.
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-custom-kai" {
		t.Fatalf("expected existing shared kai font preserved, got %q err=%v", string(b), err)
	}
	// New fonts/noto/NotoEmoji.ttf must be merged to shared /fonts/.
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "noto", "NotoEmoji.ttf")); err != nil || string(b) != "pkg-emoji" {
		t.Fatalf("expected NotoEmoji.ttf installed to /fonts/noto/, got %q err=%v", string(b), err)
	}
	// .DS_Store must not be copied to /fonts/.
	if fileExists(filepath.Join(root, "fonts", ".DS_Store")) || fileExists(filepath.Join(root, "fonts", "noto", ".DS_Store")) {
		t.Fatalf("expected .DS_Store files skipped in /fonts")
	}
	// Legacy kindle-legado/fonts/*.otf migrated to /fonts/, license .txt skipped, and obsolete kindle-legado/fonts/ not created.
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "OldUserFont.otf")); err != nil || string(b) != "old-otf" {
		t.Fatalf("expected legacy custom font migrated to /fonts/, got %q err=%v", string(b), err)
	}
	if fileExists(filepath.Join(root, "fonts", "LXGW-WenKai-OFL.txt")) || dirExists(filepath.Join(root, "kindle-legado", "fonts")) {
		t.Fatalf("expected license file skipped and obsolete kindle-legado/fonts not created")
	}
	// inbox/covers directory must exist.
	if !dirExists(filepath.Join(root, "kindle-legado", "inbox", "covers")) {
		t.Fatalf("expected inbox/covers directory created")
	}

	// Optional integration check against real downloaded 0.4.0 zip if present on this machine.
	if home, err := os.UserHomeDir(); err == nil {
		real040 := filepath.Join(home, "Downloads", "kindle-legado-0.4.0.zip")
		if _, err := os.Stat(real040); err == nil {
			realRoot := t.TempDir()
			realRes, err := ApplyLegadoUpdate(realRoot, real040)
			if err != nil {
				t.Fatalf("ApplyLegadoUpdate real 0.4.0 zip failed: %v", err)
			}
			if realRes.NewVersion != "0.4.0" {
				t.Fatalf("expected 0.4.0 from real zip, got %q", realRes.NewVersion)
			}
			if !fileExists(filepath.Join(realRoot, "fonts", "LXGWWenKai-Regular.ttf")) ||
				!fileExists(filepath.Join(realRoot, "fonts", "noto", "NotoEmoji.ttf")) {
				t.Fatalf("expected real 0.4.0 fonts installed under /fonts")
			}
		}
	}
}

func TestFontManagement040TtcAndProtectionP0(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("required-kai"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Upload & serve .ttc font collection
	upRes := postMultipartFile(t, ts.URL+"/api/fonts", "NotoSerif.ttc", []byte("ttcf-dummy"))
	if upRes["ok"] != true {
		t.Fatalf("expected .ttc upload ok, got %+v", upRes)
	}
	listResp, err := http.Get(ts.URL + "/api/fonts")
	if err != nil {
		t.Fatalf("GET /api/fonts: %v", err)
	}
	var listed struct {
		OK    bool        `json:"ok"`
		Items []FileEntry `json:"items"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listed)
	listResp.Body.Close()

	var foundTTC, foundProtected bool
	for _, it := range listed.Items {
		if it.Name == "NotoSerif.ttc" {
			foundTTC = true
		}
		if it.Name == "LXGWWenKai-Regular.ttf" && it.Protected && it.RoleHint == "正文优先字体" {
			foundProtected = true
		}
	}
	if !foundTTC || !foundProtected {
		t.Fatalf("expected .ttc and protected default font, got %+v", listed.Items)
	}

	ttcResp, err := http.Get(ts.URL + "/api/fonts/file?name=NotoSerif.ttc")
	if err != nil {
		t.Fatalf("GET .ttc file: %v", err)
	}
	ttcResp.Body.Close()
	if ttcResp.StatusCode != http.StatusOK || ttcResp.Header.Get("Content-Type") != "font/collection" {
		t.Fatalf("unexpected .ttc response: status=%d ct=%q", ttcResp.StatusCode, ttcResp.Header.Get("Content-Type"))
	}

	// 2. Deleting LXGWWenKai-Regular.ttf under 0.4.0 without force=1 returns 409 Conflict
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/fonts?name=LXGWWenKai-Regular.ttf", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusConflict || !fileExists(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")) {
		t.Fatalf("expected 409 protecting default font under 0.4.0, got %d", delResp.StatusCode)
	}

	// 3. Force delete succeeds
	forceReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/fonts?name=LXGWWenKai-Regular.ttf&force=1", nil)
	forceResp, err := http.DefaultClient.Do(forceReq)
	if err != nil {
		t.Fatal(err)
	}
	forceResp.Body.Close()
	if forceResp.StatusCode != http.StatusOK || fileExists(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")) {
		t.Fatalf("expected force delete to succeed, got %d", forceResp.StatusCode)
	}
}

func TestSafeShelfDeletion040DefaultPreserveAndWorkerP0(t *testing.T) {
	root := t.TempDir()
	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLockFn }()

	origWorker := runWorkerOpFn
	defer func() { runWorkerOpFn = origWorker }()

	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")
	coversDir := filepath.Join(stateDir, "reader", "cache", "covers")
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(coversDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"保留测试","author":"甲","source":"local-book","bookUrl":"local://h1","coverFile":"c1.jpg","lastOpened":300},
		{"id":"b2","name":"批量保留","author":"乙","source":"local-book","bookUrl":"local://h2","coverFile":"c2.jpg","lastOpened":200},
		{"id":"b3","name":"彻底清理","author":"丙","source":"local-book","bookUrl":"local://h3","coverFile":"c3.jpg","lastOpened":100}
	]`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf-groups.json"), []byte(`{
		"groups":[{"id":"g1","name":"科幻"}],
		"members":{"g1":["b1","b2","b3"]},
		"pins":["b1","b2"]
	}`), 0o644)

	for _, id := range []string{"b1", "b2", "b3"} {
		h := "h" + id[1:]
		_ = os.MkdirAll(filepath.Join(booksDir, h), 0o755)
		_ = os.WriteFile(filepath.Join(booksDir, h, "original.epub"), []byte("epub"), 0o644)
		_ = os.WriteFile(filepath.Join(progDir, id+".json"), []byte(`{"chapter":"local://`+h+`/0"}`), 0o644)
		_ = os.WriteFile(filepath.Join(progDir, id+".json.annotations.json"), []byte(`{"version":1,"items":[{"quote":"划线"}]}`), 0o644)
		_ = os.WriteFile(filepath.Join(coversDir, "c"+id[1:]+".jpg"), []byte("jpg"), 0o644)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Case 1: Worker unavailable -> fallback writes tombstones & prunes groups, preserves progress/annotations/local book/cover
	runWorkerOpFn = func(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
		return nil, nil, &workerOpError{Status: http.StatusNotFound, Code: "missing_worker", Msg: "missing"}
	}
	req1, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/shelf?id=b1", nil)
	r1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting b1, got %d", r1.StatusCode)
	}
	if !fileExists(filepath.Join(progDir, "b1.json")) ||
		!fileExists(filepath.Join(progDir, "b1.json.annotations.json")) ||
		!fileExists(filepath.Join(booksDir, "h1", "original.epub")) ||
		!fileExists(filepath.Join(coversDir, "c1.jpg")) {
		t.Fatalf("expected default delete to preserve progress, annotations, original book, and cover")
	}
	remBytes, err := os.ReadFile(filepath.Join(stateDir, "kindle-shelf-removed.json"))
	if err != nil || !strings.Contains(string(remBytes), `"b1"`) {
		t.Fatalf("expected b1 tombstone in kindle-shelf-removed.json, got %q err=%v", string(remBytes), err)
	}
	grpBytes, _ := os.ReadFile(filepath.Join(stateDir, "kindle-shelf-groups.json"))
	if strings.Contains(string(grpBytes), `"b1"`) {
		t.Fatalf("expected b1 pruned from kindle-shelf-groups.json, got %s", string(grpBytes))
	}

	// Case 2: Worker available -> uses shelf_view + shelf_edit(remove)
	var seenOps []string
	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		b, _ := json.Marshal(req)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		op, _ := m["op"].(string)
		seenOps = append(seenOps, op)
		switch op {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[{"id":"g1","name":"科幻"}],"books":[{"id":"b2","binding":"bind-b2"},{"id":"b3","binding":"bind-b3"}]}}`), nil, nil
		case "shelf_edit":
			edit, _ := m["edit"].(map[string]any)
			if edit["action"] != "remove" {
				t.Fatalf("expected remove action, got %+v", edit)
			}
			// Simulate worker removing b2 from kindle-shelf.json while preserving files
			entries, _ := snapshotRawShelfEntries(root)
			var rem []map[string]any
			for _, e := range entries {
				id, _ := e["id"].(string)
				if id != "b2" {
					rem = append(rem, e)
				}
			}
			_ = writeJSONAtomic(filepath.Join(stateDir, "kindle-shelf.json"), rem)
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		default:
			t.Fatalf("unexpected worker op: %s", op)
			return nil, nil, nil
		}
	}
	batchResp, err := http.Post(ts.URL+"/api/shelf/batch", "application/json", strings.NewReader(`{"action":"delete","ids":["b2"]}`))
	if err != nil {
		t.Fatal(err)
	}
	batchResp.Body.Close()
	if batchResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on worker batch delete, got %d", batchResp.StatusCode)
	}
	if len(seenOps) != 2 || seenOps[0] != "shelf_view" || seenOps[1] != "shelf_edit" {
		t.Fatalf("expected shelf_view -> shelf_edit, got %v", seenOps)
	}
	if !fileExists(filepath.Join(progDir, "b2.json")) || !fileExists(filepath.Join(booksDir, "h2", "original.epub")) {
		t.Fatalf("expected b2 files preserved when purge=false")
	}

	// Case 3: Explicit purge=1 deletes files
	runWorkerOpFn = func(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
		return nil, nil, &workerOpError{Status: http.StatusNotFound, Code: "missing_worker", Msg: "missing"}
	}
	req3, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/shelf?id=b3&purge=1", nil)
	r3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 purging b3, got %d", r3.StatusCode)
	}
	if fileExists(filepath.Join(progDir, "b3.json")) ||
		fileExists(filepath.Join(progDir, "b3.json.annotations.json")) ||
		dirExists(filepath.Join(booksDir, "h3")) ||
		fileExists(filepath.Join(coversDir, "c3.jpg")) {
		t.Fatalf("expected purge=1 to remove b3 progress, annotations, bookDir, and cover")
	}
}

func TestShelf040GroupsPinsUnreadCoverResetCatalogAndSwitchP1(t *testing.T) {
	root := t.TempDir()
	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLockFn }()

	origWorker := runWorkerOpFn
	defer func() { runWorkerOpFn = origWorker }()

	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	updDir := filepath.Join(stateDir, "catalog-updates")
	_ = os.MkdirAll(updDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"loc1","name":"本地书","author":"甲","source":"local-book","bookUrl":"local://h1","lastOpened":500},
		{"id":"on1","name":"在线书","author":"乙","source":"https://src1.example","bookUrl":"https://src1.example/b/1","lastOpened":100}
	]`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf-groups.json"), []byte(`{
		"groups":[{"id":"g1","name":"追更"},{"id":"g2","name":"经典"}],
		"members":{"g1":["on1"]},
		"pins":["on1"]
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(updDir, "on1.json"), []byte(`{"id":"on1","unreadChapters":3}`), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. GET /api/shelf parses groups, pins (on1 sorted before loc1 despite lower lastOpened), and unreadChapters
	resp, err := http.Get(ts.URL + "/api/shelf")
	if err != nil {
		t.Fatal(err)
	}
	var shelfRes struct {
		OK          bool         `json:"ok"`
		Supports040 bool         `json:"supports040"`
		Items       []ShelfBook  `json:"items"`
		Groups      []ShelfGroup `json:"groups"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&shelfRes)
	resp.Body.Close()

	if !shelfRes.OK || !shelfRes.Supports040 || len(shelfRes.Groups) != 2 || shelfRes.Groups[0].Count != 1 {
		t.Fatalf("unexpected 0.4.0 shelf response: %+v", shelfRes)
	}
	if len(shelfRes.Items) != 2 || shelfRes.Items[0].ID != "on1" || !shelfRes.Items[0].Pinned || shelfRes.Items[0].UnreadChapters != 3 {
		t.Fatalf("expected pinned on1 first with unreadChapters=3, got %+v", shelfRes.Items)
	}

	// 2. Stub worker for edit / cover reset / refresh-catalog / switch-sources / batch-switch
	var captured []map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		b, _ := json.Marshal(req)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		captured = append(captured, m)
		switch m["op"] {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[{"id":"g1","name":"追更","bit":0}],"books":[{"id":"loc1","binding":"bind-loc1","pinned":false,"groupMask":0},{"id":"on1","binding":"bind-on1","pinned":true,"groupMask":1,"unread":3}]}}`), nil, nil
		case "shelf_edit":
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		case "set_shelf_cover":
			return []byte(`{"ok":true,"result":{"status":"reset","coverFile":"restored.jpg"}}`), nil, nil
		case "refresh_shelf_catalog":
			return []byte(`{"ok":true,"result":{"status":"updated","unreadChapters":5}}`), nil, nil
		case "switch_sources":
			if off, ok := m["sourceOffset"].(float64); ok && off >= 10 {
				return []byte(`{"ok":true,"result":{"choices":[{"source":"https://src3.example","sourceName":"书源三","bookUrl":"https://src3.example/b/1","lastChapter":"第101章"}],"unfinished":0,"nextSourceOffset":0}}`), nil, nil
			}
			return []byte(`{"ok":true,"result":{"books":[{"source":"https://src2.example","sourceName":"书源二","bookUrl":"https://src2.example/b/1","lastChapter":"第100章"}],"total":12,"successful":1,"unfinished":417,"webViewRequired":2,"nextSourceOffset":10}}`), nil, nil
		case "batch_switch_book":
			switch m["source"] {
			case "https://src-unread.example":
				return []byte(`{"ok":true,"result":{"status":"unread"}}`), nil, nil
			case "https://src-same.example":
				return []byte(`{"ok":true,"result":{"status":"same"}}`), nil, nil
			case "https://src-unmatched.example":
				return []byte(`{"ok":true,"result":{"status":"unmatched"}}`), nil, nil
			default:
				return []byte(`{"ok":true,"result":{"status":"switched","switched":true}}`), nil, nil
			}
		default:
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		}
	}

	// shelf/edit: create group & set_pinned
	rEdit1, _ := http.Post(ts.URL+"/api/shelf/edit", "application/json", strings.NewReader(`{"action":"create","name":"玄幻"}`))
	rEdit1.Body.Close()
	if rEdit1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on create group, got %d", rEdit1.StatusCode)
	}
	rEdit2, _ := http.Post(ts.URL+"/api/shelf/edit", "application/json", strings.NewReader(`{"action":"set_pinned","pinned":true,"ids":["loc1"]}`))
	rEdit2.Body.Close()
	if rEdit2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on set_pinned, got %d", rEdit2.StatusCode)
	}

	// cover/reset
	rReset, _ := http.Post(ts.URL+"/api/shelf/cover/reset", "application/json", strings.NewReader(`{"id":"on1"}`))
	rReset.Body.Close()
	if rReset.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on cover/reset, got %d", rReset.StatusCode)
	}

	// refresh-catalog (allOnline: must only hit on1, skip loc1)
	rCat, _ := http.Post(ts.URL+"/api/shelf/refresh-catalog", "application/json", strings.NewReader(`{"allOnline":true}`))
	var catOut struct {
		OK      bool `json:"ok"`
		Checked int  `json:"checked"`
		Updated int  `json:"updated"`
	}
	_ = json.NewDecoder(rCat.Body).Decode(&catOut)
	rCat.Body.Close()
	if !catOut.OK || catOut.Checked != 1 || catOut.Updated != 1 {
		t.Fatalf("unexpected catalog refresh result: %+v", catOut)
	}

	// switch-sources (real 0.4.0 result.books + stats + pagination, plus fallback choices)
	rSwList, _ := http.Post(ts.URL+"/api/shelf/switch-sources", "application/json", strings.NewReader(`{"id":"on1"}`))
	var swListOut struct {
		OK               bool             `json:"ok"`
		HasMore          bool             `json:"hasMore"`
		NextSourceOffset int              `json:"nextSourceOffset"`
		Items            []map[string]any `json:"items"`
		Stats            SearchBatchStats `json:"stats"`
	}
	_ = json.NewDecoder(rSwList.Body).Decode(&swListOut)
	rSwList.Body.Close()
	if !swListOut.OK || !swListOut.HasMore || swListOut.NextSourceOffset != 10 || len(swListOut.Items) != 1 || swListOut.Items[0]["sourceName"] != "书源二" || swListOut.Stats.Unfinished != 417 || swListOut.Stats.WebViewRequired != 2 {
		t.Fatalf("unexpected switch-sources output: %+v", swListOut)
	}

	rSwPage2, _ := http.Post(ts.URL+"/api/shelf/switch-sources", "application/json", strings.NewReader(`{"id":"on1","sourceOffset":10}`))
	var swPage2Out struct {
		OK      bool             `json:"ok"`
		HasMore bool             `json:"hasMore"`
		Items   []map[string]any `json:"items"`
	}
	_ = json.NewDecoder(rSwPage2.Body).Decode(&swPage2Out)
	rSwPage2.Body.Close()
	if !swPage2Out.OK || swPage2Out.HasMore || len(swPage2Out.Items) != 1 || swPage2Out.Items[0]["sourceName"] != "书源三" {
		t.Fatalf("unexpected switch-sources page 2 output: %+v", swPage2Out)
	}

	// batch-switch (on1 switched, loc1 skipped) and verify progress dir payload + status mappings
	rBSw, _ := http.Post(ts.URL+"/api/shelf/batch-switch", "application/json", strings.NewReader(`{"ids":["on1","loc1"],"source":"https://src2.example"}`))
	var bswOut struct {
		OK       bool `json:"ok"`
		Switched int  `json:"switched"`
		Skipped  int  `json:"skipped"`
		Failed   int  `json:"failed"`
	}
	_ = json.NewDecoder(rBSw.Body).Decode(&bswOut)
	rBSw.Body.Close()
	if !bswOut.OK || bswOut.Switched != 1 || bswOut.Skipped != 1 || bswOut.Failed != 0 {
		t.Fatalf("unexpected batch-switch output: %+v", bswOut)
	}

	wantProgressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	var foundBatchSwitch bool
	for _, op := range captured {
		if op["op"] == "batch_switch_book" {
			foundBatchSwitch = true
			if op["progress"] != wantProgressDir {
				t.Fatalf("expected batch_switch_book progress dir %q, got %#v", wantProgressDir, op["progress"])
			}
		}
	}
	if !foundBatchSwitch {
		t.Fatalf("expected batch_switch_book op to be captured")
	}

	type batchSwitchRes struct {
		OK       bool `json:"ok"`
		Switched int  `json:"switched"`
		Skipped  int  `json:"skipped"`
		Failed   int  `json:"failed"`
		Results  []struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"results"`
	}
	rUnread, _ := http.Post(ts.URL+"/api/shelf/batch-switch", "application/json", strings.NewReader(`{"ids":["on1"],"source":"https://src-unread.example"}`))
	var outUnread batchSwitchRes
	_ = json.NewDecoder(rUnread.Body).Decode(&outUnread)
	rUnread.Body.Close()
	if !outUnread.OK || outUnread.Switched != 1 || len(outUnread.Results) != 1 || outUnread.Results[0].Status != "switched" {
		t.Fatalf("expected unread status to count as switched, got %+v", outUnread)
	}

	rSame, _ := http.Post(ts.URL+"/api/shelf/batch-switch", "application/json", strings.NewReader(`{"ids":["on1"],"source":"https://src-same.example"}`))
	var outSame batchSwitchRes
	_ = json.NewDecoder(rSame.Body).Decode(&outSame)
	rSame.Body.Close()
	if !outSame.OK || outSame.Skipped != 1 || len(outSame.Results) != 1 || outSame.Results[0].Error != "已在目标书源" {
		t.Fatalf("expected same status to skip with reason, got %+v", outSame)
	}

	rUnmatched, _ := http.Post(ts.URL+"/api/shelf/batch-switch", "application/json", strings.NewReader(`{"ids":["on1"],"source":"https://src-unmatched.example"}`))
	var outUnmatched batchSwitchRes
	_ = json.NewDecoder(rUnmatched.Body).Decode(&outUnmatched)
	rUnmatched.Body.Close()
	if !outUnmatched.OK || outUnmatched.Failed != 1 || len(outUnmatched.Results) != 1 || outUnmatched.Results[0].Error != "目标书源未找到匹配书籍" {
		t.Fatalf("expected unmatched status to fail with reason, got %+v", outUnmatched)
	}

	// Verify cover reset op payload explicitly
	var foundReset bool
	for _, op := range captured {
		if op["op"] == "set_shelf_cover" {
			ed, _ := op["edit"].(map[string]any)
			if ed["action"] == "reset" && op["binding"] == "bind-on1" {
				foundReset = true
			}
		}
	}
	if !foundReset {
		t.Fatalf("expected set_shelf_cover reset op with binding bind-on1, got %+v", captured)
	}
}

func TestBookLinkPreviewAndExchange040P1(t *testing.T) {
	root := t.TempDir()
	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLockFn }()

	origWorker := runWorkerOpFn
	defer func() { runWorkerOpFn = origWorker }()

	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		b, _ := json.Marshal(req)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		switch m["op"] {
		case "preview_book_link":
			return []byte(`{"ok":true,"result":{"name":"诡秘之主","author":"爱潜水的乌贼","source":"https://src.example","sourceName":"笔趣阁","bookUrl":"https://src.example/book/1","tocUrl":"https://src.example/toc/1"}}`), nil, nil
		case "shelf_exchange":
			ex, _ := m["exchange"].(map[string]any)
			switch ex["action"] {
			case "preview":
				return []byte(`{"ok":true,"result":{"token":"tok-123","matched":5,"groups":2,"sources":3}}`), nil, nil
			case "apply":
				if ex["token"] != "tok-123" {
					t.Fatalf("expected token tok-123, got %v", ex["token"])
				}
				return []byte(`{"ok":true,"result":{"applied":5}}`), nil, nil
			case "export":
				inbox := m["inbox"].(string)
				_ = os.WriteFile(filepath.Join(inbox, "kindle-legado-backup.zip"), []byte("zipdata"), 0o644)
				_ = os.WriteFile(filepath.Join(inbox, "kindle-books.json"), []byte("[]"), 0o644)
				return []byte(`{"ok":true,"result":{"exported":5}}`), nil, nil
			}
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[]}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. preview-link
	rLink, err := http.Post(ts.URL+"/api/search/preview-link", "application/json", strings.NewReader(`{"text":"https://src.example/book/1"}`))
	if err != nil {
		t.Fatal(err)
	}
	var linkOut struct {
		OK   bool           `json:"ok"`
		Book SearchBookItem `json:"book"`
	}
	_ = json.NewDecoder(rLink.Body).Decode(&linkOut)
	rLink.Body.Close()
	if !linkOut.OK || linkOut.Book.Name != "诡秘之主" || linkOut.Book.SourceName != "笔趣阁" {
		t.Fatalf("unexpected preview-link result: %+v", linkOut)
	}

	// 2. exchange/preview -> apply -> export -> download
	pvRes := postMultipartFile(t, ts.URL+"/api/exchange/preview", "books.json", []byte(`[{"name":"测试"}]`))
	if pvRes["ok"] != true || pvRes["file"] != "books.json" {
		t.Fatalf("unexpected exchange preview: %+v", pvRes)
	}
	rApply, _ := http.Post(ts.URL+"/api/exchange/apply", "application/json", strings.NewReader(`{"file":"books.json","token":"tok-123"}`))
	rApply.Body.Close()
	if rApply.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on exchange apply, got %d", rApply.StatusCode)
	}
	rExp, _ := http.Post(ts.URL+"/api/exchange/export", "application/json", nil)
	var expOut struct {
		OK    bool        `json:"ok"`
		Files []FileEntry `json:"files"`
	}
	_ = json.NewDecoder(rExp.Body).Decode(&expOut)
	rExp.Body.Close()
	if !expOut.OK || len(expOut.Files) != 2 {
		t.Fatalf("unexpected exchange export: %+v", expOut)
	}

	dlResp, _ := http.Get(ts.URL + "/api/exchange/download?file=kindle-legado-backup.zip")
	dlBytes, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || string(dlBytes) != "zipdata" {
		t.Fatalf("unexpected exchange download: status=%d body=%q", dlResp.StatusCode, string(dlBytes))
	}

	badDl, _ := http.Get(ts.URL + "/api/exchange/download?file=../../etc/passwd")
	badDl.Body.Close()
	if badDl.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for disallowed exchange download file, got %d", badDl.StatusCode)
	}
}

func TestModels040P2(t *testing.T) {
	if info := ResolveKindleModel("", "ScribeColorsoft", ""); info.Code != "KSCS" || info.Family != "scribe" || info.Name != "Kindle Scribe Colorsoft" {
		t.Fatalf("unexpected ScribeColorsoft resolution: %+v", info)
	}
	if info := ResolveKindleModel("", "Scribe2025", ""); info.Code != "KS3" || info.Family != "scribe" {
		t.Fatalf("unexpected Scribe2025 resolution: %+v", info)
	}
	if info := ResolveKindleModel("", "Basic2026", ""); info.Code != "KT7" || info.Family != "basic" {
		t.Fatalf("unexpected Basic2026 resolution: %+v", info)
	}
	for _, tc := range []struct {
		serial string
		code   string
		family string
	}{
		{"G004541234567890", "KS3", "scribe"},
		{"G004VX1234567890", "KSCS", "scribe"},
		{"G003V01234567890", "KS2", "scribe"},
		{"G0056S1234567890", "KT7", "basic"},
		{"G005R01234567890", "PW7", "paperwhite"},
	} {
		if info := ResolveKindleModel(tc.serial, "", ""); info.Code != tc.code || info.Family != tc.family {
			t.Fatalf("serial %s: want (%s, %s), got (%s, %s)", tc.serial, tc.code, tc.family, info.Code, info.Family)
		}
	}
}

func TestSourcesLiveWorkerSyncAndNoDelete040(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(inboxDir, "sources.json"), []byte(`[
		{"bookSourceUrl":"https://inbox.example","bookSourceName":"Inbox书源","bookSourceGroup":"常用","bookSourceComment":"注释","reviewUrl":"https://inbox.example/review","enabled":true}
	]`), 0o644)

	origWorker := runWorkerOpFn
	origRunning := isLegadoRunningFn
	defer func() {
		runWorkerOpFn = origWorker
		isLegadoRunningFn = origRunning
	}()

	running := false
	isLegadoRunningFn = func() bool { return running }

	type dbSrc struct {
		Source  string `json:"source"`
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
		URL     string `json:"url"`
	}
	dbSources := []dbSrc{
		{Source: "https://inbox.example", Name: "Inbox书源", Enabled: true, URL: "https://inbox.example"},
		{Source: "https://webdav-sync.example", Name: "WebDAV同步源", Enabled: false, URL: "https://webdav-sync.example"},
		{Source: "https://old.example", Name: "历史旧源", Enabled: true, URL: "https://old.example"},
	}
	setCalls := []string{}
	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		m, _ := req.(map[string]any)
		op, _ := m["op"].(string)
		switch op {
		case "sources":
			b, _ := json.Marshal(map[string]any{
				"ok":     true,
				"result": map[string]any{"sources": dbSources},
			})
			return b, nil, nil
		case "set_source":
			src, _ := m["source"].(string)
			en, _ := m["enabled"].(bool)
			setCalls = append(setCalls, src)
			for i := range dbSources {
				if dbSources[i].Source == src {
					dbSources[i].Enabled = en
				}
			}
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		default:
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		}
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. GET /api/sources pulls live worker sources (3 total, 2 enabled) and enriches with inbox group/review
	getResp, err := http.Get(ts.URL + "/api/sources")
	if err != nil {
		t.Fatalf("GET /api/sources: %v", err)
	}
	var listRes struct {
		OK           bool            `json:"ok"`
		Backing      string          `json:"backing"`
		Total        int             `json:"total"`
		EnabledCount int             `json:"enabledCount"`
		HasInboxFile bool            `json:"hasInboxFile"`
		Items        []SourceSummary `json:"items"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&listRes)
	getResp.Body.Close()
	if !listRes.OK || listRes.Backing != "worker" || listRes.Total != 3 || listRes.EnabledCount != 2 || !listRes.HasInboxFile {
		t.Fatalf("unexpected GET /api/sources result: %+v", listRes)
	}
	var foundInbox bool
	for _, it := range listRes.Items {
		if it.Source == "https://inbox.example" {
			foundInbox = true
			if it.Group != "常用" || !it.HasReview || it.Comment != "注释" {
				t.Fatalf("expected inbox metadata enrichment, got %+v", it)
			}
		}
	}
	if !foundInbox {
		t.Fatalf("missing inbox.example in live worker items: %+v", listRes.Items)
	}

	// Status count follows live worker cache (3, not inbox count 1)
	stResp, _ := http.Get(ts.URL + "/api/status")
	var st StatusResponse
	_ = json.NewDecoder(stResp.Body).Decode(&st)
	stResp.Body.Close()
	if st.SourcesCount != 3 {
		t.Fatalf("expected status SourcesCount=3 from worker cache, got %d", st.SourcesCount)
	}

	// 2. PATCH /api/sources calls worker set_source on non-inbox WebDAV-synced source
	patchReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/sources", strings.NewReader(`{"source":"https://webdav-sync.example","enabled":true}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil {
		t.Fatalf("PATCH /api/sources: %v", err)
	}
	var patchOut map[string]any
	_ = json.NewDecoder(patchResp.Body).Decode(&patchOut)
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK || patchOut["backing"] != "worker" || patchOut["enabled"] != true || !dbSources[1].Enabled {
		t.Fatalf("unexpected PATCH response: status=%d out=%+v db=%+v", patchResp.StatusCode, patchOut, dbSources)
	}

	// 3. Batch disable updates both worker DB and matching inbox/sources.json entry
	batchResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json", strings.NewReader(`{"action":"disable","sources":["https://inbox.example","https://old.example"]}`))
	if err != nil {
		t.Fatalf("POST /api/sources/batch: %v", err)
	}
	var batchOut map[string]any
	_ = json.NewDecoder(batchResp.Body).Decode(&batchOut)
	batchResp.Body.Close()
	if batchResp.StatusCode != http.StatusOK || batchOut["backing"] != "worker" || batchOut["affected"] != float64(2) {
		t.Fatalf("unexpected batch response: status=%d out=%+v", batchResp.StatusCode, batchOut)
	}
	if dbSources[0].Enabled || !dbSources[1].Enabled || dbSources[2].Enabled || len(setCalls) != 3 {
		t.Fatalf("unexpected dbSources/setCalls state: db=%+v calls=%+v", dbSources, setCalls)
	}
	inboxItems := listSourceSummaries(filepath.Join(inboxDir, "sources.json"))
	if len(inboxItems) != 1 || inboxItems[0].Enabled {
		t.Fatalf("expected inbox/sources.json enabled synced to false, got %+v", inboxItems)
	}

	// 4. Delete endpoints are disabled
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/sources?index=0", nil)
	delResp, _ := http.DefaultClient.Do(delReq)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on DELETE /api/sources, got %d", delResp.StatusCode)
	}
	bDelResp, _ := http.Post(ts.URL+"/api/sources/batch", "application/json", strings.NewReader(`{"action":"delete","indices":[0]}`))
	bDelResp.Body.Close()
	if bDelResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on batch delete, got %d", bDelResp.StatusCode)
	}

	// 5. While Legado is running with healthy memory & idle importer: GET/PATCH/batch all succeed via worker
	origMemFn := liveMemAvailableBytesFn
	origBusyFn := liveLegadoImportBusyFn
	origImportFn := runBookSourcesImportFn
	defer func() {
		liveMemAvailableBytesFn = origMemFn
		liveLegadoImportBusyFn = origBusyFn
		runBookSourcesImportFn = origImportFn
	}()
	liveMemAvailableBytesFn = func() (uint64, bool) { return 128 << 20, true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	running = true

	liveGet, err := http.Get(ts.URL + "/api/sources")
	if err != nil {
		t.Fatalf("live GET /api/sources: %v", err)
	}
	var liveOut struct {
		Backing      string `json:"backing"`
		Locked       bool   `json:"locked"`
		GuardCode    string `json:"guardCode"`
		Total        int    `json:"total"`
		EnabledCount int    `json:"enabledCount"`
	}
	_ = json.NewDecoder(liveGet.Body).Decode(&liveOut)
	liveGet.Body.Close()
	if liveGet.StatusCode != http.StatusOK || liveOut.Backing != "worker" || liveOut.Locked || liveOut.GuardCode != "" || liveOut.Total != 3 || liveOut.EnabledCount != 1 {
		t.Fatalf("unexpected live GET /api/sources: status=%d out=%+v", liveGet.StatusCode, liveOut)
	}

	livePatchReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/sources", strings.NewReader(`{"source":"https://old.example","enabled":true}`))
	livePatchReq.Header.Set("Content-Type", "application/json")
	livePatch, err := http.DefaultClient.Do(livePatchReq)
	if err != nil {
		t.Fatalf("live PATCH /api/sources: %v", err)
	}
	var livePatchOut map[string]any
	_ = json.NewDecoder(livePatch.Body).Decode(&livePatchOut)
	livePatch.Body.Close()
	if livePatch.StatusCode != http.StatusOK || livePatchOut["backing"] != "worker" || !dbSources[2].Enabled {
		t.Fatalf("unexpected live PATCH /api/sources: status=%d out=%+v db=%+v", livePatch.StatusCode, livePatchOut, dbSources)
	}

	liveBatch, err := http.Post(ts.URL+"/api/sources/batch", "application/json", strings.NewReader(`{"action":"disable","sources":["https://old.example"]}`))
	if err != nil {
		t.Fatalf("live POST /api/sources/batch: %v", err)
	}
	var liveBatchOut map[string]any
	_ = json.NewDecoder(liveBatch.Body).Decode(&liveBatchOut)
	liveBatch.Body.Close()
	if liveBatch.StatusCode != http.StatusOK || liveBatchOut["backing"] != "worker" || liveBatchOut["affected"] != float64(1) || dbSources[2].Enabled {
		t.Fatalf("unexpected live POST /api/sources/batch: status=%d out=%+v db=%+v", liveBatch.StatusCode, liveBatchOut, dbSources)
	}

	// 6. Low memory guardrail while Legado is running: GET falls back to cache, PATCH/batch return 409 low_memory, import skips worker
	liveMemAvailableBytesFn = func() (uint64, bool) { return 32 << 20, true }
	runBookSourcesImportFn = func(string, string) SourceImportResult {
		t.Fatalf("runBookSourcesImportFn should not be called when low_memory guard triggers")
		return SourceImportResult{}
	}

	guardGet, _ := http.Get(ts.URL + "/api/sources")
	var guardOut struct {
		Backing      string `json:"backing"`
		Locked       bool   `json:"locked"`
		GuardCode    string `json:"guardCode"`
		Total        int    `json:"total"`
		EnabledCount int    `json:"enabledCount"`
	}
	_ = json.NewDecoder(guardGet.Body).Decode(&guardOut)
	guardGet.Body.Close()
	if guardGet.StatusCode != http.StatusOK || guardOut.Backing != "cache" || guardOut.Locked || guardOut.GuardCode != "low_memory" || guardOut.Total != 3 {
		t.Fatalf("unexpected guarded GET /api/sources: status=%d out=%+v", guardGet.StatusCode, guardOut)
	}

	guardPatchReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/sources", strings.NewReader(`{"source":"https://old.example","enabled":true}`))
	guardPatchReq.Header.Set("Content-Type", "application/json")
	guardPatch, _ := http.DefaultClient.Do(guardPatchReq)
	var guardPatchOut map[string]any
	_ = json.NewDecoder(guardPatch.Body).Decode(&guardPatchOut)
	guardPatch.Body.Close()
	if guardPatch.StatusCode != http.StatusConflict || guardPatchOut["code"] != "low_memory" {
		t.Fatalf("expected 409 low_memory on PATCH /api/sources, got status=%d out=%+v", guardPatch.StatusCode, guardPatchOut)
	}

	guardBatch, _ := http.Post(ts.URL+"/api/sources/batch", "application/json", strings.NewReader(`{"action":"enable","sources":["https://old.example"]}`))
	var guardBatchOut map[string]any
	_ = json.NewDecoder(guardBatch.Body).Decode(&guardBatchOut)
	guardBatch.Body.Close()
	if guardBatch.StatusCode != http.StatusConflict || guardBatchOut["code"] != "low_memory" {
		t.Fatalf("expected 409 low_memory on POST /api/sources/batch, got status=%d out=%+v", guardBatch.StatusCode, guardBatchOut)
	}

	impGuard := app.runAutoImportSources()
	if impGuard.AutoImported || !strings.Contains(impGuard.FallbackReason, "可用内存偏低") {
		t.Fatalf("expected runAutoImportSources blocked by low_memory, got %+v", impGuard)
	}
}

func TestShelfGroupsDiskLWWRegistersAndTombstones040(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"第一本书","author":"甲","source":"local-book","bookUrl":"local://h1","lastOpened":200},
		{"id":"b2","name":"第二本书","author":"乙","source":"local-book","bookUrl":"local://h2","lastOpened":100}
	]`), 0o644)

	// Real 0.4.0 LWW register layout: active group, deleted group tombstone (value:null),
	// removed membership (value:false), and unpinned book tombstone (value:false).
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf-groups.json"), []byte(`{
		"groups":{
			"uuid-active-1":{"revision":1,"value":"悬疑"},
			"uuid-deleted-2":{"revision":2,"value":null}
		},
		"members":{
			"uuid-active-1":{
				"b1":{"revision":1,"value":true},
				"b2":{"revision":2,"value":false}
			},
			"uuid-deleted-2":{
				"b1":{"revision":1,"value":true},
				"b2":{"revision":1,"value":true}
			}
		},
		"pins":{
			"b1":{"revision":1,"value":false},
			"b2":{"revision":2,"value":true}
		}
	}`), 0o644)

	books, groups := ReadLegadoShelfWithMeta(root)
	if len(groups) != 1 || groups[0].ID != "uuid-active-1" || groups[0].Name != "悬疑" || groups[0].Count != 1 {
		t.Fatalf("expected only active named group 悬疑 with count 1, got %+v", groups)
	}
	if len(books) != 2 || books[0].ID != "b2" || !books[0].Pinned || books[1].ID != "b1" || books[1].Pinned {
		t.Fatalf("expected b2 pinned and b1 unpinned (value:false), got %+v", books)
	}
	if len(books[1].GroupIDs) != 1 || books[1].GroupIDs[0] != "uuid-active-1" {
		t.Fatalf("expected b1 only in uuid-active-1 (ignoring uuid-deleted-2 tombstone), got %+v", books[1].GroupIDs)
	}
	if len(books[0].GroupIDs) != 0 {
		t.Fatalf("expected b2 in 0 groups after value:false and group deletion, got %+v", books[0].GroupIDs)
	}

	// ReadLegadoShelfLive must clear groups when worker reports groups: [] after last group deleted.
	origWorker := runWorkerOpFn
	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	runWorkerOpFn = func(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
		return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind1","pinned":false,"groupMask":0},{"id":"b2","binding":"bind2","pinned":false,"groupMask":0}]}}`), nil, nil
	}
	defer func() {
		runWorkerOpFn = origWorker
		isLegadoRunningFn = origLockFn
	}()

	liveBooks, liveGroups := ReadLegadoShelfLive(context.Background(), root)
	if len(liveGroups) != 0 {
		t.Fatalf("expected 0 live groups when worker returns empty groups, got %+v", liveGroups)
	}
	if liveBooks[0].Pinned || liveBooks[1].Pinned {
		t.Fatalf("expected both books unpinned in live shelf view, got %+v", liveBooks)
	}
}

func TestWallpaperSettings040(t *testing.T) {
	root := t.TempDir()
	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	_ = os.MkdirAll(wpDir, 0o755)
	_ = os.WriteFile(filepath.Join(wpDir, "first.jpg"), []byte("img1"), 0o644)
	_ = os.WriteFile(filepath.Join(wpDir, "second.png"), []byte("img2"), 0o644)

	origLockFn := isLegadoRunningFn
	// Even while kindle-legado is running, sleep-wallpaper settings MUST remain editable.
	isLegadoRunningFn = func() bool { return true }
	defer func() { isLegadoRunningFn = origLockFn }()

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	patch := func(body string) (int, map[string]any) {
		req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/wallpapers", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("PATCH /api/wallpapers: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// 1. Default GET -> mode=0, rotate=false
	r0, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatal(err)
	}
	var res0 struct {
		OK       bool              `json:"ok"`
		Settings WallpaperSettings `json:"settings"`
	}
	_ = json.NewDecoder(r0.Body).Decode(&res0)
	r0.Body.Close()
	if !res0.OK || res0.Settings.Mode != 0 || res0.Settings.Rotate || res0.Settings.Name != "" {
		t.Fatalf("unexpected default settings: %+v", res0)
	}

	// 2. Select custom wallpaper second.png -> writes "v2 2 0\nsecond.png\n"
	st, out := patch(`{"mode":2,"rotate":false,"name":"second.png"}`)
	if st != http.StatusOK || out["activeName"] != "second.png" {
		t.Fatalf("expected 200 selecting second.png, got status=%d out=%+v", st, out)
	}
	raw, _ := os.ReadFile(wallpaperSettingsPath(root))
	if string(raw) != "v2 2 0\nsecond.png\n" {
		t.Fatalf("unexpected sleep-wallpaper content: %q", string(raw))
	}

	// 3. Toggle rotate -> writes "v2 2 1\nsecond.png\n"
	st, _ = patch(`{"mode":2,"rotate":true}`)
	if st != http.StatusOK {
		t.Fatalf("expected 200 enabling rotate, got %d", st)
	}
	raw, _ = os.ReadFile(wallpaperSettingsPath(root))
	if string(raw) != "v2 2 1\nsecond.png\n" {
		t.Fatalf("unexpected rotate sleep-wallpaper content: %q", string(raw))
	}

	// 4. Switch to system (mode=0) & book cover (mode=1), keeping remembered custom name
	st, out = patch(`{"mode":0}`)
	if st != http.StatusOK || out["activeName"] != "" {
		t.Fatalf("expected 200 for system mode, got status=%d out=%+v", st, out)
	}
	st, out = patch(`{"mode":1}`)
	if st != http.StatusOK || out["activeName"] != "" {
		t.Fatalf("expected 200 for book cover mode, got status=%d out=%+v", st, out)
	}
	raw, _ = os.ReadFile(wallpaperSettingsPath(root))
	if string(raw) != "v2 1 1\nsecond.png\n" {
		t.Fatalf("unexpected cover sleep-wallpaper content: %q", string(raw))
	}

	// 5. Validation errors: bad mode (400), missing file (404)
	if stBad, _ := patch(`{"mode":9}`); stBad != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid mode, got %d", stBad)
	}
	if stMiss, _ := patch(`{"mode":2,"name":"ghost.jpg"}`); stMiss != http.StatusNotFound {
		t.Fatalf("expected 404 for missing file, got %d", stMiss)
	}

	// 6. Deleting active second.png falls back to first.jpg in sleep-wallpaper
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/wallpapers?name=second.png", nil)
	delResp, _ := http.DefaultClient.Do(delReq)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting second.png, got %d", delResp.StatusCode)
	}
	cfgAfter := readWallpaperSettings(root)
	if cfgAfter.Name != "first.jpg" {
		t.Fatalf("expected sleep-wallpaper name fallback to first.jpg, got %+v", cfgAfter)
	}
}

func TestShelfSwitchPrepareAndApply040(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"on1","name":"玄鉴仙族","author":"季越人","source":"https://src1.example","bookUrl":"https://src1.example/b/1","lastOpened":100}
	]`), 0o644)

	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLockFn }()

	origWorker := runWorkerOpFn
	defer func() { runWorkerOpFn = origWorker }()

	var captured []map[string]any
	runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
		b, _ := json.Marshal(req)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		captured = append(captured, m)
		switch m["op"] {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"on1","binding":"bind-on1","pinned":false,"groupMask":0}]}}`), nil, nil
		case "prepare_switch":
			if m["url"] == "https://src2.example/b/auto" {
				return []byte(`{"ok":true,"result":{"target":{"source":"https://src2.example","bookUrl":"https://src2.example/b/auto","tocUrl":"https://src2.example/b/auto/toc"},"chapters":[{"title":"第 1 章","url":"c1"},{"name":"第 2 章","href":"c2"}],"suggested":1}}`), nil, nil
			}
			if m["url"] == "https://src3.example/b/empty" {
				return []byte(`{"ok":true,"result":{"target":{"source":"https://src3.example","bookUrl":"https://src3.example/b/empty"},"chapters":[],"suggested":null}}`), nil, nil
			}
			return []byte(`{"ok":true,"result":{"target":{"source":"https://src3.example","bookUrl":"https://src3.example/b/manual","tocUrl":"https://src3.example/b/manual/toc"},"chapters":[{"title":"第一章 楔子","url":"m1"},{"title":"第二章 入门","url":"m2"}],"suggested":null}}`), nil, nil
		case "read_switch":
			return []byte(`{"ok":true,"result":{"status":"switched"}}`), nil, nil
		default:
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		}
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	wantProgressDir := filepath.Join(root, "kindle-legado", "data", "progress")

	// 1. auto-suggested chapter triggers read_switch(manual=false) directly
	rAuto, err := http.Post(ts.URL+"/api/shelf/switch-prepare", "application/json", strings.NewReader(`{"id":"on1","source":"https://src2.example","bookUrl":"https://src2.example/b/auto"}`))
	if err != nil {
		t.Fatal(err)
	}
	var autoOut struct {
		OK           bool   `json:"ok"`
		Switched     bool   `json:"switched"`
		ChapterIndex int    `json:"chapterIndex"`
		ChapterTitle string `json:"chapterTitle"`
	}
	_ = json.NewDecoder(rAuto.Body).Decode(&autoOut)
	rAuto.Body.Close()
	if !autoOut.OK || !autoOut.Switched || autoOut.ChapterIndex != 1 || autoOut.ChapterTitle != "第 2 章" {
		t.Fatalf("unexpected auto switch-prepare output: %+v", autoOut)
	}

	// 2. unaligned chapter returns needsChapter=true and full chapters, then switch-apply triggers read_switch(manual=true)
	rNeed, err := http.Post(ts.URL+"/api/shelf/switch-prepare", "application/json", strings.NewReader(`{"id":"on1","source":"https://src3.example","bookUrl":"https://src3.example/b/manual"}`))
	if err != nil {
		t.Fatal(err)
	}
	var needOut struct {
		OK           bool                `json:"ok"`
		Switched     bool                `json:"switched"`
		NeedsChapter bool                `json:"needsChapter"`
		Suggested    int                 `json:"suggested"`
		Target       switchTarget        `json:"target"`
		Chapters     []switchChapterItem `json:"chapters"`
	}
	_ = json.NewDecoder(rNeed.Body).Decode(&needOut)
	rNeed.Body.Close()
	if !needOut.OK || needOut.Switched || !needOut.NeedsChapter || needOut.Suggested != -1 || len(needOut.Chapters) != 2 || needOut.Target.TocURL != "https://src3.example/b/manual/toc" {
		t.Fatalf("unexpected manual switch-prepare output: %+v", needOut)
	}

	rApply, err := http.Post(ts.URL+"/api/shelf/switch-apply", "application/json", strings.NewReader(`{"id":"on1","target":{"source":"https://src3.example","bookUrl":"https://src3.example/b/manual","tocUrl":"https://src3.example/b/manual/toc"},"chapter":"m2","chapterTitle":"第二章 入门","manual":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var applyOut struct {
		OK           bool   `json:"ok"`
		Switched     bool   `json:"switched"`
		ChapterTitle string `json:"chapterTitle"`
	}
	_ = json.NewDecoder(rApply.Body).Decode(&applyOut)
	rApply.Body.Close()
	if !applyOut.OK || !applyOut.Switched || applyOut.ChapterTitle != "第二章 入门" {
		t.Fatalf("unexpected switch-apply output: %+v", applyOut)
	}

	var readSwitches []map[string]any
	for _, op := range captured {
		if op["op"] == "prepare_switch" && op["progress"] != wantProgressDir {
			t.Fatalf("expected prepare_switch progress dir %q, got %#v", wantProgressDir, op["progress"])
		}
		if op["op"] == "read_switch" {
			if op["progress"] != wantProgressDir {
				t.Fatalf("expected read_switch progress dir %q, got %#v", wantProgressDir, op["progress"])
			}
			readSwitches = append(readSwitches, op)
		}
	}
	if len(readSwitches) != 2 {
		t.Fatalf("expected 2 read_switch ops, got %d (%+v)", len(readSwitches), captured)
	}
	if readSwitches[0]["manual"] != false || readSwitches[0]["chapter"] != "c2" {
		t.Fatalf("unexpected first read_switch payload: %+v", readSwitches[0])
	}
	if readSwitches[1]["manual"] != true || readSwitches[1]["chapter"] != "m2" {
		t.Fatalf("unexpected second read_switch payload: %+v", readSwitches[1])
	}

	// 3. empty chapter list from prepare_switch returns localized error
	rEmpty, err := http.Post(ts.URL+"/api/shelf/switch-prepare", "application/json", strings.NewReader(`{"id":"on1","source":"https://src3.example","bookUrl":"https://src3.example/b/empty"}`))
	if err != nil {
		t.Fatal(err)
	}
	rEmpty.Body.Close()
	if rEmpty.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502 on empty chapters, got %d", rEmpty.StatusCode)
	}

	// 4. humanizeWorkerError translations
	if got := humanizeWorkerError("book title or author did not match").Msg; got != "目标书源的书名或作者与当前书籍不一致" {
		t.Fatalf("unexpected mismatch error translation: %q", got)
	}
	if got := humanizeWorkerError("bad request: empty chapter list page").Msg; got != "目标书源目录为空（书源可能已失效或被反爬）" {
		t.Fatalf("unexpected empty toc error translation: %q", got)
	}
}
