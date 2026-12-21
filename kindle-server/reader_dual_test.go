package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReaderCloudBeforeLAN(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	state := filepath.Join(root, "kindle-legado", "data", "source-state")
	path := filepath.Join(state, "reading-time-peers-v1")
	// Native checkpoint already imported this phone. There is no per-device
	// decomposition in the peers file and the LAN receipt ledger is empty.
	data := []byte("1 2400\n20261221 2400\nyears\n2026 2400\nbooks\nb_epub 2400 \"sample\"\t20261221:2400\n")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	inbox := filepath.Join(root, "kindle-legado", "inbox")
	if err := os.MkdirAll(inbox, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "webdav.json"), []byte(`{"url":"https://example.invalid/dav"}`), 0600); err != nil {
		t.Fatal(err)
	}
	book := ShelfBook{ID: "b_epub", Name: "sample"}
	for _, sec := range []int64{2400, 2400, 2700, 2400} {
		_, _, err := app.applyReaderReadingTimeSync(context.Background(), "phone1", "phone", book, map[string]int64{"20261221": sec}, false)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := readPeerReadingV2(root)
		if after.TotalSec != 2400 {
			t.Fatalf("native peer total %d, want 2400", after.TotalSec)
		}
	}
}

func TestReaderDualRejectsStaleRevisionAndDoesNotTouchPeers(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	h := app.routes()
	get := func() string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reader/bundle?id=b_epub", nil))
		var b struct {
			Revision string `json:"readerRevision"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.Revision == "" {
			t.Fatalf("bundle %s", rec.Body)
		}
		return b.Revision
	}
	post := func(revision string, seconds int64, note string) int {
		req := readerSyncRequest{BookID: "b_epub", ClientID: "phone1", Dual: true, ReaderRevision: revision, ReadingTime: map[string]int64{"20261221": seconds},
			Annotations: []ReaderAnnotationItem{{ID: "m_1", SyncNonce: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Chapter: "local://h_epub1/1", Start: 1, End: 7, Quote: "第二", Note: note}}}
		data, _ := json.Marshal(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/reader/sync", bytes.NewReader(data)))
		return rec.Code
	}
	initial := get()
	if code := post(initial, 2400, "新版"); code != 200 {
		t.Fatal(code)
	}
	if code := post(initial, 2400, "旧版"); code != 409 {
		t.Fatalf("stale write returned %d", code)
	}
	if _, present := readPeerReadingV2(root); present {
		t.Fatal("dual LAN path wrote opaque native peer aggregate")
	}
	items := readReaderAnnotations(root, "b_epub")
	if len(items) != 2 || items[1].Note != "新版" || items[1].SyncNonce != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected notes: %+v", items)
	}
	for _, sec := range []int64{2400, 2700, 2400} {
		if code := post(get(), sec, "新版"); code != 200 {
			t.Fatal(code)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "legado-box", "reader-peer-ledger.json"))
	var ledger readerTimeLedger
	if err != nil || json.Unmarshal(raw, &ledger) != nil || ledger["phone1"]["b_epub"]["20261221"] != 2700 {
		t.Fatal("unexpected phone receipt", string(raw))
	}
}

func TestReaderDualBusyPreservesData(t *testing.T) {
	root := t.TempDir()
	seedReaderSyncTestBook(t, root)
	app := newTestAppNoPin(root, 9527, "daemon", "TestKindle", 0)
	release, err := lockReaderCommit(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	before := readReaderProgressState(root, "b_epub")
	rec := httptest.NewRecorder()
	app.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/reader/sync", bytes.NewBufferString(`{"dual":true,"bookId":"b_epub","applyProgress":true,"progress":{"chapterIndex":1}}`)))
	if rec.Code != 409 || readReaderProgressState(root, "b_epub") != before {
		t.Fatal(rec.Code, rec.Body)
	}
}
