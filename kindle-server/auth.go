package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	sessionCookieName        = "lb_session"
	trustCookieName          = "lb_trust"
	trustCookieMaxAge        = 180 * 24 * 3600
	defaultPairCodeTTL       = 10 * time.Minute
	defaultHandoffTicketTTL  = 45 * time.Second
)

type SecurityConfig struct {
	RequirePin bool `json:"requirePin"`
}

type activePairFilePayload struct {
	Code        string `json:"code"`
	ExpiresUnix int64  `json:"expiresUnix"`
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

func activePairFilePath(root string) string {
	if runtime.GOOS == "linux" && filepath.Clean(root) == "/mnt/us" {
		return "/tmp/legado-box.pair"
	}
	return filepath.Join(root, "legado-box", ".active-pair")
}

func localTokenFilePath(root string) string {
	if runtime.GOOS == "linux" && filepath.Clean(root) == "/mnt/us" {
		return "/tmp/legado-box.local-token"
	}
	return filepath.Join(root, "legado-box", ".local-token")
}

func loadSecurityConfig(root string) SecurityConfig {
	cfg := loadBoxConfig(root)
	if cfg.RequirePin == nil {
		return SecurityConfig{RequirePin: true}
	}
	return SecurityConfig{RequirePin: *cfg.RequirePin}
}

func saveSecurityConfig(root string, sec SecurityConfig) error {
	cfg := loadBoxConfig(root)
	cfg.RequirePin = boolPtr(sec.RequirePin)
	return saveBoxConfig(root, cfg)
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

func writeFileAtomic0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.tmp.%d.%d", filepath.Base(path), os.Getpid(), time.Now().UnixNano()))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func writeActivePinFile(path, pin string) error {
	return writeFileAtomic0600(path, []byte(pin+"\n"))
}

func generateHexToken(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func writeActivePairFile(path, code string, expiresUnix int64) error {
	data, err := json.Marshal(activePairFilePayload{Code: code, ExpiresUnix: expiresUnix})
	if err != nil {
		return err
	}
	return writeFileAtomic0600(path, append(data, '\n'))
}

func readActivePairFile(path string) (string, int64) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", 0
	}
	var p activePairFilePayload
	if err := json.Unmarshal(bytesTrimSpaceBOM(b), &p); err != nil {
		return "", 0
	}
	p.Code = strings.ToLower(strings.TrimSpace(p.Code))
	if p.Code == "" || p.ExpiresUnix <= time.Now().Unix() {
		return "", 0
	}
	return p.Code, p.ExpiresUnix
}

func bytesTrimSpaceBOM(b []byte) []byte {
	s := strings.TrimPrefix(string(b), "\xEF\xBB\xBF")
	return []byte(strings.TrimSpace(s))
}

func readActivePairForQR(root string) string {
	if !loadSecurityConfig(root).RequirePin {
		return ""
	}
	code, _ := readActivePairFile(activePairFilePath(root))
	return code
}

func ensureActivePairForQR(root string) string {
	if !loadSecurityConfig(root).RequirePin {
		return ""
	}
	pairPath := activePairFilePath(root)
	if code, expUnix := readActivePairFile(pairPath); code != "" && expUnix-time.Now().Unix() > 120 {
		return code
	}
	code := generateHexToken(6)
	exp := time.Now().Add(defaultPairCodeTTL)
	if err := writeActivePairFile(pairPath, code, exp.Unix()); err != nil {
		return ""
	}
	return code
}

