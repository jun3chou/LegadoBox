package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPageKeyFrames(t *testing.T) {
	for dir, key := range map[string]uint16{"next": 109, "prev": 104} {
		calls := 0
		err := writePageKey(dir, func(f []rawLinuxInputEvent) error {
			if len(f) != 2 || f[0].Type != 1 || f[0].Code != key || f[0].Value != int32(1-calls) || f[1] != (rawLinuxInputEvent{}) {
				t.Fatal(f)
			}
			calls++
			return nil
		})
		if err != nil || calls != 2 {
			t.Fatal(err, calls)
		}
	}
}
func TestPageKeyRoutes(t *testing.T) {
	oldKey, oldTap, model, reader, power := sendPageKey, turnPageFn, bleSupported, isLegadoRunningFn, blePowerActive
	defer func() {
		sendPageKey, turnPageFn, bleSupported, isLegadoRunningFn, blePowerActive = oldKey, oldTap, model, reader, power
	}()
	a := newTestAppNoPin(t.TempDir(), 0, "manual", "KT6", time.Minute)
	bleSupported = func() bool { return true }
	isLegadoRunningFn = func() bool { return true }
	blePowerActive = func(context.Context) bool { return true }
	var got string
	turnPageFn = func(string, float64, float64) error { got += "tap"; return nil }
	sendPageKey = func(d string) error { got += d; return nil }
	w := httptest.NewRecorder()
	a.handleDeviceTurnPage(w, httptest.NewRequest("POST", "/api/device/turn-page", strings.NewReader(`{"direction":"next"}`)))
	if w.Code != 200 || got != "next" {
		t.Fatal(w.Code, got)
	}
	a.boxCfg.BLETurnEnabled = true
	a.blePage(context.Background(), "prev")
	if got != "nextprev" {
		t.Fatal(got)
	}
	sendPageKey = func(d string) error { return errors.New("failed") }
	if a.remotePage("next", .82, .52, false) == nil || got != "nextprev" {
		t.Fatal("unexpected tap")
	}
	a.boxCfg.BLETurnEnabled = false
	w = httptest.NewRecorder()
	a.handleBLETurn(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"tapOnly":true}`)))
	if w.Code != 200 || !loadBoxConfig(a.root).PageTapOnly {
		t.Fatal(w.Body)
	}
	a.remotePage("next", .82, .52, false)
	if got != "nextprevtap" {
		t.Fatal(got)
	}
}

func TestPageKeyWiFiWithoutBLE(t *testing.T) {
	oldKey, oldTap, model, reader := sendPageKey, turnPageFn, bleSupported, isLegadoRunningFn
	defer func() {
		sendPageKey, turnPageFn, bleSupported, isLegadoRunningFn = oldKey, oldTap, model, reader
	}()
	bleSupported = func() bool { return false }
	a := newTestAppNoPin(t.TempDir(), 0, "manual", "KPW6", time.Minute)
	defer a.triggerShutdown()
	mux := a.routes()
	post := func(path, body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/device/"+path, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", path, body, w.Code, want, w.Body)
		}
	}
	running := true
	isLegadoRunningFn = func() bool { return running }
	var calls []string
	sendPageKey = func(d string) error { calls = append(calls, "key:"+d); return nil }
	turnPageFn = func(d string, x, y float64) error {
		calls = append(calls, "tap:"+d)
		return nil
	}
	check := func(want string) {
		t.Helper()
		if got := strings.Join(calls, ","); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		calls = nil
	}

	const next = `{"direction":"next","xRatio":0.82,"yRatio":0.52}`
	post("turn-page", next, 200)
	post("turn-page", `{"direction":"prev","invertX":true,"swapXY":true}`, 200)
	check("key:next,key:prev")
	post("ble-turn", `{"tapOnly":true}`, 200)
	if !loadBoxConfig(a.root).PageTapOnly || a.bleStatus().Supported || a.bleEnabled() {
		t.Fatal("tap preference must persist without enabling BLE")
	}
	post("turn-page", next, 200)
	check("tap:next")
	post("ble-turn", `{"tapOnly":false}`, 200)
	post("ble-turn", `{"enabled":true}`, 400)
	post("turn-page", next, 200)
	check("key:next")
	running = false
	post("turn-page", next, 200)
	check("tap:next")
	running = true
	a.sleeping.Store(true)
	post("turn-page", next, 409)
	check("")
}

func TestPageKeyFallbackBeforeWriteOnly(t *testing.T) {
	oldKey, oldTap, reader := sendPageKey, turnPageFn, isLegadoRunningFn
	defer func() { sendPageKey, turnPageFn, isLegadoRunningFn = oldKey, oldTap, reader }()
	isLegadoRunningFn = func() bool { return true }
	a := newTestAppNoPin(t.TempDir(), 0, "manual", "KPW6", time.Minute)
	defer a.triggerShutdown()

	taps := 0
	turnPageFn = func(dir string, x, y float64) error {
		taps++
		if dir != "next" || x != .52 || y != .26 {
			t.Fatalf("lost calibrated coordinates: %s %v %v", dir, x, y)
		}
		return nil
	}
	sendPageKey = func(string) error { return errPageKeyUnavailable }
	w := httptest.NewRecorder()
	a.handleDeviceTurnPage(w, httptest.NewRequest("POST", "/api/device/turn-page",
		strings.NewReader(`{"direction":"next","xRatio":0.74,"yRatio":0.52,"swapXY":true,"invertX":true}`)))
	if w.Code != 200 || taps != 1 {
		t.Fatalf("missing input: status=%d taps=%d", w.Code, taps)
	}

	for _, failAt := range []int{1, 2} {
		writes := 0
		writeErr := errors.New("write failed")
		sendPageKey = func(dir string) error {
			return writePageKey(dir, func(events []rawLinuxInputEvent) error {
				writes++
				if writes == failAt {
					return writeErr
				}
				return nil
			})
		}
		if err := a.remotePage("next", .52, .26, true); err != writeErr || writes != 2 || taps != 1 {
			t.Fatalf("failure at frame %d: err=%v writes=%d taps=%d", failAt, err, writes, taps)
		}
	}
}
