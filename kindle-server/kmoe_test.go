package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func withFastKmoePacing(t *testing.T) {
	t.Helper()
	origMin := kmoePacingMinInterval
	origPerMin := kmoePacingPerMinute
	kmoePacingMinInterval = 0
	kmoePacingPerMinute = 0
	t.Cleanup(func() {
		kmoePacingMinInterval = origMin
		kmoePacingPerMinute = origPerMin
	})
}

func withMockKmoeTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	orig := kmoeTransportFactory
	kmoeTransportFactory = func(proxyURL string) (http.RoundTripper, error) {
		return rt, nil
	}
	t.Cleanup(func() {
		kmoeTransportFactory = orig
	})
}

func TestKmoeConfigAndCookies(t *testing.T) {
	root := t.TempDir()
	cfg := KmoeConfig{
		Domains:      []string{"https://kmoe.example.com", "https://kmoe-backup.example.com"},
		ActiveDomain: "https://kmoe.example.com",
		PreferFormat: "epub",
		Cookies:      map[string]string{"VUID": "abc123", "VOMOE": "xyz"},
		AccountLabel: "漫迷",
	}
	if err := saveKmoeConfig(root, cfg); err != nil {
		t.Fatalf("saveKmoeConfig failed: %v", err)
	}
	st, err := os.Stat(kmoeConfigFilePath(root))
	if err != nil {
		t.Fatalf("stat kmoe.json failed: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 mode, got %o", st.Mode().Perm())
	}
	loaded := loadKmoeConfig(root)
	if loaded.ActiveDomain != "https://kmoe.example.com" || loaded.Cookies["VUID"] != "abc123" {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}

	pub := buildKmoePublicStatus(loaded, 1024)
	pubBytes, _ := json.Marshal(pub)
	if strings.Contains(string(pubBytes), "abc123") || strings.Contains(string(pubBytes), "xyz") {
		t.Fatalf("KmoePublicStatus leaked cookies: %s", string(pubBytes))
	}

	// Cookie header + Netscape format
	c1, err := parseKmoeCookieInput("Cookie: VUID=u1; VOMOE=k1; path=/")
	if err != nil || c1["VUID"] != "u1" || c1["VOMOE"] != "k1" || c1["path"] != "" {
		t.Fatalf("unexpected header cookie parse: %#v err=%v", c1, err)
	}
	c2, err := parseKmoeCookieInput("# Netscape\n.kmoe.example.com\tTRUE\t/\tTRUE\t0\tVUID\tu2\n")
	if err != nil || c2["VUID"] != "u2" {
		t.Fatalf("unexpected netscape cookie parse: %#v err=%v", c2, err)
	}

	// Domain normalization
	if _, err := normalizeKmoeDomains([]string{"http://kmoe.example.com"}); err == nil {
		t.Fatal("expected http scheme to be rejected")
	}
	if _, err := normalizeKmoeDomains([]string{"https://a.moe", "https://b.moe", "https://c.moe", "https://d.moe"}); err == nil {
		t.Fatal("expected >3 domains to be rejected")
	}
	if hosts := kmoeTrustedHosts(nil, ""); len(hosts) != 0 {
		t.Fatalf("expected no default trusted hosts, got %#v", hosts)
	}
	if hosts := kmoeTrustedHosts([]string{"https://kmoe.example.com"}, ""); len(hosts) != 1 || hosts[0] != "kmoe.example.com" {
		t.Fatalf("unexpected trusted hosts: %#v", hosts)
	}
}

