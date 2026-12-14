package main

import (
	"errors"
	"time"
)

var sendPageKey func(string) error

// Both transports use the same per-Kindle choice. Never retry a key as a tap.
func (a *App) remotePage(dir string, x, y float64) error {
	if sendPageKey != nil && bleSupported() && !a.getBoxConfig().PageTapOnly && isLegadoRunningFn() {
		return sendPageKey(dir)
	}
	return turnPageFn(dir, x, y)
}

func writePageKey(dir string, emit func([]rawLinuxInputEvent) error) error {
	var code uint16
	switch dir {
	case "prev":
		code = 104
	case "next":
		code = 109
	default:
		return errors.New("无效翻页方向")
	}
	frame := func(value int32) []rawLinuxInputEvent {
		return []rawLinuxInputEvent{{Type: linuxEvKeyType, Code: code, Value: value}, {}}
	}
	err := emit(frame(1))
	if err == nil {
		time.Sleep(75 * time.Millisecond)
	}
	release := emit(frame(0))
	if err != nil {
		return err
	}
	return release
}
