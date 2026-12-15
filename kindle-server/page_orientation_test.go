package main

import (
	"errors"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	leftRecord  = "reader direction=1 viewport=1680x1264\n"
	rightRecord = "reader direction=3 viewport=1680x1264\n"
)

func TestPageDirectionLog(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	active := filepath.Join(root, "runs/active/session")
	dir := filepath.Join(root, "runs/20261215-090000-123")
	log := filepath.Join(dir, "app.log")
	comm := filepath.Join(proc, "42/comm")
	stdout := filepath.Join(proc, "42/fd/1")

	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	appendLog := func(s string) {
		t.Helper()
		f, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	var l pageDirectionLog
	check := func(want pageRotation) {
		t.Helper()
		if got := l.current(proc, active); got != want {
			t.Fatalf("rotation %d, want %d", got, want)
		}
	}

	check(pageUpright)
	write(log, "input: orientation=1 kind=1\n"+leftRecord)
	write(active, dir+"\n")
	write(filepath.Join(dir, "app.pid"), "42\n")
	write(comm, "kindle-worker\n")
	write(stdout, "different log\n")
	check(pageUpright)
	write(comm, "kindle-legado\n")
	check(pageUpright)
	if err := os.Remove(stdout); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(log, stdout); err != nil {
		t.Fatal(err)
	}
	check(pageLeft)
	check(pageLeft)
	write(comm, "kindle-worker\n")
	check(pageUpright)
	write(comm, "kindle-legado\n")
	write(active, filepath.Join(root, "runs/active")+"/../"+filepath.Base(dir))
	check(pageUpright)
	write(active, dir)
	check(pageLeft)

	// A long uninterrupted read must keep its rotation without reading
	// the entire session log on every key press.
	for i := 0; i < 4; i++ {
		appendLog(strings.Repeat("chapter=1 page=2 offset=123\n", 240))
		check(pageLeft)
	}
	appendLog("chapter=1 page=")
	check(pageUpright)
	appendLog("42\n")
	check(pageLeft)
	appendLog("shelf columns=3 page=1 layout=grid visible=3 search=0\nchapter=3 page=1\n")
	check(pageUpright)
	appendLog(leftRecord + "shelf_recency=saved\nchapter=1 page=1\n")
	check(pageUpright)
	appendLog(rightRecord + leftRecord + rightRecord)
	check(pageRight)
	appendLog("reader direction=1 viewport=1680x")
	check(pageUpright)
	appendLog("1264\r\n")
	check(pageLeft)
	appendLog("reader direction=0 viewport=1264x1680\n")
	check(pageUpright)
	appendLog(rightRecord)
	check(pageRight)
	write(log, "input: orientation=3 kind=1\n")
	check(pageUpright)
	appendLog(leftRecord)
	check(pageLeft)
	appendLog(strings.Repeat("x", pageLogLimit) + "\n")
	check(pageUpright)
	appendLog(strings.Repeat("x", pageLogLimit) + "\n" + rightRecord)
	check(pageRight)
	// A new file with the same path is a separate session.
	if err := os.Rename(log, log+".old"); err != nil {
		t.Fatal(err)
	}
	write(log, strings.Repeat("chapter=1 page=2\n", 1300))
	check(pageUpright)
}

func TestPageRotationBoundaries(t *testing.T) {
	for _, line := range []string{
		"reader direction=3 viewport=1264x1680", "reader direction=3 viewport=0x0",
		"reader direction=2 viewport=1680x1264", "reader direction=1 viewport=1680x0",
		"reader direction=1 viewport=1680x1264x2", "reader direction=1 viewport=999999x123",
		"reader direction=1", "reader open failed stage=font", "reading session failed",
		"webdav_open=1 cloud=1", "input: orientation=3 kind=1", "epub viewport=1264x1680 pages=2–3",
		"epub flow viewport=1264x1680 chapter=7",
	} {
		if pageLeft.update([]byte(line)) != pageUpright {
			t.Errorf("kept stale landscape for %q", line)
		}
	}
	for _, line := range []string{
		"epub viewport=1680x1264 pages=2–3", "chapter=1 page=7", "bookmark=saved",
		"prefetch=started chapter=3", "eink native swipe direction=1 steps=5",
		"title=reader direction=3 viewport=1680x1264",
	} {
		for _, r := range []pageRotation{pageLeft, pageUpright} {
			if got := r.update([]byte(line)); got != r {
				t.Errorf("%q changed rotation %d to %d", line, r, got)
			}
		}
	}
}

func TestPageRotationWiFi(t *testing.T) {
	key, tap, reader, rotation := sendPageKey, turnPageFn, isLegadoRunningFn, readPageRotation
	defer func() {
		sendPageKey, turnPageFn, isLegadoRunningFn, readPageRotation = key, tap, reader, rotation
	}()
	a := newTestAppNoPin(t.TempDir(), 0, "manual", "KPW6", time.Minute)
	defer a.triggerShutdown()
	running := true
	isLegadoRunningFn = func() bool { return running }
	var keyErr error
	var r pageRotation
	var keys, taps, reads int
	var x, y float64
	sendPageKey = func(string) error { keys++; return keyErr }
	turnPageFn = func(_ string, u, v float64) error { taps++; x, y = u, v; return nil }
	readPageRotation = func() pageRotation { reads++; return r }
	post := func(body string, status, wantKeys, wantReads, wantTaps int, wantX, wantY float64) {
		t.Helper()
		keys, reads, taps = 0, 0, 0
		x, y = 0, 0
		w := httptest.NewRecorder()
		a.handleDeviceTurnPage(w, httptest.NewRequest("POST", "/api/device/turn-page", strings.NewReader(body)))
		if w.Code != status || keys != wantKeys || reads != wantReads || taps != wantTaps ||
			math.Abs(x-wantX) > 1e-9 || math.Abs(y-wantY) > 1e-9 {
			t.Fatalf("%s: HTTP %d, keys=%d reads=%d taps=%d at (%f,%f)", body, w.Code, keys, reads, taps, x, y)
		}
	}
	const next = `{"direction":"next"}`
	const prev = `{"direction":"prev"}`
	r = pageLeft
	post(next, 200, 1, 0, 0, 0, 0)
	keyErr = errors.New("partial write")
	post(next, 500, 1, 0, 0, 0, 0)
	keyErr = errPageKeyUnavailable
	post(next, 200, 1, 1, 1, .48, .82)
	post(prev, 200, 1, 1, 1, .48, .18)
	r = pageRight
	post(next, 200, 1, 1, 1, .52, .18)
	post(prev, 200, 1, 1, 1, .52, .82)
	post(`{"direction":"next","invertX":true,"xRatio":0.72,"yRatio":0.44}`, 200, 1, 1, 1, .44, .72)
	post(`{"direction":"next","swapXY":true,"invertX":true,"xRatio":0.72,"yRatio":0.44}`, 200, 1, 0, 1, .44, .28)
	r = pageUpright
	post(next, 200, 1, 1, 1, .82, .52)
	r = pageLeft
	running = false
	post(next, 200, 0, 0, 1, .82, .52)
	running = true
	a.boxCfg.PageTapOnly = true
	post(prev, 200, 0, 1, 1, .48, .18)
	a.sleeping.Store(true)
	post(next, 409, 0, 0, 0, 0, 0)
}
