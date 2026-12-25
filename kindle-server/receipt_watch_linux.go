//go:build linux

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

type receiptFSWatcher struct {
	root           string
	fd             int
	file           *os.File
	events         chan struct{}
	stopOnce       sync.Once
	mu             sync.Mutex
	watchedDirs    map[string]bool
	sourceStateWDs map[int]bool
	progressWDs    map[int]bool
	runWDs         map[int]bool
}

func startReceiptFSWatcher(root string) *receiptFSWatcher {
	fd, err := syscall.InotifyInit()
	if err != nil {
		log.Printf("receipt-auto: InotifyInit failed, relying on fast stat poll: %v", err)
		return nil
	}
	syscall.CloseOnExec(fd)
	if err := syscall.SetNonblock(fd, true); err != nil {
		log.Printf("receipt-auto: SetNonblock on inotify fd failed: %v", err)
		_ = syscall.Close(fd)
		return nil
	}
	f := os.NewFile(uintptr(fd), "receipt-inotify")
	if f == nil {
		_ = syscall.Close(fd)
		return nil
	}
	w := &receiptFSWatcher{
		root:           root,
		fd:             fd,
		file:           f,
		events:         make(chan struct{}, 1),
		watchedDirs:    make(map[string]bool),
		sourceStateWDs: make(map[int]bool),
		progressWDs:    make(map[int]bool),
		runWDs:         make(map[int]bool),
	}
	w.ensureWatches()
	go w.loop()
	return w
}

func (w *receiptFSWatcher) chanEvents() <-chan struct{} {
	if w == nil {
		return nil
	}
	return w.events
}

func (w *receiptFSWatcher) hasRunWatch() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.runWDs) > 0
}

func (w *receiptFSWatcher) hasFullWatch() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.runWDs) > 0 && len(w.sourceStateWDs) > 0 && len(w.progressWDs) > 0
}

func (w *receiptFSWatcher) watchedSummary() string {
	if w == nil {
		return "inotify=false dirs=[]"
	}
	w.mu.Lock()
	dirs := make([]string, 0, len(w.watchedDirs))
	for d := range w.watchedDirs {
		dirs = append(dirs, d)
	}
	w.mu.Unlock()
	sort.Strings(dirs)
	return fmt.Sprintf("inotify=true dirs=[%s]", strings.Join(dirs, ", "))
}

func (w *receiptFSWatcher) watchRoots() []string {
	roots := []string{w.root}
	if filepath.Clean(w.root) == "/mnt/us" {
		if info, err := os.Stat("/mnt/base-us"); err == nil && info.IsDir() {
			roots = append(roots, "/mnt/base-us")
		}
	}
	return roots
}

func (w *receiptFSWatcher) ensureWatches() {
	if w == nil {
		return
	}
	const mask = syscall.IN_MOVED_TO | syscall.IN_CLOSE_WRITE | syscall.IN_CREATE

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return
	}

	for _, r := range w.watchRoots() {
		ssDir := filepath.Join(r, "kindle-legado", "data", "source-state")
		if !w.watchedDirs[ssDir] {
			if info, err := os.Stat(ssDir); err == nil && info.IsDir() {
				if wd, err := syscall.InotifyAddWatch(w.fd, ssDir, mask); err == nil {
					w.watchedDirs[ssDir] = true
					w.sourceStateWDs[wd] = true
				}
			}
		}

		prDir := filepath.Join(r, "kindle-legado", "data", "progress")
		if !w.watchedDirs[prDir] {
			if info, err := os.Stat(prDir); err == nil && info.IsDir() {
				if wd, err := syscall.InotifyAddWatch(w.fd, prDir, mask); err == nil {
					w.watchedDirs[prDir] = true
					w.progressWDs[wd] = true
				}
			}
		}
	}

	if filepath.Clean(w.root) == "/mnt/us" {
		const runsDir = "/var/local/kindle-legado/runs"
		const runMask = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM
		if !w.watchedDirs[runsDir] {
			if info, err := os.Stat(runsDir); err == nil && info.IsDir() {
				if wd, err := syscall.InotifyAddWatch(w.fd, runsDir, runMask); err == nil {
					w.watchedDirs[runsDir] = true
					w.runWDs[wd] = true
				}
			}
		}
	}
}

func (w *receiptFSWatcher) matchesEvent(wd int32, name string) bool {
	if name == "" {
		return false
	}
	w.mu.Lock()
	isSS := w.sourceStateWDs[int(wd)]
	isPR := w.progressWDs[int(wd)]
	isRun := w.runWDs[int(wd)]
	w.mu.Unlock()

	if isRun {
		return name == "active"
	}

	if isSS {
		switch name {
		case "kindle-shelf.json", "reading-time-v2", "reading-time", "sleep-wallpaper":
			return true
		default:
			return false
		}
	}
	if isPR {
		return strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".tmp")
	}
	return false
}

func (w *receiptFSWatcher) loop() {
	w.mu.Lock()
	f := w.file
	w.mu.Unlock()
	if f == nil {
		return
	}
	buf := make([]byte, 4096)
	const evSize = int(unsafe.Sizeof(syscall.InotifyEvent{}))
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		trigger := false
		for off := 0; off+evSize <= n; {
			ev := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[off]))
			nameLen := int(ev.Len)
			nextOff := off + evSize + nameLen
			if nextOff > n {
				break
			}
			var name string
			if nameLen > 0 {
				raw := buf[off+evSize : nextOff]
				if idx := strings.IndexByte(string(raw), 0); idx >= 0 {
					name = string(raw[:idx])
				} else {
					name = string(raw)
				}
			}
			if w.matchesEvent(ev.Wd, name) {
				trigger = true
			}
			off = nextOff
		}
		if trigger {
			select {
			case w.events <- struct{}{}:
			default:
			}
		}
	}
}

func (w *receiptFSWatcher) close() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() {
		w.mu.Lock()
		f := w.file
		w.file = nil
		w.mu.Unlock()
		if f != nil {
			_ = f.Close()
		}
	})
}
