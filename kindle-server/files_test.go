package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func filesJSONReq(t *testing.T, method, rawURL string, body any) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, rawURL, rdr)
	if err != nil {
		t.Fatalf("NewRequest(%s %s): %v", method, rawURL, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode JSON (%s %s status=%d body=%q): %v", method, rawURL, resp.StatusCode, string(raw), err)
	}
	return resp.StatusCode, out
}

func filesUploadMultipart(t *testing.T, rawURL, filename string, data []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, rawURL, &buf)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("upload %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode upload JSON (status=%d body=%q): %v", resp.StatusCode, string(raw), err)
	}
	return resp.StatusCode, out
}

func TestFilesSandboxAndSymlinkEscape(t *testing.T) {
	origLock := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLock }()

	outsideDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(outsideDir, "secret.txt"), []byte("top-secret"), 0o644)

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.Symlink(outsideDir, filepath.Join(root, "escape-dir"))
	_ = os.Symlink(filepath.Join(outsideDir, "secret.txt"), filepath.Join(root, "documents", "escape-file.txt"))

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	badPaths := []string{
		"../etc/passwd",
		"documents/../../etc",
		`..\secret`,
		"a\x00b",
		"escape-dir",
		"escape-dir/secret.txt",
		"documents/escape-file.txt",
	}
	for _, p := range badPaths {
		code, _ := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files?path="+url.QueryEscape(p), nil)
		if code != http.StatusBadRequest {
			t.Fatalf("expected 400 for path %q on list, got %d", p, code)
		}
		dlResp, err := http.Get(ts.URL + "/api/files/download?path=" + url.QueryEscape(p))
		if err != nil {
			t.Fatalf("GET download %q: %v", p, err)
		}
		_ = dlResp.Body.Close()
		if dlResp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for path %q on download, got %d", p, dlResp.StatusCode)
		}
	}

	// Listing root must skip escaping symlinks so they are never exposed.
	code, listRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files", nil)
	if code != http.StatusOK {
		t.Fatalf("list root status=%d", code)
	}
	items, _ := listRes["items"].([]any)
	for _, rawIt := range items {
		it := rawIt.(map[string]any)
		if it["name"] == "escape-dir" {
			t.Fatalf("escaping symlink should not appear in listing: %+v", it)
		}
	}
}

