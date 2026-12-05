package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUDPDiscovery(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.2.0\n"), 0o644)

	app := NewApp(root, 18951, "daemon", "TestKindle", 0)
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
	if resp.Magic != DiscoverMagicResp || resp.Nonce != "abc123" || resp.LegadoVersion != "0.2.0" || resp.Port != 18951 {
		t.Fatalf("unexpected discovery reply: %+v", resp)
	}
}

func TestMDNSResponse(t *testing.T) {
	var q bytes.Buffer
	var hdr [12]byte
	binary.BigEndian.PutUint16(hdr[4:6], 1) // QDCOUNT=1
	q.Write(hdr[:])
	writeDNSName(&q, "kindle.local")
	var qtail [4]byte
	binary.BigEndian.PutUint16(qtail[0:2], 1) // QTYPE=A
	binary.BigEndian.PutUint16(qtail[2:4], 1) // QCLASS=IN
	q.Write(qtail[:])

	ip := net.ParseIP("192.168.31.150").To4()
	resp, ok := buildMDNSResponseIfMatched(q.Bytes(), []string{"legado.local", "kindle.local"}, ip)
	if !ok {
		t.Fatalf("expected mDNS match for kindle.local")
	}
	if len(resp) < 16 || binary.BigEndian.Uint16(resp[2:4]) != 0x8400 || binary.BigEndian.Uint16(resp[6:8]) != 1 {
		t.Fatalf("unexpected mDNS response header: %x", resp[:12])
	}
	if !bytes.Equal(resp[len(resp)-4:], []byte{192, 168, 31, 150}) {
		t.Fatalf("expected trailing IPv4 192.168.31.150, got %v", resp[len(resp)-4:])
	}

	// legado.local query
	var qLegado bytes.Buffer
	qLegado.Write(hdr[:])
	writeDNSName(&qLegado, "legado.local")
	qLegado.Write(qtail[:])
	if _, ok := buildMDNSResponseIfMatched(qLegado.Bytes(), []string{"legado.local", "kindle.local"}, ip); !ok {
		t.Fatalf("expected mDNS match for legado.local")
	}

	// Non-matching hostname ignored
	var qOther bytes.Buffer
	qOther.Write(hdr[:])
	writeDNSName(&qOther, "printer.local")
	qOther.Write(qtail[:])
	if _, ok := buildMDNSResponseIfMatched(qOther.Bytes(), []string{"legado.local", "kindle.local"}, ip); ok {
		t.Fatalf("expected no match for printer.local")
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

	app := NewApp(root, 18951, "manual", "Kindle", 15*time.Minute)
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
	app := NewApp(root, 18951, "manual", "Kindle", 15*time.Minute)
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

	// Delete index 1
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/sources?index=1", nil)
	delResp, _ := http.DefaultClient.Do(delReq)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting source, got %d", delResp.StatusCode)
	}
	if countSourcesFile(root) != 2 {
		t.Fatalf("expected 2 sources remaining")
	}
}

func TestWallpapersFontsBackupAndMode(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "shelf.db"), []byte("shelf"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "fonts", "LXGWWenKai-Regular.ttf"), []byte("builtin-font"), 0o644)

	app := NewApp(root, 18951, "manual", "Kindle", 15*time.Minute)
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

	// Protect built-in font
	delBuiltin, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/fonts?name=LXGWWenKai-Regular.ttf", nil)
	dbResp, _ := http.DefaultClient.Do(delBuiltin)
	dbResp.Body.Close()
	if dbResp.StatusCode == http.StatusOK {
		t.Fatalf("expected built-in font deletion to be blocked")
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
	if st.Mode != "daemon" || st.Version != "2.0.0" || st.WallpapersCount != 1 || st.CustomFontsCount != 1 {
		t.Fatalf("unexpected status after mode switch: %+v", st)
	}

	// Backup data zip
	bkResp, err := http.Get(ts.URL + "/api/backup-data")
	if err != nil {
		t.Fatalf("GET /api/backup-data: %v", err)
	}
	bkBytes, _ := io.ReadAll(bkResp.Body)
	bkResp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(bkBytes), int64(len(bkBytes)))
	if err != nil || len(zr.File) == 0 {
		t.Fatalf("invalid backup zip: err=%v files=%d", err, len(zr.File))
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

	app := NewApp(root, 18951, "manual", "Kindle", 15*time.Minute)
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
	if !upRes.OK || upRes.OldVersion != "0.1.0" || upRes.NewVersion != "0.2.0" || upRes.BackupName == "" {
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

	rbReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/rollback", nil)
	rbResp, err := http.DefaultClient.Do(rbReq)
	if err != nil {
		t.Fatalf("rollback request: %v", err)
	}
	defer rbResp.Body.Close()
	if rbResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(rbResp.Body)
		t.Fatalf("expected 200 OK rollback, got %d: %s", rbResp.StatusCode, string(b))
	}
	if v := ReadLegadoVersion(root); v != "0.1.0" {
		t.Fatalf("expected VERSION 0.1.0 after rollback, got %q", v)
	}
}

func TestIdleShutdown(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 18951, "manual", "Kindle", 200*time.Millisecond)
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

	app := NewApp(root, 18951, "manual", "Kindle", 15*time.Minute)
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
	app := NewApp(root, 18951, "manual", "Kindle", 15*time.Minute)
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
	if parsed, err := parseWorkerImportResponse([]byte(`{"ok":true,"result":{"added":0,"unchanged":0,"failed":1}}`+"\n"), 1); err == nil || parsed.FailedCount != 1 {
		t.Fatalf("expected error with FailedCount=1, got %+v err=%v", parsed, err)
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