func TestKmoeParsers(t *testing.T) {
	// Search HTML
	searchHTML := `
	<script>
	var page_now = '1';
	disp_divpage(1, 20, 3, 'all');
	disp_divinfo('1', 'https://kmoe.example.com/c/50076.htm', 'https://kmoe.example.com/cov/1.jpg', '0', '', '1', '', '1', '0', '海賊王 &amp; 航海王', '尾田榮一郎', '第110卷', '2026-12-01');
	</script>`
	sr, err := parseKmoeSearchHTML(searchHTML, 1, "https://kmoe.example.com", []string{"kmoe.example.com"})
	if err != nil {
		t.Fatalf("parseKmoeSearchHTML failed: %v", err)
	}
	if sr.Page != 1 || sr.TotalPages != 3 || len(sr.Books) != 1 {
		t.Fatalf("unexpected search result: %+v", sr)
	}
	if sr.Books[0].Key != "50076" || sr.Books[0].Title != "海賊王 & 航海王" || sr.Books[0].Language != "日文" {
		t.Fatalf("unexpected first book: %+v", sr.Books[0])
	}

	// Detail HTML
	detailHTML := `
	<html><head><meta property="og:image" content="/cov/1.jpg"></head><body>
	<input type="hidden" name="bookid" value="18488">
	<font class="text_bglight_big">葬送的芙莉蓮</font>
	<td class="author">作者：<a href="/list.php?s=山田">山田鐘人</a> / 狀態：連載中 / 語言：繁中</td>
	<script>
	div_desc_content.innerHTML = "勇者一行人\u7684故事";
	Kmoe.book(render_books, "a1b2c3d4e5f60708");
	</script></body></html>`
	det, hash, err := parseKmoeDetailHTML(detailHTML, "50076", "https://kmoe.example.com")
	if err != nil {
		t.Fatalf("parseKmoeDetailHTML failed: %v", err)
	}
	if det.BookID != "18488" || hash != "a1b2c3d4e5f60708" || det.Author != "山田鐘人" || !strings.Contains(det.Description, "的故事") {
		t.Fatalf("unexpected detail: %+v hash=%q", det, hash)
	}

	// Blocked comic
	if _, _, err := parseKmoeDetailHTML(`<input name="bookid" value="1"><font class="text_bglight_big">內容已屏蔽</font><script>Kmoe.book(cb,"abcdef123456")</script>`, "1", "https://kmoe.example.com"); kmoeErrCode(err) != "content_blocked" {
		t.Fatalf("expected content_blocked, got %v", err)
	}

	// Volume JSON
	volJSON := `{"volcount":2,"bookname":"葬送的芙莉蓮","voldata":[
		[1001,1,1,"單行本",1,"第 01 卷 &amp; 特典",0,192,0,35.5,0,28.4],
		[1002,1,1,"話",2,"第 02 話",40,0,0,12.0,0,10.2]
	]}`
	vols, err := parseKmoeVolumeData([]byte(volJSON))
	if err != nil || len(vols) != 2 {
		t.Fatalf("parseKmoeVolumeData failed: %+v err=%v", vols, err)
	}
	if vols[0].ID != "1001" || vols[0].Type != "volume" || vols[0].MobiOverLimit || vols[0].EpubLarge || vols[0].Name != "第 01 卷 & 特典" {
		t.Fatalf("unexpected vol[0]: %+v", vols[0])
	}

	// Account HTML (real /my.php structure with &nbsp;, div_nickname_display, hidden div_user_vip)
	acctHTML := `<a href="/logout.php">退出登錄</a>
	<div id="div_nickname_display">holdjohnh &nbsp;&nbsp;&nbsp;&nbsp;<button type="button" class="bt_sml_defa">修改昵稱</button></div>
	<div id="div_user_vip" style="display:none">
	  VIP 每月額度 : 0.0 M , 剩餘 : 0.0 M <br />
	  Lv3 額度 : 每月 10 日 0 時更新 , 每月額度為 3G (= 3072.0 M) 。<br />
	  本月已用免費額度 : 1584.5 M , 本月已經用VIP額度 : 0.0 M<br />
	  Lv3 每月額度 : &nbsp; 3072.0 M , 剩餘 : &nbsp; 1487.5 M ,<br />
	  VIP 每月額度 : 0.0 M , 剩餘 : 0.0 M , 額外額度剩餘 : &nbsp;0.0 M
	</div>
	<div id="div_user_nor" style="display:none">
	  你是本站 Lv3 用戶。每月 <font color="red">10</font> 日 0 時更新額度 , 每月可下載/推送總文件大小為 3G (= 3072.0 M) 。<br />
	  今日已用 : 810.7 M , 本月已用額度 : 1584.5 M<br />
	  每月免費額度 : &nbsp;3072.0 M , 剩餘 : 1487.5 M , 額外額度剩餘 : &nbsp;0.0 M
	</div>
	<script>var user_level = "3"; var is_vip = "0";</script>`
	acct, err := parseKmoeAccountHTML(acctHTML)
	if err != nil {
		t.Fatalf("parseKmoeAccountHTML failed: %v", err)
	}
	if acct.Level != 3 || acct.IsVIP || acct.VIPQuota != nil || acct.Nickname != "holdjohnh" || acct.FreeQuota == nil || !acct.FreeQuota.Known || acct.FreeQuota.TotalMB != 3072 || acct.FreeQuota.UsedMB != 1584.5 || acct.FreeQuota.RemainingMB != 1487.5 || acct.FreeQuota.ResetDay != 10 {
		t.Fatalf("unexpected account: %+v", acct)
	}

	// Download link e403 quota exhausted
	if _, _, err := parseKmoeDownloadLink([]byte(`{"code":"e403","msg":"達到下載額度限制"}`)); kmoeErrCode(err) != "quota_exhausted" {
		t.Fatalf("expected quota_exhausted, got %v", err)
	}
}

