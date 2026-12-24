package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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
	put(a.lanPath(editsDir+"library_v1.json"), fmt.Sprintf(`{"version":1,"books":{"id":{"name":"E","binding":{"bookUrl":"local://%s"}}}}`, checkDigest("five")))
	pending := filepath.Join(filepath.Dir(shelf), "kindle-webdav.json")
	put(pending, fmt.Sprintf(`{"books":{"id":{"positions":[1,2]}},"pending":{"id":{"name":"dupe","binding":{"bookUrl":"local://%s"}},"pending":{"name":"F","binding":{"bookUrl":"local://%s"}}}}`, checkDigest("one"), checkDigest("six")))
	local := func(s string) string {
		return filepath.Join(a.root, "kindle-legado", "data", "books", checkDigest(s), "book.epub")
	}
	put(local("one"), "one")
	put(local("two"), "broken")
	put(a.lanPath("legado/books/原文件.epub"), "two")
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
	seedLAN(t, a, lanTestBook, lib, 1)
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
			if (o.DeviceID == "B") != (o.DeferredOriginals == 1) {
				t.Fatal(w.Body)
			}
		}
		for _, app := range []*App{a, b, c} {
			checkLAN(t, app, lanTestBook, lib)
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
		checkLAN(t, c, original, book)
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

func TestLANRemovedLibrary(t *testing.T) {
	for _, direction := range []string{"push", "pull", "mirror", "heal", "auto"} {
		t.Run(direction, func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
			const raw = `{"version":1,"extra":5,"books":{"deleted":{"binding":{"bookUrl":"local://gone"}},"same":{"binding":{"bookUrl":"local://changed"}},"again":{"binding":{"bookUrl":"local://again"}},"other":{"binding":{"bookUrl":"local://other"}}}}`
			seedLAN(t, a, lanTestBook, raw, 1)
			for file, data := range map[string]string{
				shelfRemovedPath(a.root): `{"items":[{"id":"deleted","bookUrl":"local://gone"},{"id":"same","bookUrl":"local://old"},{"id":"again","bookUrl":"local://again"},{"id":"other","bookUrl":"local://other"}]}`,
				shelfStatePath(a.root):   `[{"id":"again","bookUrl":"local://again"}]`,
				shelfStatePath(b.root):   `[{"id":"other","bookUrl":"local://other"}]`,
			} {
				if e := writeFileAtomic0600(file, []byte(data)); e != nil {
					t.Fatal(e)
				}
			}
			switch direction {
			case "pull":
				lanSyncOK(t, b, pa, "pull")
			case "mirror":
				testLANPeers(t, pb)
				a.mirrorLANBatch([]string{lanTestBook})
			case "heal":
				testLANPeers(t, pa)
				if e := b.healLAN(context.Background(), lanTestBook); e != nil {
					t.Fatal(e)
				}
			case "auto":
				seedLAN(t, b, lanTestBook, raw, 1)
				lanSyncOK(t, b, pa, "auto")
			default:
				lanSyncOK(t, a, pb, "push")
			}
			check := func(app *App) {
				doc := lanReadJSON[struct {
					Extra int
					Books map[string]json.RawMessage
				}](t, app, lanTestBook)
				if doc.Extra != 5 || len(doc.Books) != 3 || doc.Books["deleted"] != nil {
					t.Fatal(doc)
				}
			}
			check(b)
			lanSyncOK(t, b, pa, "auto")
			check(a)
			if res := lanSyncOK(t, a, pb, "auto"); res.PushedFiles+res.PulledFiles != 0 {
				t.Fatal(res)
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
		writeJSON(w, 200, listing)
	}))
	res := lanSyncOK(t, a, p, "auto")
	if len(res.deferred) != n || res.PulledFiles != 2 || res.PushedFiles != 1 {
		t.Fatal(len(res.deferred), res.PulledFiles, res.PushedFiles)
	}
	checkLAN(t, b, other, "outgoing")
	checkLAN(t, a, lanAnnotationsPath, lanMarks(`"m":{"note":"saved"}`))
	ctx := context.WithValue(context.Background(), deferredLANKey{}, res.deferred)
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
