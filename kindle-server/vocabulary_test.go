package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVocabularyNativeFilesAndExports(t *testing.T) {
	root := t.TempDir()
	app := &App{root: root}
	get := func(format string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		app.handleVocabulary(w, httptest.NewRequest(http.MethodGet, "/api/vocabulary?format="+format, nil))
		return w
	}
	write := func(name, data string) {
		path := filepath.Join(root, "kindle-legado", "data", name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if got := get(""); got.Code != 200 || !strings.Contains(got.Body.String(), `"items":[]`) {
		t.Fatalf("no vocabulary: %s", got.Body)
	}
	write("vocabulary/legacy.jsonl", "{\"term\":\"old\"}\n")
	if !strings.Contains(get("").Body.String(), `"term":"old"`) {
		t.Fatal("missing legacy vocabulary")
	}
	const dir = "source-state/vocabulary/"
	write(dir+"bad.json", "{")
	if got := get(""); got.Code != 500 {
		t.Fatalf("broken data looked successful: %s", got.Body)
	}
	write(dir+"736561.json", `{"term":"sea","meaning":"大海","hits":2}`+"\n")
	write(dir+"736b79.done", `{"term":"sky","meaning":"天空","book":"远行","example":"Blue sky.","hits":3}`+"\n")
	write(dir+"._736b79.done", `{"term":"junk"}`)
	write(dir+"736561.new", `{"term":"temp"}`)
	var result struct {
		Items []VocabularyItem `json:"items"`
		Total int              `json:"total"`
	}
	got := get("")
	if err := json.Unmarshal(got.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Items) != 2 || result.Items[0] != (VocabularyItem{
		Term: "sky", Meaning: "天空", Book: "远行", Example: "Blue sky.", Hits: 3, Mastered: true,
	}) || result.Items[1].Term != "sea" || result.Items[1].Mastered {
		t.Fatalf("wrong native vocabulary: %+v", result)
	}
	for _, format := range []string{"csv", "txt", "md"} {
		got := get(format)
		body := got.Body.String()
		if got.Code != 200 || !strings.Contains(body, "已掌握") || !strings.Contains(body, "待复习") ||
			(format == "csv" && !strings.Contains(body, "sky,天空,远行,Blue sky.,3,已掌握")) {
			t.Errorf("%s export: %s", format, body)
		}
	}
}