func TestKmoeDeflectionThrottleAndAuthRedirect(t *testing.T) {
	withFastKmoePacing(t)

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list.php":
			http.Redirect(w, r, "https://www.google.com/", http.StatusFound)
		case "/my.php":
			http.Redirect(w, r, "/login.php", http.StatusFound)
		case "/login.php":
			_, _ = w.Write([]byte(`<form action="/login_act.php"></form>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	withMockKmoeTransport(t, ts.Client().Transport)

	cfg := KmoeConfig{
		Domains: []string{ts.URL},
		Cookies: map[string]string{"VUID": "u1"},
	}

	// Redirect to /login.php -> auth_required
	if _, _, err := fetchKmoeAccount(context.Background(), cfg, nil, nil); kmoeErrCode(err) != "auth_required" {
		t.Fatalf("expected auth_required, got %v", err)
	}

	// Redirect to www.google.com -> rate_limited + persisted throttle
	var savedThrottle KmoeThrottleState
	_, err := searchKmoeComics(context.Background(), cfg, "test", 1, nil, func(host string) KmoeThrottleState {
		savedThrottle = nextKmoeThrottleState(nil, host)
		return savedThrottle
	})
	if kmoeErrCode(err) != "rate_limited" || savedThrottle.Host != "www.google.com" || savedThrottle.Until <= time.Now().UnixMilli() {
		t.Fatalf("expected rate_limited throttle, err=%v throttle=%+v", err, savedThrottle)
	}
	cfg.Throttle = &savedThrottle
	if err := checkKmoeThrottle(cfg); kmoeErrCode(err) != "rate_limited" {
		t.Fatalf("expected fast-fail rate_limited when throttled, got %v", err)
	}
}

func TestKmoeFullHandlerFlowAndMobiLimit(t *testing.T) {
	withFastKmoePacing(t)

	var getdownCalls atomic.Int32
	var oversizedStream atomic.Bool

	var ts *httptest.Server
	ts = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login.php":
			_, _ = w.Write([]byte(`<form action="/login_act.php"></form>`))
		case "/login_act.php":
			http.SetCookie(w, &http.Cookie{Name: "VUID", Value: "u999", Path: "/"})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"msgid":"m100","msg":"ok"}`))
		case "/my.php":
			if r.Header.Get("Cookie") == "" {
				http.Redirect(w, r, "/login.php", http.StatusFound)
				return
			}
			_, _ = w.Write([]byte(`<a href="/logout.php">登出</a><tr id="div_nickname_display"><td>暱稱</td><td>测试号</td></tr>
			<div>Lv2 每月額度 : 2048 M 本月已用免費額度 : 100 M Lv2 額度 : 每月 1 日</div>
			<script>var user_level = 2; var is_vip = 0;</script>`))
		case "/list.php":
			_, _ = w.Write([]byte(`<script>var page_now='1';disp_divpage(1,20,1,'all');disp_divinfo('1','` + ts.URL + `/c/50076.htm','','0','','1','','1','0','测试漫画','作者甲','第1卷','2026-12-12');</script>`))
		case "/c/50076.htm":
			_, _ = w.Write([]byte(`<input name="bookid" value="18488"><font class="text_bglight_big">测试漫画</font><script>Kmoe.book(cb,"hash12345678");</script>`))
		case "/data_book.php":
			if r.URL.Query().Get("h") != "hash12345678" {
				http.Error(w, "bad hash", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"volcount":2,"bookname":"测试漫画","voldata":[[1001,1,1,"單行本",1,"第 01 卷",0,120,0,40.0,0,28.0],[1002,1,1,"單行本",2,"第 02 卷",0,100,0,15.0,0,12.0]]}`))
		case "/getdownurl.php":
			getdownCalls.Add(1)
			vol := r.URL.Query().Get("v")
			mobi := r.URL.Query().Get("mobi")
			ext := "epub"
			if mobi == "1" {
				ext = "mobi"
			}
			_, _ = w.Write([]byte(`{"code":200,"url":"` + ts.URL + `/cdn/` + vol + `.` + ext + `","name":"测试漫画-` + vol + `.` + ext + `"}`))
		case "/cdn/1001.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			_, _ = w.Write([]byte("PK\x03\x04epub-vol-1"))
		case "/cdn/1002.mobi":
			w.Header().Set("Content-Type", "application/x-mobipocket-ebook")
			if oversizedStream.Load() {
				chunk := bytes.Repeat([]byte("M"), 1<<20)
				for i := 0; i < 34; i++ {
					_, _ = w.Write(chunk)
				}
				return
			}
			_, _ = w.Write([]byte("BOOKMOBI-vol-2"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	withMockKmoeTransport(t, ts.Client().Transport)

	origRunning := isLegadoRunningFn
	origImport := runLocalBookImportFn
	var importCalls atomic.Int32
	isLegadoRunningFn = func() bool { return false }
	runLocalBookImportFn = func(root string) ImportResult {
		importCalls.Add(1)
		return ImportResult{AutoImported: true, ImportedCount: 1}
	}
	defer func() {
		isLegadoRunningFn = origRunning
		runLocalBookImportFn = origImport
	}()

	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	appSrv := httptest.NewServer(app.routes())
	defer appSrv.Close()

	// 1. Serving /assets/kmoe.js
	assetResp, err := http.Get(appSrv.URL + "/assets/kmoe.js")
	if err != nil || assetResp.StatusCode != http.StatusOK {
		t.Fatalf("expected /assets/kmoe.js 200, got resp=%v err=%v", assetResp, err)
	}
	assetResp.Body.Close()

	// 2. Login
	loginBody, _ := json.Marshal(map[string]any{
		"mode":     "password",
		"email":    "a@b.com",
		"password": "secret",
		"domains":  []string{ts.URL},
	})
	resp, err := http.Post(appSrv.URL+"/api/kmoe/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	// 3. Search & Comic Detail
	srResp, err := http.Get(appSrv.URL + "/api/kmoe/search?q=测试")
	if err != nil || srResp.StatusCode != http.StatusOK {
		t.Fatalf("search failed: %v", err)
	}
	srResp.Body.Close()

	cmResp, err := http.Get(appSrv.URL + "/api/kmoe/comic?key=50076")
	if err != nil || cmResp.StatusCode != http.StatusOK {
		t.Fatalf("comic detail failed: %v", err)
	}
	cmResp.Body.Close()

	// 4. Download EPUB vol 1001 -> succeeds, runs auto-import, and marks downloadedVols
	goodEpub, _ := json.Marshal(map[string]any{
		"items": []map[string]any{
			{"key": "50076", "bookId": "18488", "bookTitle": "测试漫画", "volId": "1001", "volName": "第 01 卷", "format": "epub", "sizeMb": 28.0},
		},
	})
	dlResp, err := http.Post(appSrv.URL+"/api/kmoe/download", "application/json", bytes.NewReader(goodEpub))
	if err != nil || dlResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on epub download, got %v err=%v", dlResp, err)
	}
	dlResp.Body.Close()

	waitDone := func() KmoeDownloadTask {
		var out KmoeDownloadTask
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			stResp, err := http.Get(appSrv.URL + "/api/kmoe/download/status")
			if err == nil {
				var wrap struct {
					Task *KmoeDownloadTask `json:"task"`
				}
				_ = json.NewDecoder(stResp.Body).Decode(&wrap)
				stResp.Body.Close()
				if wrap.Task != nil && wrap.Task.State != "running" {
					out = *wrap.Task
					break
				}
			}
			time.Sleep(25 * time.Millisecond)
		}
		return out
	}

	task := waitDone()
	if task.State != "done" || task.DoneCount != 1 {
		t.Fatalf("expected completed kmoe epub task, got %+v", task)
	}
	if _, err := os.Stat(filepath.Join(root, "kindle-legado", "inbox", "books", "测试漫画-1001.epub")); err != nil {
		t.Fatalf("expected downloaded epub in inbox: %v", err)
	}
	if importCalls.Load() != 1 {
		t.Fatalf("expected 1 auto-import call after epub, got %d", importCalls.Load())
	}

	// 5. Large MOBI (> 32 MiB metadata and > 32 MiB stream) MUST save directly to documents/Kmoe without auto-import.
	oversizedStream.Store(true)
	largeMobi, _ := json.Marshal(map[string]any{
		"items": []map[string]any{
			{"key": "50076", "bookId": "18488", "bookTitle": "测试漫画", "volId": "1002", "volName": "第 02 卷", "format": "mobi", "sizeMb": 40.0},
		},
	})
	mobiResp, err := http.Post(appSrv.URL+"/api/kmoe/download", "application/json", bytes.NewReader(largeMobi))
	if err != nil || mobiResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on large MOBI download, got %v err=%v", mobiResp, err)
	}
	mobiResp.Body.Close()

	mobiTask := waitDone()
	if mobiTask.State != "done" || mobiTask.DoneCount != 1 || !strings.Contains(mobiTask.Message, "Kindle") {
		t.Fatalf("expected completed mobi task saved to Kindle, got %+v", mobiTask)
	}
	if importCalls.Load() != 1 {
		t.Fatalf("expected MOBI download to skip auto-import (still 1), got %d", importCalls.Load())
	}
	mobiDst := filepath.Join(root, "documents", "Kmoe", "测试漫画-1002.mobi")
	if _, err := os.Stat(mobiDst); err != nil {
		t.Fatalf("expected downloaded mobi in documents/Kmoe: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "kindle-legado", "inbox", "books", "测试漫画-1002.mobi")); !os.IsNotExist(err) {
		t.Fatalf("expected mobi NOT in legado inbox, err=%v", err)
	}
	if gotVal := app.getKmoeConfig().DownloadedVols["18488:1002:mobi"]; gotVal != "kindle:测试漫画-1002.mobi" {
		t.Fatalf("expected kindle: prefix in DownloadedVols, got %q", gotVal)
	}
	matches, _ := filepath.Glob(filepath.Join(root, "documents", "Kmoe", ".kmoe-*.part"))
	if len(matches) != 0 {
		t.Fatalf("expected .part temp file cleaned up, found %v", matches)
	}

	// 6. Comic detail reflects OnShelfMobi while file exists in documents/Kmoe, and DownloadedMobi-only after deletion.
	checkVol2 := func(wantDownloaded, wantOnShelf bool) {
		t.Helper()
		resp, err := http.Get(appSrv.URL + "/api/kmoe/comic?key=50076")
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("comic detail failed: %v err=%v", resp, err)
		}
		var out struct {
			Comic KmoeComicDetail `json:"comic"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if len(out.Comic.Volumes) < 2 {
			t.Fatalf("expected 2 volumes, got %+v", out.Comic.Volumes)
		}
		v2 := out.Comic.Volumes[1]
		if v2.DownloadedMobi != wantDownloaded || v2.OnShelfMobi != wantOnShelf {
			t.Fatalf("vol2 mobi flags mismatch: got downloaded=%v onShelf=%v, want %v/%v", v2.DownloadedMobi, v2.OnShelfMobi, wantDownloaded, wantOnShelf)
		}
	}
	checkVol2(true, true)
	_ = os.Remove(mobiDst)
	checkVol2(true, false)
	oversizedStream.Store(false)

	// 7. CDN retry on transient 502 without re-calling /getdownurl.php
	origRetryDelay := kmoeRetryDelay
	kmoeRetryDelay = 0
	defer func() { kmoeRetryDelay = origRetryDelay }()

	var cdnAttempts atomic.Int32
	cdnSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := cdnAttempts.Add(1)
		if n <= 2 {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		if r.Header.Get("X-Km-From") != "kb_http_down" {
			http.Error(w, "missing header", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/epub+zip")
		_, _ = w.Write([]byte("PK\x03\x04retried-epub"))
	}))
	defer cdnSrv.Close()

	// Override /getdownurl.php behavior temporarily via a dedicated mock server
	var getdown2Calls atomic.Int32
	var apiSrv *httptest.Server
	apiSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/getdownurl.php" {
			getdown2Calls.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"url":"` + cdnSrv.URL + `/vol.epub","name":"重试漫画.epub"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer apiSrv.Close()
	withMockKmoeTransport(t, apiSrv.Client().Transport)

	retryCfg := KmoeConfig{Domains: []string{apiSrv.URL}, Cookies: map[string]string{"VUID": "u1"}}
	var stages []string
	dst2, n2, _, err2 := downloadKmoeVolumeToDir(context.Background(), retryCfg, KmoeDownloadItemInput{
		Key: "50076", BookID: "18488", BookTitle: "重试漫画", VolID: "1003", VolName: "第 03 卷", Format: "epub", SizeMB: 10.0,
	}, false, filepath.Join(root, "kindle-legado", "inbox", "books"), 0, nil, nil, func(s string) {
		stages = append(stages, s)
	}, nil)
	if err2 != nil || n2 == 0 || dst2 == "" {
		t.Fatalf("expected CDN retry to succeed, dst=%q n=%d err=%v", dst2, n2, err2)
	}
	if getdown2Calls.Load() != 1 || cdnAttempts.Load() != 3 {
		t.Fatalf("expected 1 getdownurl call and 3 cdn attempts, got getdown=%d cdn=%d", getdown2Calls.Load(), cdnAttempts.Load())
	}
	if len(stages) < 3 {
		t.Fatalf("expected stage callbacks during retry, got %v", stages)
	}
}

