package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testShelfOrder = "kindle-legado/legado/shelf_order_v1.json"
	lanShelf       = "kindle-legado/legado/shelf_data_v1.json"
	lanPosition    = "legado/bookProgress/Book_Author.json"
)

func lanStat(id, book, day string, sec int) string {
	return fmt.Sprintf(`"%s":{"total":%d,"days":{"%s":%d},"years":{"%s":%d},"books":{"%s":{"title":"%s","seconds":%d,"days":{"%s":%d}}}}`, id, sec, day, sec, day[:4], sec, book, book, sec, day, sec)
}
func lanStats(records ...string) string { return "{" + strings.Join(records, ",") + "}" }

func lanMarks(marks string) string {
	return `{"version":1,"books":{"book":{"binding":{"source":"epub","bookUrl":"u","tocUrl":"t"},"marks":{` + marks + `}}}}`
}

func lanReadJSON[T any](t *testing.T, a *App, path string) T {
	t.Helper()
	var v T
	data, _, ok, e := a.readWebDavLocalFile(path)
	if e != nil || !ok {
		t.Fatalf("read %s: %v", path, e)
	}
	if e = json.Unmarshal(data, &v); e != nil {
		t.Fatal(e)
	}
	return v
}

func lanSyncOK(t *testing.T, a *App, p DiscoveredPeer, dir string) WebDavSyncResult {
	t.Helper()
	res, err := a.syncLAN(context.Background(), lanBase(p), "", p.DeviceID, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestLANReadersRoundTrip(t *testing.T) {
	for _, base := range []bool{false, true} {
		for _, sameBook := range []bool{false, true} {
			t.Run(fmt.Sprintf("baseline=%t/sameBook=%t", base, sameBook), func(t *testing.T) {
				a, b := testLANApp(t, "AAA"), testLANApp(t, "BBB")
				pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
				old := lanStat("history", "book", "20251231", 100)
				if base {
					seedLAN(t, a, phoneStatsPath, lanStats(old), 10)
					seedLAN(t, a, lanAnnotationsPath, lanMarks(`"old":{"note":"original"}`), 10)
					lanSyncOK(t, a, pb, "auto")
				}
				other := "other"
				if sameBook {
					other = "book"
				}
				seedLAN(t, a, phoneStatsPath, lanStats(old, lanStat("AAA", "book", "20260101", 600)), 30)
				seedLAN(t, b, phoneStatsPath, lanStats(old, lanStat("BBB", other, "20260101", 1380)), 20)
				seedLAN(t, a, lanAnnotationsPath, lanMarks(`"old":null,"new":{"note":"edited"},"bookmark":{"start":1,"end":1}`), 30)
				seedLAN(t, b, lanAnnotationsPath, lanMarks(`"old":{"note":"original"},"highlight":{"start":1,"end":5,"quote":"text"}`), 20)
				seedLAN(t, a, lanTestBook, `{"version":1,"books":{"book":{"binding":{"bookUrl":"url"},"positions":{"a":{"chapter":"1","offset":10}}},"onlyA":{"positions":{}}}}`, 30)
				seedLAN(t, b, lanTestBook, `{"version":1,"books":{"book":{"binding":{"bookUrl":"url"},"positions":{"b":{"chapter":"2","offset":15}}},"onlyB":{"positions":{}}}}`, 20)
				seedLAN(t, a, lanShelf, `{"groups":{"g":{"value":"old","revision":1}},"members":{"g":{"a":{"value":true,"revision":1}}},"pins":{"g":{"value":true,"revision":1}}}`, 30)
				seedLAN(t, b, lanShelf, `{"groups":{"g":{"value":"new","revision":2}},"members":{"g":{"a":{"value":false,"revision":2},"b":{"value":true,"revision":3}}},"pins":{"g":{"value":false,"revision":2}}}`, 20)
				const newer = `{"name":"Book","author":"Author","durChapterIndex":2,"durChapterPos":0,"durChapterTime":201}`
				seedLAN(t, a, lanPosition, `{"name":"Book","author":"Author","durChapterIndex":10,"durChapterPos":888,"durChapterTime":200}`, 30)
				seedLAN(t, b, lanPosition, newer, 20)
				lanSyncOK(t, a, pb, "auto")
				for _, app := range []*App{a, b} {
					stats := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
					if len(stats) != 3 || stats["history"].Total != 100 || stats["AAA"].Books["book"].Seconds != 600 || stats["BBB"].Books[other].Seconds != 1380 {
						t.Fatal(stats)
					}
					notes := lanReadJSON[struct {
						Books map[string]struct{ Marks map[string]any }
					}](t, app, lanAnnotationsPath)
					m := notes.Books["book"].Marks
					if len(m) != 4 || m["old"] != nil || m["new"] == nil || m["bookmark"] == nil || m["highlight"] == nil {
						t.Fatal(m)
					}
					lib := lanReadJSON[struct {
						Books map[string]struct{ Positions map[string]any }
					}](t, app, lanTestBook)
					if len(lib.Books) != 3 || len(lib.Books["book"].Positions) != 2 {
						t.Fatal(lib)
					}
					checkLAN(t, app, lanPosition, newer)
					checkLAN(t, app, lanShelf, `{"groups":{"g":{"value":"new","revision":2}},"members":{"g":{"a":{"value":false,"revision":2},"b":{"value":true,"revision":3}}},"pins":{"g":{"value":false,"revision":2}}}`)
				}
				for _, res := range []WebDavSyncResult{lanSyncOK(t, b, pa, "auto"), lanSyncOK(t, a, pb, "auto")} {
					if res.PushedFiles+res.PulledFiles != 0 || res.SkippedFiles != 5 {
						t.Fatal(res)
					}
				}
			})
		}
	}
}

func TestLANIndependentShelfOrder(t *testing.T) {
	for _, baseline := range []bool{false, true} {
		t.Run(fmt.Sprint(baseline), func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
			if baseline {
				seedLAN(t, a, testShelfOrder, `["one","two"]`, 1)
				lanSyncOK(t, a, pb, "auto")
				checkLAN(t, b, testShelfOrder, `["one","two"]`)
			}
			const left, right = `["two","one"]`, `["one","three","two"]`
			seedLAN(t, a, testShelfOrder, left, 2)
			seedLAN(t, b, testShelfOrder, right, 3)
			seedLAN(t, a, phoneStatsPath, lanStats(lanStat("A", "one", "20261201", 10)), 2)
			seedLAN(t, b, phoneStatsPath, lanStats(lanStat("B", "one", "20261201", 20)), 3)
			lanSyncOK(t, a, pb, "auto")
			for _, app := range []*App{a, b} {
				stats := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
				if stats["A"].Total != 10 || stats["B"].Total != 20 {
					t.Fatal(stats)
				}
			}
			for _, result := range []WebDavSyncResult{lanSyncOK(t, b, pa, "auto"), lanSyncOK(t, a, pb, "auto")} {
				if result.PushedFiles+result.PulledFiles != 0 || result.SkippedFiles != 2 {
					t.Fatal(result)
				}
			}
			checkLAN(t, a, testShelfOrder, left)
			checkLAN(t, b, testShelfOrder, right)
		})
	}
}

func TestLANOrderVerificationAndDeletion(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	p := testLANServe(t, b, nil)
	testLANPeers(t)
	seedLAN(t, a, testShelfOrder, `["a"]`, 1)
	lanSyncOK(t, a, p, "auto")
	seedLAN(t, b, testShelfOrder, `["b"]`, 2)
	if res := lanSyncOK(t, a, p, "auto"); res.keptOrder != nil || res.PulledFiles != 1 {
		t.Fatal(res)
	}
	checkLAN(t, a, testShelfOrder, `["b"]`)
	seedLAN(t, a, testShelfOrder, `["a","b"]`, 3)
	seedLAN(t, b, testShelfOrder, `["b","a"]`, 4)
	res := lanSyncOK(t, a, p, "auto")
	verify := func() error {
		return a.verifyLAN(context.Background(), lanBase(p), "", p.DeviceID, res.keptOrder)
	}
	if res.keptOrder == nil || verify() != nil {
		t.Fatal("expected a stable pair of independent orders")
	}
	seedLAN(t, b, testShelfOrder, `["b","c","a"]`, 5)
	if err := verify(); !errors.Is(err, errLANChanged) {
		t.Fatalf("late change was ignored: %v", err)
	}
	if w := testLANReq(a, "DELETE", "/webdav/"+testShelfOrder, nil); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	waitLANIdle(t, a)
	if err := syncTestLAN(a, p); !errors.Is(err, errLANConflict) {
		t.Fatalf("delete/edit conflict was ignored: %v", err)
	}
	checkLAN(t, b, testShelfOrder, `["b","c","a"]`)
}

func TestLANMultiReaderConvergence(t *testing.T) {
	for _, order := range []string{"ABC", "ACB", "BCA", "BAC", "CAB", "CBA"} {
		t.Run(order, func(t *testing.T) {
			hub := testLANApp(t, "hub")
			if err := writeFileAtomic0600(filepath.Join(hub.root, "kindle-legado", "VERSION"), []byte("0.7.1")); err != nil {
				t.Fatal(err)
			}
			orderFor := func(a *App) string { return fmt.Sprintf(`{"order":[%q]}`, a.getDeviceID()) }
			seedLAN(t, hub, testShelfOrder, orderFor(hub), 1)
			apps := []*App{hub}
			var peers []DiscoveredPeer
			for i, id := range order {
				a := testLANApp(t, string(id))
				seedLAN(t, a, testShelfOrder, orderFor(a), 1)
				apps = append(apps, a)
				peer := testLANServe(t, a, nil)
				// The real handler sorts discovered devices by name.
				peer.DeviceName = fmt.Sprint(i)
				if _, err := a.updateBoxConfig(func(c *BoxConfig) error { c.DeviceAlias = peer.DeviceName; return nil }); err != nil {
					t.Fatal(err)
				}
				peers = append(peers, peer)
				book, day, n := "one", "20251231", 50
				if id == 'B' {
					book = "two"
					n = 70
				}
				if id == 'C' {
					day = "20260101"
					n = 90
				}
				seedLAN(t, a, phoneStatsPath, lanStats(lanStat("phone", book, day, n), lanStat(string(id), "one", day, 10)), 10)
				seedLAN(t, a, lanAnnotationsPath, lanMarks(fmt.Sprintf(`"%c":{"note":"%c"}`, id, id)), 10)
			}
			seedLAN(t, hub, phoneStatsPath, lanStats(lanStat("phone", "one", "20251231", 40)), 10)
			testLANPeers(t, peers...)
			for round := 0; round < 2; round++ {
				w := testLANReq(hub, "POST", "/api/sync/run", strings.NewReader("{}"))
				var result struct {
					OK          bool
					SyncedPeers int
					Outcomes    []SyncPeerOutcome
				}
				if json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.OK || result.SyncedPeers != 3 {
					t.Fatal(w.Body)
				}
				for i, o := range result.Outcomes {
					if o.DeviceID != string(order[i]) {
						t.Fatalf("unexpected order: %v", result.Outcomes)
					}
					if !o.KeptShelfOrder || !strings.Contains(o.Summary, "书架排序各自保留") {
						t.Fatal(o)
					}
					if round > 0 && o.PulledFiles+o.PushedFiles != 0 {
						t.Fatal(o)
					}
				}
				for _, app := range apps {
					checkLAN(t, app, testShelfOrder, orderFor(app))
					s := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
					p := s["phone"]
					if len(s) != 4 || p.Total != 210 || p.Days["20251231"] != 120 || p.Years["2026"] != 90 || p.Books["one"].Seconds != 140 || p.Books["two"].Seconds != 70 {
						t.Fatal(s)
					}
					checkLAN(t, app, lanAnnotationsPath, `{"books":{"book":{"binding":{"bookUrl":"u","source":"epub","tocUrl":"t"},"marks":{"A":{"note":"A"},"B":{"note":"B"},"C":{"note":"C"}}}},"version":1}`)
				}
			}
		})
	}
}

func TestLANAllFailuresPreserveBatch(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	testLANPeers(t, testLANServe(t, b, nil))
	for i, app := range []*App{a, b} {
		seedLAN(t, app, testShelfOrder, fmt.Sprintf(`["book%d"]`, i), 1)
		seedLAN(t, app, phoneStatsPath, fmt.Sprintf(`{"broken":%d}`, i), 1)
		seedLAN(t, app, lanAnnotationsPath, lanMarks(fmt.Sprintf(`"same":{"note":"%d"}`, i)), 2)
		seedLAN(t, app, lanTestBook, fmt.Sprintf(`{"books":{"A":{"chapter":%d,"updatedAt":9}}}`, i), 3)
	}
	seedLAN(t, a, "onlyA", "a", 1)
	seedLAN(t, b, "onlyB", "b", 1)
	w := testLANReq(a, "POST", "/api/sync/run", strings.NewReader("{}"))
	var result struct {
		OK       bool
		Outcomes []SyncPeerOutcome
	}
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.OK || len(result.Outcomes) != 1 {
		t.Fatal(w.Body)
	}
	msg := result.Outcomes[0].Error
	for _, s := range []string{phoneStatsPath, lanAnnotationsPath, lanTestBook, "共 3 项"} {
		if strings.Count(msg, s) != 1 {
			t.Fatal(msg)
		}
	}
	for i, app := range []*App{a, b} {
		checkLAN(t, app, testShelfOrder, fmt.Sprintf(`["book%d"]`, i))
		checkLAN(t, app, phoneStatsPath, fmt.Sprintf(`{"broken":%d}`, i))
		checkLAN(t, app, lanAnnotationsPath, lanMarks(fmt.Sprintf(`"same":{"note":"%d"}`, i)))
		checkLAN(t, app, lanTestBook, fmt.Sprintf(`{"books":{"A":{"chapter":%d,"updatedAt":9}}}`, i))
		if items, e := app.listWebDavManifest(); e != nil || len(items) != 5 {
			t.Fatal(items, e)
		}
	}
}

func TestLANReaderDirectionsAndReconnect(t *testing.T) {
	for _, dir := range []string{"push", "pull", "mirror"} {
		t.Run(dir, func(t *testing.T) {
			a, b := testLANApp(t, "AAA"), testLANApp(t, "BBB")
			pa, pb := testLANServe(t, a, nil), testLANServe(t, b, nil)
			left := lanStats(lanStat("a", "one", "20261201", 10))
			right := lanStats(lanStat("b", "two", "20261201", 20))
			seedLAN(t, a, phoneStatsPath, left, 1)
			seedLAN(t, b, phoneStatsPath, right, 2)
			seedLAN(t, a, testShelfOrder, `["a"]`, 1)
			seedLAN(t, b, testShelfOrder, `["b"]`, 2)
			switch dir {
			case "mirror":
				testLANPeers(t)
				a.mirrorLANBatch([]string{phoneStatsPath, testShelfOrder})
				checkLAN(t, a, phoneStatsPath, left)
				testLANPeers(t, pb)
				a.mirrorLANBatch(nil)
			case "pull":
				lanSyncOK(t, a, pb, dir)
				checkLAN(t, b, phoneStatsPath, right)
			case "push":
				lanSyncOK(t, a, pb, dir)
				checkLAN(t, a, phoneStatsPath, left)
			}
			if dir == "mirror" {
				for _, app := range []*App{a, b} {
					if len(lanReadJSON[map[string]any](t, app, phoneStatsPath)) != 2 {
						t.Fatal("pending mirror lost")
					}
				}
			}
			lanSyncOK(t, b, pa, "auto")
			checkLAN(t, a, testShelfOrder, `["a"]`)
			checkLAN(t, b, testShelfOrder, `["b"]`)
			for _, app := range []*App{a, b} {
				stats := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
				if stats["a"].Total != 10 || stats["b"].Total != 20 {
					t.Fatal(stats)
				}
			}
		})
	}
}

func TestLANReaderConflictGuards(t *testing.T) {
	valid := lanStats(lanStat("a", "one", "20261201", 10))
	old := lanMarks(`"x":{"note":"keep"}`)
	const position = `{"name":"Book","author":"Author","durChapterIndex":2,"durChapterPos":0,"durChapterTime":201}`
	for _, tc := range []struct{ name, path, l, r string }{
		{"negative", phoneStatsPath, valid, lanStats(lanStat("a", "one", "20260101", -1))},
		{"malformed", phoneStatsPath, valid, "{"},
		{"badDay", phoneStatsPath, valid, lanStats(lanStat("a", "one", "20260230", 1))},
		{"unsupported", phoneStatsPath, valid, strings.Replace(valid, `"total"`, `"unknown":0,"total"`, 1)},
		{"overflow", phoneStatsPath, valid, strings.ReplaceAll(lanStats(lanStat("a", "two", "20261201", 777)), "777", "9223372036854775807")},
		{"tooLarge", phoneStatsPath, valid, strings.Repeat(" ", lanMergeLimit) + "{}"},
		{"ambiguousTitle", phoneStatsPath, valid, strings.Replace(valid, `"title":"one"`, `"title":"other"`, 1)},
		{"wrongFile", "other.json", old, lanMarks(`"y":{"note":"other"}`)},
		{"futureSchema", lanAnnotationsPath, old, strings.Replace(old, `"version":1`, `"version":2`, 1)},
		{"bindingMismatch", lanAnnotationsPath, old, strings.Replace(old, `"bookUrl":"u"`, `"bookUrl":"v"`, 1)},
		{"sameID", lanAnnotationsPath, old, lanMarks(`"x":{"note":"different"}`)},
		{"unversioned", lanTestBook, `{"books":{"b":{"chapter":1}}}`, `{"books":{"b":{"chapter":2}}}`},
		{"sameRevision", lanShelf, `{"pins":{"b":{"value":true,"revision":1}}}`, `{"pins":{"b":{"value":false,"revision":1}}}`},
		{"sameTime", lanPosition, position, strings.Replace(position, "Index\":2", "Index\":3", 1)},
		{"otherAuthor", lanPosition, position, strings.ReplaceAll(strings.Replace(position, "201", "200", 1), "Author", "Other")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := mergeLANJSON(tc.path, []byte(tc.l), []byte(tc.r)); e != errLANConflict {
				t.Fatalf("expected conflict, got %v", e)
			}
		})
	}
}

