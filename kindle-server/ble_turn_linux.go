//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func init() {
	bleSupported = func() bool { return platformStaticModelCode() == "KT6" }
	listenBLE = watchClick
	blePowerActive = func(parent context.Context) bool {
		ctx, cancel := context.WithTimeout(parent, 750*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, "lipc-get-prop", "com.lab126.powerd", "state").Output()
		return err == nil && strings.EqualFold(strings.TrimSpace(string(out)), "active")
	}
}

// Match the tested Bluetooth Click only. Recheck after open to guard against node reuse.
func openClick() int {
	matches, _ := filepath.Glob("/sys/class/hidraw/hidraw*/device/uevent")
	var dev string
	for _, path := range matches {
		b, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(append([]byte{'\n'}, b...), []byte("\nHID_ID=0005:00000171:00000443\n")) {
			continue
		}
		if dev != "" {
			return -1
		}
		dev = "/dev/" + filepath.Base(filepath.Dir(filepath.Dir(path)))
	}
	if dev == "" {
		return -1
	}
	fd, err := syscall.Open(dev, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return -1
	}
	var id struct {
		Bus             uint32
		Vendor, Product uint16
	}
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), 0x80084803, uintptr(unsafe.Pointer(&id)))
	if e != 0 || id.Bus != 5 || id.Vendor != 0x171 || id.Product != 0x443 {
		syscall.Close(fd)
		return -1
	}
	return fd
}

// /dev can be noisy; unrelated node changes must not reopen HID or reset a held key.
func hidChanged(data []byte) bool {
	for len(data) >= syscall.SizeofInotifyEvent {
		mask := binary.NativeEndian.Uint32(data[4:8])
		n := int(binary.NativeEndian.Uint32(data[12:16]))
		data = data[syscall.SizeofInotifyEvent:]
		if n < 0 || n > len(data) {
			break
		}
		if mask&syscall.IN_Q_OVERFLOW != 0 || bytes.HasPrefix(data[:n], []byte("hidraw")) {
			return true
		}
		data = data[n:]
	}
	return false
}

func watchClick(ctx context.Context, press func(string)) error {
	ep, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return err
	}
	defer syscall.Close(ep)
	add := func(fd int) error {
		return syscall.EpollCtl(ep, syscall.EPOLL_CTL_ADD, fd, &syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: int32(fd)})
	}
	// Closing the writer immediately interrupts epoll, including while no remote is paired.
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer read.Close()
	defer write.Close()
	stop := context.AfterFunc(ctx, func() { write.Close() })
	defer stop()
	if err = add(int(read.Fd())); err != nil {
		return err
	}
	watch, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		return err
	}
	defer syscall.Close(watch)
	if _, err = syscall.InotifyAddWatch(watch, "/dev", syscall.IN_CREATE|syscall.IN_DELETE|syscall.IN_MOVED_TO|syscall.IN_MOVED_FROM|syscall.IN_ATTRIB); err != nil {
		return err
	}
	if err = add(watch); err != nil {
		return err
	}
	fd := -1
	var keys bleKeys
	detach := func() {
		if fd >= 0 {
			syscall.Close(fd)
			fd = -1
		}
		keys = bleKeys{}
	}
	defer detach()
	var events [1]syscall.EpollEvent
	var data [4096]byte
	changed := true
	for ctx.Err() == nil {
		if changed {
			changed = false
			detach()
			fd = openClick()
			if fd >= 0 {
				if err = add(fd); err != nil {
					return err
				}
			}
		}
		n, err := syscall.EpollWait(ep, events[:], -1)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 || ctx.Err() != nil {
			continue
		}
		ev := events[0]
		src := int(ev.Fd)
		if src == watch {
			n, err = syscall.Read(watch, data[:])
			if err == syscall.EINTR || err == syscall.EAGAIN {
				continue
			}
			if err != nil {
				return err
			}
			if n == 0 {
				return errors.New("device monitor closed")
			}
			changed = hidChanged(data[:n])
			continue
		}
		if src != fd {
			return nil
		}
		if ev.Events&(syscall.EPOLLERR|syscall.EPOLLHUP) != 0 {
			detach()
			continue
		}
		n, err = syscall.Read(fd, data[:64])
		if err == syscall.EINTR || err == syscall.EAGAIN {
			continue
		}
		if err != nil || n == 0 {
			detach()
			continue
		}
		if dir := keys.page(data[:n], time.Now()); dir != "" && ctx.Err() == nil {
			press(dir)
		}
	}
	return nil
}