func TestKmoeFollowedLv1AndShelfAnnotation(t *testing.T) {
	withFastKmoePacing(t)

	// 1. Lv1 daily quota parsing
	lv1HTML := `<a href="/logout.php">登出</a>
	<div id="div_user_nor">Lv1 每月額度 : 2048.0 M 本月已用額度 : 100.0 M</div>
	<div id="div_user_lv1">Lv1 用戶每天額度 : 300.0 M , 今天剩餘 : 120.5 M</div>
	<script>var user_level = "1"; var is_vip = "0";</script>`
	lv1Acct, err := parseKmoeAccountHTML(lv1HTML)
	if err != nil {
		t.Fatalf("parseKmoeAccountHTML lv1 failed: %v", err)
	}
	if lv1Acct.Level != 1 || lv1Acct.DailyLimitMB != 300 || lv1Acct.DailyRemainingMB != 120.5 {
		t.Fatalf("unexpected lv1 daily quota: %+v", lv1Acct)
	}

	// 2. Followed HTML parsing
	followHTML := `<table>
	  <tr style="height:36px;"><td>#</td><td>書名</td><td>作者</td><td>更新</td><td>最新</td></tr>
	  <tr style="height:36px;"><td>1</td><td><a href="https://kmoe.example.com/c/50076.htm">葬送的芙莉蓮</a></td><td>山田鐘人</td><td>2026-12-10</td><td>第 13 卷</td></tr>
	  <tr style="height:36px;"><td>2</td><td><a href="/c/50017.htm">JOJO 6</a></td><td>荒木飛呂彥</td><td>2026-11-01</td><td>完結</td></tr>
	</table>`
	followed, err := parseKmoeFollowedHTML(followHTML, "https://kmoe.example.com", []string{"kmoe.example.com"})
	if err != nil || len(followed) != 2 {
		t.Fatalf("parseKmoeFollowedHTML failed: %+v err=%v", followed, err)
	}
	if followed[0].Key != "50076" || followed[0].Title != "葬送的芙莉蓮" || followed[0].Latest != "第 13 卷" || followed[1].Key != "50017" {
		t.Fatalf("unexpected followed items: %+v", followed)
	}

	// 3. Handler /api/kmoe/followed + OnShelfEpub vs DownloadedEpub
	var ts *httptest.Server
	ts = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/myfollow.php":
			_, _ = w.Write([]byte(`<a href="/logout.php">登出</a><table><tr style="height:36px;"><td>1</td><td><a href="` + ts.URL + `/c/50076.htm">葬送的芙莉蓮</a></td><td>山田鐘人</td><td>2026-12-10</td><td>第 13 卷</td></tr></table>`))
		case "/c/50076.htm":
			_, _ = w.Write([]byte(`<input name="bookid" value="18488"><font class="text_bglight_big">葬送的芙莉蓮</font><script>Kmoe.book(cb,"hash12345678");</script>`))
		case "/data_book.php":
			_, _ = w.Write([]byte(`{"volcount":2,"bookname":"葬送的芙莉蓮","voldata":[[1001,2,1,"單行本",1,"第 01 卷",0,120,0,20.0,0,18.0],[1002,1,1,"單行本",2,"第 02 卷",0,120,0,20.0,0,18.0]]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	withMockKmoeTransport(t, ts.Client().Transport)

	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	_ = os.MkdirAll(stateDir, 0o755)
	// Only vol 1001's hash is on the local shelf; vol 1002 was downloaded in history but deleted from shelf.
	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[{"id":"b1","name":"第 01 卷","source":"local-book","bookUrl":"local://hash_on_shelf"}]`), 0o644)

	app := newTestAppNoPin(root, 0, "manual", "KT6", time.Minute)
	_ = saveKmoeConfig(root, KmoeConfig{
		Domains: []string{ts.URL},
		Cookies: map[string]string{"VUID": "u1"},
		DownloadedVols: map[string]string{
			"18488:1001:epub": "hash_on_shelf",
			"18488:1002:epub": "hash_deleted_from_shelf",
		},
	})

	appSrv := httptest.NewServer(app.routes())
	defer appSrv.Close()

	fResp, err := http.Get(appSrv.URL + "/api/kmoe/followed")
	if err != nil || fResp.StatusCode != http.StatusOK {
		t.Fatalf("/api/kmoe/followed failed: %v err=%v", fResp, err)
	}
	var fOut struct {
		OK    bool             `json:"ok"`
		Books []KmoeSearchBook `json:"books"`
	}
	_ = json.NewDecoder(fResp.Body).Decode(&fOut)
	fResp.Body.Close()
	if !fOut.OK || len(fOut.Books) != 1 || fOut.Books[0].Key != "50076" {
		t.Fatalf("unexpected /api/kmoe/followed response: %+v", fOut)
	}

	cResp, err := http.Get(appSrv.URL + "/api/kmoe/comic?key=50076")
	if err != nil || cResp.StatusCode != http.StatusOK {
		t.Fatalf("/api/kmoe/comic failed: %v err=%v", cResp, err)
	}
	var cOut struct {
		Comic KmoeComicDetail `json:"comic"`
	}
	_ = json.NewDecoder(cResp.Body).Decode(&cOut)
	cResp.Body.Close()
	if len(cOut.Comic.Volumes) != 2 {
		t.Fatalf("expected 2 volumes, got %+v", cOut.Comic.Volumes)
	}
	if !cOut.Comic.Volumes[0].OnShelfEpub || !cOut.Comic.Volumes[0].DownloadedEpub || !cOut.Comic.Volumes[0].SiteDownloaded {
		t.Fatalf("expected vol 1001 OnShelfEpub & DownloadedEpub & SiteDownloaded, got %+v", cOut.Comic.Volumes[0])
	}
	if cOut.Comic.Volumes[1].OnShelfEpub || !cOut.Comic.Volumes[1].DownloadedEpub || cOut.Comic.Volumes[1].SiteDownloaded {
		t.Fatalf("expected vol 1002 DownloadedEpub=true OnShelfEpub=false SiteDownloaded=false, got %+v", cOut.Comic.Volumes[1])
	}
}

