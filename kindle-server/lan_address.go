package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

// A run is serial, including its second pass and final verification. Keep
// relocation state here, never in a timer or a long-lived network worker.
type lanMovesKey struct{}
type lanMoves struct {
	auto    bool
	moved   map[string]DiscoveredPeer
	tried   map[string]bool
	scanned map[string]DiscoveredPeer
}

func withLANMoves(ctx context.Context, auto bool) context.Context {
	return context.WithValue(ctx, lanMovesKey{}, &lanMoves{auto: auto, moved: map[string]DiscoveredPeer{}, tried: map[string]bool{}})
}
func movesFor(ctx context.Context) *lanMoves {
	m, _ := ctx.Value(lanMovesKey{}).(*lanMoves)
	return m
}
func movedPeer(ctx context.Context, id string) (DiscoveredPeer, bool) {
	if m := movesFor(ctx); m != nil {
		p, ok := m.moved[id]
		return p, ok
	}
	return DiscoveredPeer{}, false
}

func (a *App) knownAddress(id string) (KnownPeer, bool) {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	for _, p := range a.boxCfg.KnownPeers {
		if p.DeviceID == id {
			return p, true
		}
	}
	return KnownPeer{}, false
}

// Old endpoints are lookup hints only. Never send a sync to a newcomer
// solely because it now occupies a known device's address. Two established
// peers can legitimately swap their addresses.
func reusedAddress(known []KnownPeer, id, ip string, port int) bool {
	repeated := false
	for _, k := range known {
		if k.DeviceID == id {
			return false
		}
		if (k.IP == ip && k.Port == port) || (k.PreviousIP == ip && k.PreviousPort == port) {
			repeated = true
		}
	}
	return repeated
}
func (a *App) noteLANAddress(p DiscoveredPeer) {
	if a.isDeviceSleeping() || p.DeviceID == "" || net.ParseIP(p.IP) == nil || p.Port <= 0 || p.Port > 65535 {
		return
	}
	a.lan.recent.remember(map[string]DiscoveredPeer{p.DeviceID: p})
	// Do not persist strangers from a discovery sweep, or rewrite large
	// configuration files on each request. Preserve pairing and history.
	prev, ok := a.knownAddress(p.DeviceID)
	if !ok || (prev.IP == p.IP && prev.Port == p.Port) {
		return
	}
	_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
		for i := range cfg.KnownPeers {
			k := &cfg.KnownPeers[i]
			if k.DeviceID == p.DeviceID && k.IP == prev.IP && k.Port == prev.Port {
				k.PreviousIP, k.PreviousPort = k.IP, k.Port
				k.IP, k.Port = p.IP, p.Port
				k.LastSeenUnix = time.Now().Unix()
				return nil
			}
		}
		return errLANChanged
	})
}

// A native manifest provides a return address even on a network with no
// broadcast. Only verify an already known peer, at the actual socket source,
// and only on address changes. Never rely on an advertised IP or a phone IP.
func (a *App) learnLANCaller(ctx context.Context, r *http.Request) {
	id := r.Header.Get("X-Box-Sender")
	if id == "" || ctx.Err() != nil || a.isDeviceSleeping() {
		return
	}
	k, ok := a.knownAddress(id)
	if !ok {
		return
	}
	ip := clientIPFromRequest(r)
	port, err := strconv.Atoi(r.Header.Get("X-Box-Port"))
	if err != nil || port < 1 || port > 65535 || (ip == k.IP && port == k.Port) {
		return
	}
	addr := net.ParseIP(ip)
	if addr == nil || (!addr.IsPrivate() && !addr.IsLoopback()) {
		return
	}
	client := manualProbeClient()
	defer client.CloseIdleConnections()
	if p, e := probePeerInfoWithClient(ctx, client, ip, port); e == nil && p.DeviceID == id && p.LANProtocol == lanProtocol && ctx.Err() == nil {
		a.noteLANAddress(p)
	}
}

// Only an active operation can consume a search budget. The time check
// never schedules a wake-up. Explicit sync does not share this cooldown.
func (a *App) reserveAddressSearch() bool {
	a.lan.recent.mu.Lock()
	defer a.lan.recent.mu.Unlock()
	if time.Now().Before(a.lan.nextAddressSearch) {
		return false
	}
	a.lan.nextAddressSearch = time.Now().Add(5 * time.Minute)
	return true
}

// The extra automatic search is only available to a queued native write.
// Multiple missing peers share the same sweep. No work runs at expiry.
func (a *App) findMissingLAN(ctx context.Context, known []KnownPeer, online map[string]DiscoveredPeer) {
	m := movesFor(ctx)
	if m == nil || !m.auto || ctx.Err() != nil || a.lanProtocol() == 0 {
		return
	}
	missing := map[string]bool{}
	for _, k := range known {
		if k.DeviceID != "" && k.DeviceID != a.getDeviceID() && online[k.DeviceID].DeviceID == "" && (k.LastSyncUnix > 0 || k.PeerToken != "" || k.LastSeenUnix > 0) {
			missing[k.DeviceID] = true
		}
	}
	if len(missing) == 0 || !a.reserveAddressSearch() {
		return
	}
	// First use addresses learned from manual scans and verified inbound traffic.
	a.lan.recent.retry(ctx, online, nil, missing)
	for id := range missing {
		if online[id].DeviceID != "" {
			delete(missing, id)
		}
	}
	if len(missing) == 0 || ctx.Err() != nil {
		return
	}
	sub, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	peers, _ := discoverSubnetPeersFn(sub, a.port, a.getDeviceID())
	for _, p := range peers {
		if missing[p.DeviceID] && ctx.Err() == nil {
			online[p.DeviceID] = p
		}
	}
}

