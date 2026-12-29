package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type PeerView struct {
	DeviceID       string `json:"deviceId"`
	DeviceAlias    string `json:"deviceAlias,omitempty"`
	DeviceName     string `json:"deviceName"`
	Model          string `json:"model,omitempty"`
	ModelCode      string `json:"modelCode,omitempty"`
	ModelFamily    string `json:"modelFamily,omitempty"`
	Firmware       string `json:"firmware,omitempty"`
	SerialTail     string `json:"serialTail,omitempty"`
	MdnsHost       string `json:"mdnsHost,omitempty"`
	IP             string `json:"ip"`
	Port           int    `json:"port"`
	Version        string `json:"version,omitempty"`
	LegadoVersion  string `json:"legadoVersion,omitempty"`
	LegadoRunning  bool   `json:"legadoRunning"`
	RequirePin     bool   `json:"requirePin"`
	NeedsPin       bool   `json:"needsPin"`
	LANProtocol    int    `json:"lanProtocol,omitempty"`
	WebDavRev      int64  `json:"webdavRev,omitempty"`
	ReadingRev     int64  `json:"readingRev,omitempty"`
	ShelfCount     int    `json:"shelfCount,omitempty"`
	TodaySec       int64  `json:"todaySec,omitempty"`
	TotalSec       int64  `json:"totalSec,omitempty"`
	RecentBookName string `json:"recentBookName,omitempty"`

	Online         bool   `json:"online"`
	Manual         bool   `json:"manual,omitempty"`
	LastSeenUnix   int64  `json:"lastSeenUnix,omitempty"`
	LastSyncUnix   int64  `json:"lastSyncUnix,omitempty"`
	LastSyncStatus string `json:"lastSyncStatus,omitempty"`
}

type SyncPeerOutcome struct {
	applyPeer   bool
	ReadingHint string `json:"readingHint,omitempty"`

	DeferredOriginals int `json:"deferredOriginals,omitempty"`
	DeferredLocal     int `json:"deferredLocal,omitempty"`

	DeviceID       string `json:"deviceId"`
	DeviceName     string `json:"deviceName"`
	IP             string `json:"ip"`
	Port           int    `json:"port"`
	OK             bool   `json:"ok"`
	NeedsPin       bool   `json:"needsPin,omitempty"`
	Error          string `json:"error,omitempty"`
	ReadingMerged  bool   `json:"readingMerged"`
	ReadingFlushed bool   `json:"readingFlushed"`
	PendingFlush   bool   `json:"pendingFlush"`
	PulledFiles    int    `json:"pulledFiles"`
	PushedFiles    int    `json:"pushedFiles"`
	SkippedFiles   int    `json:"skippedFiles"`
	Summary        string `json:"summary"`
	KeptShelfOrder bool   `json:"keptShelfOrder,omitempty"`
	keptOrder      *lanKeptOrder
}

func (o *SyncPeerOutcome) addCatalog(res WebDavSyncResult) {
	o.DeferredOriginals += res.catalogIn + res.catalogOut
	o.DeferredLocal += res.catalogIn
}

func (o *SyncPeerOutcome) setSyncSummary(summary string, kept *lanKeptOrder) {
	o.keptOrder = kept
	o.KeptShelfOrder = kept != nil
	if o.KeptShelfOrder {
		summary += " · 书架排序各自保留"
	}
	if o.DeferredOriginals > 0 {
		summary += fmt.Sprintf(" · %d 项书目按需下载", o.DeferredOriginals)
	}
	o.Summary = summary
}

func (a *App) buildSelfPeerInfo() DiscoveredPeer {
	st := a.snapshotPeerSummary(false)
	var recentName string
	if st.RecentBook != nil {
		recentName = st.RecentBook.Name
	}
	return DiscoveredPeer{
		DeviceID:        a.getDeviceID(),
		DeviceAlias:     a.getDeviceAlias(),
		DeviceName:      a.displayDeviceName(),
		Model:           st.Model,
		ModelCode:       st.ModelCode,
		ModelFamily:     st.ModelFamily,
		Firmware:        st.Firmware,
		SerialTail:      a.getSerialTail(),
		MdnsHost:        a.mdnsHostName(),
		IP:              st.IP,
		Port:            st.Port,
		Version:         AppVersion,
		LegadoVersion:   st.LegadoVersion,
		LegadoRunning:   st.LegadoRunning,
		RequirePin:      a.isPinRequired(),
		LANProtocol:     a.lanProtocol(),
		WebDavRev:       a.getWebDavRev(),
		ReadingRev:      a.getReadingRev(),
		ShelfCount:      st.ShelfCount,
		TodaySec:        st.ReadingTime.TodaySec,
		TotalSec:        st.ReadingTime.TotalSec,
		RecentBookName:  recentName,
		BatteryLevel:    st.BatteryLevel,
		BatteryCharging: strings.EqualFold(strings.TrimSpace(st.BatteryStatus), "charging"),
	}
}

func (a *App) requireSyncPeerAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.isPinRequired() {
			next(w, r)
			return
		}
		if tok := r.Header.Get(syncPeerTokenHeader); tok != "" && a.isValidTrustedPeerToken(tok) {
			next(w, r)
			return
		}
		if pin := r.Header.Get(syncPeerPinHeader); pin != "" && a.matchCurrentPin(pin) {
			next(w, r)
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":           false,
			"authRequired": true,
			"error":        "需要输入目标 Kindle 屏幕上的 4 位验证码",
		})
	}
}

func (a *App) handleSyncInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, a.buildSelfPeerInfo())
}

