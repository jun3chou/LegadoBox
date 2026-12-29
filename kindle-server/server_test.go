package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestAppNoPin(root string, port int, mode, deviceName string, idle time.Duration) *App {
	app := NewApp(root, port, mode, deviceName, idle)
	_, _ = app.setRequirePin(false, false)
	return app
}

func TestUDPDiscovery(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.2.0\n"), 0o644)

	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	pc, err := startDiscoveryListener("127.0.0.1:0", app)
	if err != nil {
		t.Fatalf("startDiscoveryListener: %v", err)
	}
	defer pc.Close()

	client, err := net.DialUDP("udp4", nil, pc.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer client.Close()

	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := client.Write([]byte(`{"magic":"KINDLE_DROP_DISCOVER","nonce":"abc123"}`)); err != nil {
		t.Fatalf("Write probe: %v", err)
	}

	buf := make([]byte, 2048)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("Read reply: %v", err)
	}

	var resp DiscoveryResponse
	if err := json.Unmarshal(buf[:n], &resp); err != nil {
		t.Fatalf("Unmarshal reply: %v", err)
	}
	if resp.Magic != DiscoverMagicResp || resp.Nonce != "abc123" || resp.LegadoVersion != "0.2.0" || resp.Port != 9527 {
		t.Fatalf("unexpected discovery reply: %+v", resp)
	}
}

func TestQRCodeMatrixAndPNG(t *testing.T) {
	mat, err := EncodeQRMatrix("http://192.168.31.150:18951")
	if err != nil {
		t.Fatalf("EncodeQRMatrix: %v", err)
	}
	n := len(mat)
	if n != 29 {
		t.Fatalf("expected Version 3 (29x29) for 27-byte URL, got %dx%d", n, n)
	}
	// Check top-left 7x7 finder corners & center
	if !mat[0][0] || !mat[0][6] || !mat[6][0] || !mat[3][3] || mat[1][1] {
		t.Fatalf("invalid top-left finder pattern")
	}

	pngBytes, err := RenderQRCardPNG("http://192.168.31.150:18951", "http://kindle.local:18951")
	if err != nil {
		t.Fatalf("RenderQRCardPNG: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.DecodeConfig: %v", err)
	}
	if cfg.Width != 420 || cfg.Height != 520 {
		t.Fatalf("unexpected QR PNG size: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestBookUploadsListDownloadDelete(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "documents", "传书更新助手.sh"), []byte("#!/bin/sh\n"), 0o755)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	res := postMultipartFile(t, ts.URL+"/api/books?target=legado", "../../测试小说《第一部》.epub", []byte("epub-content"))
	if res["ok"] != true || res["fileName"] != "测试小说《第一部》.epub" {
		t.Fatalf("unexpected book upload response: %v", res)
	}

	res2 := postMultipartFile(t, ts.URL+"/api/books?target=documents", "三体.txt", []byte("txt-content"))
	if res2["ok"] != true || res2["target"] != "documents" {
		t.Fatalf("unexpected documents upload response: %v", res2)
	}

	// List documents: .sh must be filtered out
	listResp, err := http.Get(ts.URL + "/api/books?target=documents")
	if err != nil {
		t.Fatalf("GET /api/books: %v", err)
	}
	defer listResp.Body.Close()
	var listData struct {
		OK    bool        `json:"ok"`
		Items []FileEntry `json:"items"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listData); err != nil {
		t.Fatalf("decode books list: %v", err)
	}
	if len(listData.Items) != 1 || listData.Items[0].Name != "三体.txt" {
		t.Fatalf("unexpected documents book list: %+v", listData.Items)
	}

	// Download book
	dlResp, err := http.Get(ts.URL + "/api/books/download?target=documents&name=三体.txt")
	if err != nil {
		t.Fatalf("download book: %v", err)
	}
	dlBytes, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || string(dlBytes) != "txt-content" {
		t.Fatalf("download mismatch: status=%d body=%q", dlResp.StatusCode, string(dlBytes))
	}

	// Block deleting .sh script
	delShReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/books?target=documents&name=传书更新助手.sh", nil)
	delShResp, _ := http.DefaultClient.Do(delShReq)
	delShResp.Body.Close()
	if delShResp.StatusCode == http.StatusOK {
		t.Fatalf("expected .sh deletion to be rejected")
	}

	// Delete book
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/books?target=documents&name=三体.txt", nil)
	delResp, _ := http.DefaultClient.Do(delReq)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting book, got %d", delResp.StatusCode)
	}
}

func TestSourcesUploadListDelete(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	initial := `[{"bookSourceUrl":"https://a.example","bookSourceName":"A1","bookSourceGroup":"正版"},{"bookSourceUrl":"https://b.example","bookSourceName":"B1"}]`
	r1 := postMultipartFile(t, ts.URL+"/api/sources?mode=replace", "s.json", []byte(initial))
	if r1["total"] != float64(2) {
		t.Fatalf("expected total 2, got %v", r1)
	}

	incoming := `[{"bookSourceUrl":"https://a.example","bookSourceName":"A2"},{"bookSourceUrl":"https://c.example","bookSourceName":"C1"}]`
	r2 := postMultipartFile(t, ts.URL+"/api/sources?mode=merge", "more.json", []byte(incoming))
	if r2["total"] != float64(3) || r2["added"] != float64(1) || r2["updated"] != float64(1) {
		t.Fatalf("unexpected merge result: %v", r2)
	}

	// List summaries
	listResp, err := http.Get(ts.URL + "/api/sources")
	if err != nil {
		t.Fatalf("GET /api/sources: %v", err)
	}
	var srcList struct {
		Total int             `json:"total"`
		Items []SourceSummary `json:"items"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&srcList)
	listResp.Body.Close()
	if srcList.Total != 3 || len(srcList.Items) != 3 {
		t.Fatalf("expected 3 source summaries, got %+v", srcList)
	}

	// Delete is disabled because kindle-legado 0.4.0 does not delete DB book sources.
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/sources?index=1", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE /api/sources: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 deleting source, got %d", delResp.StatusCode)
	}
	if countSourcesFile(root) != 3 {
		t.Fatalf("expected 3 sources remaining untouched after rejected delete")
	}
}

func TestWallpapersFontsBackupAndMode(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "shelf.db"), []byte("shelf"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "fonts", "LXGWWenKai-Regular.ttf"), []byte("builtin-font"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Upload wallpaper + font
	wpRes := postMultipartFile(t, ts.URL+"/api/wallpapers", "cover.png", []byte("png-bytes"))
	if wpRes["ok"] != true {
		t.Fatalf("wallpaper upload failed: %v", wpRes)
	}
	fontRes := postMultipartFile(t, ts.URL+"/api/fonts", "CustomFont.ttf", []byte("ttf-bytes"))
	if fontRes["ok"] != true {
		t.Fatalf("font upload failed: %v", fontRes)
	}

	// Legacy font in kindle-legado/fonts is ignored by /api/fonts and CustomFontsCount
	delLegacy, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/fonts?name=LXGWWenKai-Regular.ttf", nil)
	dlResp, _ := http.DefaultClient.Do(delLegacy)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 when font only exists in legacy dir, got %d", dlResp.StatusCode)
	}

	// Switch mode to daemon & inspect status
	modeReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/mode?mode=daemon", nil)
	modeResp, err := http.DefaultClient.Do(modeReq)
	if err != nil {
		t.Fatalf("mode switch: %v", err)
	}
	var st StatusResponse
	_ = json.NewDecoder(modeResp.Body).Decode(&st)
	modeResp.Body.Close()
	if st.Mode != "daemon" || st.Version != AppVersion || st.WallpapersCount != 1 || st.CustomFontsCount != 1 {
		t.Fatalf("unexpected status after mode switch: %+v", st)
	}
}

func TestRealLegadoUpdateAndRollback(t *testing.T) {
	realZip := `D:\Downloads\kindle-legado-0.2.0.zip`
	if _, err := os.Stat(realZip); err != nil {
		t.Skipf("real package %s not present: %v", realZip, err)
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "books"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "fonts"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "extensions", "kindle-legado"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)

	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.1.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho old\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "shelf.db"), []byte("user-shelf-data"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json"), []byte(`[{"bookSourceName":"test"}]`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "fonts", "AlibabaPuHuiTi-3-55-Regular.ttf"), []byte("custom-font-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "extensions", "kindle-legado", "config.xml"), []byte("<old/>"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "documents", "开源阅读.sh"), []byte("old-doc"), 0o755)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	zipBytes, err := os.ReadFile(realZip)
	if err != nil {
		t.Fatalf("ReadFile realZip: %v", err)
	}
	conflictResp := postRawMultipart(t, ts.URL+"/api/update", "kindle-legado-0.2.0.zip", zipBytes)
	conflictResp.Body.Close()
	if conflictResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when running, got %d", conflictResp.StatusCode)
	}
	isLegadoRunningFn = origRunning

	okResp := postRawMultipart(t, ts.URL+"/api/update", "kindle-legado-0.2.0.zip", zipBytes)
	defer okResp.Body.Close()
	if okResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(okResp.Body)
		t.Fatalf("expected 200 OK update, got %d: %s", okResp.StatusCode, string(b))
	}
	var upRes UpdateResult
	if err := json.NewDecoder(okResp.Body).Decode(&upRes); err != nil {
		t.Fatalf("decode update result: %v", err)
	}
	if !upRes.OK || upRes.OldVersion != "0.1.0" || upRes.NewVersion != "0.2.0" {
		t.Fatalf("unexpected UpdateResult: %+v", upRes)
	}

	if v := ReadLegadoVersion(root); v != "0.2.0" {
		t.Fatalf("expected VERSION 0.2.0, got %q", v)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "shelf.db")); err != nil || string(b) != "user-shelf-data" {
		t.Fatalf("data/shelf.db not preserved: err=%v", err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "fonts", "AlibabaPuHuiTi-3-55-Regular.ttf")); err != nil || string(b) != "custom-font-bytes" {
		t.Fatalf("custom font not preserved: err=%v", err)
	}
}

func TestIdleShutdown(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 200*time.Millisecond)
	app.mu.Lock()
	app.lastActive = time.Now().Add(-2 * time.Second)
	app.mu.Unlock()
	go app.watchIdle()

	select {
	case <-app.shutdownCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected idle shutdown channel to close")
	}
}

func TestLegadoShelfAPI(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	coversDir := filepath.Join(stateDir, "reader", "cache", "covers")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bookHash := "abc123hash"
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", bookHash)
	_ = os.MkdirAll(coversDir, 0o755)
	_ = os.MkdirAll(progressDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)

	shelfJSON := `[{"id":"id1","source":"local-book","bookUrl":"local://abc123hash","tocUrl":"local://abc123hash","name":"卡拉马佐夫兄弟","author":"陀思妥耶夫斯基","lastOpened":5,"coverFile":"cov1.jpg"}]`
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644)
	_ = os.WriteFile(filepath.Join(coversDir, "cov1.jpg"), []byte("fake-jpg-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(progressDir, "id1.json"), []byte(`{"chapter":"local://abc123hash/1","context":"测试摘录"}`), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "epub.json"), []byte(`{"chapters":[{"title":"第1章"},{"title":"第2章"},{"title":"第3章"},{"title":"第4章"}]}`), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "book.epub"), []byte("epub-raw"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/shelf")
	if err != nil {
		t.Fatalf("GET /api/shelf: %v", err)
	}
	var res struct {
		OK    bool        `json:"ok"`
		Total int         `json:"total"`
		Items []ShelfBook `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode shelf: %v", err)
	}
	resp.Body.Close()

	if !res.OK || res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("unexpected shelf response: %+v", res)
	}
	b := res.Items[0]
	if b.Name != "卡拉马佐夫兄弟" || !b.IsLocal || !b.HasCover || !b.HasLocalFile || b.ChapterIndex != 2 || b.ChapterTotal != 4 || b.ProgressPct != 50 || b.ChapterTitle != "第2章" {
		t.Fatalf("unexpected shelf book details: %+v", b)
	}

	covResp, err := http.Get(ts.URL + "/api/shelf/cover?file=cov1.jpg")
	if err != nil {
		t.Fatalf("GET cover: %v", err)
	}
	covBytes, _ := io.ReadAll(covResp.Body)
	covResp.Body.Close()
	if covResp.StatusCode != http.StatusOK || string(covBytes) != "fake-jpg-bytes" {
		t.Fatalf("cover mismatch: %d %q", covResp.StatusCode, string(covBytes))
	}

	dlResp, err := http.Get(ts.URL + "/api/shelf/download?id=id1")
	if err != nil {
		t.Fatalf("GET shelf download: %v", err)
	}
	dlBytes, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || string(dlBytes) != "epub-raw" {
		t.Fatalf("shelf download mismatch: %d %q", dlResp.StatusCode, string(dlBytes))
	}
}

func TestBookAutoImportAndFallback(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	origFn := runLocalBookImportFn
	defer func() { runLocalBookImportFn = origFn }()

	// 1. Auto-import succeeds
	runLocalBookImportFn = func(r string) ImportResult {
		return ImportResult{AutoImported: true, ImportedCount: 1, Detail: `{"ok":true,"imported":1}`}
	}
	res := postMultipartFile(t, ts.URL+"/api/books?target=legado", "demo.epub", []byte("epub-data"))
	if res["ok"] != true || res["autoImported"] != true {
		t.Fatalf("expected autoImported=true, got %v", res)
	}

	// 2. Auto-import falls back gracefully when worker fails / protocol changes
	runLocalBookImportFn = func(r string) ImportResult {
		return ImportResult{
			AutoImported:   false,
			FallbackReason: "自动解析未成功，请在开源阅读手动点击「导入 → USB 导入」",
			Detail:         "worker error: unknown op",
		}
	}
	res2 := postMultipartFile(t, ts.URL+"/api/books?target=legado", "fallback.txt", []byte("txt-data"))
	if res2["ok"] != true || res2["autoImported"] != false || res2["fallbackReason"] == "" {
		t.Fatalf("expected graceful fallback, got %v", res2)
	}
	// File must still exist in inbox/books for manual USB import
	if _, err := os.Stat(filepath.Join(root, "kindle-legado", "inbox", "books", "fallback.txt")); err != nil {
		t.Fatalf("expected fallback.txt to remain in inbox/books: %v", err)
	}

	// 3. Retry endpoint
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/books/import", nil)
	retryResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/books/import: %v", err)
	}
	defer retryResp.Body.Close()
	var retryData map[string]any
	if err := json.NewDecoder(retryResp.Body).Decode(&retryData); err != nil {
		t.Fatalf("decode retry: %v", err)
	}
	if retryData["ok"] != true || retryData["autoImported"] != false {
		t.Fatalf("unexpected retry response: %v", retryData)
	}

	// 4. parseWorkerImportResponse with real kindle-worker schema and regression checks
	if parsed, err := parseWorkerImportResponse([]byte(`{"ok":true,"result":{"added":1,"unchanged":0,"failed":0}}`+"\n"), 1); err != nil || !parsed.AutoImported || parsed.ImportedCount != 1 {
		t.Fatalf("parseWorkerImportResponse result.added=1 failed: %+v err=%v", parsed, err)
	}
	if parsed, err := parseWorkerImportResponse([]byte(`{"ok":true,"result":{"added":0,"unchanged":1,"failed":0}}`+"\n"), 1); err != nil || !parsed.AutoImported || parsed.UnchangedCount != 1 {
		t.Fatalf("parseWorkerImportResponse result.unchanged=1 failed: %+v err=%v", parsed, err)
	}
	if _, err := parseWorkerImportResponse([]byte(`{"ok":true,"result":{"added":0,"unchanged":0,"failed":0}}`+"\n"), 1); err == nil {
		t.Fatalf("expected error when pendingBefore=1 but worker added=0 and unchanged=0")
	}
	if parsed, err := parseWorkerImportResponse([]byte(`{"ok":true,"result":{"added":0,"unchanged":0,"failed":1}}`+"\n"), 1); err == nil || parsed.FailedCount != 1 || !strings.Contains(err.Error(), "开源阅读未返回具体原因") {
		t.Fatalf("expected error with FailedCount=1 and no-detail hint, got %+v err=%v", parsed, err)
	}
	if parsed, err := parseWorkerImportResponse([]byte("{\"ok\":true,\"imported\":2}\n"), 2); err != nil || !parsed.AutoImported || parsed.ImportedCount != 2 {
		t.Fatalf("parseWorkerImportResponse backwards-compat failed: %+v err=%v", parsed, err)
	}
	if _, err := parseWorkerImportResponse([]byte(`{"error":"bad request"}`), 1); err == nil {
		t.Fatalf("expected error from worker error JSON")
	}
}

func TestCleanupImportedInboxBooks(t *testing.T) {
	root := t.TempDir()
	inboxBooksDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(inboxBooksDir, 0o755)
	_ = os.MkdirAll(stateDir, 0o755)

	importedBytes := []byte("imported-epub-bytes")
	sum := sha256.Sum256(importedBytes)
	importedHash := hex.EncodeToString(sum[:])

	_ = os.WriteFile(filepath.Join(inboxBooksDir, "imported.epub"), importedBytes, 0o644)
	_ = os.WriteFile(filepath.Join(inboxBooksDir, "pending.epub"), []byte("still-pending-bytes"), 0o644)

	shelfJSON := `[{"id":"b1","source":"local-book","bookUrl":"local://` + importedHash + `","name":"已导入书","author":"作者"}]`
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644)

	bookDataDir := filepath.Join(root, "kindle-legado", "data", "books", importedHash)
	_ = os.MkdirAll(bookDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(bookDataDir, "book.epub"), importedBytes, 0o644)

	removed := cleanupImportedInboxBooks(root)
	if removed != 1 {
		t.Fatalf("expected 1 removed file, got %d", removed)
	}
	if _, err := os.Stat(filepath.Join(inboxBooksDir, "imported.epub")); !os.IsNotExist(err) {
		t.Fatalf("expected imported.epub to be deleted")
	}
	if _, err := os.Stat(filepath.Join(inboxBooksDir, "pending.epub")); err != nil {
		t.Fatalf("expected pending.epub to be preserved: %v", err)
	}
}

func TestResolveKindleModel(t *testing.T) {
	cases := []struct {
		serial   string
		rawModel string
		screen   string
		wantName string
		wantFam  string
	}{
		{"G001PX1234567890", "MediaTek MT8110", "1236x1648", "Kindle Paperwhite 5 (11代)", "paperwhite"},
		{"G6G3KM1234567890", "MT811 Bellatrix device", "1072x1448", "Kindle 青春版 (2024)", "basic"},
		{"G000WL1234567890", "Freescale i.MX7D", "1264x1680", "Kindle Oasis 3", "oasis"},
		{"G0923L1234567890", "Bellatrix", "1860x2480", "Kindle Scribe", "scribe"},
		{"G003H21234567890", "", "1264x1680", "Kindle Colorsoft", "colorsoft"},
		{"B054123456789012", "", "1072x1448", "Kindle Voyage", "voyage"},
		{"", "Amazon Bellatrix", "1236x1648", "Kindle Paperwhite 5 (11代)", "paperwhite"},
		{"", "Amazon Bellatrix", "1860x2480", "Kindle Scribe", "scribe"},
		{"", "Freescale i.MX6SoloLite", "1072x1448", "Kindle", "generic"},
	}
	for _, tc := range cases {
		got := ResolveKindleModel(tc.serial, tc.rawModel, tc.screen)
		if got.Name != tc.wantName || got.Family != tc.wantFam {
			t.Fatalf("ResolveKindleModel(%q, %q, %q) = %+v, want name=%q family=%q",
				tc.serial, tc.rawModel, tc.screen, got, tc.wantName, tc.wantFam)
		}
	}
}

func TestShelfRenameAPI(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	bookHash := "hash001"
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", bookHash)
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)

	shelfJSON := `[{"id":"b1","source":"local-book","bookUrl":"local://hash001","name":"旧书名","author":"作者A","lastOpened":9,"customExtra":"keep-me"}]`
	shelfPath := filepath.Join(stateDir, "kindle-shelf.json")
	_ = os.WriteFile(shelfPath, []byte(shelfJSON), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "book.epub"), []byte("epub-bytes"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Conflict when kindle-legado is running
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	reqRun, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/shelf", bytes.NewBufferString(`{"id":"b1","name":"新书名"}`))
	respRun, err := http.DefaultClient.Do(reqRun)
	if err != nil {
		t.Fatalf("PATCH while running: %v", err)
	}
	respRun.Body.Close()
	if respRun.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when running, got %d", respRun.StatusCode)
	}
	isLegadoRunningFn = origRunning

	// 2. Empty name -> 400
	reqEmpty, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/shelf", bytes.NewBufferString(`{"id":"b1","name":"   "}`))
	respEmpty, _ := http.DefaultClient.Do(reqEmpty)
	respEmpty.Body.Close()
	if respEmpty.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 BadRequest on empty name, got %d", respEmpty.StatusCode)
	}

	// 3. Unknown id -> 404
	reqMiss, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/shelf", bytes.NewBufferString(`{"id":"nope","name":"新书名"}`))
	respMiss, _ := http.DefaultClient.Do(reqMiss)
	respMiss.Body.Close()
	if respMiss.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 NotFound on missing id, got %d", respMiss.StatusCode)
	}

	// 4. Valid rename + author update preserves unknown fields and updates download filename
	reqOK, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/shelf", bytes.NewBufferString(`{"id":"b1","name":"新书名《修订版》","author":"新作者B"}`))
	respOK, err := http.DefaultClient.Do(reqOK)
	if err != nil {
		t.Fatalf("PATCH rename: %v", err)
	}
	var patchRes struct {
		OK   bool      `json:"ok"`
		Book ShelfBook `json:"book"`
	}
	_ = json.NewDecoder(respOK.Body).Decode(&patchRes)
	respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK || !patchRes.OK || patchRes.Book.Name != "新书名《修订版》" || patchRes.Book.Author != "新作者B" {
		t.Fatalf("unexpected PATCH response: status=%d body=%+v", respOK.StatusCode, patchRes)
	}

	rawAfter, _ := os.ReadFile(shelfPath)
	if !bytes.Contains(rawAfter, []byte(`"customExtra": "keep-me"`)) {
		t.Fatalf("expected unknown field customExtra to be preserved: %s", string(rawAfter))
	}

	dlResp, err := http.Get(ts.URL + "/api/shelf/download?id=b1")
	if err != nil {
		t.Fatalf("GET shelf download: %v", err)
	}
	cd := dlResp.Header.Get("Content-Disposition")
	dlResp.Body.Close()
	if !bytes.Contains([]byte(cd), []byte("新书名《修订版》.epub")) && !bytes.Contains([]byte(cd), []byte("%E6%96%B0%E4%B9%A6%E5%90%8D")) {
		t.Fatalf("expected Content-Disposition to reflect renamed book, got %q", cd)
	}
}

func TestSourcesPatchEnabledAPI(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	initial := `[{"bookSourceUrl":"https://a.example","bookSourceName":"A1","bookSourceGroup":"正版","bookSourceComment":"稳定可用","enabled":true,"customKey":42}]`
	_ = postMultipartFile(t, ts.URL+"/api/sources?mode=replace", "s.json", []byte(initial))

	// Check comment returned in GET /api/sources
	getResp, err := http.Get(ts.URL + "/api/sources")
	if err != nil {
		t.Fatalf("GET /api/sources: %v", err)
	}
	var srcList struct {
		Items []SourceSummary `json:"items"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&srcList)
	getResp.Body.Close()
	if len(srcList.Items) != 1 || srcList.Items[0].Comment != "稳定可用" || !srcList.Items[0].Enabled {
		t.Fatalf("unexpected source summary: %+v", srcList.Items)
	}

	// Disable via PATCH
	reqPatch, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/sources", bytes.NewBufferString(`{"url":"https://a.example","enabled":false}`))
	patchResp, err := http.DefaultClient.Do(reqPatch)
	if err != nil {
		t.Fatalf("PATCH /api/sources: %v", err)
	}
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 PATCH /api/sources, got %d", patchResp.StatusCode)
	}

	rawBytes, _ := os.ReadFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json"))
	if !bytes.Contains(rawBytes, []byte(`"customKey": 42`)) || !bytes.Contains(rawBytes, []byte(`"enabled": false`)) {
		t.Fatalf("expected enabled=false and customKey preserved: %s", string(rawBytes))
	}
}

