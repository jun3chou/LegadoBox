package main

import (
	"errors"
	"time"
)

const (
	pageKeyUp     = 104
	pageKeyDown   = 109
	pageKeyDevice = "kindle-input-pt"
)

var (
	sendPageKey func(string) error
	// Only discovery can return this, before any key event was attempted.
	errPageKeyUnavailable = errors.New("未找到可用的阅读器翻页键")
)

func (a *App) pageTapOnly() bool {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return a.boxCfg.PageTapOnly
}

// The reader's input device determines key support, independently of BLE.
func (a *App) remotePage(dir string, x, y float64) error {
	if sendPageKey != nil && !a.pageTapOnly() && isLegadoRunningFn() {
		// A failed press or release may already have turned the page.
		if err := sendPageKey(dir); err != errPageKeyUnavailable {
			return err
		}
	}
	return turnPageFn(dir, x, y)
}

func supportsPageKeys(name string, keyBits []byte) bool {
	return name == pageKeyDevice && hasInputBit(keyBits, pageKeyUp) && hasInputBit(keyBits, pageKeyDown)
}

func writePageKey(dir string, emit func([]rawLinuxInputEvent) error) error {
	var code uint16
	switch dir {
	case "prev":
		code = pageKeyUp
	case "next":
		code = pageKeyDown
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
