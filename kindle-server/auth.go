package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const sessionCookieName = "lb_session"

type SecurityConfig struct {
	RequirePin bool `json:"requirePin"`
}

func configFilePath(root string) string {
	return filepath.Join(root, "legado-box", "config.json")
}

func activePinFilePath(root string) string {
	if runtime.GOOS == "linux" && filepath.Clean(root) == "/mnt/us" {
		return "/tmp/legado-box.pin"
	}
	return filepath.Join(root, "legado-box", ".active-pin")
}

func loadSecurityConfig(root string) SecurityConfig {
	b, err := os.ReadFile(configFilePath(root))
	if err != nil {
		return SecurityConfig{RequirePin: true}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return SecurityConfig{RequirePin: true}
	}
	var raw struct {
		RequirePin *bool `json:"requirePin"`
	}
	if err := json.Unmarshal(trimmed, &raw); err != nil || raw.RequirePin == nil {
		return SecurityConfig{RequirePin: true}
	}
	return SecurityConfig{RequirePin: *raw.RequirePin}
}

func saveSecurityConfig(root string, cfg SecurityConfig) error {
	p := configFilePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化安全配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入安全配置失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存安全配置失败: %w", err)
	}
	return nil
}

func generateFourDigitPin() string {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return fmt.Sprintf("%04d", time.Now().UnixNano()%10000)
	}
	return fmt.Sprintf("%04d", n.Int64())
}

func generateSessionToken() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}

func isFourDigits(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func readActivePinForQR(root string) string {
	if !loadSecurityConfig(root).RequirePin {
		return ""
	}
	b, err := os.ReadFile(activePinFilePath(root))
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(b))
	if !isFourDigits(s) {
		return ""
	}
	return s
}

func writeActivePinFile(path, pin string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(pin+"\n"), 0o600)
}

func (a *App) initAuth() {
	cfg := loadSecurityConfig(a.root)
	pinPath := activePinFilePath(a.root)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sessions == nil {
		a.sessions = make(map[string]time.Time)
	}
	if a.authFails == nil {
		a.authFails = make(map[string][]time.Time)
	}
	a.requirePin = cfg.RequirePin
	if cfg.RequirePin {
		a.activePin = generateFourDigitPin()
		_ = writeActivePinFile(pinPath, a.activePin)
	} else {
		a.activePin = ""
		_ = os.Remove(pinPath)
	}
}

func (a *App) cleanupAuthFiles() {
	_ = os.Remove(activePinFilePath(a.root))
}

func (a *App) isPinRequired() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.requirePin
}

func (a *App) currentPin() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.requirePin {
		return ""
	}
	return a.activePin
}

func (a *App) isAuthenticated(r *http.Request) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.requirePin {
		return true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	_, ok := a.sessions[c.Value]
	return ok
}

func (a *App) issueSessionCookie(w http.ResponseWriter) string {
	token := generateSessionToken()
	a.mu.Lock()
	if a.sessions == nil {
		a.sessions = make(map[string]time.Time)
	}
	a.sessions[token] = time.Now()
	a.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return token
}

func (a *App) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *App) setRequirePin(enable bool, rotate bool) (string, error) {
	if err := saveSecurityConfig(a.root, SecurityConfig{RequirePin: enable}); err != nil {
		return "", err
	}
	pinPath := activePinFilePath(a.root)

	a.mu.Lock()
	defer a.mu.Unlock()

	a.requirePin = enable
	if !enable {
		a.activePin = ""
		a.sessions = make(map[string]time.Time)
		a.authFails = make(map[string][]time.Time)
		_ = os.Remove(pinPath)
		return "", nil
	}

	if a.activePin == "" || rotate {
		a.activePin = generateFourDigitPin()
		if err := writeActivePinFile(pinPath, a.activePin); err != nil {
			return "", fmt.Errorf("写入验证码文件失败: %w", err)
		}
		a.sessions = make(map[string]time.Time)
		a.authFails = make(map[string][]time.Time)
	}
	return a.activePin, nil
}

func clientIPFromRequest(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}

func (a *App) checkAuthRateLimit(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-60 * time.Second)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.authFails == nil {
		return true
	}
	hist := a.authFails[ip]
	kept := hist[:0]
	for _, t := range hist {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(a.authFails, ip)
		return true
	}
	a.authFails[ip] = kept
	return len(kept) < 5
}

func (a *App) recordAuthFailure(ip string) {
	now := time.Now()
	cutoff := now.Add(-60 * time.Second)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.authFails == nil {
		a.authFails = make(map[string][]time.Time)
	}
	var kept []time.Time
	for _, t := range a.authFails[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	a.authFails[ip] = kept
}

func (a *App) clearAuthFailures(ip string) {
	a.mu.Lock()
	delete(a.authFails, ip)
	a.mu.Unlock()
}

func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.isAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"ok":           false,
				"authRequired": true,
				"error":        "请输入验证码解锁",
			})
			return
		}
		next(w, r)
	}
}

func (a *App) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"requirePin":    a.isPinRequired(),
		"authenticated": a.isAuthenticated(r),
		"deviceName":    a.deviceName,
	})
}

func (a *App) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	ip := clientIPFromRequest(r)
	if !a.checkAuthRateLimit(ip) {
		writeJSONError(w, http.StatusTooManyRequests, "尝试次数过多，请 1 分钟后再试")
		return
	}

	var req struct {
		Pin string `json:"pin"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	pin := strings.TrimSpace(req.Pin)
	if !isFourDigits(pin) {
		a.recordAuthFailure(ip)
		writeJSONError(w, http.StatusBadRequest, "请输入 4 位数字验证码")
		return
	}

	if !a.isPinRequired() {
		a.touchActivity()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}

	expected := a.currentPin()
	if len(expected) != 4 || subtle.ConstantTimeCompare([]byte(pin), []byte(expected)) != 1 {
		a.recordAuthFailure(ip)
		writeJSONError(w, http.StatusUnauthorized, "验证码错误，请核对 Kindle 屏幕")
		return
	}

	a.clearAuthFailures(ip)
	a.issueSessionCookie(w)
	a.touchActivity()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleSecuritySettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"requirePin": a.isPinRequired(),
			"pin":        a.currentPin(),
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			RequirePin *bool `json:"requirePin"`
			RotatePin  bool  `json:"rotatePin"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		enable := a.isPinRequired()
		if req.RequirePin != nil {
			enable = *req.RequirePin
		}
		pin, err := a.setRequirePin(enable, req.RotatePin)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if enable {
			a.issueSessionCookie(w)
		} else {
			a.clearSessionCookie(w, r)
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"requirePin": enable,
			"pin":        pin,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}
