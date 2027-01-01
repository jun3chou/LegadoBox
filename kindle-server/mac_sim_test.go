//go:build darwin && boxsim

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const simName = "Mac 模拟 Kindle"

type macSim struct {
	discovery      simDiscovery
	light          DeviceLightState
	mu             sync.Mutex
	root           string
	port           int
	auth, data     *App
	routes         http.Handler
	phone          *http.Server
	cfg            simConfig
	boot, revision int
	started        time.Time
	stop           context.CancelFunc
}

func TestMacSimulator(t *testing.T) {
	raw := os.Getenv("BOX_SIM_PORT")
	if raw == "" {
		t.Skip("Use scripts/box-sim.command")
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1024 || port > 65535 {
		t.Fatal("BOX_SIM_PORT 需要在 1024 到 65535 之间")
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	s := newMacSim(t, port, cancel)
	server := s.server(ln, true)
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()
	fmt.Printf("Mac 模拟器已启动  http://localhost:%d/  ·  仅本机\n", port)
	select {
	case err := <-done:
		t.Fatal(err)
	case <-ctx.Done():
		s.mu.Lock()
		s.closePhone()
		s.mu.Unlock()
		shutdown, finish := context.WithTimeout(context.Background(), 3*time.Second)
		defer finish()
		server.Shutdown(shutdown)
	}
}

func newMacSim(t *testing.T, port int, cancel context.CancelFunc) *macSim {
	s := &macSim{root: t.TempDir(), port: port, stop: cancel, started: time.Now()}
	s.auth = NewApp(filepath.Join(s.root, "auth"), port, "manual", simName, time.Hour)
	if _, err := s.auth.updateBoxConfig(func(c *BoxConfig) error { c.DeviceAlias = simName; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.auth.setRequirePin(true, true); err != nil {
		t.Fatal(err)
	}
	if err := s.configure(simDefault(), true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closePhone()
		s.auth.triggerShutdown()
		s.data.triggerShutdown()
	})
	return s
}

func (s *macSim) configure(c simConfig, reset bool) error {
	if !c.valid() {
		return fmt.Errorf("模拟参数无效")
	}
	data := s.data
	if reset || s.cfg.Books != c.Books {
		dir, err := os.MkdirTemp(s.root, "shelf-")
		if err != nil {
			return err
		}
		if err := simSeed(dir, c.Books); err != nil {
			return err
		}
		data = newTestAppNoPin(dir, s.port, "manual", simName, 15*time.Minute)
	}
	path := filepath.Join(data.root, "kindle-legado", "VERSION")
	if v := c.version(true); v != "" {
		if err := os.WriteFile(path, []byte(v+"\n"), 0600); err != nil {
			return err
		}
	} else if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if data != s.data {
		if old := s.data; old != nil {
			old.triggerShutdown()
			os.RemoveAll(old.root)
		}
		s.discovery = newSimDiscovery()
		s.light = DeviceLightState{HasFrontlight: true, MaxFrontlight: 24, Frontlight: 12, MaxWarmth: 24, Warmth: 6}
		s.data = data
		s.routes = data.routes()
	}
	if reset || c.version(false) != s.cfg.version(false) {
		s.boot++
	}
	data.invalidateStatusCache()
	s.revision++
	s.cfg = c
	return nil
}

func (s *macSim) server(ln net.Listener, local bool) *http.Server {
	return &http.Server{Addr: ln.Addr().String(), Handler: s.handler(ln.Addr().String(), local),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
}

func (s *macSim) closePhone() {
	if s.phone != nil {
		s.phone.Close()
		s.phone = nil
	}
}

// Bind a single private Wi-Fi/Ethernet address only after an explicit local action.
func (s *macSim) openPhone() error {
	if s.phone != nil {
		return nil
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, it := range interfaces {
		if !strings.HasPrefix(it.Name, "en") || it.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := it.Addrs()
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil || !ip.IsPrivate() {
				continue
			}
			ln, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(s.port)))
			if err != nil {
				return err
			}
			s.phone = s.server(ln, false)
			go s.phone.Serve(ln)
			return nil
		}
	}
	return fmt.Errorf("未找到局域网 IPv4 地址，请先连接 Wi-Fi")
}

func (s *macSim) control(w http.ResponseWriter, r *http.Request, local bool) {
	if r.Method != "GET" && r.Header.Get("X-Box-Simulator") != "1" {
		writeJSONError(w, 403, "无效操作")
		return
	}
	var err error
	switch r.Method + " " + r.URL.Path {
	case "GET /__sim/config":
	case "POST /__sim/config":
		var c simConfig
		if json.NewDecoder(r.Body).Decode(&c) != nil {
			writeJSONError(w, 400, "参数错误")
			return
		}
		err = s.configure(c, false)
	case "POST /__sim/reset":
		err = s.configure(simDefault(), true)
	case "POST /__sim/phone", "POST /__sim/disconnect", "POST /__sim/stop":
		if !local {
			writeJSONError(w, 403, "仅限 Mac 本机")
			return
		}
		switch r.URL.Path {
		case "/__sim/stop":
			s.stop()
		case "/__sim/disconnect":
			s.closePhone()
		default:
			err = s.openPhone()
		}
	default:
		http.NotFound(w, r)
		return
	}
	result := map[string]any{"ok": true, "config": s.cfg, "local": local}
	if local && s.phone != nil && err == nil {
		url := "http://" + s.phone.Addr + "/"
		result["url"] = url
		if r.URL.Path == "/__sim/phone" {
			code, _ := s.auth.getOrIssueActivePairCode(defaultPairCodeTTL, true)
			pin := s.auth.currentPin()
			var png []byte
			png, err = RenderQRCardPNGWithOptions(url+"?pair="+code, url, "", pin)
			result["pin"] = pin
			result["qr"] = base64.StdEncoding.EncodeToString(png)
		}
	}
	if err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, result)
}

// Reload from the checkout on demand. No filesystem polling or packaged assets.
func simHash() string {
	h := sha256.New()
	for _, dir := range []string{"web", "../tests/simulator"} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if f, err := e.Info(); err == nil {
				fmt.Fprint(h, e.Name(), f.Size(), f.ModTime().UnixNano())
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8])
}