func (a *App) handlePeerPair(w http.ResponseWriter, r *http.Request) {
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
		Pin    string          `json:"pin"`
		Sender *DiscoveredPeer `json:"sender"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}

	if a.isPinRequired() {
		pin := strings.TrimSpace(req.Pin)
		if !isFourDigits(pin) || !a.matchCurrentPin(pin) {
			a.recordAuthFailure(ip)
			writeJSONError(w, http.StatusUnauthorized, "验证码错误，请核对目标 Kindle 屏幕上的 4 位数字")
			return
		}
	}
	a.clearAuthFailures(ip)
	a.touchActivity()

	senderID := ""
	if req.Sender != nil && strings.TrimSpace(req.Sender.DeviceID) != "" && req.Sender.DeviceID != a.getDeviceID() {
		senderID = strings.TrimSpace(req.Sender.DeviceID)
		senderIP := ip
		if net.ParseIP(senderIP) == nil {
			senderIP = strings.TrimSpace(req.Sender.IP)
		}
		senderPort := req.Sender.Port
		if senderPort <= 0 {
			senderPort = 9527
		}
		_ = a.upsertKnownPeer(KnownPeer{
			DeviceID:     senderID,
			DeviceAlias:  req.Sender.DeviceAlias,
			DeviceName:   req.Sender.DeviceName,
			Model:        req.Sender.Model,
			ModelCode:    req.Sender.ModelCode,
			ModelFamily:  req.Sender.ModelFamily,
			SerialTail:   req.Sender.SerialTail,
			IP:           senderIP,
			Port:         senderPort,
			RequirePin:   req.Sender.RequirePin,
			LastSeenUnix: time.Now().Unix(),
		})
	}

	peerToken, err := a.issueTrustedPeerToken(senderID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"peerToken": peerToken,
		"peer":      a.buildSelfPeerInfo(),
	})
}

func (a *App) handlePeerTrust(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if target := strings.TrimSpace(r.Header.Get("X-Box-Target")); target != "" && target != a.getDeviceID() {
		writeJSONError(w, http.StatusConflict, errLANIdentity.Error())
		return
	}
	var req struct {
		Sender    *DiscoveredPeer `json:"sender"`
		PeerToken string          `json:"peerToken"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	senderToken := strings.TrimSpace(req.PeerToken)
	if req.Sender == nil || senderToken == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少配对信息")
		return
	}
	senderID := strings.TrimSpace(req.Sender.DeviceID)
	if senderID == "" || senderID == a.getDeviceID() {
		writeJSONError(w, http.StatusBadRequest, "无效的来源设备")
		return
	}
	senderIP := clientIPFromRequest(r)
	if net.ParseIP(senderIP) == nil {
		senderIP = strings.TrimSpace(req.Sender.IP)
	}
	known, hasKnown := a.knownAddress(senderID)
	senderPort := req.Sender.Port
	if senderPort <= 0 {
		if hasKnown && known.Port > 0 {
			senderPort = known.Port
		} else {
			senderPort = 9527
		}
	}
	if a.isPinRequired() {
		tok := strings.TrimSpace(r.Header.Get(syncPeerTokenHeader))
		owner := a.trustedPeerIDForToken(tok)
		if owner == "" {
			writeJSONError(w, http.StatusForbidden, "配对令牌与来源设备不匹配")
			return
		}
		if owner != senderID {
			if !strings.HasPrefix(owner, "peer-") || net.ParseIP(senderIP) == nil {
				writeJSONError(w, http.StatusForbidden, "配对令牌与来源设备不匹配")
				return
			}
			probeCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			probed, err := probePeerInfo(probeCtx, senderIP, senderPort)
			if err != nil || probed.DeviceID != senderID {
				writeJSONError(w, http.StatusForbidden, "无法验证来源设备身份")
				return
			}
			a.rebindTrustedPeerToken(owner, senderID, tok)
		}
	} else {
		if cur := a.getPeerToken(senderID); cur != "" && cur != senderToken {
			writeJSONError(w, http.StatusConflict, "已存在配对令牌")
			return
		}
		if net.ParseIP(senderIP) == nil {
			writeJSONError(w, http.StatusBadRequest, "无效的来源地址")
			return
		}
		probeCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		probed, err := probePeerInfo(probeCtx, senderIP, senderPort)
		if err != nil || probed.DeviceID != senderID {
			writeJSONError(w, http.StatusForbidden, "无法验证来源设备身份")
			return
		}
	}
	a.touchActivity()
	if err := a.upsertKnownPeer(KnownPeer{
		DeviceID:     senderID,
		DeviceAlias:  req.Sender.DeviceAlias,
		DeviceName:   req.Sender.DeviceName,
		Model:        req.Sender.Model,
		ModelCode:    req.Sender.ModelCode,
		ModelFamily:  req.Sender.ModelFamily,
		SerialTail:   req.Sender.SerialTail,
		MdnsHost:     req.Sender.MdnsHost,
		IP:           senderIP,
		Port:         senderPort,
		RequirePin:   req.Sender.RequirePin,
		PeerToken:    senderToken,
		LastSeenUnix: time.Now().Unix(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) provisionReversePeerToken(ctx context.Context, baseURL, peerToken, targetDeviceID string) {
	targetDeviceID = strings.TrimSpace(targetDeviceID)
	if targetDeviceID == "" || targetDeviceID == a.getDeviceID() || a.isDeviceSleeping() {
		return
	}
	reverseToken, err := a.issueTrustedPeerToken(targetDeviceID)
	if err != nil || reverseToken == "" {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"sender":    a.buildSelfPeerInfo(),
		"peerToken": reverseToken,
	})
	if err != nil {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/sync/peer/trust", bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Box-Target", targetDeviceID)
	a.setPeerAuthHeaders(req, peerToken)
	client := &http.Client{
		Timeout:       4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
}

func (a *App) handlePeerReadingMerge(w http.ResponseWriter, r *http.Request) {
	if !a.isLanSyncEnabled() || a.isDeviceSleeping() {
		writeJSONError(w, 403, "局域网同步已暂停")
		return
	}

	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if target := r.Header.Get("X-Box-Target"); target != "" && target != a.getDeviceID() {
		writeJSONError(w, 409, errLANIdentity.Error())
		return
	}
	a.touchActivity()
	var req struct {
		Sender *DiscoveredPeer `json:"sender"`
		Ledger ReadingLedger   `json:"ledger"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的阅读账本请求")
		return
	}
	if req.Sender != nil && strings.TrimSpace(req.Sender.DeviceID) != "" && req.Sender.DeviceID != a.getDeviceID() {
		senderIP := clientIPFromRequest(r)
		if net.ParseIP(senderIP) == nil {
			senderIP = strings.TrimSpace(req.Sender.IP)
		}
		port := req.Sender.Port
		if port <= 0 {
			port = 9527
		}
		_ = a.upsertKnownPeer(KnownPeer{
			DeviceID:     req.Sender.DeviceID,
			DeviceAlias:  req.Sender.DeviceAlias,
			DeviceName:   req.Sender.DeviceName,
			Model:        req.Sender.Model,
			ModelCode:    req.Sender.ModelCode,
			ModelFamily:  req.Sender.ModelFamily,
			SerialTail:   req.Sender.SerialTail,
			IP:           senderIP,
			Port:         port,
			RequirePin:   req.Sender.RequirePin,
			LastSeenUnix: time.Now().Unix(),
		})
	}

	if hasLegadoNativeReadingStatsSync(a.root) || isLegadoAtLeast(a.root, 0, 6, 0) || (req.Sender != nil && isVersionAtLeast(req.Sender.LegadoVersion, 0, 6, 0)) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                true,
			"changed":           false,
			"flushed":           false,
			"pendingFlush":      false,
			"nativeReadingSync": true,
			"ledger": ReadingLedger{
				Version: 1,
				Devices: map[string]*DeviceReadingContrib{},
			},
		})
		return
	}

	merged, changed, flushed, err := a.MergeReadingLedger(req.Ledger)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	exportable := merged
	exportable.LastObserved = nil
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"changed":      changed,
		"flushed":      flushed,
		"pendingFlush": merged.PendingFlush,
		"ledger":       exportable,
	})
}

func (a *App) buildSyncConfigPayload() map[string]any {
	cfg := a.getBoxConfig()
	tel := platformTelemetry()
	_, summaries, pendingFlush := a.getMergedReadingStats(time.Now())
	webdavSt := ReadLegadoWebDavStatus(a.root, a.port)
	return map[string]any{
		"ok":                  true,
		"deviceId":            cfg.DeviceID,
		"deviceAlias":         strings.TrimSpace(cfg.DeviceAlias),
		"deviceName":          a.displayDeviceName(),
		"model":               tel.Model,
		"modelCode":           tel.ModelCode,
		"serialTail":          a.getSerialTail(),
		"requirePin":          a.isPinRequired(),
		"lanSyncEnabled":      cfg.LanSyncEnabled && webdavSt.MatchesBox,
		"legadoWebdav":        webdavSt,
		"pendingReadingFlush": pendingFlush,
		"readingDevices":      summaries,
	}
}

func (a *App) handleSyncConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, a.buildSyncConfigPayload())
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			DeviceAlias *string `json:"deviceAlias"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		if _, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
			if req.DeviceAlias != nil {
				alias := cleanShelfText(*req.DeviceAlias)
				if len([]rune(alias)) > 40 {
					return fmt.Errorf("设备备注名过长（最多 40 字）")
				}
				cfg.DeviceAlias = alias
			}
			return nil
		}); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, a.buildSyncConfigPayload())
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleApplyLegadoWebDav(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	enabled := true
	if r.Body != nil {
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err == nil && req.Enabled != nil {
			enabled = *req.Enabled
		}
	}

	restoredExternal := false
	if enabled {
		ext := ReadRawExternalWebDav(a.root, a.port)
		if err := ApplyLegadoWebDavConfig(a.root, a.port); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if _, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
			cfg.LanSyncEnabled = true
			if ext != nil {
				cfg.SavedExternalWebDav = ext
			}
			return nil
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else {
		var saved *SavedWebDavSnapshot
		if curSaved := a.getBoxConfig().SavedExternalWebDav; curSaved != nil {
			cp := *curSaved
			saved = &cp
		}
		if err := DisableLegadoWebDavConfig(a.root, saved); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if _, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
			cfg.LanSyncEnabled = false
			cfg.SavedExternalWebDav = nil
			return nil
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.stopLANTransfers()
		if saved != nil && strings.TrimSpace(saved.URL) != "" {
			restoredExternal = true
		}
	}

	a.invalidateStatusCache()
	a.notifySyncLifecycle()
	st := ReadLegadoWebDavStatus(a.root, a.port)

	var msg string
	if enabled {
		msg = "已开启局域网同步（在开源阅读关书退回书架即可自动同步）"
		if isLegadoRunningFn() {
			msg = "已开启局域网同步（开源阅读重启或下次同步时生效）"
		}
	} else if restoredExternal {
		msg = "已关闭局域网同步，并恢复原外部 WebDAV 配置"
	} else {
		msg = "已关闭局域网同步"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"enabled":          enabled,
		"lanSyncEnabled":   enabled && st.MatchesBox,
		"restoredExternal": restoredExternal,
		"legadoRunning":    isLegadoRunningFn(),
		"legadoWebdav":     st,
		"message":          msg,
	})
}

// Keep automatic refresh and sync on the original short probe budgets.
func (a *App) discoverQuickPeers(ctx context.Context, selfID string, toProbe []KnownPeer) map[string]DiscoveredPeer {
	onlineMap := make(map[string]DiscoveredPeer)
	var mu sync.Mutex
	addPeers := func(peers []DiscoveredPeer) {
		if len(peers) == 0 {
			return
		}
		mu.Lock()
		for _, p := range peers {
			if p.DeviceID == "" || p.DeviceID == selfID {
				continue
			}
			onlineMap[p.DeviceID] = p
		}
		mu.Unlock()
	}

	var wg sync.WaitGroup

	// 1. UDP broadcast / listener discovery
	wg.Add(1)
	go func() {
		defer wg.Done()
		if discovered, err := discoverAppUDPPeersFn(a, a.getDiscoverPort(), 1000*time.Millisecond); err == nil {
			addPeers(discovered)
		}
	}()

	// 2. Unicast TCP ARP + /24 subnet discovery (handles routers blocking UDP broadcast)
	wg.Add(1)
	go func() {
		defer wg.Done()
		budget := 2500 * time.Millisecond
		if movesFor(ctx) != nil {
			budget = 4 * time.Second
		}
		scanCtx, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		if scanned, err := discoverSubnetPeersFn(scanCtx, a.port, selfID); err == nil {
			addPeers(scanned)
		}
	}()

	// 3. Direct HTTP probe for previously paired/seen peers
	for _, kp := range toProbe {
		wg.Add(1)
		go func(target KnownPeer) {
			defer wg.Done()
			pCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
			defer cancel()
			if probed, err := probePeerInfo(pCtx, target.IP, target.Port); err == nil && probed.DeviceID == target.DeviceID {
				mu.Lock()
				onlineMap[probed.DeviceID] = probed
				mu.Unlock()
			}
		}(kp)
	}

	wg.Wait()
	return onlineMap
}

func (a *App) scanPeerViews(ctx context.Context, manual *manualScanReport, targets map[string]bool) []PeerView {
	selfID := a.getDeviceID()
	known := a.listKnownPeers()
	knownMap := make(map[string]KnownPeer, len(known))
	var toProbe []KnownPeer
	for _, kp := range known {
		if kp.DeviceID == "" || kp.DeviceID == selfID {
			continue
		}
		knownMap[kp.DeviceID] = kp
		if kp.IP != "" && kp.Port > 0 {
			toProbe = append(toProbe, kp)
		}
	}

	var onlineMap map[string]DiscoveredPeer
	if manual != nil {
		onlineMap = a.discoverManualPeers(ctx, selfID, toProbe, manual)
	} else {
		onlineMap = a.discoverQuickPeers(ctx, selfID, toProbe)
	}
	if targets != nil {
		a.lan.recent.retry(ctx, onlineMap, knownMap, targets)
	}
	a.lan.recent.remember(onlineMap)
	now := time.Now().Unix()

	for id, on := range onlineMap {
		if kp, exists := knownMap[id]; exists {
			kp.DeviceAlias = on.DeviceAlias
			kp.DeviceName = on.DeviceName
			kp.Model = on.Model
			kp.ModelCode = on.ModelCode
			kp.ModelFamily = on.ModelFamily
			kp.SerialTail = on.SerialTail
			kp.MdnsHost = on.MdnsHost
			kp.IP = on.IP
			kp.Port = on.Port
			kp.RequirePin = on.RequirePin
			kp.LastSeenUnix = now
			knownMap[id] = kp
			kp.PeerToken = "" // a scan must not restore a stale token
			_ = a.upsertKnownPeer(kp)
		}
	}

	allIDs := make(map[string]bool)
	for id := range onlineMap {
		allIDs[id] = true
	}
	for id := range knownMap {
		allIDs[id] = true
	}

	views := make([]PeerView, 0, len(allIDs))
	for id := range allIDs {
		on, isOnline := onlineMap[id]
		kp, isKnown := knownMap[id]

		pv := PeerView{
			DeviceID:       id,
			Online:         isOnline,
			Manual:         kp.Manual,
			LastSeenUnix:   kp.LastSeenUnix,
			LastSyncUnix:   kp.LastSyncUnix,
			LastSyncStatus: kp.LastSyncStatus,
		}
		if isOnline {
			pv.DeviceAlias = on.DeviceAlias
			pv.DeviceName = on.DeviceName
			pv.Model = on.Model
			pv.ModelCode = on.ModelCode
			pv.ModelFamily = on.ModelFamily
			pv.Firmware = on.Firmware
			pv.SerialTail = on.SerialTail
			pv.MdnsHost = on.MdnsHost
			pv.IP = on.IP
			pv.Port = on.Port
			pv.Version = on.Version
			pv.LegadoVersion = on.LegadoVersion
			pv.LegadoRunning = on.LegadoRunning
			pv.RequirePin = on.RequirePin
			pv.LANProtocol = on.LANProtocol
			pv.WebDavRev = on.WebDavRev
			pv.ReadingRev = on.ReadingRev
			pv.ShelfCount = on.ShelfCount
			pv.TodaySec = on.TodaySec
			pv.TotalSec = on.TotalSec
			pv.RecentBookName = on.RecentBookName
			pv.LastSeenUnix = now
		} else if isKnown {
			pv.DeviceAlias = kp.DeviceAlias
			pv.DeviceName = kp.DeviceName
			pv.Model = kp.Model
			pv.ModelCode = kp.ModelCode
			pv.ModelFamily = kp.ModelFamily
			pv.SerialTail = kp.SerialTail
			pv.MdnsHost = kp.MdnsHost
			pv.IP = kp.IP
			pv.Port = kp.Port
			pv.RequirePin = kp.RequirePin
		}
		if pv.DeviceName == "" {
			if pv.DeviceAlias != "" {
				pv.DeviceName = pv.DeviceAlias
			} else if pv.ModelCode != "" && pv.SerialTail != "" {
				pv.DeviceName = pv.ModelCode + " · " + pv.SerialTail
			} else {
				pv.DeviceName = pv.IP
			}
		}
		pv.NeedsPin = isOnline && pv.RequirePin && strings.TrimSpace(kp.PeerToken) == ""
		views = append(views, pv)
	}

	sort.Slice(views, func(i, j int) bool {
		if views[i].Online != views[j].Online {
			return views[i].Online
		}
		if views[i].NeedsPin != views[j].NeedsPin {
			return !views[i].NeedsPin
		}
		if views[i].DeviceName != views[j].DeviceName {
			return views[i].DeviceName < views[j].DeviceName
		}
		return views[i].IP < views[j].IP
	})
	return views
}

func (a *App) handleSyncPeers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		var manual *manualScanReport
		if r.URL.Query().Get("manual") == "1" {
			manual = &manualScanReport{}
		}
		peers := a.scanPeerViews(r.Context(), manual, nil)
		result := map[string]any{"ok": true, "self": a.buildSelfPeerInfo(), "peers": peers}
		if manual != nil {
			result["scan"] = manual
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	case http.MethodDelete:
		a.touchActivity()
		devID := strings.TrimSpace(r.URL.Query().Get("deviceId"))
		if devID == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少 deviceId 参数")
			return
		}
		if err := a.removeKnownPeer(devID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		a.lan.recent.mu.Lock()
		delete(a.lan.recent.hints, devID)
		a.lan.recent.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 DELETE")
	}
}

