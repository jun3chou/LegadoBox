package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSnapshotPeerSummaryUsesLightweightTelemetry(t *testing.T) {
	orig := isLegadoRunningFn
	calls := 0
	isLegadoRunningFn = func() bool {
		calls++
		return true
	}
	defer func() { isLegadoRunningFn = orig }()

	app := NewApp(t.TempDir(), 9527, "manual", "测试 Kindle", 15*time.Minute)
	sum := app.snapshotPeerSummary(false)
	if calls == 0 {
		t.Fatal("expected snapshotPeerSummary to call isLegadoRunningFn")
	}
	if !sum.LegadoRunning {
		t.Fatal("expected LegadoRunning=true")
	}
	if sum.Model == "" || sum.ModelCode == "" || sum.ModelFamily == "" || sum.Firmware == "" {
		t.Fatalf("unexpected static telemetry fields: %+v", sum)
	}
	if sum.IP == "" {
		t.Fatalf("expected non-empty IP, got %+v", sum)
	}
	if sum.BatteryLevel < 0 && sum.BatteryStatus == "" {
		t.Fatalf("unexpected battery fields: %+v", sum)
	}
}

func TestHandleSyncInfoReturnsPeerSummary(t *testing.T) {
	orig := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = orig }()

	app := NewApp(t.TempDir(), 9527, "manual", "书房 KT6", 15*time.Minute)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/sync/info", nil)
	app.handleSyncInfo(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var peer DiscoveredPeer
	if err := json.Unmarshal(rec.Body.Bytes(), &peer); err != nil {
		t.Fatalf("decode sync info: %v", err)
	}
	if peer.DeviceID == "" || peer.ModelCode == "" || peer.LegadoRunning {
		t.Fatalf("unexpected peer payload: %+v", peer)
	}
}
