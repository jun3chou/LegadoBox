package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsAllowedSelfUpdateURLCNB(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://cnb.cool/legadobox-jun3chou/legadobox-releases/-/releases/download/v4.1.1/legado-box-kindle-v4.1.1.zip", true},
		{"https://asset.cnb.cool/assets/t/abc123", true},
		{"https://sub.cnb.cool/foo/bar", true},
		{"http://cnb.cool/legadobox-jun3chou/legadobox-releases/-/releases", false},
		{"https://evilcnb.cool/x.zip", false},
	}
	for _, tc := range cases {
		if got := isAllowedSelfUpdateURL(tc.url); got != tc.want {
			t.Errorf("isAllowedSelfUpdateURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestCheckSelfUpdateViaCNB(t *testing.T) {
	origAPI := selfUpdateAPIBase
	origGH := selfUpdateGitHubBase
	origCNB := selfUpdateCNBBase
	origProxies := selfUpdateProxyPrefixes
	defer func() {
		selfUpdateAPIBase = origAPI
		selfUpdateGitHubBase = origGH
		selfUpdateCNBBase = origCNB
		selfUpdateProxyPrefixes = origProxies
	}()

	const wantSha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cnbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			http.Error(w, "missing Accept header", http.StatusBadRequest)
			return
		}
		if !strings.Contains(r.URL.Path, "/legadobox-jun3chou/legadobox-releases/-/releases") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"tag_name": "android-v1.0.9",
				"name": "LegadoBox Android v1.0.9",
				"draft": false,
				"assets": [{"name":"legado-box-android-v1.0.9.apk","size":5000000,"hash_algo":"sha256","hash_value":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]
			},
			{
				"tag_name": "v9.9.9",
				"name": "LegadoBox v9.9.9",
				"body": "CNB 更新说明",
				"published_at": "2026-12-13T03:00:00Z",
				"draft": false,
				"assets": [
					{
						"name": "legado-box-kindle-v9.9.9.zip",
						"size": 4680000,
						"path": "/legadobox-jun3chou/legadobox-releases/-/releases/download/v9.9.9/legado-box-kindle-v9.9.9.zip",
						"hash_algo": "sha256",
						"hash_value": "` + wantSha + `"
					}
				]
			}
		]`))
	}))
	defer cnbSrv.Close()

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer badSrv.Close()

	selfUpdateAPIBase = badSrv.URL
	selfUpdateGitHubBase = badSrv.URL
	selfUpdateCNBBase = cnbSrv.URL
	selfUpdateProxyPrefixes = nil

	res, err := CheckSelfUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckSelfUpdate via CNB failed: %v", err)
	}
	if !res.OK || !res.HasUpdate || res.LatestVersion != "9.9.9" {
		t.Fatalf("unexpected CheckSelfUpdate result: %+v", res)
	}
	if res.ExpectedSha256 != wantSha {
		t.Fatalf("expected sha %s, got %s", wantSha, res.ExpectedSha256)
	}
	if !strings.HasPrefix(res.DownloadURL, cnbSrv.URL+"/legadobox-jun3chou/legadobox-releases/-/releases/download/v9.9.9/") {
		t.Fatalf("unexpected DownloadURL: %s", res.DownloadURL)
	}
}

func TestDownloadSelfUpdateZipCNBFirstAndStallFallback(t *testing.T) {
	origGH := selfUpdateGitHubBase
	origCNB := selfUpdateCNBBase
	origProxies := selfUpdateProxyPrefixes
	origStall := selfUpdateStallTimeout
	defer func() {
		selfUpdateGitHubBase = origGH
		selfUpdateCNBBase = origCNB
		selfUpdateProxyPrefixes = origProxies
		selfUpdateStallTimeout = origStall
	}()

	selfUpdateStallTimeout = 150 * time.Millisecond
	selfUpdateProxyPrefixes = nil

	zipPayload := append([]byte{'P', 'K', 0x03, 0x04}, []byte("mock-zip-body")...)
	var cnbHits, ghHits atomic.Int32

	stallingCNB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cnbHits.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte{'P', 'K', 0x03, 0x04})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer stallingCNB.Close()

	goodGH := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ghHits.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(zipPayload)
	}))
	defer goodGH.Close()

	selfUpdateCNBBase = stallingCNB.URL
	selfUpdateGitHubBase = goodGH.URL

	dst := filepath.Join(t.TempDir(), "update.zip")
	rawGHURL := goodGH.URL + "/" + SelfUpdateRepo + "/releases/download/v4.1.1/legado-box-kindle-v4.1.1.zip"

	start := time.Now()
	if err := DownloadSelfUpdateZip(context.Background(), rawGHURL, dst); err != nil {
		t.Fatalf("DownloadSelfUpdateZip failed: %v", err)
	}
	elapsed := time.Since(start)
	if cnbHits.Load() != 1 || ghHits.Load() != 1 {
		t.Fatalf("expected CNB tried first then GitHub fallback: cnb=%d gh=%d", cnbHits.Load(), ghHits.Load())
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("stall timeout did not trigger fast enough: %v", elapsed)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != string(zipPayload) {
		t.Fatalf("unexpected downloaded bytes: %q err=%v", string(got), err)
	}
}
