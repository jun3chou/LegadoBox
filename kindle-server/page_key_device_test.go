package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageKeyDeviceCapabilities(t *testing.T) {
	both := makeInputBitMask(96, 104, 109)
	if !supportsPageKeys("kindle-input-pt", both) {
		t.Fatal("missing page keys")
	}
	if supportsPageKeys("gpio-keys", both) || supportsPageKeys("kindle-input-pt", nil) ||
		supportsPageKeys("kindle-input-pt", makeInputBitMask(96, 104)) ||
		supportsPageKeys("kindle-input-pt", makeInputBitMask(96, 109)) {
		t.Fatal("accepted an unrelated or incomplete input device")
	}
}

func TestPageKeyReaderDevices(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	input := filepath.Join(root, "sys/class/input")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(proc, "12/comm"), "kindle-worker\n")
	write(filepath.Join(proc, "13/comm"), "kindle-legado\n")
	if pageReaderProc(proc, 12) != "" || pageReaderProc(proc, 14) != "" {
		t.Fatal("matched worker or stale PID")
	}
	reader := pageReaderProc(proc, 13)
	if reader == "" {
		t.Fatal("did not match reader")
	}
	fd := filepath.Join(reader, "fd")
	if err := os.Mkdir(fd, 0755); err != nil {
		t.Fatal(err)
	}
	link := func(n, target string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(fd, n)); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(input, "event2/device/name"), "touchscreen\n")
	write(filepath.Join(input, "event11/device/name"), "kindle-input-pt\n")
	write(filepath.Join(input, "event19/device/name"), "kindle-input-pt\n")
	link("3", "/dev/input/event2")
	link("4", "/dev/input/event11 (deleted)")
	link("5", "/tmp/event11")
	link("6", "/dev/input/event2/../event11")
	err := tryReaderPageKey(reader, input, func(path string) error {
		t.Fatalf("unexpected candidate: %s", path)
		return nil
	})
	if err != errPageKeyUnavailable {
		t.Fatal("missing reader device must allow tap")
	}

	link("7", "/dev/input/event11")
	link("8", "/dev/input/event19")
	var seen []string
	err = tryReaderPageKey(reader, input, func(path string) error {
		seen = append(seen, path)
		if path == "/dev/input/event11" {
			return errPageKeyUnavailable
		}
		return nil
	})
	if err != nil || strings.Join(seen, ",") != "/dev/input/event11,/dev/input/event19" {
		t.Fatalf("did not retry discovery: %v %v", seen, err)
	}
	for _, result := range []error{nil, errors.New("partial write")} {
		calls := 0
		err = tryReaderPageKey(reader, input, func(string) error { calls++; return result })
		if calls != 1 || err != result {
			t.Fatalf("after emission: calls=%d err=%v", calls, err)
		}
	}
}
