package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// kindle-legado's reader direction is independent of the device orientation.
type pageRotation uint8

const (
	pageUpright pageRotation = 0 // also used when the direction is unknown
	pageLeft    pageRotation = 1
	pageRight   pageRotation = 3
)

func (r pageRotation) tap(x, y float64) (float64, float64) {
	switch r {
	case pageLeft:
		return 1 - y, x
	case pageRight:
		return y, 1 - x
	}
	return x, y
}

// Only an explicit reader direction distinguishes the two landscape modes.
// A viewport alone, or the input driver's startup orientation, cannot.
func (r pageRotation) update(line []byte) pageRotation {
	switch {
	case bytes.HasPrefix(line, []byte("reader direction=")):
		d, size, ok := strings.Cut(string(line[len("reader direction="):]), " viewport=")
		if !ok || !landscapeViewport(size) {
			return pageUpright
		}
		switch d {
		case "1":
			return pageLeft
		case "3":
			return pageRight
		}
		return pageUpright
	// Returning to the shelf or marking a book opened can silently reset
	// rotation. Chapter/page changes in the same book do not.
	case bytes.HasPrefix(line, []byte("shelf columns=")),
		bytes.HasPrefix(line, []byte("shelf_recency=")),
		bytes.HasPrefix(line, []byte("reader open ")),
		bytes.HasPrefix(line, []byte("reading session ")),
		bytes.HasPrefix(line, []byte("input: orientation=")),
		bytes.HasPrefix(line, []byte("webdav_open=")):
		return pageUpright
	case bytes.HasPrefix(line, []byte("epub viewport=")), bytes.HasPrefix(line, []byte("epub flow viewport=")):
		_, rest, _ := bytes.Cut(line, []byte("viewport="))
		size, _, _ := bytes.Cut(rest, []byte(" "))
		if !landscapeViewport(string(size)) {
			return pageUpright
		}
	}
	return r
}

func landscapeViewport(size string) bool {
	width, height, ok := strings.Cut(size, "x")
	if !ok {
		return false
	}
	w, errW := strconv.ParseUint(width, 10, 16)
	h, errH := strconv.ParseUint(height, 10, 16)
	return errW == nil && errH == nil && w > h && h > 0
}

// Read only on a tap fallback. Keep a cursor so a long chapter does not push
// the direction out of the tail. Never retain log contents or an open file.
const pageLogLimit = 16 << 10

type pageDirectionLog struct {
	mu        sync.Mutex
	dir, proc string
	file      os.FileInfo
	rotation  pageRotation
}

func (l *pageDirectionLog) current(procRoot, active string) pageRotation {
	l.mu.Lock()
	defer l.mu.Unlock()

	dir, proc := activePageReader(procRoot, active)
	if proc == "" {
		l.file = nil
		return pageUpright
	}
	// The launcher redirects the reader's stdout to this session's app.log.
	// Match the open file, not just a PID that could have been reused.
	stdout, err := os.Stat(filepath.Join(proc, "fd", "1"))
	if err != nil || !stdout.Mode().IsRegular() {
		l.file = nil
		return pageUpright
	}
	f, err := os.Open(filepath.Join(dir, "app.log"))
	if err != nil {
		l.file = nil
		return pageUpright
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(stdout, info) {
		l.file = nil
		return pageUpright
	}

	var start int64
	r := pageUpright
	if dir == l.dir && proc == l.proc && l.file != nil && os.SameFile(info, l.file) {
		if info.Size() == l.file.Size() && info.ModTime().Equal(l.file.ModTime()) {
			return l.rotation
		}
		if info.Size() > l.file.Size() {
			start, r = l.file.Size(), l.rotation
		}
	}
	gap := info.Size()-start > pageLogLimit
	if gap {
		start, r = info.Size()-pageLogLimit, pageUpright
	}
	data := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(data, start); err != nil {
		l.file = nil
		return pageUpright
	}
	if gap {
		// The first record may start before our window.
		_, data, _ = bytes.Cut(data, []byte("\n"))
	}
	for len(data) > 0 {
		line, rest, complete := bytes.Cut(data, []byte("\n"))
		if !complete {
			// Retry from the last complete snapshot on the next request.
			if start == 0 || gap {
				l.file = nil
			}
			return pageUpright
		}
		r = r.update(bytes.TrimSuffix(line, []byte("\r")))
		data = rest
	}
	l.dir, l.proc, l.file, l.rotation = dir, proc, info, r
	return r
}
