package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdater071RealPackagePreservesDataAndHook(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	real071 := filepath.Join(home, "Downloads", "kindle-legado-0.7.1.zip")
	if _, err := os.Stat(real071); err != nil {
		t.Skip("real 0.7.1 zip not present in ~/Downloads")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "source-state"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "dictionaries"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "backups", "latest"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "exports"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "legado-box"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "fonts"), 0o755)

	_ = os.WriteFile(filepath.Join(root, "legado-box", "config.json"), []byte(`{"autoStartWithLegado":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\n# LEGADOBOX_AUTOSTART_BEGIN\n# hook\n# LEGADOBOX_AUTOSTART_END\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-peers-v1"), []byte("1 60\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json"), []byte(`{"library":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "backups", "latest", "ready"), []byte("1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "exports", "notes-20261217.md"), []byte("# 笔记\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf"), []byte("user-custom-kai"), 0o644)

	res, err := ApplyLegadoUpdate(root, real071)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate real 0.7.1 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.7.1" {
		t.Fatalf("unexpected 0.7.1 UpdateResult: %+v", res)
	}
	if !isLegadoAutoStartHookActive(root) {
		t.Fatalf("expected autostart hook preserved across 0.7.1 upgrade")
	}
	if dirExists(filepath.Join(root, "kindle-legado-backup")) {
		t.Fatalf("expected no kindle-legado-backup directory created")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "backups", "latest", "ready")) {
		t.Fatalf("expected backups/latest/ready preserved across 0.7.1 upgrade")
	}
	if !fileExists(filepath.Join(root, "kindle-legado", "exports", "notes-20261217.md")) {
		t.Fatalf("expected exports/ preserved across 0.7.1 upgrade")
	}
	if fileExists(filepath.Join(root, "kindle-legado", ".DS_Store")) || fileExists(filepath.Join(root, "fonts", ".DS_Store")) || dirExists(filepath.Join(root, "__MACOSX")) {
		t.Fatalf("expected __MACOSX and .DS_Store filtered during 0.7.1 extraction")
	}
	if b, err := os.ReadFile(filepath.Join(root, "fonts", "LXGWWenKai-Regular.ttf")); err != nil || string(b) != "user-custom-kai" {
		t.Fatalf("expected custom font preserved, got %q err=%v", string(b), err)
	}
}

