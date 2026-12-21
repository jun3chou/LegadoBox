package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Older releases used other separators. Keep their original wording.
func TestCurrentReleaseNoteFormat(t *testing.T) {
	notes := boxReleaseNotes()
	if len(notes) == 0 || notes[0].Version != AppVersion {
		t.Fatalf("缺少当前版本 v%s 的更新日志", AppVersion)
	}
	item := regexp.MustCompile(`^- \*\*[^*。]+\*\*。\S.*。$`)
	for _, line := range strings.Split(notes[0].Body, "\n") {
		if !item.MatchString(strings.TrimSpace(line)) {
			t.Errorf("请按「- **小标题**。具体说明。」编写更新日志，当前条目为 %q", line)
		}
	}
}

func TestReleaseNotes(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/"+LegadoRemoteCNBRepo+"/-/releases" {
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, `[
			{"tag_name":"v0.7.0","body":"new","assets":[{"name":"kindle-legado-0.7.0.zip"}]},
			{"tag_name":"legado-v0.6.1","published_at":"2026-12-13T12:00:00Z","body":"previous"},
			{"tag_name":"v0.6.1","body":"duplicate"},
			{"tag_name":"v0.7.1","body":"draft","draft":true},
			{"tag_name":"v0.8.0","body":"test","prerelease":true},
			{"tag_name":"v0.5.0","body":"  "}
		]`)
	}))
	defer server.Close()
	old := legadoRemoteCNBBase
	legadoRemoteCNBBase = server.URL
	defer func() { legadoRemoteCNBBase = old }()

	app := newTestAppNoPin(t.TempDir(), 9527, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()
	handler := app.routes()
	get := func(path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	history := func(app string) []releaseNote {
		t.Helper()
		var result struct {
			Items []releaseNote `json:"items"`
		}
		if err := json.Unmarshal([]byte(get("/api/release-notes?app="+app, 200)), &result); err != nil {
			t.Fatal(err)
		}
		return result.Items
	}
	get("/api/release-notes?app=other", 400)
	if !strings.Contains(get("/", 200), "/assets/release-notes.js?v=") {
		t.Fatal("release notes script must be versioned")
	}
	get("/assets/release-notes.js", 200)
	box := history("box")
	if len(box) != releaseNotesLimit || box[0].Version != AppVersion || requests.Load() != 0 {
		t.Fatalf("expected current version and offline history, got %d entries and %d requests", len(box), requests.Load())
	}
	for i, n := range box {
		if n.Body == "" || strings.Contains(n.Body, "### v") || i > 0 && compareSemver(box[i-1].Version, n.Version) <= 0 {
			t.Fatalf("bad release section %s", n.Version)
		}
	}
	want := func(notes []releaseNote) {
		t.Helper()
		if len(notes) != 2 || notes[0].Version != "0.7.0" || notes[1] != (releaseNote{"0.6.1", "2026-12-13", "previous"}) {
			t.Fatalf("unexpected history %+v", notes)
		}
	}
	want(history("legado"))
	check := get("/api/legado/remote-check", 200)
	if strings.Contains(check, "previous") || !strings.Contains(check, "new") {
		t.Fatalf("update check leaked history or lost latest notes: %s", check)
	}
	want(history("legado"))
	if requests.Load() != 2 {
		t.Fatalf("expected list only once before check and reuse afterwards, got %d", requests.Load())
	}
	if _, err := app.setRequirePin(true, false); err != nil {
		t.Fatal(err)
	}
	get("/api/release-notes?app=box", 401)
}

func TestReleaseNotesLimit(t *testing.T) {
	var docs []cnbReleaseDoc
	for i := 1; i <= 12; i++ {
		docs = append(docs, cnbReleaseDoc{TagName: fmt.Sprintf("v0.%d.0", i), Body: "notes"})
	}
	got := legadoReleaseNotes(docs)
	if len(got) != 10 || got[0].Version != "0.12.0" || got[9].Version != "0.3.0" {
		t.Fatalf("expected latest ten in semantic order: %+v", got)
	}
}
