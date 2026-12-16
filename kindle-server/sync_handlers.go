package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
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
		senderIP := strings.TrimSpace(req.Sender.IP)
		if senderIP == "" || senderIP == "127.0.0.1" {
			if ip != "" && ip != "unknown" {
				senderIP = ip
			}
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

func (a *App) handlePeerReadingMerge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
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
		senderIP := strings.TrimSpace(req.Sender.IP)
		if senderIP == "" {
			senderIP = clientIPFromRequest(r)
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

func (a *App) handlePeerWebDavManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	items, err := a.listWebDavManifest()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"webdavRev": a.getWebDavRev(),
		"items":     items,
	})
}

func (a *App) handlePeerWebDavFile(w http.ResponseWriter, r *http.Request) {
	a.touchActivity()
	relPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if relPath == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 path 参数")
		return
	}

	switch r.Method {
	case http.MethodGet:
		f, info, exists, err := a.openWebDavLocalFile(relPath)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !exists {
			writeJSONError(w, http.StatusNotFound, "文件不存在")
			return
		}
		defer f.Close()
		if mtime := info.ModTime().Unix(); mtime > 0 {
			w.Header().Set("X-LegadoBox-MTime", strconv.FormatInt(mtime, 10))
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
	case http.MethodPut:
		var mtime int64
		if ms := strings.TrimSpace(r.URL.Query().Get("mtime")); ms != "" {
			mtime, _ = strconv.ParseInt(ms, 10, 64)
		}
		ifNewer := r.URL.Query().Get("ifNewer") == "1"
		written, err := a.writeWebDavLocalFileFromReader(relPath, r.Body, mtime, ifNewer)
		if err != nil {
			if errors.Is(err, errWebDavPayloadTooLarge) {
				writeJSONError(w, http.StatusRequestEntityTooLarge, "文件过大")
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "skipped": !written})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 PUT")
	}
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
		if saved != nil && strings.TrimSpace(saved.URL) != "" {
			restoredExternal = true
		}
	}

	a.clearProxyHubCache()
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
		scanCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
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
			if probed, err := probePeerInfo(pCtx, target.IP, target.Port); err == nil && probed.DeviceID != "" && probed.DeviceID != selfID {
				mu.Lock()
				onlineMap[probed.DeviceID] = probed
				mu.Unlock()
			}
		}(kp)
	}

	wg.Wait()
	return onlineMap
}

func (a *App) gatherPeerViews(ctx context.Context) []PeerView {
	return a.scanPeerViews(ctx, nil)
}

func (a *App) scanPeerViews(ctx context.Context, manual *manualScanReport) []PeerView {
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
		peers := a.scanPeerViews(r.Context(), manual)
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
		a.clearProxyHubCache()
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
	}
	a.clearProxyHubCache()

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
	baseURL := fmt.Sprintf("http://%s", net.JoinHostPort(target.IP, strconv.Itoa(target.Port)))
	peerToken := a.getPeerToken(target.DeviceID)
	nativeStats := hasLegadoNativeReadingStatsSync(a.root) || isLegadoAtLeast(a.root, 0, 6, 0) || isVersionAtLeast(target.LegadoVersion, 0, 6, 0)

	if !nativeStats {
		localLedger, err := a.getExportableReadingLedger()
		if err != nil {
			out.Error = err.Error()
			return out
		}
		payload, _ := json.Marshal(map[string]any{
			"sender": a.buildSelfPeerInfo(),
			"ledger": localLedger,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/sync/peer/reading-merge", bytes.NewReader(payload))
		if err != nil {
			out.Error = err.Error()
			return out
		}
		req.Header.Set("Content-Type", "application/json")
		a.setPeerAuthHeaders(req, peerToken)
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			out.Error = fmt.Sprintf("连接失败: %v", err)
			return out
		}
		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized {
			a.clearPeerToken(target.DeviceID)
			out.NeedsPin = true
			out.Error = "需要输入目标 Kindle 屏幕上的 4 位验证码"
			return out
		}
		var mr struct {
			OK           bool          `json:"ok"`
			Error        string        `json:"error"`
			Changed      bool          `json:"changed"`
			Flushed      bool          `json:"flushed"`
			PendingFlush bool          `json:"pendingFlush"`
			Ledger       ReadingLedger `json:"ledger"`
		}
		if err := json.Unmarshal(respBytes, &mr); err != nil || resp.StatusCode != http.StatusOK || !mr.OK {
			msg := mr.Error
			if msg == "" {
				msg = fmt.Sprintf("阅读时长同步失败 (HTTP %d)", resp.StatusCode)
			}
			out.Error = msg
			return out
		}
		_, localChanged, localFlushed, err := a.MergeReadingLedger(mr.Ledger)
		if err != nil {
			out.Error = fmt.Sprintf("本地合并时长失败: %v", err)
			return out
		}
		out.ReadingMerged = localChanged || mr.Changed
		out.ReadingFlushed = localFlushed
		out.PendingFlush = a.isPendingReadingFlush()
	}

	davRes, err := a.syncWebDavStoreWithPeer(ctx, baseURL, peerToken, direction)
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 401") {
			a.clearPeerToken(target.DeviceID)
			out.NeedsPin = true
		}
		out.Error = fmt.Sprintf("进度同步失败: %v", err)
		return out
	}
	out.PulledFiles = davRes.PulledFiles
	out.PushedFiles = davRes.PushedFiles
	out.SkippedFiles = davRes.SkippedFiles

	out.OK = true
	summary := fmt.Sprintf("进度 拉取 %d / 推送 %d · 时长已合并", out.PulledFiles, out.PushedFiles)
	if nativeStats {
		summary = fmt.Sprintf("进度与统计(0.6.0原生) 拉取 %d / 推送 %d", out.PulledFiles, out.PushedFiles)
	} else if out.PendingFlush {
		summary = fmt.Sprintf("进度 拉取 %d / 推送 %d · 时长待退出写入", out.PulledFiles, out.PushedFiles)
	}
	out.Summary = summary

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
		PeerToken:      peerToken,
		LastSeenUnix:   time.Now().Unix(),
		LastSyncUnix:   time.Now().Unix(),
		LastSyncStatus: out.Summary,
	})
	return out
}

