package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
		Revision: vocabRevision([]byte(`{"term":"sky","meaning":"天空","book":"远行","example":"Blue sky.","hits":3}` + "\n")),
		Term:     "sky", Meaning: "天空", Book: "远行", Example: "Blue sky.", Hits: 3, Mastered: true,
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

func TestVocabularyEditNative(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "kindle-legado", "data", "source-state", "vocabulary")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "kindle-legado", "VERSION"), "0.7.1\n")
	src := filepath.Join(dir, "e6b5b7.json")
	dst := filepath.Join(dir, "e6b5b7.done")
	const raw = `{"term":"海","meaning":"sea","hits":1,"extra":"keep"}` + "\n"
	write(src, raw)
	app := newTestAppNoPin(root, 9527, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()
	entries, err := readVocabularyItems(root)
	if err != nil || len(entries) != 1 || entries[0].Revision == "" {
		t.Fatalf("missing native revision: %v %v", entries, err)
	}
	edit := func(action string, mastered bool, code int) {
		t.Helper()
		data, _ := json.Marshal(vocabularyEdit{Term: "海", Mastered: mastered, Revision: entries[0].Revision, Action: action})
		r := httptest.NewRequest(http.MethodPost, "/api/vocabulary", bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.handleVocabulary(w, r)
		if w.Code != code {
			t.Fatalf("%s got %d: %s", action, w.Code, w.Body)
		}
	}
	check := func(name, content string) {
		t.Helper()
		if b, err := os.ReadFile(name); err != nil || string(b) != content {
			t.Fatalf("unexpected file: %s %s %v", name, b, err)
		}
	}
	edit("master", false, 200)
	check(dst, raw)
	edit("remove", false, 409)
	edit("review", true, 200)
	check(src, raw)
	write(dst, "existing")
	edit("master", false, 409)
	edit("remove", false, 409)
	check(dst, "existing")
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	write(src, raw+" ")
	edit("remove", false, 409)
	edit("master", false, 409)
	check(src, raw+" ")
	write(src, raw)
	edit("remove", false, 200)
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("word not removed")
	}
	other := filepath.Join(root, "external")
	write(other, raw)
	if err := os.Symlink(other, src); err != nil {
		t.Fatal(err)
	}
	edit("remove", false, 409)
	check(other, raw)
}
