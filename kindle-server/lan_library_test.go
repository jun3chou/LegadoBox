package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func checkDigest(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }
func TestLANLibraryInventory(t *testing.T) {
	a := testLANApp(t, "A")
	put := func(path, data string) {
		t.Helper()
		if err := writeFileAtomic0600(path, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	shelf := shelfStatePath(a.root)
	put(shelf, fmt.Sprintf(`[{"name":"A","bookUrl":"local://%s","cloudOnly":true},{"name":"B","bookUrl":"local://%s"},{"name":"C","bookUrl":"local://%s"},{"name":"D","bookUrl":"local://%s"},{"name":"url","bookUrl":"https://a"},{"bookUrl":"local://bad"}]`, checkDigest("one"), checkDigest("two"), checkDigest("three"), checkDigest("four")))
	put(a.lanPath(lanLibraryPath), fmt.Sprintf(`{"version":1,"books":{"id":{"name":"E","binding":{"bookUrl":"local://%s"}}}}`, checkDigest("five")))
	pending := filepath.Join(filepath.Dir(shelf), "kindle-webdav.json")
	put(pending, fmt.Sprintf(`{"books":{"id":{"positions":[1,2]}},"pending":{"id":{"name":"dupe","binding":{"bookUrl":"local://%s"}},"pending":{"name":"F","binding":{"bookUrl":"local://%s"}}}}`, checkDigest("one"), checkDigest("six")))
	local := func(s string) string {
		return filepath.Join(a.root, "kindle-legado", "data", "books", checkDigest(s), "book.epub")
	}
	put(local("one"), "one")
	put(local("two"), "broken")
	put(a.lanPath(davV2BooksDir+"原文件.epub"), "two")
	put(a.lanPath(editsDir+"files_v1/abc.pdf"), "five")
	part := a.partFile("a.epub", checkDigest("three"))
	put(part, "three")
	put(a.partFile("bad.epub", checkDigest("four")), "fou")
	put(a.partFile("dup.epub", checkDigest("two")), "two")
	if e := os.Symlink(shelf, filepath.Join(webdavStoreDir(a.root), "link.epub")); e != nil {
		t.Fatal(e)
	}
	report, e := a.checkLibrary(context.Background())
	if e != nil || report.Incomplete || report.Skipped != 1 || len(report.Books) != 6 {
		t.Fatal(report, e)
	}
	for i, s := range []string{"local", "store", "part", "missing", "store", "missing"} {
		if report.Books[i].Source != s {
			t.Fatal(report)
		}
	}
	if data, e := os.ReadFile(part); e != nil || string(data) != "three" {
		t.Fatal("check altered staged file")
	}
	req := httptest.NewRequest("POST", "/api/sync/library-check", nil)
	req.Header.Set("Accept", lanStreamType)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	var result struct {
		OK     bool
		Report libraryReport
	}
	lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if w.Code != 200 || len(lines) < 3 || json.Unmarshal([]byte(lines[len(lines)-1]), &result) != nil || !result.OK || len(result.Report.Books) != 6 {
		t.Fatal(w.Code, w.Body)
	}
	put(pending, "{")
	report, e = a.checkLibrary(context.Background())
	if e != nil || !report.Incomplete || report.Books[3].Source != "unknown" {
		t.Fatal(report, e)
	}
}
func TestLANLibraryBusySleepCancel(t *testing.T) {
	a := testLANApp(t, "A")
	run := func() int { return testLANReq(a, "POST", "/api/sync/library-check", nil).Code }
	a.lan.run.Lock()
	if run() != 409 {
		t.Fatal("overlapping runs allowed")
	}
	a.lan.run.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := a.checkLibrary(ctx); e != context.Canceled {
		t.Fatal(e)
	}
	a.setDeviceSleeping(true)
	if run() != 403 {
		t.Fatal("scan while asleep")
	}
}

func lowSpacePeer(t *testing.T, a *App, usable int64) DiscoveredPeer {
	h := a.routes()
	return testLANServe(t, a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			w.Header().Set(lanFreeHeader, fmt.Sprint((1<<20)+usable))
			return
		}
		if r.Method == "PUT" && lanOriginal(r.URL.Query().Get("path")) {
			t.Error("original sent to full peer")
		}
		h.ServeHTTP(w, r)
	}))
}

func TestLANSpaceReadingAndOnDemand(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	for _, app := range []*App{a, b, c} {
		id := app.getDeviceID()
		seedLAN(t, app, phoneStatsPath, lanStats(lanStat(id, "book", "20261223", 10)), 1)
		seedLAN(t, app, lanAnnotationsPath, lanMarks(fmt.Sprintf(`"%s":{"note":"%s"}`, id, id)), 1)
	}
	original := editsDir + "files_v1/book.epub"
	book := strings.Repeat("X", 8192)
	lib := fmt.Sprintf(`{"version":1,"books":{"book":{"binding":{"bookUrl":"local://%s"}}}}`, checkDigest(book))
	seedLAN(t, a, lanLibraryPath, lib, 1)
	seedLAN(t, a, original, book, 1)
	pb := lowSpacePeer(t, b, 2048)
	pc := testLANServe(t, c, nil)
	testLANPeers(t, pb, pc)
	if err := writeFileAtomic0600(filepath.Join(a.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader("{}"))
		var r struct {
			OK       bool
			Outcomes []SyncPeerOutcome
		}
		if json.Unmarshal(w.Body.Bytes(), &r) != nil || !r.OK || len(r.Outcomes) != 2 {
			t.Fatal(w.Body)
		}
		for _, o := range r.Outcomes {
			if o.DeferredOriginals != 1-i {
				t.Fatal(w.Body)
			}
		}
		for _, app := range []*App{a, b, c} {
			checkLAN(t, app, lanLibraryPath, lib)
			stats := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
			notes := lanReadJSON[struct {
				Books map[string]struct{ Marks map[string]any }
			}](t, app, lanAnnotationsPath)
			if len(stats) != 3 || stats["A"].Total+stats["B"].Total+stats["C"].Total != 30 || len(notes.Books["book"].Marks) != 3 {
				t.Fatal(stats, notes)
			}
		}
		if fileExists(b.lanPath(original)) {
			t.Fatal("original should be deferred")
		}
		if fileExists(c.lanPath(original)) {
			t.Fatal("unexpected download on spacious peer")
		}
	}
	report, err := b.checkLibrary(context.Background())
	if err != nil || len(report.Books) != 1 || report.Books[0].Source != "cloud" {
		t.Fatal(report, err)
	}
	// The native single-book GET can still fetch the omitted original.
	testLANPeers(t, testLANServe(t, a, nil))
	w := testLANReq(b, "GET", "/webdav/"+original, nil)
	if w.Code != 200 || w.Body.String() != book {
		t.Fatal(w.Code, w.Body.Len())
	}
	checkLAN(t, b, original, book)
	if res := lanSyncOK(t, b, testLANServe(t, a, nil), "auto"); res.PushedFiles+res.PulledFiles != 0 {
		t.Fatal(res)
	}
}

func TestLANSpaceMetadataStillAtomic(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	seedLAN(t, a, phoneStatsPath, lanStats(lanStat("a", "book", "20261223", 20)), 1)
	seedLAN(t, a, editsDir+"files_v1/a", "original", 1)
	if err := syncTestLAN(a, lowSpacePeer(t, b, 1)); !errors.Is(err, errLANSpace) || fileExists(b.lanPath(phoneStatsPath)) {
		t.Fatal(err)
	}
}

