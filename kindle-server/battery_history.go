package main

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	batteryHistoryMaxAge         = 30 * 24 * time.Hour
	batteryHistoryMaxSamples     = 1000
	batterySampleMinInterval     = 15 * time.Minute
	batteryIdleHeartbeatInterval = 60 * time.Minute
	batteryFlushMinInterval      = 15 * time.Minute
)

var (
	batteryTelemetryFn     = platformBatteryTelemetry
	batteryWakeSettleDelay = 8 * time.Second
)

type BatterySample struct {
	Timestamp int64   `json:"t"`
	Level     int     `json:"pct"`
	Charging  bool    `json:"charging,omitempty"`
	Full      bool    `json:"full,omitempty"`
	TempC     float64 `json:"tempC,omitempty"`
	Reading   bool    `json:"reading,omitempty"`
}

type BatteryHistoryResponse struct {
	OK                 bool            `json:"ok"`
	Range              string          `json:"range"`
	CurrentLevel       int             `json:"currentLevel"`
	CurrentCharging    bool            `json:"currentCharging"`
	CurrentStatus      string          `json:"currentStatus"`
	CurrentMa          *float64        `json:"currentMa,omitempty"`
	CurrentVoltageMv   int             `json:"currentVoltageMv,omitempty"`
	CurrentTempValid   bool            `json:"currentTempValid"`
	ChargeStartAt      int64           `json:"chargeStartAt,omitempty"`
	ChargeStartLevel   int             `json:"chargeStartLevel"`
	ChargeFullAt       int64           `json:"chargeFullAt,omitempty"`
	CurrentTempC       float64         `json:"currentTempC"`
	AvgDrainPerHour    float64         `json:"avgDrainPerHour"`
	AvgDrainPerDay     float64         `json:"avgDrainPerDay"`
	EstRemainingHours  float64         `json:"estRemainingHours"`
	SinceLastFullSec   int64           `json:"sinceLastFullSec"`
	WindowStart        int64           `json:"windowStart"`
	WindowEnd          int64           `json:"windowEnd"`
	HasChargeRecord    bool            `json:"hasChargeRecord"`
	LastChargeAt       int64           `json:"lastChargeAt,omitempty"`
	LastChargeLevel    int             `json:"lastChargeLevel,omitempty"`
	SinceLastChargeSec int64           `json:"sinceLastChargeSec"`
	PeriodDeltaPct     int             `json:"periodDeltaPct"`
	PeriodDropPct      int             `json:"periodDropPct"`
	Samples            []BatterySample `json:"samples"`
}

func batteryHistoryPath(root string) string {
	return filepath.Join(root, "legado-box", "battery-history.json")
}

func isTelemetryCharging(status string) bool {
	low := strings.ToLower(strings.TrimSpace(status))
	return low == "charging" || low == "full"
}

func (a *App) loadBatterySamplesLocked() {
	if a.batteryLoaded {
		return
	}
	a.batteryLoaded = true
	b, err := os.ReadFile(batteryHistoryPath(a.root))
	if err != nil {
		return
	}
	var list []BatterySample
	if json.Unmarshal(b, &list) == nil && len(list) > 0 {
		a.batterySamples = pruneBatterySamples(list, time.Now().Unix())
	}
}

func pruneBatterySamples(samples []BatterySample, nowUnix int64) []BatterySample {
	cutoff := nowUnix - int64(batteryHistoryMaxAge.Seconds())
	out := make([]BatterySample, 0, len(samples))
	for _, s := range samples {
		if s.Timestamp >= cutoff && s.Level >= 0 && s.Level <= 100 {
			out = append(out, s)
		}
	}
	if len(out) > batteryHistoryMaxSamples {
		out = out[len(out)-batteryHistoryMaxSamples:]
	}
	return out
}

