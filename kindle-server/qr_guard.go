package main

import (
	"strconv"
	"strings"
	"time"
)

const (
	linuxEvAbsBit         = 3  // EV_ABS
	linuxAbsXBit          = 0  // ABS_X
	linuxAbsYBit          = 1  // ABS_Y
	linuxAbsMTPositionX   = 53 // ABS_MT_POSITION_X
	linuxEvKeyType        = 1  // EV_KEY
	linuxEvAbsType        = 3  // EV_ABS
	linuxBtnTouchCode     = 330
)

type qrGuardOpts struct {
	WaitStable    time.Duration
	InitialWait   time.Duration
	StableChecks  int
	StablePoll    time.Duration
	GuardDuration time.Duration
	GuardPoll     time.Duration
	HealSettle    time.Duration
	PostDrawDelay time.Duration
	MaxHeals      int
}

type qrGuardDeps struct {
	Sleep       func(time.Duration)
	Now         func() time.Time
	HashFull    func() (uint64, bool)
	HashRect    func() (uint64, bool)
	Draw        func()
	DrainTouch  func()
	HasTouch    func() bool
	StillActive func() bool
}

type qrGuardStats struct {
	Draws           int
	Heals           int
	AbortedByTouch  bool
	AbortedInactive bool
	UsedFallback    bool
}

func defaultQRGuardOpts(waitStable, guardDur time.Duration) qrGuardOpts {
	return qrGuardOpts{
		WaitStable:    waitStable,
		InitialWait:   550 * time.Millisecond,
		StableChecks:  3,
		StablePoll:    150 * time.Millisecond,
		GuardDuration: guardDur,
		GuardPoll:     200 * time.Millisecond,
		HealSettle:    200 * time.Millisecond,
		PostDrawDelay: 120 * time.Millisecond,
		MaxHeals:      8,
	}
}

func hasSysfsBit(mask string, bit int) bool {
	if bit < 0 {
		return false
	}
	words := strings.Fields(strings.TrimSpace(mask))
	if len(words) == 0 {
		return false
	}
	wordBits := 32
	for _, w := range words {
		if len(w) > 8 {
			wordBits = 64
			break
		}
	}
	wordIdxFromRight := bit / wordBits
	bitInWord := bit % wordBits
	idx := len(words) - 1 - wordIdxFromRight
	if idx < 0 || idx >= len(words) {
		return false
	}
	val, err := strconv.ParseUint(words[idx], 16, 64)
	if err != nil {
		return false
	}
	return (val & (1 << uint(bitInWord))) != 0
}

// isTouchCapabilities reports whether Linux input sysfs ev/abs masks describe a touchscreen.
func isTouchCapabilities(evHex, absHex string) bool {
	if !hasSysfsBit(evHex, linuxEvAbsBit) {
		return false
	}
	if hasSysfsBit(absHex, linuxAbsMTPositionX) {
		return true
	}
	return hasSysfsBit(absHex, linuxAbsXBit) && hasSysfsBit(absHex, linuxAbsYBit)
}

