package main

import "time"

// BLE HID input: report ID 1 + eight keyboard bytes + two consumer bytes.
// Ignore held keys and require an actual release. A new session never replays a key.
type bleKeys struct {
	held bool
	last time.Time
}

func (k *bleKeys) page(frame []byte, now time.Time) string {
	if len(frame) != 11 || frame[0] != 1 {
		return ""
	}
	if frame[1] != 0 || frame[2] != 0 {
		return ""
	}
	for _, b := range frame[4:] {
		if b != 0 {
			return ""
		}
	}
	key := frame[3]
	if key == 0 {
		k.held = false
		return ""
	}
	if k.held || (key != 0x4b && key != 0x4e) {
		return ""
	}
	k.held = true
	if now.Sub(k.last) < 220*time.Millisecond {
		return ""
	}
	k.last = now
	if key == 0x4e {
		return "next"
	}
	return "prev"
}