func (a *App) handleSyncPairPeer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		IP   string `json:"ip"`
		Port int    `json:"port"`
		Pin  string `json:"pin"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	ip := strings.TrimSpace(req.IP)
	port := req.Port
	if port <= 0 {
		port = 9527
	}
	if ip == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少目标设备 IP")
		return
	}

	selfInfo := a.buildSelfPeerInfo()
	payload, _ := json.Marshal(map[string]any{
		"pin":    strings.TrimSpace(req.Pin),
		"sender": selfInfo,
	})
	pairURL := fmt.Sprintf("http://%s/api/sync/peer/pair", net.JoinHostPort(ip, strconv.Itoa(port)))
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, pairURL, bytes.NewReader(payload))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("无法连接目标 Kindle (%s:%d): %v", ip, port, err))
		return
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var pairRes struct {
		OK        bool            `json:"ok"`
		Error     string          `json:"error"`
		PeerToken string          `json:"peerToken"`
		Peer      *DiscoveredPeer `json:"peer"`
	}
	_ = json.Unmarshal(respBytes, &pairRes)
	if resp.StatusCode != http.StatusOK || !pairRes.OK {
		msg := pairRes.Error
		if msg == "" {
			msg = fmt.Sprintf("验证失败 (HTTP %d)", resp.StatusCode)
		}
		writeJSONError(w, resp.StatusCode, msg)
		return
	}

	if pairRes.Peer != nil && pairRes.Peer.DeviceID != "" && pairRes.Peer.DeviceID != a.getDeviceID() {
		peerInfo := *pairRes.Peer
		_ = a.upsertKnownPeer(KnownPeer{
			DeviceID:     peerInfo.DeviceID,
			DeviceAlias:  peerInfo.DeviceAlias,
			DeviceName:   peerInfo.DeviceName,
			Model:        peerInfo.Model,
			ModelCode:    peerInfo.ModelCode,
			ModelFamily:  peerInfo.ModelFamily,
			SerialTail:   peerInfo.SerialTail,
			MdnsHost:     peerInfo.MdnsHost,
			IP:           ip,
			Port:         port,
			RequirePin:   peerInfo.RequirePin,
			PeerToken:    pairRes.PeerToken,
			LastSeenUnix: time.Now().Unix(),
		})
		peerBase := fmt.Sprintf("http://%s", net.JoinHostPort(ip, strconv.Itoa(port)))
		a.provisionReversePeerToken(r.Context(), peerBase, pairRes.PeerToken, peerInfo.DeviceID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"peer": pairRes.Peer,
	})
}

func (a *App) setPeerAuthHeaders(req *http.Request, peerToken string) {
	if peerToken != "" {
		req.Header.Set(syncPeerTokenHeader, peerToken)
	}
}

func (a *App) syncSinglePeer(ctx context.Context, target PeerView, direction string) SyncPeerOutcome {
	out := SyncPeerOutcome{
		DeviceID:   target.DeviceID,
		DeviceName: target.DeviceName,
		IP:         target.IP,
		Port:       target.Port,
	}
	if !a.isLanSyncEnabled() || target.LANProtocol != lanProtocol {
		out.Error = "请在两台设备上升级并开启局域网同步"
		return out
	}
	baseURL := fmt.Sprintf("http://%s", net.JoinHostPort(target.IP, strconv.Itoa(target.Port)))
	peerToken := a.getPeerToken(target.DeviceID)

	davRes, err := a.syncLAN(ctx, baseURL, peerToken, target.DeviceID, direction, nil)
	if moved, ok := movedPeer(ctx, target.DeviceID); ok {
		target.IP, target.Port = moved.IP, moved.Port
		out.IP, out.Port = moved.IP, moved.Port
	}
	if err != nil {
		if errors.Is(err, errLANUnauthorized) {
			a.clearRejectedLANToken(ctx, target)
			out.NeedsPin = true
		}
		out.Error = fmt.Sprintf("同步失败，%v", err)
		return out
	}
	out.PulledFiles = davRes.PulledFiles
	out.PushedFiles = davRes.PushedFiles
	out.SkippedFiles = davRes.SkippedFiles
	out.applyPeer = davRes.applyPeer
	out.ReadingHint = davRes.readingHint
	out.addCatalog(davRes)

	out.OK = true
	summary := fmt.Sprintf("同步库 拉取 %d / 推送 %d", out.PulledFiles, out.PushedFiles)
	out.setSyncSummary(summary, davRes.keptOrder)

	_ = a.upsertKnownPeer(KnownPeer{
		DeviceID:       target.DeviceID,
		DeviceAlias:    target.DeviceAlias,
		DeviceName:     target.DeviceName,
		Model:          target.Model,
		ModelCode:      target.ModelCode,
		ModelFamily:    target.ModelFamily,
		SerialTail:     target.SerialTail,
		IP:             target.IP,
		Port:           target.Port,
		RequirePin:     target.RequirePin,
		LastSeenUnix:   time.Now().Unix(),
		LastSyncUnix:   time.Now().Unix(),
		LastSyncStatus: out.Summary,
	})
	return out
}

func (a *App) handleSyncRun(w http.ResponseWriter, r *http.Request) {
	if !a.isLanSyncEnabled() || a.isDeviceSleeping() {
		writeJSONError(w, 403, "局域网同步已暂停")
		return
	}

	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		DeviceIDs []string `json:"deviceIds"`
		Listed    []string `json:"listed,omitempty"`
		Direction string   `json:"direction"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req); err != nil {
			writeJSONError(w, 400, "无效同步请求")
			return
		}
	}

	if req.Direction != "" && req.Direction != "auto" && req.Direction != "pull" && req.Direction != "push" {
		writeJSONError(w, 400, "无效的同步方向")
		return
	}
	if !a.lan.run.TryLock() {
		writeJSONError(w, 409, "正在同步，请稍后再试")
		return
	}
	defer a.lan.run.Unlock()
	ctx, done := a.lanContext(r.Context())
	defer done()
	wantSet := make(map[string]bool, len(req.DeviceIDs))
	for _, id := range req.DeviceIDs {
		if id = strings.TrimSpace(id); id != "" {
			wantSet[id] = true
		}
	}

	if len(req.DeviceIDs) > 0 && len(wantSet) == 0 {
		writeJSONError(w, 400, "无效的目标设备")
		return
	}
	if ctx.Err() != nil {
		writeJSONError(w, 409, "同步已中止")
		return
	}
	ctx = withLANMoves(ctx, false)
	ctx, finish := a.trackLAN(ctx, "手动同步", "查找设备")
	defer finish()
	before := a.listKnownPeers()
	peers := a.scanPeerViews(ctx, nil, wantSet)
	var targets []PeerView
	onlineNeedsPin := 0
	incompatible := 0
	for _, p := range peers {
		if !p.Online {
			continue
		}
		if len(wantSet) > 0 {
			if wantSet[p.DeviceID] {
				targets = append(targets, p)
			}
		} else {
			// A newly arrived device on a recycled IP is not part of the
			// previous selection. It can still be selected by its own ID.
			if reusedAddress(before, p.DeviceID, p.IP, p.Port) && !slices.Contains(req.Listed, p.DeviceID) {
				continue
			}
			if p.LANProtocol != lanProtocol {
				incompatible++
				continue
			}
			if p.NeedsPin {
				onlineNeedsPin++
				continue
			}
			targets = append(targets, p)
		}
	}

	if len(targets) == 0 {
		if onlineNeedsPin > 0 {
			writeJSONError(w, http.StatusUnauthorized, "发现的 Kindle 开启了验证码，请先点击设备旁的「输入 PIN 同步」")
			return
		}
		if incompatible > 0 {
			writeJSONError(w, 409, "请在对端升级 LegadoBox 并开启局域网同步")
			return
		}
		writeJSONError(w, http.StatusNotFound, "未发现其他在线 Kindle，请确认对方已开启 LegadoBox 且在同一 Wi-Fi 下")
		return
	}

	// A device visible on the initiating page may have disappeared by the
	// time probes finish. Report it without restricting newly found targets.
	if len(req.DeviceIDs) == 0 {
		for _, id := range req.Listed {
			if id != "" {
				wantSet[id] = true
			}
		}
		for _, peer := range peers {
			if peer.Online {
				delete(wantSet, peer.DeviceID)
			}
		}
	}
	var progress *lanProgress
	if r.Header.Get("Accept") == lanStreamType {
		w.Header().Set("Content-Type", lanStreamType)
		w.Header().Set("Cache-Control", "no-store")
		progress = &lanProgress{out: w}
		defer progress.stop()
		ctx = context.WithValue(ctx, lanProgressKey{}, progress)
	}
	var localReading lanReadingResult
	canSend := slices.ContainsFunc(targets, func(t PeerView) bool { return t.LANProtocol == lanProtocol && !t.NeedsPin })
	if canSend && req.Direction != "pull" && ctx.Err() == nil && a.canApplyLANReading() && a.unpublishedReading(ctx) {
		progress.start("整理本机阅读记录", 0, len(targets))
		localReading = a.applyLANReading(ctx)
	}
	outcomes := make([]SyncPeerOutcome, 0, len(targets))
	for i, target := range targets {
		if ctx.Err() != nil {
			break
		}
		progress.start("读取清单", i, len(targets))
		delete(wantSet, target.DeviceID)
		outcomes = append(outcomes, a.syncSinglePeer(ctx, target, req.Direction))
	}
	for id := range wantSet {
		outcomes = append(outcomes, SyncPeerOutcome{DeviceID: id, Error: "目标设备离线"})
	}
	if ctx.Err() == nil && len(targets) > 1 && (req.Direction == "" || req.Direction == "auto") {
		revisit := 0
		for i, o := range outcomes {
			if o.OK && o.PulledFiles > 0 {
				revisit = i
			}
		}
		// Propagate changes learned from later peers back to earlier peers, then
		// verify a stable set. A concurrent edit must not be reported as success.
		for i, target := range targets {
			if ctx.Err() != nil {
				break
			}
			if !outcomes[i].OK || i >= revisit {
				continue
			}
			base := "http://" + net.JoinHostPort(target.IP, strconv.Itoa(target.Port))
			progress.start("回传更新", i, len(targets))
			more, e := a.syncLAN(ctx, base, a.getPeerToken(target.DeviceID), target.DeviceID, req.Direction, nil)
			if e != nil {
				outcomes[i].OK = false
				outcomes[i].Error = e.Error()
				continue
			}
			outcomes[i].PulledFiles += more.PulledFiles
			outcomes[i].PushedFiles += more.PushedFiles
			outcomes[i].addCatalog(more)
			outcomes[i].applyPeer = more.applyPeer
			if more.readingHint != "" {
				outcomes[i].ReadingHint = more.readingHint
			}
			outcomes[i].setSyncSummary(fmt.Sprintf("拉取 %d / 推送 %d", outcomes[i].PulledFiles, outcomes[i].PushedFiles), more.keptOrder)
		}
		for i, target := range targets {
			if !outcomes[i].OK {
				continue
			}
			base := "http://" + net.JoinHostPort(target.IP, strconv.Itoa(target.Port))
			if ctx.Err() != nil {
				break
			}
			progress.start("核对结果", i, len(targets))
			markLAN(ctx, "核对结果")
			if e := a.verifyLAN(ctx, base, a.getPeerToken(target.DeviceID), target.DeviceID, outcomes[i].keptOrder); e != nil {
				outcomes[i].OK = false
				outcomes[i].Error = e.Error()
			}
		}
	}
	// Only an explicit run may ask the native reader to consume the
	// verified store. Never do this inside an automatic mirror or a GET.
	applyLocal := false
	for i, target := range targets {
		if ctx.Err() != nil {
			break
		}
		out := &outcomes[i]
		if !out.OK {
			continue
		}
		if req.Direction != "push" {
			applyLocal = true
		}
		if !out.applyPeer || req.Direction == "pull" {
			continue
		}
		progress.start("应用阅读数据", i, len(targets))
		if moved, ok := movedPeer(ctx, target.DeviceID); ok {
			target.IP, target.Port = moved.IP, moved.Port
		}
		peer := lanPeer{
			a: a, ctx: ctx, base: "http://" + net.JoinHostPort(target.IP, strconv.Itoa(target.Port)),
			id: target.DeviceID, token: a.getPeerToken(target.DeviceID),
		}
		if hint := peer.applyReadingData(); hint != "" || out.ReadingHint == "" {
			out.ReadingHint = hint
		}
	}
	totalPulled := 0
	for _, o := range outcomes {
		if o.OK {
			totalPulled += o.PulledFiles
		}
	}
	if applyLocal && ctx.Err() == nil && a.canApplyLANReading() && !(localReading.Applied && localReading.Hint == "" && totalPulled == 0) {
		progress.phase("更新本机阅读数据")
		previous := localReading
		localReading = a.applyLANReading(ctx)
		if previous.Hint != "" && !previous.Applied && localReading.Hint == "" {
			localReading.Hint = "本机原有记录未确认传出，请再次同步"
		}
	}
	okCount := 0
	for i, o := range outcomes {
		if p, ok := movedPeer(ctx, o.DeviceID); ok {
			outcomes[i].IP, outcomes[i].Port = p.IP, p.Port
		}
		if o.OK {
			okCount++
		}
	}
	for i := 0; i < incompatible; i++ {
		outcomes = append(outcomes, SyncPeerOutcome{Error: "请在对端升级 LegadoBox 并开启局域网同步"})
	}
	for i := 0; i < onlineNeedsPin; i++ {
		outcomes = append(outcomes, SyncPeerOutcome{NeedsPin: true, Error: "另有设备需要配对"})
	}
	if okCount > 0 && okCount < len(outcomes) {
		for i := range outcomes {
			if !outcomes[i].OK {
				outcomes[i].Error = fmt.Sprintf("仅同步 %d/%d 台，%s", okCount, len(outcomes), outcomes[i].Error)
				break
			}
		}
	}
	a.invalidateStatusCache()
	a.notifyReceiptWatch()
	a.notifySyncLifecycle()

	status := http.StatusOK
	if okCount == 0 && len(outcomes) == 1 && outcomes[0].NeedsPin {
		status = http.StatusUnauthorized
	}
	result := map[string]any{
		"ok":                  ctx.Err() == nil && okCount > 0 && okCount == len(outcomes),
		"syncedPeers":         okCount,
		"totalTargets":        len(outcomes),
		"outcomes":            outcomes,
		"pendingReadingFlush": a.isPendingReadingFlush(),
		"localReading":        localReading,
	}
	if ctx.Err() != nil {
		result["error"] = "同步已中止"
	}
	if progress != nil {
		progress.stop()
		result["status"] = status
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	writeJSON(w, status, result)
}

