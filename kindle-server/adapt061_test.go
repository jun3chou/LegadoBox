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

func TestWebDavWorkerOpsPassConfigPathString061(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.1\n"), 0o644)
	cfgPath := legadoWebDavConfigPath(root)
	_ = os.WriteFile(cfgPath, []byte(`{"url":"https://dav.example.com/dav","username":"u","password":"p"}`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	seen := make(map[string]any)
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		op, _ := p["op"].(string)
		if cfg, has := p["config"]; has {
			seen[op] = cfg
		}
		switch op {
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"books":[{"id":"b1","name":"Book1","binding":"bind-1"}]}}`), nil, nil
		case "upload_android_book":
			return []byte(`{"ok":true,"result":{"status":"uploaded","file":"Book1.txt"}}`), nil, nil
		case "list_android_books":
			return []byte(`{"ok":true,"result":{"entries":[],"hasMore":false}}`), nil, nil
		default:
			return []byte(`{"ok":true,"result":{"ok":true}}`), nil, nil
		}
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. list_android_books
	r1, err := http.Get(ts.URL + "/api/android-books")
	if err != nil {
		t.Fatal(err)
	}
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/android-books status=%d", r1.StatusCode)
	}

	// 2. import_android_book
	r2, err := http.Post(ts.URL+"/api/android-books/import", "application/json", strings.NewReader(`{"path":"books/a.epub"}`))
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/android-books/import status=%d", r2.StatusCode)
	}

	// 3. upload_android_book
	r3, err := http.Post(ts.URL+"/api/android-books/upload", "application/json", strings.NewReader(`{"id":"b1"}`))
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/android-books/upload status=%d", r3.StatusCode)
	}

	// 4. transfer_webdav_book
	r4, err := http.Post(ts.URL+"/api/shelf/cloud-download", "application/json", strings.NewReader(`{"id":"b1"}`))
	if err != nil {
		t.Fatal(err)
	}
	r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/shelf/cloud-download status=%d", r4.StatusCode)
	}

	// 5. download_all_cloud_books
	r5, err := http.Post(ts.URL+"/api/android-books/download-all", "application/json", strings.NewReader(`{"folder":"books"}`))
	if err != nil {
		t.Fatal(err)
	}
	r5.Body.Close()
	if r5.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/android-books/download-all status=%d", r5.StatusCode)
	}

	// 6. sync_webdav
	r6, err := http.Post(ts.URL+"/api/webdav/sync", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	r6.Body.Close()
	if r6.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/webdav/sync status=%d", r6.StatusCode)
	}

	// 7. publish_webdav_books
	r7, err := http.Post(ts.URL+"/api/webdav/sync", "application/json", strings.NewReader(`{"publishOriginals":true}`))
	if err != nil {
		t.Fatal(err)
	}
	r7.Body.Close()
	if r7.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/webdav/sync(publishOriginals) status=%d", r7.StatusCode)
	}

	wantOps := []string{
		"list_android_books",
		"import_android_book",
		"upload_android_book",
		"transfer_webdav_book",
		"download_all_cloud_books",
		"sync_webdav",
		"publish_webdav_books",
	}
	for _, op := range wantOps {
		got, ok := seen[op]
		if !ok {
			t.Fatalf("op %q was not invoked", op)
		}
		gotStr, isStr := got.(string)
		if !isStr || gotStr != cfgPath {
			t.Fatalf("op %q config expected path string %q, got %T (%v)", op, cfgPath, got, got)
		}
	}
}

func TestStructuredWebDavErrors061(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.1\n"), 0o644)
	_ = os.WriteFile(legadoWebDavConfigPath(root), []byte(`{"url":"https://dav.example.com/dav"}`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	cases := []struct {
		name           string
		workerJSON     string
		wantStatus     int
		wantCode       string
		wantSubstr     string
		wantHTTPStatus int
		wantHTTPMethod string
		wantRetryAfter int
	}{
		{
			name:           "rate_limited",
			workerJSON:     `{"ok":false,"error":"too many requests","errorCode":"WEBDAV_RATE_LIMITED","httpMethod":"PROPFIND","httpStatus":429,"retryAfterSeconds":12}`,
			wantStatus:     http.StatusTooManyRequests,
			wantCode:       "webdav_rate_limited",
			wantSubstr:     "12 秒后重试（PROPFIND HTTP 429）",
			wantHTTPStatus: 429,
			wantHTTPMethod: "PROPFIND",
			wantRetryAfter: 12,
		},
		{
			name:           "storage_full",
			workerJSON:     `{"ok":false,"error":"insufficient storage","errorCode":"WEBDAV_STORAGE_FULL","httpMethod":"PUT","httpStatus":507}`,
			wantStatus:     http.StatusInsufficientStorage,
			wantCode:       "webdav_storage_full",
			wantSubstr:     "存储空间不足（PUT HTTP 507）",
			wantHTTPStatus: 507,
			wantHTTPMethod: "PUT",
		},
		{
			name:           "directory_conflict",
			workerJSON:     `{"ok":false,"error":"conflict","errorCode":"WEBDAV_DIRECTORY_CONFLICT","httpMethod":"MKCOL","httpStatus":409}`,
			wantStatus:     http.StatusConflict,
			wantCode:       "webdav_directory_conflict",
			wantSubstr:     "目录冲突",
			wantHTTPStatus: 409,
			wantHTTPMethod: "MKCOL",
		},
		{
			name:           "forbidden",
			workerJSON:     `{"ok":false,"error":"forbidden","errorCode":"WEBDAV_FORBIDDEN","httpMethod":"GET","httpStatus":403}`,
			wantStatus:     http.StatusForbidden,
			wantCode:       "webdav_forbidden",
			wantSubstr:     "拒绝访问",
			wantHTTPStatus: 403,
			wantHTTPMethod: "GET",
		},
		{
			name:       "timeout",
			workerJSON: `{"ok":false,"error":"timed out","errorCode":"WEBDAV_TIMEOUT"}`,
			wantStatus: http.StatusGatewayTimeout,
			wantCode:   "webdav_timeout",
			wantSubstr: "超时",
		},
		{
			name:           "http_error",
			workerJSON:     `{"ok":false,"error":"bad response","errorCode":"WEBDAV_HTTP_ERROR","httpMethod":"HEAD","httpStatus":418}`,
			wantStatus:     http.StatusBadGateway,
			wantCode:       "webdav_http_error",
			wantSubstr:     "（HEAD HTTP 418）",
			wantHTTPStatus: 418,
			wantHTTPMethod: "HEAD",
		},
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runWorkerOpFn = func(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
				return []byte(tc.workerJSON), nil, nil
			}
			resp, err := http.Post(ts.URL+"/api/webdav/sync", "application/json", strings.NewReader(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", resp.StatusCode, tc.wantStatus, string(body))
			}
			var got struct {
				Code              string `json:"code"`
				Error             string `json:"error"`
				HTTPStatus        int    `json:"httpStatus"`
				HTTPMethod        string `json:"httpMethod"`
				RetryAfterSeconds int    `json:"retryAfterSeconds"`
			}
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("unmarshal failed: %v body=%s", err, string(body))
			}
			if got.Code != tc.wantCode {
				t.Fatalf("code=%q want=%q", got.Code, tc.wantCode)
			}
			if !strings.Contains(got.Error, tc.wantSubstr) {
				t.Fatalf("error=%q does not contain %q", got.Error, tc.wantSubstr)
			}
			if got.HTTPStatus != tc.wantHTTPStatus || got.HTTPMethod != tc.wantHTTPMethod || got.RetryAfterSeconds != tc.wantRetryAfter {
				t.Fatalf("meta mismatch: got=%+v tc=%+v", got, tc)
			}
		})
	}
}

func TestSaveWebDavConfigWhileLegadoRunning061(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.1\n"), 0o644)

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	defer func() { isLegadoRunningFn = origRunning }()

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	payload := `{
		"url":"https://dav.example.com/dav",
		"username":"alice",
		"password":"secret",
		"autoSync":true,
		"allowHttp":false,
		"androidProgress":{"directory":"legado","paragraphIndent":"\u3000\u3000","showChapterTitle":true,"inlineImages":true,"chineseConversion":"t2s"},
		"syncContent":{"library":true,"shelfData":false,"annotations":true}
	}`
	resp, err := http.Post(ts.URL+"/api/webdav-config", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving webdav config while running, got %d body=%s", resp.StatusCode, string(body))
	}
	if !fileExists(legadoWebDavConfigPath(root)) || !fileExists(legadoWebDavSyncConfigPath(root)) {
		t.Fatalf("expected webdav.json and webdav-sync.json written while running")
	}
}

func TestStartShChecksNewSessionGuard061(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("kindle-pkg", "legado-box", "start.sh"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "/var/run/kindle-legado-session/pending") || !strings.Contains(s, "/var/run/weread-session/pending") {
		t.Fatalf("expected start.sh to check both new and legacy session pending guard paths")
	}
}

func TestUpdater061RealPackageAndAutoStartHook(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	real061 := filepath.Join(home, "Downloads", "kindle-legado-0.6.1.zip")
	if _, err := os.Stat(real061); err != nil {
		t.Skip("real 0.6.1 zip not present in ~/Downloads")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "legado-box"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "legado-box", "config.json"), []byte(`{"autoStartWithLegado":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\n# LEGADOBOX_AUTOSTART_BEGIN\n# hook\n# LEGADOBOX_AUTOSTART_END\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1"), []byte("1 60\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json"), []byte(`{"library":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-custom-kai"), 0o644)

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	res, err := ApplyLegadoUpdate(root, real061)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate real 0.6.1 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.6.1" {
		t.Fatalf("unexpected 0.6.1 UpdateResult: %+v", res)
	}
	if !isLegadoAutoStartHookActive(root) {
		t.Fatalf("expected autostart hook preserved across 0.6.1 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1")) {
		t.Fatalf("expected data/ preserved across 0.6.1 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json")) {
		t.Fatalf("expected inbox/ preserved across 0.6.1 upgrade")
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-custom-kai" {
		t.Fatalf("expected custom font preserved, got %q err=%v", string(b), err)
	}
}