func (a *App) saveBatterySamplesLocked() {
	p := batteryHistoryPath(a.root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, err := json.Marshal(a.batterySamples)
	if err != nil {
		return
	}
	_ = writeBytesAtomic(p, b, 0o644)
}

func (a *App) flushBatteryHistory() {
	a.batteryMu.Lock()
	defer a.batteryMu.Unlock()
	if !a.batteryDirty {
		return
	}
	a.saveBatterySamplesLocked()
	a.batteryDirty = false
	a.batteryLastFlush = time.Now()
}

func (a *App) shouldRecordBatterySampleLocked(level int, charging bool, nowUnix int64) (bool, bool) {
	if len(a.batterySamples) == 0 {
		return true, false
	}
	last := a.batterySamples[len(a.batterySamples)-1]
	chargingChanged := charging != last.Charging
	if absInt(level-last.Level) >= 1 || chargingChanged {
		return true, chargingChanged
	}
	elapsed := nowUnix - last.Timestamp
	if len(a.batterySamples) < 2 && elapsed >= int64(batterySampleMinInterval.Seconds()) {
		return true, false
	}
	if elapsed >= int64(batteryIdleHeartbeatInterval.Seconds()) {
		return true, false
	}
	return false, false
}

func (a *App) recordBatterySampleAt(tel SystemTelemetry, reading bool, now time.Time) bool {
	return a.recordBatterySampleCore(tel, true, reading, nil, now)
}

func (a *App) recordBatterySampleWithReadingFn(tel SystemTelemetry, readingFn func() bool, now time.Time) bool {
	return a.recordBatterySampleCore(tel, false, false, readingFn, now)
}

func (a *App) recordBatterySampleCore(tel SystemTelemetry, readingKnown, readingVal bool, readingFn func() bool, now time.Time) bool {
	if tel.BatteryLevel < 0 || tel.BatteryLevel > 100 {
		return false
	}
	charging := isTelemetryCharging(tel.BatteryStatus)
	nowUnix := now.Unix()

	a.batteryMu.Lock()
	a.loadBatterySamplesLocked()
	shouldRecord, chargingChanged := a.shouldRecordBatterySampleLocked(tel.BatteryLevel, charging, nowUnix)
	if !shouldRecord {
		a.batteryMu.Unlock()
		return false
	}
	if !readingKnown && readingFn != nil {
		a.batteryMu.Unlock()
		readingVal = readingFn()
		a.batteryMu.Lock()
		a.loadBatterySamplesLocked()
		shouldRecord, chargingChanged = a.shouldRecordBatterySampleLocked(tel.BatteryLevel, charging, nowUnix)
		if !shouldRecord {
			a.batteryMu.Unlock()
			return false
		}
	}

	tempC := math.Round(tel.BatteryTempC*10) / 10
	a.batterySamples = append(a.batterySamples, BatterySample{
		Timestamp: nowUnix,
		Level:     tel.BatteryLevel,
		Charging:  charging,
		Full:      strings.EqualFold(tel.BatteryStatus, "Full"),
		TempC:     tempC,
		Reading:   readingVal,
	})
	a.batterySamples = pruneBatterySamples(a.batterySamples, nowUnix)
	a.batteryDirty = true
	if a.batteryLastFlush.IsZero() || now.Sub(a.batteryLastFlush) >= batteryFlushMinInterval || chargingChanged {
		a.saveBatterySamplesLocked()
		a.batteryDirty = false
		a.batteryLastFlush = now
	}
	a.batteryMu.Unlock()
	return true
}

func (a *App) watchBatteryHistory() {
	defer a.flushBatteryHistory()
	a.recordBatterySampleWithReadingFn(batteryTelemetryFn(), isLegadoRunningFn, time.Now())
	ticker := time.NewTicker(batterySampleMinInterval)
	defer ticker.Stop()

	var wakeTimer *time.Timer
	var wakeTimerCh <-chan time.Time
	stopWakeTimer := func() {
		if wakeTimer != nil {
			if !wakeTimer.Stop() {
				select {
				case <-wakeTimer.C:
				default:
				}
			}
			wakeTimer = nil
		}
		wakeTimerCh = nil
	}
	defer stopWakeTimer()

	for {
		select {
		case <-a.shutdownCh:
			return
		case <-a.batteryWakeCh:
			if a.isDeviceSleeping() {
				stopWakeTimer()
				continue
			}
			if batteryWakeSettleDelay <= 0 {
				stopWakeTimer()
				a.recordBatterySampleWithReadingFn(batteryTelemetryFn(), isLegadoRunningFn, time.Now())
				continue
			}
			stopWakeTimer()
			wakeTimer = time.NewTimer(batteryWakeSettleDelay)
			wakeTimerCh = wakeTimer.C
		case <-wakeTimerCh:
			wakeTimer = nil
			wakeTimerCh = nil
			if !a.isDeviceSleeping() {
				a.recordBatterySampleWithReadingFn(batteryTelemetryFn(), isLegadoRunningFn, time.Now())
			}
		case <-ticker.C:
			if a.isDeviceSleeping() || wakeTimer != nil {
				continue
			}
			a.recordBatterySampleWithReadingFn(batteryTelemetryFn(), isLegadoRunningFn, time.Now())
		}
	}
}

func findLastChargeAnchor(allSamples []BatterySample) (startIdx int, hasCharge bool, chargeAt int64, chargeLevel int) {
	n := len(allSamples)
	if n == 0 {
		return 0, false, 0, 0
	}
	for i := n - 1; i >= 1; i-- {
		if allSamples[i-1].Charging && !allSamples[i].Charging {
			idx := i - 1
			lvl := allSamples[idx].Level
			if allSamples[i].Level > lvl {
				lvl = allSamples[i].Level
			}
			return idx, true, allSamples[idx].Timestamp, lvl
		}
	}
	if allSamples[n-1].Charging {
		j := n - 1
		for j > 0 && allSamples[j-1].Charging {
			j--
		}
		return j, true, allSamples[n-1].Timestamp, allSamples[n-1].Level
	}
	// High charge alone is not evidence of a completed charge cycle.
	return 0, false, 0, 0
}

func (a *App) buildBatteryHistoryResponse(rangeKey string, now time.Time) BatteryHistoryResponse {
	switch rangeKey {
	case "24h", "7d", "since_charge":
	default:
		rangeKey = "since_charge"
	}

	tel := batteryTelemetryFn()
	tel.readChargingCurrent()
	nowUnix := now.Unix()
	// Ensure latest live state is captured if eligible.
	a.recordBatterySampleWithReadingFn(tel, isLegadoRunningFn, now)

	a.batteryMu.Lock()
	a.loadBatterySamplesLocked()
	allSamples := append([]BatterySample(nil), a.batterySamples...)
	a.batteryMu.Unlock()

	anchorIdx, hasChargeRecord, lastChargeAt, lastChargeLevel := findLastChargeAnchor(allSamples)
	var sinceLastChargeSec int64 = -1
	if hasChargeRecord {
		sinceLastChargeSec = nowUnix - lastChargeAt
		if sinceLastChargeSec < 0 {
			sinceLastChargeSec = 0
		}
	}

	var windowSamples []BatterySample
	var windowStart, windowEnd int64
	if rangeKey == "since_charge" {
		if len(allSamples) > 0 && anchorIdx < len(allSamples) {
			windowSamples = append([]BatterySample(nil), allSamples[anchorIdx:]...)
		} else {
			windowSamples = []BatterySample{}
		}
		windowEnd = nowUnix
		if len(windowSamples) > 0 {
			windowStart = windowSamples[0].Timestamp
			if windowSamples[len(windowSamples)-1].Timestamp > windowEnd {
				windowEnd = windowSamples[len(windowSamples)-1].Timestamp
			}
		} else {
			windowStart = nowUnix - 60
		}
		if windowEnd-windowStart < 60 {
			windowStart = windowEnd - 60
		}
	} else {
		windowSec := int64((24 * time.Hour).Seconds())
		if rangeKey == "7d" {
			windowSec = int64((7 * 24 * time.Hour).Seconds())
		}
		cutoff := nowUnix - windowSec
		windowStart = cutoff
		windowEnd = nowUnix
		windowSamples = make([]BatterySample, 0, len(allSamples))
		for _, s := range allSamples {
			if s.Timestamp >= cutoff {
				windowSamples = append(windowSamples, s)
			}
		}
	}

	// Calculate weighted discharge rate across discharging segments in windowSamples.
	var totalDropPct float64
	var totalDrainSec int64
	for i := 1; i < len(windowSamples); i++ {
		prev := windowSamples[i-1]
		cur := windowSamples[i]
		dt := cur.Timestamp - prev.Timestamp
		if dt <= 0 {
			continue
		}
		if !prev.Charging && !cur.Charging && cur.Level <= prev.Level {
			totalDropPct += float64(prev.Level - cur.Level)
			totalDrainSec += dt
		}
	}

	periodDeltaPct := 0
	if len(windowSamples) >= 2 {
		periodDeltaPct = windowSamples[len(windowSamples)-1].Level - windowSamples[0].Level
	}

	var avgDrainPerHour, avgDrainPerDay, estRemainingHours float64
	if totalDrainSec >= 4*3600 && totalDropPct >= 2 {
		avgDrainPerHour = math.Round((totalDropPct/(float64(totalDrainSec)/3600.0))*100) / 100
		avgDrainPerDay = math.Round((avgDrainPerHour*24.0)*10) / 10
		if avgDrainPerHour > 0 && tel.BatteryLevel > 0 {
			estRemainingHours = math.Round((float64(tel.BatteryLevel)/avgDrainPerHour)*10) / 10
		}
	}

	var sinceLastFullSec int64 = -1
	for i := len(allSamples) - 1; i >= 0; i-- {
		if allSamples[i].Level >= 98 {
			sinceLastFullSec = nowUnix - allSamples[i].Timestamp
			if sinceLastFullSec < 0 {
				sinceLastFullSec = 0
			}
			break
		}
	}

	// Derive the current session from existing samples, independently of the
	// chart range. A partial first session has no known plug-in time.
	var startAt, fullAt int64
	startLevel := -1
	if isTelemetryCharging(tel.BatteryStatus) {
		for i := len(allSamples) - 1; i >= 0 && allSamples[i].Charging; i-- {
			s := allSamples[i]
			startLevel = s.Level
			if s.Full {
				fullAt = s.Timestamp
			}
			if i > 0 && !allSamples[i-1].Charging {
				startAt = s.Timestamp
			}
		}
	}
	return BatteryHistoryResponse{
		CurrentStatus:      tel.BatteryStatus,
		CurrentMa:          tel.BatteryCurrentMa,
		CurrentVoltageMv:   tel.BatteryVoltageMv,
		CurrentTempValid:   tel.BatteryTempValid,
		ChargeStartAt:      startAt,
		ChargeStartLevel:   startLevel,
		ChargeFullAt:       fullAt,
		OK:                 true,
		Range:              rangeKey,
		CurrentLevel:       tel.BatteryLevel,
		CurrentCharging:    isTelemetryCharging(tel.BatteryStatus),
		CurrentTempC:       math.Round(tel.BatteryTempC*10) / 10,
		AvgDrainPerHour:    avgDrainPerHour,
		AvgDrainPerDay:     avgDrainPerDay,
		EstRemainingHours:  estRemainingHours,
		SinceLastFullSec:   sinceLastFullSec,
		WindowStart:        windowStart,
		WindowEnd:          windowEnd,
		HasChargeRecord:    hasChargeRecord,
		LastChargeAt:       lastChargeAt,
		LastChargeLevel:    lastChargeLevel,
		SinceLastChargeSec: sinceLastChargeSec,
		PeriodDeltaPct:     periodDeltaPct,
		PeriodDropPct:      int(math.Round(totalDropPct)),
		Samples:            windowSamples,
	}
}

func (a *App) handleBatteryHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	rangeKey := strings.TrimSpace(r.URL.Query().Get("range"))
	writeJSON(w, http.StatusOK, a.buildBatteryHistoryResponse(rangeKey, time.Now()))
}
