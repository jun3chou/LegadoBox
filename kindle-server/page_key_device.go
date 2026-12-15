package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Resolve the main process from kindle-session.sh without scanning /proc.
// The active marker names a session directory directly under runs/.
func activePageReader(procRoot, active string) (dir, proc string) {
	session, err := os.ReadFile(active)
	dir = strings.TrimSpace(string(session))
	activeDir := filepath.Dir(active)
	if err != nil || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir ||
		filepath.Dir(dir) != filepath.Dir(activeDir) || dir == activeDir {
		return "", ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, "app.pid"))
	if err != nil {
		return "", ""
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return "", ""
	}
	return dir, pageReaderProc(procRoot, pid)
}

func pageReaderProc(procRoot string, pid int) string {
	if pid <= 1 {
		return ""
	}
	proc := filepath.Join(procRoot, strconv.Itoa(pid))
	comm, err := os.ReadFile(filepath.Join(proc, "comm"))
	if err != nil || strings.TrimSpace(string(comm)) != "kindle-legado" {
		return ""
	}
	return proc
}

// Only consider the virtual page input already held by this reader. Never
// guess an event number or write to a keyboard, touchscreen or power button.
func tryReaderPageKey(proc, inputClass string, send func(string) error) error {
	if proc == "" {
		return errPageKeyUnavailable
	}
	fdDir := filepath.Join(proc, "fd")
	fds, err := os.ReadDir(fdDir)
	if err != nil {
		return errPageKeyUnavailable
	}
	for _, entry := range fds {
		path, err := os.Readlink(filepath.Join(fdDir, entry.Name()))
		const prefix = "/dev/input/event"
		if err != nil || !strings.HasPrefix(path, prefix) {
			continue
		}
		if _, err := strconv.ParseUint(path[len(prefix):], 10, 32); err != nil {
			continue
		}
		name, err := os.ReadFile(filepath.Join(inputClass, filepath.Base(path), "device", "name"))
		if err != nil || strings.TrimSpace(string(name)) != pageKeyDevice {
			continue
		}
		if err := send(path); err != errPageKeyUnavailable {
			return err
		}
	}
	return errPageKeyUnavailable
}
