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
