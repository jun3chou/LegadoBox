package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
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

func TestWebDavLANProxyAndLoopPrevention(t *testing.T) {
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

	// Normal PUT to Node auto-proxies to Hub (since Hub has higher WebDavRev).
	req, _ := http.NewRequest(http.MethodPut, nodeTS.URL+"/webdav/test.txt", strings.NewReader("hello-hub"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("X-LegadoBox-Proxy-Target") == "" {
		t.Fatalf("expected proxied 201 to Hub, got status=%d proxyTarget=%q", resp.StatusCode, resp.Header.Get("X-LegadoBox-Proxy-Target"))
	}

	if _, _, exists, _ := hubApp.readWebDavLocalFile("test.txt"); !exists {
		t.Fatalf("expected test.txt on Hub store")
	}
	if _, _, exists, _ := nodeApp.readWebDavLocalFile("test.txt"); exists {
		t.Fatalf("did not expect test.txt on Node local store")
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

	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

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
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()
	uB, _ := url.Parse(tsB.URL)
	pB, _ := strconv.Atoi(uB.Port())
	appB.port = pB

	addManualB, _ := json.Marshal(map[string]any{"ip": uB.Hostname(), "port": pB})
	respAddB, err := http.Post(tsA.URL+"/api/sync/peers/manual", "application/json", bytes.NewReader(addManualB))
	if err != nil || respAddB.StatusCode != http.StatusOK {
		t.Fatalf("add manual no-PIN peer B failed: err=%v status=%v", err, respAddB)
	}
	respAddB.Body.Close()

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
	if stB := ReadLegadoReadingStats(rootB, time.Now()); stB.TotalSec != 800 {
		t.Fatalf("expected Kindle B total=800s after no-PIN sync, got %d", stB.TotalSec)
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
	if stC := ReadLegadoReadingStats(rootC, time.Now()); stC.TotalSec != 1000 {
		t.Fatalf("expected Kindle C total=1000s (300+500+200), got %d", stC.TotalSec)
	}
	if gotDAV, _, exists, _ := appC.readWebDavLocalFile("kindle-legado/library_v1/book1.json"); !exists || string(gotDAV) != `{"chapter":5,"offset":42}` {
		t.Fatalf("expected WebDAV synced to Kindle C, exists=%v body=%q", exists, string(gotDAV))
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
