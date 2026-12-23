package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
