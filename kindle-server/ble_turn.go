package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// The BLE reader is opt-in. No worker, timer or device descriptor when disabled or asleep.
type bleReceiver struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	failed bool
}

type bleTurnStatus struct {
	TapOnly   bool `json:"tapOnly"`
	Supported bool `json:"supported"`
	Enabled   bool `json:"enabled"`
	Listening bool `json:"listening"`
	Failed    bool `json:"failed"`
}

var (
	bleSupported   = func() bool { return false }
	blePowerActive = func(context.Context) bool { return false }
	listenBLE      = func(context.Context, func(string)) error { return nil }
)

func (a *App) bleEnabled() bool {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return a.boxCfg.BLETurnEnabled
}

func (a *App) bleStatus() bleTurnStatus {
	b := &a.bleTurn
	b.mu.Lock()
	defer b.mu.Unlock()
	return bleTurnStatus{a.pageTapOnly(), bleSupported(), a.bleEnabled(), b.cancel != nil && !b.failed, b.failed}
}

func (a *App) syncBLETurn() {
	b := &a.bleTurn
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	b.failed = false
	// KT6 hid-generic maps full 0171:0443 descriptors directly to system PageUp/PageDown keys;
	// keep hidraw forwarding disabled so Legado and native reader do not double-turn.
}

func (a *App) blePage(ctx context.Context, dir string) {
	direction, x, y, err := normalizeTurnPageRatios(TurnPageRequest{Direction: dir})
	if err != nil || ctx.Err() != nil || a.isDeviceSleeping() || !a.bleEnabled() {
		return
	}
	// Skip a press during another device operation instead of queueing a late tap.
	if !a.deviceCtrlMu.TryLock() {
		return
	}
	defer a.deviceCtrlMu.Unlock()
	if !blePowerActive(ctx) || !isLegadoRunningFn() || ctx.Err() != nil || a.isDeviceSleeping() || !a.bleEnabled() {
		return
	}
	if err := a.remotePage(direction, x, y, false); err != nil {
		log.Printf("BLE page tap: %v", err)
		return
	}
	// Do not call touchActivity: a concurrent sleep must never be cleared by a key.
	a.mu.Lock()
	a.lastActive = time.Now()
	a.mu.Unlock()
}

func (a *App) handleBLETurn(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req struct {
			TapOnly *bool `json:"tapOnly"`
			Enabled *bool `json:"enabled"`
		}
		d := json.NewDecoder(io.LimitReader(r.Body, 4096))
		if d.Decode(&req) != nil || (req.Enabled == nil) == (req.TapOnly == nil) || d.Decode(&struct{}{}) != io.EOF {
			writeJSONError(w, http.StatusBadRequest, "请单独指定蓝牙接收或强制点按设置")
			return
		}
		if req.Enabled != nil && *req.Enabled && !bleSupported() {
			writeJSONError(w, http.StatusBadRequest, "当前只支持 KT6")
			return
		}
		if _, err := a.updateBoxConfig(func(c *BoxConfig) error {
			if req.TapOnly != nil {
				c.PageTapOnly = *req.TapOnly
			} else {
				c.BLETurnEnabled = *req.Enabled
			}
			return nil
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "无法保存翻页设置")
			return
		}
		if req.Enabled != nil {
			a.syncBLETurn()
		}
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
		return
	}
	writeJSON(w, http.StatusOK, a.bleStatus())
}
