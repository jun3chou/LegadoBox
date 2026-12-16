package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Isolate the discovery tests from real LAN interfaces, including UDP.
func localDiscovery(t *testing.T, neighbors int, replies ...DiscoveredPeer) {
	t.Helper()
	prevHosts, prevUDP := manualSubnetTargets, discoverAppUDPPeersFn
	manualSubnetTargets = func() ([]string, int) { return []string{"127.0.0.1"}, neighbors }
	discoverAppUDPPeersFn = func(*App, int, time.Duration) ([]DiscoveredPeer, error) { return replies, nil }
	t.Cleanup(func() { manualSubnetTargets, discoverAppUDPPeersFn = prevHosts, prevUDP })
}

func scanLocal(t *testing.T, a *App, query string) ([]PeerView, *manualScanReport) {
	t.Helper()
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/api/sync/peers"+query, nil))
	var res struct {
		OK    bool
		Peers []PeerView
		Scan  *manualScanReport
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 || !res.OK {
		t.Fatalf("scan response status=%d err=%v", rec.Code, err)
	}
	if strings.Contains(rec.Body.String(), "test-secret") {
		t.Fatal("peer token leaked")
	}
	return res.Peers, res.Scan
}

func TestManualDiscoverySlowPeerAfterNetworkChange(t *testing.T) {
	localDiscovery(t, 1)
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/sync/info" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		time.Sleep(1350 * time.Millisecond) // longer than either automatic HTTP budget
		json.NewEncoder(w).Encode(DiscoveredPeer{DeviceID: "other", DeviceName: "Other", IP: "192.0.2.90", RequirePin: true})
	}))
	defer ts.Close()
	port := ts.Listener.Addr().(*net.TCPAddr).Port
	a := newTestAppNoPin(t.TempDir(), port, "daemon", "Local", 0)
	// Use a closed loopback endpoint to represent the previous network.
	stale, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	oldPort := stale.Addr().(*net.TCPAddr).Port
	stale.Close()
	if err := a.upsertKnownPeer(KnownPeer{DeviceID: "other", IP: "127.0.0.1", Port: oldPort, PeerToken: "test-secret", LastSeenUnix: 1}); err != nil {
		t.Fatal(err)
	}
	peers, scan := scanLocal(t, a, "?manual=1")
	if scan == nil || scan.Targets != 2 || scan.Attempts != 2 || scan.Retries != 0 || scan.Neighbors != 1 ||
		scan.Failures["connect_error"].Count != 1 || scan.ElapsedMS < 1300 || calls.Load() != 1 {
		t.Fatalf("unexpected scan %+v", scan)
	}
	if len(peers) != 1 || !peers[0].Online || peers[0].NeedsPin || !peers[0].RequirePin || peers[0].Port != port || peers[0].IP != "127.0.0.1" {
		t.Fatalf("wrong result %+v", peers)
	}
	kp := a.listKnownPeers()[0]
	if kp.PeerToken != "test-secret" || kp.Port != port || kp.LastSeenUnix <= 1 || kp.IP != "127.0.0.1" {
		t.Fatal("pairing or updated address lost")
	}
}

func TestManualDiscoveryRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		known, neighbor, recover, viaUDP bool
		wantCalls                        int32
	}{
		{"known recovers", true, false, true, false, 2},
		{"ARP recovers", false, true, true, false, 2},
		{"same host deduplicated", true, true, false, false, 2},
		{"no second subnet sweep", false, false, false, false, 1},
		{"UDP already found", true, true, false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 2 && tc.recover {
					json.NewEncoder(w).Encode(DiscoveredPeer{DeviceID: "other", RequirePin: true})
					return
				}
				http.Error(w, "test-secret", http.StatusServiceUnavailable)
			}))
			defer ts.Close()
			port := ts.Listener.Addr().(*net.TCPAddr).Port
			a := newTestAppNoPin(t.TempDir(), port, "daemon", "Local", 0)
			neighbors := 0
			if tc.neighbor {
				neighbors = 1
			}
			var udp []DiscoveredPeer
			if tc.viaUDP {
				udp = []DiscoveredPeer{{DeviceID: "other", IP: "127.0.0.1", Port: port, RequirePin: true}}
			}
			localDiscovery(t, neighbors, udp...)
			if tc.known {
				if err := a.upsertKnownPeer(KnownPeer{DeviceID: "other", IP: "127.0.0.1", Port: port, LastSeenUnix: 33}); err != nil {
					t.Fatal(err)
				}
			}
			peers, scan := scanLocal(t, a, "?manual=1")
			if scan == nil || calls.Load() != tc.wantCalls || scan.Attempts != int(tc.wantCalls) || scan.Retries != int(tc.wantCalls)-1 ||
				scan.Targets != 1 || scan.Failures["info_error"].Count < 1 {
				t.Fatalf("requests=%d report=%+v", calls.Load(), scan)
			}
			switch {
			case tc.recover || tc.viaUDP:
				if len(peers) != 1 || !peers[0].Online || !peers[0].NeedsPin {
					t.Fatalf("missing online peer %+v", peers)
				}
			case tc.known:
				if len(peers) != 1 || peers[0].Online || peers[0].LastSeenUnix != 33 {
					t.Fatalf("false last seen %+v", peers)
				}
			default:
				if len(peers) != 0 {
					t.Fatal("invented peer")
				}
			}
		})
	}
}

