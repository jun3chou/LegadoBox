package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeBodyAndRepair(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "kindle-legado/data")
	put := func(p, s string) {
		p = filepath.Join(base, p)
		if os.MkdirAll(filepath.Dir(p), 0755) != nil || os.WriteFile(p, []byte(s), 0600) != nil {
			t.Fatal(p)
		}
	}
	put("source-state/kindle-shelf.json", "[{\"id\":\"txt\",\"source\":\"local-book\",\"bookUrl\":\"local://abc\",\"tocUrl\":\"local://abc\",\"name\":\"中文\"}]")
	put("books/abc/body.txt", "甲\n乙😃正文")
	put("books/abc/index.json", "[{\"name\":\"甲\",\"start\":0,\"end\":4},{\"name\":\"乙\",\"start\":4,\"end\":17}]")
	ch := readLocalReaderChapters(filepath.Join(base, "books/abc"))
	if len(ch) != 2 || ch[1].Title != "乙" || nativeDocument("hello") != "a430d84680aabd0b" {
		t.Fatal(ch)
	}
	if _, e := SetShelfBooksFinished(root, []string{"txt"}, true); e != nil {
		t.Fatal(e)
	}
	obj, _ := readPositionObject(filepath.Join(base, "progress/txt.json"))
	if obj["finishedChapter"] != "local://abc/1" {
		t.Fatal(obj)
	}
	if v, ok := androidOffset("甲\n乙😃正文", "甲", "", 11, AndroidProgressConfig{}); !ok || v != 3 {
		t.Fatal(v)
	}
	if _, e := nativeOffset("😃😃", 1, "😃"); e == nil {
		t.Fatal("ambiguous")
	}
	raw := "{\"version\":1,\"items\":[{\"chapter\":\"local://abc/1\",\"start\":0,\"end\":0,\"quote\":\"\",\"document\":\"0000000000000000\",\"before\":\"\",\"after\":\"乙\",\"note\":\"\"}]}"
	put("progress/txt.json.annotations.json", raw)
	h := newTestAppNoPin(root, 9527, "daemon", "test", 0).routes()
	post := func(s string, code int) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/reader/repair", strings.NewReader(s)))
		if w.Code != code {
			t.Fatal(w.Code, w.Body)
		}
		return w.Body.String()
	}
	var doc struct{ Rows []struct{ Revision string } }
	if json.Unmarshal([]byte(post("{}", 200)), &doc) != nil || len(doc.Rows) != 1 || doc.Rows[0].Revision == "" {
		t.Fatal(post("{}", 200))
	}
	post("{\"id\":\"txt\",\"revision\":\"bad\"}", 409)
	post(fmt.Sprintf("{\"id\":\"txt\",\"revision\":%q}", doc.Rows[0].Revision), 200)
	b, _ := os.ReadFile(filepath.Join(root, "legado-box/annotation-backups", doc.Rows[0].Revision[:64]+".json"))
	if string(b) != raw || !strings.Contains(post("{}", 200), "[]") {
		t.Fatal(string(b))
	}
}
func TestNativeSwitch(t *testing.T) {
	e := rawShelfEntry{ID: "135f12e49a43e51099cf41184b5fb643", Source: "new", BookURL: "newbook"}
	if !strings.HasPrefix(e.progressID(), e.ID+".") {
		t.Fatal(e.progressID())
	}
	e.ID = strings.Split(e.progressID(), ".")[1]
	if e.progressID() != e.ID {
		t.Fatal("return to initial binding")
	}
}

func TestNativeStatReplay(t *testing.T) {
	makeDoc := func(first int) []byte {
		v := legadoWebDavReadingDevice{Days: map[string]int64{}, Years: map[string]int64{}, Books: map[string]legadoWebDavReadingBook{}, Total: 930}
		for i := first; i < first+930; i++ {
			d := time.Date(2020, 1, 1+i, 0, 0, 0, 0, time.UTC).Format("20060102")
			v.Days[d] = 1
			v.Years[d[:4]]++
		}
		v.Books["id"] = legadoWebDavReadingBook{Title: "书", Days: v.Days, Seconds: v.Total}
		out, _ := json.Marshal(map[string]legadoWebDavReadingDevice{"d": v})
		return out
	}
	x, y := makeDoc(0), makeDoc(1)
	merged, err := mergeLANStats(x, y)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{x, y, x} {
		merged, err = mergeLANStats(merged, raw)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]legadoWebDavReadingDevice
		if json.Unmarshal(merged, &m) != nil || m["d"].Total != 931 || len(m["d"].Days) != 930 || len(m["d"].Books["id"].Days) != 930 {
			t.Fatal("window replay", m["d"].Total)
		}
	}
	a, b := map[string]any{}, map[string]any{}
	for i := 0; i < 9; i++ {
		if i < 5 {
			a[fmt.Sprint(i)] = i
		} else {
			b[fmt.Sprint(i)] = i
		}
	}
	if _, err := mergeLANValue("positions", a, b, 3, false); err == nil {
		t.Fatal("9 positions accepted")
	}
}