func (a *App) syncWebDavStoreWithPeer(ctx context.Context, baseURL, peerToken, direction string) (WebDavSyncResult, error) {
	var res WebDavSyncResult
	metaClient := &http.Client{Timeout: 15 * time.Second}
	fileClient := newWebDavStreamClient(45 * time.Second)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/sync/peer/webdav-manifest", nil)
	if err != nil {
		return res, err
	}
	a.setPeerAuthHeaders(req, peerToken)
	resp, err := metaClient.Do(req)
	if err != nil {
		return res, err
	}
	mBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()

	var mRes struct {
		OK    bool                 `json:"ok"`
		Error string               `json:"error"`
		Items []WebDavManifestItem `json:"items"`
	}
	if err := json.Unmarshal(mBytes, &mRes); err != nil || resp.StatusCode != http.StatusOK || !mRes.OK {
		msg := mRes.Error
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return res, fmt.Errorf("%s (HTTP %d)", msg, resp.StatusCode)
	}

	localItems, err := a.listWebDavManifest()
	if err != nil {
		return res, err
	}

	localMap := make(map[string]WebDavManifestItem, len(localItems))
	for _, it := range localItems {
		localMap[it.RelPath] = it
	}
	remoteMap := make(map[string]WebDavManifestItem, len(mRes.Items))
	for _, it := range mRes.Items {
		remoteMap[it.RelPath] = it
	}

	allPathsMap := make(map[string]bool, len(localMap)+len(remoteMap))
	for p := range localMap {
		allPathsMap[p] = true
	}
	for p := range remoteMap {
		allPathsMap[p] = true
	}
	allPaths := make([]string, 0, len(allPathsMap))
	for p := range allPathsMap {
		allPaths = append(allPaths, p)
	}
	sort.Strings(allPaths)

	dir := strings.ToLower(strings.TrimSpace(direction))
	if dir != "pull" && dir != "push" {
		dir = "auto"
	}

	for _, rel := range allPaths {
		lItem, hasL := localMap[rel]
		rItem, hasR := remoteMap[rel]
		if hasL && hasR && lItem.SHA256 == rItem.SHA256 {
			res.SkippedFiles++
			continue
		}

		action := ""
		switch dir {
		case "pull":
			if hasR {
				action = "pull"
			}
		case "push":
			if hasL {
				action = "push"
			}
		default:
			if hasR && !hasL {
				action = "pull"
			} else if hasL && !hasR {
				action = "push"
			} else if rItem.ModTimeUnix > lItem.ModTimeUnix {
				action = "pull"
			} else if lItem.ModTimeUnix > rItem.ModTimeUnix {
				action = "push"
			} else if rItem.SHA256 > lItem.SHA256 {
				action = "pull"
			} else {
				action = "push"
			}
		}

		switch action {
		case "pull":
			fURL := baseURL + "/api/sync/peer/webdav-file?path=" + url.QueryEscape(rel)
			fReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fURL, nil)
			if err != nil {
				return res, err
			}
			a.setPeerAuthHeaders(fReq, peerToken)
			fResp, err := fileClient.Do(fReq)
			if err != nil {
				return res, err
			}
			if fResp.StatusCode != http.StatusOK {
				_, _ = io.Copy(io.Discard, io.LimitReader(fResp.Body, 4096))
				fResp.Body.Close()
				return res, fmt.Errorf("下载 %s 失败 (HTTP %d)", rel, fResp.StatusCode)
			}
			mtime := rItem.ModTimeUnix
			if mh := fResp.Header.Get("X-LegadoBox-MTime"); mh != "" {
				if parsed, err := strconv.ParseInt(mh, 10, 64); err == nil && parsed > 0 {
					mtime = parsed
				}
			}
			_, writeErr := a.writeWebDavLocalFileFromReader(rel, fResp.Body, mtime, false)
			fResp.Body.Close()
			if writeErr != nil {
				return res, writeErr
			}
			res.PulledFiles++
		case "push":
			f, info, exists, err := a.openWebDavLocalFile(rel)
			if err != nil {
				return res, err
			}
			if !exists {
				continue
			}
			mtime := info.ModTime().Unix()
			fURL := baseURL + "/api/sync/peer/webdav-file?path=" + url.QueryEscape(rel)
			if mtime > 0 {
				fURL += "&mtime=" + strconv.FormatInt(mtime, 10)
			}
			var body io.Reader = f
			if info.Size() == 0 {
				body = http.NoBody
			}
			fReq, err := http.NewRequestWithContext(ctx, http.MethodPut, fURL, body)
			if err != nil {
				_ = f.Close()
				return res, err
			}
			fReq.ContentLength = info.Size()
			a.setPeerAuthHeaders(fReq, peerToken)
			fResp, err := fileClient.Do(fReq)
			_ = f.Close()
			if err != nil {
				return res, err
			}
			_, _ = io.Copy(io.Discard, fResp.Body)
			fResp.Body.Close()
			if fResp.StatusCode != http.StatusOK {
				return res, fmt.Errorf("推送 %s 失败 (HTTP %d)", rel, fResp.StatusCode)
			}
			res.PushedFiles++
		}
	}
	return res, nil
}

