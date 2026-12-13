package main

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalizeTurnPageRatios(t *testing.T) {
	dir, xr, yr, err := normalizeTurnPageRatios(TurnPageRequest{Direction: "NEXT"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "next" || xr != 0.82 || yr != 0.52 {
		t.Fatalf("got (%s, %.2f, %.2f), want (next, 0.82, 0.52)", dir, xr, yr)
	}

	dir, xr, yr, err = normalizeTurnPageRatios(TurnPageRequest{Direction: "prev", InvertX: true})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "prev" || xr < 0.819 || xr > 0.821 || yr != 0.52 {
		t.Fatalf("got (%s, %.4f, %.2f), want (prev, 0.82, 0.52)", dir, xr, yr)
	}

	cx, cy := 0.01, 0.99
	dir, xr, yr, err = normalizeTurnPageRatios(TurnPageRequest{
		Direction: "prev",
		XRatio:    &cx,
		YRatio:    &cy,
		SwapXY:    true,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "prev" || xr != 0.95 || yr != 0.05 {
		t.Fatalf("got (%s, %.2f, %.2f), want clamped swapped (prev, 0.95, 0.05)", dir, xr, yr)
	}

	if _, _, _, err := normalizeTurnPageRatios(TurnPageRequest{Direction: "jump"}); err == nil {
		t.Fatalf("expected error for invalid direction")
	}
}

func TestComputeTouchAbsCoord(t *testing.T) {
	r := TouchCoordRange{MinX: 0, MaxX: 1071, MinY: 0, MaxY: 1447}
	x, y := computeTouchAbsCoord(0.18, 0.52, r)
	if x < 190 || x > 196 || y < 750 || y > 755 {
		t.Fatalf("unexpected coords (%d, %d)", x, y)
	}

	rOff := TouchCoordRange{MinX: 100, MaxX: 1100, MinY: 200, MaxY: 1200}
	x2, y2 := computeTouchAbsCoord(0.5, 0.25, rOff)
	if x2 != 600 || y2 != 450 {
		t.Fatalf("got (%d, %d), want (600, 450)", x2, y2)
	}
}

func TestBuildTouchTapFramesAndEncode(t *testing.T) {
	down, up := buildTouchTapFrames(touchProtoMTB, true, true, 880, 750, 42)
	if len(down) != 8 || len(up) != 4 {
		t.Fatalf("unexpected MT-B frame lens: down=%d up=%d", len(down), len(up))
	}
	if down[len(down)-1].Type != linuxEvSynType || down[len(down)-1].Code != linuxSynReportCode {
		t.Fatalf("MT-B down must end with SYN_REPORT")
	}
	if up[1].Code != linuxAbsMTTrackingID || up[1].Value != -1 {
		t.Fatalf("MT-B up must release tracking ID (-1), got %+v", up[1])
	}

	raw32 := encodeLinuxInputEvents(down, 4, 1700000000, 123456)
	if len(raw32) != len(down)*16 {
		t.Fatalf("32-bit encoded size=%d, want %d", len(raw32), len(down)*16)
	}
	if gotSec := binary.LittleEndian.Uint32(raw32[0:4]); gotSec != 1700000000 {
		t.Fatalf("32-bit sec=%d, want 1700000000", gotSec)
	}
	if gotType := binary.LittleEndian.Uint16(raw32[8:10]); gotType != linuxEvAbsType {
		t.Fatalf("32-bit evType=%d, want EV_ABS", gotType)
	}

	raw64 := encodeLinuxInputEvents(up, 8, 1700000001, 654321)
	if len(raw64) != len(up)*24 {
		t.Fatalf("64-bit encoded size=%d, want %d", len(raw64), len(up)*24)
	}
	if gotVal := int32(binary.LittleEndian.Uint32(raw64[24+20 : 24+24])); gotVal != -1 {
		t.Fatalf("64-bit tracking release value=%d, want -1", gotVal)
	}

	downA, upA := buildTouchTapFrames(touchProtoMTA, false, false, 100, 200, 1)
	if len(downA) != 5 || len(upA) != 3 {
		t.Fatalf("unexpected MT-A lens: down=%d up=%d", len(downA), len(upA))
	}
	downS, upS := buildTouchTapFrames(touchProtoSingle, false, true, 100, 200, 1)
	if len(downS) != 4 || len(upS) != 2 {
		t.Fatalf("unexpected single lens: down=%d up=%d", len(downS), len(upS))
	}
}

func TestHandleDeviceTurnPage(t *testing.T) {
	dir := t.TempDir()
	app := newTestAppNoPin(dir, 9527, "manual", "Kindle", time.Hour)

	origTurn := turnPageFn
	t.Cleanup(func() { turnPageFn = origTurn })

	var calls int
	var gotDir string
	var gotX, gotY float64
	turnPageFn = func(d string, xr, yr float64) error {
		calls++
		gotDir = d
		gotX = xr
		gotY = yr
		return nil
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/device/turn-page", app.handleDeviceTurnPage)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. Valid next with custom xRatio + invertX
	resp, err := http.Post(ts.URL+"/api/device/turn-page", "application/json",
		strings.NewReader(`{"direction":"next","xRatio":0.80,"yRatio":0.50,"invertX":true}`))
	if err != nil {
		t.Fatalf("POST next: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST next status=%d, want 200", resp.StatusCode)
	}
	if calls != 1 || gotDir != "next" || gotX < 0.199 || gotX > 0.201 || gotY != 0.50 {
		t.Fatalf("unexpected turn call: calls=%d dir=%s x=%.3f y=%.3f", calls, gotDir, gotX, gotY)
	}

	// 2. Sleeping state returns 409 and does NOT invoke turnPageFn
	app.sleeping.Store(true)
	respSleep, err := http.Post(ts.URL+"/api/device/turn-page", "application/json",
		strings.NewReader(`{"direction":"prev"}`))
	if err != nil {
		t.Fatalf("POST while sleeping: %v", err)
	}
	defer respSleep.Body.Close()
	if respSleep.StatusCode != http.StatusConflict {
		t.Fatalf("sleeping status=%d, want 409", respSleep.StatusCode)
	}
	var sleepBody map[string]any
	if err := json.NewDecoder(respSleep.Body).Decode(&sleepBody); err != nil {
		t.Fatalf("decode sleeping body: %v", err)
	}
	if sleepBody["sleeping"] != true {
		t.Fatalf("expected sleeping=true, got %v", sleepBody)
	}
	if calls != 1 {
		t.Fatalf("turnPageFn must not be called while sleeping, calls=%d", calls)
	}
	app.sleeping.Store(false)

	// 3. Invalid direction -> 400
	respBad, err := http.Post(ts.URL+"/api/device/turn-page", "application/json",
		strings.NewReader(`{"direction":"sideways"}`))
	if err != nil {
		t.Fatalf("POST bad dir: %v", err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad dir status=%d, want 400", respBad.StatusCode)
	}

	// 4. GET -> 405
	respGet, err := http.Get(ts.URL + "/api/device/turn-page")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	respGet.Body.Close()
	if respGet.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET status=%d, want 405", respGet.StatusCode)
	}
}
