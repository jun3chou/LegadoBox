package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBookUploadResults(t *testing.T) {
	root := t.TempDir()
	cfg := legadoWebDavConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(cfg), 0755); err != nil {
		t.Fatal(err)
	}
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	oldRunning, oldWorker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = oldRunning, oldWorker }()
	isLegadoRunningFn = func() bool { return false }

	post := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		app.handleAndroidBooksUpload(rec, httptest.NewRequest("POST", "/api/android-books/upload", strings.NewReader(`{"id":"b1"}`)))
		return rec
	}
	if r := post(); r.Code != 400 || !strings.Contains(r.Body.String(), "设备 → 设置 → WebDAV 同步") {
		t.Fatalf("missing config: %d %s", r.Code, r.Body)
	}
	if err := os.WriteFile(cfg, []byte(`{"url":"https://reader:private@dav.example.org:8443/private?token=private","androidProgress":{"directory":"阅读"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, raw  string
		httpStatus int
		status     string
	}{
		{"new", `{"status":"uploaded","file":"a.txt"}`, 200, "uploaded"},
		{"same", `{"status":"already_uploaded","file":"a.txt"}`, 200, "already_uploaded"},
		{"different", `{"status":"name_conflict","file":"a.txt"}`, 409, "name_conflict"},
		{"stale", `{"status":"changed"}`, 409, "changed"},
		{"missing", `{"status":"original_missing"}`, 404, "original_missing"},
		{"unknown", `{"status":"other"}`, 502, "upload_unconfirmed"},
		{"empty", `{}`, 502, "upload_unconfirmed"},
		{"invalid", `null`, 502, "upload_unconfirmed"},
		{"failed", `{"ok":false,"status":"uploaded"}`, 502, "upload_unconfirmed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uploads := 0
			runWorkerOpFn = func(_ context.Context, _ string, req any, _ time.Duration) ([]byte, []byte, error) {
				p := decodeTestWorkerPayload(req)
				if p["op"] == "shelf_view" {
					return []byte(`{"ok":true,"result":{"books":[{"id":"b1","bindingId":"ref"}]}}`), nil, nil
				}
				if p["op"] != "upload_android_book" || p["id"] != "b1" || p["binding"] != "ref" || p["config"] != cfg || len(p) != 4 {
					t.Fatalf("unexpected upload: %v", p)
				}
				uploads++
				return []byte(`{"ok":true,"result":` + tc.raw + `}`), nil, nil
			}
			r := post()
			var d struct {
				OK                  bool
				Code, Error, Target string
				Result              struct{ Status, File string }
			}
			if err := json.Unmarshal(r.Body.Bytes(), &d); err != nil {
				t.Fatal(err)
			}
			if uploads != 1 || r.Code != tc.httpStatus || d.OK != (r.Code == 200) || d.Result.Status != tc.status || d.Target != "dav.example.org:8443 · 阅读/books/" || strings.Contains(r.Body.String(), "private") {
				t.Fatalf("uploads=%d status=%d response=%s", uploads, r.Code, r.Body)
			}
			if !d.OK && (d.Error == "" || d.Code != tc.status) {
				t.Fatal(r.Body.String())
			}
			if tc.name == "different" && (!strings.Contains(d.Error, "未覆盖") || d.Result.File != "a.txt") {
				t.Fatal(r.Body.String())
			}
		})
	}
	if err := ApplyLegadoWebDavConfig(root, 9530); err != nil {
		t.Fatal(err)
	}
	_, local, err := readLegadoWebDavConfig(root)
	if err != nil || bookUploadTarget(local) != "Kindle 本机书库 · 阅读/books/" {
		t.Fatal("LAN switch must retain the configured subdirectory", err)
	}
	delete(local, "androidProgress")
	if bookUploadTarget(local) != "Kindle 本机书库 · legado/books/" {
		t.Fatal("wrong default target")
	}
}
