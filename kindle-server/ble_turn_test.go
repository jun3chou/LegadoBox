package main

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBLEActivation(t *testing.T) {
	supported, listen := bleSupported, listenBLE
	defer func() { bleSupported, listenBLE = supported, listen }()
	a := newTestAppNoPin(t.TempDir(), 0, "daemon", "KT6", 0)
	ch := make(chan string, 10)
	listenBLE = func(ctx context.Context, send func(string)) error {
		ch <- "start"
		<-ctx.Done()
		ch <- "stop"
		return nil
	}
	call := func(body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/device/ble-turn", strings.NewReader(body))
		rec := httptest.NewRecorder()
		a.routes().ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
	}
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-ch:
			if got != want {
				t.Fatalf("want %s got %s", want, got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timeout: " + want)
		}
	}
	const on = `{"enabled":true}`
	const off = `{"enabled":false}`
	bleSupported = func() bool { return false }
	call(on, 400)
	bleSupported = func() bool { return true }
	for _, invalid := range []string{"{}", "bad", on + off, `{"enabled":null}`} {
		call(invalid, 400)
	}
	if a.bleEnabled() || a.bleStatus().Listening {
		t.Fatal("unexpected default")
	}
	call(on, 200)
	expect("start")
	if !loadBoxConfig(a.root).BLETurnEnabled {
		t.Fatal("not persisted")
	}
	call(on, 200)
	a.setDeviceSleeping(true)
	expect("stop")
	if a.bleStatus().Listening {
		t.Fatal("active during sleep")
	}
	call(on, 200)
	a.setDeviceSleeping(false)
	expect("start")
	call(off, 200)
	expect("stop")
	if a.bleStatus().Listening || loadBoxConfig(a.root).BLETurnEnabled {
		t.Fatal("still active")
	}
	call(on, 200)
	expect("start")
	a.triggerShutdown()
	expect("stop")
	<-a.bleTurn.done
	if len(ch) != 0 {
		t.Fatal("extra lifecycle events")
	}
}

func TestBLEReaderOnly(t *testing.T) {
	power, reader, tap := blePowerActive, isLegadoRunningFn, turnPageFn
	defer func() { blePowerActive, isLegadoRunningFn, turnPageFn = power, reader, tap }()
	a := newTestAppNoPin(t.TempDir(), 0, "daemon", "KT6", 0)
	active, running := true, true
	var got []string
	blePowerActive = func(context.Context) bool { return active }
	isLegadoRunningFn = func() bool { return running }
	turnPageFn = func(dir string, x, y float64) error {
		if y != .52 || (dir == "prev" && x != .18) || (dir == "next" && x != .82) {
			t.Fatal("tap position")
		}
		got = append(got, dir)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.blePage(ctx, "prev")
	a.boxCfg.BLETurnEnabled = true
	a.sleeping.Store(true)
	a.blePage(ctx, "next")
	a.sleeping.Store(false)
	active = false
	a.blePage(ctx, "prev")
	active, running = true, false
	a.blePage(ctx, "next")
	running = true
	a.deviceCtrlMu.Lock()
	a.blePage(ctx, "next")
	a.deviceCtrlMu.Unlock()
	a.blePage(ctx, "other")
	if len(got) != 0 {
		t.Fatal("unexpected touch")
	}
	var k bleKeys
	now := time.Now()
	for i, key := range []byte{78, 0, 78, 0, 75, 0, 75, 0} {
		dir := k.page([]byte{1, 0, 0, key, 0, 0, 0, 0, 0, 0, 0}, now.Add(time.Duration(i)*time.Second))
		if dir != "" {
			a.blePage(ctx, dir)
		}
	}
	cancel()
	a.blePage(ctx, "prev")
	if !reflect.DeepEqual(got, []string{"next", "next", "prev", "prev"}) {
		t.Fatal(got)
	}
}

func TestBLERequiresAuth(t *testing.T) {
	a := NewApp(t.TempDir(), 0, "daemon", "KT6", 0)
	_, _ = a.setRequirePin(true, false)
	defer a.cleanupAuthFiles()
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest(method, "/api/device/ble-turn", strings.NewReader(`{"enabled":true}`)))
		if w.Code != 401 || a.bleEnabled() {
			t.Fatalf("%s status=%d", method, w.Code)
		}
	}
}