func TestLANReaderPrunedHistory(t *testing.T) {
	a := `{"device":{"total":999,"years":{"2025":800},"days":{"20251201":60},"books":{"one":{"title":"one","seconds":500,"days":{}}}}}`
	b := lanStats(lanStat("device", "one", "20260101", 90))
	data, e := mergeLANJSON(phoneStatsPath, []byte(a), []byte(b))
	if e != nil {
		t.Fatal(e)
	}
	var s map[string]legadoWebDavReadingDevice
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	d := s["device"]
	if d.Total != 999 || d.Years["2025"] != 800 || d.Years["2026"] != 90 || d.Books["one"].Seconds != 500 {
		t.Fatal(d)
	}
	for _, other := range []string{a, b, string(data)} {
		out, e := mergeLANJSON(phoneStatsPath, []byte(other), data)
		if e != nil || string(out) != string(data) {
			t.Fatal("unstable history", e, string(out))
		}
	}
}

func TestLANReaderConcurrentEditRetry(t *testing.T) {
	for _, side := range []string{"local", "remote"} {
		t.Run(side, func(t *testing.T) {
			a, b := testLANApp(t, "A"), testLANApp(t, "B")
			data := func(id string, n int) string { return lanStats(lanStat(id, "book", "20261221", n)) }
			seedLAN(t, a, phoneStatsPath, data("a", 10), 10)
			seedLAN(t, b, phoneStatsPath, data("b", 20), 20)
			h := b.routes()
			p := testLANServe(t, b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == lanFileAPI && r.Method == "PUT" {
					app, id := a, "a"
					if side == "remote" {
						app, id = b, "b"
					}
					if e := app.writeWebDavLocalFile(phoneStatsPath, []byte(data(id, 99)), 99); e != nil {
						t.Error(e)
					}
				}
				h.ServeHTTP(w, r)
			}))
			if e := syncTestLAN(a, p); e == nil {
				t.Fatal("stale sync overwrote a concurrent edit")
			}
			wantA, wantB := 10, 20
			if side == "remote" {
				wantB = 99
			} else {
				wantA = 99
			}
			checkLAN(t, a, phoneStatsPath, data("a", wantA))
			checkLAN(t, b, phoneStatsPath, data("b", wantB))
			lanSyncOK(t, a, testLANServe(t, b, nil), "auto")
			for _, app := range []*App{a, b} {
				d := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
				if d["a"].Total != int64(wantA) || d["b"].Total != int64(wantB) {
					t.Fatal(d)
				}
			}
		})
	}
}