func uploadMultipartDictFile(t *testing.T, tsURL, query, filename string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()

	req, err := http.NewRequest(http.MethodPost, tsURL+"/api/dictionary/native/upload"+query, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp, out
}

func TestDict071SynUploadStageCommitAndErrors(t *testing.T) {
	if !isAllowedNativeDictUpload("oxford.syn") {
		t.Fatalf("expected .syn to be allowed in native dict upload")
	}

	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox", "dictionaries")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1\n"), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	workerCalls := 0
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		workerCalls++
		p := decodeTestWorkerPayload(rawPayload)
		act, _ := p["action"].(string)
		switch act {
		case "browse":
			return []byte(`{"ok":true,"result":{"items":[{"id":"dict-syn-1","name":"现代汉语词典","count":57691}]}}`), nil, nil
		case "import":
			return []byte(`{"ok":true,"result":{"items":[{"id":"dict-syn-1","name":"现代汉语词典","enabled":true,"count":57691}]}}`), nil, nil
		case "list":
			if workerCalls <= 2 {
				return []byte(`{"ok":true,"result":{"items":[]}}`), nil, nil
			}
			return []byte(`{"ok":true,"result":{"items":[{"id":"dict-syn-1","name":"现代汉语词典","enabled":true,"count":57691}]}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Single .syn upload must stage without calling worker and without deleting the file.
	resp, body := uploadMultipartDictFile(t, ts.URL, "", "oxford.syn", []byte("syn-data"))
	if resp.StatusCode != http.StatusOK || body["staged"] != true || workerCalls != 0 {
		t.Fatalf("expected single .syn upload staged without indexing, status=%d body=%+v calls=%d", resp.StatusCode, body, workerCalls)
	}
	if !fileExists(filepath.Join(inboxDir, "oxford.syn")) {
		t.Fatalf("expected oxford.syn kept in inbox/dictionaries")
	}
	_ = os.Remove(filepath.Join(inboxDir, "oxford.syn"))

	// Multi-file upload: first 3 files stageOnly=1, 4th file commitBatch=1 indexes once and cleans all 4 siblings.
	for _, f := range []string{"xdhy.ifo", "xdhy.idx", "xdhy.dict.dz"} {
		r, b := uploadMultipartDictFile(t, ts.URL, "?stageOnly=1", f, []byte("data-"+f))
		if r.StatusCode != http.StatusOK || b["staged"] != true {
			t.Fatalf("expected stageOnly=1 for %s to succeed, status=%d body=%+v", f, r.StatusCode, b)
		}
	}
	if workerCalls != 0 {
		t.Fatalf("expected 0 worker calls during stageOnly uploads, got %d", workerCalls)
	}

	rCommit, bCommit := uploadMultipartDictFile(t, ts.URL, "?commitBatch=1", "xdhy.syn", []byte("syn-data"))
	if rCommit.StatusCode != http.StatusOK || bCommit["staged"] != false || workerCalls == 0 {
		t.Fatalf("expected commitBatch=1 to index, status=%d body=%+v calls=%d", rCommit.StatusCode, bCommit, workerCalls)
	}
	for _, f := range []string{"xdhy.ifo", "xdhy.idx", "xdhy.dict.dz", "xdhy.syn"} {
		if fileExists(filepath.Join(inboxDir, f)) {
			t.Fatalf("expected sibling %s cleaned after commitBatch success", f)
		}
	}

	// Verify 0.7.1 new error code mappings.
	cases := []struct {
		code       string
		wantStatus int
		wantSub    string
	}{
		{"DICTIONARY_SYN_MISSING", http.StatusBadRequest, ".syn 别名文件"},
		{"DICTIONARY_SYN_INVALID", http.StatusBadRequest, "损坏或与词典不匹配"},
		{"DICTIONARY_ENTRY_LIMIT", http.StatusBadRequest, "50 万条"},
		{"DICTIONARY_INTEGRITY", http.StatusBadRequest, "校验失败"},
		{"SOURCE_LOGIN_CHECK_FAILED", http.StatusBadGateway, "登录检查失败"},
		{"SOURCE_VERIFICATION_REQUIRED", http.StatusBadGateway, "需要验证码"},
	}
	for _, tc := range cases {
		wErr := humanizeWorkerEnvelopeError(workerEnvelope{ErrorCode: tc.code, Error: "raw"})
		if wErr.Status != tc.wantStatus || !strings.Contains(wErr.Msg, tc.wantSub) {
			t.Fatalf("code %s: got status=%d msg=%q, want status=%d sub=%q", tc.code, wErr.Status, wErr.Msg, tc.wantStatus, tc.wantSub)
		}
	}
}

func TestSourcesAndCatalog071Adaptation(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[{"id":"b1","name":"Book1","isLocal":false,"lastOpened":100}]`), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	var gotTocBookName, gotTocBookAuthor string
	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		switch p["op"] {
		case "import_sources_url":
			return []byte(`{"ok":true,"result":{"added":5,"updated":2,"skipped":1,"protected":3,"total":10}}`), nil, nil
		case "toc":
			gotTocBookName, _ = p["book_name"].(string)
			gotTocBookAuthor, _ = p["book_author"].(string)
			return []byte(`{"ok":true,"result":{"total":1,"chapters":[{"title":"第一章","url":"https://a/1"}]}}`), nil, nil
		case "shelf_view":
			return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind-1"}]}}`), nil, nil
		case "refresh_shelf_catalog":
			return []byte(`{"ok":true,"result":{"status":"limited","limitedSource":true,"retryAfterSeconds":900,"nextCheckAt":"16:15"}}`), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Subscription protected count
	subResp, err := http.Post(ts.URL+"/api/sources", "application/json", strings.NewReader(`{"url":"https://example.com/sub.json","subscribe":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var subBody map[string]any
	_ = json.NewDecoder(subResp.Body).Decode(&subBody)
	subResp.Body.Close()
	if subResp.StatusCode != http.StatusOK || subBody["protected"] != float64(3) {
		t.Fatalf("expected protected=3 in subscribe response, status=%d body=%+v", subResp.StatusCode, subBody)
	}

	// 2. SearchBatchStats new 0.7.1 fields
	_, stats, _, _, err := parseWorkerSearchBatch(root, []byte(`{"books":[],"total":5,"successful":2,"failed":3,"verificationRequired":1,"loginCheckFailed":2}`), "", 0)
	if err != nil || stats.VerificationRequired != 1 || stats.LoginCheckFailed != 2 {
		t.Fatalf("expected verificationRequired=1 loginCheckFailed=2, got %+v err=%v", stats, err)
	}

	// 3. /api/search/toc forwards book_name & book_author
	tocResp, err := http.Post(ts.URL+"/api/search/toc", "application/json", strings.NewReader(`{"source":"s1","tocUrl":"https://a/toc","bookUrl":"https://a/book","bookName":"测试书","bookAuthor":"测试作者"}`))
	if err != nil {
		t.Fatal(err)
	}
	tocResp.Body.Close()
	if tocResp.StatusCode != http.StatusOK || gotTocBookName != "测试书" || gotTocBookAuthor != "测试作者" {
		t.Fatalf("expected toc book_name/book_author forwarded, status=%d name=%q author=%q", tocResp.StatusCode, gotTocBookName, gotTocBookAuthor)
	}

	// 4. /api/shelf/refresh-catalog surfaces limitedSource / retryAfterSeconds / nextCheckAt
	refResp, err := http.Post(ts.URL+"/api/shelf/refresh-catalog", "application/json", strings.NewReader(`{"id":"b1"}`))
	if err != nil {
		t.Fatal(err)
	}
	var refBody struct {
		OK      bool `json:"ok"`
		Limited int  `json:"limited"`
		Results []struct {
			Status            string `json:"status"`
			LimitedSource     bool   `json:"limitedSource"`
			RetryAfterSeconds int    `json:"retryAfterSeconds"`
			NextCheckAt       string `json:"nextCheckAt"`
		} `json:"results"`
	}
	_ = json.NewDecoder(refResp.Body).Decode(&refBody)
	refResp.Body.Close()
	if refResp.StatusCode != http.StatusOK || !refBody.OK || refBody.Limited != 1 || len(refBody.Results) != 1 ||
		!refBody.Results[0].LimitedSource || refBody.Results[0].RetryAfterSeconds != 900 || refBody.Results[0].NextCheckAt != "16:15" {
		t.Fatalf("unexpected catalog refresh limited response: status=%d body=%+v", refResp.StatusCode, refBody)
	}
}

func TestImportErrors071Humanize(t *testing.T) {
	if got := humanizeImportError("MOBI non-image records exceed 64 MiB"); !strings.Contains(got, "索引或文本超出转换上限") {
		t.Fatalf("unexpected MOBI error msg: %q", got)
	}
	if got := humanizeImportError("invalid or oversized EPUB text"); !strings.Contains(got, "256 MiB") {
		t.Fatalf("unexpected EPUB text error msg: %q", got)
	}
	if got := humanizeImportError("inconsistent EPUB section length"); !strings.Contains(got, "分段结构异常") {
		t.Fatalf("unexpected EPUB section error msg: %q", got)
	}
	if got := humanizeImportError("invalid EPUB raster header"); !strings.Contains(got, "不支持或损坏的图片") {
		t.Fatalf("unexpected EPUB raster error msg: %q", got)
	}
}
