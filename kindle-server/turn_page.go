package main

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
)

type TurnPageRequest struct {
	Direction string   `json:"direction"`
	XRatio    *float64 `json:"xRatio,omitempty"`
	YRatio    *float64 `json:"yRatio,omitempty"`
	InvertX   bool     `json:"invertX,omitempty"`
	SwapXY    bool     `json:"swapXY,omitempty"`
}

type TouchCoordRange struct {
	MinX int32
	MaxX int32
	MinY int32
	MaxY int32
}

type TouchProtocol int

const (
	touchProtoMTB TouchProtocol = iota
	touchProtoMTATracking
	touchProtoMTA
	touchProtoSingle
)

func (p TouchProtocol) String() string {
	switch p {
	case touchProtoMTB:
		return "mt-b"
	case touchProtoMTATracking:
		return "mt-a-tracking"
	case touchProtoMTA:
		return "mt-a"
	case touchProtoSingle:
		return "single"
	default:
		return "unknown"
	}
}

const (
	linuxEvSynType          uint16 = 0
	linuxSynReportCode      uint16 = 0
	linuxSynMTReportCode    uint16 = 2
	linuxAbsXCode           uint16 = 0
	linuxAbsYCode           uint16 = 1
	linuxAbsMTSlotCode      uint16 = 47
	linuxAbsMTPositionXCode uint16 = 53
	linuxAbsMTPositionYCode uint16 = 54
	linuxAbsMTTrackingID    uint16 = 57
	linuxAbsMTSlotBit       int    = 47
	linuxAbsMTPositionYBt   int    = 54
	linuxAbsMTTrackingBit   int    = 57
	linuxBtnToolPenBit      int    = 320
	linuxBtnToolRubberBit   int    = 321
	linuxBtnToolFingerBit   int    = 325
	linuxBtnToolFingerCode  uint16 = 325
	linuxBtnTouchBit        int    = 330
)

type rawLinuxInputEvent struct {
	Type  uint16
	Code  uint16
	Value int32
}

func clampRatio(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0.5
	}
	if v < 0.05 {
		return 0.05
	}
	if v > 0.95 {
		return 0.95
	}
	return v
}

func normalizeTurnPageRatios(req TurnPageRequest) (dir string, xRatio, yRatio float64, err error) {
	d := strings.ToLower(strings.TrimSpace(req.Direction))
	switch d {
	case "next":
		xRatio = 0.82
	case "prev":
		xRatio = 0.18
	default:
		return "", 0, 0, errors.New("direction 仅支持 next 或 prev")
	}
	yRatio = 0.52
	if req.XRatio != nil {
		xRatio = clampRatio(*req.XRatio)
	}
	if req.YRatio != nil {
		yRatio = clampRatio(*req.YRatio)
	}
	if req.InvertX {
		xRatio = clampRatio(1.0 - xRatio)
	}
	if req.SwapXY {
		xRatio, yRatio = yRatio, xRatio
	}
	return d, xRatio, yRatio, nil
}

func computeTouchAbsCoord(xRatio, yRatio float64, r TouchCoordRange) (int32, int32) {
	spanX := r.MaxX - r.MinX
	if spanX < 0 {
		spanX = 0
	}
	spanY := r.MaxY - r.MinY
	if spanY < 0 {
		spanY = 0
	}
	x := r.MinX + int32(math.Round(xRatio*float64(spanX)))
	y := r.MinY + int32(math.Round(yRatio*float64(spanY)))
	if x < r.MinX {
		x = r.MinX
	} else if x > r.MaxX {
		x = r.MaxX
	}
	if y < r.MinY {
		y = r.MinY
	} else if y > r.MaxY {
		y = r.MaxY
	}
	return x, y
}

func hasInputBit(bits []byte, bit int) bool {
	if bit < 0 {
		return false
	}
	byteIdx := bit / 8
	if byteIdx >= len(bits) {
		return false
	}
	return (bits[byteIdx] & (1 << uint(bit%8))) != 0
}

func classifyTouchDevice(absBits, keyBits []byte) (proto TouchProtocol, hasSlot, hasSingleXY, hasBtnToolFinger, ok bool) {
	hasSlot = hasInputBit(absBits, linuxAbsMTSlotBit)
	hasMTXY := hasInputBit(absBits, int(linuxAbsMTPositionXCode)) && hasInputBit(absBits, linuxAbsMTPositionYBt)
	hasTracking := hasInputBit(absBits, linuxAbsMTTrackingBit)
	hasSingleXY = hasInputBit(absBits, linuxAbsXBit) && hasInputBit(absBits, linuxAbsYBit)

	hasBtnToolPen := hasInputBit(keyBits, linuxBtnToolPenBit)
	hasBtnToolRubber := hasInputBit(keyBits, linuxBtnToolRubberBit)
	hasBtnToolFinger = hasInputBit(keyBits, linuxBtnToolFingerBit)
	hasBtnTouch := hasInputBit(keyBits, linuxBtnTouchBit)

	if hasBtnToolRubber {
		return 0, false, false, false, false
	}
	isMTATracking := !hasSlot && hasTracking && hasMTXY && hasBtnTouch
	if hasBtnToolPen && !(isMTATracking && hasBtnToolFinger) {
		return 0, false, false, false, false
	}

	switch {
	case hasSlot && hasTracking && hasMTXY:
		return touchProtoMTB, hasSlot, hasSingleXY, hasBtnToolFinger, true
	case isMTATracking:
		return touchProtoMTATracking, hasSlot, hasSingleXY, hasBtnToolFinger, true
	case !hasTracking && hasMTXY && hasBtnTouch:
		return touchProtoMTA, hasSlot, hasSingleXY, hasBtnToolFinger, true
	case !hasTracking && hasSingleXY && hasBtnTouch:
		return touchProtoSingle, hasSlot, hasSingleXY, hasBtnToolFinger, true
	default:
		return 0, false, false, false, false
	}
}