func TestStatusRecentBookAndUsage(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[{"id":"old","name":"旧书","lastOpened":10},{"id":"top","name":"最近书","lastOpened":99}]`), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	defer resp.Body.Close()
	var st StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.RecentBook == nil || st.RecentBook.ID != "top" || st.ModelFamily == "" {
		t.Fatalf("unexpected status recent/usage/family: %+v", st)
	}
}

func TestStatusAndPeerRecentBookIgnoresPinAndSortOrder(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"alpha","name":"AAA","lastOpened":10},
		{"id":"pinned","name":"BBB","lastOpened":20},
		{"id":"manual","name":"CCC","lastOpened":30},
		{"id":"latest","name":"ZZZ","lastOpened":99}
	]`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf-groups.json"), []byte(`{
		"groups":[],
		"pins":["pinned"]
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-manual-order.json"), []byte(`["manual","alpha","pinned","latest"]`), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	for _, mode := range []string{"recent", "title", "manual"} {
		if err := os.WriteFile(filepath.Join(stateDir, "shelf-order"), []byte(mode+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		app.invalidateStatusCache()
		resp, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatalf("GET /api/status (%s): %v", mode, err)
		}
		var st StatusResponse
		err = json.NewDecoder(resp.Body).Decode(&st)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("decode status (%s): %v", mode, err)
		}
		if st.RecentBook == nil || st.RecentBook.ID != "latest" {
			t.Fatalf("mode %s: expected status recentBook=latest, got %+v", mode, st.RecentBook)
		}
		peer := app.snapshotPeerSummary(false)
		if peer.RecentBook == nil || peer.RecentBook.ID != "latest" {
			t.Fatalf("mode %s: expected peer recentBook=latest, got %+v", mode, peer.RecentBook)
		}
	}
}

func postMultipartFile(t *testing.T, url, filename string, data []byte) map[string]any {
	t.Helper()
	resp := postRawMultipart(t, url, filename, data)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s failed (%d): %s", url, resp.StatusCode, string(b))
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal %s: %v", string(b), err)
	}
	return out
}

func postRawMultipart(t *testing.T, url, filename string, data []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatalf("Write form data: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("Close multipart writer: %v", err)
	}
	resp, err := http.Post(url, mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatalf("http.Post %s: %v", url, err)
	}
	return resp
}

func TestFontFilePreviewAPI(t *testing.T) {
	root := t.TempDir()
	fontsDir := filepath.Join(root, "fonts")
	_ = os.MkdirAll(fontsDir, 0o755)
	_ = os.WriteFile(filepath.Join(fontsDir, "MyFont.ttf"), []byte("ttf-font-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(fontsDir, "NotFont.txt"), []byte("secret"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/fonts/file?name=MyFont.ttf")
	if err != nil {
		t.Fatalf("GET /api/fonts/file: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "ttf-font-bytes" || resp.Header.Get("Content-Type") != "font/ttf" {
		t.Fatalf("unexpected font file response: status=%d ct=%q body=%q", resp.StatusCode, resp.Header.Get("Content-Type"), string(body))
	}

	badResp, err := http.Get(ts.URL + "/api/fonts/file?name=NotFont.txt")
	if err != nil {
		t.Fatalf("GET /api/fonts/file invalid ext: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-font file, got %d", badResp.StatusCode)
	}
}

func buildTestSelfUpdateZip(t *testing.T, includeStart, validARM bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	binData := make([]byte, 32)
	if validARM {
		binData[0], binData[1], binData[2], binData[3] = 0x7F, 'E', 'L', 'F'
		binData[4] = 1
		binary.LittleEndian.PutUint16(binData[18:20], 40)
	} else {
		copy(binData, []byte("not-arm-elf-data-placeholder"))
	}

	w1, _ := zw.Create("legado-box/bin/legado-box")
	_, _ = w1.Write(binData)

	if includeStart {
		w2, _ := zw.Create("legado-box/start.sh")
		_, _ = w2.Write([]byte("#!/bin/sh\necho new-start\n"))
	}
	w3, _ := zw.Create("documents/LegadoBox.sh")
	_, _ = w3.Write([]byte("#!/bin/sh\necho new-doc\n"))

	_ = zw.Close()
	return buf.Bytes()
}

func TestSelfUpdateCheckAndApply(t *testing.T) {
	if compareSemver("2.0.0", "2.1.0") >= 0 || compareSemver("v2.1.0", "2.1.0") != 0 || compareSemver("2.2.0", "2.1.9") <= 0 {
		t.Fatalf("compareSemver logic failed")
	}

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "legado-box", "bin"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "legado-box", "bin", "legado-box"), []byte("old-bin"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "legado-box", "start.sh"), []byte("old-start"), 0o755)

	goodZip := buildTestSelfUpdateZip(t, true, true)
	goodSha := ComputeSha256Hex(goodZip)
	badArchZip := buildTestSelfUpdateZip(t, true, false)
	missingStartZip := buildTestSelfUpdateZip(t, false, true)

	var mockSrv *httptest.Server
	mockSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + SelfUpdateRepo + "/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"tag_name":"v9.9.9",
				"body":"1. 修复若干问题",
				"published_at":"2026-12-05T12:00:00Z",
				"html_url":"https://github.com/` + SelfUpdateRepo + `/releases/tag/v9.9.9",
				"assets":[{
					"name":"legado-box-kindle-v9.9.9.zip",
					"size":` + strconv.Itoa(len(goodZip)) + `,
					"browser_download_url":"` + mockSrv.URL + `/dl/legado-box-kindle-v9.9.9.zip",
					"digest":"sha256:` + goodSha + `"
				}]
			}`))
		case "/dl/legado-box-kindle-v9.9.9.zip":
			_, _ = w.Write(goodZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()

	origAPI := selfUpdateAPIBase
	origGH := selfUpdateGitHubBase
	origProxies := selfUpdateProxyPrefixes
	origRestart := restartSelfFn
	defer func() {
		selfUpdateAPIBase = origAPI
		selfUpdateGitHubBase = origGH
		selfUpdateProxyPrefixes = origProxies
		restartSelfFn = origRestart
	}()

	selfUpdateAPIBase = mockSrv.URL
	selfUpdateGitHubBase = mockSrv.URL
	selfUpdateProxyPrefixes = nil
	restarted := make(chan string, 1)
	restartSelfFn = func(_ string, mode string) error {
		restarted <- mode
		return nil
	}

	app := newTestAppNoPin(root, 9527, "daemon", "Kindle", 0)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Check remote update
	chkResp, err := http.Get(ts.URL + "/api/self-update/check")
	if err != nil {
		t.Fatalf("GET /api/self-update/check: %v", err)
	}
	var chk SelfUpdateCheckResult
	_ = json.NewDecoder(chkResp.Body).Decode(&chk)
	chkResp.Body.Close()
	if !chk.OK || !chk.HasUpdate || chk.LatestVersion != "9.9.9" || chk.ExpectedSha256 != goodSha {
		t.Fatalf("unexpected self-update check: %+v", chk)
	}

	// 2. Reject invalid ARM binary & missing start.sh on upload
	badResp1 := postRawMultipart(t, ts.URL+"/api/self-update", "bad.zip", badArchZip)
	badResp1.Body.Close()
	if badResp1.StatusCode == http.StatusOK {
		t.Fatalf("expected non-ARM binary zip to be rejected")
	}
	badResp2 := postRawMultipart(t, ts.URL+"/api/self-update", "miss.zip", missingStartZip)
	badResp2.Body.Close()
	if badResp2.StatusCode == http.StatusOK {
		t.Fatalf("expected missing start.sh zip to be rejected")
	}

	// 3. Apply remote update via /api/self-update/remote
	remResp, err := http.Post(ts.URL+"/api/self-update/remote", "application/json", bytes.NewBufferString(`{}`))
	if err != nil {
		t.Fatalf("POST /api/self-update/remote: %v", err)
	}
	var upRes SelfUpdateResult
	_ = json.NewDecoder(remResp.Body).Decode(&upRes)
	remResp.Body.Close()
	if remResp.StatusCode != http.StatusOK || !upRes.OK || !upRes.Restarting {
		t.Fatalf("unexpected remote self-update result: status=%d res=%+v", remResp.StatusCode, upRes)
	}

	if b, err := os.ReadFile(filepath.Join(root, "legado-box", "bin", "legado-box.bak")); err != nil || string(b) != "old-bin" {
		t.Fatalf("expected backup legado-box.bak with old-bin: err=%v", err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "legado-box", "start.sh")); err != nil || !bytes.Contains(b, []byte("new-start")) {
		t.Fatalf("expected updated start.sh: err=%v body=%q", err, string(b))
	}

	select {
	case m := <-restarted:
		if m != "daemon" {
			t.Fatalf("expected restart with mode=daemon, got %q", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("expected restartSelfFn to be called")
	}
}

func TestReadingTime(t *testing.T) {
	now := time.Date(2026, 12, 5, 22, 10, 0, 0, time.Local)

	// 1. Missing file
	missingRoot := t.TempDir()
	rtMissing := ReadLegadoReadingTime(missingRoot, now)
	if rtMissing.HasData || rtMissing.TodaySec != 0 || rtMissing.TotalSec != 0 {
		t.Fatalf("expected empty reading time when file missing, got %+v", rtMissing)
	}

	// 2. Same day equal
	rtEq := parseReadingTimeBytes([]byte("20261205 1664 1664\n"), now)
	if !rtEq.HasData || rtEq.Date != "20261205" || rtEq.TodaySec != 1664 || rtEq.TotalSec != 1664 {
		t.Fatalf("unexpected equal reading time: %+v", rtEq)
	}

	// 3. Same day ascending and reversed (order-independent min/max)
	rtAsc := parseReadingTimeBytes([]byte("20261205 900 5400"), now)
	if !rtAsc.HasData || rtAsc.TodaySec != 900 || rtAsc.TotalSec != 5400 {
		t.Fatalf("unexpected ascending reading time: %+v", rtAsc)
	}
	rtRev := parseReadingTimeBytes([]byte("20261205 5400 900"), now)
	if !rtRev.HasData || rtRev.TodaySec != 900 || rtRev.TotalSec != 5400 {
		t.Fatalf("unexpected reversed reading time: %+v", rtRev)
	}

	// 4. Previous day resets todaySec to 0 while keeping totalSec
	rtPrev := parseReadingTimeBytes([]byte("20261204 900 5400"), now)
	if !rtPrev.HasData || rtPrev.Date != "20261204" || rtPrev.TodaySec != 0 || rtPrev.TotalSec != 5400 {
		t.Fatalf("unexpected previous-day reading time: %+v", rtPrev)
	}

	// 5. UTF-8 BOM & malformed/negative inputs
	rtBom := parseReadingTimeBytes([]byte("\xEF\xBB\xBF20261205 600 1200\n"), now)
	if !rtBom.HasData || rtBom.TodaySec != 600 || rtBom.TotalSec != 1200 {
		t.Fatalf("unexpected BOM reading time: %+v", rtBom)
	}
	for _, bad := range []string{"bad data", "20261205 -1 10", "2026125 10 20", "20261205"} {
		if got := parseReadingTimeBytes([]byte(bad), now); got.HasData {
			t.Fatalf("expected malformed input %q to return HasData=false, got %+v", bad, got)
		}
	}

	// 6. End-to-end GET /api/status
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir source-state: %v", err)
	}
	todayStr := time.Now().Format("20060102")
	if err := os.WriteFile(filepath.Join(stateDir, "reading-time"), []byte(todayStr+" 1200 3600\n"), 0o644); err != nil {
		t.Fatalf("write reading-time: %v", err)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	defer resp.Body.Close()
	var st StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatalf("decode /api/status: %v", err)
	}
	if !st.ReadingTime.HasData || st.ReadingTime.TodaySec != 1200 || st.ReadingTime.TotalSec != 3600 || st.ReadingTime.Date != todayStr {
		t.Fatalf("unexpected /api/status readingTime: %+v", st.ReadingTime)
	}

	// 7. reading-time-v2 unit cases (with years/books sections, BOM, and malformed input)
	v2Today := "1 1678\n20261204 1000\n20261205 678\nyears\n2026 1678\nbooks\nbook1 678 \"书名\"\t20261205:678\n"
	rtV2 := parseReadingTimeV2Bytes([]byte("\xEF\xBB\xBF"+v2Today), now)
	if !rtV2.HasData || rtV2.Date != "20261205" || rtV2.TodaySec != 678 || rtV2.TotalSec != 1678 {
		t.Fatalf("unexpected reading-time-v2 today result: %+v", rtV2)
	}
	v2Prev := parseReadingTimeV2Bytes([]byte("1 1678\n20261203 1000\n20261204 678\nyears\n2026 1678\n"), now)
	if !v2Prev.HasData || v2Prev.Date != "20261204" || v2Prev.TodaySec != 0 || v2Prev.TotalSec != 1678 {
		t.Fatalf("unexpected reading-time-v2 prev-day result: %+v", v2Prev)
	}
	for _, bad := range []string{"", "1\n20261205 10", "0 100", "1 -5"} {
		if got := parseReadingTimeV2Bytes([]byte(bad), now); got.HasData {
			t.Fatalf("expected malformed v2 input %q to return HasData=false, got %+v", bad, got)
		}
	}

	// 8. End-to-end GET /api/status picks up reading-time-v2 and invalidates status cache
	v2Payload := "1 5400\n" + todayStr + " 450\nyears\n" + todayStr[:4] + " 5400\nbooks\n"
	if err := os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(v2Payload), 0o644); err != nil {
		t.Fatalf("write reading-time-v2: %v", err)
	}
	resp2, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status v2: %v", err)
	}
	defer resp2.Body.Close()
	var st2 StatusResponse
	if err := json.NewDecoder(resp2.Body).Decode(&st2); err != nil {
		t.Fatalf("decode /api/status v2: %v", err)
	}
	if !st2.ReadingTime.HasData || st2.ReadingTime.TodaySec != 450 || st2.ReadingTime.TotalSec != 5400 || st2.ReadingTime.Date != todayStr {
		t.Fatalf("expected /api/status to prefer reading-time-v2, got %+v", st2.ReadingTime)
	}
}

type syntheticNameEntry struct {
	pid, eid, lid, nid uint16
	text               string
}

func buildSyntheticTTFWithNames(entries []syntheticNameEntry) []byte {
	var strBuf bytes.Buffer
	type recMeta struct {
		pid, eid, lid, nid uint16
		ln, off            uint16
	}
	recs := make([]recMeta, 0, len(entries))
	for _, e := range entries {
		off := uint16(strBuf.Len())
		var raw []byte
		if e.pid == 3 || e.pid == 0 {
			for _, r := range []rune(e.text) {
				var b [2]byte
				binary.BigEndian.PutUint16(b[:], uint16(r))
				raw = append(raw, b[:]...)
			}
		} else {
			raw = []byte(e.text)
		}
		strBuf.Write(raw)
		recs = append(recs, recMeta{
			pid: e.pid, eid: e.eid, lid: e.lid, nid: e.nid,
			ln: uint16(len(raw)), off: off,
		})
	}

	strOffset := uint16(6 + len(recs)*12)
	var nameTbl bytes.Buffer
	var tblHdr [6]byte
	binary.BigEndian.PutUint16(tblHdr[0:2], 0)
	binary.BigEndian.PutUint16(tblHdr[2:4], uint16(len(recs)))
	binary.BigEndian.PutUint16(tblHdr[4:6], strOffset)
	nameTbl.Write(tblHdr[:])
	for _, r := range recs {
		var rec [12]byte
		binary.BigEndian.PutUint16(rec[0:2], r.pid)
		binary.BigEndian.PutUint16(rec[2:4], r.eid)
		binary.BigEndian.PutUint16(rec[4:6], r.lid)
		binary.BigEndian.PutUint16(rec[6:8], r.nid)
		binary.BigEndian.PutUint16(rec[8:10], r.ln)
		binary.BigEndian.PutUint16(rec[10:12], r.off)
		nameTbl.Write(rec[:])
	}
	nameTbl.Write(strBuf.Bytes())

	var out bytes.Buffer
	var sfntHdr [12]byte
	binary.BigEndian.PutUint32(sfntHdr[0:4], 0x00010000)
	binary.BigEndian.PutUint16(sfntHdr[4:6], 1)
	out.Write(sfntHdr[:])

	var dir [16]byte
	copy(dir[0:4], "name")
	binary.BigEndian.PutUint32(dir[8:12], 12+16)
	binary.BigEndian.PutUint32(dir[12:16], uint32(nameTbl.Len()))
	out.Write(dir[:])
	out.Write(nameTbl.Bytes())
	return out.Bytes()
}

func TestFontDisplayNameParsing(t *testing.T) {
	root := t.TempDir()
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatalf("mkdir fonts: %v", err)
	}

	// 1. Simplified Chinese + English -> Simplified Chinese
	zhBytes := buildSyntheticTTFWithNames([]syntheticNameEntry{
		{pid: 3, eid: 1, lid: 0x0409, nid: 1, text: "LXGW WenKai"},
		{pid: 3, eid: 1, lid: 0x0804, nid: 1, text: "霞鹜文楷"},
	})
	zhPath := filepath.Join(fontsDir, "LXGWWenKai-Regular.ttf")
	if err := os.WriteFile(zhPath, zhBytes, 0o644); err != nil {
		t.Fatalf("write zh font: %v", err)
	}

	// 2. English only with Regular suffix trimmed
	enBytes := buildSyntheticTTFWithNames([]syntheticNameEntry{
		{pid: 3, eid: 1, lid: 0x0409, nid: 1, text: "Noto Emoji"},
		{pid: 3, eid: 1, lid: 0x0409, nid: 4, text: "Noto Emoji Regular"},
	})
	enPath := filepath.Join(fontsDir, "NotoEmoji.ttf")
	if err := os.WriteFile(enPath, enBytes, 0o644); err != nil {
		t.Fatalf("write en font: %v", err)
	}

	// 3. Traditional Chinese + English -> Traditional Chinese
	twBytes := buildSyntheticTTFWithNames([]syntheticNameEntry{
		{pid: 3, eid: 1, lid: 0x0409, nid: 1, text: "Source Han Serif"},
		{pid: 3, eid: 1, lid: 0x0404, nid: 1, text: "思源宋體"},
	})
	twPath := filepath.Join(fontsDir, "SourceHanSerifTC.otf")
	if err := os.WriteFile(twPath, twBytes, 0o644); err != nil {
		t.Fatalf("write tw font: %v", err)
	}

	// 4. Invalid TTF falls back to filename without extension
	badPath := filepath.Join(fontsDir, "CustomFont.ttf")
	if err := os.WriteFile(badPath, []byte("not-a-ttf"), 0o644); err != nil {
		t.Fatalf("write bad font: %v", err)
	}

	if got := ReadFontDisplayName(zhPath, "LXGWWenKai-Regular.ttf", int64(len(zhBytes)), 1); got != "霞鹜文楷" {
		t.Fatalf("expected 霞鹜文楷, got %q", got)
	}
	if got := ReadFontDisplayName(enPath, "NotoEmoji.ttf", int64(len(enBytes)), 1); got != "Noto Emoji" {
		t.Fatalf("expected Noto Emoji, got %q", got)
	}
	if got := ReadFontDisplayName(twPath, "SourceHanSerifTC.otf", int64(len(twBytes)), 1); got != "思源宋體" {
		t.Fatalf("expected 思源宋體, got %q", got)
	}
	if got := ReadFontDisplayName(badPath, "CustomFont.ttf", 9, 1); got != "CustomFont" {
		t.Fatalf("expected CustomFont fallback, got %q", got)
	}

	// 5. End-to-end GET /api/fonts
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/fonts")
	if err != nil {
		t.Fatalf("GET /api/fonts: %v", err)
	}
	defer resp.Body.Close()
	var listRes struct {
		OK    bool        `json:"ok"`
		Items []FileEntry `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listRes); err != nil {
		t.Fatalf("decode /api/fonts: %v", err)
	}
	gotByFile := map[string]string{}
	for _, it := range listRes.Items {
		gotByFile[it.Name] = it.DisplayName
	}
	if gotByFile["LXGWWenKai-Regular.ttf"] != "霞鹜文楷" || gotByFile["NotoEmoji.ttf"] != "Noto Emoji" || gotByFile["SourceHanSerifTC.otf"] != "思源宋體" || gotByFile["CustomFont.ttf"] != "CustomFont" {
		t.Fatalf("unexpected /api/fonts displayNames: %+v", gotByFile)
	}
}

