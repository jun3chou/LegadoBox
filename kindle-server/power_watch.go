package main

import "strings"

type powerEventKind int

const (
	powerEventSleep powerEventKind = iota + 1
	powerEventWake
)

var startPowerEventWatcherFn = platformStartPowerEventWatcher

func parsePowerEventLine(line string) (powerEventKind, bool) {
	low := strings.ToLower(strings.TrimSpace(line))
	if low == "" {
		return 0, false
	}
	if strings.Contains(low, "goingtoscreensaver") || strings.Contains(low, "readytosuspend") {
		return powerEventSleep, true
	}
	if strings.Contains(low, "outofscreensaver") {
		return powerEventWake, true
	}
	return 0, false
}