func jitterTouchAbsX(absX int32, r TouchCoordRange, seq int32) int32 {
	if (seq&1) == 0 || r.MaxX <= r.MinX {
		return absX
	}
	if absX >= r.MaxX {
		return absX - 1
	}
	return absX + 1
}

func buildTouchTapFrames(proto TouchProtocol, hasMTSlot, hasSingleXY, hasBtnToolFinger bool, absX, absY, trackingID int32) (down, up []rawLinuxInputEvent) {
	switch proto {
	case touchProtoMTB:
		if hasMTSlot {
			down = append(down, rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsMTSlotCode, Value: 0})
		}
		down = append(down,
			rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsMTTrackingID, Value: trackingID},
			rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsMTPositionXCode, Value: absX},
			rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsMTPositionYCode, Value: absY},
		)
		if hasSingleXY {
			down = append(down,
				rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsXCode, Value: absX},
				rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsYCode, Value: absY},
			)
		}
		down = append(down,
			rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 1},
			rawLinuxInputEvent{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0},
		)

		if hasMTSlot {
			up = append(up, rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsMTSlotCode, Value: 0})
		}
		up = append(up,
			rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsMTTrackingID, Value: -1},
			rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 0},
			rawLinuxInputEvent{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0},
		)
	case touchProtoMTATracking:
		down = []rawLinuxInputEvent{
			{Type: linuxEvAbsType, Code: linuxAbsMTTrackingID, Value: trackingID},
			{Type: linuxEvAbsType, Code: linuxAbsMTPositionXCode, Value: absX},
			{Type: linuxEvAbsType, Code: linuxAbsMTPositionYCode, Value: absY},
			{Type: linuxEvSynType, Code: linuxSynMTReportCode, Value: 0},
		}
		if hasSingleXY {
			down = append(down,
				rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsXCode, Value: absX},
				rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsYCode, Value: absY},
			)
		}
		down = append(down, rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 1})
		if hasBtnToolFinger {
			down = append(down, rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnToolFingerCode, Value: 1})
		}
		down = append(down, rawLinuxInputEvent{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0})

		up = []rawLinuxInputEvent{
			{Type: linuxEvSynType, Code: linuxSynMTReportCode, Value: 0},
			{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 0},
		}
		if hasBtnToolFinger {
			up = append(up, rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnToolFingerCode, Value: 0})
		}
		up = append(up, rawLinuxInputEvent{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0})
	case touchProtoMTA:
		down = []rawLinuxInputEvent{
			{Type: linuxEvAbsType, Code: linuxAbsMTPositionXCode, Value: absX},
			{Type: linuxEvAbsType, Code: linuxAbsMTPositionYCode, Value: absY},
			{Type: linuxEvSynType, Code: linuxSynMTReportCode, Value: 0},
		}
		if hasSingleXY {
			down = append(down,
				rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsXCode, Value: absX},
				rawLinuxInputEvent{Type: linuxEvAbsType, Code: linuxAbsYCode, Value: absY},
			)
		}
		down = append(down, rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 1})
		if hasBtnToolFinger {
			down = append(down, rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnToolFingerCode, Value: 1})
		}
		down = append(down, rawLinuxInputEvent{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0})

		up = []rawLinuxInputEvent{
			{Type: linuxEvSynType, Code: linuxSynMTReportCode, Value: 0},
			{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 0},
		}
		if hasBtnToolFinger {
			up = append(up, rawLinuxInputEvent{Type: linuxEvKeyType, Code: linuxBtnToolFingerCode, Value: 0})
		}
		up = append(up, rawLinuxInputEvent{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0})
	default:
		down = []rawLinuxInputEvent{
			{Type: linuxEvAbsType, Code: linuxAbsXCode, Value: absX},
			{Type: linuxEvAbsType, Code: linuxAbsYCode, Value: absY},
			{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 1},
			{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0},
		}
		up = []rawLinuxInputEvent{
			{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 0},
			{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0},
		}
	}
	return down, up
}

func encodeLinuxInputEvents(events []rawLinuxInputEvent, ptrSize int, sec, usec int64) []byte {
	if ptrSize != 4 {
		ptrSize = 8
	}
	typeOff := ptrSize * 2
	recSize := typeOff + 8
	buf := make([]byte, recSize*len(events))
	for i, ev := range events {
		off := i * recSize
		if ptrSize == 4 {
			binary.LittleEndian.PutUint32(buf[off:off+4], uint32(sec))
			binary.LittleEndian.PutUint32(buf[off+4:off+8], uint32(usec))
		} else {
			binary.LittleEndian.PutUint64(buf[off:off+8], uint64(sec))
			binary.LittleEndian.PutUint64(buf[off+8:off+16], uint64(usec))
		}
		binary.LittleEndian.PutUint16(buf[off+typeOff:off+typeOff+2], ev.Type)
		binary.LittleEndian.PutUint16(buf[off+typeOff+2:off+typeOff+4], ev.Code)
		binary.LittleEndian.PutUint32(buf[off+typeOff+4:off+typeOff+8], uint32(ev.Value))
	}
	return buf
}
