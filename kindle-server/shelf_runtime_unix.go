//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Probe only on a manual refresh. Never hold the reader lock across network IO.
func catalogIdle(root string) bool {
	state := filepath.Dir(shelfStatePath(root))
	for _, name := range []string{"kindle-reading.lock", "kindle-catalog-refresh.lock"} {
		f, err := os.Open(filepath.Join(state, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		f.Close()
		if err != nil {
			return false
		}
	}
	dir := filepath.Join(root, "kindle-legado", "data", "progress")
	files, err := os.ReadDir(dir)
	if err != nil {
		return os.IsNotExist(err)
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json.download-task") {
			continue
		}
		// The native queue persists queued and active tasks as "paused" too.
		if !file.Type().IsRegular() {
			return false
		}
		b, err := readEditFile(filepath.Join(dir, file.Name()), 128)
		fields := strings.Fields(string(b))
		if err != nil || len(fields) == 0 {
			return false
		}
		switch strings.TrimPrefix(fields[0], "check-") {
		case "failed", "cancelled", "changed":
		default:
			return false
		}
	}
	return true
}