func TestKmoeDownloadTransportStallAndCacheHeaders(t *testing.T) {
	withFastKmoePacing(t)

	// 1. Download transport must force HTTP/1.1, disable compression, and disable keep-alives.
	tr, err := buildKmoeDownloadTransport("")
	if err != nil {
		t.Fatalf("buildKmoeDownloadTransport failed: %v", err)
	}
	ht, ok := tr.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", tr)
	}
	if ht.ForceAttemptHTTP2 || ht.TLSNextProto == nil {
		t.Fatalf("expected HTTP/2 disabled on download transport, got ForceAttemptHTTP2=%v TLSNextProto=%v", ht.ForceAttemptHTTP2, ht.TLSNextProto)
	}
	if !ht.DisableCompression || !ht.DisableKeepAlives {
		t.Fatalf("expected DisableCompression & DisableKeepAlives enabled, got comp=%v keepalive=%v", ht.DisableCompression, ht.DisableKeepAlives)
	}
	if ht.TLSClientConfig == nil || len(ht.TLSClientConfig.NextProtos) != 1 || ht.TLSClientConfig.NextProtos[0] != "http/1.1" {
		t.Fatalf("expected TLSClientConfig.NextProtos=[http/1.1], got %+v", ht.TLSClientConfig)
	}

	// 1b. Against an HTTP/2-capable TLS server, download transport must negotiate HTTP/1.1 via ALPN.
	h2Srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/epub+zip")
		_, _ = w.Write([]byte("PK\x03\x04http11-only-ok"))
	}))
	h2Srv.EnableHTTP2 = true
	h2Srv.StartTLS()
	defer h2Srv.Close()

	h2Pool := ht.TLSClientConfig.RootCAs.Clone()
	h2Pool.AddCert(h2Srv.Certificate())
	htForH2 := ht.Clone()
	htForH2.TLSClientConfig.RootCAs = h2Pool
	h2Client := &http.Client{Transport: htForH2}
	h2Resp, err := h2Client.Get(h2Srv.URL + "/vol.epub")
	if err != nil {
		t.Fatalf("expected HTTP/1.1 request to HTTP/2-capable server to succeed, got %v", err)
	}
	h2Body, err := io.ReadAll(h2Resp.Body)
	h2Resp.Body.Close()
	if err != nil {
		t.Fatalf("read response from HTTP/2-capable server failed: %v", err)
	}
	if h2Resp.Proto != "HTTP/1.1" || string(h2Body) != "PK\x03\x04http11-only-ok" {
		t.Fatalf("expected HTTP/1.1 response, got proto=%s body=%q", h2Resp.Proto, string(h2Body))
	}

	// 2. Mid-stream stall + mid-stream truncation should clean .part and retry without re-calling /getdownurl.php.
	origStall := kmoeStallTimeout
	origRetryDelay := kmoeRetryDelay
	kmoeStallTimeout = 80 * time.Millisecond
	kmoeRetryDelay = 0
	t.Cleanup(func() {
		kmoeStallTimeout = origStall
		kmoeRetryDelay = origRetryDelay
	})

	var cdnAttempts atomic.Int32
	cdnSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := cdnAttempts.Add(1)
		w.Header().Set("Content-Type", "application/epub+zip")
		if n == 1 {
			// Attempt 1: send partial header/bytes then stall past kmoeStallTimeout
			w.Header().Set("Content-Length", "1024")
			_, _ = w.Write([]byte("PK\x03\x04part1"))
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-time.After(500 * time.Millisecond):
			}
			return
		}
		if n == 2 {
			// Attempt 2: declare larger Content-Length than body so client sees io.ErrUnexpectedEOF
			w.Header().Set("Content-Length", "1024")
			_, _ = w.Write([]byte("PK\x03\x04trunc"))
			return
		}
		// Attempt 3: full valid payload
		payload := []byte("PK\x03\x04complete-epub-body")
		_, _ = w.Write(payload)
	}))
	defer cdnSrv.Close()

	var getdownCalls atomic.Int32
	apiSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/getdownurl.php" {
			getdownCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"url":"` + cdnSrv.URL + `/vol.epub","name":"断流重试.epub"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer apiSrv.Close()
	withMockKmoeTransport(t, apiSrv.Client().Transport)

	destDir := filepath.Join(t.TempDir(), "inbox")
	var stages []string
	dst, written, _, err := downloadKmoeVolumeToDir(
		context.Background(),
		KmoeConfig{Domains: []string{apiSrv.URL}, Cookies: map[string]string{"VUID": "u1"}},
		KmoeDownloadItemInput{Key: "50076", BookID: "18488", BookTitle: "断流测试", VolID: "1001", VolName: "第 01 卷", Format: "epub", SizeMB: 1.0},
		false,
		destDir,
		0,
		nil,
		nil,
		func(s string) { stages = append(stages, s) },
		nil,
	)
	if err != nil || written == 0 || dst == "" {
		t.Fatalf("expected stall/truncation retry to succeed, dst=%q written=%d err=%v", dst, written, err)
	}
	if getdownCalls.Load() != 1 || cdnAttempts.Load() != 3 {
		t.Fatalf("expected 1 getdownurl call and 3 cdn attempts, got getdown=%d cdn=%d", getdownCalls.Load(), cdnAttempts.Load())
	}
	if parts, _ := filepath.Glob(filepath.Join(destDir, ".kmoe-*.part")); len(parts) != 0 {
		t.Fatalf("expected .part files cleaned up, found %v", parts)
	}
	if len(stages) < 3 {
		t.Fatalf("expected stage updates on retries, got %v", stages)
	}

	// 3. Status endpoints must return Cache-Control: no-store.
	app := newTestAppNoPin(t.TempDir(), 0, "manual", "KT6", time.Minute)
	appSrv := httptest.NewServer(app.routes())
	defer appSrv.Close()

	for _, ep := range []string{"/api/kmoe/status", "/api/kmoe/download/status"} {
		resp, err := http.Get(appSrv.URL + ep)
		if err != nil {
			t.Fatalf("GET %s failed: %v", ep, err)
		}
		cc := resp.Header.Get("Cache-Control")
		resp.Body.Close()
		if !strings.Contains(cc, "no-store") {
			t.Fatalf("expected Cache-Control: no-store on %s, got %q", ep, cc)
		}
	}
}

