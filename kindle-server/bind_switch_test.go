package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTrustedClientPersistenceAndRevocation(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "KindleA", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	pin := app.currentPin()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Verify PIN with trustDevice=true -> issues both lb_session and lb_trust.
	resp, err := client.Post(ts.URL+"/api/auth/verify", "application/json",
		strings.NewReader(`{"pin":"`+pin+`","trustDevice":true,"clientName":"我的小米手机"}`))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	var verifyRes struct {
		OK          bool   `json:"ok"`
		ClientID    string `json:"clientId"`
		ClientToken string `json:"clientToken"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&verifyRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !verifyRes.OK || verifyRes.ClientID == "" || verifyRes.ClientToken == "" {
		t.Fatalf("unexpected verify response: status=%d body=%+v", resp.StatusCode, verifyRes)
	}

	// Simulate Kindle service restart (new App, new random PIN, empty in-memory sessions).
	ts.Close()
	app2 := NewApp(root, 9527, "manual", "KindleA", time.Hour)
	ts2 := httptest.NewServer(app2.routes())
	defer ts2.Close()

	// Copy cookies from ts URL to ts2 URL (different ephemeral port).
	u1, _ := url.Parse(ts.URL)
	u2, _ := url.Parse(ts2.URL)
	jar.SetCookies(u2, jar.Cookies(u1))

	// Trusted client cookie still authenticates after restart.
	stResp, err := client.Get(ts2.URL + "/api/auth/status")
	if err != nil {
		t.Fatalf("auth status after restart: %v", err)
	}
	var authSt struct {
		Authenticated bool   `json:"authenticated"`
		Trusted       bool   `json:"trusted"`
		MdnsHost      string `json:"mdnsHost"`
	}
	_ = json.NewDecoder(stResp.Body).Decode(&authSt)
	stResp.Body.Close()
	if !authSt.Authenticated || !authSt.Trusted {
		t.Fatalf("expected trusted cookie to survive restart, got %+v", authSt)
	}
	if !strings.HasSuffix(authSt.MdnsHost, ".local") {
		t.Fatalf("expected .local mdnsHost, got %q", authSt.MdnsHost)
	}

	// Bearer token also authenticates without cookies.
	reqBearer, _ := http.NewRequest(http.MethodGet, ts2.URL+"/api/settings/security", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+verifyRes.ClientToken)
	bResp, err := (&http.Client{}).Do(reqBearer)
	if err != nil {
		t.Fatalf("bearer request: %v", err)
	}
	var secRes struct {
		OK             bool                `json:"ok"`
		TrustedClients []TrustedClientView `json:"trustedClients"`
	}
	_ = json.NewDecoder(bResp.Body).Decode(&secRes)
	bResp.Body.Close()
	if bResp.StatusCode != http.StatusOK || len(secRes.TrustedClients) != 1 || !secRes.TrustedClients[0].Current {
		t.Fatalf("expected 1 current trusted client, got status=%d %+v", bResp.StatusCode, secRes)
	}

	// Add second trusted client, revoke first via DELETE, verify revocation.
	_, tok2, err := app2.createTrustedClient("iPhone Safari")
	if err != nil {
		t.Fatalf("createTrustedClient: %v", err)
	}
	delReq, _ := http.NewRequest(http.MethodDelete, ts2.URL+"/api/settings/security/clients?id="+url.QueryEscape(verifyRes.ClientID), nil)
	delReq.Header.Set("Authorization", "Bearer "+tok2)
	delResp, err := (&http.Client{}).Do(delReq)
	if err != nil {
		t.Fatalf("delete client: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on client delete, got %d", delResp.StatusCode)
	}

	// First client's cookie/bearer is now rejected.
	rRej, err := client.Get(ts2.URL + "/api/status")
	if err != nil {
		t.Fatalf("status after revoke: %v", err)
	}
	rRej.Body.Close()
	if rRej.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked client, got %d", rRej.StatusCode)
	}

	// Logout on second client revokes it as well.
	outReq, _ := http.NewRequest(http.MethodPost, ts2.URL+"/api/auth/logout", nil)
	outReq.Header.Set("Authorization", "Bearer "+tok2)
	outResp, err := (&http.Client{}).Do(outReq)
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	outResp.Body.Close()
	if len(app2.listTrustedClients("")) != 0 {
		t.Fatalf("expected all trusted clients revoked after logout")
	}
}

func TestOneTimeQRPairCodeAndCardRender(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "KindleQR", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Cross-process pair file should be readable by readActivePairForQR.
	code := readActivePairForQR(root)
	if code == "" {
		t.Fatalf("expected non-empty initial active pair code on disk")
	}

	// Render QR card with one-time pair payload and clean display URL + altURL + PIN.
	pngBytes, err := RenderQRCardPNGWithOptions("http://192.168.31.20:9527/?pair="+code, "http://192.168.31.20:9527", "legado-a1b2.local:9527", app.currentPin())
	if err != nil {
		t.Fatalf("RenderQRCardPNGWithOptions: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil || cfg.Width != 420 || cfg.Height != 520 {
		t.Fatalf("unexpected QR PNG config: err=%v cfg=%+v", err, cfg)
	}

	// Pair succeeds once.
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp, err := client.Post(ts.URL+"/api/auth/pair", "application/json",
		strings.NewReader(`{"code":"`+code+`"}`))
	if err != nil {
		t.Fatalf("POST /api/auth/pair: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on first pair use, got %d", resp.StatusCode)
	}
	if readActivePairForQR(root) != "" {
		t.Fatalf("expected pair file to be deleted after consumption")
	}

	// Second reuse of the same pair code must fail with 401.
	resp2, err := (&http.Client{}).Post(ts.URL+"/api/auth/pair", "application/json",
		strings.NewReader(`{"code":"`+code+`"}`))
	if err != nil {
		t.Fatalf("second pair post: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused pair code, got %d", resp2.StatusCode)
	}

	// Expired pair code must fail.
	expiredPath := activePairFilePath(root)
	_ = writeActivePairFile(expiredPath, "deadbeef1234", time.Now().Add(-10*time.Second).Unix())
	respExp, err := (&http.Client{}).Post(ts.URL+"/api/auth/pair", "application/json",
		strings.NewReader(`{"code":"deadbeef1234"}`))
	if err != nil {
		t.Fatalf("expired pair post: %v", err)
	}
	respExp.Body.Close()
	if respExp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on expired pair code, got %d", respExp.StatusCode)
	}
	_ = os.Remove(expiredPath)

	// Authenticated client can fetch /api/qr.png?pair=1&refresh=1 and /api/auth/pair-code.
	qrResp, err := client.Get(ts.URL + "/api/qr.png?pair=1&refresh=1")
	if err != nil {
		t.Fatalf("GET /api/qr.png: %v", err)
	}
	qrBody, _ := io.ReadAll(qrResp.Body)
	qrResp.Body.Close()
	if qrResp.StatusCode != http.StatusOK || len(qrBody) == 0 {
		t.Fatalf("unexpected /api/qr.png status=%d len=%d", qrResp.StatusCode, len(qrBody))
	}
}

func TestMultiDeviceHandoffTicket(t *testing.T) {
	prevSerial := deviceSerialFn
	serialToggle := 0
	deviceSerialFn = func() string {
		serialToggle++
		if serialToggle == 1 {
			return "G001AA1111111111"
		}
		return "G002BB2222222222"
	}
	defer func() { deviceSerialFn = prevSerial }()

	rootA := t.TempDir()
	appA := NewApp(rootA, 9527, "manual", "KindleA", time.Hour)
	tsA := httptest.NewServer(appA.routes())
	defer tsA.Close()

	rootB := t.TempDir()
	appB := NewApp(rootB, 9527, "manual", "KindleB", time.Hour)
	tsB := httptest.NewServer(appB.routes())
	defer tsB.Close()

	uB, _ := url.Parse(tsB.URL)
	hostB, portStrB, _ := net.SplitHostPort(uB.Host)
	var portB int
	_, _ = json.Marshal(portStrB)
	for i := 0; i < len(portStrB); i++ {
		portB = portB*10 + int(portStrB[i]-'0')
	}
	appB.port = portB

	// Pair A -> B using B's PeerToken.
	tokOnB, err := appB.issueTrustedPeerToken(appA.getDeviceID())
	if err != nil {
		t.Fatalf("issueTrustedPeerToken: %v", err)
	}
	if err := appA.upsertKnownPeer(KnownPeer{
		DeviceID:   appB.getDeviceID(),
		DeviceName: "KindleB",
		IP:         hostB,
		Port:       portB,
		MdnsHost:   appB.mdnsHostName(),
		RequirePin: true,
		PeerToken:  tokOnB,
	}); err != nil {
		t.Fatalf("upsertKnownPeer: %v", err)
	}

	// Authenticate browser client on A.
	jarA, _ := cookiejar.New(nil)
	cli := &http.Client{Jar: jarA}
	vr, err := cli.Post(tsA.URL+"/api/auth/verify", "application/json",
		strings.NewReader(`{"pin":"`+appA.currentPin()+`"}`))
	if err != nil {
		t.Fatalf("verify on A: %v", err)
	}
	vr.Body.Close()

	// Request handoff URL from A to B.
	hr, err := cli.Post(tsA.URL+"/api/sync/peers/handoff", "application/json",
		strings.NewReader(`{"deviceId":"`+appB.getDeviceID()+`"}`))
	if err != nil {
		t.Fatalf("handoff on A: %v", err)
	}
	var hRes struct {
		OK      bool   `json:"ok"`
		IPURL   string `json:"ipUrl"`
		MdnsURL string `json:"mdnsUrl"`
	}
	_ = json.NewDecoder(hr.Body).Decode(&hRes)
	hr.Body.Close()
	if hr.StatusCode != http.StatusOK || !hRes.OK || !strings.Contains(hRes.IPURL, "?ticket=") {
		t.Fatalf("unexpected handoff response: status=%d %+v", hr.StatusCode, hRes)
	}
	parsedTarget, _ := url.Parse(hRes.IPURL)
	ticket := parsedTarget.Query().Get("ticket")
	if ticket == "" {
		t.Fatalf("missing ticket in %q", hRes.IPURL)
	}

	// Redeem ticket on B -> succeeds and binds trusted client.
	jarB, _ := cookiejar.New(nil)
	cliB := &http.Client{Jar: jarB}
	tr, err := cliB.Post(tsB.URL+"/api/auth/ticket", "application/json",
		strings.NewReader(`{"ticket":"`+ticket+`","trustDevice":true}`))
	if err != nil {
		t.Fatalf("redeem ticket on B: %v", err)
	}
	tr.Body.Close()
	if tr.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 redeeming ticket on B, got %d", tr.StatusCode)
	}

	// B's protected endpoint is now accessible.
	stB, err := cliB.Get(tsB.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status on B: %v", err)
	}
	stB.Body.Close()
	if stB.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on B after ticket redemption, got %d", stB.StatusCode)
	}

	// Ticket cannot be reused.
	tr2, err := (&http.Client{}).Post(tsB.URL+"/api/auth/ticket", "application/json",
		strings.NewReader(`{"ticket":"`+ticket+`"}`))
	if err != nil {
		t.Fatalf("reuse ticket on B: %v", err)
	}
	tr2.Body.Close()
	if tr2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused ticket, got %d", tr2.StatusCode)
	}
}

func TestMDNSFormattingAndPacketEncoding(t *testing.T) {
	if got := formatMdnsHost("A1B2", "kl-9999"); got != "legado-a1b2.local" {
		t.Fatalf("formatMdnsHost serialTail: got %q", got)
	}
	if got := formatMdnsHost("", "kl-abcdef123456"); got != "legado-3456.local" {
		t.Fatalf("formatMdnsHost deviceID fallback: got %q", got)
	}

	// Build raw DNS query for A legado-a1b2.local.
	qPkt := make([]byte, 12)
	binary.BigEndian.PutUint16(qPkt[0:2], 0x1234)
	binary.BigEndian.PutUint16(qPkt[4:6], 1)
	qPkt = append(qPkt, encodeDNSName("legado-a1b2.local")...)
	var tail [4]byte
	binary.BigEndian.PutUint16(tail[0:2], dnsTypeA)
	binary.BigEndian.PutUint16(tail[2:4], dnsClassIN|0x8000) // unicast-response bit
	qPkt = append(qPkt, tail[:]...)

	txID, questions, ok := parseMDNSQuery(qPkt)
	if !ok || txID != 0x1234 || len(questions) != 1 || !questions[0].UnicastResp {
		t.Fatalf("unexpected parseMDNSQuery result: ok=%v tx=%x qs=%+v", ok, txID, questions)
	}

	info := mdnsServiceInfo{
		HostFQDN:     "legado-a1b2.local",
		InstanceFQDN: "legado-a1b2." + mdnsServiceType,
		IPv4:         net.IPv4(192, 168, 31, 88).To4(),
		Port:         9527,
		DeviceID:     "kl-1234",
		ModelCode:    "KT6",
		Version:      "3.0.0",
		RequirePin:   true,
	}
	recs, wantUnicast := buildMDNSAnswers(questions, info, mdnsDefaultTTL)
	if !wantUnicast || len(recs) != 1 || recs[0].Type != dnsTypeA {
		t.Fatalf("unexpected buildMDNSAnswers for A query: unicast=%v recs=%+v", wantUnicast, recs)
	}
	if !bytes.Equal(recs[0].RData, []byte{192, 168, 31, 88}) {
		t.Fatalf("unexpected A rdata: %v", recs[0].RData)
	}

	respPkt := encodeMDNSResponse(txID, recs)
	if len(respPkt) < 20 || binary.BigEndian.Uint16(respPkt[2:4]) != 0x8400 {
		t.Fatalf("unexpected encoded mDNS response header")
	}

	// PTR discovery for _legadobox._tcp.local should include PTR answer + SRV/TXT/A additionals.
	ptrRecs, _ := buildMDNSAnswers([]mdnsQuestion{{
		Name:  mdnsServiceType,
		Type:  dnsTypePTR,
		Class: dnsClassIN,
	}}, info, mdnsDefaultTTL)
	if len(ptrRecs) != 4 {
		t.Fatalf("expected 4 records (PTR+SRV+TXT+A) for DNS-SD PTR query, got %d", len(ptrRecs))
	}
}

func TestTrustedClientDeduplicatesByClientKey(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "KindleDup", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	pin := app.currentPin()
	postVerify := func(clientName, clientKey string) (string, string) {
		body, _ := json.Marshal(map[string]any{
			"pin":         pin,
			"trustDevice": true,
			"clientName":  clientName,
			"clientKey":   clientKey,
		})
		resp, err := (&http.Client{}).Post(ts.URL+"/api/auth/verify", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		defer resp.Body.Close()
		var res struct {
			OK          bool   `json:"ok"`
			ClientID    string `json:"clientId"`
			ClientToken string `json:"clientToken"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&res)
		if resp.StatusCode != http.StatusOK || !res.OK || res.ClientID == "" || res.ClientToken == "" {
			t.Fatalf("unexpected verify response: status=%d body=%+v", resp.StatusCode, res)
		}
		return res.ClientID, res.ClientToken
	}

	id1, tok1 := postVerify("Xiaomi 14", "and-key-1")
	list := app.listTrustedClients("")
	if len(list) != 1 || list[0].Name != "Xiaomi 14" {
		t.Fatalf("expected 1 client named Xiaomi 14, got %+v", list)
	}

	// Re-binding the same phone key updates name & token in-place without duplicating.
	id2, tok2 := postVerify("Xiaomi 14 Pro", "and-key-1")
	if id2 != id1 {
		t.Fatalf("expected same clientId on re-bind, got %q vs %q", id2, id1)
	}
	list = app.listTrustedClients("")
	if len(list) != 1 || list[0].Name != "Xiaomi 14 Pro" {
		t.Fatalf("expected deduplicated client updated to Xiaomi 14 Pro, got %+v", list)
	}

	// Old token should be rejected and new token accepted.
	reqOld, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/status", nil)
	reqOld.Header.Set("Authorization", "Bearer "+tok1)
	if rOld, err := (&http.Client{}).Do(reqOld); err != nil {
		t.Fatalf("old token check: %v", err)
	} else {
		rOld.Body.Close()
		if rOld.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for replaced token, got %d", rOld.StatusCode)
		}
	}

	reqNew, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/status", nil)
	reqNew.Header.Set("Authorization", "Bearer "+tok2)
	if rNew, err := (&http.Client{}).Do(reqNew); err != nil {
		t.Fatalf("new token check: %v", err)
	} else {
		rNew.Body.Close()
		if rNew.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for new token, got %d", rNew.StatusCode)
		}
	}

	// Distinct clientKey adds a second entry; empty clientKey still appends cleanly.
	_, _ = postVerify("Xiaomi Pad", "and-key-2")
	_, _ = postVerify("Anonymous Browser", "")
	list = app.listTrustedClients("")
	if len(list) != 3 {
		t.Fatalf("expected 3 trusted clients, got %d (%+v)", len(list), list)
	}
}

