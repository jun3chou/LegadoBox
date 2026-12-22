package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLANPreflightNoBookTrafficOnConflict(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	for i, x := range []*App{a, b} {
		seedLAN(t, x, lanTestBook, fmt.Sprintf(`{"chapter":%d,"updatedAt":100}`, i), 1)
		seedLAN(t, x, lanAnnotationsPath, lanMarks(fmt.Sprintf(`"x":{"note":"%d"}`, i)), 2)
	}
	for i := 0; i < 93; i++ {
		x := []*App{a, b}[i%2]
		seedLAN(t, x, fmt.Sprintf("books/%d.epub", i), "small", 1)
	}
	var count atomic.Int32
	for _, pair := range [][2]*App{{a, b}, {b, a}} {
		h := pair[1].routes()
		peer := testLANServe(t, pair[1], http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Query().Get("path"), "books/") || r.Method == "PUT" {
				count.Add(1)
			}
			h.ServeHTTP(w, r)
		}))
		e := syncTestLAN(pair[0], peer)
		if e == nil || !strings.Contains(e.Error(), "共 2 项") || count.Load() != 0 {
			t.Fatal(e, count.Load())
		}
		log, err := os.ReadFile(filepath.Join(pair[0].lanDir(), "last-failure.log"))
		for _, s := range []string{lanTestBook, lanAnnotationsPath, "检查冲突", errLANConflict.Error()} {
			if err != nil || !strings.Contains(string(log), s) {
				t.Fatal(err, string(log))
			}
		}
	}
}

func TestLANRemoteSpaceBeforeEitherDirection(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	seedLAN(t, a, "a", "123456", 1)
	seedLAN(t, a, "b", "123456", 1)
	seedLAN(t, b, "c", "1", 1)
	var bodies atomic.Int32
	h := b.routes()
	peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			w.Header().Set(lanFreeHeader, fmt.Sprint((1<<20)+11))
			return
		}
		if r.URL.Path == lanFileAPI {
			bodies.Add(1)
		}
		h.ServeHTTP(w, r)
	}))
	e := syncTestLAN(a, peer)
	if e == nil || !strings.Contains(e.Error(), "对端可用空间不足") || bodies.Load() != 0 {
		t.Fatal(e, bodies.Load())
	}
	// A v2 peer with no capacity header can still participate.
	old := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			w.WriteHeader(200)
			return
		}
		h.ServeHTTP(w, r)
	}))
	if err := syncTestLAN(a, old); err != nil {
		t.Fatal(err)
	}
	checkLAN(t, b, "a", "123456")
	checkLAN(t, a, "c", "1")
}

func TestLANRestartPartsBothDirections(t *testing.T) {
	data := strings.Repeat("x", 1<<20)
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	for _, push := range []bool{false, true} {
		for _, tt := range []struct {
			name, part string
			want       int64
		}{
			{"complete", data, 0}, {"corrupt", strings.Repeat("!", len(data)), int64(len(data))}, {"partial", data[:1024], int64(len(data) - 1024)},
		} {
			t.Run(fmt.Sprintf("push=%t/%s", push, tt.name), func(t *testing.T) {
				src, dst := testLANApp(t, "A"), testLANApp(t, "B")
				seedLAN(t, src, "file", data, 1)
				part := dst.partFile("file", sum)
				if err := os.MkdirAll(filepath.Dir(part), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(part, []byte(tt.part), 0600); err != nil {
					t.Fatal(err)
				}
				local, remote := dst, src
				if push {
					local, remote = src, dst
				}
				var transferred atomic.Int64
				h := remote.routes()
				peer := testLANServe(t, remote, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == lanFileAPI {
						switch r.Method {
						case "PUT":
							transferred.Add(r.ContentLength)
						case "GET":
							var off int64
							fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &off)
							transferred.Add(int64(len(data)) - off)
						}
					}
					h.ServeHTTP(w, r)
				}))
				for i := 0; i < 2; i++ {
					if e := syncTestLAN(local, peer); e != nil {
						t.Fatal(e)
					}
				}
				if transferred.Load() != tt.want {
					t.Fatal(transferred.Load(), tt.want)
				}
				got, err := sha256FileHex(dst.lanPath("file"))
				if err != nil || got != sum {
					t.Fatal(err, got)
				}
			})
		}
	}
}