func TestShelfCoverUploadAndDelete(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bookDir := filepath.Join(root, "kindle-legado", "data", "books", "hash1")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(bookDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
  {
    "id": "b1",
    "source": "local-book",
    "bookUrl": "local://hash1",
    "name": "测试书籍",
    "author": "测试作者",
    "lastOpened": 5,
    "extraKeep": "keep-me"
  }
]`), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"context":"hello"}`), 0o644)
	_ = os.WriteFile(filepath.Join(bookDir, "book.epub"), []byte("epub"), 0o644)

	origRunning := isLegadoRunningFn
	defer func() { isLegadoRunningFn = origRunning }()

	running := false
	isLegadoRunningFn = func() bool { return running }

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Upload JPEG cover
	fakeJPG := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	upRes := postMultipartFile(t, ts.URL+"/api/shelf/cover?id=b1", "cover.jpg", fakeJPG)
	if upRes["ok"] != true {
		t.Fatalf("expected cover upload ok, got %v", upRes)
	}
	bookMap := upRes["book"].(map[string]any)
	coverName, _ := bookMap["coverFile"].(string)
	jpgPattern := regexp.MustCompile(`^[0-9a-f]{32}\.jpg$`)
	if !jpgPattern.MatchString(coverName) || len(coverName) != 36 || bookMap["hasCover"] != true {
		t.Fatalf("expected 32-hex .jpg coverFile (len 36) and hasCover=true, got %+v", bookMap)
	}
	coverPath := filepath.Join(stateDir, "reader", "cache", "covers", coverName)
	if b, err := os.ReadFile(coverPath); err != nil || !bytes.Equal(b, fakeJPG) {
		t.Fatalf("cover file mismatch: err=%v", err)
	}
	rawShelf, _ := os.ReadFile(filepath.Join(stateDir, "kindle-shelf.json"))
	if !bytes.Contains(rawShelf, []byte(`"extraKeep": "keep-me"`)) {
		t.Fatalf("expected unknown field preserved, got %s", string(rawShelf))
	}

	// 1b. Replace with PNG cover and verify old cover cleanup
	fakePNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0x00}
	upPngRes := postMultipartFile(t, ts.URL+"/api/shelf/cover?id=b1", "cover.png", fakePNG)
	if upPngRes["ok"] != true {
		t.Fatalf("expected PNG cover upload ok, got %v", upPngRes)
	}
	pngBookMap := upPngRes["book"].(map[string]any)
	pngCoverName, _ := pngBookMap["coverFile"].(string)
	pngPattern := regexp.MustCompile(`^[0-9a-f]{32}\.png$`)
	if !pngPattern.MatchString(pngCoverName) || len(pngCoverName) != 36 || pngCoverName == coverName {
		t.Fatalf("expected new 32-hex .png coverFile (len 36), got %+v", pngBookMap)
	}
	pngCoverPath := filepath.Join(stateDir, "reader", "cache", "covers", pngCoverName)
	if b, err := os.ReadFile(pngCoverPath); err != nil || !bytes.Equal(b, fakePNG) {
		t.Fatalf("png cover file mismatch: err=%v", err)
	}
	if fileExists(coverPath) {
		t.Fatalf("expected previous cover %s to be cleaned up", coverPath)
	}
	coverPath = pngCoverPath

	// 1c. Reject WebP cover with 400 Bad Request
	fakeWebP := []byte("RIFF\x00\x00\x00\x00WEBP")
	webpResp := postRawMultipart(t, ts.URL+"/api/shelf/cover?id=b1", "cover.webp", fakeWebP)
	webpResp.Body.Close()
	if webpResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting WebP cover, got %d", webpResp.StatusCode)
	}

	// 2. Block when Legado is running
	running = true
	lockCoverResp := postRawMultipart(t, ts.URL+"/api/shelf/cover?id=b1", "cover2.jpg", fakeJPG)
	lockCoverResp.Body.Close()
	if lockCoverResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on cover upload while running, got %d", lockCoverResp.StatusCode)
	}
	lockDelReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/shelf?id=b1", nil)
	lockDelResp, _ := http.DefaultClient.Do(lockDelReq)
	lockDelResp.Body.Close()
	if lockDelResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on shelf delete while running, got %d", lockDelResp.StatusCode)
	}

	// 3. Default delete removes from shelf while preserving progress/bookDir/cover; purge=1 removes all
	running = false
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/shelf?id=b1", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE /api/shelf: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting shelf book, got %d", delResp.StatusCode)
	}
	afterShelf, _ := os.ReadFile(filepath.Join(stateDir, "kindle-shelf.json"))
	if string(bytes.TrimSpace(afterShelf)) != "[]" {
		t.Fatalf("expected empty JSON array [], got %q", string(afterShelf))
	}
	if !fileExists(filepath.Join(progDir, "b1.json")) || !dirExists(bookDir) || !fileExists(coverPath) {
		t.Fatalf("expected default shelf removal to preserve progress, bookDir, and cover")
	}

	// Re-add b1 and test purge=1 cleanup
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[{"id":"b1","name":"测试书","author":"作者A","source":"local-book","bookUrl":"local://hash1","coverFile":"`+pngCoverName+`","lastOpened":10}]`), 0o644)
	purgeReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/shelf?id=b1&purge=1", nil)
	purgeResp, err := http.DefaultClient.Do(purgeReq)
	if err != nil {
		t.Fatalf("DELETE /api/shelf?purge=1: %v", err)
	}
	purgeResp.Body.Close()
	if purgeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 purging shelf book, got %d", purgeResp.StatusCode)
	}
	if fileExists(filepath.Join(progDir, "b1.json")) || dirExists(bookDir) || fileExists(coverPath) {
		t.Fatalf("expected orphaned progress, bookDir, and custom cover to be cleaned up with purge=1")
	}
}

func TestSourcesJSONURLAndBatch(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"bookSourceUrl":"https://r1.example","bookSourceName":"R1","bookSourceGroup":"分组B","enabled":true},
			{"bookSourceUrl":"https://r2.example","bookSourceName":"R2","bookSourceGroup":"分组B","enabled":true}
		]`))
	}))
	defer remoteSrv.Close()

	// 1. Raw JSON paste import (replace)
	r1, err := http.Post(ts.URL+"/api/sources", "application/json", bytes.NewBufferString(`{"mode":"replace","rawJson":"[{\"bookSourceUrl\":\"https://p1.example\",\"bookSourceName\":\"P1\",\"enabled\":true}]"}`))
	if err != nil {
		t.Fatalf("POST rawJson: %v", err)
	}
	var res1 map[string]any
	_ = json.NewDecoder(r1.Body).Decode(&res1)
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK || res1["total"] != float64(1) {
		t.Fatalf("unexpected rawJson import response: status=%d res=%+v", r1.StatusCode, res1)
	}

	// 2. Remote URL import (merge)
	r2, err := http.Post(ts.URL+"/api/sources", "application/json", bytes.NewBufferString(`{"mode":"merge","url":"`+remoteSrv.URL+`/s.json"}`))
	if err != nil {
		t.Fatalf("POST url: %v", err)
	}
	var res2 map[string]any
	_ = json.NewDecoder(r2.Body).Decode(&res2)
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK || res2["total"] != float64(3) || res2["added"] != float64(2) {
		t.Fatalf("unexpected url import response: status=%d res=%+v", r2.StatusCode, res2)
	}

	// 3. Batch disable [1, 2]
	b1, err := http.Post(ts.URL+"/api/sources/batch", "application/json", bytes.NewBufferString(`{"action":"disable","indices":[1,2]}`))
	if err != nil {
		t.Fatalf("POST batch disable: %v", err)
	}
	var bres1 map[string]any
	_ = json.NewDecoder(b1.Body).Decode(&bres1)
	b1.Body.Close()
	if b1.StatusCode != http.StatusOK || bres1["affected"] != float64(2) {
		t.Fatalf("unexpected batch disable: %+v", bres1)
	}

	items := listSourceSummaries(filepath.Join(root, "kindle-legado", "inbox", "sources.json"))
	if len(items) != 3 || !items[0].Enabled || items[1].Enabled || items[2].Enabled {
		t.Fatalf("expected item 0 enabled and items 1..2 disabled: %+v", items)
	}

	// 4. Batch enable [1]
	b2, err := http.Post(ts.URL+"/api/sources/batch", "application/json", bytes.NewBufferString(`{"action":"enable","indices":[1]}`))
	if err != nil {
		t.Fatalf("POST batch enable: %v", err)
	}
	b2.Body.Close()
	items = listSourceSummaries(filepath.Join(root, "kindle-legado", "inbox", "sources.json"))
	if !items[1].Enabled || items[2].Enabled {
		t.Fatalf("expected item 1 re-enabled and item 2 still disabled: %+v", items)
	}

	// 5. Batch delete is disabled (400) and preserves inbox/sources.json
	b3, err := http.Post(ts.URL+"/api/sources/batch", "application/json", bytes.NewBufferString(`{"action":"delete","indices":[0,2]}`))
	if err != nil {
		t.Fatalf("POST batch delete: %v", err)
	}
	var bres3 map[string]any
	_ = json.NewDecoder(b3.Body).Decode(&bres3)
	b3.Body.Close()
	if b3.StatusCode != http.StatusBadRequest || bres3["ok"] != false {
		t.Fatalf("expected 400 on batch delete, got status=%d res=%+v", b3.StatusCode, bres3)
	}
	items = listSourceSummaries(filepath.Join(root, "kindle-legado", "inbox", "sources.json"))
	if len(items) != 3 {
		t.Fatalf("expected all 3 sources preserved, got %+v", items)
	}
}

func TestWallpaperActiveDetection(t *testing.T) {
	root := t.TempDir()
	wpDir := filepath.Join(root, "kindle-legado", "inbox", "wallpapers")
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(wpDir, 0o755)
	_ = os.MkdirAll(stateDir, 0o755)

	_ = os.WriteFile(filepath.Join(wpDir, "a.jpg"), []byte("a"), 0o644)
	_ = os.WriteFile(filepath.Join(wpDir, "b.png"), []byte("b"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "sleep-wallpaper"), []byte("custom:b.png\n"), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	r1, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET /api/wallpapers: %v", err)
	}
	var res1 struct {
		OK         bool        `json:"ok"`
		ActiveName string      `json:"activeName"`
		Items      []FileEntry `json:"items"`
	}
	_ = json.NewDecoder(r1.Body).Decode(&res1)
	r1.Body.Close()
	if res1.ActiveName != "b.png" {
		t.Fatalf("expected activeName b.png, got %q", res1.ActiveName)
	}
	activeCount := 0
	for _, it := range res1.Items {
		if it.Active && it.Name == "b.png" {
			activeCount++
		}
		if it.Active && it.Name == "a.jpg" {
			t.Fatalf("a.jpg should not be active")
		}
	}
	if activeCount != 1 {
		t.Fatalf("expected 1 active wallpaper, got %d (%+v)", activeCount, res1.Items)
	}

	// System wallpaper -> none active
	_ = os.WriteFile(filepath.Join(stateDir, "sleep-wallpaper"), []byte("system:default\n"), 0o644)
	r2, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET /api/wallpapers 2: %v", err)
	}
	var res2 struct {
		ActiveName string      `json:"activeName"`
		Items      []FileEntry `json:"items"`
	}
	_ = json.NewDecoder(r2.Body).Decode(&res2)
	r2.Body.Close()
	if res2.ActiveName != "" {
		t.Fatalf("expected empty activeName for system wallpaper, got %q", res2.ActiveName)
	}
	for _, it := range res2.Items {
		if it.Active {
			t.Fatalf("expected no active wallpaper for system mode, got %+v", it)
		}
	}

	// Real Kindle two-line v2 custom wallpaper format ("v2 2 1\na.jpg\n")
	_ = os.WriteFile(filepath.Join(stateDir, "sleep-wallpaper"), []byte("v2 2 1\na.jpg\n"), 0o644)
	r3, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET /api/wallpapers 3: %v", err)
	}
	var res3 struct {
		ActiveName string      `json:"activeName"`
		Items      []FileEntry `json:"items"`
	}
	_ = json.NewDecoder(r3.Body).Decode(&res3)
	r3.Body.Close()
	if res3.ActiveName != "a.jpg" {
		t.Fatalf("expected activeName a.jpg for v2 format, got %q", res3.ActiveName)
	}
	aActive := false
	for _, it := range res3.Items {
		if it.Name == "a.jpg" && it.Active {
			aActive = true
		}
		if it.Name == "b.png" && it.Active {
			t.Fatalf("b.png should not be active")
		}
	}
	if !aActive {
		t.Fatalf("expected a.jpg marked active: %+v", res3.Items)
	}

	// Two-line v2 system mode ("v2 1 1\nbg_ss05.png\n") -> none active
	_ = os.WriteFile(filepath.Join(stateDir, "sleep-wallpaper"), []byte("v2 1 1\nbg_ss05.png\n"), 0o644)
	r4, err := http.Get(ts.URL + "/api/wallpapers")
	if err != nil {
		t.Fatalf("GET /api/wallpapers 4: %v", err)
	}
	var res4 struct {
		ActiveName string      `json:"activeName"`
		Items      []FileEntry `json:"items"`
	}
	_ = json.NewDecoder(r4.Body).Decode(&res4)
	r4.Body.Close()
	if res4.ActiveName != "" {
		t.Fatalf("expected empty activeName for v2 system mode, got %q", res4.ActiveName)
	}
}