func TestTrustedClientMetaSelfHealsOnAuthStatusAndSecurity(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 9527, "manual", "KindleHeal", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	fallback := inferClientName("LegadoBoxCompanion/1.0")
	if fallback != "LegadoBox 手机版" {
		t.Fatalf("unexpected default client name: %q", fallback)
	}
	legacyClient, tok, err := app.createTrustedClient(fallback)
	if err != nil {
		t.Fatalf("createTrustedClient: %v", err)
	}

	// Client headers on /api/auth/status replace the default name and attach the client key.
	reqSt, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/auth/status", nil)
	reqSt.Header.Set("Authorization", "Bearer "+tok)
	reqSt.Header.Set("X-LegadoBox-Client-Name", "Xiaomi%2014%20Ultra")
	reqSt.Header.Set("X-LegadoBox-Client-Key", "and-heal-1")
	respSt, err := (&http.Client{}).Do(reqSt)
	if err != nil {
		t.Fatalf("auth status: %v", err)
	}
	respSt.Body.Close()
	if respSt.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on auth status, got %d", respSt.StatusCode)
	}

	// Security settings should now list the healed device name for the same client ID.
	reqSec, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/settings/security", nil)
	reqSec.Header.Set("Authorization", "Bearer "+tok)
	respSec, err := (&http.Client{}).Do(reqSec)
	if err != nil {
		t.Fatalf("security settings: %v", err)
	}
	var secBody struct {
		OK             bool                `json:"ok"`
		TrustedClients []TrustedClientView `json:"trustedClients"`
	}
	_ = json.NewDecoder(respSec.Body).Decode(&secBody)
	respSec.Body.Close()
	if respSec.StatusCode != http.StatusOK || len(secBody.TrustedClients) != 1 {
		t.Fatalf("expected 1 healed client, got status=%d %+v", respSec.StatusCode, secBody)
	}
	if secBody.TrustedClients[0].ID != legacyClient.ID || secBody.TrustedClients[0].Name != "Xiaomi 14 Ultra" || !secBody.TrustedClients[0].Current {
		t.Fatalf("unexpected healed client entry: %+v", secBody.TrustedClients[0])
	}

	// Prefer the phone model when it is present in the User-Agent.
	ua := "Mozilla/5.0 (Linux; Android 14; 23127PN0CC Build/UKQ1.230804.001; wv) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36 LegadoBoxCompanion/1.0"
	if got := inferClientName(ua); got != "23127PN0CC" {
		t.Fatalf("expected extracted Android model 23127PN0CC, got %q", got)
	}
}

