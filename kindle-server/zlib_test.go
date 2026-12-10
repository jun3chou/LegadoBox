package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestZLibNormalizeDomains(t *testing.T) {
	if _, err := normalizeZLibDomains([]string{"http://example.com"}); err == nil {
		t.Fatal("expected http scheme to be rejected")
	}
	if _, err := normalizeZLibDomains([]string{"https://a.example.com/path"}); err == nil {
		t.Fatal("expected domain with path to be rejected")
	}
	if _, err := normalizeZLibDomains([]string{"https://a.example.com", "https://b.example.com", "https://c.example.com", "https://d.example.com"}); err == nil {
		t.Fatal("expected more than 3 domains to be rejected")
	}

	got, err := normalizeZLibDomains([]string{" https://Mirror1.example.com/ ", "", "mirror1.example.com", "mirror2.example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != "https://mirror1.example.com" || got[1] != "https://mirror2.example.com" {
		t.Fatalf("unexpected normalized domains: %#v", got)
	}
}

func TestZLibParseCookieInput(t *testing.T) {
	id, key, err := parseZLibCookieInput("Cookie: foo=bar; remix_userid=12345; remix_userkey=secretKey;", "", "")
	if err != nil {
		t.Fatalf("header cookie parse failed: %v", err)
	}
	if id != "12345" || key != "secretKey" {
		t.Fatalf("unexpected header parse result: id=%q key=%q", id, key)
	}

	netscape := "# Netscape HTTP Cookie File\n.z.example\tTRUE\t/\tTRUE\t0\tremix_userid\t9988\n.z.example\tTRUE\t/\tTRUE\t0\tremix_userkey\tabcdef\n"
	id, key, err = parseZLibCookieInput(netscape, "", "")
	if err != nil {
		t.Fatalf("netscape cookie parse failed: %v", err)
	}
	if id != "9988" || key != "abcdef" {
		t.Fatalf("unexpected netscape parse result: id=%q key=%q", id, key)
	}

	if _, _, err := parseZLibCookieInput("only=noise", "", ""); err == nil {
		t.Fatal("expected missing remix credentials to fail")
	}
}

func withMockZLibTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	prev := zlibTransportFactory
	zlibTransportFactory = func(_ string) (http.RoundTripper, error) {
		return rt, nil
	}
	t.Cleanup(func() {
		zlibTransportFactory = prev
	})
}