var errLANIdentity = errors.New("设备地址已变化，请重新扫描")

func mayHaveMoved(err error) bool {
	var ne net.Error
	var status lanEndpointError
	return errors.As(err, &status) || errors.Is(err, errLANUnauthorized) || errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, errLANIdentity)
}

// The next preflight counts only remaining bytes. Keep the peer index,
// but never add bytes already sent on the interrupted connection.
func (p *lanProgress) restartAfterMove() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.event = lanEvent{Phase: "重新查找设备", Peer: p.event.Peer, Peers: p.event.Peers}
	p.send(true)
}

// Re-read both inventories at the new address. Never blindly replay a PUT
// or commit: the previous receiver may already have committed the batch.
func (a *App) relocated(ctx context.Context, id, base string, err error) (DiscoveredPeer, bool) {
	m := movesFor(ctx)
	if m == nil || m.tried[id] || ctx.Err() != nil || a.lanProtocol() == 0 || !mayHaveMoved(err) {
		return DiscoveredPeer{}, false
	}
	m.tried[id] = true
	lanProgressFrom(ctx).restartAfterMove()
	markLAN(ctx, "重新查找设备")
	if m.scanned == nil {
		// One bounded rediscovery pass for this transfer, even with several offline peers.
		m.scanned = map[string]DiscoveredPeer{}
		if !m.auto || a.reserveAddressSearch() {
			m.scanned = a.discoverQuickPeers(ctx, a.getDeviceID(), nil)
		} else if responses, e := discoverAppUDPPeersFn(a, a.getDiscoverPort(), 400*time.Millisecond); e == nil {
			for _, p := range responses {
				m.scanned[p.DeviceID] = p
			}
		}
	}
	p, ok := m.scanned[id]
	if k, exists := a.knownAddress(id); (!ok || lanBase(p) == base) && exists {
		p = DiscoveredPeer{DeviceID: id, IP: k.IP, Port: k.Port}
	}
	if p.DeviceID != id || net.ParseIP(p.IP) == nil || p.Port < 1 || p.Port > 65535 || lanBase(p) == base || ctx.Err() != nil {
		return DiscoveredPeer{}, false
	}
	// Require a fresh anonymous response from the new endpoint even if the
	// hint came from UDP. Preserve the original ID and its PIN credentials.
	client := manualProbeClient()
	defer client.CloseIdleConnections()
	fresh, e := probePeerInfoWithClient(ctx, client, p.IP, p.Port)
	if e != nil || fresh.DeviceID != id || fresh.LANProtocol != lanProtocol || ctx.Err() != nil || a.lanProtocol() == 0 {
		return DiscoveredPeer{}, false
	}
	m.moved[id] = fresh
	a.noteLANAddress(fresh)
	return fresh, true
}

// Record the first successful automatic peer, not every device seen on
// the network. Later batches need this identity even when UDP is blocked.
func (a *App) rememberMirror(p DiscoveredPeer) {
	if a.isDeviceSleeping() {
		return
	}
	if k, known := a.knownAddress(p.DeviceID); known && k.LastSyncUnix > 0 {
		a.noteLANAddress(p)
		return
	}
	now := time.Now().Unix()
	_ = a.upsertKnownPeer(KnownPeer{DeviceID: p.DeviceID, DeviceName: p.DeviceName, IP: p.IP, Port: p.Port, RequirePin: p.RequirePin, LastSeenUnix: now, LastSyncUnix: now})
}

// Status codes that can come from a different device on a reused IP.
// This preserves the original user-facing error if no move is verified.
type lanEndpointError struct{ error }

func (e lanEndpointError) Unwrap() error { return e.error }

func (a *App) syncLAN(ctx context.Context, base, token, id, direction string, paths []string) (WebDavSyncResult, error) {
	if p, ok := movedPeer(ctx, id); ok {
		base = lanBase(p)
	}
	res, err := a.syncLANOnce(ctx, base, token, id, direction, paths)
	if err != nil {
		if p, ok := a.relocated(ctx, id, base, err); ok {
			return a.syncLANOnce(ctx, lanBase(p), token, id, direction, paths)
		}
	}
	return res, err
}

func (a *App) verifyLAN(ctx context.Context, base, token, id string, kept *lanKeptOrder) error {
	if p, ok := movedPeer(ctx, id); ok {
		base = lanBase(p)
	}
	err := a.verifyLANOnce(ctx, base, token, id, kept)
	if err != nil {
		if p, ok := a.relocated(ctx, id, base, err); ok {
			return a.verifyLANOnce(ctx, lanBase(p), token, id, kept)
		}
	}
	return err
}

// A 401 from an address that has changed owners does not revoke the
// original peer's credentials. Confirm identity before dropping its token.
func (a *App) clearRejectedLANToken(ctx context.Context, target PeerView) {
	if a.getPeerToken(target.DeviceID) == "" || ctx.Err() != nil || a.isDeviceSleeping() {
		return
	}
	client := manualProbeClient()
	defer client.CloseIdleConnections()
	if p, err := probePeerInfoWithClient(ctx, client, target.IP, target.Port); err == nil && p.DeviceID == target.DeviceID {
		a.clearPeerToken(target.DeviceID)
	}
}
