package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSnapshotStatusAndReadingRepairNoDeadlock(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir stateDir: %v", err)
	}
	v2Path := filepath.Join(stateDir, "reading-time-v2")
	if err := os.WriteFile(v2Path, []byte("corrupted-reading-time-v2"), 0o644); err != nil {
		t.Fatalf("write reading-time-v2: %v", err)
	}

	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	t.Cleanup(func() { isLegadoRunningFn = origRunning })

	app := newTestAppNoPin(root, 0, "daemon", "KT6", time.Minute)

	const iters = 100
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			app.invalidateStatusCache()
			_ = app.snapshotStatus()
		}
	}()

	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			_, _ = app.RepairReadingTimeV2IfNeeded()
			_, _ = app.FlushPendingReadingTime()
		}
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock detected between snapshotStatus and reading repair")
	}
}