func TestLANLibraryNotFilteredByPeerLocalRemoval(t *testing.T) {
	testLANPeers(t)
	kpw, oa, third := testLANApp(t, "KPW"), testLANApp(t, "OA"), testLANApp(t, "C")
	pKPW, pOA, pC := testLANServe(t, kpw, nil), testLANServe(t, oa, nil), testLANServe(t, third, nil)
	const raw = `{"version":1,"books":{"kept":{"binding":{"bookUrl":"local://kept"}}}}`
	seedLAN(t, oa, lanLibraryPath, raw, 1)
	seedLAN(t, kpw, lanLibraryPath, raw, 1)
	// KPW deleted only its local copy (recorded in kindle-shelf-removed.json, not shelf_edits_v1).
	for file, data := range map[string]string{
		shelfRemovedPath(kpw.root): `{"items":[{"id":"kept","bookUrl":"local://kept"}]}`,
		shelfStatePath(kpw.root):   `[]`,
		shelfStatePath(oa.root):    `[{"id":"kept","bookUrl":"local://kept"}]`,
		shelfStatePath(third.root): `[]`,
	} {
		if e := writeFileAtomic0600(file, []byte(data)); e != nil {
			t.Fatal(e)
		}
	}
	// Sync KPW <-> C while OA is offline, then C <-> OA, then KPW <-> OA.
	lanSyncOK(t, kpw, pC, "auto")
	lanSyncOK(t, third, pOA, "auto")
	lanSyncOK(t, kpw, pOA, "auto")
	_ = pKPW
	for _, app := range []*App{kpw, oa, third} {
		doc := lanReadJSON[struct{ Books map[string]json.RawMessage }](t, app, lanLibraryPath)
		if doc.Books["kept"] == nil {
			t.Fatalf("%s library_v1 was unexpectedly filtered: %s", app.getDeviceID(), doc.Books)
		}
	}
}

