package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

func makeTestStarDictZipBytes(stem, bookname string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	wIfo, _ := zw.Create(stem + ".ifo")
	_, _ = wIfo.Write([]byte("StarDict's dict ifo file\nversion=2.4.2\nbookname=" + bookname + "\nsametypesequence=m\n"))
	wIdx, _ := zw.Create(stem + ".idx")
	_, _ = wIdx.Write([]byte("idx-data"))
	wDict, _ := zw.Create(stem + ".dict")
	_, _ = wDict.Write([]byte("dict-data"))
	_ = zw.Close()
	return buf.Bytes()
}

func TestDict071BatchZipCleanupAndPreferPending(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox", "dictionaries")
	dictDataDir := filepath.Join(root, "kindle-legado", "data", "dictionaries")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.MkdirAll(dictDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.7.1\n"), 0o644)

	origRunning := isLegadoRunningFn
	origWorker := runWorkerOpFn
	isLegadoRunningFn = func() bool { return false }
	defer func() {
		isLegadoRunningFn = origRunning
		runWorkerOpFn = origWorker
	}()

	installedJSON := `{"ok":true,"result":{"items":[{"id":"d-hy","name":"汉语成语词典","format":"StarDict","count":12995,"preferred":true},{"id":"d-cy","name":"中华成语大词典","format":"StarDict","count":49452,"preferred":false}]}}`
	browseMode := "normal"
	preferResp := installedJSON

	runWorkerOpFn = func(_ context.Context, _ string, rawPayload any, _ time.Duration) ([]byte, []byte, error) {
		p := decodeTestWorkerPayload(rawPayload)
		act, _ := p["action"].(string)
		switch act {
		case "browse":
			if browseMode == "error" {
				return nil, nil, errors.New("browse unavailable")
			}
			return []byte(`{"ok":true,"result":{"items":[{"id":"d-hy","name":"汉语成语词典","count":12995},{"id":"d-cy","name":"中华成语大词典","count":49452}]}}`), nil, nil
		case "import", "list":
			return []byte(installedJSON), nil, nil
		case "prefer":
			return []byte(preferResp), nil, nil
		}
		return []byte(`{"ok":true,"result":{}}`), nil, nil
	}

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. 两个 .zip 按 stageOnly=1 -> commitBatch=1 批量上传时，索引成功后必须清理全部两个包解压的源文件
	z1 := makeTestStarDictZipBytes("hanyuchengyucidian", "汉语成语词典")
	z2 := makeTestStarDictZipBytes("chengyuda", "中华成语大词典")

	r1, b1 := uploadMultipartDictFile(t, ts.URL, "?stageOnly=1", "汉语成语词典.zip", z1)
	if r1.StatusCode != http.StatusOK || b1["staged"] != true {
		t.Fatalf("expected stageOnly zip1 ok, status=%d body=%+v", r1.StatusCode, b1)
	}
	r2, b2 := uploadMultipartDictFile(t, ts.URL, "?commitBatch=1", "中华成语大词典.zip", z2)
	if r2.StatusCode != http.StatusOK || b2["staged"] != false {
		t.Fatalf("expected commitBatch zip2 ok, status=%d body=%+v", r2.StatusCode, b2)
	}
	rem, _ := os.ReadDir(inboxDir)
	if len(rem) != 0 {
		t.Fatalf("expected inbox/dictionaries completely cleaned after batch zip commit, remaining=%v", rem)
	}
	if stMap, ok := b2["status"].(map[string]any); !ok || len(stMap["inboxEntries"].([]any)) != 0 || len(stMap["pendingFiles"].([]any)) != 0 {
		t.Fatalf("expected empty inboxEntries & pendingFiles in response, got %+v", b2["status"])
	}

	// 2. 即使收件箱存在已安装词典的英文前缀残留文件，prefer 返回空 result 或 browse 失败时也不能误判为待索引
	_ = os.WriteFile(filepath.Join(dictDataDir, "index.json"), []byte(`{"items":[{"id":"d-hy","name":"汉语成语词典","format":"StarDict","count":12995,"preferred":true},{"id":"d-cy","name":"中华成语大词典","format":"StarDict","count":49452}]}`), 0o644)
	_ = os.WriteFile(filepath.Join(inboxDir, "hanyuchengyucidian.ifo"), []byte("StarDict's dict ifo file\nbookname=汉语成语词典\n"), 0o644)
	_ = os.WriteFile(filepath.Join(inboxDir, "hanyuchengyucidian.idx"), []byte("idx"), 0o644)
	_ = os.WriteFile(filepath.Join(inboxDir, "hanyuchengyucidian.dict"), []byte("dict"), 0o644)

	preferResp = `{"ok":true,"result":{}}`
	for _, mode := range []string{"normal", "error"} {
		browseMode = mode
		resp, err := http.Post(ts.URL+"/api/dictionary/native/action", "application/json", strings.NewReader(`{"action":"prefer","id":"d-cy"}`))
		if err != nil {
			t.Fatal(err)
		}
		var actRes struct {
			OK     bool             `json:"ok"`
			Status NativeDictStatus `json:"status"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&actRes)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !actRes.OK {
			t.Fatalf("prefer mode=%s failed: status=%d res=%+v", mode, resp.StatusCode, actRes)
		}
		if len(actRes.Status.Items) != 2 {
			t.Fatalf("prefer mode=%s expected fallback to 2 installed items, got %+v", mode, actRes.Status.Items)
		}
		if len(actRes.Status.PendingFiles) != 0 {
			t.Fatalf("prefer mode=%s expected 0 pendingFiles, got %v", mode, actRes.Status.PendingFiles)
		}
	}
}

func TestWebDav071SettingsPreserveLegacyMapping(t *testing.T) {
	root := t.TempDir()
	config := legadoWebDavConfigPath(root)
	if !ReadLegadoWebDavFullConfig(root, 9527).AutoSync {
		t.Fatal("automatic sync should initially be selected")
	}
	req := SaveLegadoWebDavRequest{URL: "https://dav.example.org", Username: "sample", Password: "test",
		SyncContent: &WebDavSyncContentConfig{Library: true, ShelfData: false, Annotations: true}}
	if err := SaveLegadoWebDavFullConfig(root, req); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(config)
	if err != nil || bytes.Contains(raw, []byte("androidProgress")) {
		t.Fatalf("unexpected Android configuration: %v", err)
	}
	cfg := ReadLegadoWebDavFullConfig(root, 9527)
	if cfg.AutoSync || cfg.SyncContent != *req.SyncContent {
		t.Fatalf("explicit settings not retained: %+v", cfg)
	}

	const original = `{"url":"https://dav.example.org","password":"test","extra":1,"androidProgress":{"directory":"mobile","paragraphIndent":"","showChapterTitle":false,"inlineImages":true,"chineseConversion":"s2t","custom":"keep"}}`
	if err := os.WriteFile(config, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if !ReadLegadoWebDavFullConfig(root, 9527).AutoSync {
		t.Fatal("missing autoSync did not use native default")
	}
	req.Password, req.KeepPassword = "", true
	if err := SaveLegadoWebDavFullConfig(root, req); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(config)
	var before, after map[string]any
	if err != nil || json.Unmarshal([]byte(original), &before) != nil || json.Unmarshal(raw, &after) != nil {
		t.Fatal("cannot read config")
	}
	oldAP, _ := json.Marshal(before["androidProgress"])
	newAP, _ := json.Marshal(after["androidProgress"])
	if !bytes.Equal(oldAP, newAP) || after["password"] != before["password"] || after["extra"] != before["extra"] {
		t.Fatal("normal settings save reset legacy mapping, password or unknown fields")
	}
	if got := ReadLegadoWebDavFullConfig(root, 9527).AndroidProgress.Directory; got != "mobile" {
		t.Fatalf("wrong library directory: %q", got)
	}
	if err := os.WriteFile(config, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveLegadoWebDavFullConfig(root, req); err == nil {
		t.Fatal("invalid config should block overwrite")
	}
	if raw, err := os.ReadFile(config); err != nil || string(raw) != "{" {
		t.Fatal("invalid file replaced")
	}
}

func TestShelfBatchDeleteLocalEndpoint(t *testing.T) {
	origRunning, origWorker := isLegadoRunningFn, runWorkerOpFn
	defer func() { isLegadoRunningFn, runWorkerOpFn = origRunning, origWorker }()
	isLegadoRunningFn = func() bool { return false }

	t.Run("worker-single", func(t *testing.T) {
		root := t.TempDir()
		stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		shelf := `[{"id":"b1","name":"本地书","source":"local-book","bookUrl":"local://h1"}]`
		if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelf), 0o644); err != nil {
			t.Fatal(err)
		}
		var seen []map[string]any
		runWorkerOpFn = func(_ context.Context, _ string, raw any, _ time.Duration) ([]byte, []byte, error) {
			p := decodeTestWorkerPayload(raw)
			seen = append(seen, p)
			switch p["op"] {
			case "shelf_view":
				return []byte(`{"ok":true,"result":{"groups":[],"books":[{"id":"b1","binding":"bind1"}]}}`), nil, nil
			case "remove_book":
				return []byte(`{"ok":true,"result":{"deletedLocal":true}}`), nil, nil
			default:
				t.Errorf("unexpected worker op: %+v", p)
				return []byte(`{"ok":false,"error":"unexpected"}`), nil, nil
			}
		}
		app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
		ts := httptest.NewServer(app.routes())
		defer ts.Close()
		resp, err := http.Post(ts.URL+"/api/shelf/batch", "application/json", strings.NewReader(`{"action":"delete-local","ids":["b1"]}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			OK           bool `json:"ok"`
			Deleted      int  `json:"deleted"`
			DeletedLocal bool `json:"deletedLocal"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || !out.OK || out.Deleted != 1 || !out.DeletedLocal {
			t.Fatalf("status=%d out=%+v", resp.StatusCode, out)
		}
		found := false
		for _, op := range seen {
			if op["op"] == "remove_book" && op["id"] == "b1" && op["delete_local"] == true {
				found = true
			}
			if op["op"] == "shelf_edit" {
				t.Fatalf("unexpected shelf_edit op: %+v", seen)
			}
		}
		if !found {
			t.Fatalf("expected remove_book(delete_local=true), got %+v", seen)
		}
	})

	t.Run("fallback-batch", func(t *testing.T) {
		root := t.TempDir()
		stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
		progDir := filepath.Join(root, "kindle-legado", "data", "progress")
		book1Dir := filepath.Join(root, "kindle-legado", "data", "books", "h1")
		book2Dir := filepath.Join(root, "kindle-legado", "data", "books", "h2")
		for _, d := range []string{stateDir, progDir, book1Dir, book2Dir} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		shelf := `[
			{"id":"b1","name":"本地1","source":"local-book","bookUrl":"local://h1"},
			{"id":"b2","name":"本地2","source":"local-book","bookUrl":"local://h2"}
		]`
		for p, data := range map[string]string{
			filepath.Join(stateDir, "kindle-shelf.json"):          shelf,
			filepath.Join(book1Dir, "original.epub"):              "one",
			filepath.Join(book2Dir, "original.epub"):              "two",
			filepath.Join(progDir, "b1.json"):                     `{"chapter":"1"}`,
			filepath.Join(progDir, "b1.json.annotations.json"):    `{"version":1}`,
		} {
			if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runWorkerOpFn = origWorker
		app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
		ts := httptest.NewServer(app.routes())
		defer ts.Close()
		resp, err := http.Post(ts.URL+"/api/shelf/batch", "application/json", strings.NewReader(`{"action":"delete-local","ids":["b1","b2"]}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			OK           bool `json:"ok"`
			Deleted      int  `json:"deleted"`
			DeletedLocal bool `json:"deletedLocal"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || !out.OK || out.Deleted != 2 || !out.DeletedLocal {
			t.Fatalf("status=%d out=%+v", resp.StatusCode, out)
		}
		if fileExists(filepath.Join(book1Dir, "original.epub")) || fileExists(filepath.Join(book2Dir, "original.epub")) {
			t.Fatal("expected local book files deleted")
		}
		if !fileExists(filepath.Join(progDir, "b1.json")) || !fileExists(filepath.Join(progDir, "b1.json.annotations.json")) {
			t.Fatal("expected progress and annotations preserved")
		}
		if fileExists(filepath.Join(stateDir, "kindle-shelf_edits_v1.json")) {
			t.Fatal("unexpected cross-device shelf_edits_v1 written")
		}
	})
}