func TestFilesNameValidationAndCaseRename(t *testing.T) {
	origLock := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLock }()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "custom"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "custom", "ReadMe.txt"), []byte("hello"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	badNames := []string{"", ".", "..", "a/b", `a\b`, "bad:name", "bad*name", "bad?name", `bad"name`, "bad<name", "bad>name", "bad|name", "trail ", "trail."}
	for _, name := range badNames {
		code, _ := filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/mkdir", map[string]string{
			"path": "custom",
			"name": name,
		})
		if code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid name %q, got %d", name, code)
		}
	}

	// Case-only rename (important for FAT32 / macOS APFS)
	code, res := filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/rename", map[string]string{
		"path":    "custom/ReadMe.txt",
		"newName": "readme.txt",
	})
	if code != http.StatusOK || res["ok"] != true || res["name"] != "readme.txt" {
		t.Fatalf("case-only rename failed: code=%d res=%+v", code, res)
	}
	entries, err := os.ReadDir(filepath.Join(root, "custom"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "readme.txt" {
		t.Fatalf("expected exact disk name readme.txt, got %+v err=%v", entries, err)
	}
}

func TestFilesProtectionPolicyAndRunningLock(t *testing.T) {
	running := false
	origLock := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origLock }()

	root := t.TempDir()
	for _, d := range []string{"system", "legado-box", "documents", "kindle-legado/data", "my-notes"} {
		_ = os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	_ = os.WriteFile(filepath.Join(root, "legado-box", "last-error.log"), []byte("err1\nerr2\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "documents", "LegadoBox.sh"), []byte("#!/bin/sh\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "shelf.json"), []byte("[]"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "my-notes", "note.txt"), []byte("ok"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Read-only trees allow listing and log preview, block writes/deletes.
	code, listRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files?path=legado-box", nil)
	if code != http.StatusOK || listRes["readOnly"] != true {
		t.Fatalf("expected readOnly=true for legado-box: code=%d res=%+v", code, listRes)
	}
	code, prevRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files/preview?path=legado-box/last-error.log&mode=tail", nil)
	if code != http.StatusOK || !strings.Contains(prevRes["content"].(string), "err2") {
		t.Fatalf("expected preview of legado-box/last-error.log: code=%d res=%+v", code, prevRes)
	}
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/mkdir", map[string]string{"path": "system", "name": "x"})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 mkdir in system, got %d", code)
	}
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/delete", map[string]any{"paths": []string{"legado-box/last-error.log"}})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 delete in legado-box, got %d", code)
	}
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/delete", map[string]any{"paths": []string{"documents/LegadoBox.sh"}})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 delete LegadoBox.sh, got %d", code)
	}
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/delete", map[string]any{"paths": []string{"documents"}})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 delete top protected dir documents, got %d", code)
	}

	// Running lock blocks mutations under kindle-legado/data.
	running = true
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/delete", map[string]any{"paths": []string{"kindle-legado/data/shelf.json"}})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 delete kindle-legado/data while running, got %d", code)
	}
	code, _ = filesUploadMultipart(t, ts.URL+"/api/files/upload?path=kindle-legado/data", "hack.json", []byte("{}"))
	if code != http.StatusConflict {
		t.Fatalf("expected 409 upload kindle-legado/data while running, got %d", code)
	}
	running = false
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/rename", map[string]string{
		"path":    "kindle-legado/data/shelf.json",
		"newName": "shelf.bak.json",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 rename when legado stopped, got %d", code)
	}

	// Custom top-level dir IS deletable.
	code, delCustom := filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/delete", map[string]any{"paths": []string{"my-notes"}})
	if code != http.StatusOK || int(delCustom["deleted"].(float64)) != 1 {
		t.Fatalf("expected custom top dir deletable: code=%d res=%+v", code, delCustom)
	}
}