func TestZLibFailoverSearchDownloadAndSecurity(t *testing.T) {
	badServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.SetCookie(w, &http.Cookie{Name: "__diamwall", Value: "blocked"})
		_, _ = w.Write([]byte("<html><title>DiamWall</title></html>"))
	}))
	defer badServer.Close()

	var cdnSawCookie string
	var cdnSawUserKeyHeader string
	cdnServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnSawCookie = r.Header.Get("Cookie")
		cdnSawUserKeyHeader = r.Header.Get("remix-userkey")
		w.Header().Set("Content-Type", "application/epub+zip")
		w.Header().Set("Content-Disposition", `attachment; filename="Three Body.epub"`)
		_, _ = w.Write([]byte("PK\x03\x04mock-epub-payload"))
	}))
	defer cdnServer.Close()

	var goodServer *httptest.Server
	goodServer = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/eapi/info/domains":
			_, _ = w.Write([]byte(`{"success":1,"domains":["example.org"]}`))
		case "/eapi/user/login":
			_ = r.ParseForm()
			if r.FormValue("email") != "reader@example.com" || r.FormValue("password") != "pass123" {
				_, _ = w.Write([]byte(`{"success":0,"error":"bad credentials"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":42,"remix_userkey":"super-secret-key"}}`))
		case "/eapi/user/profile":
			if r.Header.Get("remix-userkey") != "super-secret-key" {
				_, _ = w.Write([]byte(`{"success":0,"error":"unauthorized"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":42,"email":"reader@example.com","downloads_today":2,"downloads_limit":10}}`))
		case "/eapi/book/search":
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":777,"hash":"abc123","title":"三体","author":"刘慈欣","year":2019,"extension":"epub","filesizeString":"2.4 MB"}],"pagination":{"current":1,"total_pages":3}}`))
		case "/eapi/book/777/abc123/file":
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/redirect-cdn"}}`, goodServer.URL)
		case "/redirect-cdn":
			http.Redirect(w, r, cdnServer.URL+"/book.epub", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer goodServer.Close()

	withMockZLibTransport(t, goodServer.Client().Transport)

	root := t.TempDir()
	app := NewApp(root, 0, "manual", "KT6", time.Minute)

	prevLegado := isLegadoRunningFn
	prevImport := runLocalBookImportFn
	isLegadoRunningFn = func() bool { return false }
	importCalled := 0
	runLocalBookImportFn = func(r string) ImportResult {
		importCalled++
		return ImportResult{AutoImported: true, ImportedCount: 1}
	}
	t.Cleanup(func() {
		isLegadoRunningFn = prevLegado
		runLocalBookImportFn = prevImport
	})

	// 1. Login with bad mirror first, good mirror second (tests failover + persistence)
	loginBody, _ := json.Marshal(map[string]any{
		"mode":     "password",
		"email":    "reader@example.com",
		"password": "pass123",
		"domains":  []string{badServer.URL, goodServer.URL},
	})
	rec := httptest.NewRecorder()
	app.handleZLibLogin(rec, httptest.NewRequest(http.MethodPost, "/api/zlib/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Status must mask account & never leak remix_userkey
	statusRec := httptest.NewRecorder()
	app.handleZLibStatus(statusRec, httptest.NewRequest(http.MethodGet, "/api/zlib/status", nil))
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status failed: %d", statusRec.Code)
	}
	statusBody := statusRec.Body.String()
	if strings.Contains(statusBody, "super-secret-key") || strings.Contains(statusBody, "pass123") {
		t.Fatalf("status leaked sensitive credential: %s", statusBody)
	}
	if !strings.Contains(statusBody, "r***@example.com") {
		t.Fatalf("expected masked email in status: %s", statusBody)
	}

	// 3. Search
	searchRec := httptest.NewRecorder()
	app.handleZLibSearch(searchRec, httptest.NewRequest(http.MethodPost, "/api/zlib/search", strings.NewReader(`{"query":"三体","ext":"epub","page":1}`)))
	if searchRec.Code != http.StatusOK || !strings.Contains(searchRec.Body.String(), `"id":"777"`) {
		t.Fatalf("search unexpected status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}

	// 4. Download into inbox/books & verify cross-host CDN stripped Cookie/headers + auto import
	dlRec := httptest.NewRecorder()
	app.handleZLibDownload(dlRec, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"777","hash":"abc123","title":"三体","ext":"epub"}`)))
	if dlRec.Code != http.StatusOK {
		t.Fatalf("download start failed status=%d body=%s", dlRec.Code, dlRec.Body.String())
	}

	var finalTask *ZLibDownloadTask
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		snap := app.snapshotZLibTask()
		if snap != nil && (snap.State == "done" || snap.State == "error") {
			finalTask = snap
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalTask == nil || finalTask.State != "done" || finalTask.PendingImport {
		t.Fatalf("unexpected download task result: %#v", finalTask)
	}
	if cdnSawCookie != "" || cdnSawUserKeyHeader != "" {
		t.Fatalf("cross-host CDN received credentials cookie=%q header=%q", cdnSawCookie, cdnSawUserKeyHeader)
	}
	if importCalled != 1 {
		t.Fatalf("expected auto import to be called once, got %d", importCalled)
	}
	savedFile := filepath.Join(root, "kindle-legado", "inbox", "books", finalTask.FileName)
	data, err := os.ReadFile(savedFile)
	if err != nil || string(data) != "PK\x03\x04mock-epub-payload" {
		t.Fatalf("saved file mismatch err=%v data=%q", err, string(data))
	}
}

func TestZLibRejectsHTMLDownloadAndLegadoRunningPending(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/book/888/hash888/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/html-err"}}`, srv.URL)
		case "/html-err":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><html><body>Daily limit reached</body></html>"))
		case "/eapi/book/999/hash999/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/ok.epub"}}`, srv.URL)
		case "/eapi/book/1000/hash1000/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/ok2.epub"}}`, srv.URL)
		case "/ok.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			_, _ = w.Write([]byte("PK\x03\x04valid-book"))
		case "/ok2.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			_, _ = w.Write([]byte("PK\x03\x04valid-book-2"))
		}
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)

	root := t.TempDir()
	cfg := ZLibConfig{
		Domains:      []string{srv.URL},
		ActiveDomain: srv.URL,
		RemixUserID:  "10",
		RemixUserKey: "k10",
	}
	inbox := filepath.Join(root, "kindle-legado", "inbox", "books")
	if _, _, _, err := downloadZLibBookToDir(context.Background(), cfg, "888", "hash888", "Bad", "epub", inbox, nil); err == nil {
		t.Fatal("expected HTML response to be rejected")
	}
	entries, _ := os.ReadDir(inbox)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Fatalf("leftover temp file after error: %s", e.Name())
		}
	}

	// Verify live auto-import while Legado is running (when guardrails pass) and guardrail fallbacks
	if err := saveZLibConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root, 0, "manual", "KT6", time.Minute)
	prevLegado := isLegadoRunningFn
	prevImport := runLocalBookImportFn
	prevMem := liveMemAvailableBytesFn
	prevBusy := liveLegadoImportBusyFn
	t.Cleanup(func() {
		isLegadoRunningFn = prevLegado
		runLocalBookImportFn = prevImport
		liveMemAvailableBytesFn = prevMem
		liveLegadoImportBusyFn = prevBusy
	})

	isLegadoRunningFn = func() bool { return true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	liveMemAvailableBytesFn = func() (uint64, bool) { return 128 << 20, true }
	importCalled := 0
	runLocalBookImportFn = func(string) ImportResult {
		importCalled++
		return ImportResult{AutoImported: true, ImportedCount: 1}
	}

	rec := httptest.NewRecorder()
	app.handleZLibDownload(rec, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"999","hash":"hash999","title":"测试书","ext":"epub"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("download failed: %d", rec.Code)
	}
	var snap *ZLibDownloadTask
	for i := 0; i < 80; i++ {
		snap = app.snapshotZLibTask()
		if snap != nil && snap.State == "done" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if snap == nil || snap.PendingImport || importCalled != 1 || !strings.Contains(snap.Message, "进退任意书籍") {
		t.Fatalf("expected live auto-import when Legado running with clear guardrails, got importCalled=%d snap=%#v", importCalled, snap)
	}

	// Now verify low_memory guardrail defers import to pendingImport
	liveMemAvailableBytesFn = func() (uint64, bool) { return 32 << 20, true }
	rec2 := httptest.NewRecorder()
	app.handleZLibDownload(rec2, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"1000","hash":"hash1000","title":"测试书2","ext":"epub"}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("download 2 failed: %d", rec2.Code)
	}
	for i := 0; i < 80; i++ {
		snap = app.snapshotZLibTask()
		if snap != nil && snap.State == "done" && snap.BookID == "1000" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if snap == nil || !snap.PendingImport || !strings.Contains(snap.Message, "可用内存偏低") || importCalled != 1 {
		t.Fatalf("expected PendingImport=true with low-memory message, got importCalled=%d snap=%#v", importCalled, snap)
	}
}

func TestZLibProbePartialInvalidAndLoginRedirectAnd404Failover(t *testing.T) {
	notFoundSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":0,"error":"Requested page not found"}`))
	}))
	defer notFoundSrv.Close()

	var okSrv *httptest.Server
	okSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/info/domains":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":1,"domains":["ok.example"]}`))
		case "/eapi/user/login":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			http.Redirect(w, r, "/v2/eapi/user/login", http.StatusFound)
		case "/v2/eapi/user/login":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			_ = r.ParseForm()
			if r.FormValue("email") != "u@example.com" || r.FormValue("password") != "pw" {
				_, _ = w.Write([]byte(`{"success":0,"error":"bad creds"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":101,"remix_userkey":"key101"}}`))
		case "/eapi/user/profile":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":101,"email":"u@example.com","downloads_today":1,"downloads_limit":10}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer okSrv.Close()

	withMockZLibTransport(t, okSrv.Client().Transport)

	app := NewApp(t.TempDir(), 0, "manual", "KT6", time.Minute)

	// 1. Mixed valid + invalid domains in probe must return per-row results instead of 400
	probeBody, _ := json.Marshal(map[string]any{
		"domains": []string{"http://bad.example.com", notFoundSrv.URL, okSrv.URL},
	})
	probeRec := httptest.NewRecorder()
	app.handleZLibProbe(probeRec, httptest.NewRequest(http.MethodPost, "/api/zlib/probe", bytes.NewReader(probeBody)))
	if probeRec.Code != http.StatusOK {
		t.Fatalf("probe expected 200, got %d body=%s", probeRec.Code, probeRec.Body.String())
	}
	var probeResp struct {
		OK      bool              `json:"ok"`
		Results []ZLibProbeResult `json:"results"`
	}
	if err := json.Unmarshal(probeRec.Body.Bytes(), &probeResp); err != nil {
		t.Fatal(err)
	}
	if len(probeResp.Results) != 3 || probeResp.Results[0].OK || probeResp.Results[1].Status != "http_404" || !probeResp.Results[2].OK {
		t.Fatalf("unexpected probe results: %#v", probeResp.Results)
	}

	// 2. Login failover from 404 server to server returning 302 on POST
	loginBody, _ := json.Marshal(map[string]any{
		"mode":     "password",
		"email":    "u@example.com",
		"password": "pw",
		"domains":  []string{notFoundSrv.URL, okSrv.URL},
	})
	loginRec := httptest.NewRecorder()
	app.handleZLibLogin(loginRec, httptest.NewRequest(http.MethodPost, "/api/zlib/login", bytes.NewReader(loginBody)))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected login failover+redirect to succeed, got %d body=%s", loginRec.Code, loginRec.Body.String())
	}
}