func TestLANReaderNativeReplay(t *testing.T) {
	a, b := testLANApp(t, "A"), testLANApp(t, "B")
	testLANPeers(t)
	defer waitLANIdle(t, a)
	left := lanStats(lanStat("a", "one", "20261201", 11))
	right := lanStats(lanStat("b", "one", "20261201", 12))
	// Imported pre-index files have digest-based ancestors.
	for app, src := range map[*App]string{a: left, b: right} {
		path := app.lanPath(phoneStatsPath)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	lanSyncOK(t, a, testLANServe(t, b, nil), "auto")
	a.lan.index = nil
	w := testLANReq(a, "PUT", "/webdav/"+phoneStatsPath, strings.NewReader(left))
	if w.Code != 412 {
		t.Fatalf("stale native update: %d %s", w.Code, w.Body)
	}
	s := lanReadJSON[map[string]legadoWebDavReadingDevice](t, a, phoneStatsPath)
	if len(s) != 2 || s["a"].Total != 11 || s["b"].Total != 12 {
		t.Fatal(s)
	}
}

func TestLANReaderDisjointPrunedYears(t *testing.T) {
	left := `{"device":{"total":600,"years":{"2025":600},"days":{},"books":{"a":{"title":"a","seconds":600,"days":{}}}}}`
	right := `{"device":{"total":300,"years":{"2026":300},"days":{},"books":{"b":{"title":"b","seconds":300,"days":{}}}}}`
	merged, err := mergeLANJSON(phoneStatsPath, []byte(left), []byte(right))
	if err != nil {
		t.Fatal(err)
	}
	var stats map[string]legadoWebDavReadingDevice
	if err = json.Unmarshal(merged, &stats); err != nil || stats["device"].Total != 900 {
		t.Fatal(err, string(merged))
	}
}

func TestLANReaderPhoneAndKindlePaths(t *testing.T) {
	a, b, c := testLANApp(t, "A"), testLANApp(t, "B"), testLANApp(t, "C")
	pa, pb, pc := testLANServe(t, a, nil), testLANServe(t, b, nil), testLANServe(t, c, nil)
	phone := phoneReadingStatsDeviceID("same-phone")
	for i, app := range []*App{a, b} {
		raw := lanStats(lanStat(app.getDeviceID(), "one", "20261221", 100))
		sec := int64(30 + i*10)
		rec := legadoWebDavReadingDevice{Total: sec, Days: map[string]int64{"20261221": sec}, Years: map[string]int64{"2026": sec}, Books: map[string]legadoWebDavReadingBook{"one": {Title: "one", Seconds: sec, Days: map[string]int64{"20261221": sec}}}}
		data, changed, err := mergePhoneReadingStatsJSON([]byte(raw), phone, rec)
		if err != nil || !changed {
			t.Fatal(err)
		}
		seedLAN(t, app, phoneStatsPath, string(data), 10)
	}
	// C was offline with an older cloud copy. Exchange pairwise in a ring.
	seedLAN(t, c, phoneStatsPath, lanStats(lanStat(phone, "one", "20261221", 20)), 5)
	lanSyncOK(t, a, pb, "auto")
	lanSyncOK(t, b, pc, "auto")
	lanSyncOK(t, c, pa, "auto")
	lanSyncOK(t, a, pb, "auto")
	for _, app := range []*App{a, b, c} {
		stats := lanReadJSON[map[string]legadoWebDavReadingDevice](t, app, phoneStatsPath)
		if len(stats) != 3 || stats["A"].Total != 100 || stats["B"].Total != 100 || stats[phone].Total != 40 {
			t.Fatal(stats)
		}
	}
}

func TestLANMergeNativeEditLedgers(t *testing.T) {
	idA := strings.Repeat("a", 32)
	idB := strings.Repeat("b", 32)
	idC := strings.Repeat("c", 32)
	srcA := strings.Repeat("1", 64)
	srcB := strings.Repeat("2", 64)
	hash1 := strings.Repeat("d", 64)
	hash2 := strings.Repeat("e", 64)

	// shelf_edits_v1.json: disjoint keys merge; higher rev wins; same rev true > false.
	shelfL := fmt.Sprintf(`{"%s":{"revision":1,"value":false},"%s":{"revision":2,"value":false}}`, idA, idB)
	shelfR := fmt.Sprintf(`{"%s":{"revision":1,"value":true},"%s":{"revision":1,"value":true},"%s":{"revision":3,"value":true}}`, idA, idB, idC)
	mergedShelf, err := mergeLANJSON(lanShelfEditsPath, []byte(shelfL), []byte(shelfR))
	if err != nil {
		t.Fatal(err)
	}
	gotShelf, err := decodeLANBoolEdits(mergedShelf, 32)
	if err != nil || len(gotShelf) != 3 || !*gotShelf[idA].Value || *gotShelf[idB].Value || !*gotShelf[idC].Value {
		t.Fatalf("mergedShelf=%s err=%v", mergedShelf, err)
	}
	// Idempotent & symmetric
	mergedShelf2, err := mergeLANJSON(lanShelfEditsPath, []byte(shelfR), []byte(shelfL))
	if err != nil || !bytes.Equal(mergedShelf, mergedShelf2) {
		t.Fatalf("non-symmetric shelf merge: %s vs %s (%v)", mergedShelf, mergedShelf2, err)
	}
	// Identical JSON returns deterministically smallest bytes (' ' 0x20 < '"' 0x22)
	altL := fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, idA)
	altR := fmt.Sprintf(`{"%s":{"revision":1, "value":true}}`, idA)
	tie, err := mergeLANJSON(lanShelfEditsPath, []byte(altL), []byte(altR))
	if err != nil || string(tie) != altR {
		t.Fatalf("tie=%q want=%q err=%v", tie, altR, err)
	}

	// source_edits_v1.json: 64-hex keys
	srcL := fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, srcA)
	srcR := fmt.Sprintf(`{"%s":{"revision":1,"value":false}}`, srcB)
	mergedSrc, err := mergeLANJSON(lanSourceEditsPath, []byte(srcL), []byte(srcR))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeLANBoolEdits(mergedSrc, 64); err != nil || len(got) != 2 || !*got[srcA].Value || *got[srcB].Value {
		t.Fatalf("mergedSrc=%s err=%v", mergedSrc, err)
	}

	// cover_edits_v1.json: Some > None, hash lexical order on tie, null preserved (no omitempty).
	covL := fmt.Sprintf(`{"%s":{"revision":1,"value":null},"%s":{"revision":2,"value":"%s"},"%s":{"revision":4,"value":null}}`, idA, idB, hash1, idC)
	covR := fmt.Sprintf(`{"%s":{"revision":1,"value":"%s"},"%s":{"revision":2,"value":"%s"},"%s":{"revision":3,"value":"%s"}}`, idA, hash1, idB, hash2, idC, hash1)
	mergedCov, err := mergeLANJSON(lanCoverEditsPath, []byte(covL), []byte(covR))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mergedCov), fmt.Sprintf(`"%s":{"revision":4,"value":null}`, idC)) {
		t.Fatalf("expected explicit null preserved in %s", mergedCov)
	}
	gotCov, err := decodeLANCoverEdits(mergedCov)
	if err != nil || !gotCov[idA].HasValue || gotCov[idA].Hash != hash1 || gotCov[idB].Hash != hash2 || gotCov[idC].HasValue {
		t.Fatalf("mergedCov=%s err=%v", mergedCov, err)
	}

	// Invalid cases must return errLANConflict.
	for _, tc := range []struct{ path, l, r string }{
		{lanShelfEditsPath, `{"bad":{"revision":1,"value":true}}`, `{}`},
		{lanShelfEditsPath, fmt.Sprintf(`{"%s":{"revision":0,"value":true}}`, idA), `{}`},
		{lanShelfEditsPath, fmt.Sprintf(`{"%s":{"revision":1}}`, idA), `{}`},
		{lanShelfEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":true,"extra":1}}`, idA), `{}`},
		{lanSourceEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":true}}`, idA), `{}`},
		{lanCoverEditsPath, fmt.Sprintf(`{"%s":{"revision":1,"value":"not-a-hash"}}`, idA), `{}`},
		{lanCoverEditsPath, fmt.Sprintf(`{"%s":{"revision":1}}`, idA), `{}`},
	} {
		if _, err := mergeLANJSON(tc.path, []byte(tc.l), []byte(tc.r)); !errors.Is(err, errLANConflict) {
			t.Fatalf("expected conflict for %s %s, got %v", tc.path, tc.l, err)
		}
	}
}