func (a *App) initAuth() {
	cfg := loadSecurityConfig(a.root)
	pinPath := activePinFilePath(a.root)
	pairPath := activePairFilePath(a.root)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sessions == nil {
		a.sessions = make(map[string]time.Time)
	}
	if a.authFails == nil {
		a.authFails = make(map[string][]time.Time)
	}
	if a.pairCodes == nil {
		a.pairCodes = make(map[string]time.Time)
	}
	if a.handoffTickets == nil {
		a.handoffTickets = make(map[string]time.Time)
	}
	a.requirePin = cfg.RequirePin
	a.localToken = generateHexToken(16)
	_ = writeFileAtomic0600(localTokenFilePath(a.root), []byte(a.localToken+"\n"))
	if cfg.RequirePin {
		code := generateHexToken(6)
		exp := time.Now().Add(defaultPairCodeTTL)
		a.pairCodes[code] = exp
		_ = writeActivePairFile(pairPath, code, exp.Unix())
		a.activePin = generateFourDigitPin()
		_ = writeActivePinFile(pinPath, a.activePin)
	} else {
		a.activePin = ""
		a.pairCodes = make(map[string]time.Time)
		_ = os.Remove(pinPath)
		_ = os.Remove(pairPath)
	}
}

func (a *App) cleanupAuthFiles() {
	_ = os.Remove(activePinFilePath(a.root))
	_ = os.Remove(activePairFilePath(a.root))
	_ = os.Remove(localTokenFilePath(a.root))
}

func (a *App) issuePairCodeLocked(ttl time.Duration, replaceExisting bool) (string, int64) {
	if ttl <= 0 {
		ttl = defaultPairCodeTTL
	}
	if a.pairCodes == nil || replaceExisting {
		a.pairCodes = make(map[string]time.Time)
	} else {
		now := time.Now()
		for k, exp := range a.pairCodes {
			if !now.Before(exp) {
				delete(a.pairCodes, k)
			}
		}
		if len(a.pairCodes) >= 32 {
			a.pairCodes = make(map[string]time.Time)
		}
	}
	code := generateHexToken(6)
	exp := time.Now().Add(ttl)
	a.pairCodes[code] = exp
	_ = writeActivePairFile(activePairFilePath(a.root), code, exp.Unix())
	return code, exp.Unix()
}

