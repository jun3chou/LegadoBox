package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Hints are populated only by the authenticated device list. Never trust a
// client-supplied URL, cached identity, PIN state, or protocol for a transfer.
type lanRecent struct {
	mu    sync.Mutex
	hints map[string]lanHint
}
type lanHint struct {
	ep scanEndpoint
	at time.Time
}

func (r *lanRecent) remember(peers map[string]DiscoveredPeer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if r.hints == nil {
		r.hints = make(map[string]lanHint)
	}
	for id, h := range r.hints {
		if now.Sub(h.at) > 2*time.Minute {
			delete(r.hints, id)
		}
	}
	for id, p := range peers {
		if len(r.hints) >= manualRetryLimit && r.hints[id].at.IsZero() {
			continue
		}
		r.hints[id] = lanHint{scanEndpoint{p.IP, p.Port}, now}
	}
}

// Only explicit sync can spend one more probe budget, in parallel, on
// missed targets. A quick refresh or an automatic mirror never enters here.
func (r *lanRecent) retry(ctx context.Context, online map[string]DiscoveredPeer, known map[string]KnownPeer, want map[string]bool) {
	var targets []manualTarget
	r.mu.Lock()
	add := func(id string, ep scanEndpoint) {
		if len(targets) >= manualRetryLimit || online[id].DeviceID != "" || ep.port < 1 || ep.port > 65535 || net.ParseIP(ep.ip) == nil {
			return
		}
		targets = append(targets, manualTarget{scanEndpoint: ep, knownID: id})
	}
	if len(want) > 0 {
		for id := range want {
			if h, ok := r.hints[id]; ok && time.Since(h.at) <= 2*time.Minute {
				add(id, h.ep)
			} else if k, ok := known[id]; ok {
				add(id, scanEndpoint{k.IP, k.Port})
			}
		}
	} else {
		for id, h := range r.hints {
			if time.Since(h.at) <= 2*time.Minute {
				add(id, h.ep)
			}
		}
	}
	r.mu.Unlock()
	if len(targets) == 0 || ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, manualProbeTimeout)
	defer cancel()
	client := manualProbeClient()
	defer client.CloseIdleConnections()
	for i, res := range manualProbeRound(ctx, client, targets) {
		if id := targets[i].knownID; res.peer.DeviceID == id && id != "" {
			online[id] = res.peer
		}
	}
}

// Serialize automatic receipt work against active sync work, never against
// other LAN requests (two devices can be syncing in both directions).
type lanWork struct {
	mu      sync.Mutex
	users   int
	receipt chan struct{}
}

func (w *lanWork) enter(ctx context.Context) {
	w.mu.Lock()
	w.users++
	wait := w.receipt
	w.mu.Unlock()
	if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
		}
	}
}
func (w *lanWork) leave() { w.mu.Lock(); w.users--; w.mu.Unlock() }
func (w *lanWork) beginReceipt() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.users > 0 || w.receipt != nil {
		return false
	}
	w.receipt = make(chan struct{})
	return true
}
func (w *lanWork) endReceipt() { w.mu.Lock(); close(w.receipt); w.receipt = nil; w.mu.Unlock() }

// LAN runs are serialized by lan.run. The receiving side has a separate
// slot. Only record fixed phase names and resource counters. A leftover
// marker is evidence of an unclosed operation, not proof of OOM or panic.
type lanTraceKey struct{}
type lanTrace struct {
	app               *App
	path, kind, phase string
	writes            int
}
type lanCheckpoint struct {
	At     string  `json:"at"`
	Kind   string  `json:"kind"`
	Phase  string  `json:"phase"`
	Memory *uint64 `json:"availableMemoryBytes,omitempty"`
	Disk   *uint64 `json:"freeDiskBytes,omitempty"`
}

func (a *App) newTrace(slot, kind, phase string) *lanTrace {
	t := &lanTrace{app: a, path: filepath.Join(a.lanDir(), slot+".json"), kind: kind}
	if a.isDeviceSleeping() {
		return nil
	}
	if err := os.Rename(t.path, filepath.Join(a.lanDir(), slot+"-interrupted.json")); err != nil && !os.IsNotExist(err) {
		return nil
	}
	t.mark(phase)
	return t
}
func (t *lanTrace) mark(phase string) {
	if t.phase == phase || t.writes >= 12 || t.app.isDeviceSleeping() {
		return
	}
	t.phase = phase
	t.writes++
	c := lanCheckpoint{At: time.Now().Format(time.RFC3339), Kind: t.kind, Phase: phase}
	if mem, ok := platformMemAvailableBytes(); ok {
		c.Memory = &mem
	}
	if free, total, err := platformDiskUsage(t.app.root); err == nil && total > 0 {
		c.Disk = &free
	}
	data, _ := json.Marshal(c)
	_ = writeFileAtomic0600(t.path, data)
}
func (t *lanTrace) finish() {
	if t == nil {
		return
	}
	if p := recover(); p != nil {
		panic(p)
	}
	_ = os.Remove(t.path)
}
func (a *App) trackLAN(ctx context.Context, kind, phase string) (context.Context, func()) {
	t := a.newTrace("sync-active", kind, phase)
	return context.WithValue(ctx, lanTraceKey{}, t), t.finish
}
func markLAN(ctx context.Context, phase string) {
	if t, _ := ctx.Value(lanTraceKey{}).(*lanTrace); t != nil {
		t.mark(phase)
	}
}
func (a *App) trackInbound(phase string) func() {
	if !a.lan.inbound.TryLock() {
		return func() {}
	}
	t := a.newTrace("receive-active", "接收同步", phase)
	return func() {
		defer a.lan.inbound.Unlock()
		if p := recover(); p != nil {
			panic(p)
		}
		t.finish()
	}
}