func TestShelfFinishedDetection(t *testing.T) {
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(tmp, "kindle-legado", "data", "progress")
	bookDir := filepath.Join(tmp, "kindle-legado", "data", "books", "hashlocal1")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(progDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bookDir, 0o755); err != nil {
		t.Fatal(err)
	}

	shelfJSON := `[
  {"id":"b1","source":"local-book","bookUrl":"local://hashlocal1","tocUrl":"local://hashlocal1","name":"已读完本地书","author":"作者A","lastOpened":30},
  {"id":"b2","source":"https://src.example","bookUrl":"https://src.example/b2","tocUrl":"https://src.example/b2/toc","name":"已读完在线书","author":"作者B","lastOpened":20},
  {"id":"b3","source":"https://src.example","bookUrl":"https://src.example/b3","tocUrl":"https://src.example/b3/toc","name":"在读在线书","author":"作者C","lastOpened":10}
]`
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	var chapters []map[string]string
	for i := 0; i < 10; i++ {
		n := strconv.Itoa(i + 1)
		chapters = append(chapters, map[string]string{"title": "第" + n + "章", "path": "c" + n + ".xhtml"})
	}
	epubBytes, _ := json.Marshal(map[string]any{"chapters": chapters})
	if err := os.WriteFile(filepath.Join(bookDir, "epub.json"), epubBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// b1: local finished book (chapter omitted or at start, finishedChapter set)
	_ = os.WriteFile(filepath.Join(progDir, "b1.json"), []byte(`{"version":1,"source":"local-book","chapter":"","finishedChapter":"local://hashlocal1/9","offset":0,"context":"尾声"}`), 0o644)
	// b2: online finished book
	_ = os.WriteFile(filepath.Join(progDir, "b2.json"), []byte(`{"version":1,"source":"https://src.example","chapter":"https://src.example/c/99","finishedChapter":"https://src.example/c/99","offset":12}`), 0o644)
	// b3: unfinished book
	_ = os.WriteFile(filepath.Join(progDir, "b3.json"), []byte(`{"version":1,"source":"https://src.example","chapter":"https://src.example/c/5","offset":12}`), 0o644)

	app := newTestAppNoPin(tmp, 0, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	sr, err := http.Get(ts.URL + "/api/shelf")
	if err != nil {
		t.Fatalf("GET /api/shelf: %v", err)
	}
	var shelfRes struct {
		Items []ShelfBook `json:"items"`
	}
	_ = json.NewDecoder(sr.Body).Decode(&shelfRes)
	sr.Body.Close()

	byID := map[string]ShelfBook{}
	for _, it := range shelfRes.Items {
		byID[it.ID] = it
	}
	if b1 := byID["b1"]; !b1.Finished || b1.ProgressPct != 100 || b1.ChapterIndex != 10 || b1.ChapterTotal != 10 {
		t.Fatalf("unexpected b1 finished state: %+v", b1)
	}
	if b2 := byID["b2"]; !b2.Finished || b2.ProgressPct != 100 {
		t.Fatalf("unexpected b2 finished state: %+v", b2)
	}
	if b3 := byID["b3"]; b3.Finished {
		t.Fatalf("b3 should not be finished: %+v", b3)
	}

	stR, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	var statusRes StatusResponse
	_ = json.NewDecoder(stR.Body).Decode(&statusRes)
	stR.Body.Close()
	if statusRes.FinishedCount != 2 {
		t.Fatalf("expected finishedCount=2, got %d", statusRes.FinishedCount)
	}
}

func TestShelfSetFinishedAPI(t *testing.T) {
	origRunning := isLegadoRunningFn
	running := false
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origRunning }()

	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(tmp, "kindle-legado", "data", "progress")
	book1Dir := filepath.Join(tmp, "kindle-legado", "data", "books", "hloc1")
	book2Dir := filepath.Join(tmp, "kindle-legado", "data", "books", "hloc2")
	for _, d := range []string{stateDir, progDir, book1Dir, book2Dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	shelfJSON := `[
  {"id":"b1","source":"local-book","bookUrl":"local://hloc1","tocUrl":"local://hloc1","name":"未翻本地书","author":"作者A","lastOpened":0},
  {"id":"b2","source":"local-book","bookUrl":"local://hloc2","tocUrl":"local://hloc2","name":"在读本地书","author":"作者B","lastOpened":30},
  {"id":"b3","source":"https://src.example","bookUrl":"https://src.example/b3","tocUrl":"https://src.example/b3/toc","name":"在线书","author":"作者C","lastOpened":0}
]`
	shelfPath := filepath.Join(stateDir, "kindle-shelf.json")
	if err := os.WriteFile(shelfPath, []byte(shelfJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	baseTime := time.Now().Add(-2 * time.Minute)
	_ = os.Chtimes(shelfPath, baseTime, baseTime)

	var chapters []map[string]string
	for i := 0; i < 10; i++ {
		n := strconv.Itoa(i + 1)
		chapters = append(chapters, map[string]string{"title": "第" + n + "章", "path": "c" + n + ".xhtml"})
	}
	epubBytes, _ := json.Marshal(map[string]any{"chapters": chapters})
	if err := os.WriteFile(filepath.Join(book1Dir, "epub.json"), epubBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(book2Dir, "epub.json"), epubBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// b2 has existing progress at chapter index 4 (5/10 = 50%), offset 123, context "片段"
	b2ProgPath := filepath.Join(progDir, "b2.json")
	if err := os.WriteFile(b2ProgPath, []byte(`{"version":1,"source":"local-book","toc":"local://hloc2","chapter":"local://hloc2/4","document":"1234567890abcdef","offset":123,"px":38,"context":"片段"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	b2OrigMtime := baseTime.Add(-10 * time.Second).Truncate(time.Second)
	_ = os.Chtimes(b2ProgPath, b2OrigMtime, b2OrigMtime)

	app := newTestAppNoPin(tmp, 0, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	postFinished := func(payload string) (int, map[string]any) {
		t.Helper()
		resp, err := http.Post(ts.URL+"/api/shelf/finished", "application/json", strings.NewReader(payload))
		if err != nil {
			t.Fatalf("POST /api/shelf/finished: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// 1. Mark never-opened b1 as finished; verify finishedChapter and mtime preservation.
	code, res := postFinished(`{"id":"b1","finished":true}`)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("mark b1 finished failed: status=%d res=%+v", code, res)
	}
	b1ProgRaw, err := os.ReadFile(filepath.Join(progDir, "b1.json"))
	if err != nil {
		t.Fatalf("read b1.json: %v", err)
	}
	var b1Prog map[string]any
	if err := json.Unmarshal(b1ProgRaw, &b1Prog); err != nil {
		t.Fatalf("unmarshal b1.json: %v", err)
	}
	if b1Prog["finishedChapter"] != "local://hloc1/9" ||
		fmt.Sprintf("%v", b1Prog["version"]) != "1" ||
		b1Prog["source"] != "local-book" ||
		b1Prog["toc"] != "local://hloc1" ||
		b1Prog["chapter"] != "local://hloc1/9" ||
		b1Prog["document"] != "0000000000000000" ||
		fmt.Sprintf("%v", b1Prog["offset"]) != "0" ||
		fmt.Sprintf("%v", b1Prog["px"]) != "42" ||
		b1Prog["context"] != "" {
		t.Fatalf("expected b1 full kl_book_read_position-valid finished progress, got %+v", b1Prog)
	}
	b1Info, _ := os.Stat(filepath.Join(progDir, "b1.json"))
	shelfInfo, _ := os.Stat(shelfPath)
	if b1Info.ModTime().After(shelfInfo.ModTime()) {
		t.Fatalf("expected b1.json mtime <= shelf mtime, got b1=%v shelf=%v", b1Info.ModTime(), shelfInfo.ModTime())
	}
	if cur := pickCurrentReceiptBookWithProgress(tmp, ReadLegadoShelf(tmp)); cur.ID != "b2" {
		t.Fatalf("expected current receipt book to remain b2, got %q", cur.ID)
	}

	// Verify /api/shelf and /api/status reflect b1 finished.
	shelfAfter1 := ReadLegadoShelf(tmp)
	byID := map[string]ShelfBook{}
	for _, b := range shelfAfter1 {
		byID[b.ID] = b
	}
	if b1 := byID["b1"]; !b1.Finished || b1.ProgressPct != 100 || b1.ChapterIndex != 10 || b1.ChapterTotal != 10 {
		t.Fatalf("unexpected b1 shelf state after finish: %+v", b1)
	}
	stR, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	var statusRes StatusResponse
	_ = json.NewDecoder(stR.Body).Decode(&statusRes)
	stR.Body.Close()
	if statusRes.FinishedCount != 1 {
		t.Fatalf("expected finishedCount=1, got %d", statusRes.FinishedCount)
	}

	// 2. Mark in-progress b2 and online b3 finished in a batch; verify existing progress and mtime preserved on b2.
	code, res = postFinished(`{"ids":["b2","b3"],"finished":true}`)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("batch finish b2/b3 failed: status=%d res=%+v", code, res)
	}
	b2ProgRaw, err := os.ReadFile(b2ProgPath)
	if err != nil {
		t.Fatalf("read b2.json: %v", err)
	}
	var b2Prog map[string]any
	_ = json.Unmarshal(b2ProgRaw, &b2Prog)
	if b2Prog["chapter"] != "local://hloc2/4" || b2Prog["document"] != "1234567890abcdef" || fmt.Sprintf("%v", b2Prog["px"]) != "38" || b2Prog["context"] != "片段" || fmt.Sprintf("%v", b2Prog["offset"]) != "123" || b2Prog["finishedChapter"] != "local://hloc2/9" {
		t.Fatalf("expected b2 existing progress preserved with finishedChapter, got %+v", b2Prog)
	}
	b2Info, _ := os.Stat(b2ProgPath)
	if !b2Info.ModTime().Equal(b2OrigMtime) {
		t.Fatalf("expected b2.json mtime preserved (%v), got %v", b2OrigMtime, b2Info.ModTime())
	}
	b3ProgRaw, err := os.ReadFile(filepath.Join(progDir, "b3.json"))
	if err != nil {
		t.Fatalf("read b3.json: %v", err)
	}
	var b3Prog map[string]any
	_ = json.Unmarshal(b3ProgRaw, &b3Prog)
	if b3Prog["finishedChapter"] != "https://src.example/b3/toc" ||
		b3Prog["chapter"] != "https://src.example/b3/toc" ||
		b3Prog["toc"] != "https://src.example/b3/toc" ||
		b3Prog["document"] != "0000000000000000" ||
		fmt.Sprintf("%v", b3Prog["px"]) != "42" {
		t.Fatalf("expected b3 full kl_book_read_position-valid finished progress, got %+v", b3Prog)
	}

	// 3. Cancel finished on synthetic never-opened b1 removes file cleanly; cancel in batch on b2 and b3 restores b2 and removes b3.
	code, res = postFinished(`{"ids":["b1","b2","b3"],"finished":false}`)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("batch unfinish b1/b2/b3 failed: status=%d res=%+v", code, res)
	}
	if _, err := os.Stat(filepath.Join(progDir, "b1.json")); !os.IsNotExist(err) {
		t.Fatalf("expected synthetic b1.json removed on unfinish, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(progDir, "b3.json")); !os.IsNotExist(err) {
		t.Fatalf("expected synthetic b3.json removed on unfinish, err=%v", err)
	}
	b2ProgRaw, _ = os.ReadFile(b2ProgPath)
	b2Prog = map[string]any{}
	_ = json.Unmarshal(b2ProgRaw, &b2Prog)
	if _, hasFin := b2Prog["finishedChapter"]; hasFin || b2Prog["chapter"] != "local://hloc2/4" || b2Prog["document"] != "1234567890abcdef" || fmt.Sprintf("%v", b2Prog["px"]) != "38" || b2Prog["context"] != "片段" || fmt.Sprintf("%v", b2Prog["offset"]) != "123" {
		t.Fatalf("expected b2 finishedChapter removed with progress intact, got %+v", b2Prog)
	}
	shelfAfter2 := ReadLegadoShelf(tmp)
	byID = map[string]ShelfBook{}
	for _, b := range shelfAfter2 {
		byID[b.ID] = b
	}
	if b1 := byID["b1"]; b1.Finished || b1.ProgressPct != 0 {
		t.Fatalf("expected b1 restored to unread after unfinish, got %+v", b1)
	}
	if b2 := byID["b2"]; b2.Finished || b2.ChapterIndex != 5 || b2.ProgressPct != 50 {
		t.Fatalf("unexpected b2 state after unfinish: %+v", b2)
	}
	if b3 := byID["b3"]; b3.Finished {
		t.Fatalf("expected b3 unfinished after cancel, got %+v", b3)
	}

	// 4. Repair broken r3-style progress file on finish=true, and delete cleanly on finish=false.
	b1Path := filepath.Join(progDir, "b1.json")
	brokenR3 := `{"version":1,"source":"local-book","toc":"local://hloc1","chapter":"","offset":0,"finishedChapter":"local://hloc1/9"}`
	if err := os.WriteFile(b1Path, []byte(brokenR3), 0o644); err != nil {
		t.Fatal(err)
	}
	code, res = postFinished(`{"id":"b1","finished":true}`)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("repair b1 failed: status=%d res=%+v", code, res)
	}
	b1ProgRaw, err = os.ReadFile(b1Path)
	if err != nil {
		t.Fatal(err)
	}
	b1Prog = map[string]any{}
	_ = json.Unmarshal(b1ProgRaw, &b1Prog)
	if b1Prog["chapter"] != "local://hloc1/9" || b1Prog["document"] != "0000000000000000" || fmt.Sprintf("%v", b1Prog["px"]) != "42" || b1Prog["context"] != "" || b1Prog["finishedChapter"] != "local://hloc1/9" {
		t.Fatalf("expected broken r3 b1.json repaired in place, got %+v", b1Prog)
	}
	if err := os.WriteFile(b1Path, []byte(brokenR3), 0o644); err != nil {
		t.Fatal(err)
	}
	code, res = postFinished(`{"id":"b1","finished":false}`)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("cleanup broken r3 b1 failed: status=%d res=%+v", code, res)
	}
	if _, err := os.Stat(b1Path); !os.IsNotExist(err) {
		t.Fatalf("expected broken r3 b1.json deleted on unfinish, err=%v", err)
	}

	// 5. Reject when kindle-legado is running.
	running = true
	code, res = postFinished(`{"ids":["b2"],"finished":true}`)
	if code != http.StatusConflict || res["code"] != "legado_running" {
		t.Fatalf("expected 409 legado_running when running, got status=%d res=%+v", code, res)
	}
}

func stubTestScreenshot(t *testing.T) {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode stub png: %v", err)
	}
	stubBytes := buf.Bytes()
	orig := captureScreenshotFn
	captureScreenshotFn = func() ([]byte, error) {
		return stubBytes, nil
	}
	t.Cleanup(func() {
		captureScreenshotFn = orig
	})
}

func TestPinAuthFlowAndQR(t *testing.T) {
	stubTestScreenshot(t)
	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "KindleTest", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Default: requirePin=true, active 4-digit PIN generated and written to PIN file
	initPin := app.currentPin()
	if !isFourDigits(initPin) {
		t.Fatalf("expected valid default 4-digit PIN, got %q", initPin)
	}
	if filePin := readActivePinForQR(root); filePin != initPin {
		t.Fatalf("expected readActivePinForQR=%q, got %q", initPin, filePin)
	}

	unauthJar, _ := cookiejar.New(nil)
	unauthClient := &http.Client{Jar: unauthJar}
	r, err := unauthClient.Get(ts.URL + "/api/auth/status")
	if err != nil {
		t.Fatalf("GET /api/auth/status: %v", err)
	}
	bodyBytes, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if strings.Contains(string(bodyBytes), initPin) {
		t.Fatalf("/api/auth/status leaked active PIN: %s", string(bodyBytes))
	}
	var authSt struct {
		OK            bool `json:"ok"`
		RequirePin    bool `json:"requirePin"`
		Authenticated bool `json:"authenticated"`
	}
	_ = json.Unmarshal(bodyBytes, &authSt)
	if !authSt.OK || !authSt.RequirePin || authSt.Authenticated {
		t.Fatalf("expected requirePin=true authenticated=false by default, got %+v", authSt)
	}

	for _, ep := range []string{"/api/status", "/api/qr.png", "/api/screenshot"} {
		resp, err := unauthClient.Get(ts.URL + ep)
		if err != nil {
			t.Fatalf("GET %s: %v", ep, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on %s when unauthenticated, got %d", ep, resp.StatusCode)
		}
	}

	// 2. Wrong PIN fails with 401, valid PIN unlocks session
	wrongPin := "0000"
	if initPin == "0000" {
		wrongPin = "9999"
	}
	badR, err := unauthClient.Post(ts.URL+"/api/auth/verify", "application/json", strings.NewReader(`{"pin":"`+wrongPin+`"}`))
	if err != nil {
		t.Fatalf("POST verify wrong: %v", err)
	}
	badR.Body.Close()
	if badR.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong pin, got %d", badR.StatusCode)
	}

	goodR, err := unauthClient.Post(ts.URL+"/api/auth/verify", "application/json", strings.NewReader(`{"pin":"`+initPin+`"}`))
	if err != nil {
		t.Fatalf("POST verify good: %v", err)
	}
	goodR.Body.Close()
	if goodR.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid pin, got %d", goodR.StatusCode)
	}

	for _, ep := range []string{"/api/status", "/api/qr.png", "/api/screenshot"} {
		resp, err := unauthClient.Get(ts.URL + ep)
		if err != nil {
			t.Fatalf("GET %s after unlock: %v", ep, err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on %s after unlock, got %d", ep, resp.StatusCode)
		}
		if ep == "/api/qr.png" {
			cfg, err := png.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width != 420 || cfg.Height != 520 {
				t.Fatalf("unexpected qr png after unlock: err=%v cfg=%+v", err, cfg)
			}
		}
	}

	// 3. QR card with PIN differs from PIN-less card and has valid 420x520 PNG
	qrNoPin, err := RenderQRCardPNG("http://192.168.31.150:9527", "")
	if err != nil {
		t.Fatalf("RenderQRCardPNG: %v", err)
	}
	qrWithPin, err := RenderQRCardPNGWithPin("http://192.168.31.150:9527", "", initPin)
	if err != nil {
		t.Fatalf("RenderQRCardPNGWithPin: %v", err)
	}
	if bytes.Equal(qrNoPin, qrWithPin) {
		t.Fatalf("expected QR card with PIN to differ from PIN-less card")
	}
	cfgPin, err := png.DecodeConfig(bytes.NewReader(qrWithPin))
	if err != nil || cfgPin.Width != 420 || cfgPin.Height != 520 {
		t.Fatalf("unexpected PIN QR PNG size: err=%v cfg=%+v", err, cfgPin)
	}

	// 4. Rate limiting after 5 failed attempts -> 429
	rateClient := &http.Client{}
	for i := 0; i < 5; i++ {
		rr, err := rateClient.Post(ts.URL+"/api/auth/verify", "application/json", strings.NewReader(`{"pin":"`+wrongPin+`"}`))
		if err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		rr.Body.Close()
		if rr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i, rr.StatusCode)
		}
	}
	rr6, err := rateClient.Post(ts.URL+"/api/auth/verify", "application/json", strings.NewReader(`{"pin":"`+wrongPin+`"}`))
	if err != nil {
		t.Fatalf("attempt 6: %v", err)
	}
	rr6.Body.Close()
	if rr6.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 5 failed attempts, got %d", rr6.StatusCode)
	}

	// 5. Disable requirePin -> persists config.json, removes PIN file, restores open access
	disR, err := unauthClient.Post(ts.URL+"/api/settings/security", "application/json", strings.NewReader(`{"requirePin":false}`))
	if err != nil {
		t.Fatalf("disable security: %v", err)
	}
	disR.Body.Close()
	if disR.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 disabling PIN, got %d", disR.StatusCode)
	}
	if loadSecurityConfig(root).RequirePin {
		t.Fatalf("expected config.json to persist requirePin=false")
	}
	if readActivePinForQR(root) != "" {
		t.Fatalf("expected active PIN to be cleared when requirePin disabled")
	}
	openR, err := http.Get(ts.URL + "/api/status")
	if err != nil || openR.StatusCode != http.StatusOK {
		t.Fatalf("expected open access after disabling PIN, err=%v", err)
	}
	openR.Body.Close()

	// Fresh App reading persisted config.json keeps requirePin=false
	app2 := NewApp(root, 9527, "manual", "KindleTest", time.Hour)
	if app2.isPinRequired() {
		t.Fatalf("expected persisted requirePin=false on new App instance")
	}

	// 6. Re-enable requirePin via /api/settings/security -> generates 4-digit PIN and keeps admin authenticated
	secResp, err := unauthClient.Post(ts.URL+"/api/settings/security", "application/json", strings.NewReader(`{"requirePin":true}`))
	if err != nil {
		t.Fatalf("re-enable security: %v", err)
	}
	var secData struct {
		OK         bool   `json:"ok"`
		RequirePin bool   `json:"requirePin"`
		Pin        string `json:"pin"`
	}
	_ = json.NewDecoder(secResp.Body).Decode(&secData)
	secResp.Body.Close()
	if secResp.StatusCode != http.StatusOK || !secData.OK || !secData.RequirePin || !isFourDigits(secData.Pin) {
		t.Fatalf("unexpected security re-enable response: status=%d data=%+v", secResp.StatusCode, secData)
	}
	if stAdmin, err := unauthClient.Get(ts.URL + "/api/status"); err != nil || stAdmin.StatusCode != http.StatusOK {
		t.Fatalf("expected admin client to stay authenticated after re-enabling PIN, err=%v", err)
	} else {
		stAdmin.Body.Close()
	}
}

func TestScreenshotEndpoint(t *testing.T) {
	stubTestScreenshot(t)
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	r, err := http.Get(ts.URL + "/api/screenshot")
	if err != nil {
		t.Fatalf("GET /api/screenshot: %v", err)
	}
	data, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", r.StatusCode)
	}
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "image/png") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("invalid screenshot PNG: %v", err)
	}

	dlR, err := http.Get(ts.URL + "/api/screenshot?download=1")
	if err != nil {
		t.Fatalf("GET /api/screenshot?download=1: %v", err)
	}
	dlR.Body.Close()
	cd := dlR.Header.Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".png") {
		t.Fatalf("expected attachment Content-Disposition, got %q", cd)
	}
}

func TestStatusCacheInvalidation(t *testing.T) {
	root := t.TempDir()
	klDir := filepath.Join(root, "kindle-legado")
	stateDir := filepath.Join(klDir, "data", "source-state")
	inboxDir := filepath.Join(klDir, "inbox")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(inboxDir, 0o755)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	getStatus := func() StatusResponse {
		t.Helper()
		r, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatalf("GET /api/status: %v", err)
		}
		defer r.Body.Close()
		var st StatusResponse
		if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
			t.Fatalf("decode status: %v", err)
		}
		return st
	}

	st0 := getStatus()
	if st0.SourcesCount != 0 || st0.ShelfCount != 0 || st0.WallpapersCount != 0 || st0.InboxBooksCount != 0 {
		t.Fatalf("expected empty initial counts, got %+v", st0)
	}

	// Repeated call hits cache cleanly
	st0b := getStatus()
	if st0b.SourcesCount != 0 || st0b.ShelfCount != 0 {
		t.Fatalf("unexpected cached status: %+v", st0b)
	}

	// Modify sources.json directly -> fileStatSig detects change immediately
	if err := os.WriteFile(filepath.Join(inboxDir, "sources.json"), []byte(`[{"bookSourceUrl":"https://a.test","bookSourceName":"A"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	st1 := getStatus()
	if st1.SourcesCount != 1 {
		t.Fatalf("expected sourcesCount=1 after sources.json change, got %d", st1.SourcesCount)
	}

	// Modify kindle-shelf.json directly -> fileStatSig detects change immediately
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[{"id":"b1","name":"测试书","lastOpened":100}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	st2 := getStatus()
	if st2.ShelfCount != 1 || st2.RecentBook == nil || st2.RecentBook.Name != "测试书" {
		t.Fatalf("expected shelfCount=1 and recentBook='测试书', got %+v", st2)
	}

	// Upload book & wallpaper via HTTP handlers -> invalidateStatusCache refreshes immediately
	_ = postMultipartFile(t, ts.URL+"/api/books?target=legado&autoImport=0", "sample.epub", []byte("epub-bytes"))
	_ = postMultipartFile(t, ts.URL+"/api/wallpapers", "wall.png", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 0})

	st3 := getStatus()
	if st3.InboxBooksCount != 1 || st3.WallpapersCount != 1 {
		t.Fatalf("expected inboxBooksCount=1 and wallpapersCount=1 after uploads, got inbox=%d wp=%d", st3.InboxBooksCount, st3.WallpapersCount)
	}
}

func TestQRScreenSizeParsingAndCentering(t *testing.T) {
	kpw4EipsInfo := `
display info:
  id: mxc_epdc_fb
  xres: 1072
  yres: 1448
  xres_virtual: 1088
  yres_virtual: 6144
  bits_per_pixel: 8
`
	if w, h, ok := parseEipsInfoResolution(kpw4EipsInfo); !ok || w != 1072 || h != 1448 {
		t.Fatalf("parseEipsInfoResolution failed: got (%d,%d,%v)", w, h, ok)
	}
	if _, _, ok := parseEipsInfoResolution("xres_virtual: 1088\nyres_virtual: 6144"); ok {
		t.Fatalf("expected xres_virtual/yres_virtual alone not to match xres/yres")
	}

	if w, h, ok := parseFbModesResolution("U:1072x1448p-0\n"); !ok || w != 1072 || h != 1448 {
		t.Fatalf("parseFbModesResolution failed for KPW4: got (%d,%d,%v)", w, h, ok)
	}
	if w, h, ok := parseFbModesResolution("D:600x800p-0"); !ok || w != 600 || h != 800 {
		t.Fatalf("parseFbModesResolution failed for 600x800: got (%d,%d,%v)", w, h, ok)
	}

	vCases := []struct {
		in   string
		w, h int
	}{
		{"1088,6144", 1088, 1536},
		{"1072,2896", 1072, 1448},
		{"1236,3708", 1236, 1854},
		{"1236,4944", 1236, 2472},
		{"601,1803", 601, 601},
	}
	for _, tc := range vCases {
		w, h, ok := parseVirtualSizeFallback(tc.in)
		if !ok || w != tc.w || h != tc.h {
			t.Fatalf("parseVirtualSizeFallback(%q) = (%d,%d,%v), want (%d,%d,true)", tc.in, w, h, ok, tc.w, tc.h)
		}
	}

	screens := [][2]int{
		{600, 800},
		{800, 600},
		{758, 1024},
		{1072, 1448},
		{1236, 1648},
		{1264, 1680},
		{1860, 2480},
	}
	for _, sc := range screens {
		x, y := computeCenteredQRPosition(sc[0], sc[1], 420, 520)
		if x < 0 || y < 0 || x+420 > sc[0] || y+520 > sc[1] || x%2 != 0 {
			t.Fatalf("screen %dx%d gave out-of-bounds or unaligned pos (%d,%d)", sc[0], sc[1], x, y)
		}
	}
}

func makeInMemoryZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLegadoUpdateNestedAndPrefixedZips(t *testing.T) {
	origRunning := isLegadoRunningFn
	defer func() { isLegadoRunningFn = origRunning }()
	isLegadoRunningFn = func() bool { return false }

	buildInstallZip := func(prefix string, version string) []byte {
		startBytes := []byte("#!/bin/sh\necho new\n")
		verBytes := []byte(version + "\n")
		sumStart := sha256.Sum256(startBytes)
		sumVer := sha256.Sum256(verBytes)
		manifestJSON, _ := json.Marshal(map[string]any{
			"files": map[string]any{
				"kindle-legado/start.sh": map[string]any{
					"bytes":  len(startBytes),
					"mode":   "0755",
					"sha256": hex.EncodeToString(sumStart[:]),
				},
				"kindle-legado/VERSION": map[string]any{
					"bytes":  len(verBytes),
					"mode":   "0644",
					"sha256": hex.EncodeToString(sumVer[:]),
				},
			},
		})
		return makeInMemoryZip(t, map[string][]byte{
			prefix + "kindle-legado/start.sh": startBytes,
			prefix + "kindle-legado/VERSION":  verBytes,
			prefix + "MANIFEST.json":          manifestJSON,
		})
	}

	// Case 1: 3-layer nested zip (outer.zip -> 归档.zip -> kindle-legado-0.3.0-install.zip) with __MACOSX junk
	root1 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root1, "kindle-legado", "data"), 0o755)
	_ = os.WriteFile(filepath.Join(root1, "kindle-legado", "VERSION"), []byte("0.2.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root1, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho old\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root1, "kindle-legado", "data", "shelf.db"), []byte("keep-data"), 0o644)

	layer3 := buildInstallZip("", "0.3.0")
	layer2 := makeInMemoryZip(t, map[string][]byte{
		"kindle-legado-0.3.0-install.zip":            layer3,
		"__MACOSX/._kindle-legado-0.3.0-install.zip": []byte("junk"),
		"README.md": []byte("notes"),
	})
	layer1 := makeInMemoryZip(t, map[string][]byte{
		"归档.zip":            layer2,
		"__MACOSX/._归档.zip": []byte("junk"),
		"安装说明.md":           []byte("install"),
	})
	zip1Path := filepath.Join(t.TempDir(), "kindle-legado-0.3.0.zip")
	if err := os.WriteFile(zip1Path, layer1, 0o644); err != nil {
		t.Fatal(err)
	}
	res1, err := ApplyLegadoUpdate(root1, zip1Path)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate 3-layer nested zip failed: %v", err)
	}
	if !res1.OK || res1.OldVersion != "0.2.0" || res1.NewVersion != "0.3.0" {
		t.Fatalf("unexpected UpdateResult for nested zip: %+v", res1)
	}
	if b, err := os.ReadFile(filepath.Join(root1, "kindle-legado", "data", "shelf.db")); err != nil || string(b) != "keep-data" {
		t.Fatalf("data/shelf.db not preserved: err=%v", err)
	}

	// Case 2: single wrapper folder inside zip (kindle-legado-0.3.0/kindle-legado/start.sh)
	root2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root2, "kindle-legado", "data"), 0o755)
	_ = os.WriteFile(filepath.Join(root2, "kindle-legado", "VERSION"), []byte("0.2.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root2, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho old\n"), 0o755)

	prefixedZip := buildInstallZip("kindle-legado-0.3.0/", "0.3.1")
	zip2Path := filepath.Join(t.TempDir(), "prefixed.zip")
	if err := os.WriteFile(zip2Path, prefixedZip, 0o644); err != nil {
		t.Fatal(err)
	}
	res2, err := ApplyLegadoUpdate(root2, zip2Path)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate prefixed zip failed: %v", err)
	}
	if !res2.OK || res2.NewVersion != "0.3.1" || ReadLegadoVersion(root2) != "0.3.1" {
		t.Fatalf("unexpected UpdateResult for prefixed zip: %+v", res2)
	}
}

func TestReadingStatsAPI(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	d0 := now.Format("20060102")
	d1 := now.AddDate(0, 0, -1).Format("20060102")
	d2 := now.AddDate(0, 0, -2).Format("20060102")
	dOld := now.AddDate(0, 0, -45).Format("20060102")
	yCur := now.Year()

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	coversDir := filepath.Join(stateDir, "reader", "cache", "covers")
	_ = os.MkdirAll(coversDir, 0o755)
	_ = os.WriteFile(filepath.Join(coversDir, "aabbccddeeff00112233445566778899.jpg"), []byte("img"), 0o644)
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"卡拉马佐夫兄弟","author":"陀思妥耶夫斯基","source":"local-book","bookUrl":"local://h1","coverFile":"aabbccddeeff00112233445566778899.jpg","lastOpened":100},
		{"id":"b2","name":"漫画测试","author":"作者B","source":"local-book","bookUrl":"local://h2","lastOpened":90}
	]`), 0o644)

	// New 0.3.0 book formats: .cbz & .fb2.zip
	b1Dir := filepath.Join(root, "kindle-legado", "data", "books", "h1")
	b2Dir := filepath.Join(root, "kindle-legado", "data", "books", "h2")
	_ = os.MkdirAll(b1Dir, 0o755)
	_ = os.MkdirAll(b2Dir, 0o755)
	_ = os.WriteFile(filepath.Join(b1Dir, "book.fb2.zip"), []byte("fb2zip"), 0o644)
	_ = os.WriteFile(filepath.Join(b2Dir, "book.cbz"), []byte("cbz"), 0o644)

	if _, dl1, ok1 := findShelfBookDownload(root, "b1"); !ok1 || dl1 != "卡拉马佐夫兄弟.fb2.zip" {
		t.Fatalf("expected 卡拉马佐夫兄弟.fb2.zip, got (%q, %v)", dl1, ok1)
	}
	if _, dl2, ok2 := findShelfBookDownload(root, "b2"); !ok2 || dl2 != "漫画测试.cbz" {
		t.Fatalf("expected 漫画测试.cbz, got (%q, %v)", dl2, ok2)
	}

	// Empty state -> format: "none"
	noneStats := ReadLegadoReadingStats(root, now)
	if noneStats.Format != "none" || noneStats.HasData {
		t.Fatalf("expected none format when files absent, got %+v", noneStats)
	}

	// Legacy v1 fallback
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time"), []byte(d0+" 300 1200\n"), 0o644)
	v1Stats := ReadLegadoReadingStats(root, now)
	if v1Stats.Format != "v1" || !v1Stats.HasData || v1Stats.TodaySec != 300 || v1Stats.TotalSec != 1200 {
		t.Fatalf("unexpected v1 fallback stats: %+v", v1Stats)
	}

	// Full reading-time-v2
	v2Text := fmt.Sprintf("1 7500\n%s 2400\n%s 1800\n%s 1500\n%s 1800\nyears\n%d 7500\nbooks\nb1 3900 \"旧书名\"\t%s:1500 %s:1200 %s:1200\nb2 1800 \"漫画测试\"\t%s:1800\nb_removed 3000 \"已删除老书\"\t%s:1800\n",
		dOld, d2, d1, d0, yCur, dOld, d1, d0, d2, dOld)
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(v2Text), 0o644)

	st := ReadLegadoReadingStats(root, now)
	if st.Format != "v2" || !st.HasData || st.TodaySec != 1800 || st.WeekSec != 5100 || st.MonthSec != 5100 || st.TotalSec != 7500 {
		t.Fatalf("unexpected v2 summary stats: %+v", st)
	}
	if st.ActiveDays != 4 || st.CurrentStreak != 3 || st.LongestStreak != 3 || st.AvgDailySec != 1875 {
		t.Fatalf("unexpected v2 streak/avg stats: %+v", st)
	}
	if len(st.TopBooksTotal) != 3 || st.TopBooksTotal[0].ID != "b1" || !st.TopBooksTotal[0].InShelf || !st.TopBooksTotal[0].HasCover {
		t.Fatalf("unexpected TopBooksTotal: %+v", st.TopBooksTotal)
	}
	if st.TopBooksTotal[0].Name != "卡拉马佐夫兄弟" || st.TopBooksTotal[0].RecentSec != 2400 {
		t.Fatalf("expected shelf name & recentSec=2400 on b1, got %+v", st.TopBooksTotal[0])
	}
	if len(st.TopBooksRecent) != 2 || st.TopBooksRecent[0].ID != "b1" || st.TopBooksRecent[1].ID != "b2" {
		t.Fatalf("unexpected TopBooksRecent: %+v", st.TopBooksRecent)
	}
	wantB1Daily := []ReadingDayStat{
		{Date: dOld, Sec: 1500},
		{Date: d1, Sec: 1200},
		{Date: d0, Sec: 1200},
	}
	if !reflect.DeepEqual(st.TopBooksTotal[0].Daily, wantB1Daily) {
		t.Fatalf("expected b1 Daily=%+v, got %+v", wantB1Daily, st.TopBooksTotal[0].Daily)
	}
	wantB2Daily := []ReadingDayStat{{Date: d2, Sec: 1800}}
	if !reflect.DeepEqual(st.TopBooksTotal[2].Daily, wantB2Daily) {
		t.Fatalf("expected b2 Daily=%+v, got %+v", wantB2Daily, st.TopBooksTotal[2].Daily)
	}

	// Auth check + HTTP endpoint
	app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	unauthR, err := client.Get(ts.URL + "/api/reading-stats")
	if err != nil {
		t.Fatal(err)
	}
	unauthR.Body.Close()
	if unauthR.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 before PIN unlock, got %d", unauthR.StatusCode)
	}

	vR, err := client.Post(ts.URL+"/api/auth/verify", "application/json", strings.NewReader(`{"pin":"`+app.currentPin()+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	vR.Body.Close()
	if vR.StatusCode != http.StatusOK {
		t.Fatalf("verify pin failed: %d", vR.StatusCode)
	}

	authR, err := client.Get(ts.URL + "/api/reading-stats")
	if err != nil {
		t.Fatal(err)
	}
	defer authR.Body.Close()
	if authR.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after unlock, got %d", authR.StatusCode)
	}
	var httpStats ReadingStatsResponse
	if err := json.NewDecoder(authR.Body).Decode(&httpStats); err != nil {
		t.Fatal(err)
	}
	if !httpStats.OK || httpStats.Format != "v2" || httpStats.TotalSec != 7500 {
		t.Fatalf("unexpected HTTP reading stats: %+v", httpStats)
	}
	if len(httpStats.TopBooksTotal) == 0 || !reflect.DeepEqual(httpStats.TopBooksTotal[0].Daily, wantB1Daily) {
		t.Fatalf("expected HTTP b1 Daily=%+v, got %+v", wantB1Daily, httpStats.TopBooksTotal)
	}
}

func TestReadingStatsNaturalWeekAndMonth(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)

	v2Text := strings.Join([]string{
		"1 5000",
		"20261130 600",
		"20261201 700",
		"20261213 800",
		"20261214 900",
		"20261215 1000",
		"20261220 1000",
		"years",
		"2026 5000",
		"books",
		`b1 5000 "测试书籍"` + "\t20261130:600 20261201:700 20261213:800 20261214:900 20261215:1000 20261220:1000",
		"",
	}, "\n")
	_ = os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(v2Text), 0o644)

	// 1. Monday 2026-12-14: WeekSec includes only Monday; MonthSec includes Dec 1-14; RecentSec preserves rolling 30d (includes Nov 30).
	mon := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	stMon := ReadLegadoReadingStats(root, mon)
	if stMon.TodaySec != 900 || stMon.WeekSec != 900 || stMon.MonthSec != 2400 {
		t.Fatalf("Monday stats mismatch: got today=%d week=%d month=%d, want 900/900/2400", stMon.TodaySec, stMon.WeekSec, stMon.MonthSec)
	}
	if len(stMon.TopBooksRecent) != 1 || stMon.TopBooksRecent[0].RecentSec != 5000 {
		t.Fatalf("expected rolling 30d RecentSec=5000 on Monday, got %+v", stMon.TopBooksRecent)
	}

	// 2. Sunday 2026-12-20: Weekday()==0 maps to day 7 (Mon Dec 14 .. Sun Dec 20, excludes Sun Dec 13).
	sun := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	stSun := ReadLegadoReadingStats(root, sun)
	if stSun.TodaySec != 1000 || stSun.WeekSec != 2900 || stSun.MonthSec != 4400 {
		t.Fatalf("Sunday stats mismatch: got today=%d week=%d month=%d, want 1000/2900/4400", stSun.TodaySec, stSun.WeekSec, stSun.MonthSec)
	}

	// 3. Tuesday 2026-12-01 (1st of month mid-week): WeekSec spans Mon Nov 30 + Tue Dec 1; MonthSec includes only Dec 1.
	tueFirst := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	stFirst := ReadLegadoReadingStats(root, tueFirst)
	if stFirst.TodaySec != 700 || stFirst.WeekSec != 1300 || stFirst.MonthSec != 700 {
		t.Fatalf("Dec 1 stats mismatch: got today=%d week=%d month=%d, want 700/1300/700", stFirst.TodaySec, stFirst.WeekSec, stFirst.MonthSec)
	}
	if len(stFirst.TopBooksRecent) != 1 || stFirst.TopBooksRecent[0].RecentSec != 5000 {
		t.Fatalf("expected rolling 30d RecentSec=5000 on Dec 1, got %+v", stFirst.TopBooksRecent)
	}

	// 4. Legacy v1 fallback respects natural week/month when Date == today.
	v1Root := t.TempDir()
	v1StateDir := filepath.Join(v1Root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(v1StateDir, 0o755)
	_ = os.WriteFile(filepath.Join(v1StateDir, "reading-time"), []byte("20261214 300 1200\n"), 0o644)
	stV1 := ReadLegadoReadingStats(v1Root, mon)
	if stV1.Format != "v1" || stV1.WeekSec != 300 || stV1.MonthSec != 300 {
		t.Fatalf("v1 natural period mismatch: %+v", stV1)
	}
}

func TestAutoSelfUpdateScheduleAndCatchUp(t *testing.T) {
	origCheck := checkSelfUpdateFn
	origNow := selfUpdateNowFn
	defer func() {
		checkSelfUpdateFn = origCheck
		selfUpdateNowFn = origNow
	}()

	fakeNow := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	selfUpdateNowFn = func() time.Time { return fakeNow }

	var calls int32
	var shouldFail int32
	checkDone := make(chan struct{}, 16)
	checkSelfUpdateFn = func(ctx context.Context) (SelfUpdateCheckResult, error) {
		defer func() { checkDone <- struct{}{} }()
		atomic.AddInt32(&calls, 1)
		if atomic.LoadInt32(&shouldFail) != 0 {
			return SelfUpdateCheckResult{}, errors.New("network unreachable")
		}
		return SelfUpdateCheckResult{
			OK:             true,
			CurrentVersion: AppVersion,
			LatestVersion:  "9.9.9",
			HasUpdate:      true,
			ReleaseNotes:   "- auto update test",
			DownloadURL:    "https://github.com/legadobox/releases/download/v9.9.9/legado-box-kindle-v9.9.9.zip",
			Message:        "发现新版本 v9.9.9",
		}, nil
	}

	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	app.selfUpdateMu.Lock()
	app.autoUpdateEnabled = true
	app.selfUpdateMu.Unlock()

	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	waitCheckDone := func(wantCalls int32) {
		t.Helper()
		select {
		case <-checkDone:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for auto self-update check (want calls=%d)", wantCalls)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			app.selfUpdateMu.Lock()
			busy := app.selfUpdateChecking
			app.selfUpdateMu.Unlock()
			if !busy {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if got := atomic.LoadInt32(&calls); got != wantCalls {
			t.Fatalf("check calls = %d, want %d", got, wantCalls)
		}
	}

	fetchStatus := func(serverURL string) StatusResponse {
		t.Helper()
		resp, err := http.Get(serverURL + "/api/status")
		if err != nil {
			t.Fatalf("GET /api/status: %v", err)
		}
		defer resp.Body.Close()
		var st StatusResponse
		if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
			t.Fatalf("decode status: %v", err)
		}
		return st
	}

	// 1. Initial GET /api/status triggers first check automatically and persists cache.
	_ = fetchStatus(ts.URL)
	waitCheckDone(1)
	st1 := fetchStatus(ts.URL)
	if st1.SelfUpdate == nil || st1.SelfUpdate.Result == nil || !st1.SelfUpdate.Result.HasUpdate || st1.SelfUpdate.LastCheckedUnix != fakeNow.Unix() {
		t.Fatalf("expected persisted update result in status, got %+v", st1.SelfUpdate)
	}
	if _, err := os.Stat(selfUpdateCachePath(root)); err != nil {
		t.Fatalf("expected update-cache.json persisted: %v", err)
	}

	// 2. Within 24h (+12h), GET /api/status does NOT trigger another check.
	fakeNow = fakeNow.Add(12 * time.Hour)
	_ = fetchStatus(ts.URL)
	time.Sleep(30 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected no check within 24h, got calls=%d", got)
	}

	// 3. Restart App on same root at +12h: loads cache from disk and skips check within 24h.
	app2 := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	app2.selfUpdateMu.Lock()
	app2.autoUpdateEnabled = true
	app2.selfUpdateMu.Unlock()
	ts2 := httptest.NewServer(app2.routes())
	defer ts2.Close()

	st2 := fetchStatus(ts2.URL)
	time.Sleep(30 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected restarted App within 24h to reuse cache without checking, got calls=%d", got)
	}
	if st2.SelfUpdate == nil || st2.SelfUpdate.Result == nil || !st2.SelfUpdate.Result.HasUpdate {
		t.Fatalf("expected restarted App to report cached HasUpdate=true, got %+v", st2.SelfUpdate)
	}

	// Switch to app2 for remainder so app1 won't interfere.
	app = app2
	ts = ts2

	// 4. Missed 24h window (+25h from first check): triggers catch-up check automatically.
	fakeNow = fakeNow.Add(13 * time.Hour) // total +25h
	_ = fetchStatus(ts.URL)
	waitCheckDone(2)
	st3 := fetchStatus(ts.URL)
	if st3.SelfUpdate == nil || st3.SelfUpdate.LastCheckedUnix != fakeNow.Unix() {
		t.Fatalf("expected updated LastCheckedUnix=%d after catch-up, got %+v", fakeNow.Unix(), st3.SelfUpdate)
	}
	lastGoodUnix := fakeNow.Unix()

	// 5. Failure retry cooldown: error at +50h does NOT overwrite lastGoodUnix; +10m skipped; +65m retries and succeeds.
	fakeNow = fakeNow.Add(25 * time.Hour)
	atomic.StoreInt32(&shouldFail, 1)
	_ = fetchStatus(ts.URL)
	waitCheckDone(3)
	snapAfterFail := app.getSelfUpdateSnapshot()
	if snapAfterFail == nil || snapAfterFail.LastCheckedUnix != lastGoodUnix {
		t.Fatalf("failed check must preserve previous LastCheckedUnix=%d, got %+v", lastGoodUnix, snapAfterFail)
	}

	fakeNow = fakeNow.Add(10 * time.Minute)
	_ = fetchStatus(ts.URL)
	time.Sleep(30 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("expected retry within 1h cooldown to be skipped, got calls=%d", got)
	}

	fakeNow = fakeNow.Add(55 * time.Minute) // +65m from failure attempt
	atomic.StoreInt32(&shouldFail, 0)
	_ = fetchStatus(ts.URL)
	waitCheckDone(4)
	if snapAfterRetry := app.getSelfUpdateSnapshot(); snapAfterRetry == nil || snapAfterRetry.LastCheckedUnix != fakeNow.Unix() {
		t.Fatalf("expected LastCheckedUnix updated after cooldown retry, got %+v", snapAfterRetry)
	}

	// 6. Version upgrade invalidation: cached latestVersion <= AppVersion reports hasUpdate == false.
	app.selfUpdateMu.Lock()
	app.selfUpdateCache.Result.LatestVersion = AppVersion
	app.selfUpdateMu.Unlock()
	if snapUpgraded := app.getSelfUpdateSnapshot(); snapUpgraded == nil || snapUpgraded.Result == nil || snapUpgraded.Result.HasUpdate {
		t.Fatalf("expected HasUpdate=false when LatestVersion <= AppVersion, got %+v", snapUpgraded)
	}
}

func TestPickPreferredWlanIP(t *testing.T) {
	// 1. /var/run/wlan0 lease parsing
	if got := parseWlanRunIP([]byte("ip=192.168.0.102\nbroadcast=192.168.0.255\n")); got != "192.168.0.102" {
		t.Fatalf("parseWlanRunIP = %q, want 192.168.0.102", got)
	}
	if got := parseWlanRunIP([]byte("ip=127.0.0.1\n")); got != "" {
		t.Fatalf("expected loopback ignored, got %q", got)
	}

	// 2. /var/run/wlan0 bound IP beats plugin static alias listed first
	if got := pickPreferredWlanIP([]string{"192.168.0.250", "192.168.0.102"}, "192.168.0.102", "", ""); got != "192.168.0.102" {
		t.Fatalf("expected /var/run/wlan0 IP 192.168.0.102, got %q", got)
	}

	// 3. Stale /var/run/wlan0 ignored; dynamic or exact wlan0 label beats wlan0:0 alias
	ipAddrAlias := `2: wlan0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500
    inet 192.168.0.250/24 scope global wlan0:0
    inet 192.168.0.102/24 brd 192.168.0.255 scope global dynamic wlan0`
	if got := pickPreferredWlanIP([]string{"192.168.0.250", "192.168.0.102"}, "10.0.0.99", ipAddrAlias, ""); got != "192.168.0.102" {
		t.Fatalf("expected dynamic wlan0 IP 192.168.0.102, got %q", got)
	}

	// 4. Two static addresses on wlan0 -> route src selects active IP
	ipAddrStatic := `2: wlan0: <BROADCAST,MULTICAST,UP,LOWER_UP>
    inet 192.168.0.250/24 scope global wlan0:0
    inet 192.168.0.102/24 scope global wlan0`
	routeOut := "default via 192.168.0.1 dev wlan0\n192.168.0.0/24 dev wlan0 scope link src 192.168.0.102\n"
	if got := pickPreferredWlanIP([]string{"192.168.0.250", "192.168.0.102"}, "", ipAddrStatic, routeOut); got != "192.168.0.102" {
		t.Fatalf("expected route src 192.168.0.102, got %q", got)
	}

	// 5. Single IP fast path
	if got := pickPreferredWlanIP([]string{"192.168.31.150"}, "", "", ""); got != "192.168.31.150" {
		t.Fatalf("expected single IP 192.168.31.150, got %q", got)
	}
}

func TestGzipAndStaticAssets(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "Kindle", 0)
	_, _ = app.setRequirePin(true, false)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Disable automatic transparent decompression so we can inspect Content-Encoding: gzip directly.
	client := &http.Client{
		Transport: &http.Transport{DisableCompression: true},
	}

	assets := []struct {
		path string
		ct   string
	}{
		{"/", "text/html"},
		{"/assets/styles.css", "text/css"},
		{"/assets/medal-banner-mask.css", "text/css"},
		{"/assets/styles-device.css", "text/css"},
		{"/assets/styles-bookcase.css", "text/css"},
		{"/assets/styles-discover.css", "text/css"},
		{"/assets/medal-banner.js", "application/javascript"},
		{"/assets/app-snapshot.js", "application/javascript"},
		{"/assets/app-theme.js", "application/javascript"},
		{"/assets/app.js", "application/javascript"},
		{"/assets/notes-hub.js", "application/javascript"},
		{"/assets/reading-report.js", "application/javascript"},
		{"/assets/receipt-wallpaper.js", "application/javascript"},
	}

	for _, tc := range assets {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+tc.path, nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			t.Fatalf("GET %s status = %d, want 200 even behind PIN", tc.path, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, tc.ct) {
			resp.Body.Close()
			t.Fatalf("GET %s Content-Type = %q, want %q", tc.path, ct, tc.ct)
		}
		if ce := resp.Header.Get("Content-Encoding"); ce != "gzip" {
			resp.Body.Close()
			t.Fatalf("GET %s Content-Encoding = %q, want gzip", tc.path, ce)
		}
		zr, err := gzip.NewReader(resp.Body)
		if err != nil {
			resp.Body.Close()
			t.Fatalf("GET %s gzip.NewReader: %v", tc.path, err)
		}
		body, err := io.ReadAll(zr)
		_ = zr.Close()
		resp.Body.Close()
		if err != nil || len(body) == 0 {
			t.Fatalf("GET %s gunzip read failed: len=%d err=%v", tc.path, len(body), err)
		}

		if etag := resp.Header.Get("ETag"); strings.HasPrefix(tc.path, "/assets/") && etag != "" {
			req304, _ := http.NewRequest(http.MethodGet, ts.URL+tc.path, nil)
			req304.Header.Set("If-None-Match", etag)
			resp304, err := client.Do(req304)
			if err != nil {
				t.Fatalf("conditional GET %s: %v", tc.path, err)
			}
			resp304.Body.Close()
			if resp304.StatusCode != http.StatusNotModified {
				t.Fatalf("GET %s with ETag %s status = %d, want 304", tc.path, etag, resp304.StatusCode)
			}
		}
	}

	// Non-whitelisted asset -> 404
	r404, err := client.Get(ts.URL + "/assets/unknown.js")
	if err != nil {
		t.Fatalf("GET /assets/unknown.js: %v", err)
	}
	r404.Body.Close()
	if r404.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /assets/unknown.js = %d, want 404", r404.StatusCode)
	}

	// Binary PNG endpoint must skip gzip even when client asks for gzip.
	reqQR, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/qr.png", nil)
	reqQR.Header.Set("Accept-Encoding", "gzip")
	rQR, err := client.Do(reqQR)
	if err != nil {
		t.Fatalf("GET /api/qr.png: %v", err)
	}
	rQR.Body.Close()
	if ce := rQR.Header.Get("Content-Encoding"); ce != "" {
		t.Fatalf("expected binary /api/qr.png not gzipped, got Content-Encoding=%q", ce)
	}

	// Binary embedded receipt assets must skip gzip and carry valid file headers.
	binAssets := []struct {
		path  string
		ct    string
		magic string
	}{
		{"/assets/receipt-typewriter.woff2", "font/woff2", "wOF2"},
		{"/assets/legado-logo.png", "image/png", "\x89PNG\r\n\x1a\n"},
	}
	for _, tc := range binAssets {
		reqBin, _ := http.NewRequest(http.MethodGet, ts.URL+tc.path, nil)
		reqBin.Header.Set("Accept-Encoding", "gzip")
		respBin, err := client.Do(reqBin)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		binBody, readErr := io.ReadAll(respBin.Body)
		respBin.Body.Close()
		if readErr != nil || respBin.StatusCode != http.StatusOK {
			t.Fatalf("GET %s failed: status=%d err=%v", tc.path, respBin.StatusCode, readErr)
		}
		if ct := respBin.Header.Get("Content-Type"); !strings.Contains(ct, tc.ct) {
			t.Fatalf("GET %s Content-Type = %q, want %q", tc.path, ct, tc.ct)
		}
		if ce := respBin.Header.Get("Content-Encoding"); ce != "" {
			t.Fatalf("expected binary %s not gzipped, got Content-Encoding=%q", tc.path, ce)
		}
		if !strings.HasPrefix(string(binBody), tc.magic) {
			t.Fatalf("GET %s invalid magic header", tc.path)
		}
	}
}

func TestAllAnnotationsAndShelfBatchAPI(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	annDir := filepath.Join(root, "kindle-legado", "data", "progress")
	b1Dir := filepath.Join(root, "kindle-legado", "data", "books", "hash-b1")
	b2Dir := filepath.Join(root, "kindle-legado", "data", "books", "hash-b2")
	for _, d := range []string{stateDir, annDir, b1Dir, b2Dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("MkdirAll %s: %v", d, err)
		}
	}
	_ = os.WriteFile(filepath.Join(b1Dir, "santi.txt"), []byte("三体正文示例"), 0o644)
	_ = os.WriteFile(filepath.Join(b2Dir, "weicheng.txt"), []byte("围城正文示例"), 0o644)

	shelfJSON := `[
		{"id":"book-1","source":"local-book","bookUrl":"local://hash-b1","name":"三体","author":"刘慈欣","lastOpened":2000},
		{"id":"book-2","source":"local-book","bookUrl":"local://hash-b2","name":"围城","author":"钱钟书","lastOpened":1000}
	]`
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644)

	ann1JSON := `[
		{"kind":"note","chapter":"第一章","quote":"给岁月以文明","note":"震撼人心的宇宙观"},
		{"kind":"highlight","chapter":"第二章","quote":"弱小和无知不是生存的障碍"}
	]`
	ann2JSON := `[
		{"kind":"bookmark","chapter":"第一章","quote":"城外的人想冲进去"}
	]`
	_ = os.WriteFile(filepath.Join(annDir, "book-1.annotations.json"), []byte(ann1JSON), 0o644)
	_ = os.WriteFile(filepath.Join(annDir, "book-2.annotations.json"), []byte(ann2JSON), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 0)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Status includes totalAnnotationsCount (excluding bookmarks)
	stResp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	var st StatusResponse
	_ = json.NewDecoder(stResp.Body).Decode(&st)
	stResp.Body.Close()
	if st.TotalAnnotationsCount != 2 || st.ShelfCount != 2 {
		t.Fatalf("status counts = annotations:%d shelf:%d, want 2 / 2", st.TotalAnnotationsCount, st.ShelfCount)
	}

	// 2. Aggregated JSON (excludes bookmarks)
	annResp, err := http.Get(ts.URL + "/api/annotations")
	if err != nil {
		t.Fatalf("GET /api/annotations: %v", err)
	}
	var allRes AllAnnotationsResponse
	_ = json.NewDecoder(annResp.Body).Decode(&allRes)
	annResp.Body.Close()
	if !allRes.OK || allRes.TotalBooks != 1 || allRes.Total != 2 || allRes.Notes != 1 || allRes.Highlights != 1 || allRes.Bookmarks != 0 {
		t.Fatalf("unexpected AllAnnotationsResponse: %+v", allRes)
	}

	// 3. Combined Markdown & Obsidian ZIP (bookmarks excluded -> book-2 skipped)
	mdResp, err := http.Get(ts.URL + "/api/annotations?format=md")
	if err != nil {
		t.Fatalf("GET /api/annotations?format=md: %v", err)
	}
	mdBytes, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	if !strings.Contains(string(mdBytes), "给岁月以文明") || strings.Contains(string(mdBytes), "城外的人想冲进去") {
		t.Fatalf("combined markdown unexpected bookmark/contents: %s", string(mdBytes))
	}

	obsResp, err := http.Get(ts.URL + "/api/annotations?format=zip&style=obsidian")
	if err != nil {
		t.Fatalf("GET obsidian zip: %v", err)
	}
	obsBytes, _ := io.ReadAll(obsResp.Body)
	obsResp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(obsBytes), int64(len(obsBytes)))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("expected 1 file in obsidian zip (bookmarks excluded), err=%v len=%d", err, len(zr.File))
	}
	f0, _ := zr.File[0].Open()
	f0Bytes, _ := io.ReadAll(f0)
	_ = f0.Close()
	if !strings.HasPrefix(string(f0Bytes), "---\ntitle:") {
		t.Fatalf("expected obsidian YAML frontmatter, got: %s", string(f0Bytes))
	}

	// 4. Batch exportBooks ZIP
	expBooksResp, err := http.Post(ts.URL+"/api/shelf/batch", "application/json", strings.NewReader(`{"action":"exportBooks","ids":["book-1","book-2"]}`))
	if err != nil {
		t.Fatalf("POST exportBooks: %v", err)
	}
	expBooksBytes, _ := io.ReadAll(expBooksResp.Body)
	expBooksResp.Body.Close()
	bzr, err := zip.NewReader(bytes.NewReader(expBooksBytes), int64(len(expBooksBytes)))
	if err != nil || len(bzr.File) != 2 {
		t.Fatalf("expected 2 books in exportBooks zip, err=%v len=%d", err, len(bzr.File))
	}

	// 5. Batch exportAnnotations ZIP
	expNotesResp, err := http.Post(ts.URL+"/api/shelf/batch", "application/json", strings.NewReader(`{"action":"exportAnnotations","ids":["book-1"]}`))
	if err != nil {
		t.Fatalf("POST exportAnnotations: %v", err)
	}
	expNotesBytes, _ := io.ReadAll(expNotesResp.Body)
	expNotesResp.Body.Close()
	nzr, err := zip.NewReader(bytes.NewReader(expNotesBytes), int64(len(expNotesBytes)))
	if err != nil || len(nzr.File) != 1 {
		t.Fatalf("expected 1 annotation file in zip, err=%v len=%d", err, len(nzr.File))
	}

	// 6. Batch delete book-1 with purge=true
	delResp, err := http.Post(ts.URL+"/api/shelf/batch", "application/json", strings.NewReader(`{"action":"delete","ids":["book-1"],"purge":true}`))
	if err != nil {
		t.Fatalf("POST batch delete: %v", err)
	}
	var delOut struct {
		OK      bool `json:"ok"`
		Deleted int  `json:"deleted"`
	}
	_ = json.NewDecoder(delResp.Body).Decode(&delOut)
	delResp.Body.Close()
	if !delOut.OK || delOut.Deleted != 1 {
		t.Fatalf("unexpected delete response: %+v", delOut)
	}
	if _, err := os.Stat(b1Dir); !os.IsNotExist(err) {
		t.Fatalf("expected b1Dir cleaned up after batch delete")
	}
	if _, err := os.Stat(filepath.Join(annDir, "book-1.annotations.json")); !os.IsNotExist(err) {
		t.Fatalf("expected book-1 annotations cleaned up after batch delete")
	}
	if rem := ReadLegadoShelf(root); len(rem) != 1 || rem[0].ID != "book-2" {
		t.Fatalf("expected only book-2 remaining, got %+v", rem)
	}
}

