package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLANSlowPeerAfterManualScan(t *testing.T) {
	localDiscovery(t, 1)
	old := subnetScanTargetsFn
	subnetScanTargetsFn = func() []string { return []string{"127.0.0.1"} }
	defer func() { subnetScanTargetsFn = old }()
	b := testLANApp(t, "BBB")
	router := b.routes()
	peer := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/info" {
			select {
			case <-time.After(1350 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
			json.NewEncoder(w).Encode(DiscoveredPeer{DeviceID: "BBB", DeviceName: "Other", LANProtocol: lanProtocol})
			return
		}
		router.ServeHTTP(w, r)
	}))
	a := testLANApp(t, "AAA")
	a.port = peer.Port
	seedLAN(t, b, "file.epub", "first", 1)
	peers, scan := scanLocal(t, a, "?manual=1")
	if len(peers) != 1 || !peers[0].Online || peers[0].NeedsPin || peers[0].LANProtocol != lanProtocol {
		t.Fatal(peers)
	}
	t.Logf("manual online after %dms", scan.ElapsedMS)
	for i, body := range []string{`{"deviceIds":["BBB"],"direction":"auto"}`, `{}`} {
		if i == 1 {
			c := testLANApp(t, "CCC")
			seedLAN(t, c, "other.epub", "third", 2)
			cp := testLANServe(t, c, nil)
			discoverAppUDPPeersFn = func(*App, int, time.Duration) ([]DiscoveredPeer, error) { return []DiscoveredPeer{cp}, nil }
		}
		w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader(body))
		if w.Code != 200 || !strings.Contains(w.Body.String(), fmt.Sprintf(`"syncedPeers":%d`, i+1)) {
			t.Fatal(w.Code, w.Body)
		}
		checkLAN(t, a, "file.epub", "first")
		if i == 1 {
			checkLAN(t, b, "other.epub", "third")
		}
	}
}
func TestLANRetryRequiresFreshIdentity(t *testing.T) {
	a := testLANApp(t, "A")
	b := testLANApp(t, "B")
	peer := testLANServe(t, b, nil)
	peer.DeviceID = "old"
	a.lan.recent.remember(map[string]DiscoveredPeer{"old": peer})
	online := map[string]DiscoveredPeer{}
	a.lan.recent.retry(context.Background(), online, nil, nil)
	if len(online) != 0 {
		t.Fatal("reused IP accepted")
	}
}
func TestLANPreserveOldParts(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	payload := "last copy"
	part := a.partFile("novel.epub", fmt.Sprintf("%x", sha256.Sum256([]byte(payload))))
	if e := writeFileAtomic0600(part, []byte(payload)); e != nil {
		t.Fatal(e)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	if e := os.Chtimes(part, old, old); e != nil {
		t.Fatal(e)
	}
	release, e := a.lockPart("unrelated")
	if e != nil {
		t.Fatal(e)
	}
	release()
	if data, e := os.ReadFile(part); e != nil || string(data) != payload {
		t.Fatal("staged file expired")
	}
	seedLAN(t, b, "novel.epub", payload, 100)
	router := b.routes()
	p := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == lanFileAPI && r.Method == "GET" {
			t.Error("old part downloaded again")
		}
		router.ServeHTTP(w, r)
	}))
	if e := syncTestLAN(a, p); e != nil {
		t.Fatal(e)
	}
	checkLAN(t, a, "novel.epub", payload)
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("part not consumed")
	}
}
func TestLANReceiptAndCancellation(t *testing.T) {
	a := testLANApp(t, "A")
	ctx, done := a.lanContext(context.Background())
	if a.lan.busy.beginReceipt() {
		t.Fatal("automatic rendering overlaps transfer")
	}
	done()
	if !a.lan.busy.beginReceipt() {
		t.Fatal("receipt not released")
	}
	defer a.lan.busy.endReceipt()
	// Cancellation must release a transfer even while a render is running.
	returned := make(chan bool, 1)
	go func() { c, d := a.lanContext(ctx); defer d(); returned <- c.Err() != nil }()
	select {
	case ok := <-returned:
		if !ok {
			t.Fatal("not cancelled")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked")
	}
}
func TestLANUnclosedRun(t *testing.T) {
	a := testLANApp(t, "A")
	ctx, _ := a.trackLAN(context.Background(), "手动同步", "读取清单")
	markLAN(ctx, "传输")
	// Simulate a process restart by dropping the first owner's cleanup.
	_, finish := a.trackLAN(context.Background(), "自动同步", "读取清单")
	finish()
	if _, e := os.Stat(filepath.Join(a.lanDir(), "sync-active.json")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	data, e := os.ReadFile(filepath.Join(a.lanDir(), "sync-active-interrupted.json"))
	var saved lanCheckpoint
	if e != nil || json.Unmarshal(data, &saved) != nil || saved.Phase != "传输" || saved.Kind != "手动同步" || saved.At == "" {
		t.Fatal(e, string(data))
	}
}

func TestLANRollbackReturnsOnlyCopy(t *testing.T) {
	a := testLANApp(t, "A")
	seedLAN(t, a, "old.epub", "original", 1)
	// Force the third move to fail after one replacement and one new file.
	var changes []lanChange
	a.webdavMu.Lock()
	for _, p := range []string{"old.epub", "new.epub", "absent.epub"} {
		before, e := a.itemLocked(p)
		if e != nil {
			t.Fatal(e)
		}
		sum := checkDigest("payload" + p)
		part := a.partFile(p, sum)
		if p != "absent.epub" {
			if e = writeFileAtomic0600(part, []byte("payload"+p)); e != nil {
				t.Fatal(e)
			}
		}
		changes = append(changes, lanChange{Path: p, Before: before.lanVersion, After: before.next("B", sum, false), stage: part})
	}
	err := a.commitLocked(changes, false)
	a.webdavMu.Unlock()
	if err == nil {
		t.Fatal("expected rollback")
	}
	checkLAN(t, a, "old.epub", "original")
	if _, e := os.Stat(a.lanPath("new.epub")); !os.IsNotExist(e) {
		t.Fatal("partial publish")
	}
	for _, change := range changes[:2] {
		if b, e := os.ReadFile(change.stage); e != nil || string(b) != "payload"+change.Path {
			t.Fatal("failed to restore part", e)
		}
	}
}

func TestLANAllReportsVanishedPeer(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	testLANPeers(t, testLANServe(t, b, nil))
	w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader(`{"listed":["B","C"]}`))
	var result struct {
		OK                        bool
		SyncedPeers, TotalTargets int
		Outcomes                  []SyncPeerOutcome
	}
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.OK || result.SyncedPeers != 1 || result.TotalTargets != 2 || result.Outcomes[1].DeviceID != "C" || !strings.Contains(result.Outcomes[1].Error, "离线") {
		t.Fatal(w.Body)
	}
}
func TestLANTraceBoundedAndNoIdleWrites(t *testing.T) {
	a := testLANApp(t, "A")
	a.setDeviceSleeping(true)
	_, done := a.trackLAN(context.Background(), "手动同步", "读取清单")
	done()
	if _, err := os.Stat(filepath.Join(a.lanDir(), "sync-active.json")); !os.IsNotExist(err) {
		t.Fatal("marker during sleep")
	}
	a.setDeviceSleeping(false)
	ctx, finish := a.trackLAN(context.Background(), "手动同步", "读取清单")
	defer finish()
	for i := 0; i < 30; i++ {
		markLAN(ctx, fmt.Sprint(i))
	}
	if ctx.Value(lanTraceKey{}).(*lanTrace).writes != 12 {
		t.Fatal("unbounded writes")
	}
}