func TestZLibDownloadCancel(t *testing.T) {
	streamStarted := make(chan struct{})
	streamCancelled := make(chan struct{})

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/book/555/hash555/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/slow.epub"}}`, srv.URL)
		case "/slow.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			w.Header().Set("Content-Length", "1048576")
			w.Header().Set("Content-Disposition", `attachment; filename="Slow Book.epub"`)
			_, _ = w.Write([]byte("PK\x03\x04initial-chunk-payload"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			close(streamStarted)
			<-r.Context().Done()
			close(streamCancelled)
		case "/eapi/book/556/hash556/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/fast.epub"}}`, srv.URL)
		case "/fast.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			_, _ = w.Write([]byte("PK\x03\x04fast-ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)

	root := t.TempDir()
	cfg := ZLibConfig{
		Domains:      []string{srv.URL},
		ActiveDomain: srv.URL,
		RemixUserID:  "10",
		RemixUserKey: "k10",
	}
	if err := saveZLibConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root, 0, "manual", "KT6", time.Minute)
	prevLegado := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	t.Cleanup(func() { isLegadoRunningFn = prevLegado })

	dlRec := httptest.NewRecorder()
	app.handleZLibDownload(dlRec, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"555","hash":"hash555","title":"Slow Book","ext":"epub"}`)))
	if dlRec.Code != http.StatusOK {
		t.Fatalf("download start failed: %d body=%s", dlRec.Code, dlRec.Body.String())
	}
	var startResp struct {
		OK     bool              `json:"ok"`
		TaskID string            `json:"taskId"`
		Task   *ZLibDownloadTask `json:"task"`
	}
	if err := json.Unmarshal(dlRec.Body.Bytes(), &startResp); err != nil {
		t.Fatal(err)
	}

	select {
	case <-streamStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for slow stream to start")
	}

	cancelBody, _ := json.Marshal(map[string]string{"taskId": startResp.TaskID})
	cancelRec := httptest.NewRecorder()
	app.handleZLibDownloadCancel(cancelRec, httptest.NewRequest(http.MethodPost, "/api/zlib/download/cancel", bytes.NewReader(cancelBody)))
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel failed: %d body=%s", cancelRec.Code, cancelRec.Body.String())
	}
	var cancelResp struct {
		OK        bool              `json:"ok"`
		Cancelled bool              `json:"cancelled"`
		Task      *ZLibDownloadTask `json:"task"`
	}
	if err := json.Unmarshal(cancelRec.Body.Bytes(), &cancelResp); err != nil {
		t.Fatal(err)
	}
	if !cancelResp.OK || !cancelResp.Cancelled || cancelResp.Task == nil || cancelResp.Task.State != "cancelled" {
		t.Fatalf("unexpected cancel response: %#v", cancelResp)
	}

	select {
	case <-streamCancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for server stream context to cancel")
	}

	inboxDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		entries, _ := os.ReadDir(inboxDir)
		if len(entries) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if entries, _ := os.ReadDir(inboxDir); len(entries) != 0 {
		t.Fatalf("expected inbox to have zero files (and no .part files) after cancel, got %d", len(entries))
	}

	// Next download must not be blocked with 409 Conflict
	dl2Rec := httptest.NewRecorder()
	app.handleZLibDownload(dl2Rec, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"556","hash":"hash556","title":"Fast Book","ext":"epub"}`)))
	if dl2Rec.Code != http.StatusOK {
		t.Fatalf("expected subsequent download after cancel to return 200, got %d body=%s", dl2Rec.Code, dl2Rec.Body.String())
	}
	var snap *ZLibDownloadTask
	for i := 0; i < 80; i++ {
		snap = app.snapshotZLibTask()
		if snap != nil && snap.BookID == "556" && snap.State == "done" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if snap == nil || snap.BookID != "556" || snap.State != "done" {
		t.Fatalf("expected subsequent download to complete, got %#v", snap)
	}
}

func TestZLibDownloadedBookOnShelfDedupAndReallowAfterDelete(t *testing.T) {
	fetchCount := 0
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/book/search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":777,"hash":"abc123","title":"三体","author":"刘慈欣","year":2019,"extension":"epub","filesizeString":"2.4 MB"}],"pagination":{"current":1,"total_pages":1}}`))
		case "/eapi/book/777/abc123/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":1,"file":{"downloadLink":"%s/book.epub"}}`, srv.URL)
		case "/book.epub":
			fetchCount++
			w.Header().Set("Content-Type", "application/epub+zip")
			w.Header().Set("Content-Disposition", `attachment; filename="Three Body.epub"`)
			_, _ = w.Write([]byte("PK\x03\x04dedup-epub-payload"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := ZLibConfig{
		Domains:      []string{srv.URL},
		ActiveDomain: srv.URL,
		RemixUserID:  "10",
		RemixUserKey: "k10",
	}
	if err := saveZLibConfig(root, cfg); err != nil {
		t.Fatal(err)
	}

	app := NewApp(root, 0, "manual", "KT6", time.Minute)
	prevLegado := isLegadoRunningFn
	prevImport := runLocalBookImportFn
	isLegadoRunningFn = func() bool { return false }
	runLocalBookImportFn = func(r string) ImportResult {
		inbox := filepath.Join(r, "kindle-legado", "inbox", "books")
		entries, err := os.ReadDir(inbox)
		if err != nil || len(entries) == 0 {
			return ImportResult{AutoImported: false}
		}
		h, err := sha256FileHex(filepath.Join(inbox, entries[0].Name()))
		if err != nil || h == "" {
			return ImportResult{AutoImported: false}
		}
		shelfBytes, _ := json.Marshal([]map[string]any{{
			"id":      "b777",
			"name":    "三体",
			"source":  "local-book",
			"bookUrl": "local://" + h,
		}})
		if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), shelfBytes, 0o644); err != nil {
			return ImportResult{AutoImported: false}
		}
		dataDir := filepath.Join(r, "kindle-legado", "data", "books", h)
		_ = os.MkdirAll(dataDir, 0o755)
		_ = os.WriteFile(filepath.Join(dataDir, "0001.txt"), []byte("chapter"), 0o644)
		return ImportResult{AutoImported: true, ImportedCount: 1}
	}
	t.Cleanup(func() {
		isLegadoRunningFn = prevLegado
		runLocalBookImportFn = prevImport
	})

	// Step A: First download succeeds, persists DownloadedBooks["777"] = sha256, fetchCount == 1
	dlRec := httptest.NewRecorder()
	app.handleZLibDownload(dlRec, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"777","hash":"abc123","title":"三体","ext":"epub"}`)))
	if dlRec.Code != http.StatusOK {
		t.Fatalf("first download start failed: %d body=%s", dlRec.Code, dlRec.Body.String())
	}
	var snap *ZLibDownloadTask
	for i := 0; i < 80; i++ {
		snap = app.snapshotZLibTask()
		if snap != nil && snap.State == "done" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if snap == nil || snap.State != "done" || snap.PendingImport {
		t.Fatalf("expected done & imported task, got %#v", snap)
	}
	if fetchCount != 1 {
		t.Fatalf("expected fetchCount=1, got %d", fetchCount)
	}
	savedCfg := loadZLibConfig(root)
	if savedCfg.DownloadedBooks["777"] == "" {
		t.Fatalf("expected DownloadedBooks[777] hash to be recorded, got %#v", savedCfg.DownloadedBooks)
	}

	// Step B: Search marks book 777 as onShelf=true
	searchRec := httptest.NewRecorder()
	app.handleZLibSearch(searchRec, httptest.NewRequest(http.MethodPost, "/api/zlib/search", strings.NewReader(`{"query":"三体","ext":"epub","page":1}`)))
	if searchRec.Code != http.StatusOK || !strings.Contains(searchRec.Body.String(), `"onShelf":true`) {
		t.Fatalf("expected onShelf=true in search result, status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}

	// Step C: Re-downloading 777 while on shelf returns 409 and does NOT hit Z-Library download endpoint
	dlDupRec := httptest.NewRecorder()
	app.handleZLibDownload(dlDupRec, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"777","hash":"abc123","title":"三体","ext":"epub"}`)))
	if dlDupRec.Code != http.StatusConflict || !strings.Contains(dlDupRec.Body.String(), "已在书架") {
		t.Fatalf("expected 409 conflict on duplicate download, got %d body=%s", dlDupRec.Code, dlDupRec.Body.String())
	}
	if fetchCount != 1 {
		t.Fatalf("expected fetchCount to stay 1 after duplicate block, got %d", fetchCount)
	}

	// Step D: Simulate deleting the book from Kindle shelf
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Step E: Search now shows onShelf omitted/false
	searchRec2 := httptest.NewRecorder()
	app.handleZLibSearch(searchRec2, httptest.NewRequest(http.MethodPost, "/api/zlib/search", strings.NewReader(`{"query":"三体","ext":"epub","page":1}`)))
	if searchRec2.Code != http.StatusOK || strings.Contains(searchRec2.Body.String(), `"onShelf":true`) {
		t.Fatalf("expected onShelf to clear after shelf delete, status=%d body=%s", searchRec2.Code, searchRec2.Body.String())
	}

	// Step F: Download 777 is allowed again and increments fetchCount to 2
	dlRec2 := httptest.NewRecorder()
	app.handleZLibDownload(dlRec2, httptest.NewRequest(http.MethodPost, "/api/zlib/download", strings.NewReader(`{"id":"777","hash":"abc123","title":"三体","ext":"epub"}`)))
	if dlRec2.Code != http.StatusOK {
		t.Fatalf("expected download after shelf delete to succeed, got %d body=%s", dlRec2.Code, dlRec2.Body.String())
	}
	for i := 0; i < 80; i++ {
		snap = app.snapshotZLibTask()
		if snap != nil && snap.State == "done" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if snap == nil || snap.State != "done" || fetchCount != 2 {
		t.Fatalf("expected second download completion with fetchCount=2, snap=%#v fetchCount=%d", snap, fetchCount)
	}
}

func TestZLibSearchMetaAndCoverFetch(t *testing.T) {
	if got := normalizeZLibCoverURL("//cdn.example/cover/a.jpg", "https://z.example"); got != "https://cdn.example/cover/a.jpg" {
		t.Fatalf("unexpected // cover normalize: %q", got)
	}
	if got := normalizeZLibCoverURL("/covers/b.jpg", "https://z.example/"); got != "https://z.example/covers/b.jpg" {
		t.Fatalf("unexpected relative cover normalize: %q", got)
	}
	if got := normalizeZLibCoverURL("https://z.example/img/cover-not-exists.png", "https://z.example"); got != "" {
		t.Fatalf("expected placeholder cover-not-exists to become empty, got %q", got)
	}
	if got := zlibNormalizeLanguageTag("Chinese"); got != "" {
		t.Fatalf("expected Chinese language omitted, got %q", got)
	}
	if got := zlibNormalizeLanguageTag("English"); got != "EN" {
		t.Fatalf("expected English -> EN, got %q", got)
	}
	if got := zlibNormalizeLanguageTag("japanese"); got != "JA" {
		t.Fatalf("expected japanese -> JA, got %q", got)
	}
	if got := zlibCleanPublisher("unknown"); got != "" {
		t.Fatalf("expected unknown publisher empty, got %q", got)
	}

	var srv *httptest.Server
	coverHits := 0
	var gotReferer, gotAccept string
	jpegPayload := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}

	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/book/search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":1,"books":[` +
				`{"id":101,"hash":"h1","title":"三体","author":"刘慈欣","publisher":"重庆出版社","language":"Chinese","year":2019,"extension":"epub","cover":"//cdn.example/101.jpg"},` +
				`{"id":102,"hash":"h2","title":"Dune","author":"Frank Herbert","publisher":"Chilton","language":"English","year":1965,"extension":"epub","cover":"/covers/102.jpg"}` +
				`],"pagination":{"current":1,"total_pages":2}}`))
		case "/covers/102-meta-test.jpg":
			coverHits++
			gotReferer = r.Header.Get("Referer")
			gotAccept = r.Header.Get("Accept")
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(jpegPayload)
		case "/covers/bad-html.jpg":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>blocked</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)

	root := t.TempDir()
	cfg := ZLibConfig{
		Domains:      []string{srv.URL},
		ActiveDomain: srv.URL,
		ShowCover:    true,
		RemixUserID:  "10",
		RemixUserKey: "k10",
	}
	if err := saveZLibConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root, 0, "manual", "KT6", time.Minute)

	// Verify search parsing of publisher, language, and normalized covers
	sRec := httptest.NewRecorder()
	app.handleZLibSearch(sRec, httptest.NewRequest(http.MethodPost, "/api/zlib/search", strings.NewReader(`{"query":"test","ext":"epub","page":1}`)))
	if sRec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", sRec.Code, sRec.Body.String())
	}
	var sResp struct {
		OK    bool       `json:"ok"`
		Books []ZLibBook `json:"books"`
	}
	if err := json.Unmarshal(sRec.Body.Bytes(), &sResp); err != nil {
		t.Fatal(err)
	}
	if len(sResp.Books) != 2 {
		t.Fatalf("expected 2 books, got %d", len(sResp.Books))
	}
	if sResp.Books[0].Publisher != "重庆出版社" || sResp.Books[0].Language != "" || sResp.Books[0].Cover != "https://cdn.example/101.jpg" {
		t.Fatalf("unexpected book 0 metadata: %#v", sResp.Books[0])
	}
	if sResp.Books[1].Publisher != "Chilton" || sResp.Books[1].Language != "EN" || sResp.Books[1].Cover != srv.URL+"/covers/102.jpg" {
		t.Fatalf("unexpected book 1 metadata: %#v", sResp.Books[1])
	}

	// Verify cover fetch: octet-stream JPEG fallback, Referer/Accept headers, and in-memory cache
	coverURL := srv.URL + "/covers/102-meta-test.jpg"
	cRec := httptest.NewRecorder()
	app.handleZLibCover(cRec, httptest.NewRequest(http.MethodGet, "/api/zlib/cover?url="+coverURL, nil))
	if cRec.Code != http.StatusOK || cRec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected 200 image/jpeg for octet-stream JPEG, got %d ct=%q", cRec.Code, cRec.Header().Get("Content-Type"))
	}
	if gotReferer == "" || !strings.Contains(gotAccept, "image/") {
		t.Fatalf("expected Referer & image Accept headers, got referer=%q accept=%q", gotReferer, gotAccept)
	}

	cRec2 := httptest.NewRecorder()
	app.handleZLibCover(cRec2, httptest.NewRequest(http.MethodGet, "/api/zlib/cover?url="+coverURL, nil))
	if cRec2.Code != http.StatusOK || coverHits != 1 {
		t.Fatalf("expected second cover request served from cache with coverHits=1, code=%d hits=%d", cRec2.Code, coverHits)
	}

	badRec := httptest.NewRecorder()
	app.handleZLibCover(badRec, httptest.NewRequest(http.MethodGet, "/api/zlib/cover?url="+srv.URL+"/covers/bad-html.jpg", nil))
	if badRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for HTML cover response, got %d", badRec.Code)
	}
}