func TestSelfUpdateSemverAndPoisonedCache(t *testing.T) {
	validCases := []string{"1.0.3", "v1.0.3", "V2.0", "1.2.3.4", "v1.0.3-beta.1"}
	for _, tc := range validCases {
		if !isValidSemver(tc) {
			t.Fatalf("expected isValidSemver(%q) == true", tc)
		}
	}
	invalidCases := []string{"'", "", "abc", "<html", "1", "v1", "1.a.2"}
	for _, tc := range invalidCases {
		if isValidSemver(tc) {
			t.Fatalf("expected isValidSemver(%q) == false", tc)
		}
	}

	jsSnippet := `suffix = '/releases/tag/' + parts.slice(4).join('/');`
	if got := extractReleaseTag(jsSnippet); got != "" {
		t.Fatalf("expected JS snippet ignored, got %q", got)
	}
	if got := extractReleaseTag("https://github.com/legadobox/releases/releases/tag/v1.0.3"); got != "v1.0.3" {
		t.Fatalf("extractReleaseTag valid URL = %q, want v1.0.3", got)
	}

	root := t.TempDir()
	cachePath := selfUpdateCachePath(root)
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	poisoned := `{"lastCheckedUnix":1765000000,"result":{"ok":true,"currentVersion":"1.0.0","latestVersion":"'","hasUpdate":false}}`
	if err := os.WriteFile(cachePath, []byte(poisoned), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := loadSelfUpdateCache(root)
	if loaded.LastCheckedUnix != 0 || loaded.Result != nil {
		t.Fatalf("expected poisoned disk cache discarded, got %+v", loaded)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 0)
	app.recordSelfUpdateResult(SelfUpdateCheckResult{OK: true, LatestVersion: "'"})
	if app.getSelfUpdateSnapshot() != nil {
		t.Fatalf("expected poisoned recordSelfUpdateResult ignored")
	}

	app.selfUpdateMu.Lock()
	app.selfUpdateCache = SelfUpdateCache{
		LastCheckedUnix: 1765000000,
		Result:          &SelfUpdateCheckResult{OK: true, LatestVersion: "'"},
	}
	app.selfUpdateMu.Unlock()
	if snap := app.getSelfUpdateSnapshot(); snap != nil {
		t.Fatalf("expected poisoned snapshot discarded, got %+v", snap)
	}
}

func TestSelfUpdateProxyAtomAndSkipOrphanTag(t *testing.T) {
	origAPI := selfUpdateAPIBase
	origGH := selfUpdateGitHubBase
	origProxies := selfUpdateProxyPrefixes
	defer func() {
		selfUpdateAPIBase = origAPI
		selfUpdateGitHubBase = origGH
		selfUpdateProxyPrefixes = origProxies
	}()

	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
	}))
	defer mockAPI.Close()

	mockProxy1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><script>suffix = '/releases/tag/' + parts.slice(4).join('/');</script></html>`))
	}))
	defer mockProxy1.Close()

	const expectedDigest = "4d16aa3dae3de56f2ce09af828f2dff78c5fb5a94c110c1a8c6c591ee1b1c88a"
	const atomXML = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1485276561/v2.1.1</id>
    <updated>2026-12-06T01:36:18Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/legadobox/releases/releases/tag/v2.1.1"/>
    <title>v2.1.1</title>
    <content type="html">&lt;p&gt;Orphan tag&lt;/p&gt;</content>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1485276561/v9.9.9</id>
    <updated>2026-12-06T13:49:43Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/legadobox/releases/releases/tag/v9.9.9"/>
    <title>LegadoBox v9.9.9</title>
    <content type="html">&lt;p&gt;Release v9.9.9&lt;/p&gt;&lt;ul&gt;&lt;li&gt;修复更新问题&lt;/li&gt;&lt;/ul&gt;</content>
  </entry>
</feed>`

	mockProxy2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases.atom"):
			w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
			_, _ = w.Write([]byte(atomXML))
		case strings.HasSuffix(r.URL.Path, "/v2.1.1/legado-box-kindle-v2.1.1.zip"):
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, "/v9.9.9/legado-box-kindle-v9.9.9.zip"):
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", "3301260")
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/v9.9.9/legado-box-kindle-v9.9.9.zip.sha256"):
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(expectedDigest + "  legado-box-kindle-v9.9.9.zip\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockProxy2.Close()

	selfUpdateAPIBase = mockAPI.URL
	selfUpdateGitHubBase = "https://github.com"
	selfUpdateProxyPrefixes = []string{mockProxy1.URL + "/", mockProxy2.URL + "/"}

	res, err := CheckSelfUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckSelfUpdate failed: %v", err)
	}
	if !res.OK || !res.HasUpdate || res.LatestVersion != "9.9.9" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.ExpectedSha256 != expectedDigest {
		t.Fatalf("ExpectedSha256 = %q, want %q", res.ExpectedSha256, expectedDigest)
	}
	if res.AssetSize != 3301260 {
		t.Fatalf("AssetSize = %d, want 3301260", res.AssetSize)
	}
	if !strings.Contains(res.ReleaseNotes, "- 修复更新问题") {
		t.Fatalf("expected parsed ReleaseNotes, got %q", res.ReleaseNotes)
	}
	if len(res.AcceleratedURLs) != 3 || !strings.HasPrefix(res.AcceleratedURLs[0], "https://cnb.cool/") {
		t.Fatalf("expected 3 AcceleratedURLs with CNB first, got %+v", res.AcceleratedURLs)
	}
}