func (s *macSim) page(w http.ResponseWriter, r *http.Request, local bool) {
	b, err := os.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if local && !s.auth.isAuthenticated(r) {
		s.auth.issueSessionCookie(w)
	}
	// Each browser discards only simulated status and changelogs on scenario change.
	stamp := fmt.Sprintf("%s-%d", s.auth.bootID, s.revision)
	html := strings.NewReplacer("<head>", `<head><script src="/__sim/cache.js" data-sample="`+s.data.bootID+`" data-scenario="`+stamp+`"></script>`, "__UI_HASH__", simHash(), "__BOX_VERSION__", s.cfg.version(false),
		"</head>", `<link rel="stylesheet" href="/__sim/panel.css"></head>`,
		`<div class="brand">`, `<div class="brand"><button type="button" id="simOpen">模拟</button>`,
		"</body>", `<script src="/__sim/panel.js"></script></body>`).Replace(string(b))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, html)
}

// Browsers share cookies across ports. Keep both session and trust cookies
// scoped to this preview while using the regular authentication handlers.
type simCookieWriter struct {
	http.ResponseWriter
	prefix string
}

func (w simCookieWriter) scopeCookies() {
	for i, line := range w.Header().Values("Set-Cookie") {
		if strings.HasPrefix(line, sessionCookieName+"=") || strings.HasPrefix(line, trustCookieName+"=") {
			w.Header()["Set-Cookie"][i] = w.prefix + line
		}
	}
}

func (w simCookieWriter) WriteHeader(code int) {
	w.scopeCookies()
	w.ResponseWriter.WriteHeader(code)
}

func (w simCookieWriter) Write(data []byte) (int, error) {
	w.scopeCookies()
	return w.ResponseWriter.Write(data)
}

