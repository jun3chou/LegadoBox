//go:build linux

package main

import (
	"testing"
	"time"
)

func TestLegadoMissCacheInvalidate(t *testing.T) {
	legadoPIDMu.Lock()
	legadoCachedPID = 0
	legadoMissAt = time.Now()
	legadoPIDMu.Unlock()

	if platformIsLegadoRunning() {
		// In case the test host happens to run a process matching legado, skip strict assertion.
		return
	}

	invalidateLegadoRunningCache()
	legadoPIDMu.Lock()
	cleared := legadoMissAt.IsZero()
	legadoPIDMu.Unlock()
	if !cleared {
		t.Fatal("expected invalidateLegadoRunningCache to clear legadoMissAt")
	}
}