func TestSelfUpdateLatestRedirectFallback(t *testing.T) {
	origAPI := selfUpdateAPIBase
	origGH := selfUpdateGitHubBase
	origProxies := selfUpdateProxyPrefixes
	defer func() {
		selfUpdateAPIBase = origAPI
		selfUpdateGitHubBase = origGH
		selfUpdateProxyPrefixes = origProxies
	}()

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + SelfUpdateRepo + "/releases/latest":
			http.Error(w, "upstream error", http.StatusInternalServerError)
		case "/" + SelfUpdateRepo + "/releases/latest":
			http.Redirect(w, r, "https://github.com/"+SelfUpdateRepo+"/releases/tag/v9.9.8", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()

	selfUpdateAPIBase = mockSrv.URL
	selfUpdateGitHubBase = mockSrv.URL
	selfUpdateProxyPrefixes = nil

	res, err := CheckSelfUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckSelfUpdate redirect fallback failed: %v", err)
	}
	if !res.OK || !res.HasUpdate || res.LatestVersion != "9.9.8" {
		t.Fatalf("unexpected fallback result: %+v", res)
	}
}

func TestDownloadSelfUpdateZipSkipsHTMLProxy(t *testing.T) {
	origProxies := selfUpdateProxyPrefixes
	defer func() {
		selfUpdateProxyPrefixes = origProxies
	}()

	validZip := buildTestSelfUpdateZip(t, true, true)

	proxy1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><body>proxy error</body></html>`))
	}))
	defer proxy1.Close()

	proxy2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("not-a-zip-archive-bytes"))
	}))
	defer proxy2.Close()

	proxy3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(validZip)
	}))
	defer proxy3.Close()

	selfUpdateProxyPrefixes = []string{proxy1.URL + "/", proxy2.URL + "/", proxy3.URL + "/"}
	dstPath := filepath.Join(t.TempDir(), "update.zip")
	rawURL := "https://github.com/" + SelfUpdateRepo + "/releases/download/v9.9.9/legado-box-kindle-v9.9.9.zip"

	if err := DownloadSelfUpdateZip(context.Background(), rawURL, dstPath); err != nil {
		t.Fatalf("DownloadSelfUpdateZip failed: %v", err)
	}
	got, err := os.ReadFile(dstPath)
	if err != nil {
		t.Fatalf("read downloaded zip: %v", err)
	}
	if !bytes.Equal(got, validZip) {
		t.Fatalf("downloaded bytes mismatch: len=%d want=%d", len(got), len(validZip))
	}
}

func TestEmbeddedRootCAsLoad(t *testing.T) {
	pemBytes := loadEmbeddedRootCAsPEM()
	if len(pemBytes) == 0 {
		t.Fatalf("expected non-empty embedded root CA PEM")
	}
	if !bytes.Contains(pemBytes, []byte("BEGIN CERTIFICATE")) {
		t.Fatalf("expected PEM certificate block in embedded root CAs")
	}
	if mergedRootCAs() == nil {
		t.Fatalf("expected mergedRootCAs() to return non-nil pool")
	}
}

func TestSelfUpdateLiveCheck(t *testing.T) {
	if os.Getenv("LEGADOBOX_LIVE_TEST") != "1" {
		t.Skip("set LEGADOBOX_LIVE_TEST=1 to run live self-update check")
	}
	res, err := CheckSelfUpdate(context.Background())
	if err != nil {
		t.Fatalf("live CheckSelfUpdate failed: %v", err)
	}
	if !res.OK || !isValidSemver(res.LatestVersion) || res.DownloadURL == "" || res.ExpectedSha256 == "" {
		t.Fatalf("unexpected live CheckSelfUpdate result: %+v", res)
	}
	t.Logf("live result: latest=%s size=%d sha256=%s url=%s", res.LatestVersion, res.AssetSize, res.ExpectedSha256, res.DownloadURL)
}

func TestHandleRestart(t *testing.T) {
	root := t.TempDir()
	origRestart := restartSelfFn
	defer func() { restartSelfFn = origRestart }()

	type restartCall struct {
		root string
		mode string
	}
	ch := make(chan restartCall, 1)
	restartSelfFn = func(r string, mode string) error {
		ch <- restartCall{root: r, mode: mode}
		return nil
	}

	app := newTestAppNoPin(root, 9527, "daemon", "Kindle", 0)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	getResp, err := http.Get(ts.URL + "/api/restart")
	if err != nil {
		t.Fatalf("GET /api/restart: %v", err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET /api/restart, got %d", getResp.StatusCode)
	}

	stResp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	var st StatusResponse
	if err := json.NewDecoder(stResp.Body).Decode(&st); err != nil {
		stResp.Body.Close()
		t.Fatalf("decode /api/status: %v", err)
	}
	stResp.Body.Close()
	if strings.TrimSpace(st.BootID) == "" {
		t.Fatalf("expected non-empty bootId in /api/status")
	}

	postResp, err := http.Post(ts.URL+"/api/restart", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/restart: %v", err)
	}
	var res map[string]any
	if err := json.NewDecoder(postResp.Body).Decode(&res); err != nil {
		postResp.Body.Close()
		t.Fatalf("decode /api/restart: %v", err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK || res["ok"] != true || res["mode"] != "daemon" {
		t.Fatalf("unexpected POST /api/restart response: status=%d res=%+v", postResp.StatusCode, res)
	}

	select {
	case call := <-ch:
		if call.root != root || call.mode != "daemon" {
			t.Fatalf("unexpected restartSelfFn call: %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("expected restartSelfFn to be called")
	}
}

func TestRunModePersistence(t *testing.T) {
	root := t.TempDir()

	// 1. Fresh app defaults to manual with 15m idle timeout
	app1 := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	st1 := app1.snapshotStatus()
	if st1.Mode != "manual" || st1.IdleTimeoutSec != 900 {
		t.Fatalf("expected initial manual 900s, got mode=%q idle=%d", st1.Mode, st1.IdleTimeoutSec)
	}

	// 2. Switch to daemon via POST /api/mode -> persists runMode=daemon in config.json
	ts := httptest.NewServer(app1.routes())
	resp, err := http.Post(ts.URL+"/api/mode?mode=daemon", "application/json", nil)
	if err != nil {
		ts.Close()
		t.Fatalf("POST /api/mode?mode=daemon: %v", err)
	}
	resp.Body.Close()
	ts.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on mode=daemon, got %d", resp.StatusCode)
	}
	if cfg := loadBoxConfig(root); cfg.RunMode != "daemon" {
		t.Fatalf("expected config.json runMode=daemon, got %q", cfg.RunMode)
	}

	// 3. Reopening with manual flag (e.g. LegadoBox.sh) restores persisted daemon mode
	app2 := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	st2 := app2.snapshotStatus()
	if st2.Mode != "daemon" || st2.IdleTimeoutSec != 0 {
		t.Fatalf("expected restored daemon 0s, got mode=%q idle=%d", st2.Mode, st2.IdleTimeoutSec)
	}

	// 4. Switch back to manual -> persists runMode=manual and fresh NewApp stays manual 900s
	ts2 := httptest.NewServer(app2.routes())
	resp2, err := http.Post(ts2.URL+"/api/mode?mode=manual", "application/json", nil)
	if err != nil {
		ts2.Close()
		t.Fatalf("POST /api/mode?mode=manual: %v", err)
	}
	resp2.Body.Close()
	ts2.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on mode=manual, got %d", resp2.StatusCode)
	}
	if cfg := loadBoxConfig(root); cfg.RunMode != "manual" {
		t.Fatalf("expected config.json runMode=manual, got %q", cfg.RunMode)
	}
	app3 := NewApp(root, 9527, "manual", "Kindle", 15*time.Minute)
	st3 := app3.snapshotStatus()
	if st3.Mode != "manual" || st3.IdleTimeoutSec != 900 {
		t.Fatalf("expected persisted manual 900s, got mode=%q idle=%d", st3.Mode, st3.IdleTimeoutSec)
	}

	// 5. Explicit daemon start (e.g. KUAL daemon) enters daemon and updates config.json
	app4 := NewApp(root, 9527, "daemon", "Kindle", 0)
	st4 := app4.snapshotStatus()
	if st4.Mode != "daemon" || st4.IdleTimeoutSec != 0 {
		t.Fatalf("expected explicit daemon 0s, got mode=%q idle=%d", st4.Mode, st4.IdleTimeoutSec)
	}
	if cfg := loadBoxConfig(root); cfg.RunMode != "daemon" {
		t.Fatalf("expected explicit daemon to persist runMode=daemon, got %q", cfg.RunMode)
	}
}

func TestReadingTimeV2CommaSeparatedBookDaily(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"卡拉马佐夫兄弟（套装上下册）","author":"陀思妥耶夫斯基","source":"local-book","bookUrl":"local://h1","lastOpened":200},
		{"id":"b2","name":"磨铁经典第4辑：飘（全2册）","author":"玛格丽特·米切尔","source":"local-book","bookUrl":"local://h2","lastOpened":100}
	]`), 0o644)

	now := time.Date(2026, 12, 7, 12, 16, 0, 0, time.Local)
	d2 := now.AddDate(0, 0, -2).Format("20060102")
	d1 := now.AddDate(0, 0, -1).Format("20060102")
	d0 := now.Format("20060102")

	v2Text := fmt.Sprintf("1 5640\n%s 1800\n%s 1602\n%s 2238\nyears\n2026 5640\nbooks\nb1 5638 \"卡拉马佐夫兄弟（套装上下册）\"\t%s:1800,%s:1600,%s:2238\nb2 2 \"磨铁经典第4辑：飘（全2册）\"\t%s:2\n",
		d2, d1, d0, d2, d1, d0, d1)
	if err := os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(v2Text), 0o644); err != nil {
		t.Fatal(err)
	}

	st := ReadLegadoReadingStats(root, now)
	if len(st.TopBooksRecent) != 2 {
		t.Fatalf("expected 2 recent books, got %d (%+v)", len(st.TopBooksRecent), st.TopBooksRecent)
	}
	if st.TopBooksRecent[0].ID != "b1" || st.TopBooksRecent[0].RecentSec != 5638 || st.TopBooksRecent[0].ActiveDays != 3 || st.TopBooksRecent[0].LastDate != d0 {
		t.Fatalf("unexpected TopBooksRecent[0]: %+v", st.TopBooksRecent[0])
	}
	if st.TopBooksRecent[1].ID != "b2" || st.TopBooksRecent[1].RecentSec != 2 {
		t.Fatalf("unexpected TopBooksRecent[1]: %+v", st.TopBooksRecent[1])
	}

	doc, ok := ParseReadingTimeV2Full([]byte(v2Text))
	if !ok {
		t.Fatal("ParseReadingTimeV2Full returned false")
	}
	formatted := string(FormatReadingTimeV2(doc))
	wantLine := fmt.Sprintf("b1 5638 \"卡拉马佐夫兄弟（套装上下册）\"\t%s:1800,%s:1600,%s:2238", d2, d1, d0)
	if !strings.Contains(formatted, wantLine) {
		t.Fatalf("expected comma-separated book daily line %q, got:\n%s", wantLine, formatted)
	}
	doc2, ok2 := ParseReadingTimeV2Full([]byte(formatted))
	if !ok2 || len(doc2.Books["b1"].Daily) != 3 || doc2.Books["b1"].Daily[d0] != 2238 {
		t.Fatalf("round-trip ParseReadingTimeV2Full failed: ok=%v book=%+v", ok2, doc2.Books["b1"])
	}
}