func (s *macSim) handler(addr string, local bool) http.Handler {
	prefix := "boxsim_" + strconv.Itoa(s.port) + "_"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "connect-src 'self'; img-src 'self' data: blob:; frame-ancestors 'none'")
		origin := r.Header.Get("Origin")
		if (r.Host != addr && !(local && r.Host == fmt.Sprintf("localhost:%d", s.port))) || (origin != "" && origin != "http://"+r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" && r.Method != "GET" {
			writeJSONError(w, 403, "仅支持同源访问")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		p := r.URL.Path
		if r.Method == "GET" {
			switch {
			case p == "/__sim/ping":
				fmt.Fprintln(w, "LegadoBox Mac Simulator")
				return
			case p == "/__sim/cache.js" || p == "/__sim/panel.js" || p == "/__sim/panel.css":
				http.ServeFile(w, r, "../tests/simulator/"+filepath.Base(p))
				return
			case strings.HasPrefix(p, "/assets/"):
				name := strings.TrimPrefix(p, "/assets/")
				if filepath.Base(name) == name && !strings.HasPrefix(name, ".") {
					switch filepath.Ext(name) {
					case ".js", ".css", ".png", ".woff2", ".svg":
						if fi, err := os.Lstat("web/" + name); err == nil && fi.Mode().IsRegular() {
							http.ServeFile(w, r, "web/"+name)
							return
						}
					}
				}
				http.NotFound(w, r)
				return
			}
		}
		cookies := r.Cookies()
		r.Header.Del("Cookie")
		for _, cookie := range cookies {
			if cookie.Name == prefix+sessionCookieName || cookie.Name == prefix+trustCookieName {
				cookie.Name = strings.TrimPrefix(cookie.Name, prefix)
				r.AddCookie(cookie)
			}
		}
		if p == "/" || strings.HasPrefix(p, "/api/auth/") || p == "/api/settings/security" {
			w = simCookieWriter{w, prefix}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if !local && (s.phone == nil || s.phone.Addr != addr) {
			writeJSONError(w, 403, "已断开")
			return
		}
		switch p {
		case "/":
			if r.Method != "GET" {
				http.NotFound(w, r)
				return
			}
			s.page(w, r, local)
			return
		case "/api/qr.png":
			if local && r.Method == "GET" && s.auth.isAuthenticated(r) {
				address := "http://" + r.Host + "/"
				if s.phone != nil {
					address = "http://" + s.phone.Addr + "/"
				}
				png, err := RenderQRCardPNGWithOptions(address, address, "", s.auth.currentPin())
				if err != nil {
					writeJSONError(w, 500, "模拟二维码生成失败")
					return
				}
				w.Header().Set("Content-Type", "image/png")
				w.Write(png)
				return
			}
		case "/api/settings/security":
			if local && r.Method == "GET" && s.auth.isAuthenticated(r) {
				s.auth.handleSecuritySettings(w, r)
				return
			}
		case "/api/auth/status":
			s.auth.handleAuthStatus(w, r)
			return
		case "/api/auth/verify":
			s.auth.handleAuthVerify(w, r)
			return
		case "/api/auth/pair":
			s.auth.handleAuthPair(w, r)
			return
		case "/api/auth/logout":
			s.auth.handleAuthLogout(w, r)
			return
		}
		if p != "/api/sync/info" && p != "/api/health" && p != "/manifest.json" && p != "/icon.svg" && !s.auth.isAuthenticated(r) {
			writeJSONError(w, 401, "请先验证模拟设备")
			return
		}
		if strings.HasPrefix(p, "/__sim/") {
			s.control(w, r, local)
			return
		}
		if s.cfg.Network == "slow" && strings.HasPrefix(p, "/api/") {
			s.mu.Unlock()
			time.Sleep(1200 * time.Millisecond)
			s.mu.Lock()
			if r.Context().Err() != nil {
				return
			}
		}
		if s.cfg.Network == "offline" && strings.HasPrefix(p, "/api/") {
			writeJSONError(w, 503, "模拟设备已离线")
			return
		}
		s.api(w, r)
	})
}

func (s *macSim) status(host string) StatusResponse {
	c := s.cfg
	st := s.data.snapshotStatus()
	m := simModels[c.Model]
	ip, _, _ := net.SplitHostPort(host)
	if ip == "localhost" {
		ip = "127.0.0.1"
	}
	screens := map[string]string{"KT6": "1072×1448", "PW5": "1236×1648", "PW6": "1264×1680", "KOA3": "1264×1680"}
	st.SystemTelemetry = SystemTelemetry{Model: m.name, ModelCode: m.code, ModelFamily: m.family,
		UptimeSec: 7200 + int64(time.Since(s.started).Seconds()), Firmware: "5.17.1", Screen: screens[c.Model], BatteryLevel: c.Battery, BatteryStatus: "Discharging",
		IP: ip, WifiSsid: "Mac Simulator", WifiQuality: 85, WifiSignalDbm: -55, MemTotalBytes: 512 << 20, MemAvailBytes: 280 << 20}
	st.Version, st.LegadoVersion, st.LegadoRunning = c.version(false), c.version(true), c.Reader == "running"
	st.DeviceID, st.DeviceName, st.DeviceAlias = s.auth.getDeviceID(), simName, simName
	st.TotalBytes, st.FreeBytes, st.RequirePin = 16<<30, uint64(c.Free)<<30, true
	st.BootID, st.UIHash = fmt.Sprintf("%s-%d", s.auth.bootID, s.boot), simHash()
	st.SourcesCount = len(s.discovery.sources)
	st.LanSyncEnabled = s.discovery.lan
	st.SelfUpdate = nil
	if c.Network != "error" {
		res := c.release(false)
		st.SelfUpdate = &SelfUpdateStatus{LastCheckedUnix: time.Now().Unix(), Result: &res}
	}
	return st
}