func TestKmoeFormatCDNError(t *testing.T) {
	cases := []struct {
		name    string
		errMsg  string
		wantSub string
	}{
		{
			name:    "tls handshake timeout stays timeout",
			errMsg:  "net/http: TLS handshake timeout",
			wantSub: "连接或传输超时",
		},
		{
			name:    "proxy connect refused",
			errMsg:  `proxyconnect tcp: dial tcp 192.168.31.76:7890: connect: connection refused`,
			wantSub: "代理连接失败",
		},
		{
			name:    "x509 cert error",
			errMsg:  "tls: failed to verify certificate: x509: certificate signed by unknown authority",
			wantSub: "证书或 TLS 握手失败",
		},
		{
			name:    "dns failure",
			errMsg:  "dial tcp: lookup dl.kmoe9.com: no such host",
			wantSub: "域名解析失败",
		},
		{
			name:    "eof truncation",
			errMsg:  "unexpected EOF",
			wantSub: "传输中断",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatKmoeCDNError("https://dl.kmoe9.com/dl/abc?token=secret", errors.New(tc.errMsg))
			if got == nil || !strings.Contains(got.Error(), tc.wantSub) {
				t.Fatalf("expected %q in %v", tc.wantSub, got)
			}
			if strings.Contains(got.Error(), "secret") {
				t.Fatalf("expected error message sanitized, got %q", got.Error())
			}
		})
	}

	if got := kmoeSanitizedOrigin("http://user:pass@192.168.31.76:7890/path?x=1"); got != "http://192.168.31.76:7890" {
		t.Fatalf("expected sanitized origin without credentials/path, got %q", got)
	}
	if got := kmoeSanitizedOrigin(""); got != "none" {
		t.Fatalf("expected none for empty proxy, got %q", got)
	}
	sanErr := kmoeSanitizedErr(&url.Error{
		Op:  "Get",
		URL: "https://dl.kmoe9.com/0081/50016/vol.epub?sign=topsecret&u=123",
		Err: errors.New("connection reset"),
	})
	if strings.Contains(sanErr, "topsecret") || strings.Contains(sanErr, "vol.epub") || !strings.Contains(sanErr, "https://dl.kmoe9.com") {
		t.Fatalf("expected sanitized url.Error without query/path, got %q", sanErr)
	}
}
