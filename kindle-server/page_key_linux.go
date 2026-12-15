package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func init() { sendPageKey = linuxPageKey }

func linuxPageKey(dir string) error {
	legadoPIDMu.Lock()
	pid := legadoCachedPID
	legadoPIDMu.Unlock()

	// The running check can cache the launcher or a worker. In that case
	// consult the active session's app.pid without a second process scan.
	proc := pageReaderProc("/proc", pid)
	if proc == "" {
		session, err := os.ReadFile(legadoActiveSession)
		sessionDir := strings.TrimSpace(string(session))
		if err != nil || !filepath.IsAbs(sessionDir) {
			return errPageKeyUnavailable
		}
		mainPID, ok := readPIDFile(filepath.Join(sessionDir, "app.pid"))
		if !ok {
			return errPageKeyUnavailable
		}
		proc = pageReaderProc("/proc", mainPID)
	}
	return tryReaderPageKey(proc, "/sys/class/input", func(path string) error {
		return sendLinuxPageKey(path, dir)
	})
}

func sendLinuxPageKey(path, dir string) error {
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return errPageKeyUnavailable
	}
	defer syscall.Close(fd)

	// Verify the opened descriptor as event numbers may be reused. A write
	// can succeed even when the input driver ignores unsupported key codes.
	var name [64]byte
	var keyBits [96]byte
	const eviocgname64 = 0x80404506
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), eviocgname64, uintptr(unsafe.Pointer(&name[0])))
	if errno != 0 || !queryLinuxInputBits(fd, linuxEvKeyType, keyBits[:]) ||
		!supportsPageKeys(strings.TrimRight(string(name[:]), "\x00"), keyBits[:]) {
		return errPageKeyUnavailable
	}

	return writePageKey(dir, func(events []rawLinuxInputEvent) error {
		now := time.Now()
		return writeAllBytesFD(fd, encodeLinuxInputEvents(events, int(unsafe.Sizeof(uintptr(0))), now.Unix(), int64(now.Nanosecond()/1000)))
	})
}