func TestZLibCoverHostCooldown(t *testing.T) {
	hits := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)

	root := t.TempDir()
	cfg := ZLibConfig{
		Domains:      []string{srv.URL},
		ActiveDomain: srv.URL,
		ShowCover:    true,
		RemixUserID:  "10",
		RemixUserKey: "k10",
	}
	if err := saveZLibConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root, 0, "manual", "KT6", time.Minute)

	for i := 1; i <= 3; i++ {
		rec := httptest.NewRecorder()
		app.handleZLibCover(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/zlib/cover?url=%s/covers/fail-%d.jpg", srv.URL, i), nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("attempt %d expected 404, got %d", i, rec.Code)
		}
	}
	if hits != 3 {
		t.Fatalf("expected 3 upstream hits before cooldown, got %d", hits)
	}

	rec4 := httptest.NewRecorder()
	app.handleZLibCover(rec4, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/zlib/cover?url=%s/covers/fail-4.jpg", srv.URL), nil))
	if rec4.Code != http.StatusNotFound {
		t.Fatalf("attempt 4 expected 404, got %d", rec4.Code)
	}
	if hits != 3 {
		t.Fatalf("expected 4th request to fail fast via cooldown without hitting upstream (hits=%d)", hits)
	}
}

func TestZLibBookDetailAndDownloadedHistory(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/eapi/book/101/h101":
			_, _ = w.Write([]byte(`{"success":1,"book":{"id":101,"hash":"h101","title":"三体","authors":[{"author":"刘慈欣"}],"publisher":"重庆出版社","year":2019,"language":"Chinese","extension":"epub","filesizeString":"2.4 MB","pages":302,"isbn13":"9787536692930","description":"<p>第一段&amp;内容<br/>第二行</p>","cover":"//cdn.example/101.jpg"}}`))
		case "/eapi/user/book/downloaded":
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":101,"hash":"h101","title":"三体","author":"刘慈欣","extension":"epub","filesizeString":"2.4 MB"},{"id":202,"hash":"h202","title":"Dune","author":"Frank Herbert","language":"English","extension":"epub","filesizeString":"1.8 MB"}],"pagination":{"current":1,"total_pages":2}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shelfBytes, _ := json.Marshal([]map[string]any{{
		"id":      "b101",
		"name":    "三体",
		"source":  "local-book",
		"bookUrl": "local://hash101",
	}})
	if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), shelfBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := ZLibConfig{
		Domains:         []string{srv.URL},
		ActiveDomain:    srv.URL,
		RemixUserID:     "10",
		RemixUserKey:    "k10",
		DownloadedBooks: map[string]string{"101": "hash101"},
	}
	if err := saveZLibConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root, 0, "manual", "KT6", time.Minute)

	// 1. Detail API
	dRec := httptest.NewRecorder()
	app.handleZLibDetail(dRec, httptest.NewRequest(http.MethodPost, "/api/zlib/detail", strings.NewReader(`{"id":"101","hash":"h101"}`)))
	if dRec.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", dRec.Code, dRec.Body.String())
	}
	var dResp struct {
		OK   bool           `json:"ok"`
		Book ZLibBookDetail `json:"book"`
	}
	if err := json.Unmarshal(dRec.Body.Bytes(), &dResp); err != nil {
		t.Fatal(err)
	}
	if !dResp.OK || dResp.Book.Author != "刘慈欣" || dResp.Book.Pages != "302" || dResp.Book.ISBN != "9787536692930" || !dResp.Book.OnShelf {
		t.Fatalf("unexpected detail book: %#v", dResp.Book)
	}
	if dResp.Book.Description != "第一段&内容\n第二行" {
		t.Fatalf("expected stripped HTML description, got %q", dResp.Book.Description)
	}

	// 2. Downloaded history API
	hRec := httptest.NewRecorder()
	app.handleZLibDownloaded(hRec, httptest.NewRequest(http.MethodGet, "/api/zlib/downloaded?page=1&limit=10", nil))
	if hRec.Code != http.StatusOK {
		t.Fatalf("downloaded status=%d body=%s", hRec.Code, hRec.Body.String())
	}
	var hResp struct {
		OK         bool       `json:"ok"`
		Books      []ZLibBook `json:"books"`
		Page       int        `json:"page"`
		TotalPages int        `json:"totalPages"`
	}
	if err := json.Unmarshal(hRec.Body.Bytes(), &hResp); err != nil {
		t.Fatal(err)
	}
	if !hResp.OK || len(hResp.Books) != 2 || hResp.Page != 1 || hResp.TotalPages != 2 {
		t.Fatalf("unexpected downloaded response: %#v", hResp)
	}
	if !hResp.Books[0].OnShelf || hResp.Books[1].OnShelf {
		t.Fatalf("expected book 101 onShelf=true and 202 onShelf=false, got %#v", hResp.Books)
	}
}
