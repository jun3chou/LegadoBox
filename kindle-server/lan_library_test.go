package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