func (a *App) watchSyncLifecycle() {
	_, _ = a.RepairReadingTimeV2IfNeeded()
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	prevRunning := isLegadoRunningFn()
	davState := filepath.Join(filepath.Dir(shelfStatePath(a.root)), "kindle-webdav.json")
	before := fileStatSig(davState)

	computeInterval := func(running bool) time.Duration {
		if a.isDeviceSleeping() && !a.isPendingReadingFlush() {
			return 60 * time.Second
		}
		if running || a.isPendingReadingFlush() || hasInboxBookFiles(inboxDir) {
			return 5 * time.Second
		}
		return 30 * time.Second
	}

	curInterval := computeInterval(prevRunning)
	ticker := time.NewTicker(curInterval)
	defer ticker.Stop()

	runStep := func() {
		if a.isDeviceSleeping() && !a.isPendingReadingFlush() && !prevRunning {
			nextInterval := computeInterval(false)
			if nextInterval != curInterval {
				ticker.Reset(nextInterval)
				curInterval = nextInterval
			}
			return
		}
		curRunning := isLegadoRunningFn()
		if prevRunning && !curRunning {
			_ = a.IngestLocalReadingTime()
			flushed, _ := a.FlushPendingReadingTime()
			repaired, _ := a.RepairReadingTimeV2IfNeeded()
			a.invalidateStatusCache()
			_ = flushed
			_ = repaired
			a.notifyReceiptLegadoExit()
			synced := before != fileStatSig(davState)
			go func() {
				a.autoImportInboxOnLegadoExit()
				a.shelfEditsAfterExit(synced)
				a.notifyReceiptWatch()
			}()
		} else if !prevRunning && curRunning {
			before = fileStatSig(davState)
			a.notifyReceiptLegadoStart()
		} else if !curRunning && a.isPendingReadingFlush() {
			if flushed, _ := a.FlushPendingReadingTime(); flushed {
				a.notifyReceiptWatch()
			}
		}
		prevRunning = curRunning
		nextInterval := computeInterval(curRunning)
		if nextInterval != curInterval {
			ticker.Reset(nextInterval)
			curInterval = nextInterval
		}
	}

	for {
		select {
		case <-a.shutdownCh:
			return
		case <-a.syncWakeCh:
			runStep()
		case <-ticker.C:
			runStep()
		}
	}
}