func TestNativeManualPass(t *testing.T) {
	root := t.TempDir()
	p := legadoWebDavConfigPath(root)
	os.MkdirAll(filepath.Dir(p), 0755)
	os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1"), 0600)
	os.WriteFile(p, []byte("{\"url\":\"https://dav.example.com\",\"androidProgress\":{\"paragraphIndent\":\"　\",\"chineseConversion\":\"off\"}}"), 0600)
	if v := ReadLegadoWebDavFullConfig(root, 9527); v.Warning != "" || !v.AutoSync || !ReadRawExternalWebDav(root, 9527).AutoSync {
		t.Fatal(v)
	}
	if validIndent(strings.Repeat("　", 17)) || !validIndent(strings.Repeat("　", 16)) {
		t.Fatal("indent")
	}
	old, run := runWorkerOpFn, isLegadoRunningFn
	defer func() { runWorkerOpFn, isLegadoRunningFn = old, run }()
	isLegadoRunningFn = func() bool { return false }
	calls := 0
	runWorkerOpFn = func(_ context.Context, _ string, raw any, _ time.Duration) ([]byte, []byte, error) {
		op := decodeTestWorkerPayload(raw)
		if op["op"] == "sync_webdav" {
			calls++
			if op["shelf_data"] != true || op["checkpoint"] != false {
				t.Fatal(op)
			}
		}
		return []byte("{\"ok\":true,\"result\":{\"status\":\"no_content\"}}"), nil, nil
	}
	h := newTestAppNoPin(root, 9527, "daemon", "test", 0).routes()
	for mask := 0; mask < 8; mask++ {
		cfg := WebDavSyncContentConfig{Library: mask&1 != 0, ShelfData: mask&2 != 0, Annotations: mask&4 != 0}
		if err := saveLegadoWebDavSyncContent(root, cfg); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/webdav/sync", strings.NewReader("{}")))
		if w.Code != 200 || ReadLegadoWebDavSyncContent(root) != cfg {
			t.Fatal(w.Body)
		}
	}
	if calls != 8 {
		t.Fatal(calls)
	}
}

func TestNativeMaintenance(t *testing.T) {
	root := t.TempDir()
	kl := filepath.Join(root, "kindle-legado")
	put := func(name, s string) {
		p := filepath.Join(kl, name)
		if os.MkdirAll(filepath.Dir(p), 0755) != nil || os.WriteFile(p, []byte(s), 0600) != nil {
			t.Fatal(name)
		}
	}
	put("VERSION", "0.7.1")
	put("backups/previous/kindle-legado-v1.sha256", strings.Repeat("a", 64))
	put("backups/previous/data/source-state/file", "x")
	put("backups/before-00000000-0000-4000-8000-000000000000/source-state/file", "123")
	put("backups/before-private/source-state/file", "private")
	put("backups/.snapshot-aBc123/data/file", "abc")
	put("backups/.snapshot-private/file", "unrelated")
	put("data/source-state/reader/cache/covers/c", "not metadata")
	put("data/source-state/reader/data/local/book_sources/a", "hello")
	s := ReadLegadoStorageStatus(root)
	if !s.BackupReady || s.BackupSource != "previous" || s.BackupBytes != 71 || s.MetadataBytes != 5 || s.CacheBytes != 0 {
		t.Fatal(s)
	}
	h := newTestAppNoPin(root, 9527, "daemon", "test", 0).routes()
	clear := func(group string, code int) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/legado/storage", strings.NewReader(fmt.Sprintf("{\"action\":\"clear_backup\",\"group\":%q}", group))))
		if w.Code != code {
			t.Fatal(w.Code, w.Body)
		}
	}
	release, err := lockReaderCommit(root)
	if err != nil {
		t.Fatal(err)
	}
	clear("snapshots", 409)
	release()
	clear("temporary", 200)
	clear("copies", 200)
	if !ReadLegadoStorageStatus(root).BackupReady {
		t.Fatal("lost fallback")
	}
	clear("snapshots", 200)
	if !fileExists(filepath.Join(kl, "backups/.snapshot-private/file")) || !fileExists(filepath.Join(kl, "backups/before-private/source-state/file")) {
		t.Fatal("unmanaged files lost")
	}
	put("start.sh", "#!/bin/sh\nexit 0\n")
	for _, name := range []string{"ready", "previous"} {
		put(".app-update/"+name+"/start.sh", "upgrade")
		if syncLegadoAutoStartHook(root, true) == nil || isLegadoAutoStartHookActive(root) {
			t.Fatal(name)
		}
		if _, err := ApplyLegadoUpdate(root, "none"); err == nil || !strings.Contains(err.Error(), "原生升级") {
			t.Fatal(err)
		}
		os.RemoveAll(filepath.Join(kl, ".app-update", name))
	}
	if err := syncLegadoAutoStartHook(root, true); err != nil || !isLegadoAutoStartHookActive(root) {
		t.Fatal(err)
	}
}
func TestNativePositionPreview(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "kindle-legado")
	os.MkdirAll(filepath.Join(p, "data/progress"), 0755)
	id := strings.Repeat("a", 32)
	token := strings.Repeat("b", 64)
	os.WriteFile(filepath.Join(p, "data/progress", id+".json.resume"), []byte("private"), 0600)
	old, run := runWorkerOpFn, isLegadoRunningFn
	defer func() { runWorkerOpFn, isLegadoRunningFn = old, run }()
	isLegadoRunningFn = func() bool { return false }
	var ops []string
	runWorkerOpFn = func(_ context.Context, _ string, raw any, _ time.Duration) ([]byte, []byte, error) {
		op := decodeTestWorkerPayload(raw)
		name := op["op"].(string)
		ops = append(ops, name)
		res := map[string]any{"status": "changed"}
		switch name {
		case "shelf_details":
			res["resume"] = map[string]any{"token": token, "text": "上次同步"}
		case "restore_reading_position":
			if op["token"] == token {
				res["status"] = "restored"
			}
		case "choose_sync_position":
			if op["revision"] == token {
				res["status"] = "selected"
			}
		}
		b, _ := json.Marshal(map[string]any{"ok": true, "result": res})
		return b, nil, nil
	}
	h := newTestAppNoPin(root, 9527, "daemon", "test", 0).routes()
	post := func(action, tok string, code int) string {
		w := httptest.NewRecorder()
		b, _ := json.Marshal(map[string]string{"action": action, "id": id, "binding": id, "token": tok})
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/reader/positions", strings.NewReader(string(b))))
		if w.Code != code {
			t.Fatal(w.Code, w.Body)
		}
		return w.Body.String()
	}
	os.WriteFile(filepath.Join(p, "VERSION"), []byte("0.7.1"), 0600)
	post("preview", "", 200)
	post("restore", token, 422)
	if len(ops) != 1 {
		t.Fatal(ops)
	}
	post("choose", token, 200)
	post("choose", id+id, 409)
	os.WriteFile(filepath.Join(p, "VERSION"), []byte("0.7.2"), 0600)
	if !strings.Contains(post("preview", "", 200), token) {
		t.Fatal(ops)
	}
	post("restore", token, 200)
}

