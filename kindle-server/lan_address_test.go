package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func saveLANPeer(t *testing.T, a *App, p DiscoveredPeer) {
	t.Helper()
	if e := a.upsertKnownPeer(KnownPeer{DeviceID: p.DeviceID, IP: p.IP, Port: p.Port, LastSyncUnix: 1, PeerToken: "preserved"}); e != nil {
		t.Fatal(e)
	}
}
func checkLANAddress(t *testing.T, a *App, p DiscoveredPeer) {
	t.Helper()
	k, ok := a.knownAddress(p.DeviceID)
	if !ok || k.IP != p.IP || k.Port != p.Port || k.PeerToken != "preserved" {
		t.Fatal("address or original binding not preserved")
	}
}

// Use two loopback interfaces. No network discovery leaves this process.
func TestLANAddressChangeAfterScan(t *testing.T) {
	for _, mode := range []string{"auto", "single", "all", "manual-scan"} {
		t.Run(mode, func(t *testing.T) {
			localDiscovery(t, 0)
			prev := subnetScanTargetsFn
			subnetScanTargetsFn = func() []string { return []string{"127.0.0.1"} }
			defer func() { subnetScanTargetsFn = prev }()
			a, b, c := testLANApp(t, "AAA"), testLANApp(t, "BBB"), testLANApp(t, "CCC")
			oldListener, e := net.Listen("tcp6", "[::1]:0")
			if e != nil {
				t.Skip("IPv6 loopback unavailable")
			}
			var moved atomic.Bool
			routerB, routerC := b.routes(), c.routes()
			old := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !moved.Load() {
					routerB.ServeHTTP(w, r)
					return
				}
				if r.Header.Get(syncPeerTokenHeader) != "" {
					t.Error("token sent to new occupant")
				}
				routerC.ServeHTTP(w, r)
			}))
			old.Listener.Close()
			old.Listener = oldListener
			old.Start()
			defer old.Close()
			port := oldListener.Addr().(*net.TCPAddr).Port
			saveLANPeer(t, a, DiscoveredPeer{DeviceID: "BBB", IP: "::1", Port: port})
			fresh := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !moved.Load() {
					w.WriteHeader(503)
					return
				}
				if mode != "manual-scan" && r.URL.Path == "/api/sync/info" {
					select {
					case <-time.After(1350 * time.Millisecond):
					case <-r.Context().Done():
						return
					}
				}
				routerB.ServeHTTP(w, r)
			}))
			a.port = fresh.Port
			views, _ := scanLocal(t, a, "?manual=1")
			if len(views) != 1 || !views[0].Online || views[0].IP != "::1" {
				t.Fatal("initial scan")
			}
			moved.Store(true)
			seedLAN(t, a, "example.epub", "sample", 1)
			switch mode {
			case "auto":
				a.mirrorLANBatch([]string{"example.epub"})
			case "manual-scan":
				scanLocal(t, a, "?manual=1")
				checkLANAddress(t, a, fresh)
				a.mirrorLANBatch([]string{"example.epub"})
			default:
				body := `{"deviceIds":["BBB"]}`
				if mode == "all" {
					body = `{"listed":["BBB"]}`
				}
				w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader(body))
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"syncedPeers":1`) {
					t.Fatal(w.Code, w.Body)
				}
			}
			checkLANAddress(t, a, fresh)
			checkLAN(t, b, "example.epub", "sample")
			// Even a later UDP announcement at B's previous address must not
			// silently enroll C into a second automatic batch.
			testLANPeers(t, fresh, DiscoveredPeer{DeviceID: "CCC", IP: "::1", Port: port, LANProtocol: lanProtocol})
			seedLAN(t, a, "second.epub", "second", 2)
			a.mirrorLANBatch([]string{"second.epub"})
			checkLAN(t, b, "second.epub", "second")
			for _, key := range []string{"example.epub", "second.epub"} {
				if _, _, ok, _ := c.readWebDavLocalFile(key); ok {
					t.Fatal("other device received data")
				}
			}
		})
	}
}

func TestLANAddressChangedWhileTransferring(t *testing.T) {
	for _, mode := range []string{"pull", "push", "lost-commit", "auto-pull", "read-repair"} {
		t.Run(mode, func(t *testing.T) {
			a, b, c := testLANApp(t, "AAA"), testLANApp(t, "BBB"), testLANApp(t, "CCC")
			const cut = 128 << 10
			data := strings.Repeat("changed address", 100000)
			key := "novel.epub"
			push := mode == "push" || mode == "lost-commit"
			if push {
				seedLAN(t, a, key, data, 1)
			} else {
				seedLAN(t, b, key, data, 1)
			}
			seedLAN(t, c, "third", "from C", 2)
			router := b.routes()
			var moved atomic.Bool
			var resumed atomic.Int64
			fresh := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == lanFileAPI && r.URL.Query().Get("path") == key {
					if r.Method == "GET" {
						if r.Header.Get("Range") != fmt.Sprintf("bytes=%d-", cut) {
							t.Error("wrong range", r.Header.Get("Range"))
						}
						resumed.Add(1)
					}
					if r.Method == "PUT" {
						if r.ContentLength != int64(len(data)-cut) {
							t.Error("unexpected upload", r.ContentLength)
						}
						resumed.Add(1)
					}
				}
				router.ServeHTTP(w, r)
			}))
			stale := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if moved.Load() {
					t.Error("stale endpoint used again")
					w.WriteHeader(409)
					return
				}
				if r.URL.Path == lanFileAPI {
					switch {
					case !push && r.Method == "GET":
						moved.Store(true)
						w.Header().Set("Content-Length", fmt.Sprint(len(data)))
						_, _ = w.Write([]byte(data[:cut]))
						return
					case mode == "push" && r.Method == "PUT" && r.URL.Query().Get("path") == key:
						r.Body = io.NopCloser(io.LimitReader(r.Body, cut))
						router.ServeHTTP(httptest.NewRecorder(), r)
						if got := fileLen(b.partFile(key, r.URL.Query().Get("sha"))); got != cut {
							t.Errorf("received prefix %d", got)
						}
						moved.Store(true)
						panic(http.ErrAbortHandler)
					case mode == "lost-commit" && r.Method == "POST":
						router.ServeHTTP(httptest.NewRecorder(), r)
						moved.Store(true)
						panic(http.ErrAbortHandler)
					}
				}
				router.ServeHTTP(w, r)
			}))
			saveLANPeer(t, a, stale)
			third := testLANServe(t, c, nil)
			testLANPeers(t)
			discoverAppUDPPeersFn = func(*App, int, time.Duration) ([]DiscoveredPeer, error) {
				current := stale
				if moved.Load() {
					current = fresh
				}
				return []DiscoveredPeer{current, third}, nil
			}
			if mode == "read-repair" {
				if e := a.healLAN(context.Background(), key); e != nil {
					t.Fatal(e)
				}
			} else if mode == "auto-pull" {
				a.mirrorLANBatch([]string{key})
			} else {
				req := httptest.NewRequest("POST", "/api/sync/run", strings.NewReader("{}"))
				req.RemoteAddr = "127.0.0.1:1000"
				req.Header.Set("Accept", lanStreamType)
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, req)
				d := json.NewDecoder(w.Body)
				var found, success bool
				for d.More() {
					var ev struct {
						lanEvent
						OK          bool
						SyncedPeers int
					}
					if e := d.Decode(&ev); e != nil {
						t.Fatal(e)
					}
					if ev.Phase == "重新查找设备" && ev.Peer > 0 && ev.Peers == 2 {
						found = true
					}
					if ev.Bytes > ev.Total || ev.Done > ev.Files {
						t.Fatalf("double counted retry: %+v", ev)
					}
					success = ev.OK && ev.SyncedPeers == 2
				}
				if !found || !success {
					t.Fatal(w.Code, found, success)
				}
				for _, app := range []*App{a, b, c} {
					checkLAN(t, app, "third", "from C")
				}
			}
			checkLANAddress(t, a, fresh)
			want := int64(1)
			if mode == "lost-commit" {
				want = 0
			}
			if !moved.Load() || resumed.Load() != want {
				t.Fatalf("resume requests %d want %d", resumed.Load(), want)
			}
			checkLAN(t, a, key, data)
			checkLAN(t, b, key, data)
			if mode != "read-repair" {
				checkLAN(t, c, key, data)
			}
		})
	}
}

func TestLANAddressSearchSleepAndCooldown(t *testing.T) {
	a := testLANApp(t, "A")
	testLANPeers(t)
	var scans atomic.Int32
	discoverSubnetPeersFn = func(ctx context.Context, _ int, _ string) ([]DiscoveredPeer, error) { scans.Add(1); return nil, nil }
	saveLANPeer(t, a, DiscoveredPeer{DeviceID: "B", IP: "127.0.0.1", Port: 1})
	a.setDeviceSleeping(true)
	a.mirrorLANBatch([]string{"test"})
	if scans.Load() != 0 {
		t.Fatal("sleep triggered scan")
	}
	a.setDeviceSleeping(false)
	a.discoverOnlineWebDavPeers(context.Background(), "")
	if scans.Load() != 0 {
		t.Fatal("ordinary probe triggered subnet search")
	}
	seedLAN(t, a, "test", "sample", 1)
	for i := 0; i < 3; i++ {
		a.mirrorLANBatch([]string{"test"})
	}
	if scans.Load() != 1 {
		t.Fatal("missing cooldown", scans.Load())
	}
}

func TestLANAddressIncomingAndSwappedPeers(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	pa, pb, pc := testLANServe(t, a, nil), testLANServe(t, b, nil), testLANServe(t, c, nil)
	a.port = pa.Port
	saveLANPeer(t, b, DiscoveredPeer{DeviceID: "A", IP: "127.0.0.1", Port: pc.Port})
	saveLANPeer(t, a, DiscoveredPeer{DeviceID: "B", IP: pc.IP, Port: pc.Port})
	saveLANPeer(t, a, DiscoveredPeer{DeviceID: "C", IP: pb.IP, Port: pb.Port})
	seedLAN(t, b, "B", "B", 1)
	seedLAN(t, c, "C", "C", 1)
	testLANPeers(t, pb, pc)
	w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader(`{"listed":["B","C"]}`))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"syncedPeers":2`) {
		t.Fatal(w.Code, w.Body)
	}
	checkLANAddress(t, a, pb)
	checkLANAddress(t, a, pc)
	checkLANAddress(t, b, pa)
	for _, app := range []*App{a, b, c} {
		checkLAN(t, app, "B", "B")
		checkLAN(t, app, "C", "C")
	}
	// Wrong caller claiming a known ID must not replace a good address.
	req := httptest.NewRequest("GET", lanListAPI, nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-Box-Sender", "A")
	req.Header.Set("X-Box-Port", fmt.Sprint(pc.Port))
	b.learnLANCaller(context.Background(), req)
	checkLANAddress(t, b, pa)
}

