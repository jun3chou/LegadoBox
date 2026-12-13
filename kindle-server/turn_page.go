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
	touchProtoMTA
	touchProtoSingle
)

const (
	linuxEvSynType        uint16 = 0
	linuxSynReportCode    uint16 = 0
	linuxSynMTReportCode  uint16 = 2
	linuxAbsXCode         uint16 = 0
	linuxAbsYCode         uint16 = 1
	linuxAbsMTSlotCode    uint16 = 47
	linuxAbsMTPositionXCode uint16 = 53
	linuxAbsMTPositionYCode uint16 = 54
	linuxAbsMTTrackingID  uint16 = 57
	linuxAbsMTSlotBit     int    = 47
	linuxAbsMTPositionYBt int    = 54
	linuxAbsMTTrackingBit int    = 57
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

func buildTouchTapFrames(proto TouchProtocol, hasMTSlot, hasSingleXY bool, absX, absY, trackingID int32) (down, up []rawLinuxInputEvent) {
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
	case touchProtoMTA:
		down = []rawLinuxInputEvent{
			{Type: linuxEvAbsType, Code: linuxAbsMTPositionXCode, Value: absX},
			{Type: linuxEvAbsType, Code: linuxAbsMTPositionYCode, Value: absY},
			{Type: linuxEvSynType, Code: linuxSynMTReportCode, Value: 0},
			{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 1},
			{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0},
		}
		up = []rawLinuxInputEvent{
			{Type: linuxEvSynType, Code: linuxSynMTReportCode, Value: 0},
			{Type: linuxEvKeyType, Code: linuxBtnTouchCode, Value: 0},
			{Type: linuxEvSynType, Code: linuxSynReportCode, Value: 0},
		}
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