func TestIsTouchCapabilities(t *testing.T) {
	cases := []struct {
		name string
		ev   string
		abs  string
		want bool
	}{
		{"arm32_mt_only", "b", "2600000 00000000", true},
		{"arm32_mt_and_xy", "b", "26080000 00000003", true},
		{"arm64_mt_only", "b", "60000000000000", true},
		{"single_touch_xy", "b", "3", true},
		{"only_abs_x", "b", "1", false},
		{"power_button_no_abs", "3", "0", false},
		{"ev_abs_but_empty_abs", "8", "", false},
		{"empty", "", "", false},
		{"malformed", "zzzz", "xxxx", false},
	}
	for _, tc := range cases {
		if got := isTouchCapabilities(tc.ev, tc.abs); got != tc.want {
			t.Errorf("%s: isTouchCapabilities(%q, %q) = %v, want %v", tc.name, tc.ev, tc.abs, got, tc.want)
		}
	}
}

func TestRunQRGuard(t *testing.T) {
	// 1. Stability wait delays initial draw until screen stops changing
	{
		now := time.Unix(1700000000, 0)
		fullSeq := []uint64{1, 2, 3, 100, 100, 100}
		fullIdx := 0
		var drawnAt time.Time
		draws := 0
		opts := defaultQRGuardOpts(2500*time.Millisecond, 0)
		stats := runQRGuard(opts, qrGuardDeps{
			Now:   func() time.Time { return now },
			Sleep: func(d time.Duration) { now = now.Add(d) },
			HashFull: func() (uint64, bool) {
				v := fullSeq[len(fullSeq)-1]
				if fullIdx < len(fullSeq) {
					v = fullSeq[fullIdx]
					fullIdx++
				}
				return v, true
			},
			Draw: func() {
				draws++
				drawnAt = now
			},
		})
		if stats.Draws != 1 || draws != 1 {
			t.Fatalf("expected 1 draw after stability wait, got stats=%+v draws=%d", stats, draws)
		}
		if elapsed := drawnAt.Sub(time.Unix(1700000000, 0)); elapsed <= opts.InitialWait || elapsed >= opts.WaitStable {
			t.Fatalf("expected draw after stability (between %v and %v), got %v", opts.InitialWait, opts.WaitStable, elapsed)
		}
	}

	// 2. Partial refresh triggers heal redraw; subsequent unchanged polls do not redraw
	{
		now := time.Unix(1700000000, 0)
		rectHash := uint64(10)
		polls := 0
		drained := 0
		opts := defaultQRGuardOpts(0, 2*time.Second)
		stats := runQRGuard(opts, qrGuardDeps{
			Now:   func() time.Time { return now },
			Sleep: func(d time.Duration) { now = now.Add(d) },
			HashRect: func() (uint64, bool) {
				polls++
				if polls == 3 {
					rectHash = 999 // simulate partial refresh clobbering QR
				}
				return rectHash, true
			},
			Draw: func() {
				rectHash = 20 // freshly painted QR card
			},
			DrainTouch: func() { drained++ },
		})
		if stats.Draws != 2 || stats.Heals != 1 || drained != 1 || stats.AbortedByTouch || stats.AbortedInactive {
			t.Fatalf("unexpected heal stats: %+v drained=%d", stats, drained)
		}
	}

	// 3a. Touch during normal guard aborts immediately
	{
		now := time.Unix(1700000000, 0)
		polls := 0
		opts := defaultQRGuardOpts(0, 5*time.Second)
		stats := runQRGuard(opts, qrGuardDeps{
			Now:      func() time.Time { return now },
			Sleep:    func(d time.Duration) { now = now.Add(d) },
			HashRect: func() (uint64, bool) { return 42, true },
			Draw:     func() {},
			HasTouch: func() bool {
				polls++
				return polls >= 2
			},
		})
		if !stats.AbortedByTouch || stats.Draws != 1 || stats.Heals != 0 {
			t.Fatalf("expected abort on touch with 1 draw, got %+v", stats)
		}
	}

	// 3b. Touch during heal settle aborts WITHOUT redrawing over user input
	{
		now := time.Unix(1700000000, 0)
		touched := false
		rectHash := uint64(10)
		poll := 0
		opts := defaultQRGuardOpts(0, 5*time.Second)
		opts.HealSettle = 250 * time.Millisecond
		stats := runQRGuard(opts, qrGuardDeps{
			Now: func() time.Time { return now },
			Sleep: func(d time.Duration) {
				now = now.Add(d)
				if d == opts.HealSettle {
					touched = true
				}
			},
			HashRect: func() (uint64, bool) {
				poll++
				if poll == 2 {
					rectHash = 77
				}
				return rectHash, true
			},
			Draw:     func() {},
			HasTouch: func() bool { return touched },
		})
		if !stats.AbortedByTouch || stats.Draws != 1 || stats.Heals != 0 {
			t.Fatalf("expected abort during heal settle without redraw, got %+v", stats)
		}
	}

	// 4. StillActive == false aborts during wait or guard
	{
		now := time.Unix(1700000000, 0)
		opts := defaultQRGuardOpts(2*time.Second, 5*time.Second)
		statsWait := runQRGuard(opts, qrGuardDeps{
			Now:         func() time.Time { return now },
			Sleep:       func(d time.Duration) { now = now.Add(d) },
			Draw:        func() {},
			StillActive: func() bool { return false },
		})
		if !statsWait.AbortedInactive || statsWait.Draws != 0 {
			t.Fatalf("expected immediate abort when inactive before draw, got %+v", statsWait)
		}

		activeChecks := 0
		statsMid := runQRGuard(defaultQRGuardOpts(0, 5*time.Second), qrGuardDeps{
			Now:      func() time.Time { return now },
			Sleep:    func(d time.Duration) { now = now.Add(d) },
			HashRect: func() (uint64, bool) { return 1, true },
			Draw:     func() {},
			StillActive: func() bool {
				activeChecks++
				return activeChecks < 4
			},
		})
		if !statsMid.AbortedInactive || statsMid.Draws != 1 {
			t.Fatalf("expected abort mid-guard when inactive, got %+v", statsMid)
		}
	}

	// 5. Unreadable framebuffer falls back to timed redraws and respects touch
	{
		now := time.Unix(1700000000, 0)
		stats := runQRGuard(defaultQRGuardOpts(0, 10*time.Second), qrGuardDeps{
			Now:      func() time.Time { return now },
			Sleep:    func(d time.Duration) { now = now.Add(d) },
			HashRect: func() (uint64, bool) { return 0, false },
			Draw:     func() {},
		})
		if !stats.UsedFallback || stats.Draws != 3 || stats.Heals != 2 {
			t.Fatalf("expected fallback 3 draws / 2 heals, got %+v", stats)
		}

		start := time.Unix(1700000000, 0)
		now2 := start
		statsTouch := runQRGuard(defaultQRGuardOpts(0, 10*time.Second), qrGuardDeps{
			Now:      func() time.Time { return now2 },
			Sleep:    func(d time.Duration) { now2 = now2.Add(d) },
			HashRect: func() (uint64, bool) { return 0, false },
			Draw:     func() {},
			HasTouch: func() bool { return now2.Sub(start) >= 2*time.Second },
		})
		if !statsTouch.UsedFallback || !statsTouch.AbortedByTouch || statsTouch.Draws != 2 || statsTouch.Heals != 1 {
			t.Fatalf("expected fallback touch abort after 1st redraw, got %+v", statsTouch)
		}
	}
}

func TestWebAssetCacheBusting(t *testing.T) {
	app := newTestAppNoPin(t.TempDir(), 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / failed: status=%d err=%v", resp.StatusCode, err)
	}
	html := string(body)
	fingerprint := regexp.MustCompile(`data-ui-hash="([0-9a-f]{24})"`).FindStringSubmatch(html)
	if len(fingerprint) != 2 || !strings.Contains(html, `data-box-version="`+AppVersion+`"`) {
		t.Fatal("index missing UI fingerprint or running version")
	}
	statusResp, err := http.Get(ts.URL + "/api/status?passive=1")
	if err != nil {
		t.Fatal(err)
	}
	defer statusResp.Body.Close()
	var status struct {
		UIHash  string `json:"uiHash"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(statusResp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status.UIHash != fingerprint[1] || status.Version != AppVersion {
		t.Fatalf("status does not identify loaded UI: %+v", status)
	}
	for _, prefix := range []string{
		"/assets/styles.css?v=",
		"/assets/medal-banner-mask.css?v=",
		"/assets/styles-device.css?v=",
		"/assets/styles-bookcase.css?v=",
		"/assets/styles-discover.css?v=",
		"/assets/medal-banner.js?v=",
		"/assets/app-snapshot.js?v=",
		"/assets/app-theme.js?v=",
		"/assets/app.js?v=",
		"/assets/notes-hub.js?v=",
		"/assets/reading-report.js?v=",
		"/assets/receipt-wallpaper.js?v=",
		"/assets/receipt-typewriter.woff2?v=",
		"/assets/legado-logo.png?v=",
		"/assets/files.js?v=",
	} {
		if !strings.Contains(html, prefix) {
			t.Fatalf("index.html missing versioned asset URL %q", prefix)
		}
	}

	re := regexp.MustCompile(`/assets/app\.js\?v=[0-9a-f]{12}`)
	versionedPath := re.FindString(html)
	if versionedPath == "" {
		t.Fatalf("could not extract 12-hex-char versioned app.js URL from index.html")
	}

	for _, unversioned := range []string{"/assets/app.js", "/assets/app.js?v=stale"} {
		r, err := http.Get(ts.URL + unversioned)
		if err != nil {
			t.Fatalf("GET %s: %v", unversioned, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", unversioned, r.StatusCode)
		}
		if cc := r.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("GET %s Cache-Control = %q, want %q", unversioned, cc, "no-cache")
		}
	}

	rv, err := http.Get(ts.URL + versionedPath)
	if err != nil {
		t.Fatalf("GET %s: %v", versionedPath, err)
	}
	rv.Body.Close()
	if rv.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", versionedPath, rv.StatusCode)
	}
	if cc := rv.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("GET %s Cache-Control = %q, want immutable", versionedPath, cc)
	}
}

func TestIsLegadoProcessExcludesStagedWorker(t *testing.T) {
	if isLegadoProcess("kindle-worker", "/tmp/legado-box-worker-bin/kindle-worker /mnt/us/kindle-legado/data/source-state", "/tmp/legado-box-worker-bin/kindle-worker") {
		t.Fatal("staged worker in legado-box-worker-bin must not be treated as running kindle-legado app")
	}
	if isLegadoProcess("kindle-pages", "/dev/shm/legado-box-worker-bin/kindle-pages", "/dev/shm/legado-box-worker-bin/kindle-pages") {
		t.Fatal("staged kindle-pages in legado-box-worker-bin must not trigger lock")
	}
	if !isLegadoProcess("kindle-legado", "/var/run/kindle-legado-runtime/bin/kindlehf/kindle-legado", "") {
		t.Fatal("running kindle-legado must be detected")
	}
	if !isLegadoProcess("kindle-worker", "/mnt/us/kindle-legado/bin/kindlehf/kindle-worker", "") {
		t.Fatal("kindle-legado's own worker must be detected")
	}
}

func TestFormatImportFailureReason(t *testing.T) {
	const fallback = "自动解析未成功（可能因开源阅读版本更新导致接口变化），文件已保留在待导入书箱，请手动在开源阅读点击「导入 → USB 导入」"

	gotItem := formatImportFailureReason(fallback, "", []ImportBookOutcome{
		{Name: "历史的温度.epub", Status: "failed", Reason: "encrypted EPUB publications are unsupported"},
	})
	if !strings.Contains(gotItem, "历史的温度.epub") || !strings.Contains(gotItem, "META-INF/encryption.xml") {
		t.Fatalf("unexpected item failure reason: %q", gotItem)
	}

	gotDetail := formatImportFailureReason(fallback, `{"ok":false,"message":"encrypted EPUB publications are unsupported"}`, nil)
	if !strings.Contains(gotDetail, "检测到加密 EPUB") {
		t.Fatalf("unexpected detail failure reason: %q", gotDetail)
	}

	gotKill := formatImportFailureReason(fallback, "signal: killed", nil)
	if !strings.Contains(gotKill, "内存不足") {
		t.Fatalf("unexpected killed failure reason: %q", gotKill)
	}

	gotGeneric := formatImportFailureReason(fallback, `{"ok":true,"result":{"added":0,"unchanged":0,"failed":0}}`, nil)
	if gotGeneric != fallback {
		t.Fatalf("expected fallback when JSON has no error text, got %q", gotGeneric)
	}
}

func TestParseWorkerImportResponseErrorsArray(t *testing.T) {
	raw := `{"ok":true,"result":{"added":0,"unchanged":0,"errors":["历史的温度（6本套装）.epub: invalid EPUB image path"]}}`
	res, err := parseWorkerImportResponse([]byte(raw+"\n"), 1)
	if err == nil {
		t.Fatal("expected error when result.errors is non-empty")
	}
	if res.FailedCount != 1 || len(res.Items) != 1 {
		t.Fatalf("expected FailedCount=1 and 1 item, got %+v", res)
	}
	it := res.Items[0]
	if it.Name != "历史的温度（6本套装）.epub" || it.Status != "failed" || it.Reason != "invalid EPUB image path" {
		t.Fatalf("unexpected parsed error item: %+v", it)
	}
	msg := formatImportFailureReason("fallback", res.Detail, res.Items)
	if !strings.Contains(msg, "历史的温度（6本套装）.epub") || !strings.Contains(msg, "EPUB 图片路径非法") {
		t.Fatalf("unexpected formatted failure reason: %q", msg)
	}
}

func TestHumanizeImportErrorXMLAndToastCSS(t *testing.T) {
	if got := humanizeImportError("invalid EPUB XML root: Bad DOCTYPE DTD"); !strings.Contains(got, "DTD") {
		t.Fatalf("expected DTD hint, got %q", got)
	}
	if got := humanizeImportError("invalid epub xml"); !strings.Contains(got, "XML 结构异常") {
		t.Fatalf("expected XML structure hint, got %q", got)
	}
	if got := humanizeImportError("missing NCX map"); !strings.Contains(got, "NCX") {
		t.Fatalf("expected NCX hint, got %q", got)
	}
	cssBytes, err := os.ReadFile(filepath.Join("web", "styles.css"))
	if err != nil {
		t.Fatalf("read styles.css: %v", err)
	}
	css := string(cssBytes)
	idx := strings.Index(css, ".toast {")
	if idx < 0 {
		t.Fatal("missing .toast rule in web/styles.css")
	}
	end := strings.Index(css[idx:], "}")
	block := css[idx : idx+end]
	if strings.Contains(block, "white-space: nowrap") {
		t.Fatalf(".toast must wrap instead of nowrap: %s", block)
	}
	if !strings.Contains(block, "white-space: normal") || !strings.Contains(block, "overflow-wrap: anywhere") {
		t.Fatalf(".toast missing multi-line wrapping properties: %s", block)
	}
}

func TestInitialTabNoFlashBoot(t *testing.T) {
	htmlBytes, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	htmlStr := string(htmlBytes)
	headEnd := strings.Index(htmlStr, "</head>")
	if headEnd < 0 {
		t.Fatal("missing </head> in web/index.html")
	}
	head := htmlStr[:headEnd]
	for _, want := range []string{"data-init-tab", "data-init-mgmt", "is-booting"} {
		if !strings.Contains(head, want) {
			t.Fatalf("web/index.html <head> missing boot marker %q", want)
		}
	}

	cssBytes, err := os.ReadFile(filepath.Join("web", "styles.css"))
	if err != nil {
		t.Fatalf("read styles.css: %v", err)
	}
	cssStr := string(cssBytes)
	for _, want := range []string{
		"html.is-booting .nav-icon",
		`html.is-booting[data-init-tab="1"] #view1`,
		`html.is-booting[data-init-tab="0"] .nav-btn:nth-of-type(1)`,
		`html.is-booting[data-init-tab="1"] .nav-btn:nth-of-type(2)`,
		`html.is-booting[data-init-tab="2"] .nav-btn:nth-of-type(3)`,
		`html.is-booting[data-init-tab="3"] .nav-btn:nth-of-type(4)`,
		`html.is-booting[data-init-mgmt="files"] #mgmtPane_files`,
	} {
		if !strings.Contains(cssStr, want) {
			t.Fatalf("web/styles.css missing pre-paint boot rule %q", want)
		}
	}

	jsBytes, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	jsStr := string(jsBytes)
	for _, want := range []string{
		"function syncInitialTabVisual()",
		"syncInitialTabVisual();\nbootstrapApp();",
	} {
		if !strings.Contains(jsStr, want) {
			t.Fatalf("web/app.js missing %q", want)
		}
	}
}

