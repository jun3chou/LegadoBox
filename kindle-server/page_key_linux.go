package main

import (
	"os"
	"path/filepath"
	"strconv"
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
	proc := "/proc/" + strconv.Itoa(pid)
	comm, _ := os.ReadFile(proc + "/comm")
	if pid > 0 && strings.TrimSpace(string(comm)) == "kindle-legado" {
		fds, _ := os.ReadDir(proc + "/fd")
		for _, entry := range fds {
			path, err := os.Readlink(proc + "/fd/" + entry.Name())
			if err != nil || !strings.HasPrefix(path, "/dev/input/event") {
				continue
			}
			if _, err := strconv.ParseUint(strings.TrimPrefix(path, "/dev/input/event"), 10, 32); err != nil {
				continue
			}
			name, _ := os.ReadFile("/sys/class/input/" + filepath.Base(path) + "/device/name")
			if strings.TrimSpace(string(name)) != "kindle-input-pt" {
				continue
			}
			fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
			if err != nil {
				return err
			}
			defer syscall.Close(fd)
			var buf [64]byte
			_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), 0x80404506, uintptr(unsafe.Pointer(&buf[0])))
			if errno != 0 || strings.TrimRight(string(buf[:]), "\x00") != "kindle-input-pt" {
				break
			}
			return writePageKey(dir, func(events []rawLinuxInputEvent) error {
				now := time.Now()
				return writeAllBytesFD(fd, encodeLinuxInputEvents(events, int(unsafe.Sizeof(uintptr(0))), now.Unix(), int64(now.Nanosecond()/1000)))
			})
		}
	}
	return &legadoControlError{Status: 409, Msg: "未找到阅读器翻页键，请在服务菜单切换到点按"}
}