func runQRGuard(opts qrGuardOpts, deps qrGuardDeps) qrGuardStats {
	if deps.Sleep == nil {
		deps.Sleep = time.Sleep
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.StillActive == nil {
		deps.StillActive = func() bool { return true }
	}
	if deps.DrainTouch == nil {
		deps.DrainTouch = func() {}
	}
	if deps.HasTouch == nil {
		deps.HasTouch = func() bool { return false }
	}
	if deps.HashFull == nil {
		deps.HashFull = func() (uint64, bool) { return 0, false }
	}
	if deps.HashRect == nil {
		deps.HashRect = func() (uint64, bool) { return 0, false }
	}
	if opts.StableChecks <= 0 {
		opts.StableChecks = 3
	}
	if opts.StablePoll <= 0 {
		opts.StablePoll = 150 * time.Millisecond
	}
	if opts.GuardPoll <= 0 {
		opts.GuardPoll = 200 * time.Millisecond
	}
	if opts.MaxHeals <= 0 {
		opts.MaxHeals = 8
	}

	var stats qrGuardStats
	if !deps.StillActive() {
		stats.AbortedInactive = true
		return stats
	}

	if opts.WaitStable > 0 {
		waitDeadline := deps.Now().Add(opts.WaitStable)
		initSleep := opts.InitialWait
		if initSleep > opts.WaitStable {
			initSleep = opts.WaitStable
		}
		if initSleep > 0 {
			deps.Sleep(initSleep)
			if !deps.StillActive() {
				stats.AbortedInactive = true
				return stats
			}
		}

		var lastHash uint64
		var hasLast bool
		sameCount := 0
		for deps.Now().Before(waitDeadline) {
			h, ok := deps.HashFull()
			if !ok {
				break
			}
			if hasLast && h == lastHash {
				sameCount++
				if sameCount >= opts.StableChecks {
					break
				}
			} else {
				lastHash = h
				hasLast = true
				sameCount = 1
			}
			rem := waitDeadline.Sub(deps.Now())
			if rem <= 0 {
				break
			}
			step := opts.StablePoll
			if rem < step {
				step = rem
			}
			deps.Sleep(step)
			if !deps.StillActive() {
				stats.AbortedInactive = true
				return stats
			}
		}
	}

	if !deps.StillActive() {
		stats.AbortedInactive = true
		return stats
	}

	if deps.Draw != nil {
		deps.Draw()
		stats.Draws++
	}
	if opts.PostDrawDelay > 0 {
		deps.Sleep(opts.PostDrawDelay)
	}
	deps.DrainTouch()

	if opts.GuardDuration <= 0 {
		return stats
	}
	if !deps.StillActive() {
		stats.AbortedInactive = true
		return stats
	}

	expected, fbOK := deps.HashRect()
	deadline := deps.Now().Add(opts.GuardDuration)

	if !fbOK {
		stats.UsedFallback = true
		guardStart := deps.Now()
		fallbackOffsets := []time.Duration{1500 * time.Millisecond, 3500 * time.Millisecond}
		for _, off := range fallbackOffsets {
			if off > opts.GuardDuration {
				break
			}
			target := guardStart.Add(off)
			for deps.Now().Before(target) && deps.Now().Before(deadline) {
				rem := target.Sub(deps.Now())
				if dRem := deadline.Sub(deps.Now()); dRem < rem {
					rem = dRem
				}
				if rem <= 0 {
					break
				}
				step := opts.GuardPoll
				if rem < step {
					step = rem
				}
				deps.Sleep(step)
				if !deps.StillActive() {
					stats.AbortedInactive = true
					return stats
				}
				if deps.HasTouch() {
					stats.AbortedByTouch = true
					return stats
				}
			}
			if !deps.StillActive() {
				stats.AbortedInactive = true
				return stats
			}
			if deps.HasTouch() {
				stats.AbortedByTouch = true
				return stats
			}
			if deps.Draw != nil {
				deps.Draw()
				stats.Draws++
				stats.Heals++
			}
		}
		return stats
	}

	for deps.Now().Before(deadline) {
		rem := deadline.Sub(deps.Now())
		if rem <= 0 {
			break
		}
		step := opts.GuardPoll
		if rem < step {
			step = rem
		}
		deps.Sleep(step)
		if !deps.StillActive() {
			stats.AbortedInactive = true
			return stats
		}
		if deps.HasTouch() {
			stats.AbortedByTouch = true
			return stats
		}
		cur, ok := deps.HashRect()
		if !ok || cur == expected {
			continue
		}
		if stats.Heals >= opts.MaxHeals {
			break
		}
		if opts.HealSettle > 0 {
			deps.Sleep(opts.HealSettle)
			if !deps.StillActive() {
				stats.AbortedInactive = true
				return stats
			}
			if deps.HasTouch() {
				stats.AbortedByTouch = true
				return stats
			}
		}
		if deps.Draw != nil {
			deps.Draw()
			stats.Draws++
			stats.Heals++
		}
		if opts.PostDrawDelay > 0 {
			deps.Sleep(opts.PostDrawDelay)
		}
		if newHash, ok2 := deps.HashRect(); ok2 {
			expected = newHash
		}
	}

	return stats
}
