package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLocalLegadoTurnPageSecurityAndStates(t *testing.T) {
	origKey, origTap, origReader := sendPageKey, turnPageFn, isLegadoRunningFn
	defer func() { sendPageKey, turnPageFn, isLegadoRunningFn = origKey, origTap, origReader }()

	root := t.TempDir()
	app := NewApp(root, 0, "daemon", "PW4", 0)
	_, _ = app.setRequirePin(true, false)
	defer app.cleanupAuthFiles()

	tokBytes, err := os.ReadFile(localTokenFilePath(root))
	if err != nil {
		t.Fatalf("expected local token file: %v", err)
	}
	token := strings.TrimSpace(string(tokBytes))
	if len(token) != 32 {
		t.Fatalf("unexpected local token length: %q", token)
	}

	var calls []string
	running := true
	isLegadoRunningFn = func() bool { return running }
	sendPageKey = func(dir string) error { calls = append(calls, "key:"+dir); return nil }
	turnPageFn = func(dir string, x, y float64) error { calls = append(calls, "tap:"+dir); return nil }
	h := app.routes()

	send := func(method, remoteAddr, tok, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/local/legado-turn-page", strings.NewReader(body))
		req.RemoteAddr = remoteAddr
		if tok != "" {
			req.Header.Set("X-Local-Token", tok)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	if w := send(http.MethodGet, "127.0.0.1:1234", token, ""); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d, want 405", w.Code)
	}
	if w := send(http.MethodPost, "192.168.1.20:1234", token, `{"direction":"next"}`); w.Code != http.StatusForbidden {
		t.Fatalf("LAN IP = %d, want 403", w.Code)
	}
	if w := send(http.MethodPost, "127.0.0.1:1234", "", `{"direction":"next"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("missing token = %d, want 401", w.Code)
	}
	if w := send(http.MethodPost, "127.0.0.1:1234", "wrong-token", `{"direction":"next"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", w.Code)
	}
	if w := send(http.MethodPost, "127.0.0.1:1234", token, `{"direction":"sideways"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad dir = %d, want 400", w.Code)
	}

	running = false
	if w := send(http.MethodPost, "127.0.0.1:1234", token, `{"direction":"next"}`); w.Code != http.StatusConflict {
		t.Fatalf("legado stopped = %d, want 409", w.Code)
	}
	if len(calls) != 0 {
		t.Fatalf("unexpected page calls when stopped: %v", calls)
	}

	running = true
	app.setDeviceSleeping(true)
	if w := send(http.MethodPost, "127.0.0.1:1234", token, `{"direction":"next"}`); w.Code != http.StatusLocked {
		t.Fatalf("sleeping = %d, want 423", w.Code)
	}
	if !app.isDeviceSleeping() {
		t.Fatal("sleeping flag must remain true after ignored press")
	}
	if len(calls) != 0 {
		t.Fatalf("unexpected page calls while sleeping: %v", calls)
	}

	app.setDeviceSleeping(false)
	oldActive := time.Now().Add(-time.Minute)
	app.mu.Lock()
	app.lastActive = oldActive
	app.mu.Unlock()
	if w := send(http.MethodPost, "127.0.0.1:1234", token, `{"direction":"next"}`); w.Code != http.StatusOK {
		t.Fatalf("active next = %d, want 200 body=%s", w.Code, w.Body.String())
	}
	if w := send(http.MethodPost, "[::1]:1234", token, `{"direction":"prev"}`); w.Code != http.StatusOK {
		t.Fatalf("ipv6 loopback prev = %d, want 200", w.Code)
	}
	if strings.Join(calls, ",") != "key:next,key:prev" {
		t.Fatalf("calls = %v, want [key:next key:prev]", calls)
	}
	app.mu.Lock()
	updatedActive := app.lastActive
	app.mu.Unlock()
	if !updatedActive.After(oldActive) {
		t.Fatal("expected lastActive updated after local page turn")
	}
}

func TestBmShEndToEndFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell integration test")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl unavailable")
	}

	origKey, origTap, origReader := sendPageKey, turnPageFn, isLegadoRunningFn
	defer func() { sendPageKey, turnPageFn, isLegadoRunningFn = origKey, origTap, origReader }()

	root := t.TempDir()
	app := NewApp(root, 0, "daemon", "PW4", 0)
	defer app.cleanupAuthFiles()
	if err := app.ensureBmScript(); err != nil {
		t.Fatalf("ensureBmScript: %v", err)
	}
	bmPath := app.bmScriptPath()
	tokPath := localTokenFilePath(root)

	var pageCalls []string
	running := true
	isLegadoRunningFn = func() bool { return running }
	sendPageKey = func(dir string) error { pageCalls = append(pageCalls, dir); return nil }
	turnPageFn = func(dir string, x, y float64) error { pageCalls = append(pageCalls, "tap:"+dir); return nil }

	srv := httptest.NewServer(app.routes())
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port := u.Port()

	fbLog := filepath.Join(root, "fallback.log")
	autoScript := filepath.Join(root, "kindle-button-mapper", "scripts", "auto.sh")
	if err := os.MkdirAll(filepath.Dir(autoScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(autoScript, []byte("#!/bin/sh\necho \"auto:$1\" >> '"+fbLog+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	customScript := filepath.Join(root, "custom-kindle.sh")
	if err := os.WriteFile(customScript, []byte("#!/bin/sh\necho \"custom:$1\" >> '"+fbLog+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	run := func(dir, overridePort string) {
		t.Helper()
		cmd := exec.Command("/bin/sh", bmPath, dir)
		cmd.Env = append(os.Environ(),
			"LEGADOBOX_ROOT="+root,
			"LEGADOBOX_DIR="+filepath.Join(root, "legado-box"),
			"LEGADOBOX_PORT="+overridePort,
			"LEGADOBOX_LOCAL_TOKEN="+tokPath,
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("bm.sh %s failed: %v out=%s", dir, err, string(out))
		}
	}

	// 1. Legado running -> hits Box API, no fallback
	run("next", port)
	if strings.Join(pageCalls, ",") != "next" {
		t.Fatalf("expected next via Box API, got %v", pageCalls)
	}
	if _, err := os.Stat(fbLog); !os.IsNotExist(err) {
		t.Fatal("fallback should not run when Legado is active")
	}

	// 2. Sleeping (423) -> exit 0, no turn and no fallback
	app.setDeviceSleeping(true)
	run("prev", port)
	if strings.Join(pageCalls, ",") != "next" {
		t.Fatalf("expected no turn while sleeping, got %v", pageCalls)
	}
	if _, err := os.Stat(fbLog); !os.IsNotExist(err) {
		t.Fatal("fallback should not run while sleeping")
	}
	app.setDeviceSleeping(false)

	// 3. Legado stopped (409) -> fallback to auto.sh
	running = false
	run("next", port)
	gotFB, _ := os.ReadFile(fbLog)
	if strings.TrimSpace(string(gotFB)) != "auto:next_page" {
		t.Fatalf("expected auto:next_page, got %q", string(gotFB))
	}

	// 4. Box unreachable (closed port) + bm-fallback.conf -> custom fallback
	fbConf := "NEXT_FALLBACK=" + posixSingleQuote("sh "+customScript+" next_page_tap") + "\nPREV_FALLBACK='sh /mnt/us/legado-box/bm.sh prev'\n"
	if err := os.WriteFile(app.bmFallbackConfPath(), []byte(fbConf), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(fbLog)
	run("next", "1")
	gotFB, _ = os.ReadFile(fbLog)
	if strings.TrimSpace(string(gotFB)) != "custom:next_page_tap" {
		t.Fatalf("expected custom:next_page_tap, got %q", string(gotFB))
	}

	// 5. Recursion guard: PREV_FALLBACK mentioning bm.sh falls back to auto.sh instead of looping
	_ = os.Remove(fbLog)
	run("prev", "1")
	gotFB, _ = os.ReadFile(fbLog)
	if strings.TrimSpace(string(gotFB)) != "auto:prev_page" {
		t.Fatalf("expected recursion guard -> auto:prev_page, got %q", string(gotFB))
	}
}

func TestButtonMapperDiscoverApplyReloadRestore(t *testing.T) {
	origFind, origSignal, origReader := findButtonMapperProcFn, signalButtonMapperProcFn, isLegadoRunningFn
	defer func() {
		findButtonMapperProcFn, signalButtonMapperProcFn, isLegadoRunningFn = origFind, origSignal, origReader
	}()

	root := t.TempDir()
	extCfgDir := filepath.Join(root, "extensions", "my-mapper")
	if err := os.MkdirAll(extCfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(extCfgDir, "config.ini")
	origINI := "[settings]\r\ndebounce_ms = 200\r\n\r\n[device.remote]\r\nname = AB Shutter 3\r\n\r\n[device.remote.buttons]\r\n# keep comment\r\n109 = /mnt/us/kindle-button-mapper/scripts/auto.sh next_page\r\n104 = sh /mnt/us/kindle-button-mapper/scripts/kindle.sh prev_page_tap\r\n114 = /mnt/us/kindle-button-mapper/scripts/auto.sh menu\r\n"
	if err := os.WriteFile(cfgPath, []byte(origINI), 0o644); err != nil {
		t.Fatal(err)
	}

	// Test proc cmdline discovery (Unix)
	if runtime.GOOS != "windows" {
		procRoot := t.TempDir()
		helperDir := filepath.Join(procRoot, "101")
		mainDir := filepath.Join(procRoot, "202")
		_ = os.MkdirAll(helperDir, 0o755)
		_ = os.MkdirAll(mainDir, 0o755)
		_ = os.WriteFile(filepath.Join(helperDir, "cmdline"), []byte("/mnt/us/bm/kindle-button-mapper\x00--waf-helper\x00"+cfgPath+"\x00"), 0o644)
		_ = os.WriteFile(filepath.Join(mainDir, "cmdline"), []byte("/mnt/us/bm/kindle-button-mapper\x00"+cfgPath+"\x00"), 0o644)
		pids, foundCfg := platformFindButtonMapperProc(procRoot)
		if len(pids) != 1 || pids[0] != 202 || foundCfg != cfgPath {
			t.Fatalf("proc discovery got pids=%v cfg=%q, want [202] %q", pids, foundCfg, cfgPath)
		}
	}

	var signaled []int
	findButtonMapperProcFn = func(string) ([]int, string) { return []int{202}, cfgPath }
	signalButtonMapperProcFn = func(pid int) error { signaled = append(signaled, pid); return nil }
	isLegadoRunningFn = func() bool { return false }

	appAuth := NewApp(root, 0, "daemon", "PW4", 0)
	defer appAuth.cleanupAuthFiles()
	wAuth := httptest.NewRecorder()
	appAuth.routes().ServeHTTP(wAuth, httptest.NewRequest(http.MethodGet, "/api/device/button-mapper", nil))
	if wAuth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/device/button-mapper = %d, want 401", wAuth.Code)
	}

	app := newTestAppNoPin(root, 0, "daemon", "PW4", 0)
	defer app.cleanupAuthFiles()
	h := app.routes()

	// Reject path traversal outside root
	outsidePath := filepath.Join(filepath.Dir(root), "evil.ini")
	reqBad := httptest.NewRequest(http.MethodGet, "/api/device/button-mapper?path="+url.QueryEscape(outsidePath), nil)
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	var badSt buttonMapperStatus
	_ = json.Unmarshal(recBad.Body.Bytes(), &badSt)
	if !strings.Contains(badSt.Error, "用户目录") {
		t.Fatalf("expected outside-root error, got %+v", badSt)
	}

	// Probe auto-discovers config.ini via proc
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/device/button-mapper", nil))
	var st buttonMapperStatus
	if err := json.Unmarshal(recGet.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.State != "ready" || !st.DaemonRunning || st.ConfigPath != cfgPath || len(st.Mappings) != 2 {
		t.Fatalf("unexpected probe state: %+v", st)
	}

	// Apply patches only the 2 page turns, preserves CRLF & unrelated lines, backs up, sends SIGHUP
	recApply := httptest.NewRecorder()
	h.ServeHTTP(recApply, httptest.NewRequest(http.MethodPost, "/api/device/button-mapper", strings.NewReader(`{"action":"apply"}`)))
	if recApply.Code != http.StatusOK {
		t.Fatalf("apply code=%d body=%s", recApply.Code, recApply.Body.String())
	}
	if err := json.Unmarshal(recApply.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.State != "active" || !st.BackupExists || !st.Reloaded || len(signaled) != 1 || signaled[0] != 202 {
		t.Fatalf("unexpected apply state: %+v signaled=%v", st, signaled)
	}
	patched, _ := os.ReadFile(cfgPath)
	patchedStr := string(patched)
	if !strings.Contains(patchedStr, "\r\n") || !strings.Contains(patchedStr, "# keep comment\r\n") ||
		!strings.Contains(patchedStr, "114 = /mnt/us/kindle-button-mapper/scripts/auto.sh menu\r\n") ||
		!strings.Contains(patchedStr, "109 = "+formatBmCommand(app.bmScriptPath(), "next")+"\r\n") ||
		!strings.Contains(patchedStr, "104 = "+formatBmCommand(app.bmScriptPath(), "prev")+"\r\n") {
		t.Fatalf("unexpected patched ini:\n%q", patchedStr)
	}
	if !fileExists(app.bmScriptPath()) {
		t.Fatal("expected bm.sh written")
	}

	// Re-applying must not overwrite original backup
	bakData, _ := os.ReadFile(cfgPath + buttonMapperBackupSuffix)
	if string(bakData) != origINI {
		t.Fatal("backup content mismatch")
	}

	// Restore restores exact original bytes, removes backup & fallback, sends SIGHUP
	recRestore := httptest.NewRecorder()
	h.ServeHTTP(recRestore, httptest.NewRequest(http.MethodPost, "/api/device/button-mapper", strings.NewReader(`{"action":"restore"}`)))
	if recRestore.Code != http.StatusOK {
		t.Fatalf("restore code=%d body=%s", recRestore.Code, recRestore.Body.String())
	}
	restored, _ := os.ReadFile(cfgPath)
	if !bytes.Equal(restored, []byte(origINI)) {
		t.Fatalf("restored ini mismatch:\ngot:  %q\nwant: %q", string(restored), origINI)
	}
	if fileExists(cfgPath+buttonMapperBackupSuffix) || fileExists(app.bmFallbackConfPath()) {
		t.Fatal("expected backup and fallback conf removed after restore")
	}
	if len(signaled) != 2 {
		t.Fatalf("expected 2 SIGHUP signals, got %v", signaled)
	}

	// Ensure HTML serves versioned bt-mapper.js
	recIdx := httptest.NewRecorder()
	h.ServeHTTP(recIdx, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(recIdx.Body.String(), "/assets/bt-mapper.js?v=") {
		t.Fatal("GET / missing versioned /assets/bt-mapper.js?v= reference")
	}
	recJS := httptest.NewRecorder()
	h.ServeHTTP(recJS, httptest.NewRequest(http.MethodGet, "/assets/bt-mapper.js", nil))
	if recJS.Code != http.StatusOK {
		t.Fatalf("GET /assets/bt-mapper.js = %d, want 200", recJS.Code)
	}
}