func (a *App) handlePeerHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	ticket := a.issueHandoffTicket(defaultHandoffTicketTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"ticket":    ticket,
		"expiresIn": int(defaultHandoffTicketTTL.Seconds()),
		"mdnsHost":  a.mdnsHostName(),
		"port":      a.port,
	})
}

func (a *App) handleSyncPeerHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		DeviceID string `json:"deviceId"`
		IP       string `json:"ip"`
		Port     int    `json:"port"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}

	devID := strings.TrimSpace(req.DeviceID)
	ip := strings.TrimSpace(req.IP)
	port := req.Port
	mdnsHost := ""
	requirePin := true
	hasRequirePinInfo := false
	peerToken := ""

	for _, kp := range a.listKnownPeers() {
		if (devID != "" && kp.DeviceID == devID) || (devID == "" && ip != "" && kp.IP == ip) {
			if devID == "" {
				devID = kp.DeviceID
			}
			if ip == "" {
				ip = kp.IP
			}
			if port <= 0 {
				port = kp.Port
			}
			mdnsHost = strings.TrimSpace(kp.MdnsHost)
			requirePin = kp.RequirePin
			hasRequirePinInfo = true
			peerToken = strings.TrimSpace(kp.PeerToken)
			break
		}
	}
	if port <= 0 {
		port = 9527
	}
	if ip == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少目标设备地址")
		return
	}

	ipBase := fmt.Sprintf("http://%s", net.JoinHostPort(ip, strconv.Itoa(port)))
	mdnsBase := ""
	if mdnsHost != "" {
		mdnsBase = fmt.Sprintf("http://%s", net.JoinHostPort(mdnsHost, strconv.Itoa(port)))
	}

	if hasRequirePinInfo && !requirePin {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"ipUrl":   ipBase,
			"mdnsUrl": mdnsBase,
		})
		return
	}

	handoffURL := ipBase + "/api/sync/peer/handoff"
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, handoffURL, nil)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.setPeerAuthHeaders(httpReq, peerToken)
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("无法连接目标 Kindle (%s:%d): %v", ip, port, err))
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode == http.StatusUnauthorized {
		if devID != "" {
			a.clearPeerToken(devID)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":       false,
			"needsPin": true,
			"error":    "需要输入目标 Kindle 屏幕上的 4 位验证码",
		})
		return
	}
	if resp.StatusCode == http.StatusNotFound {
		// Older LegadoBox peer without handoff endpoint: still return direct URLs.
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"ipUrl":   ipBase,
			"mdnsUrl": mdnsBase,
			"legacy":  true,
		})
		return
	}

	var hr struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		Ticket   string `json:"ticket"`
		MdnsHost string `json:"mdnsHost"`
		Port     int    `json:"port"`
	}
	if err := json.Unmarshal(body, &hr); err != nil || resp.StatusCode != http.StatusOK || !hr.OK {
		msg := hr.Error
		if msg == "" {
			msg = fmt.Sprintf("获取跨设备跳转票据失败 (HTTP %d)", resp.StatusCode)
		}
		writeJSONError(w, http.StatusBadGateway, msg)
		return
	}

	if strings.TrimSpace(hr.MdnsHost) != "" {
		p := port
		if hr.Port > 0 {
			p = hr.Port
		}
		mdnsBase = fmt.Sprintf("http://%s", net.JoinHostPort(strings.TrimSpace(hr.MdnsHost), strconv.Itoa(p)))
	}

	ipTarget := ipBase
	mdnsTarget := mdnsBase
	if hr.Ticket != "" {
		q := "/?ticket=" + url.QueryEscape(hr.Ticket)
		ipTarget += q
		if mdnsTarget != "" {
			mdnsTarget += q
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"ipUrl":   ipTarget,
		"mdnsUrl": mdnsTarget,
	})
}

// The overview and notes read the native peer aggregate and per-book
// files. The native worker owns that conversion and device deduplication.
type lanReadingResult struct {
	Applied  bool   `json:"applied"`
	Disabled bool   `json:"disabled,omitempty"`
	Hint     string `json:"hint,omitempty"`
}

func (a *App) canApplyLANReading() bool {
	return a.lanProtocol() != 0 && isLegadoAtLeast(a.root, 0, 7, 0) && ReadLegadoWebDavStatus(a.root, a.port).MatchesBox
}

func (a *App) localWebDavAccountDigest() string {
	b, err := os.ReadFile(legadoWebDavConfigPath(a.root))
	if err != nil {
		return ""
	}
	var cfg struct {
		URL      string `json:"url"`
		Username string `json:"username"`
	}
	if json.Unmarshal(b, &cfg) != nil || strings.TrimSpace(cfg.URL) == "" {
		return ""
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode([2]string{strings.TrimRight(cfg.URL, "/"), cfg.Username}) != nil {
		return ""
	}
	sum := sha256.Sum256(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
	return hex.EncodeToString(sum[:])
}

func (a *App) unpublishedNativeEdits(cfg WebDavSyncContentConfig) bool {
	stateDir := filepath.Join(a.root, "kindle-legado", "data", "source-state")
	boxAccount := a.localWebDavAccountDigest()
	type ledgerDoc struct {
		Account string          `json:"account"`
		Entries json.RawMessage `json:"entries"`
	}
	loadLedger := func(name string) (json.RawMessage, bool) {
		raw, err := readEditFile(filepath.Join(stateDir, name), lanMergeLimit)
		if err != nil {
			return nil, false
		}
		var doc ledgerDoc
		if json.Unmarshal(raw, &doc) != nil || len(doc.Entries) == 0 {
			return nil, false
		}
		if doc.Account != "" && boxAccount != "" && doc.Account != boxAccount {
			return nil, false
		}
		return doc.Entries, true
	}
	checkBool := func(localName, storePath string, keyLen int) bool {
		rawLocal, ok := loadLedger(localName)
		if !ok {
			return false
		}
		local, err := decodeLANBoolEdits(rawLocal, keyLen)
		if err != nil || len(local) == 0 {
			return false
		}
		rawRemote, err := readEditFile(a.lanPath(storePath), lanMergeLimit)
		if err != nil {
			return os.IsNotExist(err)
		}
		remote, err := decodeLANBoolEdits(rawRemote, keyLen)
		if err != nil {
			return false
		}
		for k, l := range local {
			if r, exists := remote[k]; !exists || boolEditAfter(l, r) {
				return true
			}
		}
		return false
	}
	checkCover := func() bool {
		rawLocal, ok := loadLedger("kindle-cover_edits_v1.json")
		if !ok {
			return false
		}
		local, err := decodeLANCoverEdits(rawLocal)
		if err != nil || len(local) == 0 {
			return false
		}
		rawRemote, err := readEditFile(a.lanPath(lanCoverEditsPath), lanMergeLimit)
		if err != nil {
			return os.IsNotExist(err)
		}
		remote, err := decodeLANCoverEdits(rawRemote)
		if err != nil {
			return false
		}
		for k, l := range local {
			if r, exists := remote[k]; !exists || coverEditAfter(l, r) {
				return true
			}
		}
		return false
	}
	if cfg.Library && (checkBool("kindle-shelf_edits_v1.json", lanShelfEditsPath, 32) || checkCover()) {
		return true
	}
	if cfg.ShelfData && checkBool("kindle-source_edits_v1.json", lanSourceEditsPath, 64) {
		return true
	}
	return false
}

// On first use the native files can predate the local WebDAV store.
// Only the explicit sender checks for unpublished history and edits.
func (a *App) unpublishedReading(ctx context.Context) bool {
	cfg := ReadLegadoWebDavSyncContent(a.root)
	if a.unpublishedNativeEdits(cfg) {
		return true
	}
	dir := filepath.Join(a.root, "kindle-legado", "data")
	if cfg.Library && !fileExists(a.lanPath(phoneStatsPath)) && fileExists(filepath.Join(dir, "source-state", "reading-time-v2")) {
		return true
	}
	if !cfg.Annotations || fileExists(a.lanPath(lanAnnotationsPath)) {
		return false
	}
	f, e := os.Open(filepath.Join(dir, "progress"))
	if e != nil {
		return false
	}
	defer f.Close()
	for ctx.Err() == nil {
		names, err := f.Readdirnames(64)
		for _, name := range names {
			if strings.HasSuffix(name, ".annotations.json") {
				return true
			}
		}
		if err != nil {
			break
		}
	}
	return false
}

// The worker can omit a result for an empty collection. Check only that
// case, without loading a potentially large reading history into memory.
func (a *App) emptyLANReading(path string) bool {
	data, err := readEditFile(a.lanPath(path), 64<<10)
	if err != nil {
		return os.IsNotExist(err)
	}
	if path == lanAnnotationsPath {
		var doc struct {
			Version int
			Books   map[string]json.RawMessage
		}
		return json.Unmarshal(data, &doc) == nil && doc.Version == 1 && doc.Books != nil && len(doc.Books) == 0
	}
	var devices map[string]json.RawMessage
	return json.Unmarshal(data, &devices) == nil && devices != nil && len(devices) == 0
}

func (a *App) applyLANReading(ctx context.Context) lanReadingResult {
	cfg := ReadLegadoWebDavSyncContent(a.root)
	if !cfg.Library && !cfg.Annotations && !cfg.ShelfData {
		return lanReadingResult{Disabled: true}
	}
	if !a.opMu.TryLock() {
		return lanReadingResult{Hint: "本机忙，请稍后重新同步"}
	}
	defer a.opMu.Unlock()
	if ctx.Err() != nil || !a.canApplyLANReading() {
		return lanReadingResult{Hint: "同步已暂停"}
	}
	if isLegadoRunningFn() {
		return lanReadingResult{Hint: "开源阅读运行中，请关书回到书架同步，或退出后重试"}
	}
	// A full pass includes stats and covers. The worker applies the
	// separate group/source preference from webdav-sync.json itself.
	raw, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op": "sync_webdav", "config": legadoWebDavConfigPath(a.root),
		"progress":   filepath.Join(a.root, "kindle-legado", "data", "progress"),
		"background": false, "checkpoint": false, "shelf_data": true,
	}, 120*time.Second)
	a.invalidateStatusCache()
	type part struct {
		Status  string
		Skipped int
		Failed  any
	}
	var result struct {
		Status                    string
		ReadingStats, Annotations *part
		CoversFailed              bool
	}
	if err != nil || json.Unmarshal(raw, &result) != nil || result.Status != "synced" {
		return lanReadingResult{Hint: "同步库已更新，开源阅读未确认完成，请退出后重试"}
	}
	var hints []string
	check := func(name, path string, enabled bool, item *part) {
		if !enabled || (item == nil && a.emptyLANReading(path)) {
			return
		}
		if item == nil || item.Status != "synced" || item.Skipped > 0 || (item.Failed != nil && item.Failed != false && item.Failed != float64(0)) {
			hints = append(hints, name+"未确认同步完整")
		}
	}
	check("阅读时长", phoneStatsPath, cfg.Library, result.ReadingStats)
	check("笔记", lanAnnotationsPath, cfg.Annotations, result.Annotations)
	if cfg.Library && result.CoversFailed {
		hints = append(hints, "部分封面同步失败")
	}
	return lanReadingResult{Applied: true, Hint: strings.Join(hints, "，")}
}

func (peer lanPeer) applyReadingData() string {
	client := newWebDavStreamClient(125 * time.Second)
	client.Timeout = 130 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer client.CloseIdleConnections()
	peer.client = client
	resp, err := peer.request("POST", lanFileAPI+"?apply=reading", http.NoBody, 0, 0)
	if err == nil {
		defer resp.Body.Close()
		var result lanReadingResult
		if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result) == nil && (result.Applied || result.Disabled || result.Hint != "") {
			return result.Hint
		}
	}
	return "同步库已更新，请在此设备上退出开源阅读后重新同步"
}