func TestLANAddressRetryBoundAndAuth(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	wrong := testLANServe(t, c, nil)
	wrong.DeviceID = "B"
	saveLANPeer(t, a, DiscoveredPeer{DeviceID: "B", IP: "127.0.0.1", Port: 1})
	testLANPeers(t, wrong)
	calls := 0
	discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) { calls++; return nil, nil }
	ctx := withLANMoves(context.Background(), false)
	for _, e := range []error{errLANChanged, errLANConflict, errLANSpace} {
		if _, ok := a.relocated(ctx, "B", "http://127.0.0.1:1", e); ok || calls != 0 {
			t.Fatal("retried a content error")
		}
	}
	for i := 0; i < 2; i++ {
		if _, ok := a.relocated(ctx, "B", "http://127.0.0.1:1", io.ErrUnexpectedEOF); ok {
			t.Fatal("accepted wrong ID")
		}
	}
	if calls != 1 {
		t.Fatal("repeated subnet search", calls)
	}
	a.clearRejectedLANToken(ctx, PeerView{DeviceID: "B", IP: wrong.IP, Port: wrong.Port})
	if a.getPeerToken("B") != "preserved" {
		t.Fatal("wrong device revoked pairing")
	}
	cancelled, cancel := context.WithCancel(withLANMoves(context.Background(), false))
	cancel()
	if _, ok := a.relocated(cancelled, "B", "http://127.0.0.1:1", io.ErrUnexpectedEOF); ok || calls != 1 {
		t.Fatal("retried after cancellation")
	}
	// A new address with PIN enabled must still use the original credential.
	token, e := b.issueTrustedPeerToken("A")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.setRequirePin(true, false); e != nil {
		t.Fatal(e)
	}
	if e = a.upsertKnownPeer(KnownPeer{DeviceID: "B", PeerToken: token}); e != nil {
		t.Fatal(e)
	}
	fresh := testLANServe(t, b, nil)
	fresh.RequirePin = true
	testLANPeers(t, fresh)
	seedLAN(t, a, "data", "test", 1)
	res, e := a.syncLAN(withLANMoves(context.Background(), false), "http://127.0.0.1:1", token, "B", "auto", nil)
	if e != nil || res.PushedFiles != 1 || a.getPeerToken("B") != token {
		t.Fatal("PIN relocation", e)
	}
	checkLAN(t, b, "data", "test")
}