func TestReadingReportYearAndBookshelf(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(progDir, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local)
	// Build 12 books across 2025 and 2026 to verify full Books list (not capped at 10) + YearSec + Finished
	var sb strings.Builder
	sb.WriteString("2 5000\n20261207 600\n20251201 300\nyears\n2025 300\n2026 600\nbooks\n")
	var shelfEntries []map[string]any
	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("b%02d", i)
		sec2026 := i * 10
		sec2025 := 100
		if i == 12 {
			// Only read in 2025
			sb.WriteString(fmt.Sprintf("%s %d \"%s\" 20251201:%d\n", id, sec2025, id, sec2025))
		} else {
			sb.WriteString(fmt.Sprintf("%s %d \"%s\" 20251201:%d,20261207:%d\n", id, sec2025+sec2026, id, sec2025, sec2026))
		}
		shelfEntries = append(shelfEntries, map[string]any{
			"id":      id,
			"bookUrl": "local://" + id,
			"name":    "Book " + id,
		})
	}
	if err := os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	shelfBytes, _ := json.Marshal(shelfEntries)
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), shelfBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(progDir, "b11.json"), []byte(`{"durChapterIndex":1,"finishedChapter":"尾声"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	st := ReadLegadoReadingStats(root, now)
	if len(st.Books) != 12 {
		t.Fatalf("expected all 12 books in Books, got %d", len(st.Books))
	}
	if len(st.TopBooksTotal) != 10 {
		t.Fatalf("expected TopBooksTotal to stay capped at 10, got %d", len(st.TopBooksTotal))
	}
	byID := map[string]ReadingBookStat{}
	for _, b := range st.Books {
		byID[b.ID] = b
	}
	if byID["b11"].YearSec != 110 || byID["b11"].TotalSec != 210 || !byID["b11"].Finished {
		t.Fatalf("unexpected b11 stat: %+v", byID["b11"])
	}
	if byID["b12"].YearSec != 0 || byID["b12"].TotalSec != 100 || byID["b12"].Finished {
		t.Fatalf("unexpected b12 stat: %+v", byID["b12"])
	}

	htmlBytes, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	htmlStr := string(htmlBytes)
	if strings.Contains(htmlStr, "reportPeriodSeg") || strings.Contains(htmlStr, "setReportPeriod(") {
		t.Fatal("the annual report should not offer other periods")
	}
	if !strings.Contains(htmlStr, `id="reportShowMedals"`) || !strings.Contains(htmlStr, "展示勋章") {
		t.Fatal("the annual report must offer a medal visibility switch")
	}

	repBytes, err := os.ReadFile(filepath.Join("web", "reading-report.js"))
	if err != nil {
		t.Fatal(err)
	}
	repStr := string(repBytes)
	for _, want := range []string{
		"READING REPORT",
		"本年书架",
		"共读 ",
		"Legado Plus × LegadoBox",
		"layoutReportQuote",
	} {
		if !strings.Contains(repStr, want) {
			t.Fatalf("web/reading-report.js missing %q", want)
		}
	}
	for _, forbid := range []string{"精读排行", "阅读志", "toLocaleDateString", "全部阅读报告", "全部书架"} {
		if strings.Contains(repStr, forbid) {
			t.Fatalf("web/reading-report.js still contains %q", forbid)
		}
	}
}

func TestWlanIPFallbackParsers(t *testing.T) {
	// BusyBox ifconfig format (inet addr:...) with loopback first
	busyboxOut := `lo        Link encap:Local Loopback
          inet addr:127.0.0.1  Mask:255.0.0.0
wlan0     Link encap:Ethernet  HWaddr 00:11:22:33:44:55
          inet addr:192.168.1.23  Bcast:192.168.1.255  Mask:255.255.255.0`
	if got := parseIfconfigIPv4(busyboxOut); got != "192.168.1.23" {
		t.Fatalf("parseIfconfigIPv4 busybox = %q, want 192.168.1.23", got)
	}

	// net-tools ifconfig format (inet ...) + link-local vs LAN IP preference
	netToolsOut := `usb0: flags=4163<UP,BROADCAST,RUNNING,MULTICAST>
        inet 169.254.1.2  netmask 255.255.0.0
wlan0: flags=4163<UP,BROADCAST,RUNNING,MULTICAST>
        inet 192.168.50.108  netmask 255.255.255.0  broadcast 192.168.50.255`
	if got := parseIfconfigIPv4(netToolsOut); got != "192.168.50.108" {
		t.Fatalf("parseIfconfigIPv4 net-tools = %q, want 192.168.50.108", got)
	}

	// Loopback / unspecified only -> empty
	if got := parseIfconfigIPv4("lo Link encap:Local Loopback\n inet addr:127.0.0.1 Mask:255.0.0.0"); got != "" {
		t.Fatalf("parseIfconfigIPv4 loopback only = %q, want empty", got)
	}

	// ip addr show without -4
	ipAddrOut := `1: lo: <LOOPBACK,UP>
    inet 127.0.0.1/8 scope host lo
    inet6 ::1/128 scope host
2: wlan0: <BROADCAST,MULTICAST,UP>
    inet 10.0.0.45/24 brd 10.0.0.255 scope global wlan0`
	if got := parseIPAddrIPv4(ipAddrOut); got != "10.0.0.45" {
		t.Fatalf("parseIPAddrIPv4 = %q, want 10.0.0.45", got)
	}

	// wpa_cli status
	wpaOut := "bssid=aa:bb:cc:dd:ee:ff\nssid=MyWiFi\nip_address=192.168.31.88\nwpa_state=COMPLETED\n"
	if got := parseWpaCliIPv4(wpaOut); got != "192.168.31.88" {
		t.Fatalf("parseWpaCliIPv4 = %q, want 192.168.31.88", got)
	}

	// isUnresolvedQRURL
	for _, u := range []string{"", "0.0.0.0", "http://0.0.0.0:9527", "http://127.0.0.1:9527", "http://localhost:9527"} {
		if !isUnresolvedQRURL(u) {
			t.Fatalf("isUnresolvedQRURL(%q) = false, want true", u)
		}
	}
	if isUnresolvedQRURL("http://192.168.1.50:9527") {
		t.Fatal("isUnresolvedQRURL(http://192.168.1.50:9527) = true, want false")
	}
}

func TestAutoImportBookSources(t *testing.T) {
	// 1. Parser checks
	noisyOK := "debug line\n" + `{"ok":true,"result":{"imported":3,"updated":2,"skipped":1,"total":10}}` + "\n"
	parsed, err := parseWorkerSourcesImportResponse([]byte(noisyOK))
	if err != nil {
		t.Fatalf("parseWorkerSourcesImportResponse valid: %v", err)
	}
	if !parsed.AutoImported || parsed.ImportedCount != 3 || parsed.UpdatedCount != 2 || parsed.SkippedCount != 1 || parsed.TotalCount != 10 {
		t.Fatalf("unexpected parsed result: %+v", parsed)
	}

	for _, bad := range []struct {
		raw      string
		wantHint string
	}{
		{`{"ok":false,"message":"SOURCE_IMPORT_TOO_LARGE: source file exceeds 16 MiB"}`, "16 MiB"},
		{`{"ok":false,"message":"SOURCE_IMPORT_EMPTY: no valid book source entries"}`, "未检测到有效书源"},
		{`{"ok":false,"error":"SOURCE_IMPORT_JSON: invalid syntax"}`, "JSON 结构"},
	} {
		if _, pErr := parseWorkerSourcesImportResponse([]byte(bad.raw)); pErr == nil {
			t.Fatalf("expected parse error for %s", bad.raw)
		} else {
			msg := formatSourceImportFailureReason("fallback", pErr.Error())
			if !strings.Contains(msg, bad.wantHint) {
				t.Fatalf("formatSourceImportFailureReason(%q) = %q, want substring %q", pErr.Error(), msg, bad.wantHint)
			}
		}
	}

	// 2. HTTP endpoint wiring
	root := t.TempDir()
	origImport := runBookSourcesImportFn
	defer func() { runBookSourcesImportFn = origImport }()

	calls := 0
	var nextResult SourceImportResult
	runBookSourcesImportFn = func(_, _ string) SourceImportResult {
		calls++
		return nextResult
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", 15*time.Minute)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// POST /api/sources/import when sources.json missing -> 404
	missResp, err := http.Post(ts.URL+"/api/sources/import", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/sources/import missing: %v", err)
	}
	missResp.Body.Close()
	if missResp.StatusCode != http.StatusNotFound || calls != 0 {
		t.Fatalf("expected 404 and 0 calls when sources.json missing, got status=%d calls=%d", missResp.StatusCode, calls)
	}

	// POST /api/sources -> triggers auto-import and returns autoImported=true
	nextResult = SourceImportResult{AutoImported: true, ImportedCount: 2, TotalCount: 2}
	r1, err := http.Post(ts.URL+"/api/sources", "application/json", bytes.NewBufferString(`{"mode":"replace","rawJson":"[{\"bookSourceUrl\":\"https://s1.example\",\"bookSourceName\":\"S1\",\"enabled\":true},{\"bookSourceUrl\":\"https://s2.example\",\"bookSourceName\":\"S2\",\"enabled\":true}]"}`))
	if err != nil {
		t.Fatalf("POST /api/sources: %v", err)
	}
	var res1 map[string]any
	_ = json.NewDecoder(r1.Body).Decode(&res1)
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK || res1["autoImported"] != true || calls != 1 {
		t.Fatalf("expected autoImported=true and calls=1, got status=%d calls=%d res=%+v", r1.StatusCode, calls, res1)
	}
	wi, _ := res1["workerImport"].(map[string]any)
	if wi == nil || wi["importedCount"] != float64(2) {
		t.Fatalf("expected workerImport counts, got %+v", res1["workerImport"])
	}

	// Fallback returns 200 with autoImported=false + fallbackReason
	nextResult = SourceImportResult{AutoImported: false, FallbackReason: "开源阅读运行中，书源已保存到 inbox/sources.json"}
	r2, err := http.Post(ts.URL+"/api/sources", "application/json", bytes.NewBufferString(`{"mode":"merge","rawJson":"[{\"bookSourceUrl\":\"https://s3.example\",\"bookSourceName\":\"S3\",\"enabled\":true}]"}`))
	if err != nil {
		t.Fatalf("POST /api/sources fallback: %v", err)
	}
	var res2 map[string]any
	_ = json.NewDecoder(r2.Body).Decode(&res2)
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK || res2["autoImported"] != false || !strings.Contains(fmt.Sprint(res2["fallbackReason"]), "开源阅读运行中") || calls != 2 {
		t.Fatalf("unexpected fallback response: status=%d calls=%d res=%+v", r2.StatusCode, calls, res2)
	}

	// PATCH /api/sources -> triggers auto-import
	nextResult = SourceImportResult{AutoImported: true, UpdatedCount: 1, TotalCount: 3}
	patchReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/sources", bytes.NewBufferString(`{"index":0,"enabled":false}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil {
		t.Fatalf("PATCH /api/sources: %v", err)
	}
	var patchRes map[string]any
	_ = json.NewDecoder(patchResp.Body).Decode(&patchRes)
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK || patchRes["autoImported"] != true || calls != 3 {
		t.Fatalf("unexpected PATCH response: status=%d calls=%d res=%+v", patchResp.StatusCode, calls, patchRes)
	}

	// POST /api/sources/batch enable -> triggers auto-import
	batchEnResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json", bytes.NewBufferString(`{"action":"enable","indices":[0,1]}`))
	if err != nil {
		t.Fatalf("POST /api/sources/batch enable: %v", err)
	}
	var batchEnRes map[string]any
	_ = json.NewDecoder(batchEnResp.Body).Decode(&batchEnRes)
	batchEnResp.Body.Close()
	if batchEnResp.StatusCode != http.StatusOK || batchEnRes["autoImported"] != true || calls != 4 {
		t.Fatalf("unexpected batch enable response: status=%d calls=%d res=%+v", batchEnResp.StatusCode, calls, batchEnRes)
	}

	// POST /api/sources/import -> triggers on-demand import
	impResp, err := http.Post(ts.URL+"/api/sources/import", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/sources/import: %v", err)
	}
	var impRes map[string]any
	_ = json.NewDecoder(impResp.Body).Decode(&impRes)
	impResp.Body.Close()
	if impResp.StatusCode != http.StatusOK || impRes["autoImported"] != true || calls != 5 {
		t.Fatalf("unexpected /api/sources/import response: status=%d calls=%d res=%+v", impResp.StatusCode, calls, impRes)
	}

	// DELETE /api/sources (405) and batch delete (400) MUST NOT call runBookSourcesImportFn
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/sources?index=0", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE /api/sources: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusMethodNotAllowed || calls != 5 {
		t.Fatalf("DELETE /api/sources should return 405 without auto-import: status=%d calls=%d", delResp.StatusCode, calls)
	}

	batchDelResp, err := http.Post(ts.URL+"/api/sources/batch", "application/json", bytes.NewBufferString(`{"action":"delete","indices":[0]}`))
	if err != nil {
		t.Fatalf("POST /api/sources/batch delete: %v", err)
	}
	batchDelResp.Body.Close()
	if batchDelResp.StatusCode != http.StatusBadRequest || calls != 5 {
		t.Fatalf("batch delete should return 400 without auto-import: status=%d calls=%d", batchDelResp.StatusCode, calls)
	}
}

func TestLegadoStartStopEndpoints(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Removed /api/backup-data must return 404
	bkResp, err := http.Get(ts.URL + "/api/backup-data")
	if err != nil {
		t.Fatalf("GET /api/backup-data: %v", err)
	}
	bkResp.Body.Close()
	if bkResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for removed /api/backup-data, got %d", bkResp.StatusCode)
	}

	// Method checks
	for _, ep := range []string{"/api/legado/start", "/api/legado/stop"} {
		resp, err := http.Get(ts.URL + ep)
		if err != nil {
			t.Fatalf("GET %s: %v", ep, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405 for GET %s, got %d", ep, resp.StatusCode)
		}
	}

	origStart := startLegadoFn
	origStop := stopLegadoFn
	defer func() {
		startLegadoFn = origStart
		stopLegadoFn = origStop
	}()

	// Mock start success
	startLegadoFn = func(gotRoot string) (string, error) {
		if gotRoot != root {
			t.Fatalf("unexpected root: %q", gotRoot)
		}
		return "开源阅读已打开", nil
	}
	rStart, err := http.Post(ts.URL+"/api/legado/start", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/legado/start: %v", err)
	}
	var resStart map[string]any
	_ = json.NewDecoder(rStart.Body).Decode(&resStart)
	rStart.Body.Close()
	if rStart.StatusCode != http.StatusOK || resStart["ok"] != true || resStart["legadoRunning"] != true || resStart["message"] != "开源阅读已打开" {
		t.Fatalf("unexpected start response: status=%d body=%+v", rStart.StatusCode, resStart)
	}

	// Mock start conflict (e.g., locked screen / KOReader active)
	startLegadoFn = func(string) (string, error) {
		return "", &legadoControlError{
			Status: http.StatusConflict,
			Msg:    "Kindle 当前处于锁屏/屏保状态，请先唤醒屏幕后再打开",
		}
	}
	rConflict, err := http.Post(ts.URL+"/api/legado/start", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/legado/start conflict: %v", err)
	}
	var resConflict map[string]any
	_ = json.NewDecoder(rConflict.Body).Decode(&resConflict)
	rConflict.Body.Close()
	if rConflict.StatusCode != http.StatusConflict || !strings.Contains(fmt.Sprint(resConflict["error"]), "锁屏/屏保") {
		t.Fatalf("unexpected conflict response: status=%d body=%+v", rConflict.StatusCode, resConflict)
	}

	// Mock stop success
	stopLegadoFn = func(gotRoot string) (string, error) {
		if gotRoot != root {
			t.Fatalf("unexpected root: %q", gotRoot)
		}
		return "开源阅读已安全退出", nil
	}
	rStop, err := http.Post(ts.URL+"/api/legado/stop", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/legado/stop: %v", err)
	}
	var resStop map[string]any
	_ = json.NewDecoder(rStop.Body).Decode(&resStop)
	rStop.Body.Close()
	if rStop.StatusCode != http.StatusOK || resStop["ok"] != true || resStop["legadoRunning"] != false || resStop["message"] != "开源阅读已安全退出" {
		t.Fatalf("unexpected stop response: status=%d body=%+v", rStop.StatusCode, resStop)
	}
}

func TestDeviceControlAndShutdownAirplaneEndpoints(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	origGetLight := getDeviceLightFn
	origSetLight := setDeviceLightFn
	origRefresh := refreshScreenFn
	origLock := lockKindleFn
	origRunning := isLegadoRunningFn
	origAirplane := enableAirplaneModeFn
	defer func() {
		getDeviceLightFn = origGetLight
		setDeviceLightFn = origSetLight
		refreshScreenFn = origRefresh
		lockKindleFn = origLock
		isLegadoRunningFn = origRunning
		enableAirplaneModeFn = origAirplane
	}()

	curLight := DeviceLightState{
		HasFrontlight: true,
		Frontlight:    10,
		MaxFrontlight: 24,
		HasWarmth:     true,
		Warmth:        4,
		MaxWarmth:     24,
	}
	getDeviceLightFn = func() (DeviceLightState, error) {
		return curLight, nil
	}
	setDeviceLightFn = func(frontlight, warmth *int) (DeviceLightState, error) {
		if frontlight != nil {
			curLight.Frontlight = *frontlight
		}
		if warmth != nil {
			curLight.Warmth = *warmth
		}
		return curLight, nil
	}

	// GET /api/device/light
	rGet, err := http.Get(ts.URL + "/api/device/light")
	if err != nil {
		t.Fatalf("GET /api/device/light: %v", err)
	}
	var getBody struct {
		OK    bool             `json:"ok"`
		Light DeviceLightState `json:"light"`
	}
	_ = json.NewDecoder(rGet.Body).Decode(&getBody)
	rGet.Body.Close()
	if rGet.StatusCode != http.StatusOK || !getBody.OK || getBody.Light.Frontlight != 10 || getBody.Light.Warmth != 4 {
		t.Fatalf("unexpected GET light response: status=%d body=%+v", rGet.StatusCode, getBody)
	}

	// Invalid POST payloads -> 400
	for _, body := range []string{`{}`, `{"frontlight":-1}`, `{"frontlight":25}`, `{"warmth":25}`} {
		rBad, err := http.Post(ts.URL+"/api/device/light", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST invalid %s: %v", body, err)
		}
		rBad.Body.Close()
		if rBad.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", body, rBad.StatusCode)
		}
	}

	// Valid POST /api/device/light
	rSet, err := http.Post(ts.URL+"/api/device/light", "application/json", strings.NewReader(`{"frontlight":18,"warmth":12}`))
	if err != nil {
		t.Fatalf("POST /api/device/light: %v", err)
	}
	var setBody struct {
		OK    bool             `json:"ok"`
		Light DeviceLightState `json:"light"`
	}
	_ = json.NewDecoder(rSet.Body).Decode(&setBody)
	rSet.Body.Close()
	if rSet.StatusCode != http.StatusOK || !setBody.OK || setBody.Light.Frontlight != 18 || setBody.Light.Warmth != 12 {
		t.Fatalf("unexpected POST light response: status=%d body=%+v", rSet.StatusCode, setBody)
	}

	// POST /api/device/refresh: blocked while legado running, allowed otherwise
	var refreshed atomic.Int32
	refreshScreenFn = func() error {
		refreshed.Add(1)
		return nil
	}
	isLegadoRunningFn = func() bool { return true }
	rRefLock, err := http.Post(ts.URL+"/api/device/refresh", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/device/refresh running: %v", err)
	}
	rRefLock.Body.Close()
	if rRefLock.StatusCode != http.StatusConflict || refreshed.Load() != 0 {
		t.Fatalf("expected 409 when running, got status=%d refreshed=%d", rRefLock.StatusCode, refreshed.Load())
	}

	isLegadoRunningFn = func() bool { return false }
	rRefOK, err := http.Post(ts.URL+"/api/device/refresh", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/device/refresh idle: %v", err)
	}
	rRefOK.Body.Close()
	if rRefOK.StatusCode != http.StatusOK || refreshed.Load() != 1 {
		t.Fatalf("expected 200 and refreshed=1, got status=%d refreshed=%d", rRefOK.StatusCode, refreshed.Load())
	}

	// POST /api/device/lock
	lockKindleFn = func() (string, error) { return "已发送锁屏休眠指令", nil }
	rLock, err := http.Post(ts.URL+"/api/device/lock", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/device/lock: %v", err)
	}
	var lockRes map[string]any
	_ = json.NewDecoder(rLock.Body).Decode(&lockRes)
	rLock.Body.Close()
	if rLock.StatusCode != http.StatusOK || lockRes["ok"] != true {
		t.Fatalf("unexpected lock response: status=%d body=%+v", rLock.StatusCode, lockRes)
	}

	// POST /api/shutdown without airplaneMode -> does NOT call enableAirplaneModeFn
	var airplaneCalls atomic.Int32
	enableAirplaneModeFn = func() error {
		airplaneCalls.Add(1)
		return nil
	}
	rSD1, err := http.Post(ts.URL+"/api/shutdown", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/shutdown plain: %v", err)
	}
	rSD1.Body.Close()
	if rSD1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for plain shutdown, got %d", rSD1.StatusCode)
	}
	select {
	case <-app.shutdownCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected app shutdown after plain /api/shutdown")
	}
	if airplaneCalls.Load() != 0 {
		t.Fatalf("expected airplaneMode not called for plain shutdown, got %d", airplaneCalls.Load())
	}

	// POST /api/shutdown with {"airplaneMode":true} -> calls enableAirplaneModeFn
	app2 := newTestAppNoPin(root, 9528, "manual", "Kindle", time.Hour)
	ts2 := httptest.NewServer(app2.routes())
	defer ts2.Close()

	rSD2, err := http.Post(ts2.URL+"/api/shutdown", "application/json", strings.NewReader(`{"airplaneMode":true}`))
	if err != nil {
		t.Fatalf("POST /api/shutdown airplane: %v", err)
	}
	var sd2Body map[string]any
	_ = json.NewDecoder(rSD2.Body).Decode(&sd2Body)
	rSD2.Body.Close()
	if rSD2.StatusCode != http.StatusOK || sd2Body["airplaneMode"] != true {
		t.Fatalf("unexpected airplane shutdown response: status=%d body=%+v", rSD2.StatusCode, sd2Body)
	}
	select {
	case <-app2.shutdownCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected app2 shutdown after airplane /api/shutdown")
	}
	if airplaneCalls.Load() != 1 {
		t.Fatalf("expected airplaneMode called once, got %d", airplaneCalls.Load())
	}
}

func TestHealthEndpointAndWatchIdleModeSwitch(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "daemon", "Kindle", 0)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// POST /api/health -> 405
	postResp, err := http.Post(ts.URL+"/api/health", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/health: %v", err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /api/health, got %d", postResp.StatusCode)
	}

	// Health identifies the same device as discovery, even before authentication.
	getResp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	var hb struct {
		OK       bool   `json:"ok"`
		BootID   string `json:"bootId"`
		DeviceID string `json:"deviceId"`
		Version  string `json:"version"`
		Mode     string `json:"mode"`
	}
	if err := json.NewDecoder(getResp.Body).Decode(&hb); err != nil {
		getResp.Body.Close()
		t.Fatalf("decode /api/health: %v", err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK || !hb.OK || hb.BootID != app.bootID || hb.Version != AppVersion || hb.Mode != "daemon" {
		t.Fatalf("unexpected /api/health payload: status=%d body=%+v", getResp.StatusCode, hb)
	}
	if hb.DeviceID == "" || hb.DeviceID != app.buildSelfPeerInfo().DeviceID {
		t.Fatalf("health and discovery disagree on device ID: %q", hb.DeviceID)
	}

	// watchIdle stays alive in daemon mode, then wakes up on mode switch to manual and triggers shutdown.
	go app.watchIdle()
	select {
	case <-app.shutdownCh:
		t.Fatalf("did not expect shutdown while in daemon mode")
	case <-time.After(100 * time.Millisecond):
	}

	app.mu.Lock()
	app.mode = "manual"
	app.idleTimeout = 80 * time.Millisecond
	app.lastActive = time.Now().Add(-time.Second)
	app.mu.Unlock()
	app.notifyModeChange()

	select {
	case <-app.shutdownCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected watchIdle to shut down after switching to manual mode")
	}
}