func TestManualDiscoveryAutomaticModeUnchanged(t *testing.T) {
	localDiscovery(t, 0)
	a := newTestAppNoPin(t.TempDir(), 9527, "daemon", "Local", 0)
	prev := discoverSubnetPeersFn
	defer func() { discoverSubnetPeersFn = prev }()
	discoverSubnetPeersFn = func(ctx context.Context, port int, selfID string) ([]DiscoveredPeer, error) {
		if end, ok := ctx.Deadline(); !ok || time.Until(end) > 2500*time.Millisecond {
			t.Error("unexpected automatic scan deadline")
		}
		return []DiscoveredPeer{{DeviceID: "quick"}}, nil
	}
	manualSubnetTargets = func() ([]string, int) { t.Error("manual scan during automatic refresh"); return nil, 0 }
	for _, q := range []string{"", "?manual=0"} {
		peers, scan := scanLocal(t, a, q)
		if scan != nil || len(peers) != 1 || peers[0].DeviceID != "quick" {
			t.Fatal("automatic scan changed")
		}
	}
}

func TestManualDiscoveryTargetsAndErrors(t *testing.T) {
	hosts := []string{"172.20.10.9", "172.20.10.3", "172.20.10.1"}
	targets := manualTargets(9527, []KnownPeer{{IP: hosts[1], Port: 9527, DeviceID: "other"}}, hosts, 2)
	if len(targets) != 3 || targets[0].knownID != "other" || !targets[0].neighbor || targets[1].ip != hosts[0] || !targets[1].neighbor || targets[2].neighbor {
		t.Fatalf("targets %+v", targets)
	}
	if probeFailure(&net.OpError{Op: "dial", Err: context.DeadlineExceeded}) != "connect_timeout" ||
		probeFailure(context.DeadlineExceeded) != "info_timeout" || probeFailure(errors.New("malformed response")) != "info_error" {
		t.Fatal("wrong failure stage")
	}
}

func TestManualDiscoveryBothDirectionsWithoutUDP(t *testing.T) {
	localDiscovery(t, 1)
	prev := deviceSerialFn
	defer func() { deviceSerialFn = prev }()
	start := func(serial string) *App {
		deviceSerialFn = func() string { return serial }
		a := newTestAppNoPin(t.TempDir(), 0, "daemon", serial, 0)
		server := httptest.NewServer(a.routes())
		t.Cleanup(server.Close)
		a.port = server.Listener.Addr().(*net.TCPAddr).Port
		return a
	}
	a, b := start("LOCAL_BOX_AAAA"), start("LOCAL_BOX_BBBB")
	// Both apps share one loopback IP. The subnet target points to self,
	// and the known endpoint at the other port must still be probed.
	for _, pair := range [][2]*App{{a, b}, {b, a}} {
		src, dst := pair[0], pair[1]
		if err := src.upsertKnownPeer(KnownPeer{DeviceID: dst.getDeviceID(), IP: "127.0.0.1", Port: dst.port}); err != nil {
			t.Fatal(err)
		}
		peers, scan := scanLocal(t, src, "?manual=1")
		if scan == nil || scan.Targets != 2 || scan.Retries != 0 || len(peers) != 1 || !peers[0].Online || peers[0].DeviceID != dst.getDeviceID() || peers[0].Port != dst.port {
			t.Fatalf("wrong remote peer: %+v; scan %+v", peers, scan)
		}
	}
}
