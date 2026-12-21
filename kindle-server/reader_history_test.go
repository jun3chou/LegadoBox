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
	"sync/atomic"
	"testing"
	"time"
)

func TestReaderHistoryUnion(t *testing.T) {
	raw := []byte(`{"p":{"days":{"20250102":9},"total":9,"books":{"a":{"seconds":9,"days":{"20250102":9}}}}}`)
	phone := legadoWebDavReadingDevice{Books: map[string]legadoWebDavReadingBook{
		"a": {Days: map[string]int64{"20250102": 2}},
		"b": {Days: map[string]int64{"20250102": 31}},
	}}
	for n := 0; n < 3; n++ {
		out, changed, err := mergePhoneReadingStatsJSON(raw, "p", phone)
		if err != nil || changed != (n == 0) {
			t.Fatal(n, changed, err)
		}
		if changed {
			raw = out
		}
		var devices map[string]legadoWebDavReadingDevice
		if json.Unmarshal(raw, &devices) != nil || devices["p"].Total != 40 || devices["p"].Years["2025"] != 40 || devices["p"].Days["20250102"] != 40 {
			t.Fatal(string(raw))
		}
	}
	for _, bad := range []string{`{"p":null}`, `{"p":"bad"}`, `null`} {
		if _, _, err := mergePhoneReadingStatsJSON([]byte(bad), "p", phone); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestReaderHistoryConditionalWrite(t *testing.T) {
	const raw = "abcdefghijklmnopqrstuv"
	if readerMatchTag(raw, false) || !readerMatchTag(raw, true) || !readerMatchTag(`"v1"`, false) {
		t.Fatal("version scope")
	}
	for _, bad := range []string{"", "*", "W/" + raw[2:], `W/"v1"`, "bad", `"a","b"`} {
		if readerMatchTag(bad, true) {
			t.Fatal("unsafe tag", bad)
		}
	}
	var reads, puts, cleanups atomic.Int32
	path := "/" + phoneStatsPath
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			n := reads.Add(1)
			if n == 1 {
				w.WriteHeader(404)
				return
			}
			if n == 2 {
				w.Header().Set("ETag", raw)
				io.WriteString(w, `{"native":{"total":1}}`)
				return
			}
			w.Header().Set("ETag", strings.ToUpper(raw))
			io.WriteString(w, `{"native":{"total":9}}`)
		case "MKCOL":
			w.WriteHeader(405)
		case "MOVE":
			if !strings.HasSuffix(r.URL.Path, ".tmp") || r.Header.Get("Overwrite") != "F" || r.Header.Get("Destination") != "http://"+r.Host+path {
				t.Error("unsafe MOVE")
			}
			w.WriteHeader(409)
		case "DELETE":
			if !strings.HasSuffix(r.URL.Path, ".tmp") {
				t.Error("deleted target")
			}
			cleanups.Add(1)
			w.WriteHeader(204)
		case "PUT":
			if r.URL.Path != path {
				if !strings.HasSuffix(r.URL.Path, ".tmp") || r.Header.Get("If-None-Match") != "*" {
					t.Error("temporary path")
				}
				w.WriteHeader(201)
				return
			}
			if puts.Add(1) == 1 {
				if r.Header.Get("If-Match") != raw {
					t.Error("bare version")
				}
				w.WriteHeader(412)
				return
			}
			var doc map[string]legadoWebDavReadingDevice
			if r.Header.Get("If-Match") != strings.ToUpper(raw) || json.NewDecoder(r.Body).Decode(&doc) != nil || doc["native"].Total != 9 || doc["phone"].Total != 40 {
				t.Error("lost concurrent edit")
			}
			w.WriteHeader(204)
		default:
			t.Error(r.Method)
			w.WriteHeader(405)
		}
	}))
	defer s.Close()
	d := statsDAV{s.Client(), &SavedWebDavSnapshot{URL: s.URL}, true}
	if err := d.update(context.Background(), map[string]legadoWebDavReadingDevice{"phone": {Total: 40}}); err != nil {
		t.Fatal(err)
	}
	if reads.Load() != 3 || puts.Load() != 2 || cleanups.Load() != 1 {
		t.Fatal("retry sequence")
	}
}

func TestReaderHistoryManualTriggers(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "legado-box")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "reader-peer-ledger.json"), []byte(`{"client":{"a":{"20250102":40,"20241231":20}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var reads, writes, workers atomic.Int32
	var running, fail atomic.Bool
	var doc atomic.Value
	doc.Store(`{"native":{"total":9}}`)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+phoneStatsPath {
			t.Error(r.URL.Path)
			w.WriteHeader(400)
			return
		}
		switch r.Method {
		case "GET":
			reads.Add(1)
			if fail.Load() {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			io.WriteString(w, doc.Load().(string))
		case "PUT":
			writes.Add(1)
			b, _ := io.ReadAll(r.Body)
			var m map[string]legadoWebDavReadingDevice
			if r.Header.Get("If-Match") != `"v1"` || json.Unmarshal(b, &m) != nil || m[phoneReadingStatsDeviceID("client")].Total != 60 || m["native"].Total != 9 {
				t.Error("wrong upload")
			}
			doc.Store(string(b))
			w.WriteHeader(204)
		default:
			t.Error(r.Method)
			w.WriteHeader(405)
		}
	}))
	defer s.Close()
	prev, worker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn = prev; runWorkerOpFn = worker }()
	isLegadoRunningFn = running.Load
	runWorkerOpFn = func(_ context.Context, _ string, payload any, _ time.Duration) ([]byte, []byte, error) {
		if decodeTestWorkerPayload(payload)["op"] == "sync_webdav" {
			workers.Add(1)
		}
		return []byte(`{"ok":true,"result":{"ok":true}}`), nil, nil
	}
	app := newTestAppNoPin(root, 9527, "manual", "test", 0)
	defer app.triggerShutdown()
	api := httptest.NewServer(app.routes())
	defer api.Close()
	post := func(path, body string, status int) {
		t.Helper()
		r, err := http.Post(api.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != status {
			b, _ := io.ReadAll(r.Body)
			t.Fatalf("%s %d %s", path, r.StatusCode, b)
		}
	}
	cfg := `{"url":"` + s.URL + `","allowHttp":true,"username":"test","password":"p"}`
	post("/api/webdav-config", cfg, 200)
	post("/api/webdav-config", cfg, 200)
	running.Store(true)
	post("/api/webdav/sync", "{}", 409)
	if reads.Load() != 1 || writes.Load() != 1 {
		t.Fatal("first save", reads.Load(), writes.Load())
	}
	running.Store(false)
	fail.Store(true)
	post("/api/webdav/sync", "{}", 502)
	if workers.Load() != 0 {
		t.Fatal("launched worker on failed preflight")
	}
	fail.Store(false)
	post("/api/webdav/sync", "{}", 200)
	if reads.Load() != 3 || writes.Load() != 1 || workers.Load() != 1 {
		t.Fatal("retry", reads.Load(), writes.Load(), workers.Load())
	}
}
