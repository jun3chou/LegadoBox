package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newTestBatchApp(t *testing.T) *App {
	t.Helper()
	app := NewApp(t.TempDir(), 9527, "manual", "SelfKindle", time.Hour)
	app.requirePin = false
	return app
}

func buildTestZipBytes(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, err := zw.Create(name)
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write zip entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestBatchUpdateStageAndCleanup(t *testing.T) {
	app := newTestBatchApp(t)
	mux := app.routes()

	// Reject non-zip payload
	reqBad := httptest.NewRequest(http.MethodPost, "/api/batch-update/stage", bytes.NewReader([]byte("not-a-zip")))
	reqBad.Header.Set("X-Filename", "bad.zip")
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-zip, got %d: %s", recBad.Code, recBad.Body.String())
	}

	// Accept valid zip payload
	zipData := buildTestZipBytes(t, "test.txt", []byte("hello-batch"))
	reqOK := httptest.NewRequest(http.MethodPost, "/api/batch-update/stage", bytes.NewReader(zipData))
	reqOK.Header.Set("X-Filename", "pkg.zip")
	recOK := httptest.NewRecorder()
	mux.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var stageRes struct {
		OK      bool   `json:"ok"`
		StageID string `json:"stageId"`
		Size    int64  `json:"size"`
	}
	if err := json.Unmarshal(recOK.Body.Bytes(), &stageRes); err != nil {
		t.Fatalf("decode stage res: %v", err)
	}
	if !stageRes.OK || stageRes.StageID == "" || stageRes.Size != int64(len(zipData)) {
		t.Fatalf("unexpected stage res: %+v", stageRes)
	}
	if _, _, exists := app.getBatchStageFile(stageRes.StageID); !exists {
		t.Fatalf("expected staged file to exist")
	}

	// Delete cleanup
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/batch-update/stage?stageId="+stageRes.StageID, nil)
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d", recDel.Code)
	}
	if _, _, exists := app.getBatchStageFile(stageRes.StageID); exists {
		t.Fatalf("expected staged file removed after delete")
	}
}

func TestBatchUpdateRelayBoxLocalAndLegadoStopOrder(t *testing.T) {
	app := newTestBatchApp(t)
	mux := app.routes()

	zipData := buildTestZipBytes(t, "legado-box/bin/legado-box", []byte("binary-payload"))
	var callOrder []string
	var gotToken string
	var gotBoxBytes []byte
	var gotLegadoBytes []byte

	peerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get(syncPeerTokenHeader)
		switch r.URL.Path {
		case "/api/sync/peer/self-update":
			callOrder = append(callOrder, "self-update")
			gotBoxBytes, _ = io.ReadAll(r.Body)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "updated"})
		case "/api/sync/peer/legado/stop":
			callOrder = append(callOrder, "legado-stop")
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		case "/api/sync/peer/legado/update":
			callOrder = append(callOrder, "legado-update")
			gotLegadoBytes, _ = io.ReadAll(r.Body)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "newVersion": "0.5.0"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer peerSrv.Close()

	u, _ := url.Parse(peerSrv.URL)
	hostPort := strings.Split(u.Host, ":")
	peerPort, _ := strconv.Atoi(hostPort[1])
	_ = app.upsertKnownPeer(KnownPeer{
		DeviceID:  "peer-1",
		IP:        hostPort[0],
		Port:      peerPort,
		PeerToken: "peer-tok-xyz",
	})

	// Stage zip
	reqStage := httptest.NewRequest(http.MethodPost, "/api/batch-update/stage", bytes.NewReader(zipData))
	reqStage.Header.Set("X-Filename", "test.zip")
	recStage := httptest.NewRecorder()
	mux.ServeHTTP(recStage, reqStage)
	var stRes struct {
		StageID string `json:"stageId"`
	}
	_ = json.Unmarshal(recStage.Body.Bytes(), &stRes)

	// 1. box_local relay
	bodyBox, _ := json.Marshal(map[string]any{
		"kind":     "box_local",
		"deviceId": "peer-1",
		"stageId":  stRes.StageID,
	})
	reqBox := httptest.NewRequest(http.MethodPost, "/api/batch-update/run", bytes.NewReader(bodyBox))
	recBox := httptest.NewRecorder()
	mux.ServeHTTP(recBox, reqBox)
	if recBox.Code != http.StatusOK {
		t.Fatalf("box_local relay failed: %d %s", recBox.Code, recBox.Body.String())
	}
	if gotToken != "peer-tok-xyz" {
		t.Fatalf("expected peer token peer-tok-xyz, got %q", gotToken)
	}
	if !bytes.Equal(gotBoxBytes, zipData) {
		t.Fatalf("relayed box zip mismatch")
	}

	// 2. legado_local relay with autoStopLegado=true
	callOrder = nil
	bodyLeg, _ := json.Marshal(map[string]any{
		"kind":           "legado_local",
		"deviceId":       "peer-1",
		"stageId":        stRes.StageID,
		"autoStopLegado": true,
	})
	reqLeg := httptest.NewRequest(http.MethodPost, "/api/batch-update/run", bytes.NewReader(bodyLeg))
	recLeg := httptest.NewRecorder()
	mux.ServeHTTP(recLeg, reqLeg)
	if recLeg.Code != http.StatusOK {
		t.Fatalf("legado_local relay failed: %d %s", recLeg.Code, recLeg.Body.String())
	}
	if len(callOrder) != 2 || callOrder[0] != "legado-stop" || callOrder[1] != "legado-update" {
		t.Fatalf("unexpected call order: %v", callOrder)
	}
	if !bytes.Equal(gotLegadoBytes, zipData) {
		t.Fatalf("relayed legado zip mismatch")
	}
}

