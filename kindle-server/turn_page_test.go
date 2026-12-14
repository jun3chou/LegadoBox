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
	down, up := buildTouchTapFrames(touchProtoMTB, true, true, false, 880, 750, 42)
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

	downA, upA := buildTouchTapFrames(touchProtoMTA, false, false, false, 100, 200, 1)
	if len(downA) != 5 || len(upA) != 3 {
		t.Fatalf("unexpected MT-A lens: down=%d up=%d", len(downA), len(upA))
	}
	downS, upS := buildTouchTapFrames(touchProtoSingle, false, true, false, 100, 200, 1)
	if len(downS) != 4 || len(upS) != 2 {
		t.Fatalf("unexpected single lens: down=%d up=%d", len(downS), len(upS))
	}
}

func makeInputBitMask(size int, bits ...int) []byte {
	buf := make([]byte, size)
	for _, b := range bits {
		if b >= 0 && b/8 < len(buf) {
			buf[b/8] |= 1 << uint(b%8)
		}
	}
	return buf
}

func TestClassifyTouchDevice(t *testing.T) {
	tests := []struct {
		name           string
		absBits        []byte
		keyBits        []byte
		wantOK         bool
		wantProto      TouchProtocol
		wantSlot       bool
		wantSingleXY   bool
		wantToolFinger bool
	}{
		{
			name:           "KO2/KO3/KPW4 MT-A with tracking ID and finger",
			absBits:        makeInputBitMask(8, int(linuxAbsMTPositionXCode), linuxAbsMTPositionYBt, linuxAbsMTTrackingBit),
			keyBits:        makeInputBitMask(96, linuxBtnTouchBit, linuxBtnToolFingerBit),
			wantOK:         true,
			wantProto:      touchProtoMTATracking,
			wantSlot:       false,
			wantSingleXY:   false,
			wantToolFinger: true,
		},
		{
			name:           "KO2/KO3/KPW4 MT-A with tracking ID without finger",
			absBits:        makeInputBitMask(8, int(linuxAbsMTPositionXCode), linuxAbsMTPositionYBt, linuxAbsMTTrackingBit, linuxAbsXBit, linuxAbsYBit),
			keyBits:        makeInputBitMask(96, linuxBtnTouchBit),
			wantOK:         true,
			wantProto:      touchProtoMTATracking,
			wantSlot:       false,
			wantSingleXY:   true,
			wantToolFinger: false,
		},
		{
			name:           "KT6/KPW5/KPW6 MT-B",
			absBits:        makeInputBitMask(8, linuxAbsMTSlotBit, int(linuxAbsMTPositionXCode), linuxAbsMTPositionYBt, linuxAbsMTTrackingBit),
			keyBits:        makeInputBitMask(96, linuxBtnTouchBit),
			wantOK:         true,
			wantProto:      touchProtoMTB,
			wantSlot:       true,
			wantSingleXY:   false,
			wantToolFinger: false,
		},
		{
			name:    "KO2/KO3 accelerometer rejected",
			absBits: makeInputBitMask(8, linuxAbsXBit, linuxAbsYBit, 2),
			keyBits: makeInputBitMask(96),
			wantOK:  false,
		},
		{
			name:    "KPW4 LTE proximity sensor rejected",
			absBits: makeInputBitMask(8, 25),
			keyBits: makeInputBitMask(96),
			wantOK:  false,
		},
		{
			name:    "Scribe stylus with rubber rejected",
			absBits: makeInputBitMask(8, int(linuxAbsMTPositionXCode), linuxAbsMTPositionYBt, linuxAbsMTTrackingBit),
			keyBits: makeInputBitMask(96, linuxBtnTouchBit, linuxBtnToolPenBit, linuxBtnToolRubberBit),
			wantOK:  false,
		},
		{
			name:    "Pen-only digitizer without finger rejected",
			absBits: makeInputBitMask(8, int(linuxAbsMTPositionXCode), linuxAbsMTPositionYBt, linuxAbsMTTrackingBit),
			keyBits: makeInputBitMask(96, linuxBtnTouchBit, linuxBtnToolPenBit),
			wantOK:  false,
		},
		{
			name:         "MT-A without tracking ID",
			absBits:      makeInputBitMask(8, int(linuxAbsMTPositionXCode), linuxAbsMTPositionYBt),
			keyBits:      makeInputBitMask(96, linuxBtnTouchBit),
			wantOK:       true,
			wantProto:    touchProtoMTA,
			wantSlot:     false,
			wantSingleXY: false,
		},
		{
			name:         "Single-touch ABS_X/ABS_Y",
			absBits:      makeInputBitMask(8, linuxAbsXBit, linuxAbsYBit),
			keyBits:      makeInputBitMask(96, linuxBtnTouchBit),
			wantOK:       true,
			wantProto:    touchProtoSingle,
			wantSlot:     false,
			wantSingleXY: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			proto, slot, singleXY, finger, ok := classifyTouchDevice(tc.absBits, tc.keyBits)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if proto != tc.wantProto || slot != tc.wantSlot || singleXY != tc.wantSingleXY || finger != tc.wantToolFinger {
				t.Fatalf("got (proto=%s, slot=%v, single=%v, finger=%v), want (proto=%s, slot=%v, single=%v, finger=%v)",
					proto, slot, singleXY, finger, tc.wantProto, tc.wantSlot, tc.wantSingleXY, tc.wantToolFinger)
			}
		})
	}
}