func (a *App) getOrIssueActivePairCode(ttl time.Duration, forceNew bool) (string, int64) {
	if !a.isPinRequired() {
		return "", 0
	}
	if !forceNew {
		if code, expUnix := readActivePairFile(activePairFilePath(a.root)); code != "" && expUnix-time.Now().Unix() > 60 {
			a.mu.Lock()
			if a.pairCodes == nil {
				a.pairCodes = make(map[string]time.Time)
			}
			a.pairCodes[code] = time.Unix(expUnix, 0)
			a.mu.Unlock()
			return code, expUnix
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.issuePairCodeLocked(ttl, forceNew)
}

func (a *App) consumePairCode(code string) bool {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return false
	}
	pairPath := activePairFilePath(a.root)
	now := time.Now()

	a.mu.Lock()
	defer a.mu.Unlock()
	for k, exp := range a.pairCodes {
		if now.After(exp) {
			delete(a.pairCodes, k)
		}
	}
	if exp, ok := a.pairCodes[code]; ok && !now.After(exp) {
		delete(a.pairCodes, code)
		if fileCode, _ := readActivePairFile(pairPath); fileCode == code {
			_ = os.Remove(pairPath)
		}
		return true
	}
	if fileCode, _ := readActivePairFile(pairPath); fileCode == code {
		_ = os.Remove(pairPath)
		return true
	}
	return false
}

func (a *App) issueHandoffTicket(ttl time.Duration) string {
	if ttl <= 0 {
		ttl = defaultHandoffTicketTTL
	}
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.handoffTickets == nil {
		a.handoffTickets = make(map[string]time.Time)
	}
	for k, exp := range a.handoffTickets {
		if now.After(exp) {
			delete(a.handoffTickets, k)
		}
	}
	if len(a.handoffTickets) >= 64 {
		a.handoffTickets = make(map[string]time.Time)
	}
	ticket := generateHexToken(16)
	a.handoffTickets[ticket] = now.Add(ttl)
	return ticket
}

func (a *App) consumeHandoffTicket(ticket string) bool {
	ticket = strings.ToLower(strings.TrimSpace(ticket))
	if ticket == "" {
		return false
	}
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, exp := range a.handoffTickets {
		if now.After(exp) {
			delete(a.handoffTickets, k)
		}
	}
	if exp, ok := a.handoffTickets[ticket]; ok && !now.After(exp) {
		delete(a.handoffTickets, ticket)
		return true
	}
	return false
}

func extractAndroidModelFromUA(userAgent string) string {
	idx := strings.Index(userAgent, " Build/")
	if idx <= 0 {
		return ""
	}
	head := userAgent[:idx]
	start := strings.LastIndexAny(head, ";(")
	if start >= 0 {
		head = head[start+1:]
	}
	model := cleanShelfText(head)
	if model == "" {
		return ""
	}
	lower := strings.ToLower(model)
	if lower == "k" || lower == "android" || lower == "mobile" || strings.HasPrefix(lower, "android ") {
		return ""
	}
	if len([]rune(model)) > 40 {
		model = string([]rune(model)[:40])
	}
	return model
}

func readClientMetaHeaders(r *http.Request) (string, string) {
	if r == nil {
		return "", ""
	}
	rawName := strings.TrimSpace(r.Header.Get("X-LegadoBox-Client-Name"))
	if rawName != "" {
		if decoded, err := url.QueryUnescape(rawName); err == nil {
			rawName = decoded
		}
	}
	rawKey := strings.TrimSpace(r.Header.Get("X-LegadoBox-Client-Key"))
	return strings.TrimSpace(rawName), rawKey
}

func inferClientName(userAgent string) string {
	ua := strings.ToLower(userAgent)
	if strings.Contains(ua, "legadoboxcompanion") {
		if m := extractAndroidModelFromUA(userAgent); m != "" {
			return m
		}
		return "LegadoBox 手机版"
	}
	switch {
	case strings.Contains(ua, "iphone"):
		if strings.Contains(ua, "micromessenger") {
			return "iPhone 微信"
		}
		return "iPhone Safari"
	case strings.Contains(ua, "ipad"):
		return "iPad Safari"
	case strings.Contains(ua, "android"):
		switch {
		case strings.Contains(ua, "micromessenger"):
			return "Android 微信"
		case strings.Contains(ua, "edg"):
			return "Android Edge"
		case strings.Contains(ua, "chrome"):
			return "Android Chrome"
		default:
			return "Android 浏览器"
		}
	case strings.Contains(ua, "macintosh") || strings.Contains(ua, "mac os x"):
		switch {
		case strings.Contains(ua, "edg"):
			return "Mac Edge"
		case strings.Contains(ua, "chrome"):
			return "Mac Chrome"
		case strings.Contains(ua, "firefox"):
			return "Mac Firefox"
		case strings.Contains(ua, "safari"):
			return "Mac Safari"
		default:
			return "Mac 浏览器"
		}
	case strings.Contains(ua, "windows"):
		switch {
		case strings.Contains(ua, "edg"):
			return "Windows Edge"
		case strings.Contains(ua, "chrome"):
			return "Windows Chrome"
		case strings.Contains(ua, "firefox"):
			return "Windows Firefox"
		default:
			return "Windows 浏览器"
		}
	case strings.Contains(ua, "linux"):
		return "Linux 浏览器"
	default:
		return "已绑定设备"
	}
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

func extractTrustToken(r *http.Request) string {
	if c, err := r.Cookie(trustCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) > 7 && strings.EqualFold(authz[:7], "Bearer ") {
		return strings.TrimSpace(authz[7:])
	}
	return ""
}

func (a *App) matchedTrustedClientID(r *http.Request) string {
	tok := extractTrustToken(r)
	if tok == "" {
		return ""
	}
	if tc, ok := a.matchTrustedClient(tok); ok {
		return tc.ID
	}
	return ""
}

func (a *App) isAuthenticated(r *http.Request) bool {
	a.mu.Lock()
	if !a.requirePin {
		a.mu.Unlock()
		return true
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if _, ok := a.sessions[c.Value]; ok {
			a.mu.Unlock()
			return true
		}
	}
	a.mu.Unlock()
	return a.matchedTrustedClientID(r) != ""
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

func (a *App) issueTrustCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     trustCookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   trustCookieMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *App) clearTrustCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     trustCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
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
	if _, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.RequirePin = boolPtr(enable)
		return nil
	}); err != nil {
		return "", err
	}
	pinPath := activePinFilePath(a.root)

	pairPath := activePairFilePath(a.root)

	a.mu.Lock()
	defer a.mu.Unlock()

	a.requirePin = enable
	if !enable {
		a.activePin = ""
		a.sessions = make(map[string]time.Time)
		a.authFails = make(map[string][]time.Time)
		a.pairCodes = make(map[string]time.Time)
		_ = os.Remove(pinPath)
		_ = os.Remove(pairPath)
		return "", nil
	}

	if a.activePin == "" || rotate {
		a.activePin = generateFourDigitPin()
		if err := writeActivePinFile(pinPath, a.activePin); err != nil {
			return "", fmt.Errorf("写入验证码文件失败: %w", err)
		}
		a.sessions = make(map[string]time.Time)
		a.authFails = make(map[string][]time.Time)
		a.issuePairCodeLocked(defaultPairCodeTTL, true)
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
	tel := platformStaticTelemetry()
	trustedID := a.matchedTrustedClientID(r)
	if trustedID != "" {
		hdrName, hdrKey := readClientMetaHeaders(r)
		a.syncTrustedClientMeta(trustedID, hdrName, hdrKey)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"requirePin":    a.isPinRequired(),
		"authenticated": a.isAuthenticated(r),
		"trusted":       trustedID != "",
		"deviceId":      a.getDeviceID(),
		"deviceAlias":   a.getDeviceAlias(),
		"deviceName":    a.displayDeviceName(),
		"model":         tel.Model,
		"modelCode":     tel.ModelCode,
		"mdnsHost":      a.mdnsHostName(),
	})
}