func (s *macSim) api(w http.ResponseWriter, r *http.Request) {
	c := s.cfg
	path := r.URL.Path
	reader := strings.HasPrefix(path, "/api/legado/")
	switch r.Method + " " + path {
	case "GET /api/status":
		writeJSON(w, 200, s.status(r.Host))
	case "POST /api/restart":
		s.boot++
		s.started = time.Now()
		writeJSON(w, 200, map[string]any{"ok": true})
	case "POST /api/mode":
		mode := r.URL.Query().Get("mode")
		if mode != "manual" && mode != "daemon" {
			writeJSONError(w, 400, "无效模式")
			return
		}
		s.data.setModeInMemory(mode)
		writeJSON(w, 200, s.status(r.Host))
	case "GET /api/health":
		writeJSON(w, 200, map[string]any{"ok": true, "version": c.version(false), "deviceId": s.auth.getDeviceID(), "bootId": fmt.Sprintf("%s-%d", s.auth.bootID, s.boot), "mode": s.data.mode})
	case "GET /api/sync/info", "GET /api/sync/peers":
		st := s.status(r.Host)
		peer := DiscoveredPeer{DeviceID: st.DeviceID, DeviceName: simName, DeviceAlias: simName, IP: st.IP, Port: s.port,
			Model: st.Model, ModelFamily: st.ModelFamily, ModelCode: st.ModelCode, Firmware: st.Firmware,
			BatteryLevel: c.Battery, Version: st.Version, LegadoVersion: st.LegadoVersion, LegadoRunning: st.LegadoRunning, RequirePin: true}
		if path == "/api/sync/info" {
			writeJSON(w, 200, peer)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "self": peer, "peers": []DiscoveredPeer{}})
	case "GET /api/self-update/check", "GET /api/legado/remote-check", "GET /api/release-notes":
		if c.Network == "error" {
			writeJSONError(w, 502, "模拟更新源不可用")
			return
		}
		if path == "/api/release-notes" {
			writeJSON(w, 200, map[string]any{"ok": true, "items": c.history(r.URL.Query().Get("app") == "legado")})
			return
		}
		writeJSON(w, 200, c.release(reader))
	case "POST /api/self-update/remote", "POST /api/legado/remote-update":
		if c.Network == "fail" || c.Network == "error" {
			writeJSONError(w, 502, "模拟安装失败，保留原版本")
			return
		}
		old := c.version(reader)
		if reader {
			c.ReaderUpdate = "installed"
			if c.Reader == "missing" {
				c.Reader = "stopped"
			}
		} else {
			c.BoxUpdate = "installed"
		}
		if err := s.configure(c, false); err != nil {
			writeJSONError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "message": "模拟更新完成", "oldVersion": old, "newVersion": c.version(reader)})
	case "POST /api/legado/start", "POST /api/legado/stop":
		if c.Reader == "missing" {
			writeJSONError(w, 409, "开源阅读未安装")
			return
		}
		s.cfg.Reader = "stopped"
		if path == "/api/legado/start" {
			s.cfg.Reader = "running"
		}
		writeJSON(w, 200, map[string]any{"ok": true, "message": "已切换模拟运行状态"})
	case "POST /api/shelf/edit":
		s.editShelfGroups(w, r)
	case "GET /api/settings/security":
		writeJSON(w, 200, map[string]any{"ok": true, "requirePin": true, "trustedClients": []any{}})
	// Never forward arbitrary routes. Device controls, actual downloads, LAN
	// discovery and external service calls must stay outside the simulator.
	case "GET /manifest.json", "GET /icon.svg", "GET /api/reading-stats", "GET /api/reading-stubs", "POST /api/reading-stubs", "DELETE /api/reading-stubs", "GET /api/medals/state", "POST /api/medals/state", "GET /api/shelf", "GET /api/books",
		"GET /api/shelf/bookcase", "GET /api/shelf/annotations", "GET /api/annotations", "GET /api/reading-import/status",
		"GET /api/legado/autostart", "GET /api/legado/storage",
		"PATCH /api/wallpapers", "GET /api/wallpapers/receipt-auto", "POST /api/wallpapers/receipt-auto", "POST /api/wallpapers/calendar-auto",
		"GET /api/shelf/cover", "GET /api/shelf/download", "GET /api/books/download", "POST /api/shelf/colors",
		"GET /api/vocabulary", "POST /api/vocabulary", "GET /api/wallpapers/file", "GET /api/fonts/file", "GET /api/files/download", "GET /api/legado/exports/download", "GET /api/reading-import/export",
		"GET /api/wallpapers", "GET /api/fonts", "GET /api/files", "GET /api/files/preview",
		"POST /api/shelf/finished", "POST /api/shelf/bookcase", "PATCH /api/shelf":
		if path == "/api/shelf" && r.Method == "GET" {
			q := r.URL.Query()
			q.Del("live")
			r.URL.RawQuery = q.Encode()
		} // No Kindle worker.
		if c.Reader == "running" && (path == "/api/shelf/finished" || path == "/api/shelf" && r.Method == "PATCH") {
			writeJSONError(w, 409, "请先退出开源阅读")
			return
		}
		s.routes.ServeHTTP(w, r)
	default:
		if !s.simDevice(w, r) && !s.simDiscover(w, r) {
			writeJSONError(w, 501, "此操作需要连接真实设备或服务")
		}
	}
}