func TestBatchUpdateRelayErrorsAndPeerStopIdempotent(t *testing.T) {
	app := newTestBatchApp(t)
	mux := app.routes()

	// Test peer legado stop idempotent when not running
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	reqStop := httptest.NewRequest(http.MethodPost, "/api/sync/peer/legado/stop", nil)
	recStop := httptest.NewRecorder()
	mux.ServeHTTP(recStop, reqStop)
	if recStop.Code != http.StatusOK {
		t.Fatalf("expected 200 on idempotent peer stop, got %d", recStop.Code)
	}

	// Test 404 unsupported and 401 token clear
	statusCode := http.StatusNotFound
	peerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
	}))
	defer peerSrv.Close()
	u, _ := url.Parse(peerSrv.URL)
	hostPort := strings.Split(u.Host, ":")
	peerPort, _ := strconv.Atoi(hostPort[1])
	_ = app.upsertKnownPeer(KnownPeer{
		DeviceID:  "peer-err",
		IP:        hostPort[0],
		Port:      peerPort,
		PeerToken: "stale-token",
	})

	body, _ := json.Marshal(map[string]any{
		"kind":     "box_remote",
		"deviceId": "peer-err",
		"url":      "https://example.com/pkg.zip",
	})

	// 404 -> unsupported: true
	req404 := httptest.NewRequest(http.MethodPost, "/api/batch-update/run", bytes.NewReader(body))
	rec404 := httptest.NewRecorder()
	mux.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusBadRequest || !strings.Contains(rec404.Body.String(), `"unsupported":true`) {
		t.Fatalf("expected 400 unsupported:true, got %d: %s", rec404.Code, rec404.Body.String())
	}

	// 401 -> needsPin: true & token cleared
	statusCode = http.StatusUnauthorized
	req401 := httptest.NewRequest(http.MethodPost, "/api/batch-update/run", bytes.NewReader(body))
	rec401 := httptest.NewRecorder()
	mux.ServeHTTP(rec401, req401)
	if rec401.Code != http.StatusUnauthorized || !strings.Contains(rec401.Body.String(), `"needsPin":true`) {
		t.Fatalf("expected 401 needsPin:true, got %d: %s", rec401.Code, rec401.Body.String())
	}
	for _, kp := range app.listKnownPeers() {
		if kp.DeviceID == "peer-err" && kp.PeerToken != "" {
			t.Fatalf("expected peer token to be cleared on 401")
		}
	}
}