func (a *App) issueTrustedBinding(w http.ResponseWriter, r *http.Request, requestedName, clientKey string) (TrustedClient, string, error) {
	hdrName, hdrKey := readClientMetaHeaders(r)
	name := strings.TrimSpace(requestedName)
	if name == "" {
		name = hdrName
	}
	if name == "" {
		name = inferClientName(r.UserAgent())
	}
	key := strings.TrimSpace(clientKey)
	if key == "" {
		key = hdrKey
	}
	tc, rawToken, err := a.upsertTrustedClient(name, key)
	if err != nil {
		return TrustedClient{}, "", err
	}
	a.issueTrustCookie(w, rawToken)
	return tc, rawToken, nil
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
		Pin         string `json:"pin"`
		TrustDevice bool   `json:"trustDevice"`
		ClientName  string `json:"clientName"`
		ClientKey   string `json:"clientKey"`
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
	res := map[string]any{"ok": true}
	if req.TrustDevice {
		if tc, rawToken, err := a.issueTrustedBinding(w, r, req.ClientName, req.ClientKey); err == nil {
			res["clientId"] = tc.ID
			res["clientToken"] = rawToken
		}
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleAuthPair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	ip := clientIPFromRequest(r)
	if !a.checkAuthRateLimit(ip) {
		writeJSONError(w, http.StatusTooManyRequests, "验证尝试次数过多，请 1 分钟后再试")
		return
	}
	var req struct {
		Code       string `json:"code"`
		ClientName string `json:"clientName"`
		ClientKey  string `json:"clientKey"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}

	res := map[string]any{
		"ok":         true,
		"deviceId":   a.getDeviceID(),
		"deviceName": a.displayDeviceName(),
		"mdnsHost":   a.mdnsHostName(),
	}
	if !a.isPinRequired() {
		a.clearAuthFailures(ip)
		a.issueSessionCookie(w)
		a.touchActivity()
		writeJSON(w, http.StatusOK, res)
		return
	}

	if !a.consumePairCode(req.Code) {
		a.recordAuthFailure(ip)
		writeJSONError(w, http.StatusUnauthorized, "绑定码已失效，请输入 4 位验证码")
		return
	}

	a.clearAuthFailures(ip)
	a.issueSessionCookie(w)
	a.touchActivity()
	if tc, rawToken, err := a.issueTrustedBinding(w, r, req.ClientName, req.ClientKey); err == nil {
		res["clientId"] = tc.ID
		res["clientToken"] = rawToken
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleAuthPairCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	ip := a.resolveAccessIP(r)
	ipBase := fmt.Sprintf("http://%s:%d", ip, a.port)
	mdnsBase := fmt.Sprintf("http://%s:%d", a.mdnsHostName(), a.port)
	if !a.isPinRequired() {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"ipUrl":   ipBase,
			"mdnsUrl": mdnsBase,
			"pairUrl": ipBase,
		})
		return
	}
	code, expUnix := a.getOrIssueActivePairCode(defaultPairCodeTTL, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"code":        code,
		"expiresUnix": expUnix,
		"ipUrl":       ipBase,
		"mdnsUrl":     mdnsBase,
		"pairUrl":     ipBase + "/?pair=" + code,
	})
}

func (a *App) handleAuthTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	ip := clientIPFromRequest(r)
	if !a.checkAuthRateLimit(ip) {
		writeJSONError(w, http.StatusTooManyRequests, "验证尝试次数过多，请 1 分钟后再试")
		return
	}
	var req struct {
		Ticket      string `json:"ticket"`
		TrustDevice *bool  `json:"trustDevice"`
		ClientName  string `json:"clientName"`
		ClientKey   string `json:"clientKey"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}

	res := map[string]any{
		"ok":         true,
		"deviceId":   a.getDeviceID(),
		"deviceName": a.displayDeviceName(),
		"mdnsHost":   a.mdnsHostName(),
	}
	if !a.isPinRequired() {
		a.clearAuthFailures(ip)
		a.issueSessionCookie(w)
		a.touchActivity()
		writeJSON(w, http.StatusOK, res)
		return
	}

	if !a.consumeHandoffTicket(req.Ticket) {
		a.recordAuthFailure(ip)
		writeJSONError(w, http.StatusUnauthorized, "跨设备跳转票据已失效，请输入 4 位验证码")
		return
	}

	a.clearAuthFailures(ip)
	a.issueSessionCookie(w)
	a.touchActivity()
	trust := true
	if req.TrustDevice != nil {
		trust = *req.TrustDevice
	}
	if trust {
		if tc, rawToken, err := a.issueTrustedBinding(w, r, req.ClientName, req.ClientKey); err == nil {
			res["clientId"] = tc.ID
			res["clientToken"] = rawToken
		}
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if cid := a.matchedTrustedClientID(r); cid != "" {
		_ = a.revokeTrustedClient(cid)
	}
	a.clearSessionCookie(w, r)
	a.clearTrustCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleSecuritySettings(w http.ResponseWriter, r *http.Request) {
	curClientID := a.matchedTrustedClientID(r)
	if curClientID != "" {
		hdrName, hdrKey := readClientMetaHeaders(r)
		a.syncTrustedClientMeta(curClientID, hdrName, hdrKey)
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"requirePin":     a.isPinRequired(),
			"pin":            a.currentPin(),
			"trustedClients": a.listTrustedClients(curClientID),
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
			"ok":             true,
			"requirePin":     enable,
			"pin":            pin,
			"trustedClients": a.listTrustedClients(curClientID),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleSecurityClients(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 DELETE")
		return
	}
	a.touchActivity()
	curClientID := a.matchedTrustedClientID(r)
	if r.URL.Query().Get("all") == "1" {
		if err := a.revokeAllTrustedClients(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.clearTrustCookie(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"trustedClients": []TrustedClientView{},
		})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 id 参数")
		return
	}
	if err := a.revokeTrustedClient(id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if id == curClientID {
		a.clearTrustCookie(w)
		curClientID = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"trustedClients": a.listTrustedClients(curClientID),
	})
}
