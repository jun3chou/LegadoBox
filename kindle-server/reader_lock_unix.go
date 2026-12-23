//go:build unix

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

func lockNativeFiles(root string, maintenanceOnly bool) (func(), error) {
	return lockShelfFiles(root, maintenanceOnly, !maintenanceOnly)
}

func lockShelfSnapshot(root string) (func(), error) { return lockShelfFiles(root, false, false) }

func lockShelfFiles(root string, maintenanceOnly, reading bool) (func(), error) {
	base := filepath.Join(root, "kindle-legado")
	state := filepath.Join(base, "data", "source-state")
	if err := os.MkdirAll(base, 0755); err != nil {
		return nil, err
	}
	var held []*os.File
	release := func() {
		for i := len(held) - 1; i >= 0; i-- {
			_ = held[i].Close()
		}
		held = nil
	}
	paths := []string{filepath.Join(base, ".kindle-maintenance.lock")}
	if !maintenanceOnly {
		names := []string{"kindle-shelf.lock"}
		if reading {
			names = append(names, "kindle-reading.lock", "kindle-reading-stats.lock")
		}
		for _, name := range names {
			paths = append(paths, filepath.Join(state, name))
		}
	}
	for i, path := range paths {
		// A restore temporarily moves the entire data tree. Touch source-state
		// only after the outer maintenance lease has been acquired.
		if i == 1 {
			if _, err := os.Lstat(filepath.Join(base, "backups", ".restore-pending")); !os.IsNotExist(err) {
				release()
				return nil, syscall.EBUSY
			}
			if err := os.MkdirAll(state, 0755); err != nil {
				release()
				return nil, err
			}
		}
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
		if err != nil {
			release()
			return nil, err
		}
		held = append(held, f)
		mode := syscall.LOCK_EX
		if i == 0 && !maintenanceOnly {
			mode = syscall.LOCK_SH
		}
		if err = syscall.Flock(int(f.Fd()), mode|syscall.LOCK_NB); err != nil {
			release()
			return nil, err
		}
	}
	return release, nil
}
func lockReaderCommit(root string) (func(), error) { return lockNativeFiles(root, false) }
