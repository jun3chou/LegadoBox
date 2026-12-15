package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestZLibCommentsRoute(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.Path != "/papi/comments/book/101/7" || r.URL.Query().Get("limit") != "50" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		for _, header := range []string{"Cookie", "Authorization", "remix-userid", "remix-userkey"} {
			if r.Header.Get(header) != "" {
				t.Errorf("unexpected %s", header)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":1,"currentUser":{"name":"private"},"comments":[
			{"id":801,"object":"book","object_id":101,"parent_id":null,"user_id":1,"text":"目录&amp;插图<br/>齐全","date":"2026-12-12 12:45:58","user":{"name":"春山","avatar":"private","hash":"private"}},
			{"id":"802","object":"book","object_id":"101","parent_id":801,"text":"同意","date":"2026-12-13","user":null}
		],"reactionsUsers":{"userProfile":"private"}}`)
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)
	root := t.TempDir()
	a := newTestAppNoPin(root, 0, "manual", "KT6", time.Hour)
	defer a.cleanupAuthFiles()
	router := a.routes()
	request := func(method, body string, expected int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/api/zlib/comments", strings.NewReader(body)))
		if rec.Code != expected {
			t.Fatalf("got %d, want %d: %s", rec.Code, expected, rec.Body)
		}
		return rec.Body.String()
	}
	const valid = `{"id":"101","offset":7}`
	request("GET", "", 405)
	request("POST", valid, 400)
	if err := saveZLibConfig(root, ZLibConfig{Domains: []string{srv.URL}, RemixUserID: "10", RemixUserKey: "test", LastQuota: &ZLibQuota{Remaining: 0, Known: true}}); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"id":"1/../2"}`, `{"id":"0"}`, `{"id":"101","offset":-1}`, `{}`, strings.Repeat(" ", 1025) + valid} {
		request("POST", body, 400)
	}
	raw := request("POST", valid, 200)
	var got zlibCommentPage
	if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got.Comments) != 2 || got.NextOffset != 0 || strings.Contains(raw, "private") || strings.Contains(raw, "user_id") {
		t.Fatalf("unexpected page: %s", raw)
	}
	if got.Comments[0] != (zlibComment{ID: "801", Name: "春山", Date: "2026-12-12", Text: "目录&插图\n齐全"}) || got.Comments[1].ParentID != "801" || got.Comments[1].Name != "" {
		t.Fatalf("wrong fields: %#v", got)
	}
	_, _ = a.setRequirePin(true, false)
	request("POST", valid, 401)
	if calls.Load() != 1 || a.snapshotZLibTask() != nil {
		t.Fatalf("unexpected calls/tasks: %d", calls.Load())
	}
}

func TestZLibCommentsPaginationAndEmpty(t *testing.T) {
	got, err := parseZLibComments([]byte(`{"success":1,"comments":[]}`), "42", 0)
	if err != nil || got.Comments == nil || len(got.Comments) != 0 || got.NextOffset != 0 {
		t.Fatal(got, err)
	}
	for _, s := range []string{`{"success":0,"comments":[]}`, `{"success":1}`, `{"success":1,"commentsDisabled":true,"comments":[]}`,
		`{"success":1,"comments":[{"object":"book","object_id":99,"id":1}]}`, `<html>Login</html>`} {
		if _, err := parseZLibComments([]byte(s), "42", 0); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
	var rows []string
	for i := 1; i <= zlibCommentLimit+3; i++ {
		rows = append(rows, fmt.Sprintf(`{"object":"book","object_id":42,"id":%d,"text":"正文"}`, i))
	}
	rows[0] = `{"object":"book","object_id":42,"id":1,"text":" "}`
	got, err = parseZLibComments([]byte(`{"success":1,"comments":[`+strings.Join(rows, ",")+`]}`), "42", 8)
	if err != nil || got.NextOffset != 8+len(rows) || len(got.Comments) != len(rows)-1 {
		t.Fatalf("offset=%d items=%d error=%v", got.NextOffset, len(got.Comments), err)
	}
}

func TestZLibCommentsSizeAndCancellation(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"success":1,"comments":[],"ignored":"`+strings.Repeat("x", zlibMaxCommentBytes)+`"}`)
	}))
	defer srv.Close()
	withMockZLibTransport(t, srv.Client().Transport)
	cfg := ZLibConfig{Domains: []string{srv.URL}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := fetchZLibComments(ctx, cfg, "1", 0); err == nil {
		t.Fatal("oversized response accepted")
	}
	cancel()
	if _, err := fetchZLibComments(ctx, cfg, "1", 0); err != context.Canceled || calls.Load() != 1 {
		t.Fatalf("canceled request: %v / %d", err, calls.Load())
	}
}
