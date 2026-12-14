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
	if a.remotePage("next", .82, .52) == nil || got != "nextprev" {
		t.Fatal("unexpected tap")
	}
	a.boxCfg.BLETurnEnabled = false
	w = httptest.NewRecorder()
	a.handleBLETurn(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"tapOnly":true}`)))
	if w.Code != 200 || !loadBoxConfig(a.root).PageTapOnly {
		t.Fatal(w.Body)
	}
	a.remotePage("next", .82, .52)
	if got != "nextprevtap" {
		t.Fatal(got)
	}
}
