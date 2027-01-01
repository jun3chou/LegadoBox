package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func doStubReq(t *testing.T, h http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestReadingStubsCRUDAndValidation(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, 8080, "manual", "test", 10*time.Minute)
	app.requirePin = false
	h := app.routes()

	// 1. Empty GET
	rec := doStubReq(t, h, http.MethodGet, "/api/reading-stubs", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		OK      bool          `json:"ok"`
		Items   []ReadingStub `json:"items"`
		NextSeq int           `json:"nextSeq"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if !listResp.OK || listResp.Items == nil || len(listResp.Items) != 0 || listResp.NextSeq != 1 {
		t.Fatalf("unexpected empty GET: %+v", listResp)
	}

	// 2. POST create while legado is "running" (must NOT be blocked by legado_running)
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return true }
	defer func() { isLegadoRunningFn = origRunning }()

	rec = doStubReq(t, h, http.MethodPost, "/api/reading-stubs", ReadingStub{
		BookID:       "b1",
		Name:         "悉达多",
		Author:       "赫尔曼·黑塞",
		CoverFile:    "c1.jpg",
		FinishedDate: "20261012",
		TotalSec:     14400,
		ActiveDays:   5,
		Rating:       5,
		Note:         "河流一直在歌唱",
		Quote:        "智慧是无法传授的。",
		Color:        "#1C3A4E",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST b1 failed: %d %s", rec.Code, rec.Body.String())
	}
	var saveResp struct {
		OK   bool        `json:"ok"`
		Item ReadingStub `json:"item"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saveResp); err != nil {
		t.Fatalf("decode POST: %v", err)
	}
	if saveResp.Item.Seq != 1 || saveResp.Item.Color != "#1c3a4e" {
		t.Fatalf("unexpected saved item: %+v", saveResp.Item)
	}
	if _, err := os.Stat(readingStubsPath(root)); err != nil {
		t.Fatalf("expected persisted file at %s: %v", readingStubsPath(root), err)
	}

	// 3. POST update preserves seq and omitted snapshot fields
	rec = doStubReq(t, h, http.MethodPost, "/api/reading-stubs", ReadingStub{
		BookID:       "b1",
		FinishedDate: "20261014",
		Rating:       4,
		Note:         "更新后的短评",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST update b1 failed: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saveResp); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if saveResp.Item.Seq != 1 || saveResp.Item.Name != "悉达多" || saveResp.Item.TotalSec != 14400 || saveResp.Item.Rating != 4 || saveResp.Item.FinishedDate != "20261014" {
		t.Fatalf("update did not preserve fields: %+v", saveResp.Item)
	}

	// 4. POST second book allocates seq 2
	rec = doStubReq(t, h, http.MethodPost, "/api/reading-stubs", ReadingStub{
		BookID: "b2",
		Name:   "百年孤独",
		Rating: 5,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST b2 failed: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saveResp); err != nil {
		t.Fatalf("decode b2: %v", err)
	}
	if saveResp.Item.Seq != 2 {
		t.Fatalf("expected seq 2, got %d", saveResp.Item.Seq)
	}

	// 5. Validation cases
	badPayloads := []ReadingStub{
		{BookID: "", Rating: 3},
		{BookID: "b3", FinishedDate: "20260230"},
		{BookID: "b3", FirstDate: "2026-01-01"},
		{BookID: "b3", Rating: 6},
		{BookID: "b3", Rating: -1},
		{BookID: "b3", Note: strings.Repeat("好", 121)},
		{BookID: "b3", Quote: strings.Repeat("字", 241)},
		{BookID: "b3", Color: "red"},
		{BookID: "b3", CoverFile: "../secret.jpg"},
	}
	for i, bp := range badPayloads {
		rec = doStubReq(t, h, http.MethodPost, "/api/reading-stubs", bp)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("badPayload[%d] expected 400, got %d: %s", i, rec.Code, rec.Body.String())
		}
	}

	// 6. DELETE removes b1 and succeeds while legado running
	rec = doStubReq(t, h, http.MethodDelete, "/api/reading-stubs?id=b1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE b1 failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doStubReq(t, h, http.MethodGet, "/api/reading-stubs", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode GET after delete: %v", err)
	}
	if len(listResp.Items) != 1 || listResp.Items[0].BookID != "b2" {
		t.Fatalf("unexpected items after delete: %+v", listResp.Items)
	}

	// 7. recordFinishedBookStubs records today for new book and preserves custom date for existing
	customDate := "20250501"
	if err := saveReadingStubStore(root, ReadingStubStore{
		Version: 1,
		NextSeq: 3,
		Items: map[string]ReadingStub{
			"b2": {BookID: "b2", Name: "百年孤独", FinishedDate: customDate, Rating: 5, Note: "保留", Seq: 2},
		},
	}); err != nil {
		t.Fatalf("seed store: %v", err)
	}
	shelf := []ShelfBook{
		{ID: "b2", Name: "百年孤独（修订）", Author: "马尔克斯", CoverFile: "c2.jpg"},
		{ID: "b3", Name: "三体", Author: "刘慈欣", CoverFile: "c3.jpg", AnnotationsCount: 12},
	}
	if err := recordFinishedBookStubs(root, []string{"b2", "b3"}, shelf); err != nil {
		t.Fatalf("recordFinishedBookStubs: %v", err)
	}
	st, err := readReadingStubStore(root)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	if st.Items["b2"].FinishedDate != customDate || st.Items["b2"].Note != "保留" || st.Items["b2"].Seq != 2 {
		t.Fatalf("existing b2 overwritten unexpectedly: %+v", st.Items["b2"])
	}
	today := time.Now().Format("20060102")
	if st.Items["b3"].FinishedDate != today || st.Items["b3"].Seq != 3 || st.Items["b3"].AnnotationsCount != 12 {
		t.Fatalf("new b3 unexpected: %+v", st.Items["b3"])
	}
}
