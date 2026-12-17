package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadingMedalAssets(t *testing.T) {
	app := NewApp(t.TempDir(), 9527, "manual", "Kindle", 0)
	handler := app.routes()
	for _, tc := range []struct{ path, mime string }{
		{"/assets/reading-medals.js", "application/javascript"},
		{"/assets/reading-medals.css", "text/css"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		tag := w.Header().Get("ETag")
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), tc.mime) || tag == "" || w.Body.Len() == 0 {
			t.Fatalf("%s: %d %v", tc.path, w.Code, w.Header())
		}
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("If-None-Match", tag)
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 304 || w.Body.Len() != 0 {
			t.Fatalf("revalidation of %s: %d", tc.path, w.Code)
		}
	}
}