func TestLANStreamCancelAndResume(t *testing.T) {
	for _, sleep := range []bool{false, true} {
		t.Run(fmt.Sprintf("sleep=%t", sleep), func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			data := strings.Repeat("z", 256<<10)
			seedLAN(t, b, "big", data, 1)
			part := a.partFile("big", fmt.Sprintf("%x", sha256.Sum256([]byte(data))))
			handler := b.routes()
			stalled := make(chan struct{})
			var first atomic.Bool
			var resumed atomic.Bool
			peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" && r.URL.Path == lanFileAPI {
					if first.CompareAndSwap(false, true) {
						w.Header().Set("Content-Length", fmt.Sprint(len(data)))
						_, _ = w.Write([]byte(data[:65536]))
						w.(http.Flusher).Flush()
						select {
						case <-r.Context().Done():
							close(stalled)
						case <-time.After(6 * time.Second):
							t.Error("remote still running")
						}
						return
					}
					resumed.Store(r.Header.Get("Range") != "")
				}
				handler.ServeHTTP(w, r)
			}))
			testLANPeers(t, peer)
			server := httptest.NewServer(a.routes())
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/sync/run", strings.NewReader("{}"))
			req.Header.Set("Accept", lanStreamType)
			resp, e := http.DefaultClient.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			defer resp.Body.Close()
			scan := bufio.NewScanner(resp.Body)
			found := false
			for scan.Scan() {
				var ev lanEvent
				if e := json.Unmarshal(scan.Bytes(), &ev); e != nil {
					t.Fatal(e)
				}
				if ev.Phase == "传输" && ev.Total == int64(len(data)) && ev.Files == 1 {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("progress absent", scan.Err())
			}
			for until := time.Now().Add(2 * time.Second); fileLen(part) == 0 && time.Now().Before(until); {
				time.Sleep(time.Millisecond)
			}
			if fileLen(part) == 0 {
				t.Fatal("did not reach transfer")
			}
			if sleep {
				a.setDeviceSleeping(true)
			} else {
				cancel()
			}
			select {
			case <-stalled:
			case <-time.After(2 * time.Second):
				t.Fatal("cancellation did not stop HTTP")
			}
			for until := time.Now().Add(2 * time.Second); ; {
				if a.lan.run.TryLock() {
					a.lan.run.Unlock()
					break
				}
				if time.Now().After(until) {
					t.Fatal("sync lock retained")
				}
				time.Sleep(time.Millisecond)
			}
			if fileLen(a.lanPath("big")) != 0 || fileLen(part) == 0 {
				t.Fatal("partial published or lost")
			}
			if sleep {
				a.setDeviceSleeping(false)
			}
			if e := syncTestLAN(a, peer); e != nil || !resumed.Load() {
				t.Fatal(e, resumed.Load())
			}
			checkLAN(t, a, "big", data)
		})
	}
}

func TestLANStreamThreeDeviceConvergence(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	testLANPeers(t, testLANServe(t, b, nil), testLANServe(t, c, nil))
	for _, x := range []*App{a, b, c} {
		seedLAN(t, x, x.getDeviceID(), "content", 1)
	}
	for i := 0; i < 2; i++ {
		if i == 1 {
			seedLAN(t, c, "C", "changed", 2)
		}
		req := httptest.NewRequest("POST", "/api/sync/run", strings.NewReader("{}"))
		req.RemoteAddr = "127.0.0.1:1000"
		req.Header.Set("Accept", lanStreamType)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if w.Code != 200 || w.Header().Get("Content-Type") != lanStreamType {
			t.Fatal(w.Code, w.Body)
		}
		d := json.NewDecoder(w.Body)
		var success, verified, progress bool
		for d.More() {
			var ev struct {
				lanEvent
				OK          *bool
				SyncedPeers int
			}
			if e := d.Decode(&ev); e != nil {
				t.Fatal(e)
			}
			if ev.OK != nil {
				success = *ev.OK && ev.SyncedPeers == 2
				continue
			}
			if ev.Phase == "核对结果" {
				verified = true
			}
			if ev.Phase == "提交" && ev.Total > 0 && ev.Bytes == ev.Total && ev.Done == ev.Files {
				progress = true
			}
		}
		if !success || !verified || !progress {
			t.Fatal(success, verified, progress)
		}
		for _, app := range []*App{a, b, c} {
			checkLAN(t, app, "A", "content")
			checkLAN(t, app, "B", "content")
			checkLAN(t, app, "C", []string{"content", "changed"}[i])
		}
	}
}

