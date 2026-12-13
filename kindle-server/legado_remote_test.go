package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsAllowedLegadoRemoteURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://cnb.cool/legadobox-jun3chou/legado-kindle/-/releases/download/v0.6.1/kindle-legado-0.6.1.zip", true},
		{"https://asset.cnb.cool/foo/bar.zip", true},
		{"https://cdn.cnb.cool/foo/bar.zip", true},
		{"http://127.0.0.1:8080/pkg.zip", true},
		{"http://localhost:9000/pkg.zip", true},
		{"https://github.com/legadobox/releases/releases/download/v0.6.1/a.zip", false},
		{"https://gh-proxy.org/https://github.com/a/b.zip", false},
		{"https://example.com/pkg.zip", false},
		{"http://cnb.cool/a.zip", false},
	}
	for _, tc := range cases {
		if got := isAllowedLegadoRemoteURL(tc.url); got != tc.want {
			t.Fatalf("isAllowedLegadoRemoteURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestExtractLegadoReleaseVersion(t *testing.T) {
	cases := []struct {
		tag  string
		name string
		want string
	}{
		{"v0.6.1", "开源阅读 v0.6.1", "0.6.1"},
		{"0.6.0", "", "0.6.0"},
		{"legado-v0.6.1", "Legado 0.6.1", "0.6.1"},
		{"kindle-legado-v0.5.0", "", "0.5.0"},
		{"release-1", "开源阅读 0.6.2 正式版", "0.6.2"},
		{"invalid", "no version here", ""},
	}
	for _, tc := range cases {
		if got := extractLegadoReleaseVersion(tc.tag, tc.name); got != tc.want {
			t.Fatalf("extractLegadoReleaseVersion(%q, %q) = %q, want %q", tc.tag, tc.name, got, tc.want)
		}
	}
}

func TestCheckLegadoRemoteUpdateCNB(t *testing.T) {
	zipPath := buildTestLegadoZip(t, "0.6.2", nil, false)
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	wantSha := ComputeSha256Hex(zipBytes)

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + LegadoRemoteCNBRepo + "/-/releases":
			writeJSON(w, http.StatusOK, []map[string]any{
				{
					"tag_name":     "v0.9.9",
					"name":         "Draft 0.9.9",
					"draft":        true,
					"published_at": "2026-12-13T00:00:00Z",
					"assets": []map[string]any{
						{"name": "kindle-legado-0.9.9.zip", "size": 100, "browser_download_url": srvURL + "/dl/0.9.9.zip"},
					},
				},
				{
					"tag_name":     "v0.6.0",
					"name":         "开源阅读 v0.6.0",
					"draft":        false,
					"published_at": "2026-12-10T00:00:00Z",
					"assets": []map[string]any{
						{"name": "kindle-legado-0.6.0.zip", "size": 100, "browser_download_url": srvURL + "/dl/0.6.0.zip"},
					},
				},
				{
					"tag_name":     "legado-v0.6.2",
					"name":         "开源阅读 v0.6.2",
					"body":         "- 支持新功能",
					"draft":        false,
					"published_at": "2026-12-13T03:00:00Z",
					"assets": []map[string]any{
						{"name": "kindle-legado-0.6.2.zip", "size": len(zipBytes), "browser_download_url": srvURL + "/dl/0.6.2.zip"},
						{"name": "kindle-legado-0.6.2.zip.sha256", "size": 70, "browser_download_url": srvURL + "/dl/0.6.2.zip.sha256"},
					},
				},
			})
		case "/dl/0.6.2.zip.sha256":
			_, _ = w.Write([]byte(wantSha + "  kindle-legado-0.6.2.zip\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	origBase := legadoRemoteCNBBase
	legadoRemoteCNBBase = srv.URL
	defer func() { legadoRemoteCNBBase = origBase }()

	// Uninstalled case
	res0, err := CheckLegadoRemoteUpdate(context.Background(), "")
	if err != nil {
		t.Fatalf("CheckLegadoRemoteUpdate uninstalled failed: %v", err)
	}
	if !res0.OK || res0.Installed || !res0.HasUpdate || res0.LatestVersion != "0.6.2" || res0.ExpectedSha256 != wantSha {
		t.Fatalf("unexpected uninstalled result: %+v", res0)
	}

	// Installed older version
	res1, err := CheckLegadoRemoteUpdate(context.Background(), "0.6.1")
	if err != nil {
		t.Fatalf("CheckLegadoRemoteUpdate older failed: %v", err)
	}
	if !res1.Installed || !res1.HasUpdate || res1.CurrentVersion != "0.6.1" {
		t.Fatalf("unexpected older result: %+v", res1)
	}

	// Installed same version
	res2, err := CheckLegadoRemoteUpdate(context.Background(), "0.6.2")
	if err != nil {
		t.Fatalf("CheckLegadoRemoteUpdate same failed: %v", err)
	}
	if !res2.Installed || res2.HasUpdate {
		t.Fatalf("unexpected same-version result: %+v", res2)
	}
}

func TestDownloadLegadoRemoteZipValidationAndStall(t *testing.T) {
	zipPath := buildTestLegadoZip(t, "0.6.1", nil, false)
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.zip":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipBytes)
		case "/html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>error</html>"))
		case "/stall":
			w.Header().Set("Content-Type", "application/zip")
			w.WriteHeader(http.StatusOK)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(250 * time.Millisecond)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dstOK := filepath.Join(t.TempDir(), "ok.zip")
	var progressCalls int
	if err := DownloadLegadoRemoteZip(context.Background(), srv.URL+"/ok.zip", dstOK, func(dl, tot int64) {
		progressCalls++
	}); err != nil {
		t.Fatalf("DownloadLegadoRemoteZip ok failed: %v", err)
	}
	if progressCalls == 0 {
		t.Fatalf("expected progress callback to fire")
	}
	gotBytes, _ := os.ReadFile(dstOK)
	if !bytes.Equal(gotBytes, zipBytes) {
		t.Fatalf("downloaded zip bytes mismatch")
	}

	// HTML rejection
	dstHTML := filepath.Join(t.TempDir(), "html.zip")
	if err := DownloadLegadoRemoteZip(context.Background(), srv.URL+"/html", dstHTML, nil); err == nil {
		t.Fatalf("expected error on html response")
	}

	// Disallowed host rejection
	if err := DownloadLegadoRemoteZip(context.Background(), "https://github.com/a/b.zip", dstHTML, nil); err == nil {
		t.Fatalf("expected error on non-CNB host")
	}

	// Stall timeout
	origStall := legadoRemoteStallTimeout
	legadoRemoteStallTimeout = 50 * time.Millisecond
	defer func() { legadoRemoteStallTimeout = origStall }()
	dstStall := filepath.Join(t.TempDir(), "stall.zip")
	if err := DownloadLegadoRemoteZip(context.Background(), srv.URL+"/stall", dstStall, nil); err == nil {
		t.Fatalf("expected stall timeout error")
	}
}

func TestHandleLegadoRemoteCheckAndAsyncInstall(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	zipPath := buildTestLegadoZip(t, "0.6.1", nil, false)
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	wantSha := ComputeSha256Hex(zipBytes)

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + LegadoRemoteCNBRepo + "/-/releases":
			writeJSON(w, http.StatusOK, []map[string]any{
				{
					"tag_name": "v0.6.1",
					"name":     "开源阅读 v0.6.1",
					"body":     "- 初始版本",
					"assets": []map[string]any{
						{
							"name":                 "kindle-legado-0.6.1.zip",
							"size":                 len(zipBytes),
							"browser_download_url": srvURL + "/kindle-legado-0.6.1.zip",
							"hash_algo":            "sha256",
							"hash_value":           wantSha,
						},
					},
				},
			})
		case "/kindle-legado-0.6.1.zip":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	origBase := legadoRemoteCNBBase
	legadoRemoteCNBBase = srv.URL
	defer func() { legadoRemoteCNBBase = origBase }()

	app := NewApp(t.TempDir(), 9527, "manual", "TestKindle", time.Hour)
	app.requirePin = false
	mux := app.routes()

	// 1. Check remote (not installed)
	recChk := httptest.NewRecorder()
	mux.ServeHTTP(recChk, httptest.NewRequest(http.MethodGet, "/api/legado/remote-check", nil))
	if recChk.Code != http.StatusOK {
		t.Fatalf("remote-check expected 200, got %d: %s", recChk.Code, recChk.Body.String())
	}
	var chkRes LegadoRemoteCheckResult
	if err := json.Unmarshal(recChk.Body.Bytes(), &chkRes); err != nil {
		t.Fatal(err)
	}
	if chkRes.Installed || !chkRes.HasUpdate || chkRes.LatestVersion != "0.6.1" {
		t.Fatalf("unexpected remote-check result: %+v", chkRes)
	}

	// 2. Async remote fresh install
	body, _ := json.Marshal(map[string]any{
		"url":       chkRes.DownloadURL,
		"sha256":    chkRes.ExpectedSha256,
		"assetSize": chkRes.AssetSize,
	})
	recUpd := httptest.NewRecorder()
	mux.ServeHTTP(recUpd, httptest.NewRequest(http.MethodPost, "/api/legado/remote-update?async=1", bytes.NewReader(body)))
	if recUpd.Code != http.StatusAccepted {
		t.Fatalf("remote-update async expected 202, got %d: %s", recUpd.Code, recUpd.Body.String())
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job := app.snapshotUpdateJob()
		if job != nil && job.Status == "done" {
			break
		}
		if job != nil && job.Status == "error" {
			t.Fatalf("async remote install failed: %s", job.Error)
		}
		time.Sleep(25 * time.Millisecond)
	}
	if got := ReadLegadoVersion(app.root); got != "0.6.1" {
		t.Fatalf("expected installed version 0.6.1, got %q", got)
	}

	// 3. CNB unreachable -> 502 with local fallback message
	legadoRemoteCNBBase = "http://127.0.0.1:1"
	recFail := httptest.NewRecorder()
	mux.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "/api/legado/remote-check?force=1", nil))
	if recFail.Code != http.StatusBadGateway || !strings.Contains(recFail.Body.String(), "本地上传") {
		t.Fatalf("expected 502 with fallback hint, got %d: %s", recFail.Code, recFail.Body.String())
	}
}