func TestEnsureActivePairForQRReissuesExpiredOrConsumedCode(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 0, "manual", "KindleQR", time.Hour)
	pairPath := activePairFilePath(root)

	// 1. Consumed pair file -> ensureActivePairForQR reissues a fresh code accepted once by consumePairCode.
	_ = os.Remove(pairPath)
	code1 := ensureActivePairForQR(root)
	if code1 == "" {
		t.Fatal("expected non-empty pair code when pair file was consumed")
	}
	if !app.consumePairCode(code1) {
		t.Fatalf("expected running app to accept reissued pair code %q", code1)
	}
	if app.consumePairCode(code1) {
		t.Fatalf("expected reissued pair code %q to be single-use", code1)
	}

	// 2. Expired pair file -> ensureActivePairForQR replaces it with a fresh code.
	if err := writeActivePairFile(pairPath, "expired1", time.Now().Unix()-10); err != nil {
		t.Fatal(err)
	}
	code2 := ensureActivePairForQR(root)
	if code2 == "" || code2 == "expired1" {
		t.Fatalf("expected expired pair code to be replaced, got %q", code2)
	}
	if !app.consumePairCode(code2) {
		t.Fatalf("expected running app to accept refreshed pair code %q", code2)
	}

	// 3. Nearly-expired pair file (<=120s left) -> ensureActivePairForQR refreshes it.
	if err := writeActivePairFile(pairPath, "nearexp2", time.Now().Unix()+30); err != nil {
		t.Fatal(err)
	}
	code3 := ensureActivePairForQR(root)
	if code3 == "" || code3 == "nearexp2" {
		t.Fatalf("expected nearly-expired pair code to be refreshed, got %q", code3)
	}

	// 4. RequirePin == false -> ensureActivePairForQR returns empty string.
	if _, err := app.setRequirePin(false, false); err != nil {
		t.Fatal(err)
	}
	if got := ensureActivePairForQR(root); got != "" {
		t.Fatalf("expected empty pair code when PIN is disabled, got %q", got)
	}
}
