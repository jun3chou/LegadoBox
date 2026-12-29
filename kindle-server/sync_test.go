package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBoxConfigUpgradePreservesFields(t *testing.T) {
	root := t.TempDir()
	cfgPath := configFilePath(root)
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"requirePin": false}`), 0o644); err != nil {
		t.Fatal(err)
	}

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TEST9876B09A" }
	defer func() { deviceSerialFn = origSerial }()

	app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
	if app.isPinRequired() {
		t.Fatalf("expected legacy requirePin=false to be preserved")
	}
	if app.getDeviceID() == "" || app.getSerialTail() != "B09A" {
		t.Fatalf("unexpected device identity: id=%q tail=%q", app.getDeviceID(), app.getSerialTail())
	}

	tok, err := app.issueTrustedPeerToken("kl-peer1")
	if err != nil || tok == "" {
		t.Fatalf("issueTrustedPeerToken: %v", err)
	}
	_, err = app.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.DeviceAlias = "客厅 PW5"
		cfg.KnownPeers = []KnownPeer{{DeviceID: "kl-peer1", IP: "192.168.1.50", Port: 9527, PeerToken: "abc"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := app.setRequirePin(true, true); err != nil {
		t.Fatal(err)
	}
	if _, err := app.setRequirePin(false, false); err != nil {
		t.Fatal(err)
	}
	cfg := loadBoxConfig(root)
	if cfg.DeviceAlias != "客厅 PW5" || cfg.TrustedPeers["kl-peer1"] != tok {
		t.Fatalf("sync config clobbered by setRequirePin: %+v", cfg)
	}
	if len(cfg.KnownPeers) != 1 || cfg.KnownPeers[0].DeviceID != "kl-peer1" || cfg.KnownPeers[0].PeerToken != "abc" {
		t.Fatalf("knownPeers clobbered by setRequirePin: %+v", cfg.KnownPeers)
	}
}

func TestWebDavProtocolAndStrongETag(t *testing.T) {
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	root := t.TempDir()
	// Enable PIN to verify loopback bypass + remote token/PIN auth.
	app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
	handler := app.routes()

	// Remote request without auth -> 401
	remoteReq := httptest.NewRequest("PROPFIND", "/webdav/", nil)
	remoteReq.RemoteAddr = "192.168.1.55:43210"
	remoteRec := httptest.NewRecorder()
	handler.ServeHTTP(remoteRec, remoteReq)
	if remoteRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for remote WebDAV without auth, got %d", remoteRec.Code)
	}

	// Remote request with issued peer token -> 200/207
	peerTok, _ := app.issueTrustedPeerToken("kl-remote")
	remoteAuthReq := httptest.NewRequest(http.MethodOptions, "/webdav/", nil)
	remoteAuthReq.RemoteAddr = "192.168.1.55:43210"
	remoteAuthReq.Header.Set(syncPeerTokenHeader, peerTok)
	enableTestLAN(t, app)
	defer waitLANIdle(t, app)
	remoteAuthRec := httptest.NewRecorder()
	handler.ServeHTTP(remoteAuthRec, remoteAuthReq)
	if remoteAuthRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for remote WebDAV with peer token, got %d", remoteAuthRec.Code)
	}

	// Loopback (127.0.0.1) passes without needing rotating PIN!
	ts := httptest.NewServer(handler)
	defer ts.Close()

	client := &http.Client{}
	doDAV := func(method, p string, body string, hdr map[string]string) (*http.Response, []byte) {
		var rBody io.Reader
		if body != "" {
			rBody = strings.NewReader(body)
		}
		req, err := http.NewRequest(method, ts.URL+p, rBody)
		if err != nil {
			t.Fatalf("NewRequest %s %s: %v", method, p, err)
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("Do %s %s: %v", method, p, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}

	// 1. OPTIONS
	resp, _ := doDAV(http.MethodOptions, "/webdav/", "", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("DAV"), "1") {
		t.Fatalf("unexpected OPTIONS response: status=%d DAV=%q", resp.StatusCode, resp.Header.Get("DAV"))
	}

	// 2. MKCOL checks (409 missing parent, 201 create, 405 duplicate)
	resp, _ = doDAV("MKCOL", "/webdav/kindle-legado/library_v1", "", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for missing parent, got %d", resp.StatusCode)
	}
	resp, _ = doDAV("MKCOL", "/webdav/kindle-legado", "", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for MKCOL kindle-legado, got %d", resp.StatusCode)
	}
	resp, _ = doDAV("MKCOL", "/webdav/kindle-legado", "", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for duplicate MKCOL, got %d", resp.StatusCode)
	}
	resp, _ = doDAV("MKCOL", "/webdav/kindle-legado/library_v1", "", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for nested MKCOL, got %d", resp.StatusCode)
	}

	// 3. PUT + Strong ETag + Conditional If-None-Match / If-Match
	resp, _ = doDAV(http.MethodPut, "/webdav/kindle-legado/library_v1/state.json", `{"v":1}`, map[string]string{"If-None-Match": "*"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on initial PUT, got %d", resp.StatusCode)
	}
	etag1 := resp.Header.Get("ETag")
	if etag1 == "" || strings.HasPrefix(etag1, "W/") || !strings.HasPrefix(etag1, `"`) {
		t.Fatalf("expected strong quoted ETag, got %q", etag1)
	}

	resp, _ = doDAV(http.MethodPut, "/webdav/kindle-legado/library_v1/state.json", `{"v":2}`, map[string]string{"If-None-Match": "*"})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on If-None-Match: *, got %d", resp.StatusCode)
	}
	resp, _ = doDAV(http.MethodPut, "/webdav/kindle-legado/library_v1/state.json", `{"v":2}`, map[string]string{"If-Match": `"wrong-etag"`})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on wrong If-Match, got %d", resp.StatusCode)
	}
	resp, _ = doDAV(http.MethodPut, "/webdav/kindle-legado/library_v1/state.json", `{"v":2}`, map[string]string{"If-Match": "W/" + etag1})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on weak ETag If-Match, got %d", resp.StatusCode)
	}
	resp, _ = doDAV(http.MethodPut, "/webdav/kindle-legado/library_v1/state.json", `{"v":2}`, map[string]string{"If-Match": etag1})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on matching If-Match, got %d", resp.StatusCode)
	}
	etag2 := resp.Header.Get("ETag")
	if etag2 == "" || etag2 == etag1 || strings.HasPrefix(etag2, "W/") {
		t.Fatalf("expected updated strong ETag, got %q (prev %q)", etag2, etag1)
	}

	// 4. GET & If-None-Match -> 304
	resp, body := doDAV(http.MethodGet, "/webdav/kindle-legado/library_v1/state.json", "", nil)
	if resp.StatusCode != http.StatusOK || string(body) != `{"v":2}` || resp.Header.Get("ETag") != etag2 {
		t.Fatalf("unexpected GET response: status=%d body=%q etag=%q", resp.StatusCode, string(body), resp.Header.Get("ETag"))
	}
	resp, _ = doDAV(http.MethodGet, "/webdav/kindle-legado/library_v1/state.json", "", map[string]string{"If-None-Match": etag2})
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 on matching If-None-Match, got %d", resp.StatusCode)
	}

	// 5. PROPFIND Depth 1 XML
	resp, propXML := doDAV("PROPFIND", "/webdav/kindle-legado/library_v1/", "", map[string]string{"Depth": "1"})
	if resp.StatusCode != http.StatusMultiStatus {
		t.Fatalf("expected 207 Multi-Status, got %d", resp.StatusCode)
	}
	var ms struct {
		Responses []struct {
			Href     string `xml:"DAV: href"`
			PropStat struct {
				Prop struct {
					GetContentLength *int64 `xml:"DAV: getcontentlength"`
					GetETag          string `xml:"DAV: getetag"`
				} `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	if err := xml.Unmarshal(propXML, &ms); err != nil {
		t.Fatalf("invalid PROPFIND XML: %v\n%s", err, string(propXML))
	}
	if len(ms.Responses) != 2 {
		t.Fatalf("expected 2 PROPFIND responses, got %d", len(ms.Responses))
	}

	// 6. DELETE with If-Match check
	resp, _ = doDAV(http.MethodDelete, "/webdav/kindle-legado/library_v1/state.json", "", map[string]string{"If-Match": etag1})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on stale DELETE If-Match, got %d", resp.StatusCode)
	}
	resp, _ = doDAV(http.MethodDelete, "/webdav/kindle-legado/library_v1/state.json", "", map[string]string{"If-Match": etag2})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on DELETE, got %d", resp.StatusCode)
	}

	// 7. Traversal rejected
	if _, ok := cleanWebDavRelPath("/webdav/../config.json"); ok {
		t.Fatalf("expected cleanWebDavRelPath to reject .. traversal")
	}

	// 8. ApplyLegadoWebDavConfig preserves androidProgress
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	_ = os.MkdirAll(inboxDir, 0o755)
	_ = os.WriteFile(filepath.Join(inboxDir, "webdav.json"), []byte(`{"androidProgress":{"directory":"legado","enabled":true}}`), 0o644)
	if err := ApplyLegadoWebDavConfig(root, 9527); err != nil {
		t.Fatalf("ApplyLegadoWebDavConfig: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(inboxDir, "webdav.json"))
	var saved map[string]any
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["androidProgress"] == nil || saved["allowHttp"] != true || saved["autoSync"] != true {
		t.Fatalf("unexpected saved webdav.json: %s", string(b))
	}
	st := ReadLegadoWebDavStatus(root, 9527)
	if !st.MatchesBox || !st.Configured {
		t.Fatalf("expected MatchesBox=true, got %+v", st)
	}
}

func TestWebDavLocalFirstAndDisabledPeer(t *testing.T) {
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	hubRoot := t.TempDir()
	nodeRoot := t.TempDir()

	hubApp := newTestAppNoPin(hubRoot, 0, "daemon", "HubKindle", 0)
	_ = hubApp.writeWebDavLocalFile("seed.txt", []byte("seed"), time.Now().Unix())
	hubTS := httptest.NewServer(hubApp.routes())
	defer hubTS.Close()
	defer hubApp.triggerShutdown()

	hubURL, _ := url.Parse(hubTS.URL)
	hubPort, _ := strconv.Atoi(hubURL.Port())
	hubApp.port = hubPort

	nodeApp := newTestAppNoPin(nodeRoot, 0, "daemon", "NodeKindle", 0)
	_, _ = nodeApp.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.LanSyncEnabled = true
		cfg.KnownPeers = []KnownPeer{{
			DeviceID: hubApp.getDeviceID(),
			IP:       hubURL.Hostname(),
			Port:     hubPort,
		}}
		return nil
	})
	nodeTS := httptest.NewServer(nodeApp.routes())
	defer nodeTS.Close()
	defer nodeApp.triggerShutdown()
	defer waitLANIdle(t, nodeApp)

	// An unrelated file cannot make a disabled peer the write destination.
	req, _ := http.NewRequest(http.MethodPut, nodeTS.URL+"/webdav/test.txt", strings.NewReader("hello-hub"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("X-LegadoBox-Proxy-Target") != "" {
		t.Fatalf("expected local 201 to Hub, got status=%d proxyTarget=%q", resp.StatusCode, resp.Header.Get("X-LegadoBox-Proxy-Target"))
	}

	if _, _, exists, _ := hubApp.readWebDavLocalFile("test.txt"); exists {
		t.Fatalf("unexpected test.txt on disabled peer")
	}
	if _, _, exists, _ := nodeApp.readWebDavLocalFile("test.txt"); !exists {
		t.Fatalf("expected test.txt on Node local store")
	}

	// Request carrying X-LegadoBox-Proxy-Hop must NOT be proxied again (loop guard).
	reqHop, _ := http.NewRequest(http.MethodPut, nodeTS.URL+"/webdav/local-only.txt", strings.NewReader("loop-stop"))
	reqHop.Header.Set(webdavProxyHopHeader, "1")
	respHop, err := http.DefaultClient.Do(reqHop)
	if err != nil {
		t.Fatal(err)
	}
	respHop.Body.Close()
	if respHop.StatusCode != http.StatusCreated || respHop.Header.Get("X-LegadoBox-Proxy-Target") != "" {
		t.Fatalf("expected local write when proxy hop header present, got status=%d target=%q", respHop.StatusCode, respHop.Header.Get("X-LegadoBox-Proxy-Target"))
	}
	if _, _, exists, _ := nodeApp.readWebDavLocalFile("local-only.txt"); !exists {
		t.Fatalf("expected local-only.txt on Node store")
	}
}

func setupKindleData(t *testing.T, root string, shelfJSON, v2Text string) {
	t.Helper()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if shelfJSON != "" {
		if err := os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(shelfJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if v2Text != "" {
		if err := os.WriteFile(filepath.Join(stateDir, "reading-time-v2"), []byte(v2Text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadingLedgerCRDTThreeKindles(t *testing.T) {
	origRunning := isLegadoRunningFn
	running := false
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")

	rootA := t.TempDir()
	deviceSerialFn = func() string { return "SERIAL_AAAA_1001" }
	setupKindleData(t, rootA,
		`[{"id":"idA","name":"三体","source":"local-book","bookUrl":"local://hash_shared","lastOpened":100}]`,
		fmt.Sprintf("1 600\n%s 600\nyears\n%s 600\nbooks\nidA 600 \"三体\"\t%s:600\n", today, year, today),
	)
	appA := newTestAppNoPin(rootA, 9527, "daemon", "KindleA", 0)

	rootB := t.TempDir()
	deviceSerialFn = func() string { return "SERIAL_BBBB_2002" }
	setupKindleData(t, rootB,
		`[{"id":"idB","name":"三体","source":"local-book","bookUrl":"local://hash_shared","lastOpened":200},{"id":"idB2","name":"沙丘","source":"local-book","bookUrl":"local://hash_dune","lastOpened":150}]`,
		fmt.Sprintf("1 1200\n%s 1200\nyears\n%s 1200\nbooks\nidB 900 \"三体\"\t%s:900\nidB2 300 \"沙丘\"\t%s:300\n", today, year, today, today),
	)
	appB := newTestAppNoPin(rootB, 9527, "daemon", "KindleB", 0)

	rootC := t.TempDir()
	deviceSerialFn = func() string { return "SERIAL_CCCC_3003" }
	setupKindleData(t, rootC,
		`[{"id":"idC","name":"三体","source":"local-book","bookUrl":"local://hash_shared","lastOpened":300}]`,
		fmt.Sprintf("1 450\n%s 450\nyears\n%s 450\nbooks\nidC 450 \"三体\"\t%s:450\n", today, year, today),
	)
	appC := newTestAppNoPin(rootC, 9527, "daemon", "KindleC", 0)

	for round := 0; round < 3; round++ {
		lA, _ := appA.getExportableReadingLedger()
		if _, _, _, err := appB.MergeReadingLedger(lA); err != nil {
			t.Fatal(err)
		}
		lB, _ := appB.getExportableReadingLedger()
		if _, _, _, err := appA.MergeReadingLedger(lB); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := appC.MergeReadingLedger(lB); err != nil {
			t.Fatal(err)
		}
		lC, _ := appC.getExportableReadingLedger()
		if _, _, _, err := appA.MergeReadingLedger(lC); err != nil {
			t.Fatal(err)
		}
		lA, _ = appA.getExportableReadingLedger()
		if _, _, _, err := appB.MergeReadingLedger(lA); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name string
		root string
		id   string
	}{
		{"A", rootA, "idA"},
		{"B", rootB, "idB"},
		{"C", rootC, "idC"},
	} {
		st := ReadLegadoReadingStats(tc.root, time.Now())
		if st.TotalSec != 2250 || st.TodaySec != 2250 {
			t.Fatalf("Kindle %s expected 2250s total/today, got total=%d today=%d", tc.name, st.TotalSec, st.TodaySec)
		}
		if len(st.TopBooksTotal) < 1 || st.TopBooksTotal[0].ID != tc.id || st.TopBooksTotal[0].TotalSec != 1950 {
			t.Fatalf("Kindle %s expected shared book mapped to %s with 1950s, got %+v", tc.name, tc.id, st.TopBooksTotal)
		}
	}

	if err := os.WriteFile(filepath.Join(rootA, "kindle-legado", "data", "source-state", "reading-time-v2"),
		[]byte(fmt.Sprintf("1 2550\n%s 2550\nyears\n%s 2550\nbooks\nidA 2250 \"三体\"\t%s:2250\n", today, year, today)), 0o644); err != nil {
		t.Fatal(err)
	}
	running = true
	lA, _ := appA.getExportableReadingLedger()
	_, _, flushed, err := appB.MergeReadingLedger(lA)
	if err != nil {
		t.Fatal(err)
	}
	if flushed || !appB.isPendingReadingFlush() {
		t.Fatalf("expected deferred flush while kindle-legado is running")
	}
	if diskSt := ReadLegadoReadingStats(rootB, time.Now()); diskSt.TotalSec != 2250 {
		t.Fatalf("expected disk untouched while running, got %d", diskSt.TotalSec)
	}
	mergedView, summaries, pend := appB.getMergedReadingStats(time.Now())
	if !pend || mergedView.TotalSec != 2550 || len(summaries) != 3 {
		t.Fatalf("expected merged view=2550 pending=true 3 devices, got total=%d pend=%v devs=%d", mergedView.TotalSec, pend, len(summaries))
	}

	if err := os.WriteFile(filepath.Join(rootB, "kindle-legado", "data", "source-state", "reading-time-v2"),
		[]byte(fmt.Sprintf("1 2370\n%s 2370\nyears\n%s 2370\nbooks\nidB 2070 \"三体\"\t%s:2070\nidB2 300 \"沙丘\"\t%s:300\n", today, year, today, today)), 0o644); err != nil {
		t.Fatal(err)
	}
	running = false
	didFlush, err := appB.FlushPendingReadingTime()
	if err != nil || !didFlush {
		t.Fatalf("expected FlushPendingReadingTime to succeed, didFlush=%v err=%v", didFlush, err)
	}
	finalB := ReadLegadoReadingStats(rootB, time.Now())
	if finalB.TotalSec != 2670 || appB.isPendingReadingFlush() {
		t.Fatalf("expected final B total=2670 and pending=false, got %d pend=%v", finalB.TotalSec, appB.isPendingReadingFlush())
	}
}

func TestMultiKindleNoPinAndPinReuseSync(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	var discoveredPeers []DiscoveredPeer
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return append([]DiscoveredPeer(nil), discoveredPeers...), nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	origSubnet := discoverSubnetPeersFn
	discoverSubnetPeersFn = func(_ context.Context, _ int, _ string) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverSubnetPeersFn = origSubnet }()

	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	today := time.Now().Format("20060102")
	year := time.Now().Format("2006")

	// Kindle A (no PIN)
	rootA := t.TempDir()
	deviceSerialFn = func() string { return "KINDLE_A_1111" }
	setupKindleData(t, rootA,
		`[{"id":"a1","name":"百年孤独","source":"local-book","bookUrl":"local://hash_100y","lastOpened":100}]`,
		fmt.Sprintf("1 300\n%s 300\nyears\n%s 300\nbooks\na1 300 \"百年孤独\"\t%s:300\n", today, year, today),
	)
	appA := newTestAppNoPin(rootA, 0, "daemon", "KindleA", 0)
	enableTestLAN(t, appA)
	tsA := httptest.NewServer(appA.routes())
	defer tsA.Close()
	uA, _ := url.Parse(tsA.URL)
	pA, _ := strconv.Atoi(uA.Port())
	appA.port = pA
	_ = appA.writeWebDavLocalFile("kindle-legado/library_v1/book1.json", []byte(`{"chapter":5,"offset":42}`), time.Now().Unix())

	// Kindle B (no PIN -> syncs directly WITHOUT any pairing or password!)
	rootB := t.TempDir()
	deviceSerialFn = func() string { return "KINDLE_B_2222" }
	setupKindleData(t, rootB,
		`[{"id":"b1","name":"百年孤独","source":"local-book","bookUrl":"local://hash_100y","lastOpened":200}]`,
		fmt.Sprintf("1 500\n%s 500\nyears\n%s 500\nbooks\nb1 500 \"百年孤独\"\t%s:500\n", today, year, today),
	)
	appB := newTestAppNoPin(rootB, 0, "daemon", "KindleB", 0)
	enableTestLAN(t, appB)
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()
	uB, _ := url.Parse(tsB.URL)
	pB, _ := strconv.Atoi(uB.Port())
	appB.port = pB

	// Manual endpoint must be removed (404).
	respRemoved, err := http.Post(tsA.URL+"/api/sync/peers/manual", "application/json", strings.NewReader(`{"ip":"127.0.0.1","port":9527}`))
	if err != nil {
		t.Fatal(err)
	}
	respRemoved.Body.Close()
	if respRemoved.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for removed /api/sync/peers/manual, got %d", respRemoved.StatusCode)
	}

	// Auto-discovery finds Kindle B via LAN scan.
	peerB := appB.buildSelfPeerInfo()
	peerB.IP = uB.Hostname()
	peerB.Port = pB
	discoveredPeers = []DiscoveredPeer{peerB}

	respPeers, err := http.Get(tsA.URL + "/api/sync/peers")
	if err != nil {
		t.Fatal(err)
	}
	var peersRes struct {
		OK    bool       `json:"ok"`
		Peers []PeerView `json:"peers"`
	}
	_ = json.NewDecoder(respPeers.Body).Decode(&peersRes)
	respPeers.Body.Close()
	if respPeers.StatusCode != http.StatusOK || !peersRes.OK || len(peersRes.Peers) != 1 || peersRes.Peers[0].DeviceID != appB.getDeviceID() || !peersRes.Peers[0].Online {
		t.Fatalf("expected auto-discovered online Kindle B, got status=%d %+v", respPeers.StatusCode, peersRes)
	}

	// Sync A <-> B directly without any PIN or sync key!
	respSyncB, err := http.Post(tsA.URL+"/api/sync/run", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	syncBBody, _ := io.ReadAll(respSyncB.Body)
	respSyncB.Body.Close()
	if respSyncB.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 zero-config sync with no-PIN Kindle B, got %d: %s", respSyncB.StatusCode, string(syncBBody))
	}
	if stB := ReadLegadoReadingStats(rootB, time.Now()); stB.TotalSec != 500 {
		t.Fatalf("expected Kindle B local reading-time-v2 untouched (500s) without legacy reading-merge, got %d", stB.TotalSec)
	}
	if gotDAV, _, exists, _ := appB.readWebDavLocalFile("kindle-legado/library_v1/book1.json"); !exists || string(gotDAV) != `{"chapter":5,"offset":42}` {
		t.Fatalf("expected WebDAV synced to Kindle B, exists=%v body=%q", exists, string(gotDAV))
	}

	// Kindle C (PIN enabled -> reuses Kindle C's existing 4-digit PIN once, then silent PeerToken!)
	rootC := t.TempDir()
	deviceSerialFn = func() string { return "KINDLE_C_3333" }
	setupKindleData(t, rootC,
		`[{"id":"c1","name":"百年孤独","source":"local-book","bookUrl":"local://hash_100y","lastOpened":300}]`,
		fmt.Sprintf("1 200\n%s 200\nyears\n%s 200\nbooks\nc1 200 \"百年孤独\"\t%s:200\n", today, year, today),
	)
	appC := NewApp(rootC, 0, "daemon", "KindleC", 0)
	enableTestLAN(t, appC)
	tsC := httptest.NewServer(appC.routes())
	defer tsC.Close()
	uC, _ := url.Parse(tsC.URL)
	pC, _ := strconv.Atoi(uC.Port())
	appC.port = pC
	pinC := appC.currentPin()

	// Wrong PIN must fail 401.
	badPin := "0000"
	if pinC == "0000" {
		badPin = "9999"
	}
	badPairBody, _ := json.Marshal(map[string]any{"ip": uC.Hostname(), "port": pC, "pin": badPin})
	respBad, err := http.Post(tsA.URL+"/api/sync/peers/pair", "application/json", bytes.NewReader(badPairBody))
	if err != nil {
		t.Fatal(err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong PIN on Kindle C, got %d", respBad.StatusCode)
	}

	// Correct PIN saves silent PeerToken on A, then syncs A <-> C without PIN again.
	goodPairBody, _ := json.Marshal(map[string]any{"ip": uC.Hostname(), "port": pC, "pin": pinC})
	respPair, err := http.Post(tsA.URL+"/api/sync/peers/pair", "application/json", bytes.NewReader(goodPairBody))
	if err != nil {
		t.Fatal(err)
	}
	respPair.Body.Close()
	if respPair.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid PIN on Kindle C, got %d", respPair.StatusCode)
	}
	if appA.getPeerToken(appC.getDeviceID()) == "" {
		t.Fatalf("expected PeerToken saved silently for Kindle C")
	}

	syncCBody, _ := json.Marshal(map[string]any{"deviceIds": []string{appC.getDeviceID()}})
	respSyncC, err := http.Post(tsA.URL+"/api/sync/run", "application/json", bytes.NewReader(syncCBody))
	if err != nil {
		t.Fatal(err)
	}
	syncCBytes, _ := io.ReadAll(respSyncC.Body)
	respSyncC.Body.Close()
	if respSyncC.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 syncing with PIN-trusted Kindle C, got %d: %s", respSyncC.StatusCode, string(syncCBytes))
	}
	if stC := ReadLegadoReadingStats(rootC, time.Now()); stC.TotalSec != 200 {
		t.Fatalf("expected Kindle C local reading-time-v2 untouched (200s) without legacy reading-merge, got %d", stC.TotalSec)
	}
	if gotDAV, _, exists, _ := appC.readWebDavLocalFile("kindle-legado/library_v1/book1.json"); !exists || string(gotDAV) != `{"chapter":5,"offset":42}` {
		t.Fatalf("expected WebDAV synced to Kindle C, exists=%v body=%q", exists, string(gotDAV))
	}

	// DELETE /api/sync/peers removes a known peer cleanly.
	delReq, _ := http.NewRequest(http.MethodDelete, tsA.URL+"/api/sync/peers?deviceId="+url.QueryEscape(appC.getDeviceID()), nil)
	respDel, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	respDel.Body.Close()
	if respDel.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting known peer, got %d", respDel.StatusCode)
	}
	for _, kp := range appA.listKnownPeers() {
		if kp.DeviceID == appC.getDeviceID() {
			t.Fatalf("expected Kindle C removed from knownPeers, still present: %+v", kp)
		}
	}
}

func TestLanSyncToggleBackupRestoreWebDav(t *testing.T) {
	root := t.TempDir()
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origJSON := `{
  "url": "https://dav.jianguoyun.com/dav/legado",
  "username": "alice@example.com",
  "password": "secret-app-password",
  "autoSync": true,
  "allowHttp": false,
  "androidProgress": {
    "directory": "legado-custom",
    "paragraphIndent": "  ",
    "showChapterTitle": false,
    "inlineImages": true
  }
}`
	if err := os.WriteFile(filepath.Join(inboxDir, "webdav.json"), []byte(origJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	getSyncCfgLanEnabled := func() bool {
		resp, err := http.Get(ts.URL + "/api/sync/config")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var cfgRes struct {
			OK             bool `json:"ok"`
			LanSyncEnabled bool `json:"lanSyncEnabled"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&cfgRes); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || !cfgRes.OK {
			t.Fatalf("expected 200 ok from /api/sync/config, got %d %+v", resp.StatusCode, cfgRes)
		}
		return cfgRes.LanSyncEnabled
	}

	// 0. Fresh App must default LAN sync to OFF.
	if getSyncCfgLanEnabled() {
		t.Fatalf("expected lanSyncEnabled=false by default")
	}

	// 1. Toggle ON -> backs up external WebDAV and writes 127.0.0.1:9527/webdav
	rOn, err := http.Post(ts.URL+"/api/sync/apply-legado-webdav", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var onRes struct {
		OK             bool               `json:"ok"`
		Enabled        bool               `json:"enabled"`
		LanSyncEnabled bool               `json:"lanSyncEnabled"`
		LegadoWebDav   LegadoWebDavStatus `json:"legadoWebdav"`
	}
	_ = json.NewDecoder(rOn.Body).Decode(&onRes)
	rOn.Body.Close()
	if rOn.StatusCode != http.StatusOK || !onRes.OK || !onRes.Enabled || !onRes.LanSyncEnabled || !onRes.LegadoWebDav.MatchesBox {
		t.Fatalf("expected LAN sync enabled and matchesBox=true, got status=%d %+v", rOn.StatusCode, onRes)
	}
	if !getSyncCfgLanEnabled() {
		t.Fatalf("expected lanSyncEnabled=true after enabling")
	}

	// 2. Toggle OFF -> restores original external WebDAV and preserves androidProgress
	rOff, err := http.Post(ts.URL+"/api/sync/apply-legado-webdav", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatal(err)
	}
	var offRes struct {
		OK               bool               `json:"ok"`
		Enabled          bool               `json:"enabled"`
		LanSyncEnabled   bool               `json:"lanSyncEnabled"`
		RestoredExternal bool               `json:"restoredExternal"`
		LegadoWebDav     LegadoWebDavStatus `json:"legadoWebdav"`
	}
	_ = json.NewDecoder(rOff.Body).Decode(&offRes)
	rOff.Body.Close()
	if rOff.StatusCode != http.StatusOK || !offRes.OK || offRes.Enabled || offRes.LanSyncEnabled || !offRes.RestoredExternal || offRes.LegadoWebDav.MatchesBox {
		t.Fatalf("expected LAN sync disabled and external restored, got status=%d %+v", rOff.StatusCode, offRes)
	}
	if getSyncCfgLanEnabled() {
		t.Fatalf("expected lanSyncEnabled=false after disabling")
	}

	b, _ := os.ReadFile(filepath.Join(inboxDir, "webdav.json"))
	var restored map[string]any
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if restored["url"] != "https://dav.jianguoyun.com/dav/legado" ||
		restored["username"] != "alice@example.com" ||
		restored["password"] != "secret-app-password" {
		t.Fatalf("external WebDAV not properly restored: %s", string(b))
	}
	ap, _ := restored["androidProgress"].(map[string]any)
	if ap == nil || ap["directory"] != "legado-custom" || ap["inlineImages"] != true {
		t.Fatalf("androidProgress not preserved on restore: %s", string(b))
	}

	// 3. Toggle ON then OFF when there is NO external WebDAV -> clears url cleanly
	_ = os.Remove(filepath.Join(inboxDir, "webdav.json"))
	rOn2, _ := http.Post(ts.URL+"/api/sync/apply-legado-webdav", "application/json", strings.NewReader(`{"enabled":true}`))
	rOn2.Body.Close()
	rOff2, _ := http.Post(ts.URL+"/api/sync/apply-legado-webdav", "application/json", strings.NewReader(`{"enabled":false}`))
	var off2Res struct {
		RestoredExternal bool               `json:"restoredExternal"`
		LegadoWebDav     LegadoWebDavStatus `json:"legadoWebdav"`
	}
	_ = json.NewDecoder(rOff2.Body).Decode(&off2Res)
	rOff2.Body.Close()
	if off2Res.RestoredExternal || off2Res.LegadoWebDav.Configured || off2Res.LegadoWebDav.MatchesBox {
		t.Fatalf("expected clean cleared WebDAV when no prior external config, got %+v", off2Res)
	}

	// 4. Fresh App whose inbox/webdav.json already points to local box without lanSyncEnabled=true must still report false.
	rootLocal := t.TempDir()
	inboxLocal := filepath.Join(rootLocal, "kindle-legado", "inbox")
	if err := os.MkdirAll(inboxLocal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inboxLocal, "webdav.json"), []byte(`{"url":"http://127.0.0.1:9527/webdav","autoSync":true,"allowHttp":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	appLocal := newTestAppNoPin(rootLocal, 9527, "manual", "Kindle", time.Hour)
	tsLocal := httptest.NewServer(appLocal.routes())
	defer tsLocal.Close()
	rLocal, err := http.Get(tsLocal.URL + "/api/sync/config")
	if err != nil {
		t.Fatal(err)
	}
	var localRes struct {
		OK             bool `json:"ok"`
		LanSyncEnabled bool `json:"lanSyncEnabled"`
	}
	if err := json.NewDecoder(rLocal.Body).Decode(&localRes); err != nil {
		rLocal.Body.Close()
		t.Fatal(err)
	}
	rLocal.Body.Close()
	if rLocal.StatusCode != http.StatusOK || !localRes.OK || localRes.LanSyncEnabled {
		t.Fatalf("expected lanSyncEnabled=false without explicit enable even when webdav.json matches box, got status=%d %+v", rLocal.StatusCode, localRes)
	}
}

func TestParseKindleReginfoDeviceNameAndDisplay(t *testing.T) {
	// 1. Java .properties formats: ASCII, Chinese \uXXXX, UTF-16 surrogate pair emoji, escaped punctuation, comments.
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "ascii properties",
			raw:  "#Mon Jul 29 22:44:35 GMT+02:00 2019\ngivenName=Alice\ndeviceName=My PW5\nuserName=Alice\n",
			want: "My PW5",
		},
		{
			name: "chinese unicode escape",
			raw:  "# comment\ndeviceName=June\\u7684 Kindle\n",
			want: "June的 Kindle",
		},
		{
			name: "utf16 surrogate pair emoji",
			raw:  "deviceName=Kindle \\uD83D\\uDCD6\n",
			want: "Kindle 📖",
		},
		{
			name: "escaped delimiters and continuation",
			raw:  "! header\ndeviceName = Foo\\=Bar\\:Baz\\\\Qux \\\n   \\u4E66\\u623F\n",
			want: "Foo=Bar:Baz\\Qux 书房",
		},
		{
			name: "legacy xml fallback",
			raw:  `<response><user_device_name>Alice&apos;s Kindle</user_device_name></response>`,
			want: "Alice's Kindle",
		},
		{
			name: "empty or unregistered",
			raw:  "# unregistered\nuserId=\ndeviceName=\n",
			want: "",
		},
	}
	for _, tc := range cases {
		if got := parseKindleReginfoDeviceName([]byte(tc.raw)); got != tc.want {
			t.Errorf("%s: parseKindleReginfoDeviceName = %q, want %q", tc.name, got, tc.want)
		}
	}

	// 2. displayDeviceName precedence: DeviceAlias > nativeDeviceNameFn > ModelCode · SerialTail fallback.
	origSerial := deviceSerialFn
	origNative := nativeDeviceNameFn
	defer func() {
		deviceSerialFn = origSerial
		nativeDeviceNameFn = origNative
	}()

	deviceSerialFn = func() string { return "G001TEST9876B09A" }
	nativeName := "June的 Kindle"
	nativeDeviceNameFn = func() string { return nativeName }

	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	if got := app.displayDeviceName(); got != "June的 Kindle" {
		t.Fatalf("expected native device name, got %q", got)
	}

	// Custom alias overrides native name.
	_, err := app.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.DeviceAlias = "自定义备注名"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := app.displayDeviceName(); got != "自定义备注名" {
		t.Fatalf("expected DeviceAlias to override native name, got %q", got)
	}

	// Clearing alias & native name falls back to ModelCode · SerialTail.
	_, err = app.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.DeviceAlias = ""
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nativeName = ""
	if got := app.displayDeviceName(); !strings.HasSuffix(got, " · B09A") || got == " · B09A" {
		t.Fatalf("expected fallback ending with \" · B09A\", got %q", got)
	}
}

func TestUDPDiscoveryViaListenerSocket(t *testing.T) {
	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	deviceSerialFn = func() string { return "UDP_LISTENER_AAAA" }
	appA := newTestAppNoPin(t.TempDir(), 9527, "daemon", "KindleA", 0)
	pcA, err := startDiscoveryListener("127.0.0.1:0", appA)
	if err != nil {
		t.Fatalf("startDiscoveryListener A: %v", err)
	}
	defer pcA.Close()

	deviceSerialFn = func() string { return "UDP_LISTENER_BBBB" }
	appB := newTestAppNoPin(t.TempDir(), 9527, "daemon", "KindleB", 0)
	pcB, err := startDiscoveryListener("127.0.0.1:0", appB)
	if err != nil {
		t.Fatalf("startDiscoveryListener B: %v", err)
	}
	defer pcB.Close()

	portA := pcA.LocalAddr().(*net.UDPAddr).Port
	portB := pcB.LocalAddr().(*net.UDPAddr).Port

	peers, err := appA.discoverUDPViaTargets([]net.IP{net.IPv4(127, 0, 0, 1)}, nil, portB, 1200*time.Millisecond)
	if err != nil {
		t.Fatalf("discoverUDPViaTargets B: %v", err)
	}
	if len(peers) != 1 || peers[0].DeviceID != appB.getDeviceID() || peers[0].IP != "127.0.0.1" {
		t.Fatalf("expected to discover KindleB via listener socket, got %+v", peers)
	}

	selfPeers, err := appA.discoverUDPViaTargets([]net.IP{net.IPv4(127, 0, 0, 1)}, nil, portA, 300*time.Millisecond)
	if err != nil {
		t.Fatalf("discoverUDPViaTargets self: %v", err)
	}
	if len(selfPeers) != 0 {
		t.Fatalf("expected self probe to be filtered out, got %+v", selfPeers)
	}
}

func TestDiscoverSubnetPeersTCP(t *testing.T) {
	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	deviceSerialFn = func() string { return "SUBNET_SCAN_AAAA" }
	appA := newTestAppNoPin(t.TempDir(), 0, "daemon", "KindleA", 0)

	deviceSerialFn = func() string { return "SUBNET_SCAN_BBBB" }
	appB := newTestAppNoPin(t.TempDir(), 0, "daemon", "KindleB", 0)
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()
	uB, _ := url.Parse(tsB.URL)
	pB, _ := strconv.Atoi(uB.Port())
	appB.port = pB

	origTargetsFn := subnetScanTargetsFn
	subnetScanTargetsFn = func() []string { return []string{"127.0.0.1"} }
	defer func() { subnetScanTargetsFn = origTargetsFn }()

	peers, err := DiscoverSubnetPeersTCP(context.Background(), pB, appA.getDeviceID())
	if err != nil {
		t.Fatalf("DiscoverSubnetPeersTCP: %v", err)
	}
	if len(peers) != 1 || peers[0].DeviceID != appB.getDeviceID() || peers[0].IP != "127.0.0.1" || peers[0].Port != pB {
		t.Fatalf("expected KindleB from TCP subnet scan, got %+v", peers)
	}

	selfPeers, err := DiscoverSubnetPeersTCP(context.Background(), pB, appB.getDeviceID())
	if err != nil {
		t.Fatalf("DiscoverSubnetPeersTCP self: %v", err)
	}
	if len(selfPeers) != 0 {
		t.Fatalf("expected self filtered from TCP subnet scan, got %+v", selfPeers)
	}
}

func TestParseARPNeighborsAndExpandSubnet(t *testing.T) {
	arpSample := `IP address       HW type     Flags       HW address            Mask     Device
192.168.0.1      0x1         0x2         aa:bb:cc:dd:ee:01     *        wlan0
192.168.0.102    0x1         0x2         aa:bb:cc:dd:ee:02     *        wlan0
192.168.0.103    0x1         0x2         aa:bb:cc:dd:ee:03     *        wlan0
192.168.0.104    0x1         0x0         00:00:00:00:00:00     *        wlan0
192.168.0.105    0x1         0x2         00:00:00:00:00:00     *        wlan0
192.168.15.2     0x1         0x2         aa:bb:cc:dd:ee:04     *        usb0
8.8.8.8          0x1         0x2         aa:bb:cc:dd:ee:05     *        wlan0
192.168.0.102    0x1         0x2         aa:bb:cc:dd:ee:02     *        wlan0
`
	local := map[string]bool{"192.168.0.103": true}
	arpGot := parseARPNeighbors([]byte(arpSample), local, "wlan0")
	wantARP := []string{"192.168.0.1", "192.168.0.102"}
	if strings.Join(arpGot, ",") != strings.Join(wantARP, ",") {
		t.Fatalf("parseARPNeighbors = %v, want %v", arpGot, wantARP)
	}

	_, net24, _ := net.ParseCIDR("192.168.0.103/24")
	net24.IP = net.ParseIP("192.168.0.103").To4()
	hosts24 := expandSubnetHosts(net24, local)
	if len(hosts24) != 253 || hosts24[0] != "192.168.0.1" || hosts24[len(hosts24)-1] != "192.168.0.254" {
		t.Fatalf("unexpected /24 hosts: len=%d first=%q last=%q", len(hosts24), hosts24[0], hosts24[len(hosts24)-1])
	}

	_, net29, _ := net.ParseCIDR("192.168.1.10/29")
	net29.IP = net.ParseIP("192.168.1.10").To4()
	hosts29 := expandSubnetHosts(net29, map[string]bool{"192.168.1.10": true})
	want29 := "192.168.1.9,192.168.1.11,192.168.1.12,192.168.1.13,192.168.1.14"
	if strings.Join(hosts29, ",") != want29 {
		t.Fatalf("unexpected /29 hosts: %v", hosts29)
	}

	_, net16, _ := net.ParseCIDR("10.20.30.40/16")
	net16.IP = net.ParseIP("10.20.30.40").To4()
	hosts16 := expandSubnetHosts(net16, map[string]bool{"10.20.30.40": true})
	if len(hosts16) != 253 || hosts16[0] != "10.20.30.1" || hosts16[len(hosts16)-1] != "10.20.30.254" {
		t.Fatalf("unexpected clamped /16 hosts: len=%d first=%q last=%q", len(hosts16), hosts16[0], hosts16[len(hosts16)-1])
	}
}

func TestWebUIRemovedManualPeer(t *testing.T) {
	idxBytes, err := webAssetsFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read web/index.html: %v", err)
	}
	appBytes, err := webAssetsFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read web/app.js: %v", err)
	}
	syncBytes, err := webAssetsFS.ReadFile("web/app-sync.js")
	if err != nil {
		t.Fatalf("read web/app-sync.js: %v", err)
	}
	idx := string(idxBytes)
	js := string(appBytes) + "\n" + string(syncBytes)

	for _, forbidden := range []string{"syncManualBox", "toggleManualPeerBox", "addManualPeer", "/api/sync/peers/manual", "removeManualPeer"} {
		if strings.Contains(idx, forbidden) {
			t.Errorf("web/index.html still contains %q", forbidden)
		}
		if strings.Contains(js, forbidden) {
			t.Errorf("web/app.js still contains %q", forbidden)
		}
	}
	if !strings.Contains(js, "removeKnownPeer") || !strings.Contains(js, "/api/sync/peers?deviceId=") {
		t.Errorf("web/app.js missing removeKnownPeer / DELETE /api/sync/peers?deviceId=")
	}
}

func TestReadingLedgerReclassifyExtraSecOnCommaFix(t *testing.T) {
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "SERIAL_KARA_0001" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	now := time.Date(2026, 12, 7, 12, 16, 0, 0, time.Local)
	d2 := now.AddDate(0, 0, -2).Format("20060102")
	d1 := now.AddDate(0, 0, -1).Format("20060102")
	d0 := now.Format("20060102")

	v2Text := fmt.Sprintf("1 5638\n%s 1800\n%s 1600\n%s 2238\nyears\n2026 5638\nbooks\nb1 5638 \"卡拉马佐夫兄弟（套装上下册）\"\t%s:1800,%s:1600,%s:2238\n",
		d2, d1, d0, d2, d1, d0)
	setupKindleData(t, root,
		`[{"id":"b1","name":"卡拉马佐夫兄弟（套装上下册）","source":"local-book","bookUrl":"local://hash_kara","lastOpened":200}]`,
		v2Text,
	)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleA", 0)
	selfID := app.getDeviceID()
	const canon = "local://hash_kara"

	// Simulate an older ledger created before comma-separated book daily entries were parsed:
	// all 5638s lived in ExtraSec with empty Daily.
	seedLedger := ReadingLedger{
		Version:  1,
		Revision: 1,
		Devices: map[string]*DeviceReadingContrib{
			selfID: {
				DeviceID: selfID,
				Daily:    map[string]int64{d2: 1800, d1: 1600, d0: 2238},
				Books: map[string]*BookTimeContrib{
					canon: {
						Key:        canon,
						LastBookID: "b1",
						Name:       "卡拉马佐夫兄弟（套装上下册）",
						ExtraSec:   5638,
						Daily:      map[string]int64{},
					},
				},
			},
		},
		LastObserved: &ReadingSnapshot{
			TotalSec: 5638,
			Daily:    map[string]int64{d2: 1800, d1: 1600, d0: 2238},
			Books: map[string]*BookTimeContrib{
				canon: {
					Key:        canon,
					LastBookID: "b1",
					Name:       "卡拉马佐夫兄弟（套装上下册）",
					ExtraSec:   5638,
					Daily:      map[string]int64{},
				},
			},
		},
	}
	if err := saveReadingLedger(root, seedLedger); err != nil {
		t.Fatal(err)
	}

	if err := app.IngestLocalReadingTime(); err != nil {
		t.Fatalf("IngestLocalReadingTime: %v", err)
	}

	ledger := loadReadingLedger(root)
	bk := ledger.Devices[selfID].Books[canon]
	if bk == nil || bk.ExtraSec != 0 || sumDailyMap(bk.Daily) != 5638 {
		t.Fatalf("expected ExtraSec reclassified to 0 and daily=5638, got %+v", bk)
	}

	mergedDoc := app.buildMergedReadingV2(ledger)
	stats, ok := parseReadingStatsV2(FormatReadingTimeV2(mergedDoc), ReadLegadoShelf(root), now)
	if !ok {
		t.Fatal("parseReadingStatsV2 failed on merged doc")
	}
	if stats.TotalSec != 5638 || len(stats.TopBooksRecent) != 1 {
		t.Fatalf("expected TotalSec=5638 and 1 recent book, got total=%d recent=%+v", stats.TotalSec, stats.TopBooksRecent)
	}
	if stats.TopBooksRecent[0].TotalSec != 5638 || stats.TopBooksRecent[0].RecentSec != 5638 {
		t.Fatalf("expected TotalSec=5638 and RecentSec=5638 without double-counting, got %+v", stats.TopBooksRecent[0])
	}
}

func TestKindleLegadoReadingTimeV2StrictCompatibilityAndCaps(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001STRICTCOMPAT01" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	const shelfHexID = "0123456789abcdef0123456789abcdef"
	setupKindleData(t, root,
		fmt.Sprintf(`[{"id":%q,"name":"三体","source":"local-book","bookUrl":"local://hash_santi","lastOpened":200}]`, shelfHexID),
		"",
	)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleA", 0)
	selfID := app.getDeviceID()

	// Build 950 days spanning 7 years (2020..2026)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	daily950 := make(map[string]int64, 950)
	bookDaily950 := make(map[string]int64, 950)
	var sum950 int64
	// Ensure 7 distinct years plus 950 daily points
	baseDate := time.Date(2024, 5, 1, 0, 0, 0, 0, time.Local)
	for i := 0; i < 944; i++ {
		d := baseDate.AddDate(0, 0, i).Format("20060102")
		daily950[d] = 60
		bookDaily950[d] = 60
		sum950 += 60
	}
	for _, oldDate := range []string{"20200101", "20210101", "20220101", "20230101", "20230601", "20231201"} {
		daily950[oldDate] = 60
		bookDaily950[oldDate] = 60
		sum950 += 60
	}
	if len(daily950) != 950 {
		t.Fatalf("expected 950 unique days, got %d", len(daily950))
	}

	longTitle := strings.Repeat("超长书名测试", 30) + "\t\n\"\\📚"
	ledger := ReadingLedger{
		Version:  1,
		Revision: 1,
		Devices: map[string]*DeviceReadingContrib{
			selfID: {
				DeviceID: selfID,
				Daily:    daily950,
				Books: map[string]*BookTimeContrib{
					"local://hash_santi": {
						Key:        "local://hash_santi",
						LastBookID: shelfHexID,
						Name:       "三体",
						Daily:      bookDaily950,
					},
					"local://zero_book": {
						Key:        "local://zero_book",
						LastBookID: "ffffffffffffffffffffffffffffffff",
						Name:       "零时长书",
						ExtraSec:   0,
						Daily:      map[string]int64{},
					},
				},
			},
			"ext:weread": {
				DeviceID: "ext:weread",
				Daily:    map[string]int64{"20261208": 300},
				Books: map[string]*BookTimeContrib{
					"ext:weread:abc123456789": {
						Key:        "ext:weread:abc123456789",
						LastBookID: "ext_weread_abc123456789", // legacy non-32-hex
						Name:       longTitle,
						ExtraSec:   300,
						Daily:      map[string]int64{"20261208": 300},
					},
				},
			},
			"kl-peer-2": {
				DeviceID: "kl-peer-2",
				Daily:    map[string]int64{"20261209": 120},
				Books: map[string]*BookTimeContrib{
					"local://other_kindle_only": {
						Key:        "local://other_kindle_only",
						LastBookID: shelfHexID, // collides with local shelf book ID
						Name:       "另一台设备的书",
						Daily:      map[string]int64{"20261209": 120},
					},
				},
			},
		},
	}
	if err := saveReadingLedger(root, ledger); err != nil {
		t.Fatal(err)
	}

	mergedDoc := app.buildMergedReadingV2(ledger)
	diskBytes := FormatReadingTimeV2(mergedDoc)

	if err := ValidateKindleLegadoReadingTimeV2(diskBytes); err != nil {
		t.Fatalf("FormatReadingTimeV2 failed strict kindle-legado 0.4.0 validation: %v\npayload:\n%s", err, string(diskBytes))
	}

	parsed, ok := ParseReadingTimeV2Full(diskBytes)
	if !ok {
		t.Fatal("ParseReadingTimeV2Full failed on generated payload")
	}
	wantTotal := sum950 + 300 + 120
	if parsed.TotalSec != wantTotal {
		t.Fatalf("expected lifetime TotalSec=%d preserved on disk, got %d", wantTotal, parsed.TotalSec)
	}
	if len(parsed.Daily) != legadoV2MaxDailyEntries {
		t.Fatalf("expected disk daily entries capped at %d, got %d", legadoV2MaxDailyEntries, len(parsed.Daily))
	}
	if len(parsed.Years) != legadoV2MaxYearEntries {
		t.Fatalf("expected disk years entries capped at %d, got %d", legadoV2MaxYearEntries, len(parsed.Years))
	}
	// Only 3 non-zero books should remain (zero_book omitted), and all IDs must be 32 lowercase hex and distinct
	if len(parsed.Books) != 3 {
		t.Fatalf("expected 3 non-zero books (zero_book omitted), got %d: %+v", len(parsed.Books), parsed.Books)
	}
	for id, bk := range parsed.Books {
		if !isValidLegadoBookID(id) {
			t.Fatalf("expected 32-hex ID, got %q", id)
		}
		if len(bk.Name) > legadoV2MaxBookNameBytes {
			t.Fatalf("expected book name <= %d bytes, got %d", legadoV2MaxBookNameBytes, len(bk.Name))
		}
		if len(bk.Daily) > legadoV2MaxBookDailyEntries {
			t.Fatalf("expected book daily capped at %d, got %d", legadoV2MaxBookDailyEntries, len(bk.Daily))
		}
	}
	if parsed.Books[shelfHexID] == nil || parsed.Books[shelfHexID].Name != "三体" {
		t.Fatalf("expected local shelf book preserved under %s, got %+v", shelfHexID, parsed.Books[shelfHexID])
	}

	// Verify LegadoBox Web UI stats remain lossless (>930 days, >5 years)
	stats, _, _ := app.getMergedReadingStats(now)
	if stats.TotalSec != wantTotal || len(stats.Daily) != 952 || len(stats.Years) != 7 {
		t.Fatalf("expected lossless Web UI stats (total=%d, days=952, years=7), got total=%d days=%d years=%d",
			wantTotal, stats.TotalSec, len(stats.Daily), len(stats.Years))
	}
}

func TestReadingTimeV2AutoRepairOnStartupAndSync(t *testing.T) {
	origRunning := isLegadoRunningFn
	running := false
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origRunning }()

	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001AUTOREPAIR01" }
	defer func() { deviceSerialFn = origSerial }()

	const shelfHexID = "abcdef0123456789abcdef0123456789"
	brokenV2 := "1 1500\n20261209 1500\nyears\n2026 1500\nbooks\n" +
		shelfHexID + " 600 \"本地书\"\t20261209:600\n" +
		"ext_weread_a1b2c3d4e5f6 500 \"微信读书外部书\"\t20261209:500\n" +
		"local_hash_1234567890abc 400 \"另一台Kindle的书\"\t20261209:400\n"

	if err := ValidateKindleLegadoReadingTimeV2([]byte(brokenV2)); err == nil {
		t.Fatal("expected ValidateKindleLegadoReadingTimeV2 to reject broken reading-time-v2")
	}

	// Case 1: Startup repair deferred while kindle-legado is running, then flushed on exit
	root1 := t.TempDir()
	setupKindleData(t, root1,
		fmt.Sprintf(`[{"id":%q,"name":"本地书","source":"local-book","bookUrl":"local://hash_local","lastOpened":100}]`, shelfHexID),
		brokenV2,
	)
	app1 := newTestAppNoPin(root1, 9527, "daemon", "Kindle1", 0)
	running = true
	repaired, err := app1.RepairReadingTimeV2IfNeeded()
	if err != nil {
		t.Fatalf("RepairReadingTimeV2IfNeeded while running failed: %v", err)
	}
	if repaired || !app1.isPendingReadingFlush() {
		t.Fatalf("expected deferred repair (repaired=false, pendingFlush=true), got repaired=%v pending=%v", repaired, app1.isPendingReadingFlush())
	}
	v2Path1 := filepath.Join(root1, "kindle-legado", "data", "source-state", "reading-time-v2")
	raw1, _ := os.ReadFile(v2Path1)
	if string(raw1) != brokenV2 {
		t.Fatalf("expected disk untouched while kindle-legado running")
	}

	running = false
	flushed, err := app1.FlushPendingReadingTime()
	if err != nil || !flushed {
		t.Fatalf("FlushPendingReadingTime failed: flushed=%v err=%v", flushed, err)
	}
	repairedBytes1, err := os.ReadFile(v2Path1)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateKindleLegadoReadingTimeV2(repairedBytes1); err != nil {
		t.Fatalf("repaired reading-time-v2 failed strict validation: %v\n%s", err, string(repairedBytes1))
	}
	// Verify no double counting and no spurious diff on subsequent ingest
	if err := app1.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}
	st1 := ReadLegadoReadingStats(root1, time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local))
	if st1.TotalSec != 1500 || len(st1.TopBooksTotal) != 3 {
		t.Fatalf("expected preserved total=1500 and 3 books after repair, got total=%d books=%+v", st1.TotalSec, st1.TopBooksTotal)
	}

	// Case 2: MergeReadingLedger repairs disk even when remote ledger adds zero new seconds
	root2 := t.TempDir()
	setupKindleData(t, root2,
		fmt.Sprintf(`[{"id":%q,"name":"本地书","source":"local-book","bookUrl":"local://hash_local","lastOpened":100}]`, shelfHexID),
		brokenV2,
	)
	app2 := newTestAppNoPin(root2, 9527, "daemon", "Kindle2", 0)
	if err := app2.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}
	emptyRemote := ReadingLedger{Version: 1, Devices: map[string]*DeviceReadingContrib{}}
	_, _, flushed2, err := app2.MergeReadingLedger(emptyRemote)
	if err != nil || !flushed2 {
		t.Fatalf("expected MergeReadingLedger to repair broken disk file (flushed=%v err=%v)", flushed2, err)
	}
	v2Path2 := filepath.Join(root2, "kindle-legado", "data", "source-state", "reading-time-v2")
	repairedBytes2, err := os.ReadFile(v2Path2)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateKindleLegadoReadingTimeV2(repairedBytes2); err != nil {
		t.Fatalf("MergeReadingLedger repaired reading-time-v2 failed strict validation: %v\n%s", err, string(repairedBytes2))
	}
	st2 := ReadLegadoReadingStats(root2, time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local))
	if st2.TotalSec != 1500 || len(st2.TopBooksTotal) != 3 {
		t.Fatalf("expected preserved total=1500 and 3 books after merge repair, got total=%d books=%+v", st2.TotalSec, st2.TopBooksTotal)
	}
}

func TestMergeReadingLedgerDevicesMergesYearly(t *testing.T) {
	dst := ReadingLedger{
		Version: 1,
		Devices: map[string]*DeviceReadingContrib{
			"ext:weread": {
				DeviceID: "ext:weread",
				Books: map[string]*BookTimeContrib{
					"title:三体": {
						Key:      "title:三体",
						Name:     "三体",
						ExtraSec: 5000,
						Yearly:   map[string]int64{"2026": 3000},
					},
				},
			},
		},
	}
	remote := ReadingLedger{
		Version: 1,
		Devices: map[string]*DeviceReadingContrib{
			"ext:weread": {
				DeviceID: "ext:weread",
				Books: map[string]*BookTimeContrib{
					"title:三体": {
						Key:      "title:三体",
						Name:     "三体",
						ExtraSec: 7000,
						Yearly:   map[string]int64{"2026": 4500, "2025": 2500},
					},
					"title:白鹿原": {
						Key:      "title:白鹿原",
						Name:     "白鹿原",
						ExtraSec: 2000,
						Yearly:   map[string]int64{"2026": 2000},
					},
				},
			},
		},
	}
	if changed := mergeReadingLedgerDevices(dst, remote); !changed {
		t.Fatalf("expected mergeReadingLedgerDevices to report changed=true")
	}
	santi := dst.Devices["ext:weread"].Books["title:三体"]
	if santi.ExtraSec != 7000 || santi.Yearly["2026"] != 4500 || santi.Yearly["2025"] != 2500 {
		t.Fatalf("unexpected merged santi yearly: %+v", santi)
	}
	bailu := dst.Devices["ext:weread"].Books["title:白鹿原"]
	if bailu == nil || bailu.Yearly["2026"] != 2000 {
		t.Fatalf("unexpected copied bailu yearly: %+v", bailu)
	}
}

func TestWebDavGet404CrossPeerFallbackAndLocalHeal(t *testing.T) {
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	rootA := t.TempDir()
	deviceSerialFn = func() string { return "WEBDAV_HEAL_AAAA" }
	appA := newTestAppNoPin(rootA, 0, "daemon", "KindleA", 0)
	t.Cleanup(appA.triggerShutdown)
	_ = appA.writeWebDavLocalFile("kindle-legado/legado/files_v1/book4.mobi", []byte("mobi-book-4-payload"), time.Now().Unix()-120)
	_ = appA.writeWebDavLocalFile("kindle-legado/legado/files_v1/book5.mobi", []byte("mobi-book-5-payload"), time.Now().Unix()-120)
	tsA := httptest.NewServer(appA.routes())
	defer tsA.Close()
	uA, _ := url.Parse(tsA.URL)
	pA, _ := strconv.Atoi(uA.Port())
	appA.port = pA

	rootB := t.TempDir()
	deviceSerialFn = func() string { return "WEBDAV_HEAL_BBBB" }
	appB := newTestAppNoPin(rootB, 0, "daemon", "KindleB", 0)
	t.Cleanup(appB.triggerShutdown)
	// Give Kindle B a higher WebDavRev without book4.mobi or book5.mobi (split-brain Hub scenario).
	_ = appB.writeWebDavLocalFile("kindle-legado/legado/shelf_data_v1.json", []byte(`{"rev":98}`), time.Now().Unix())
	_ = appB.writeWebDavLocalFile("kindle-legado/legado/library_v1.json", []byte(`{"rev":99}`), time.Now().Unix()+60)
	_ = appB.writeWebDavLocalFile("kindle-legado/legado/rev_bump.txt", []byte("bump"), time.Now().Unix())
	if appB.getWebDavRev() <= appA.getWebDavRev() {
		t.Fatalf("expected appB WebDavRev (%d) > appA WebDavRev (%d)", appB.getWebDavRev(), appA.getWebDavRev())
	}
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()
	uB, _ := url.Parse(tsB.URL)
	pB, _ := strconv.Atoi(uB.Port())
	appB.port = pB

	_, _ = appA.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.LanSyncEnabled = true
		cfg.KnownPeers = []KnownPeer{{DeviceID: appB.getDeviceID(), IP: uB.Hostname(), Port: pB}}
		return nil
	})
	_, _ = appB.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.LanSyncEnabled = true
		cfg.KnownPeers = []KnownPeer{{DeviceID: appA.getDeviceID(), IP: uA.Hostname(), Port: pA}}
		return nil
	})

	// 1. Kindle B lacks book4.mobi locally -> fetches from online Kindle A, returns 200 with ETag, and heals locally.
	respB, err := http.Get(tsB.URL + "/webdav/kindle-legado/legado/files_v1/book4.mobi")
	if err != nil {
		t.Fatal(err)
	}
	bodyB, _ := io.ReadAll(respB.Body)
	respB.Body.Close()
	if respB.StatusCode != http.StatusOK || string(bodyB) != "mobi-book-4-payload" || respB.Header.Get("ETag") == "" {
		t.Fatalf("expected 200 healed book4.mobi from Kindle A, got status=%d etag=%q body=%q", respB.StatusCode, respB.Header.Get("ETag"), string(bodyB))
	}
	if healed, _, exists, _ := appB.readWebDavLocalFile("kindle-legado/legado/files_v1/book4.mobi"); !exists || string(healed) != "mobi-book-4-payload" {
		t.Fatalf("expected book4.mobi cached locally on Kindle B, exists=%v body=%q", exists, string(healed))
	}

	// 2. A local GET must use the local copy regardless of a peer’s aggregate revision.
	respA, err := http.Get(tsA.URL + "/webdav/kindle-legado/legado/files_v1/book5.mobi")
	if err != nil {
		t.Fatal(err)
	}
	bodyA, _ := io.ReadAll(respA.Body)
	respA.Body.Close()
	if respA.StatusCode != http.StatusOK || string(bodyA) != "mobi-book-5-payload" {
		t.Fatalf("expected 200 local fallback for book5.mobi on Kindle A after Hub 404, got status=%d body=%q", respA.StatusCode, string(bodyA))
	}
}

func TestWebDavPutAutoMirrorsCatalogAndIfNewerGuard(t *testing.T) {
	testLANPeers(t)
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	origSerial := deviceSerialFn
	defer func() { deviceSerialFn = origSerial }()

	rootA := t.TempDir()
	deviceSerialFn = func() string { return "WEBDAV_MIRROR_AAAA" }
	appA := newTestAppNoPin(rootA, 0, "daemon", "KindleA", 0)
	t.Cleanup(appA.triggerShutdown)
	tsA := httptest.NewServer(appA.routes())
	defer tsA.Close()
	uA, _ := url.Parse(tsA.URL)
	pA, _ := strconv.Atoi(uA.Port())
	appA.port = pA

	rootB := t.TempDir()
	deviceSerialFn = func() string { return "WEBDAV_MIRROR_BBBB" }
	appB := newTestAppNoPin(rootB, 0, "daemon", "KindleB", 0)
	t.Cleanup(appB.triggerShutdown)
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()
	uB, _ := url.Parse(tsB.URL)
	pB, _ := strconv.Atoi(uB.Port())
	appB.port = pB

	_, _ = appA.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.LanSyncEnabled = true
		cfg.KnownPeers = []KnownPeer{{DeviceID: appB.getDeviceID(), IP: uB.Hostname(), Port: pB}}
		return nil
	})
	_, _ = appB.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.LanSyncEnabled = true
		cfg.KnownPeers = []KnownPeer{{DeviceID: appA.getDeviceID(), IP: uA.Hostname(), Port: pA}}
		return nil
	})

	// A publishes its catalogue automatically. B fetches the original only on GET.
	_ = appA.writeWebDavLocalFile("kindle-legado/legado/seed.txt", []byte("seed"), time.Now().Unix()+10)

	defer waitLANIdle(t, appA)
	putReq, _ := http.NewRequest(http.MethodPut, tsA.URL+"/webdav/kindle-legado/legado/files_v1/auto.mobi", strings.NewReader("auto-mirrored-mobi"))
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on PUT auto.mobi, got %d", putResp.StatusCode)
	}

	waitLANIdle(t, appA)
	if fileExists(appB.lanPath(editsDir + "files_v1/auto.mobi")) {
		t.Fatal("mirror copied the original")
	}
	list := testLANReq(appB, "PROPFIND", "/webdav/legado/books/", nil)
	if list.Code != 207 || !strings.Contains(list.Body.String(), "auto.mobi") {
		t.Fatal(list.Code, list.Body)
	}
	got := testLANReq(appB, "GET", "/webdav/legado/books/auto.mobi", nil)
	if got.Code != 200 || got.Body.String() != "auto-mirrored-mobi" {
		t.Fatal(got.Code, got.Body)
	}

	// ifNewer=1 guard must not overwrite newer local file with older payload.
	newerTime := time.Now().Unix() + 100
	_ = appB.writeWebDavLocalFile("kindle-legado/legado/library_v1.json", []byte(`{"version":"newer"}`), newerTime)

	staleURL := fmt.Sprintf("%s/api/sync/peer/webdav-file?path=%s&mtime=%d&ifNewer=1",
		tsB.URL, url.QueryEscape("kindle-legado/legado/library_v1.json"), newerTime-50)
	staleReq, _ := http.NewRequest(http.MethodPut, staleURL, strings.NewReader(`{"version":"stale"}`))
	staleResp, err := http.DefaultClient.Do(staleReq)
	if err != nil {
		t.Fatal(err)
	}
	staleResp.Body.Close()
	// Legacy peers cannot prove the target revision. Fail closed.
	if staleResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected legacy write rejection, got %d", staleResp.StatusCode)
	}
	cur, _, _, _ := appB.readWebDavLocalFile("kindle-legado/legado/library_v1.json")
	if string(cur) != `{"version":"newer"}` {
		t.Fatalf("expected newer library_v1.json preserved, got %q", string(cur))
	}
}

func TestWebDavPutAutoCreatesMissingParentDir(t *testing.T) {
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	root := t.TempDir()
	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	t.Cleanup(app.triggerShutdown)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/webdav/kindle-legado/legado/files_v1/direct.azw3", strings.NewReader("direct-azw3"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 when PUT creates missing parent dirs, got %d", resp.StatusCode)
	}
	got, _, exists, _ := app.readWebDavLocalFile("kindle-legado/legado/files_v1/direct.azw3")
	if !exists || string(got) != "direct-azw3" {
		t.Fatalf("expected direct.azw3 written, exists=%v body=%q", exists, string(got))
	}
}

func TestEnsureBoxIdentitySelfHealsCopiedConfigAndMigratesOwnLedger(t *testing.T) {
	t.Run("heals mismatched deviceId, cleans self peer entries, and migrates own ledger", func(t *testing.T) {
		root := t.TempDir()
		serial := "G090TEST000008PQ"
		expectedID := generateDeviceID(serial)

		origSerial := deviceSerialFn
		deviceSerialFn = func() string { return serial }
		defer func() { deviceSerialFn = origSerial }()

		cfg := BoxConfig{
			RequirePin:     boolPtr(false),
			LanSyncEnabled: true,
			DeviceID:       "kl-copied-from-a",
			TrustedPeers: map[string]string{
				expectedID:      "self-stale-tok",
				"kl-peer-other": "other-tok",
			},
			KnownPeers: []KnownPeer{
				{DeviceID: expectedID, IP: "192.168.0.105", Port: 9527},
				{DeviceID: "kl-peer-other", IP: "192.168.0.200", Port: 9527, PeerToken: "p-tok"},
			},
		}
		if err := saveBoxConfig(root, cfg); err != nil {
			t.Fatal(err)
		}

		ledger := ReadingLedger{
			Version:  1,
			Revision: 5,
			Devices: map[string]*DeviceReadingContrib{
				"kl-copied-from-a": {
					DeviceID:   "kl-copied-from-a",
					SerialTail: "08PQ",
					Daily:      map[string]int64{"20261210": 1800},
					Books:      make(map[string]*BookTimeContrib),
				},
			},
		}
		if err := saveReadingLedger(root, ledger); err != nil {
			t.Fatal(err)
		}

		app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
		t.Cleanup(app.triggerShutdown)

		if app.getDeviceID() != expectedID {
			t.Fatalf("expected self-healed deviceId %q, got %q", expectedID, app.getDeviceID())
		}
		saved := loadBoxConfig(root)
		if saved.DeviceID != expectedID {
			t.Fatalf("expected persisted deviceId %q, got %q", expectedID, saved.DeviceID)
		}
		if len(saved.KnownPeers) != 1 || saved.KnownPeers[0].DeviceID != "kl-peer-other" {
			t.Fatalf("expected self peer removed and kl-peer-other kept, got %+v", saved.KnownPeers)
		}
		if _, hasSelf := saved.TrustedPeers[expectedID]; hasSelf {
			t.Fatalf("expected self TrustedPeers entry cleaned, got %+v", saved.TrustedPeers)
		}
		if saved.TrustedPeers["kl-peer-other"] != "other-tok" {
			t.Fatalf("expected kl-peer-other token preserved, got %+v", saved.TrustedPeers)
		}

		migrated := loadReadingLedger(root)
		if _, oldExists := migrated.Devices["kl-copied-from-a"]; oldExists {
			t.Fatalf("expected old self deviceId removed from ledger, got %+v", migrated.Devices)
		}
		own := migrated.Devices[expectedID]
		if own == nil || own.DeviceID != expectedID || own.Daily["20261210"] != 1800 {
			t.Fatalf("expected migrated own ledger entry under %q with 1800s, got %+v", expectedID, own)
		}
	})

	t.Run("does not rename copied remote ledger entry with different serialTail", func(t *testing.T) {
		root := t.TempDir()
		serial := "G090TEST00009999"
		expectedID := generateDeviceID(serial)

		origSerial := deviceSerialFn
		deviceSerialFn = func() string { return serial }
		defer func() { deviceSerialFn = origSerial }()

		if err := saveBoxConfig(root, BoxConfig{
			RequirePin: boolPtr(false),
			DeviceID:   "kl-copied-from-a",
		}); err != nil {
			t.Fatal(err)
		}
		if err := saveReadingLedger(root, ReadingLedger{
			Version:  1,
			Revision: 3,
			Devices: map[string]*DeviceReadingContrib{
				"kl-copied-from-a": {
					DeviceID:   "kl-copied-from-a",
					SerialTail: "0C0C",
					Daily:      map[string]int64{"20261210": 600},
					Books:      make(map[string]*BookTimeContrib),
				},
			},
		}); err != nil {
			t.Fatal(err)
		}

		app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
		t.Cleanup(app.triggerShutdown)

		if app.getDeviceID() != expectedID {
			t.Fatalf("expected deviceId %q, got %q", expectedID, app.getDeviceID())
		}
		gotLedger := loadReadingLedger(root)
		remote := gotLedger.Devices["kl-copied-from-a"]
		if remote == nil || remote.SerialTail != "0C0C" || remote.Daily["20261210"] != 600 {
			t.Fatalf("expected remote device ledger kl-copied-from-a preserved, got %+v", gotLedger.Devices)
		}
	})

	t.Run("preserves existing deviceId when hardware serial is unavailable", func(t *testing.T) {
		root := t.TempDir()
		origSerial := deviceSerialFn
		deviceSerialFn = func() string { return "" }
		defer func() { deviceSerialFn = origSerial }()

		if err := saveBoxConfig(root, BoxConfig{
			RequirePin: boolPtr(false),
			DeviceID:   "kl-keep-manual-1",
		}); err != nil {
			t.Fatal(err)
		}

		app := NewApp(root, 9527, "manual", "Kindle", time.Hour)
		t.Cleanup(app.triggerShutdown)

		if app.getDeviceID() != "kl-keep-manual-1" {
			t.Fatalf("expected manual deviceId preserved, got %q", app.getDeviceID())
		}
		saved := loadBoxConfig(root)
		if saved.DeviceID != "kl-keep-manual-1" {
			t.Fatalf("expected persisted deviceId kl-keep-manual-1, got %q", saved.DeviceID)
		}
	})
}

func TestWebUIOfflinePeerSwitchFallback(t *testing.T) {
	appBytes, err := webAssetsFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read web/app.js: %v", err)
	}
	syncBytes, err := webAssetsFS.ReadFile("web/app-sync.js")
	if err != nil {
		t.Fatalf("read web/app-sync.js: %v", err)
	}
	var cssParts []string
	for _, cssName := range []string{"web/styles.css", "web/medal-banner-mask.css", "web/styles-device.css", "web/styles-bookcase.css", "web/styles-discover.css"} {
		b, err := webAssetsFS.ReadFile(cssName)
		if err != nil {
			t.Fatalf("read %s: %v", cssName, err)
		}
		cssParts = append(cssParts, string(b))
	}
	js := string(appBytes) + "\n" + string(syncBytes)
	css := strings.Join(cssParts, "\n")

	for _, want := range []string{
		"function buildDirectPeerUrl(",
		"setTimeout(() => ctrl.abort(), 3500)",
		"const fallbackUrl = buildDirectPeerUrl(p);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("web/app.js missing %q", want)
		}
	}
	if strings.Contains(js, "sync-peer-switch-btn") {
		t.Errorf("web/app.js should not contain sync-peer-switch-btn")
	}
	if strings.Contains(css, "sync-peer-switch-btn") {
		t.Errorf("web/styles.css should not contain sync-peer-switch-btn")
	}

	syncPeersStart := strings.Index(js, "function renderSyncPeers()")
	if syncPeersStart < 0 {
		t.Fatalf("web/app.js missing renderSyncPeers")
	}
	syncPeersEnd := strings.Index(js[syncPeersStart:], "\nasync function removeKnownPeer(")
	if syncPeersEnd < 0 {
		t.Fatalf("web/app.js missing removeKnownPeer boundary after renderSyncPeers")
	}
	syncPeersBody := js[syncPeersStart : syncPeersStart+syncPeersEnd]
	if strings.Contains(syncPeersBody, "switchToPeerByIndex(") {
		t.Errorf("renderSyncPeers should not contain switchToPeerByIndex(")
	}

	for _, want := range []string{
		"html.is-offline #menuSwitchSec .menu-peer-row:not(.is-offline)",
		"html.is-offline .menu-switch-scan",
		"html.is-offline .menu-batch-update-btn",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("web/styles.css missing %q", want)
		}
	}
}

func TestIngestLocalReadingTimeResistsTruncationAndShelfRemoval(t *testing.T) {
	origSerial := deviceSerialFn
	deviceSerialFn = func() string { return "G001TRUNCATE0001" }
	defer func() { deviceSerialFn = origSerial }()

	root := t.TempDir()
	shelfFull := `[{"id":"b1","name":"测试书","source":"local-book","bookUrl":"local://book_hash_1","lastOpened":200}]`
	fullV2 := "1 1800\n20261208 1000\n20261209 800\nyears\n2026 1800\nbooks\nb1 1800 \"测试书\"\t20261208:1000,20261209:800\n"
	setupKindleData(t, root, shelfFull, fullV2)

	app := newTestAppNoPin(root, 9527, "daemon", "KindleA", 0)
	selfID := app.getDeviceID()
	v2Path := filepath.Join(root, "kindle-legado", "data", "source-state", "reading-time-v2")
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")

	if err := app.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}

	// 1. Simulate truncated read (header intact 1800, trailing daily line 20261209 missing, books missing)
	truncatedV2 := "1 1800\n20261208 1000\n"
	if err := os.WriteFile(v2Path, []byte(truncatedV2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}
	// Restore full file -> must NOT double-add 20261209 or inflate ExtraTotal
	if err := os.WriteFile(v2Path, []byte(fullV2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}
	ledger := loadReadingLedger(root)
	selfDev := ledger.Devices[selfID]
	if selfDev == nil || selfDev.ExtraTotal != 0 || selfDev.Daily["20261208"] != 1000 || selfDev.Daily["20261209"] != 800 {
		t.Fatalf("expected no inflation after truncation recovery, got dev=%+v", selfDev)
	}

	// 2. Simulate removing book from kindle-shelf.json (canon switches from local://book_hash_1 to id:b1)
	if err := os.WriteFile(shelfPath, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.IngestLocalReadingTime(); err != nil {
		t.Fatal(err)
	}
	ledgerAfterRemoval := loadReadingLedger(root)
	selfAfter := ledgerAfterRemoval.Devices[selfID]
	if len(selfAfter.Books) != 1 {
		t.Fatalf("expected 1 book entry without duplicate id:b1 creation, got %d (%+v)", len(selfAfter.Books), selfAfter.Books)
	}
	bk := selfAfter.Books["local://book_hash_1"]
	if bk == nil || bk.Daily["20261208"] != 1000 || bk.Daily["20261209"] != 800 || bk.ExtraSec != 0 {
		t.Fatalf("expected book duration preserved without re-ingestion after shelf removal, got %+v", bk)
	}
}
