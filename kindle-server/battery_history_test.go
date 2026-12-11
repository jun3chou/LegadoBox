package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestBatteryHistory30DayRetention(t *testing.T) {
	now := time.Now()
	samples := []BatterySample{
		{Timestamp: now.Add(-31 * 24 * time.Hour).Unix(), Level: 90},
		{Timestamp: now.Add(-20 * 24 * time.Hour).Unix(), Level: 80},
		{Timestamp: now.Add(-1 * time.Hour).Unix(), Level: 55},
	}
	pruned := pruneBatterySamples(samples, now.Unix())
	if len(pruned) != 2 {
		t.Fatalf("expected 2 samples within 30d, got %d", len(pruned))
	}
	if pruned[0].Level != 80 || pruned[1].Level != 55 {
		t.Fatalf("unexpected pruned samples: %+v", pruned)
	}
}

func TestBatteryHistorySinceChargeAnchor(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	samples := []BatterySample{
		{Timestamp: now.Add(-120 * time.Hour).Unix(), Level: 100, Charging: true},
		{Timestamp: now.Add(-119 * time.Hour).Unix(), Level: 99, Charging: false},
		{Timestamp: now.Add(-50 * time.Hour).Unix(), Level: 30, Charging: true},
		{Timestamp: now.Add(-48 * time.Hour).Unix(), Level: 96, Charging: true},
		{Timestamp: now.Add(-47 * time.Hour).Unix(), Level: 95, Charging: false},
		{Timestamp: now.Add(-10 * time.Minute).Unix(), Level: 74, Charging: false},
	}
	raw, _ := json.Marshal(samples)
	_ = os.MkdirAll(root+"/legado-box", 0o755)
	_ = os.WriteFile(batteryHistoryPath(root), raw, 0o644)

	origBat := batteryTelemetryFn
	batteryTelemetryFn = func() SystemTelemetry {
		return SystemTelemetry{BatteryLevel: 74, BatteryStatus: "Discharging"}
	}
	defer func() { batteryTelemetryFn = origBat }()

	app := NewApp(root, 9527, "manual", "KindleTest", time.Hour)
	res := app.buildBatteryHistoryResponse("since_charge", now)
	if !res.HasChargeRecord || res.LastChargeLevel != 96 {
		t.Fatalf("expected last charge level 96, got has=%v lvl=%d", res.HasChargeRecord, res.LastChargeLevel)
	}
	if len(res.Samples) != 3 || res.Samples[0].Level != 96 {
		t.Fatalf("expected slice starting at 96%%, got %+v", res.Samples)
	}
	if res.PeriodDropPct != 21 || res.PeriodDeltaPct != -22 {
		t.Fatalf("expected drop=21 delta=-22, got drop=%d delta=%d", res.PeriodDropPct, res.PeriodDeltaPct)
	}
}

func TestBatteryHistorySinceChargeFallbackNoCharge(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	samples := []BatterySample{
		{Timestamp: now.Add(-6 * time.Hour).Unix(), Level: 60, Charging: false},
		{Timestamp: now.Add(-10 * time.Minute).Unix(), Level: 55, Charging: false},
	}
	raw, _ := json.Marshal(samples)
	_ = os.MkdirAll(root+"/legado-box", 0o755)
	_ = os.WriteFile(batteryHistoryPath(root), raw, 0o644)

	origBat := batteryTelemetryFn
	batteryTelemetryFn = func() SystemTelemetry {
		return SystemTelemetry{BatteryLevel: 55, BatteryStatus: "Discharging"}
	}
	defer func() { batteryTelemetryFn = origBat }()

	app := NewApp(root, 9527, "manual", "KindleTest", time.Hour)
	res := app.buildBatteryHistoryResponse("since_charge", now)
	if res.HasChargeRecord || res.SinceLastChargeSec != -1 {
		t.Fatalf("expected no charge record, got has=%v sec=%d", res.HasChargeRecord, res.SinceLastChargeSec)
	}
	if len(res.Samples) != 2 {
		t.Fatalf("expected all 2 samples returned, got %d", len(res.Samples))
	}
}

func TestBatteryHistory24hWindowBounds(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	origBat := batteryTelemetryFn
	batteryTelemetryFn = func() SystemTelemetry {
		return SystemTelemetry{BatteryLevel: 80, BatteryStatus: "Discharging"}
	}
	defer func() { batteryTelemetryFn = origBat }()

	app := NewApp(root, 9527, "manual", "KindleTest", time.Hour)
	res := app.buildBatteryHistoryResponse("24h", now)
	if res.Range != "24h" {
		t.Fatalf("expected 24h range, got %s", res.Range)
	}
	if res.WindowEnd != now.Unix() || res.WindowStart != now.Unix()-86400 {
		t.Fatalf("unexpected 24h bounds: start=%d end=%d now=%d", res.WindowStart, res.WindowEnd, now.Unix())
	}
}