func TestLANConcurrentNativeEditsSync(t *testing.T) {
	testLANPeers(t)
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	pb := testLANServe(t, b, nil)
	idA, idB := strings.Repeat("a", 32), strings.Repeat("b", 32)
	srcA, srcB := strings.Repeat("1", 64), strings.Repeat("2", 64)
	hashA, hashB := strings.Repeat("d", 64), strings.Repeat("e", 64)

	seedLAN(t, a, lanShelfEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, idA), 1)
	seedLAN(t, b, lanShelfEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, idB), 2)
	seedLAN(t, a, lanSourceEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, srcA), 1)
	seedLAN(t, b, lanSourceEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":false}}`, srcB), 2)
	seedLAN(t, a, lanCoverEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":"%s"}}`, idA, hashA), 1)
	seedLAN(t, b, lanCoverEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":"%s"}}`, idB, hashB), 2)

	lanSyncOK(t, a, pb, "auto")
	for _, app := range []*App{a, b} {
		shelf := lanReadJSON[map[string]lanBoolEdit](t, app, lanShelfEditsPath)
		if len(shelf) != 2 || !*shelf[idA].Value || !*shelf[idB].Value {
			t.Fatalf("%s shelf_edits_v1 mismatch: %+v", app.getDeviceID(), shelf)
		}
		sources := lanReadJSON[map[string]lanBoolEdit](t, app, lanSourceEditsPath)
		if len(sources) != 2 || !*sources[srcA].Value || *sources[srcB].Value {
			t.Fatalf("%s source_edits_v1 mismatch: %+v", app.getDeviceID(), sources)
		}
		covers := lanReadJSON[map[string]lanCoverWire](t, app, lanCoverEditsPath)
		if len(covers) != 2 || covers[idA].Value == nil || *covers[idA].Value != hashA || covers[idB].Value == nil || *covers[idB].Value != hashB {
			t.Fatalf("%s cover_edits_v1 mismatch: %+v", app.getDeviceID(), covers)
		}
	}
}

func TestLANPreSyncPublishesUnpublishedNativeEdits(t *testing.T) {
	original, running := runWorkerOpFn, isLegadoRunningFn
	defer func() { runWorkerOpFn, isLegadoRunningFn = original, running }()
	isLegadoRunningFn = func() bool { return false }

	kpw, oa := testLANApp(t, "KPW"), testLANApp(t, "OA")
	for _, app := range []*App{kpw, oa} {
		if err := writeFileAtomic0600(filepath.Join(app.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
			t.Fatal(err)
		}
		if err := ApplyLegadoWebDavConfig(app.root, app.port); err != nil {
			t.Fatal(err)
		}
	}
	idA := strings.Repeat("a", 32)
	published := fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, idA)
	localEdit := fmt.Sprintf(`{"account":%q,"entries":%s}`, kpw.localWebDavAccountDigest(), published)
	statePath := filepath.Join(kpw.root, "kindle-legado", "data", "source-state", "kindle-shelf_edits_v1.json")
	if err := writeFileAtomic0600(statePath, []byte(localEdit)); err != nil {
		t.Fatal(err)
	}
	// Seed an older library_v1 so the old guard would have suppressed unpublishedReading.
	seedLAN(t, kpw, lanLibraryPath, `{"version":1,"books":{}}`, 1)
	if err := writeFileAtomic0600(shelfRemovedPath(kpw.root), []byte(`[{"id":"old","bookUrl":"local://old"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic0600(shelfStatePath(kpw.root), []byte(`[]`)); err != nil {
		t.Fatal(err)
	}

	var kpwCalls, oaCalls atomic.Int32
	runWorkerOpFn = func(_ context.Context, root string, _ any, _ time.Duration) ([]byte, []byte, error) {
		if root == kpw.root {
			kpwCalls.Add(1)
			if err := kpw.writeWebDavLocalFile(lanShelfEditsPath, []byte(published), 2); err != nil {
				t.Error(err)
			}
		} else {
			oaCalls.Add(1)
			if !fileExists(oa.lanPath(lanShelfEditsPath)) {
				t.Error("OA applyLANReading ran before receiving shelf_edits_v1")
			}
		}
		return []byte(`{"ok":true,"result":{"status":"synced"}}`), nil, nil
	}
	testLANPeers(t, testLANServe(t, oa, nil))
	w := testLANReq(kpw, "POST", "/api/sync/run", strings.NewReader(`{}`))
	if w.Code != 200 || kpwCalls.Load() != 1 || oaCalls.Load() != 1 {
		t.Fatalf("code=%d kpwCalls=%d oaCalls=%d body=%s", w.Code, kpwCalls.Load(), oaCalls.Load(), w.Body.String())
	}
	checkLAN(t, oa, lanShelfEditsPath, published)
}

func TestLANReadingOutcomes(t *testing.T) {
	orig, running := runWorkerOpFn, isLegadoRunningFn
	defer func() { runWorkerOpFn, isLegadoRunningFn = orig, running }()
	isLegadoRunningFn = func() bool { return false }
	both := WebDavSyncContentConfig{Library: true, Annotations: true}
	stats := lanStats(lanStat("A", "book", "20261223", 120))
	notes := lanMarks(`"m":{"note":"saved"}`)
	const cleared = `{"version":1,"books":{}}`
	for _, tc := range []struct {
		name                       string
		cfg                        WebDavSyncContentConfig
		stats, notes, fields, want string
	}{
		{"groups off", both, stats, notes, `,"readingStats":{"status":"synced"},"annotations":{"status":"synced"}`, ""},
		{"no records", both, "", "", `,"readingStats":{"status":"synced","devices":0}`, ""},
		{"cleared", both, "{}", cleared, "", ""},
		{"notes off", WebDavSyncContentConfig{Library: true}, "", notes, "", ""},
		{"library off", WebDavSyncContentConfig{Annotations: true}, stats, "", "", ""},
		{"both off", WebDavSyncContentConfig{}, stats, notes, "", ""},
		{"stats failed", both, "", "", `,"readingStats":{"status":"failed"}`, "阅读时长未确认同步完整"},
		{"notes deferred", both, "", cleared, `,"annotations":{"status":"deferred"}`, "笔记未确认同步完整"},
		{"skipped", both, "", "", `,"annotations":{"status":"synced","skipped":1}`, "笔记未确认同步完整"},
		{"failed count", both, "", "", `,"annotations":{"status":"synced","failed":1}`, "笔记未确认同步完整"},
		{"missing stats result", both, stats, "", "", "阅读时长未确认同步完整"},
		{"missing notes result", both, "", notes, "", "笔记未确认同步完整"},
		{"invalid notes", both, "", `{"version":1,"books":null}`, "", "笔记未确认同步完整"},
		{"covers failed", both, "", "", `,"coversFailed":true`, "部分封面同步失败"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testLANApp(t, "A")
			if err := writeFileAtomic0600(filepath.Join(a.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
				t.Fatal(err)
			}
			if err := ApplyLegadoWebDavConfig(a.root, a.port); err != nil {
				t.Fatal(err)
			}
			if err := saveLegadoWebDavSyncContent(a.root, tc.cfg); err != nil {
				t.Fatal(err)
			}
			for path, data := range map[string]string{phoneStatsPath: tc.stats, lanAnnotationsPath: tc.notes} {
				if data != "" {
					seedLAN(t, a, path, data, 1)
				}
			}
			calls := 0
			runWorkerOpFn = func(_ context.Context, _ string, raw any, _ time.Duration) ([]byte, []byte, error) {
				calls++
				req := decodeTestWorkerPayload(raw)
				if req["shelf_data"] != true || req["checkpoint"] != false || req["background"] != false {
					t.Error(req)
				}
				return []byte(`{"ok":true,"result":{"status":"synced"` + tc.fields + `}}`), nil, nil
			}
			result := a.applyLANReading(context.Background())
			enabled := tc.cfg.Library || tc.cfg.Annotations
			if result.Hint != tc.want || result.Applied != enabled || result.Disabled == enabled || calls > 1 || (calls == 1) != enabled {
				t.Fatalf("result=%+v calls=%d", result, calls)
			}
		})
	}
}

func TestLANManualNativeReading(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	for _, app := range []*App{a, b} {
		if err := writeFileAtomic0600(filepath.Join(app.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
			t.Fatal(err)
		}
		if err := ApplyLegadoWebDavConfig(app.root, app.port); err != nil {
			t.Fatal(err)
		}
	}
	seedLAN(t, a, phoneStatsPath, lanStats(lanStat("A", "book", "20261223", 100)), 1)
	seedLAN(t, b, lanAnnotationsPath, lanMarks(`"b":{"note":"saved"}`), 1)
	seedLAN(t, a, editsDir+"files_v1/book", strings.Repeat("a", 8192), 1)
	orig, running := runWorkerOpFn, isLegadoRunningFn
	defer func() { runWorkerOpFn, isLegadoRunningFn = orig, running }()
	isLegadoRunningFn = func() bool { return false }
	var calls atomic.Int32
	runWorkerOpFn = func(ctx context.Context, root string, raw any, _ time.Duration) ([]byte, []byte, error) {
		req := decodeTestWorkerPayload(raw)
		if req["op"] != "sync_webdav" || req["config"] != legadoWebDavConfigPath(root) || req["checkpoint"] != false {
			t.Error(req)
		}
		for _, key := range []string{phoneStatsPath, lanAnnotationsPath} {
			if !fileExists(filepath.Join(webdavStoreDir(root), key)) {
				t.Error("ran before commit", key)
			}
		}
		calls.Add(1)
		return []byte(`{"ok":true,"result":{"status":"synced","annotations":{"status":"partial","skipped":1},"readingStats":{"status":"synced"}}}`), nil, nil
	}
	pb := lowSpacePeer(t, b, 2048)
	testLANPeers(t, pb)
	run := func() string { return testLANReq(a, "POST", "/api/sync/run", strings.NewReader("{}")).Body.String() }
	body := run()
	if calls.Load() != 2 || strings.Count(body, "笔记未确认同步完整") != 2 || !strings.Contains(body, `"deferredOriginals":1`) {
		t.Fatal(body, calls.Load())
	}
	isLegadoRunningFn = func() bool { return true }
	if result := run(); calls.Load() != 2 || strings.Count(result, "开源阅读运行中") != 2 {
		t.Fatal(result, calls.Load())
	}
	for _, app := range []*App{a, b} {
		if err := saveLegadoWebDavSyncContent(app.root, WebDavSyncContentConfig{}); err != nil {
			t.Fatal(err)
		}
	}
	if result := run(); calls.Load() != 2 || !strings.Contains(result, `"disabled":true`) || strings.Contains(result, `"hint"`) || strings.Contains(result, `"readingHint"`) {
		t.Fatal(result, calls.Load())
	}
	for _, app := range []*App{a, b} {
		if err := saveLegadoWebDavSyncContent(app.root, WebDavSyncContentConfig{Library: true, Annotations: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeFileAtomic0600(legadoWebDavConfigPath(a.root), []byte(`{"url":"https://example.invalid"}`)); err != nil {
		t.Fatal(err)
	}
	isLegadoRunningFn = func() bool { return false }
	if a.canApplyLANReading() || a.applyLANReading(context.Background()).Applied || calls.Load() != 2 {
		t.Fatal("external DAV was used")
	}
	b.setDeviceSleeping(true)
	if b.applyLANReading(context.Background()).Applied || calls.Load() != 2 {
		t.Fatal("worker ran while asleep")
	}
}

func TestLANSpaceLocalAndConcurrentChange(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	free, total, err := platformDiskUsage(a.root)
	if err != nil || total == 0 {
		t.Fatal(err)
	}
	n := int(free/uint64(maxWebDavFileBytes)) + 2
	if n > 50000 {
		t.Skip("volume exceeds manifest budget")
	}
	seedLAN(t, b, phoneStatsPath, lanStats(lanStat("B", "book", "20261223", 100)), 1)
	seedLAN(t, b, lanAnnotationsPath, lanMarks(`"m":{"note":"saved"}`), 1)
	other := editsDir + "files_v1/other.epub"
	seedLAN(t, a, other, "outgoing", 1)
	h := b.routes()
	var changed atomic.Bool
	p := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != lanListAPI {
			h.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		r.Header.Del("Accept-Encoding")
		h.ServeHTTP(rec, r)
		var listing lanListing
		if json.Unmarshal(rec.Body.Bytes(), &listing) != nil {
			t.Error("manifest")
			return
		}
		for i := 0; i < n; i++ {
			v := lanVersion{SHA256: checkDigest("original"), Clock: lanClock{"B": 1}}
			if i == 0 && changed.Load() {
				v.Clock["B"]++
			}
			listing.Items = append(listing.Items, WebDavManifestItem{RelPath: fmt.Sprintf("%sfiles_v1/%d", editsDir, i), Size: maxWebDavFileBytes, lanVersion: v})
		}
		sort.Slice(listing.Items, func(i, j int) bool { return listing.Items[i].RelPath < listing.Items[j].RelPath })
		writeJSON(w, 200, listing)
	}))
	res := lanSyncOK(t, a, p, "auto")
	if res.catalogIn != n || res.catalogOut != 1 || res.PulledFiles != n+2 || res.PushedFiles != 1 {
		t.Fatal(res)
	}
	if fileExists(b.lanPath(other)) {
		t.Fatal("outgoing book copied")
	}
	checkLAN(t, a, lanAnnotationsPath, lanMarks(`"m":{"note":"saved"}`))
	ctx := context.Background()
	if err := a.verifyLAN(ctx, lanBase(p), "", p.DeviceID, nil); err != nil {
		t.Fatal(err)
	}
	changed.Store(true)
	if err := a.verifyLAN(ctx, lanBase(p), "", p.DeviceID, nil); !errors.Is(err, errLANChanged) {
		t.Fatal(err)
	}
}

func TestLANRemovedLibraryInventory(t *testing.T) {
	a := testLANApp(t, "A")
	url := "local://" + checkDigest("post")
	for path, data := range map[string]string{
		shelfRemovedPath(a.root): fmt.Sprintf(`[{"id":"gone","bookUrl":%q}]`, url),
		shelfStatePath(a.root):   "[]",
		filepath.Join(filepath.Dir(shelfStatePath(a.root)), "kindle-webdav.json"): fmt.Sprintf(`{"pending":{"gone":{"binding":{"bookUrl":%q}}}}`, url),
	} {
		if err := writeFileAtomic0600(path, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	report, err := a.checkLibrary(context.Background())
	if err != nil || len(report.Books) != 0 || report.Incomplete {
		t.Fatal(report, err)
	}
	if err := writeFileAtomic0600(shelfStatePath(a.root), []byte("[")); err != nil {
		t.Fatal(err)
	}
	report, err = a.checkLibrary(context.Background())
	if err != nil || !report.Incomplete || len(report.Books) != 1 {
		t.Fatal(report, err)
	}
}

func TestLANFirstNativeExport(t *testing.T) {
	original, running := runWorkerOpFn, isLegadoRunningFn
	defer func() { runWorkerOpFn, isLegadoRunningFn = original, running }()
	isLegadoRunningFn = func() bool { return false }
	for _, direction := range []string{"pull", "push"} {
		t.Run(direction, func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			source, dest := a, b
			if direction == "pull" {
				source, dest = b, a
			}
			for _, app := range []*App{a, b} {
				if err := writeFileAtomic0600(filepath.Join(app.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
					t.Fatal(err)
				}
				if err := ApplyLegadoWebDavConfig(app.root, app.port); err != nil {
					t.Fatal(err)
				}
			}
			if err := writeFileAtomic0600(filepath.Join(source.root, "kindle-legado", "data", "source-state", "reading-time-v2"), []byte("2 100\n")); err != nil {
				t.Fatal(err)
			}
			stats := lanStats(lanStat("source", "book", "20261223", 100))
			marks := lanMarks(`"m":{"note":"saved"}`)
			var exports, imports atomic.Int32
			runWorkerOpFn = func(_ context.Context, root string, raw any, _ time.Duration) ([]byte, []byte, error) {
				if root == source.root {
					exports.Add(1)
					for key, data := range map[string]string{phoneStatsPath: stats, lanAnnotationsPath: marks} {
						if err := source.writeWebDavLocalFile(key, []byte(data), 1); err != nil {
							t.Error(err)
						}
					}
				} else {
					imports.Add(1)
					if !fileExists(dest.lanPath(phoneStatsPath)) || !fileExists(dest.lanPath(lanAnnotationsPath)) {
						t.Error("import before native export")
					}
				}
				return []byte(`{"ok":true,"result":{"status":"synced","annotations":{"status":"synced"},"readingStats":{"status":"synced"}}}`), nil, nil
			}
			testLANPeers(t, testLANServe(t, b, nil))
			w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader(fmt.Sprintf(`{"direction":%q}`, direction)))
			if exports.Load() != 1 || imports.Load() != 1 || strings.Contains(w.Body.String(), "hint") || strings.Contains(w.Body.String(), "readingHint") {
				t.Fatal(w.Body, exports.Load(), imports.Load())
			}
			checkLAN(t, dest, phoneStatsPath, stats)
			checkLAN(t, dest, lanAnnotationsPath, marks)
		})
	}
}

func TestLANCatalogOfflineThenFetch(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	testLANPeers(t)
	const book = "LegadoPlus/Books/专栏/A & B.txt"
	const data = "first edition"
	seedLAN(t, a, book, data, 1)
	seedLAN(t, a, "LegadoPlus/Books/cover.jpg", "cover", 1)
	seedLAN(t, a, "LegadoPlus/Books/Second.epub", "second", 1)
	seedLAN(t, b, "LegadoPlus/Books/Mine.txt", "mine", 1)
	var sourceGets atomic.Int32
	h := a.routes()
	pa := testLANServe(t, a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == lanFileAPI && lanOriginal(r.URL.Query().Get("path")) {
			if r.Method != "GET" {
				t.Errorf("unexpected request %s", r.Method)
			}
			sourceGets.Add(1)
		}
		h.ServeHTTP(w, r)
	}))
	pb := testLANServe(t, b, nil)
	lanSyncOK(t, b, pa, "pull")
	checkLAN(t, b, "LegadoPlus/Books/cover.jpg", "cover")
	if fileExists(a.lanPath("LegadoPlus/Books/Mine.txt")) {
		t.Fatal("pull uploaded an original")
	}
	lanSyncOK(t, c, pb, "auto")
	// Reset the process-local index to exercise persisted catalogue loading.
	c.webdavMu.Lock()
	c.lan.index = nil
	c.webdavMu.Unlock()
	href := formatWebDavHref(book, false)
	list := func(app *App, dir string) string {
		t.Helper()
		w := testLANReq(app, "PROPFIND", formatWebDavHref(dir, true), nil)
		if w.Code != 207 {
			t.Fatal(w.Code, w.Body)
		}
		var doc struct {
			Hrefs []string `xml:"response>href"`
		}
		if err := xml.Unmarshal(w.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return strings.Join(doc.Hrefs, "\n")
	}
	for _, app := range []*App{b, c} {
		root := list(app, "LegadoPlus/Books")
		if !strings.Contains(root, "Mine.txt") || !strings.Contains(root, "Second.epub") || !strings.Contains(root, formatWebDavHref("LegadoPlus/Books/专栏", true)) || strings.Contains(root, href) {
			t.Fatal(root)
		}
		if sub := list(app, "LegadoPlus/Books/专栏"); strings.Count(sub, href) != 1 {
			t.Fatal(sub)
		}
		w := testLANReq(app, "HEAD", href, nil)
		if w.Code != 200 || w.Header().Get("ETag") != `"`+checkDigest(data)+`"` || w.Header().Get("Content-Length") != fmt.Sprint(len(data)) {
			t.Fatal(w.Code, w.Header())
		}
		if fileExists(app.lanPath(book)) || fileExists(app.lanPath("LegadoPlus/Books/Second.epub")) {
			t.Fatal("unexpected body")
		}
	}
	testLANPeers(t, pb)
	if w := testLANReq(c, "GET", href, nil); w.Code != http.StatusServiceUnavailable {
		t.Fatal("catalogue is not an owner", w.Code, w.Body)
	}
	if w := testLANReq(c, "GET", "/webdav/LegadoPlus/Books/missing.epub", nil); w.Code != http.StatusNotFound {
		t.Fatal("missing book should still 404", w.Code, w.Body)
	}
	if sourceGets.Load() != 0 {
		t.Fatal("discovery downloaded body")
	}
	testLANPeers(t, pa, pb)
	for i := 0; i < 2; i++ {
		w := testLANReq(c, "GET", href, nil)
		if w.Code != 200 || w.Body.String() != data {
			t.Fatal(w.Code, w.Body)
		}
		testLANPeers(t)
	}
	if sourceGets.Load() != 1 || fileExists(c.lanPath("LegadoPlus/Books/Second.epub")) {
		t.Fatal("unrequested download", sourceGets.Load())
	}
	if sub := list(c, "LegadoPlus/Books/专栏"); strings.Count(sub, href) != 1 {
		t.Fatal(sub)
	}
	if r := lanSyncOK(t, c, pb, "auto"); r.PushedFiles+r.PulledFiles != 0 {
		t.Fatal(r)
	}
}
func TestLANCatalogReplaceDeleteAndRepublish(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	testLANPeers(t)
	const key = davV2BooksDir + "book.txt"
	const dav = "/webdav/" + key
	pa, pb, pc := testLANServe(t, a, nil), testLANServe(t, b, nil), testLANServe(t, c, nil)
	seedLAN(t, a, key, "old", 1)
	lanSyncOK(t, a, pb, "push")
	testLANPeers(t, pa)
	if w := testLANReq(b, "GET", dav, nil); w.Code != 200 || w.Body.String() != "old" {
		t.Fatal(w.Code, w.Body)
	}
	testLANPeers(t)
	seedLAN(t, a, key, "new", 2)
	lanSyncOK(t, a, pb, "auto")
	checkLAN(t, b, key, "old")
	if w := testLANReq(b, "GET", dav, nil); w.Code == 200 {
		t.Fatal("stale edition served")
	}
	lanSyncOK(t, b, pc, "push")
	testLANPeers(t, pb)
	if w := testLANReq(c, "GET", dav, nil); w.Code == 200 {
		t.Fatal("stale peer used")
	}
	testLANPeers(t, pa)
	if w := testLANReq(b, "GET", dav, nil); w.Code != 200 || w.Body.String() != "new" {
		t.Fatal(w.Code, w.Body)
	}
	testLANPeers(t)
	if w := testLANReq(a, "DELETE", dav, nil); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	waitLANIdle(t, a)
	lanSyncOK(t, c, pa, "pull")
	lanSyncOK(t, c, pb, "auto")
	for _, app := range []*App{b, c} {
		if fileExists(app.lanPath(key)) || strings.Contains(testLANReq(app, "PROPFIND", "/webdav/"+davV2BooksDir, nil).Body.String(), "book.txt") {
			t.Fatal("deleted file visible")
		}
	}
	seedLAN(t, a, key, "third", 3)
	lanSyncOK(t, c, pa, "auto")
	if fileExists(c.lanPath(key)) || !strings.Contains(testLANReq(c, "PROPFIND", "/webdav/"+davV2BooksDir, nil).Body.String(), "book.txt") {
		t.Fatal("republished file missing")
	}
	testLANPeers(t, pa)
	if w := testLANReq(c, "GET", dav, nil); w.Code != 200 || w.Body.String() != "third" {
		t.Fatal(w.Code, w.Body)
	}
}

func TestLANCatalogConditionalAndSleep(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	testLANPeers(t)
	const key = "custom/books/novel.epub"
	const dav = "/webdav/" + key
	seedLAN(t, a, key, "first", 1)
	pb := testLANServe(t, b, nil)
	lanSyncOK(t, a, pb, "auto")
	req := func(method, header, value string) int {
		r := httptest.NewRequest(method, dav, strings.NewReader("second"))
		r.RemoteAddr = "127.0.0.1:3232"
		r.Header.Set(header, value)
		w := httptest.NewRecorder()
		b.handleWebDav(w, r)
		waitLANIdle(t, b)
		return w.Code
	}
	if req("PUT", "If-None-Match", "*") != 412 || req("DELETE", "If-Match", `"bad"`) != 412 || fileExists(b.lanPath(key)) {
		t.Fatal("conditional write overwrote a reserved name")
	}
	b.setDeviceSleeping(true)
	if w := testLANReq(b, "GET", dav, nil); w.Code != http.StatusServiceUnavailable {
		t.Fatal(w.Code)
	}
	b.setDeviceSleeping(false)
	if req("PUT", "If-Match", `"`+checkDigest("first")+`"`) != 204 {
		t.Fatal("conditional replacement")
	}
	lanSyncOK(t, a, pb, "auto")
	checkLAN(t, a, key, "first")
	testLANPeers(t, pb)
	if w := testLANReq(a, "GET", dav, nil); w.Code != 200 || w.Body.String() != "second" {
		t.Fatal(w.Code, w.Body)
	}
	testLANPeers(t)
	c := testLANApp(t, "C")
	pc := testLANServe(t, c, nil)
	lanSyncOK(t, b, pc, "push")
	if w := testLANReq(c, "DELETE", dav, nil); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	waitLANIdle(t, c)
	lanSyncOK(t, b, pc, "auto")
	if fileExists(b.lanPath(key)) {
		t.Fatal("remote deletion not propagated")
	}
}

func TestLANCatalogLegacyAlias(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	const text = "legacy content"
	const v2Text = "v2 content"
	sum := checkDigest(text)
	key := editsDir + "files_v1/" + sum + ".txt"
	v2Key := davV2BooksDir + "SampleV2.txt"
	seedLAN(t, a, key, text, 1)
	seedLAN(t, a, v2Key, v2Text, 1)
	seedLAN(t, a, lanLibraryPath, fmt.Sprintf(`{"version":2,"books":{"m":{"name":"Sample","binding":{"bookUrl":"local://%s"}}}}`, sum), 1)
	pa := testLANServe(t, a, nil)
	lanSyncOK(t, b, pa, "pull")
	testLANPeers(t, pa)
	legacyName := "Sample-" + sum[:12] + ".txt"
	list := testLANReq(b, "PROPFIND", "/webdav/"+davV2BooksDir, nil)
	if list.Code != 207 || strings.Contains(list.Body.String(), legacyName) || strings.Count(list.Body.String(), "SampleV2.txt") != 1 {
		t.Fatal(list.Code, list.Body)
	}
	if w := testLANReq(b, "GET", "/webdav/"+davV2BooksDir+legacyName, nil); w.Code != http.StatusNotFound {
		t.Fatal(w.Code, w.Body)
	}
	if w := testLANReq(b, "GET", "/webdav/"+v2Key, nil); w.Code != 200 || w.Body.String() != v2Text {
		t.Fatal(w.Code, w.Body)
	}
	checkLAN(t, b, v2Key, v2Text)
}

func TestLANCatalogSameName(t *testing.T) {
	const key = davV2BooksDir + "同名.txt"
	const first = "first edition"
	const second = "different book"
	for _, mode := range []string{"push", "pull", "auto", "reverse", "mirror"} {
		t.Run(mode, func(t *testing.T) {
			testLANPeers(t)
			a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
			pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
			seedLAN(t, a, key, first, 1)
			seedLAN(t, b, key, second, 1)
			for app, data := range map[*App]string{a: first, b: second} {
				seedLAN(t, app, davV2ResourcesPath, fmt.Sprintf(`{"version":2,"books":{"%s":"同名.txt"},"pending":{}}`, checkDigest(data)), 1)
			}
			stats := lanStats(lanStat("A", "book", "20261223", 120))
			notes := lanMarks(`"m":{"note":"saved"}`)
			seedLAN(t, a, phoneStatsPath, stats, 1)
			seedLAN(t, b, lanAnnotationsPath, notes, 1)
			switch mode {
			case "reverse":
				lanSyncOK(t, b, pa, "auto")
			case "mirror":
				testLANPeers(t, pb)
				a.mirrorLANBatch([]string{key, lanAnnotationsPath})
			default:
				lanSyncOK(t, a, pb, mode)
			}
			if mode != "pull" {
				checkLAN(t, b, phoneStatsPath, stats)
			}
			if mode != "push" {
				checkLAN(t, a, lanAnnotationsPath, notes)
			}
			if mode == "pull" || mode == "push" {
				lanSyncOK(t, b, pa, "auto")
			}
			if err := a.verifyLAN(context.Background(), lanBase(pb), "", pb.DeviceID, nil); err != nil {
				t.Fatal(err)
			}
			if again := lanSyncOK(t, b, pa, "auto"); again.PushedFiles+again.PulledFiles != 0 {
				t.Fatal(again)
			}
			lanSyncOK(t, c, pa, "pull")
			keep, other := first, second
			if mode == "pull" || mode != "push" && checkDigest(first) > checkDigest(second) {
				keep, other = other, keep
			}
			alias := davV2BooksDir + "同名-" + checkDigest(other)[:12] + ".txt"
			for _, app := range []*App{a, b, c} {
				raw, err := os.ReadFile(app.lanPath(davV2ResourcesPath))
				if err != nil {
					t.Fatal(err)
				}
				doc, err := decodeDAVV2Resources(raw)
				if err != nil || doc.Books[checkDigest(other)] != filepath.Base(alias) || doc.Books[checkDigest(keep)] != "同名.txt" {
					t.Fatalf("unexpected resources.json: %+v err=%v", doc, err)
				}
				list := testLANReq(app, "PROPFIND", "/webdav/"+davV2BooksDir, nil)
				for _, k := range []string{key, alias} {
					if !strings.Contains(list.Body.String(), formatWebDavHref(k, false)) {
						t.Fatal(list.Body)
					}
				}
			}
			testLANPeers(t, pa, pb)
			for k, data := range map[string]string{key: keep, alias: other} {
				if fileExists(c.lanPath(k)) || fileExists(b.lanPath(k)) == fileExists(a.lanPath(k)) {
					t.Fatal("unexpected original copies", k)
				}
				if w := testLANReq(c, "GET", "/webdav/"+k, nil); w.Code != 200 || w.Body.String() != data {
					t.Fatal(k, w.Code, w.Body)
				}
			}
			if mode == "auto" {
				testLANPeers(t)
				if w := testLANReq(c, "DELETE", "/webdav/"+alias, nil); w.Code != 204 {
					t.Fatal(w.Code, w.Body)
				}
				waitLANIdle(t, c)
				for _, peer := range []DiscoveredPeer{pa, pb} {
					lanSyncOK(t, c, peer, "auto")
				}
				for _, app := range []*App{a, b, c} {
					if fileExists(app.lanPath(alias)) {
						t.Fatal("deleted alias still local")
					}
					list := testLANReq(app, "PROPFIND", "/webdav/"+davV2BooksDir, nil)
					if strings.Contains(list.Body.String(), formatWebDavHref(alias, false)) || !strings.Contains(list.Body.String(), formatWebDavHref(key, false)) {
						t.Fatal(list.Body)
					}
				}
				checkLAN(t, c, key, keep)
			}
		})
	}
}

func TestLANCatalogPeerFailure(t *testing.T) {
	const key = "legado/books/File.txt"
	const data = "download from a healthy peer"
	for _, mode := range []string{"list before", "list after", "download", "truncated", "corrupt", "bad prefix", "stalled", "all failed"} {
		t.Run(mode, func(t *testing.T) {
			testLANPeers(t)
			badID := "A"
			if mode == "list after" {
				badID = "Z"
			}
			bad, good, client := testLANApp(t, badID), testLANApp(t, "B"), testLANApp(t, "C")
			seedLAN(t, good, key, data, 1)
			seedLAN(t, bad, key, data, 1)
			pg := testLANServe(t, good, nil)
			lanSyncOK(t, client, pg, "pull")
			h := bad.routes()
			var attempts atomic.Int32
			pb := testLANServe(t, bad, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(mode, "list") || mode == "all failed" || r.URL.Path == lanFileAPI {
					attempts.Add(1)
					switch mode {
					case "stalled":
						w.Header().Set("Content-Length", fmt.Sprint(len(data)))
						_, _ = w.Write([]byte(data[:5]))
						w.(http.Flusher).Flush()
						<-r.Context().Done()
					case "bad prefix":
						w.Header().Set("Content-Length", fmt.Sprint(len(data)))
						_, _ = w.Write([]byte("wrong"))
					case "truncated":
						w.Header().Set("Content-Length", fmt.Sprint(len(data)))
						_, _ = w.Write([]byte(data[:5]))
					case "corrupt":
						_, _ = w.Write([]byte(strings.Repeat("?", len(data))))
					default:
						http.Error(w, "unavailable", 503)
					}
					return
				}
				h.ServeHTTP(w, r)
			}))
			if mode == "all failed" {
				testLANPeers(t, pb)
			} else {
				testLANPeers(t, pb, pg)
			}
			w := testLANReq(client, "GET", "/webdav/"+key, nil)
			if attempts.Load() != 1 {
				t.Fatal("bad peer attempts", attempts.Load())
			}
			if mode == "all failed" {
				if w.Code == 200 || fileExists(client.lanPath(key)) {
					t.Fatal(w.Code, w.Body)
				}
				return
			}
			if w.Code != 200 || w.Body.String() != data {
				t.Fatal(w.Code, w.Body)
			}
			checkLAN(t, client, key, data)
		})
	}
}

func TestLANCatalogMirrorThirdPeer(t *testing.T) {
	const key = davV2BooksDir + "Book.epub"
	for _, otherID := range []string{"A", "Z"} {
		t.Run(otherID, func(t *testing.T) {
			a, b, c := testLANApp(t, "M"), testLANApp(t, "B"), testLANApp(t, otherID)
			seedLAN(t, a, key, "one", 1)
			seedLAN(t, b, key, "two", 1)
			// Force the normal native suffix to be occupied by a third book.
			sum := max(checkDigest("one"), checkDigest("two"))
			short := "LegadoPlus/Books/Book-" + sum[:12] + ".epub"
			long := "LegadoPlus/Books/Book-" + sum[:24] + ".epub"
			seedLAN(t, b, short, "do not overwrite", 1)
			testLANPeers(t, testLANServe(t, b, nil), testLANServe(t, c, nil))
			a.mirrorLANBatch([]string{key})
			checkLAN(t, b, short, "do not overwrite")
			for _, app := range []*App{a, b, c} {
				raw, err := os.ReadFile(app.lanPath(davV2ResourcesPath))
				if err != nil {
					t.Fatal(err)
				}
				doc, err := decodeDAVV2Resources(raw)
				if err != nil || doc.Books[sum] != filepath.Base(long) {
					t.Fatalf("unexpected resources.json: %+v err=%v", doc, err)
				}
				list := testLANReq(app, "PROPFIND", "/webdav/LegadoPlus/Books/", nil)
				if !strings.Contains(list.Body.String(), formatWebDavHref(long, false)) {
					t.Fatal(list.Body)
				}
			}
			if fileExists(c.lanPath(key)) || fileExists(c.lanPath(long)) {
				t.Fatal("mirror copied originals")
			}
		})
	}
}

func TestLANCatalogBidirectionalPairAndBackfill(t *testing.T) {
	const key = "legado/books/新书.epub"
	const data = "on-demand book bytes"

	t.Run("pair", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		if _, err := a.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		pinB, err := b.setRequirePin(true, false)
		if err != nil {
			t.Fatal(err)
		}
		pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
		pa.RequirePin, pb.RequirePin = true, true
		a.port, b.port = pa.Port, pb.Port

		// Authenticate a browser session on A, then pair A -> B with B's PIN only.
		cookie := &http.Cookie{Name: sessionCookieName, Value: "test-session"}
		a.mu.Lock()
		a.sessions[cookie.Value] = time.Now()
		a.mu.Unlock()
		body := fmt.Sprintf(`{"ip":%q,"port":%d,"pin":%q}`, pb.IP, pb.Port, pinB)
		req := httptest.NewRequest(http.MethodPost, "/api/sync/peers/pair", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1000"
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("pair failed: %d %s", w.Code, w.Body.String())
		}
		if a.getPeerToken("B") == "" || b.getPeerToken("A") == "" {
			t.Fatalf("expected bidirectional tokens, got A->B=%q B->A=%q", a.getPeerToken("B"), b.getPeerToken("A"))
		}

		seedLAN(t, a, key, data, 1)
		if _, err := a.syncLAN(context.Background(), lanBase(pb), a.getPeerToken("B"), "B", "auto", nil); err != nil {
			t.Fatal(err)
		}
		if fileExists(b.lanPath(key)) {
			t.Fatal("book should be catalog-only on B before download")
		}
		testLANPeers(t, pa)
		got := testLANReq(b, http.MethodGet, formatWebDavHref(key, false), nil)
		if got.Code != http.StatusOK || got.Body.String() != data {
			t.Fatalf("on-demand download failed after one-sided pair: %d %s", got.Code, got.Body.String())
		}
		checkLAN(t, b, key, data)
	})

	t.Run("backfill", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		if _, err := a.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		if _, err := b.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
		pa.RequirePin, pb.RequirePin = true, true
		a.port, b.port = pa.Port, pb.Port

		// Simulate legacy one-way pairing: only A has a token for B.
		tokB, err := b.issueTrustedPeerToken("A")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.upsertKnownPeer(KnownPeer{DeviceID: "B", IP: pb.IP, Port: pb.Port, RequirePin: true, PeerToken: tokB}); err != nil {
			t.Fatal(err)
		}
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: pa.IP, Port: pa.Port, RequirePin: true}); err != nil {
			t.Fatal(err)
		}
		seedLAN(t, a, key, data, 1)

		// One sync from A to B backfills the reverse token onto B.
		if _, err := a.syncLAN(context.Background(), lanBase(pb), tokB, "B", "auto", nil); err != nil {
			t.Fatal(err)
		}
		if b.getPeerToken("A") == "" {
			t.Fatal("expected reverse token backfilled on B")
		}
		testLANPeers(t, pa)
		got := testLANReq(b, http.MethodGet, formatWebDavHref(key, false), nil)
		if got.Code != http.StatusOK || got.Body.String() != data {
			t.Fatalf("on-demand download failed after backfill: %d %s", got.Code, got.Body.String())
		}
	})

	t.Run("reject-spoof", func(t *testing.T) {
		b := testLANApp(t, "B")
		if _, err := b.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		tokC, err := b.issueTrustedPeerToken("C")
		if err != nil {
			t.Fatal(err)
		}
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: "127.0.0.1", Port: 9527, PeerToken: "keep-me"}); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/sync/peer/trust", strings.NewReader(`{"sender":{"deviceId":"A","port":9527},"peerToken":"forged"}`))
		req.RemoteAddr = "127.0.0.1:1000"
		req.Header.Set(syncPeerTokenHeader, tokC)
		req.Header.Set("X-Box-Target", "B")
		w := httptest.NewRecorder()
		b.routes().ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for mismatched token owner, got %d %s", w.Code, w.Body.String())
		}
		if b.getPeerToken("A") != "keep-me" {
			t.Fatalf("expected A token preserved, got %q", b.getPeerToken("A"))
		}
	})

	t.Run("stale-token-backfill-and-clear", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		if _, err := a.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		if _, err := b.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
		pa.RequirePin, pb.RequirePin = true, true
		a.port, b.port = pa.Port, pb.Port

		// A has a valid token for B, while B holds a stale non-empty token for A.
		tokB, err := b.issueTrustedPeerToken("A")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.upsertKnownPeer(KnownPeer{DeviceID: "B", IP: pb.IP, Port: pb.Port, RequirePin: true, PeerToken: tokB}); err != nil {
			t.Fatal(err)
		}
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: pa.IP, Port: pa.Port, RequirePin: true, PeerToken: "stale-old-token"}); err != nil {
			t.Fatal(err)
		}
		seedLAN(t, a, key, data, 1)

		// Sync A -> B detects the mismatched fingerprint and overwrites B's stale token.
		if _, err := a.syncLAN(context.Background(), lanBase(pb), tokB, "B", "auto", nil); err != nil {
			t.Fatal(err)
		}
		if tok := b.getPeerToken("A"); tok == "" || tok == "stale-old-token" {
			t.Fatalf("expected stale token replaced on B, got %q", tok)
		}
		testLANPeers(t, pa)
		got := testLANReq(b, http.MethodGet, formatWebDavHref(key, false), nil)
		if got.Code != http.StatusOK || got.Body.String() != data {
			t.Fatalf("on-demand download failed after stale token backfill: %d %s", got.Code, got.Body.String())
		}

		// If B ever encounters a 401 during on-demand healLAN, it clears the confirmed-rejected token.
		const key2 = "legado/books/新书2.epub"
		seedLAN(t, a, key2, data, 2)
		if _, err := a.syncLAN(context.Background(), lanBase(pb), tokB, "B", "auto", nil); err != nil {
			t.Fatal(err)
		}
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: pa.IP, Port: pa.Port, RequirePin: true, PeerToken: "broken-again"}); err != nil {
			t.Fatal(err)
		}
		failed := testLANReq(b, http.MethodGet, formatWebDavHref(key2, false), nil)
		if failed.Code == http.StatusOK {
			t.Fatalf("expected failure with broken token, got 200")
		}
		if b.getPeerToken("A") != "" {
			t.Fatalf("expected rejected token cleared after 401, got %q", b.getPeerToken("A"))
		}
	})

	t.Run("legacy-peer-key-trust", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		if _, err := a.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		if _, err := b.setRequirePin(true, false); err != nil {
			t.Fatal(err)
		}
		pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
		pa.RequirePin, pb.RequirePin = true, true
		a.port, b.port = pa.Port, pb.Port

		// Legacy pairing stored A's token under "peer-xxxxxxxx" instead of "A".
		tokB, err := b.issueTrustedPeerToken("")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.upsertKnownPeer(KnownPeer{DeviceID: "B", IP: pb.IP, Port: pb.Port, RequirePin: true, PeerToken: tokB}); err != nil {
			t.Fatal(err)
		}
		seedLAN(t, a, key, data, 1)
		if _, err := a.syncLAN(context.Background(), lanBase(pb), tokB, "B", "auto", nil); err != nil {
			t.Fatal(err)
		}
		if b.getPeerToken("A") == "" {
			t.Fatal("expected reverse token backfilled via legacy peer- key")
		}
		if owner := b.trustedPeerIDForToken(tokB); owner != "A" {
			t.Fatalf("expected legacy trusted token rebound to A, got %q", owner)
		}
		testLANPeers(t, pa)
		got := testLANReq(b, http.MethodGet, formatWebDavHref(key, false), nil)
		if got.Code != http.StatusOK || got.Body.String() != data {
			t.Fatalf("on-demand download failed after legacy key backfill: %d %s", got.Code, got.Body.String())
		}
	})
}

func TestLANHealDiscoveryConcurrentAndFallback(t *testing.T) {
	const key = "legado/books/sample.epub"
	const data = "recovered book"

	t.Run("concurrent-known-probe", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		pa := testLANServe(t, a, nil)
		lanSyncOK(t, b, pa, "pull")

		// A hanging peer placed ahead of A in KnownPeers must not starve A's probe.
		hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		defer hang.Close()
		var hangPort int
		fmt.Sscanf(hang.URL, "http://127.0.0.1:%d", &hangPort)
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "DEAD", IP: "127.0.0.1", Port: hangPort}); err != nil {
			t.Fatal(err)
		}
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: pa.IP, Port: pa.Port}); err != nil {
			t.Fatal(err)
		}
		got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil)
		if got.Code != http.StatusOK || got.Body.String() != data {
			t.Fatalf("expected concurrent probe to reach A, got %d %s", got.Code, got.Body.String())
		}
	})

	t.Run("subnet-fallback-no-udp", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		pa := testLANServe(t, a, nil)
		lanSyncOK(t, b, pa, "pull")
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: "127.0.0.1", Port: 1, LastSyncUnix: 1}); err != nil {
			t.Fatal(err)
		}
		var scans atomic.Int32
		discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) {
			scans.Add(1)
			return []DiscoveredPeer{pa}, nil
		}
		got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil)
		if got.Code != http.StatusOK || got.Body.String() != data || scans.Load() != 1 {
			t.Fatalf("expected subnet fallback download, code=%d scans=%d body=%s", got.Code, scans.Load(), got.Body.String())
		}
		if k, ok := b.knownAddress("A"); !ok || k.Port != pa.Port {
			t.Fatalf("expected A address updated to %d, got %+v", pa.Port, k)
		}
	})

	t.Run("fast-pass-skips-subnet", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		pa := testLANServe(t, a, nil)
		lanSyncOK(t, b, pa, "pull")
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "OFFLINE", IP: "127.0.0.1", Port: 1, LastSyncUnix: 1}); err != nil {
			t.Fatal(err)
		}
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: pa.IP, Port: pa.Port, LastSyncUnix: 1}); err != nil {
			t.Fatal(err)
		}
		var scans atomic.Int32
		discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) {
			scans.Add(1)
			return nil, nil
		}
		got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil)
		if got.Code != http.StatusOK || got.Body.String() != data || scans.Load() != 0 {
			t.Fatalf("expected fast pass without subnet scan, code=%d scans=%d", got.Code, scans.Load())
		}
	})

	t.Run("remote-delete-returns-404", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		pa := testLANServe(t, a, nil)
		lanSyncOK(t, b, pa, "pull")
		if w := testLANReq(a, http.MethodDelete, "/webdav/"+key, nil); w.Code != http.StatusNoContent {
			t.Fatalf("delete on A failed: %d", w.Code)
		}
		waitLANIdle(t, a)
		testLANPeers(t, pa)
		if got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil); got.Code != http.StatusNotFound {
			t.Fatalf("expected 404 after peer deleted original, got %d %s", got.Code, got.Body.String())
		}
	})

	t.Run("cooldown-does-not-block-ondemand", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		pa := testLANServe(t, a, nil)
		lanSyncOK(t, b, pa, "pull")
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: "127.0.0.1", Port: 1, LastSyncUnix: 1}); err != nil {
			t.Fatal(err)
		}
		// Simulate background mirrorLANBatch having consumed the 5-minute address search cooldown.
		if !b.reserveAddressSearch() {
			t.Fatal("expected initial cooldown reservation")
		}
		var scans atomic.Int32
		discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) {
			scans.Add(1)
			return []DiscoveredPeer{pa}, nil
		}
		got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil)
		if got.Code != http.StatusOK || got.Body.String() != data || scans.Load() != 1 {
			t.Fatalf("expected on-demand download to bypass mirror cooldown, code=%d scans=%d body=%s", got.Code, scans.Load(), got.Body.String())
		}
	})

	t.Run("slow-known-peer-retry-skips-subnet", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		var infoCalls atomic.Int32
		h := a.routes()
		pa := testLANServe(t, a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/sync/info" && infoCalls.Add(1) == 1 {
				select {
				case <-time.After(1400 * time.Millisecond):
				case <-r.Context().Done():
					return
				}
			}
			h.ServeHTTP(w, r)
		}))
		lanSyncOK(t, b, pa, "pull")
		if err := b.upsertKnownPeer(KnownPeer{DeviceID: "A", IP: pa.IP, Port: pa.Port, LastSyncUnix: 1}); err != nil {
			t.Fatal(err)
		}
		var scans atomic.Int32
		discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) {
			scans.Add(1)
			return nil, nil
		}
		got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil)
		if got.Code != http.StatusOK || got.Body.String() != data || scans.Load() != 0 {
			t.Fatalf("expected slow-known retry to reach A without subnet scan, code=%d scans=%d body=%s", got.Code, scans.Load(), got.Body.String())
		}
	})

	t.Run("unrecorded-pin-off-peer-fallback", func(t *testing.T) {
		testLANPeers(t)
		a, b := testLANApp(t, "A"), testLANApp(t, "B")
		seedLAN(t, a, key, data, 1)
		pa := testLANServe(t, a, nil)
		lanSyncOK(t, b, pa, "pull")
		// B has no KnownPeers entry for A (e.g. PIN disabled on A, one-sided sync, UDP blocked).
		if err := b.removeKnownPeer("A"); err != nil {
			t.Fatal(err)
		}
		var scans atomic.Int32
		discoverSubnetPeersFn = func(context.Context, int, string) ([]DiscoveredPeer, error) {
			scans.Add(1)
			return []DiscoveredPeer{pa}, nil
		}
		got := testLANReq(b, http.MethodGet, "/webdav/"+key, nil)
		if got.Code != http.StatusOK || got.Body.String() != data || scans.Load() != 1 {
			t.Fatalf("expected subnet fallback for unrecorded peer, code=%d scans=%d body=%s", got.Code, scans.Load(), got.Body.String())
		}
	})
}