func TestFilesUploadDownloadMoveDeleteAndPreview(t *testing.T) {
	origLock := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLock }()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "extensions"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".hidden-note.txt"), []byte("secret"), 0o644)

	// Large UTF-8 log (> 256 KiB) for head/tail truncation checks
	var bigLog strings.Builder
	bigLog.WriteString("HEAD_MARKER_FIRST_LINE 日志起始\n")
	chunk := strings.Repeat("INFO 2026-12-07 正在处理阅读数据同步检查行日志内容\n", 100)
	for bigLog.Len() < 300*1024 {
		bigLog.WriteString(chunk)
	}
	bigLog.WriteString("TAIL_MARKER_LAST_LINE 日志末尾\n")
	_ = os.WriteFile(filepath.Join(root, "documents", "run.log"), []byte(bigLog.String()), 0o644)
	_ = os.WriteFile(filepath.Join(root, "documents", "bin.dat"), []byte{0x7f, 'E', 'L', 'F', 0x00, 0x01, 0x02}, 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Shortcuts and hidden file toggle
	code, rootRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files?showHidden=0", nil)
	if code != http.StatusOK {
		t.Fatalf("list root status=%d", code)
	}
	shortcuts := rootRes["shortcuts"].([]any)
	if len(shortcuts) != 2 {
		t.Fatalf("expected 2 existing shortcuts (documents, extensions), got %+v", shortcuts)
	}
	for _, rawIt := range rootRes["items"].([]any) {
		if rawIt.(map[string]any)["name"] == ".hidden-note.txt" {
			t.Fatalf("hidden file should be excluded when showHidden=0")
		}
	}
	_, hiddenRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files?showHidden=1", nil)
	foundHidden := false
	for _, rawIt := range hiddenRes["items"].([]any) {
		if rawIt.(map[string]any)["name"] == ".hidden-note.txt" {
			foundHidden = true
		}
	}
	if !foundHidden {
		t.Fatalf("expected .hidden-note.txt when showHidden=1")
	}

	// 2. Upload empty file + folder upload via relPath
	code, emptyUp := filesUploadMultipart(t, ts.URL+"/api/files/upload?path=documents", "empty.txt", []byte{})
	if code != http.StatusOK || int(emptyUp["size"].(float64)) != 0 {
		t.Fatalf("0-byte upload failed: code=%d res=%+v", code, emptyUp)
	}
	code, folderUp := filesUploadMultipart(t, ts.URL+"/api/files/upload?path=extensions&relPath="+url.QueryEscape("MyPlugin/bin/run.sh"), "run.sh", []byte("#!/bin/sh\necho hi\n"))
	if code != http.StatusOK || folderUp["path"] != "extensions/MyPlugin/bin/run.sh" {
		t.Fatalf("folder relPath upload failed: code=%d res=%+v", code, folderUp)
	}

	// 3. Download verifies skip gzip (Accept-Encoding: gzip must NOT compress download)
	dlReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/files/download?path="+url.QueryEscape("extensions/MyPlugin/bin/run.sh"), nil)
	dlReq.Header.Set("Accept-Encoding", "gzip")
	dlResp, err := http.DefaultClient.Do(dlReq)
	if err != nil {
		t.Fatalf("download error: %v", err)
	}
	dlBody, _ := io.ReadAll(dlResp.Body)
	_ = dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || dlResp.Header.Get("Content-Encoding") == "gzip" || string(dlBody) != "#!/bin/sh\necho hi\n" {
		t.Fatalf("unexpected download resp: status=%d encoding=%q body=%q", dlResp.StatusCode, dlResp.Header.Get("Content-Encoding"), string(dlBody))
	}

	// 4. Preview head / tail on big log and reject binary
	code, headRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files/preview?path=documents/run.log&mode=head", nil)
	if code != http.StatusOK || headRes["truncated"] != true || !strings.Contains(headRes["content"].(string), "HEAD_MARKER_FIRST_LINE") {
		t.Fatalf("head preview unexpected: code=%d truncated=%v", code, headRes["truncated"])
	}
	code, tailRes := filesJSONReq(t, http.MethodGet, ts.URL+"/api/files/preview?path=documents/run.log&mode=tail", nil)
	if code != http.StatusOK || tailRes["truncated"] != true || !strings.Contains(tailRes["content"].(string), "TAIL_MARKER_LAST_LINE") {
		t.Fatalf("tail preview unexpected: code=%d truncated=%v", code, tailRes["truncated"])
	}
	code, _ = filesJSONReq(t, http.MethodGet, ts.URL+"/api/files/preview?path=documents/bin.dat", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 previewing binary file, got %d", code)
	}

	// 5. Move: prevent moving directory into self/sub, allow normal move
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/move", map[string]any{
		"paths":     []string{"extensions/MyPlugin"},
		"targetDir": "extensions/MyPlugin/bin",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 moving dir into child, got %d", code)
	}
	code, _ = filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/mkdir", map[string]string{"path": "documents", "name": "archive"})
	if code != http.StatusOK {
		t.Fatalf("mkdir archive failed: %d", code)
	}
	code, mvRes := filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/move", map[string]any{
		"paths":     []string{"documents/empty.txt", "documents/not-exist.txt"},
		"targetDir": "documents/archive",
	})
	if code != http.StatusOK || int(mvRes["moved"].(float64)) != 1 || int(mvRes["failed"].(float64)) != 1 {
		t.Fatalf("partial move unexpected: code=%d res=%+v", code, mvRes)
	}
	if !fileExists(filepath.Join(root, "documents", "archive", "empty.txt")) {
		t.Fatalf("expected empty.txt moved into archive")
	}

	// 6. Batch delete with partial protected item
	code, delRes := filesJSONReq(t, http.MethodPost, ts.URL+"/api/files/delete", map[string]any{
		"paths": []string{"documents/archive", "documents"},
	})
	if code != http.StatusOK || int(delRes["deleted"].(float64)) != 1 || int(delRes["failed"].(float64)) != 1 {
		t.Fatalf("partial delete unexpected: code=%d res=%+v", code, delRes)
	}
	if dirExists(filepath.Join(root, "documents", "archive")) {
		t.Fatalf("archive should be deleted")
	}
	if !dirExists(filepath.Join(root, "documents")) {
		t.Fatalf("protected documents dir should remain")
	}
}