func TestBatchUpdateLegadoRemoteSelfAndPeer(t *testing.T) {
	origRunning := isLegadoRunningFn
	running := true
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origRunning }()

	origStop := stopLegadoFn
	stopCalls := 0
	stopLegadoFn = func(root string) (string, error) {
		stopCalls++
		running = false
		return "stopped", nil
	}
	defer func() { stopLegadoFn = origStop }()

	zipPath := buildTestLegadoZip(t, "0.6.1", nil, false)
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	wantSha := ComputeSha256Hex(zipBytes)

	dlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBytes)
	}))
	defer dlSrv.Close()

	var peerCalls []string
	var peerPayload struct {
		URL    string `json:"url"`
		Sha256 string `json:"sha256"`
	}
	peerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sync/peer/legado/stop":
			peerCalls = append(peerCalls, "stop")
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		case "/api/sync/peer/legado/remote-update":
			peerCalls = append(peerCalls, "remote-update")
			_ = json.NewDecoder(r.Body).Decode(&peerPayload)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "newVersion": "0.6.1"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer peerSrv.Close()

	app := newTestBatchApp(t)
	mux := app.routes()

	u, _ := url.Parse(peerSrv.URL)
	hostPort := strings.Split(u.Host, ":")
	peerPort, _ := strconv.Atoi(hostPort[1])
	_ = app.upsertKnownPeer(KnownPeer{
		DeviceID:  "peer-rem",
		IP:        hostPort[0],
		Port:      peerPort,
		PeerToken: "tok-rem",
	})

	// 1. Peer relay
	bodyPeer, _ := json.Marshal(map[string]any{
		"kind":           "legado_remote",
		"deviceId":       "peer-rem",
		"url":            dlSrv.URL + "/kindle-legado-0.6.1.zip",
		"sha256":         wantSha,
		"autoStopLegado": true,
	})
	recPeer := httptest.NewRecorder()
	mux.ServeHTTP(recPeer, httptest.NewRequest(http.MethodPost, "/api/batch-update/run", bytes.NewReader(bodyPeer)))
	if recPeer.Code != http.StatusOK {
		t.Fatalf("peer legado_remote failed: %d %s", recPeer.Code, recPeer.Body.String())
	}
	if len(peerCalls) != 2 || peerCalls[0] != "stop" || peerCalls[1] != "remote-update" {
		t.Fatalf("unexpected peer calls: %v", peerCalls)
	}
	if peerPayload.URL != dlSrv.URL+"/kindle-legado-0.6.1.zip" || peerPayload.Sha256 != wantSha {
		t.Fatalf("unexpected peer payload: %+v", peerPayload)
	}

	// 2. Self execution with autoStopLegado=true
	bodySelf, _ := json.Marshal(map[string]any{
		"kind":           "legado_remote",
		"deviceId":       "self",
		"url":            dlSrv.URL + "/kindle-legado-0.6.1.zip",
		"sha256":         wantSha,
		"autoStopLegado": true,
	})
	recSelf := httptest.NewRecorder()
	mux.ServeHTTP(recSelf, httptest.NewRequest(http.MethodPost, "/api/batch-update/run", bytes.NewReader(bodySelf)))
	if recSelf.Code != http.StatusOK {
		t.Fatalf("self legado_remote failed: %d %s", recSelf.Code, recSelf.Body.String())
	}
	if stopCalls != 1 {
		t.Fatalf("expected 1 self stop call, got %d", stopCalls)
	}
	if got := ReadLegadoVersion(app.root); got != "0.6.1" {
		t.Fatalf("expected self installed version 0.6.1, got %q", got)
	}
}
