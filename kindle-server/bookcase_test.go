package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBookcaseStorage(t *testing.T) {
	root := t.TempDir()
	app := newTestAppNoPin(root, 0, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()
	routes := app.routes()
	request := func(method, data string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/shelf/bookcase", strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("status %d want %d: %s", w.Code, want, w.Body.String())
		}
		if want != 200 {
			return ""
		}
		var res struct {
			Order json.RawMessage `json:"order"`
			OK    bool            `json:"ok"`
		}
		if json.Unmarshal(w.Body.Bytes(), &res) != nil || !res.OK || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Body.String())
		}
		return string(res.Order)
	}
	check := func(want string) {
		t.Helper()
		if got := request("GET", "", 200); got != want {
			t.Fatalf("read back %s want %s", got, want)
		}
	}
	check("null")
	payload := func(order string) string { return `{"deviceId":"` + app.getDeviceID() + `","order":` + order + `}` }
	layout := `{"width":350,"rows":[["b"],[],[["a","c"]],["d"],[],[]],"sides":[1,0,0,-1,0,0]}`
	request("POST", payload(layout), 200)
	check(layout)
	for _, bad := range []string{`{}`, `{"width":300,"rows":[["x",["y","x"]]]}`, `{"width":300,"rows":[[[]]]}`, `{"width":300,"rows":[["x"]],"sides":[2]}`, `{"width":300,"rows":[[["x",4]]]}`} {
		request("POST", payload(bad), 400)
	}
	request("POST", `{"deviceId":"other","order":null}`, 409)
	request("POST", strings.Repeat(" ", maxBookcaseBytes+1), 413)
	request("DELETE", "", 405)
	check(layout)
	request("POST", payload("null"), 200)
	check("null")
	if _, err := app.setRequirePin(true, false); err != nil {
		t.Fatal(err)
	}
	request("GET", "", 401)
	request("POST", payload(layout), 401)
}
