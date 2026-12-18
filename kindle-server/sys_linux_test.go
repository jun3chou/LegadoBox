//go:build linux

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMaintenanceLockSharedVsExclusive(t *testing.T) {
	root := t.TempDir()
	legadoDir := filepath.Join(root, "kindle-legado")
	if err := os.MkdirAll(legadoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(legadoDir, ".kindle-maintenance.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// 1. 正常阅读期间持有共享锁 LOCK_SH：不应误判为正在执行存储备份或清理
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		t.Fatalf("acquire LOCK_SH failed: %v", err)
	}
	if isExclusiveFlockHeld(lockPath) {
		t.Fatalf("expected LOCK_SH not to trigger isExclusiveFlockHeld")
	}
	if !isFlockHeld(lockPath) {
		t.Fatalf("expected LOCK_SH to block exclusive LOCK_EX probe")
	}
	if busy, detail := platformIsLegadoImportBusy(root); busy && detail == "开源阅读正在执行存储备份或清理" {
		t.Fatalf("unexpected maintenance busy during LOCK_SH: %q", detail)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)

	// 2. 独占维护期间持有排他锁 LOCK_EX：必须准确拦截
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("acquire LOCK_EX failed: %v", err)
	}
	if !isExclusiveFlockHeld(lockPath) {
		t.Fatalf("expected LOCK_EX to trigger isExclusiveFlockHeld")
	}
	busy, detail := platformIsLegadoImportBusy(root)
	if !busy || detail != "开源阅读正在执行存储备份或清理" {
		t.Fatalf("expected maintenance busy during LOCK_EX, got busy=%v detail=%q", busy, detail)
	}
}