func (a *App) handleSyncRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		DeviceIDs []string `json:"deviceIds"`
		Direction string   `json:"direction"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req)
	}

	peers := a.gatherPeerViews(r.Context())
	wantSet := make(map[string]bool, len(req.DeviceIDs))
	for _, id := range req.DeviceIDs {
		if id = strings.TrimSpace(id); id != "" {
			wantSet[id] = true
		}
	}

	var targets []PeerView
	onlineNeedsPin := 0
	for _, p := range peers {
		if !p.Online {
			continue
		}
		if len(wantSet) > 0 {
			if wantSet[p.DeviceID] {
				targets = append(targets, p)
			}
		} else {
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
		writeJSONError(w, http.StatusNotFound, "未发现其他在线 Kindle，请确认对方已开启 LegadoBox 且在同一 Wi-Fi 下")
		return
	}

	outcomes := make([]SyncPeerOutcome, 0, len(targets))
	okCount := 0
	for _, target := range targets {
		res := a.syncSinglePeer(r.Context(), target, req.Direction)
		if res.OK {
			okCount++
		}
		outcomes = append(outcomes, res)
	}
	a.clearProxyHubCache()
	a.invalidateStatusCache()
	a.notifyReceiptWatch()
	a.notifySyncLifecycle()

	status := http.StatusOK
	if okCount == 0 && len(outcomes) == 1 && outcomes[0].NeedsPin {
		status = http.StatusUnauthorized
	}
	writeJSON(w, status, map[string]any{
		"ok":                  okCount > 0,
		"syncedPeers":         okCount,
		"totalTargets":        len(targets),
		"outcomes":            outcomes,
		"pendingReadingFlush": a.isPendingReadingFlush(),
	})
}

func (a *App) watchSyncLifecycle() {
	_, _ = a.RepairReadingTimeV2IfNeeded()
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	prevRunning := isLegadoRunningFn()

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
			go func() {
				a.autoImportInboxOnLegadoExit()
				a.notifyReceiptWatch()
			}()
		} else if !prevRunning && curRunning {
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