func TestLANAddressSimultaneousMovesAndSleep(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	b1, c1 := testLANServe(t, b, nil), testLANServe(t, c, nil)
	testLANPeers(t, b1, c1)
	// B was paired before its first automatic sync. C is newly discovered.
	// Both need a successful sync marker to retain pending paths when offline.
	if err := a.upsertKnownPeer(KnownPeer{DeviceID: "B", IP: b1.IP, Port: b1.Port, PeerToken: "preserved"}); err != nil {
		t.Fatal(err)
	}
	seedLAN(t, a, "first", "first", 1)
	a.mirrorLANBatch([]string{"first"})
	for _, p := range []DiscoveredPeer{b1, c1} {
		if got, ok := a.knownAddress(p.DeviceID); !ok || got.Port != p.Port || got.LastSyncUnix == 0 {
			t.Fatal("first sync did not record peer")
		}
	}
	checkLANAddress(t, a, b1)
	b2, c2 := testLANServe(t, b, nil), testLANServe(t, c, nil)
	// Previously used addresses are now closed. Real discoveries are
	// stubbed; no test uses a physical interface.
	for _, p := range []DiscoveredPeer{b1, c1} {
		p.Port = 1
		saveLANPeer(t, a, p)
	}
	testLANPeers(t)
	calls := 0
	discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) {
		calls++
		return []DiscoveredPeer{c2, b2}, nil
	}
	seedLAN(t, a, "next", "sample", 2)
	a.mirrorLANBatch([]string{"next"})
	if calls != 1 {
		t.Fatal("did not share a single search", calls)
	}
	checkLANAddress(t, a, b2)
	checkLANAddress(t, a, c2)
	for _, app := range []*App{a, b, c} {
		checkLAN(t, app, "next", "sample")
	}
	// Suspension during a search must not start the retry or mutate the binding.
	ctx, done := a.lanContext(context.Background())
	defer done()
	ctx = withLANMoves(ctx, false)
	discoverSubnetPeersFn = func(c context.Context, _ int, _ string) ([]DiscoveredPeer, error) {
		a.setDeviceSleeping(true)
		select {
		case <-c.Done():
		case <-time.After(time.Second):
			t.Error("suspend did not cancel lookup")
		}
		return []DiscoveredPeer{b1}, nil
	}
	if _, ok := a.relocated(ctx, "B", lanBase(b2), io.ErrUnexpectedEOF); ok || !a.isDeviceSleeping() {
		t.Fatal("suspended retry continued")
	}
	checkLANAddress(t, a, b2)
}

func TestLANAddressTwoFailuresNoLoop(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	testLANPeers(t)
	var manifests atomic.Int32
	router := b.routes()
	broken := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == lanListAPI {
			manifests.Add(1)
			panic(http.ErrAbortHandler)
		}
		router.ServeHTTP(w, r)
	})
	first, second := testLANServe(t, b, broken), testLANServe(t, b, broken)
	testLANPeers(t, second)
	ctx := withLANMoves(context.Background(), false)
	if _, e := a.syncLAN(ctx, lanBase(first), "", "B", "auto", nil); e == nil || manifests.Load() != 2 {
		t.Fatal("expected exactly two attempts", manifests.Load(), e)
	}
}