func TestLANSmallPushAfterRestart(t *testing.T) {
	for _, reuse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reuse=%t", reuse), func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			for i := 0; i < 93; i++ {
				path := fmt.Sprintf("books/%02d", i)
				data := fmt.Sprintf("small-%02d", i)
				seedLAN(t, a, path, data, 1)
				if reuse {
					part := b.partFile(path, fmt.Sprintf("%x", sha256.Sum256([]byte(data))))
					if err := os.MkdirAll(filepath.Dir(part), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(part, []byte(data), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			var heads, puts atomic.Int32
			h := b.routes()
			peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case "HEAD":
					heads.Add(1)
				case "PUT":
					puts.Add(1)
				}
				h.ServeHTTP(w, r)
			}))
			if e := syncTestLAN(a, peer); e != nil {
				t.Fatal(e)
			}
			if reuse && puts.Load() != 0 || !reuse && (heads.Load() != 1 || puts.Load() != 93) {
				t.Fatal(heads.Load(), puts.Load())
			}
			for i := 0; i < 93; i++ {
				checkLAN(t, b, fmt.Sprintf("books/%02d", i), fmt.Sprintf("small-%02d", i))
			}
		})
	}
}

func TestLANLocalSpaceBeforeDownload(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	free, total, e := platformDiskUsage(a.root)
	if e != nil || total == 0 {
		t.Fatal("need disk usage", e)
	}
	// Simulate a shelf bigger than the volume without allocating its files.
	count := int(free/uint64(maxWebDavFileBytes)) + 2
	if count > 50000 {
		t.Skip("volume exceeds test manifest budget")
	}
	list := lanListing{OK: true, ID: b.getDeviceID(), Protocol: lanProtocol}
	for i := 0; i < count; i++ {
		list.Items = append(list.Items, WebDavManifestItem{RelPath: fmt.Sprintf("books/%d", i), Size: maxWebDavFileBytes, lanVersion: lanVersion{SHA256: strings.Repeat("a", 64), Clock: lanClock{"B": 1}}})
	}
	var bodies atomic.Int32
	peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != lanListAPI {
			bodies.Add(1)
			w.WriteHeader(500)
			return
		}
		writeJSON(w, 200, list)
	}))
	err := syncTestLAN(a, peer)
	if err == nil || !strings.Contains(err.Error(), "本机可用空间不足") || bodies.Load() != 0 {
		t.Fatal(err, bodies.Load())
	}
}

func TestLANCancellationScopedToOneRun(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	peerB, peerC := testLANServe(t, b, nil), testLANServe(t, c, nil)
	seedLAN(t, b, "B", "one", 1)
	seedLAN(t, c, "C", "two", 1)
	independent, done := a.lanContext(context.Background())
	defer done()
	abort, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.syncLAN(abort, lanBase(peerB), "", peerB.DeviceID, "auto", nil); err == nil {
		t.Fatal("accepted canceled job")
	}
	if _, err := a.syncLAN(independent, lanBase(peerC), "", peerC.DeviceID, "auto", nil); err != nil {
		t.Fatal(err)
	}
	checkLAN(t, a, "C", "two")
	if fileLen(a.lanPath("B")) != 0 {
		t.Fatal("cancelled peer leaked into another batch")
	}
}