func TestNativeMaintenanceDoesNotRecreateData(t *testing.T) {
	root := t.TempDir()
	unlock, err := lockNativeFiles(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if release, err := lockReaderCommit(root); err == nil {
		release()
		t.Fatal("missing maintenance fence")
	}
	if dirExists(filepath.Join(root, "kindle-legado", "data")) {
		t.Fatal("recreated data during restore")
	}
}

func TestNativeMarkLimits(t *testing.T) {
	m := map[string]any{"chapter": "local://book/0", "quote": "春天", "note": "", "before": strings.Repeat("春", 16), "after": "😃", "uniqueQuote": true, "start": 0, "end": 0, "document": "0000000000000000"}
	items := make([]map[string]any, 2049)
	for i := range items {
		items[i] = m
	}
	if _, err := encodeNativeMarks(map[string]any{}, items[:2048], "local://book"); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeNativeMarks(map[string]any{}, items, "local://book"); err == nil {
		t.Fatal("2049 marks accepted")
	}
	m["before"] = strings.Repeat("春", 17)
	if validateNativeMark(m, "local://book") == nil {
		t.Fatal("51 bytes accepted")
	}
	if nativePrefix("汉😃", 6) != "汉" || nativeSuffix("汉😃", 6) != "😃" {
		t.Fatal("split emoji")
	}
}

func TestShelfErrorMessages(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{fmt.Errorf("%w: 书籍名称过长", ErrShelfBadInput).Error(), "书籍名称过长"},
		{ErrShelfBadInput.Error(), "请检查输入内容"},
		{ErrShelfConflict.Error(), "书架数据已变化，请刷新后重试"},
		{ErrShelfNotFound.Error(), "未找到对应的书架书籍"},
		{"shelf conflict: 请先退出阅读", "请先退出阅读"},
		{"shelf not found: 书籍不存在", "书籍不存在"},
		{"导入失败: shelf bad input", "导入失败: shelf bad input"},
		{"WebDAV: HTTP 403", "WebDAV: HTTP 403"},
	} {
		w := httptest.NewRecorder()
		writeJSONError(w, 400, tc.raw)
		var data struct {
			Error string
			OK    bool
		}
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 400 || data.OK || data.Error != tc.want {
			t.Errorf("input %q: %d %s", tc.raw, w.Code, w.Body.String())
		}
	}
}
