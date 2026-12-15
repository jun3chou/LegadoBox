//go:build darwin && boxsim

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Use a virtual LAN address. Tests do not need a Wi-Fi adapter or open a port.
func TestMacSimHTTP(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := newMacSim(t, 9527, cancel)
	const local = "localhost:9527"
	const remote = "192.168.0.42:9527"
	cookies := map[string][]*http.Cookie{}
	call := func(host, method, path string, body any, code int) map[string]any {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(string(data)))
		r.Header.Set("X-Box-Simulator", "1")
		r.Header.Set("Content-Type", "application/json")
		for _, cookie := range cookies[host] {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.handler(host, host == local).ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s got %d, want %d", method, path, w.Code, code)
		}
		if cs := w.Result().Cookies(); len(cs) > 0 {
			cookies[host] = cs
		}
		if path == "/" {
			if !strings.Contains(w.Body.String(), "simOpen") || strings.Contains(w.Body.String(), "__UI_HASH__") {
				t.Fatal("missing live page")
			}
			return nil
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(path, err)
		}
		return out
	}
	call(local, "GET", "/", nil, 200)
	st := call(local, "GET", "/api/status", nil, 200)
	if st["shelfCount"] != float64(8) || st["modelCode"] != "KT6" || st["recentBook"] == nil {
		t.Fatal("default shelf")
	}
	if got := call(local, "GET", "/api/release-notes?app=box", nil, 200)["items"].([]any); len(got) < 2 || len(got[0].(map[string]any)["body"].(string)) < 1000 {
		t.Fatal("missing history")
	}
	call(local, "POST", "/api/self-update", nil, 501)
	call(local, "POST", "/api/sync/run", nil, 501)
	call(local, "POST", "/api/self-update/remote", nil, 200)
	if call(local, "GET", "/api/health", nil, 200)["bootId"] == st["bootId"] {
		t.Fatal("simulated restart")
	}
	c := simDefault()
	c.Books = 0
	c.Reader = "missing"
	c.Network = "fail"
	call(local, "POST", "/__sim/config", c, 200)
	call(local, "POST", "/api/legado/remote-update", nil, 502)
	st = call(local, "GET", "/api/status", nil, 200)
	if st["legadoVersion"] != "" || st["shelfCount"] != float64(0) {
		t.Fatal("failed update mutated state")
	}
	c.Network = "online"
	c.Model = "PW6"
	c.Books = 60
	call(local, "POST", "/__sim/config", c, 200)
	call(local, "POST", "/api/legado/remote-update", nil, 200)
	call(local, "POST", "/api/legado/start", nil, 200)
	st = call(local, "GET", "/api/status", nil, 200)
	if st["legadoRunning"] != true || st["shelfCount"] != float64(60) || st["modelCode"] != "PW6" {
		t.Fatal("reader or large shelf")
	}
	c.Network = "offline"
	call(local, "POST", "/__sim/config", c, 200)
	call(local, "GET", "/api/status", nil, 503)
	call(local, "POST", "/__sim/reset", nil, 200)
	call(local, "GET", "/api/status", nil, 200)
	if s.phone != nil {
		t.Fatal("unexpected LAN listener")
	}
	s.phone = &http.Server{Addr: remote}
	call(remote, "GET", "/", nil, 200)
	call(remote, "GET", "/api/status", nil, 401)
	call(remote, "GET", "/api/sync/info", nil, 200)
	qr := call(local, "POST", "/__sim/phone", nil, 200)
	if !strings.HasPrefix(qr["qr"].(string), "iVBOR") || len(qr["pin"].(string)) != 4 {
		t.Fatal("QR or PIN")
	}
	pair, _ := readActivePairFile(activePairFilePath(s.auth.root))
	call(remote, "POST", "/api/auth/pair", map[string]string{"code": pair}, 200)
	call(remote, "GET", "/api/status", nil, 200)
	call(remote, "POST", "/api/auth/pair", map[string]string{"code": pair}, 401)
	call(remote, "POST", "/__sim/stop", nil, 403)
	call(remote, "POST", "/__sim/phone", nil, 403)
	call(local, "POST", "/__sim/disconnect", nil, 200)
	call(remote, "GET", "/api/status", nil, 403)
	for _, origin := range []string{"", "http://example.org"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+local+"/__sim/phone", nil)
		r.Header.Set("Origin", origin)
		if origin != "" {
			r.Header.Set("X-Box-Simulator", "1")
		}
		for _, cookie := range cookies[local] {
			r.AddCookie(cookie)
		}
		s.handler(local, true).ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("unexpected access to phone control")
		}
	}
}