func TestBuildTouchTapFramesMTATracking(t *testing.T) {
	down, up := buildTouchTapFrames(touchProtoMTATracking, false, false, true, 500, 700, 7)
	// Down: TRACKING_ID(7), MT_X, MT_Y, SYN_MT_REPORT, BTN_TOUCH(1), BTN_TOOL_FINGER(1), SYN_REPORT
	if len(down) != 7 {
		t.Fatalf("down len=%d, want 7: %+v", len(down), down)
	}
	if down[0].Type != linuxEvAbsType || down[0].Code != linuxAbsMTTrackingID || down[0].Value != 7 {
		t.Fatalf("down[0]=%+v, want ABS_MT_TRACKING_ID=7", down[0])
	}
	if down[3].Type != linuxEvSynType || down[3].Code != linuxSynMTReportCode {
		t.Fatalf("down[3]=%+v, want SYN_MT_REPORT", down[3])
	}
	if down[4].Type != linuxEvKeyType || down[4].Code != linuxBtnTouchCode || down[4].Value != 1 {
		t.Fatalf("down[4]=%+v, want BTN_TOUCH=1", down[4])
	}
	if down[5].Type != linuxEvKeyType || down[5].Code != linuxBtnToolFingerCode || down[5].Value != 1 {
		t.Fatalf("down[5]=%+v, want BTN_TOOL_FINGER=1", down[5])
	}
	if down[6].Type != linuxEvSynType || down[6].Code != linuxSynReportCode {
		t.Fatalf("down[6]=%+v, want SYN_REPORT", down[6])
	}

	// Up: SYN_MT_REPORT, BTN_TOUCH(0), BTN_TOOL_FINGER(0), SYN_REPORT (NO ABS_MT_TRACKING_ID=-1, NO ABS_MT_SLOT)
	if len(up) != 4 {
		t.Fatalf("up len=%d, want 4: %+v", len(up), up)
	}
	if up[0].Type != linuxEvSynType || up[0].Code != linuxSynMTReportCode {
		t.Fatalf("up[0]=%+v, want SYN_MT_REPORT", up[0])
	}
	if up[1].Type != linuxEvKeyType || up[1].Code != linuxBtnTouchCode || up[1].Value != 0 {
		t.Fatalf("up[1]=%+v, want BTN_TOUCH=0", up[1])
	}
	if up[2].Type != linuxEvKeyType || up[2].Code != linuxBtnToolFingerCode || up[2].Value != 0 {
		t.Fatalf("up[2]=%+v, want BTN_TOOL_FINGER=0", up[2])
	}
	if up[3].Type != linuxEvSynType || up[3].Code != linuxSynReportCode {
		t.Fatalf("up[3]=%+v, want SYN_REPORT", up[3])
	}
	for _, ev := range up {
		if ev.Type == linuxEvAbsType && (ev.Code == linuxAbsMTTrackingID || ev.Code == linuxAbsMTSlotCode) {
			t.Fatalf("MT-A tracking up must not emit ABS_MT_TRACKING_ID or ABS_MT_SLOT, got %+v", ev)
		}
	}

	downNoFinger, upNoFinger := buildTouchTapFrames(touchProtoMTATracking, false, true, false, 500, 700, 8)
	if len(downNoFinger) != 8 || len(upNoFinger) != 3 {
		t.Fatalf("unexpected no-finger MT-A tracking lens: down=%d up=%d", len(downNoFinger), len(upNoFinger))
	}
}

func TestJitterTouchAbsX(t *testing.T) {
	r := TouchCoordRange{MinX: 0, MaxX: 1071, MinY: 0, MaxY: 1447}
	if got := jitterTouchAbsX(500, r, 2); got != 500 {
		t.Fatalf("even seq: got %d, want 500", got)
	}
	if got := jitterTouchAbsX(500, r, 1); got != 501 {
		t.Fatalf("odd seq: got %d, want 501", got)
	}
	if got := jitterTouchAbsX(1071, r, 3); got != 1070 {
		t.Fatalf("odd seq at MaxX: got %d, want 1070", got)
	}
	if got := jitterTouchAbsX(0, TouchCoordRange{MinX: 0, MaxX: 0}, 1); got != 0 {
		t.Fatalf("zero span: got %d, want 0", got)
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
