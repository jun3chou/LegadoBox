package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const lanStreamType = "application/x-ndjson"

type lanProgressKey struct{}

// One stream per explicit POST. Only changes in the active request drive writes.
// The HTTP transport reads upload bodies on a separate goroutine.
type lanProgress struct {
	mu    sync.Mutex
	out   http.ResponseWriter
	last  time.Time
	event lanEvent
}
type lanEvent struct {
	Phase string `json:"phase"`
	Peer  int    `json:"peer"`
	Peers int    `json:"peers"`
	Files int    `json:"files"`
	Done  int    `json:"done"`
	Bytes int64  `json:"bytes"`
	Total int64  `json:"total"`
}

func lanProgressFrom(ctx context.Context) *lanProgress {
	p, _ := ctx.Value(lanProgressKey{}).(*lanProgress)
	return p
}

func (p *lanProgress) stop() {
	p.mu.Lock()
	p.out = nil
	p.mu.Unlock()
}

func (p *lanProgress) send(force bool) {
	if p.out == nil || (!force && time.Since(p.last) < 500*time.Millisecond) {
		return
	}
	p.last = time.Now()
	// A stalled page must not indefinitely hold the sync lock.
	controller := http.NewResponseController(p.out)
	_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
	defer controller.SetWriteDeadline(time.Time{})
	if json.NewEncoder(p.out).Encode(p.event) != nil || controller.Flush() != nil {
		p.out = nil
	}
}

func (p *lanProgress) start(phase string, i, n int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.event = lanEvent{Phase: phase, Peer: i + 1, Peers: n}
	p.send(true)
}
func (p *lanProgress) phase(phase string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.event.Phase = phase
	p.send(true)
}
func (p *lanProgress) begin(files int, total int64) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.event.Phase = "传输"
	p.event.Files = files
	p.event.Total = total
	p.send(true)
}
func (p *lanProgress) advance(n int64, complete bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.event.Phase != "传输" {
		return
	}
	p.event.Bytes += n
	if complete {
		p.event.Done++
	}
	p.send(false)
}

type lanReader struct {
	ctx      context.Context
	src      io.Reader
	progress *lanProgress
}

func (r lanReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.src.Read(b)
	if n > 0 && r.progress != nil {
		r.progress.advance(int64(n), false)
	}
	return n, err
}

// Never persist raw HTTP bodies, local absolute paths, peer addresses or tokens.
func lanReason(err error) string {
	for _, known := range []error{errLANSpace, errLANConflict, errLANChanged, errLANUnauthorized, errWebDavPayloadTooLarge, context.DeadlineExceeded, io.ErrUnexpectedEOF, os.ErrPermission, os.ErrNotExist} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "网络超时"
	}
	for _, msg := range []string{"同步封面缺失", "同步封面校验失败", "文件校验失败", "同步已暂停", "对端清单异常", "本地文件缺失", "索引损坏", "同步记录异常", "同步协议不匹配", "对端返回 HTTP", "连接失败", "对端提示", "no space left on device"} {
		if strings.Contains(err.Error(), msg) {
			return msg
		}
	}
	return "同步失败，详见发起端提示"
}

type lanPathError struct {
	path string
	err  error
}

func (e *lanPathError) Error() string { return e.path + "：" + e.err.Error() }
func (e *lanPathError) Unwrap() error { return e.err }

type lanFailureLog struct {
	phase   string
	entries []string
}

func (l *lanFailureLog) add(path string, err error) {
	if len(l.entries) >= 12 {
		return
	}
	if strings.ContainsAny(path, "?#") || strings.Contains(path, "://") {
		path = "[路径已隐藏]"
	}
	if len(path) > 256 {
		path = path[:256] + "…"
	}
	l.entries = append(l.entries, fmt.Sprintf("%s %q %s", l.phase, path, lanReason(err)))
}
func (l *lanFailureLog) save(a *App, err error) {
	if err == nil || errors.Is(err, context.Canceled) || a.isDeviceSleeping() {
		return
	}
	if len(l.entries) == 0 {
		var item *lanPathError
		if errors.As(err, &item) {
			l.add(item.path, err)
		} else {
			l.add("", err)
		}
	}
	// Retain only the most recent failed peer batch, bounded even on repeated errors.
	data := time.Now().Format(time.RFC3339) + "\n" + strings.Join(l.entries, "\n") + "\n"
	_ = writeFileAtomic0600(filepath.Join(a.lanDir(), "last-failure.log"), []byte(data))
}
