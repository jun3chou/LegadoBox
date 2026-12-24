//go:build darwin && boxsim

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Use a virtual LAN address. Tests do not need a Wi-Fi adapter or open a port.
func TestMacSimHTTP(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := newMacSim(t, 9527, cancel)
	const local = "localhost:9527"
	const remote = "192.168.0.42:9527"
	cookies := map[string][]*http.Cookie{}
	call := func(host, method, path string, body any, code int) map[string]any {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(string(data)))
		r.Header.Set("X-Box-Simulator", "1")
		r.Header.Set("Content-Type", "application/json")
		for _, cookie := range cookies[host] {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.handler(host, host == local).ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s got %d, want %d: %s", method, path, w.Code, code, w.Body.String())
		}
		if cs := w.Result().Cookies(); len(cs) > 0 {
			cookies[host] = cs
		}
		if path == "/" {
			if !strings.Contains(w.Body.String(), "simOpen") || strings.Contains(w.Body.String(), "__UI_HASH__") {
				t.Fatal("missing live page")
			}
			return nil
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(path, err)
		}
		return out
	}
	call(local, "GET", "/", nil, 200)
	session := cookies[local][0]
	if session.Name != "boxsim_9527_"+sessionCookieName || !session.HttpOnly {
		t.Fatal("unscoped preview session")
	}
	other := *session
	other.Name = "boxsim_9535_" + sessionCookieName
	cookies[local] = []*http.Cookie{&other}
	call(local, "GET", "/api/shelf", nil, 401)
	cookies[local] = append(cookies[local], session)
	st := call(local, "GET", "/api/status", nil, 200)
	if st["shelfCount"] != float64(24) || st["modelCode"] != "KT6" || st["recentBook"] == nil {
		t.Fatal("default shelf")
	}
	if got := call(local, "GET", "/api/release-notes?app=box", nil, 200)["items"].([]any); len(got) < 2 || len(got[0].(map[string]any)["body"].(string)) < 1000 {
		t.Fatal("missing history")
	}
	get := func(path string) map[string]any { t.Helper(); return call(local, "GET", "/api/"+path, nil, 200) }
	post := func(path string, body any) map[string]any {
		t.Helper()
		return call(local, "POST", "/api/"+path, body, 200)
	}
	if st["legadoVersion"] != "0.7.1" || len(get("shelf")["groups"].([]any)) != 4 || get("reading-stats")["activeDays"].(float64) < 365 {
		t.Fatal("default preview must include recent reader features, folders and history")
	}
	for path, want := range map[string]int{"annotations": 32, "dictionary/native?refresh=1": 3, "vocabulary": 16, "wallpapers": 6, "fonts": 2, "sources": 6} {
		if got := len(get(path)["items"].([]any)); got != want {
			t.Fatalf("%s items: %d, want %d", path, got, want)
		}
	}
	if len(get("battery/history?range=7d")["samples"].([]any)) != 169 {
		t.Fatal("battery history")
	}
	post("device/light", map[string]int{"frontlight": 17})
	if get("device/light")["light"].(map[string]any)["frontlight"] != float64(17) {
		t.Fatal("device light")
	}
	word := get("vocabulary")["items"].([]any)[0].(map[string]any)
	post("vocabulary", map[string]any{"action": "master", "term": word["term"], "revision": word["revision"]})
	search := post("search", map[string]string{"key": "山海"})["books"].([]any)
	if len(search) != 2 {
		t.Fatal("sample search should show both shelf and new books")
	}
	book := search[1].(map[string]any)
	if book["onShelf"] == true || post("search/toc", book)["total"] != float64(16) || post("search/detail", book)["book"] == nil {
		t.Fatal("search detail")
	}
	post("search/add", book)
	post("search/add", book)
	if len(get("shelf")["items"].([]any)) != 25 {
		t.Fatal("idempotent add")
	}
	if len(post("zlib/search", map[string]string{"query": "山海"})["books"].([]any)) != 2 || len(get("kmoe/comic?key=demo-001")["comic"].(map[string]any)["volumes"].([]any)) != 8 {
		t.Fatal("offline channels")
	}
	if len(get("webdav-books/list?id=books&path=/")["items"].([]any)) < 10 {
		t.Fatal("sample WebDAV")
	}
	cloud := func() map[string]any { return get("sync/cloud-library")["library"].(map[string]any) }
	if cloud()["mode"] != "dav" {
		t.Fatal("cloud mode")
	}
	post("sync/apply-legado-webdav", map[string]bool{"enabled": true})
	if cloud()["mode"] != "lan" {
		t.Fatal("LAN mode")
	}
	call(local, "POST", "/api/sync/cloud-library", map[string]any{"ids": []string{"demo-001", "demo-032"}}, 400)
	post("sync/cloud-library", map[string]any{"ids": []string{"demo-001"}})
	if len(cloud()["books"].([]any)) != 31 || len(get("shelf")["items"].([]any)) != 25 {
		t.Fatal("cloud deletion must preserve local copies")
	}
	post("kmoe/download", map[string]any{"items": []map[string]string{{"bookId": "demo-002", "volId": "1", "format": "epub"}}})
	if get("kmoe/download/status")["task"].(map[string]any)["state"] != "done" || len(get("shelf")["items"].([]any)) != 26 {
		t.Fatal("volume import")
	}
	post("books/import", nil)
	if len(get("shelf")["items"].([]any)) != 28 {
		t.Fatal("inbox import")
	}
	call(local, "POST", "/__sim/reset", map[string]any{}, 200)
	if len(cloud()["books"].([]any)) != 32 || cloud()["mode"] != "dav" || len(get("shelf")["items"].([]any)) != 24 || get("device/light")["light"].(map[string]any)["frontlight"] != float64(12) {
		t.Fatal("incomplete reset")
	}
	small := simDefault()
	small.Books = 8
	call(local, "POST", "/__sim/config", small, 200)
	// Exercise the same route as the page, including a fresh GET after edits.
	edit := func(body map[string]any, status int) map[string]any {
		t.Helper()
		return call(local, "POST", "/api/shelf/edit", body, status)
	}
	shelf := func() map[string]any { return call(local, "GET", "/api/shelf", nil, 200) }
	firstGroup := func(resp map[string]any) map[string]any {
		t.Helper()
		groups := resp["groups"].([]any)
		if len(groups) == 0 {
			t.Fatal("missing shelf group")
		}
		return groups[0].(map[string]any)
	}
	create := map[string]any{"action": "create", "name": "  旅行  "}
	group := firstGroup(edit(create, 200))
	id := group["id"].(string)
	if id == "" || group["name"] != "旅行" || group["count"] != float64(0) {
		t.Fatal("bad initial group", group)
	}
	edit(create, 400)
	edit(map[string]any{"action": "create", "name": "随笔"}, 200)
	edit(map[string]any{"action": "rename", "group": id, "name": "游记"}, 200)
	edit(map[string]any{"action": "set_group_pinned", "group": id, "pinned": true}, 200)
	membership := map[string]any{"action": "set_membership", "group": id, "present": true, "ids": []string{"demo-001", "demo-002", "demo-001"}}
	edit(membership, 200)
	group = firstGroup(shelf())
	if group["count"] != float64(2) || group["name"] != "游记" || group["pinned"] != true {
		t.Fatal("group did not survive refresh", group)
	}
	membership["ids"] = []string{"demo-001", "bad-id"}
	membership["present"] = false
	edit(membership, 400)
	if firstGroup(shelf())["count"] != float64(2) {
		t.Fatal("partial write on invalid batch")
	}
	membership["ids"] = []string{"demo-001"}
	if firstGroup(edit(membership, 200))["count"] != float64(1) {
		t.Fatal("remove from group")
	}
	edit(map[string]any{"action": "delete", "group": id, "expectedName": "游记", "expectedMembers": []string{"demo-002"}}, 200)
	updated := shelf()
	if firstGroup(updated)["name"] != "随笔" || len(updated["items"].([]any)) != 8 {
		t.Fatal("deleting a group must preserve the books and other groups")
	}
	for _, item := range updated["items"].([]any) {
		if item.(map[string]any)["groupIds"] != nil {
			t.Fatal("orphan membership")
		}
	}
	edit(membership, 404)
	edit(map[string]any{"action": "unsupported"}, 501)
	call(local, "POST", "/api/self-update", nil, 501)
	call(local, "POST", "/api/sync/run", nil, 501)
	call(local, "POST", "/api/self-update/remote", nil, 200)
	if call(local, "GET", "/api/health", nil, 200)["bootId"] == st["bootId"] {
		t.Fatal("simulated restart")
	}
	c := simDefault()
	c.Books = 0
	c.Reader = "missing"
	c.Network = "fail"
	call(local, "POST", "/__sim/config", c, 200)
	call(local, "POST", "/api/legado/remote-update", nil, 502)
	edit(create, 409)
	st = call(local, "GET", "/api/status", nil, 200)
	if st["legadoVersion"] != "" || st["shelfCount"] != float64(0) {
		t.Fatal("failed update mutated state")
	}
	c.Network = "online"
	c.Model = "PW6"
	c.Books = 60
	call(local, "POST", "/__sim/config", c, 200)
	call(local, "POST", "/api/legado/remote-update", nil, 200)
	call(local, "POST", "/api/legado/start", nil, 200)
	liveGroup := firstGroup(edit(create, 200))["id"].(string)
	edit(map[string]any{"action": "rename", "group": liveGroup, "expectedName": "旧名", "name": "新版"}, 409)
	edit(map[string]any{"action": "rename", "group": liveGroup, "expectedName": "旅行", "name": "游记"}, 200)
	edit(map[string]any{"action": "set_membership", "group": liveGroup, "present": true, "ids": []string{"demo-001"}}, 200)
	edit(map[string]any{"action": "set_group_pinned", "group": liveGroup, "pinned": true}, 200)
	edit(map[string]any{"action": "set_pinned", "ids": []string{"demo-001"}, "pinned": true}, 200)
	edit(map[string]any{"action": "delete", "group": liveGroup}, 409)
	if g := firstGroup(shelf()); g["name"] != "游记" || g["count"] != float64(1) || g["pinned"] != true {
		t.Fatal("live group", g)
	}
	remove := map[string]any{"action": "delete", "group": liveGroup, "expectedName": "游记", "expectedMembers": []string{"demo-002"}}
	edit(remove, 409)
	remove["expectedMembers"] = []string{"demo-001"}
	if result := edit(remove, 200); len(result["groups"].([]any)) != 0 || len(result["items"].([]any)) != 60 {
		t.Fatal("live delete did not preserve all books")
	}
	st = call(local, "GET", "/api/status", nil, 200)
	if st["legadoRunning"] != true || st["shelfCount"] != float64(60) || st["modelCode"] != "PW6" {
		t.Fatal("reader or large shelf")
	}
	c.Reader = "running"
	c.ReaderUpdate = "update"
	call(local, "POST", "/__sim/config", c, 200)
	if edit(create, 409)["code"] != "legado_running" {
		t.Fatal("old reader must stay locked")
	}
	c.Network = "offline"
	call(local, "POST", "/__sim/config", c, 200)
	call(local, "GET", "/api/status", nil, 503)
	call(local, "POST", "/__sim/reset", nil, 200)
	call(local, "GET", "/api/status", nil, 200)
	if s.phone != nil {
		t.Fatal("unexpected LAN listener")
	}
	s.phone = &http.Server{Addr: remote}
	call(remote, "GET", "/", nil, 200)
	call(remote, "GET", "/api/status", nil, 401)
	call(remote, "GET", "/api/sync/info", nil, 200)
	qr := call(local, "POST", "/__sim/phone", nil, 200)
	if !strings.HasPrefix(qr["qr"].(string), "iVBOR") || len(qr["pin"].(string)) != 4 {
		t.Fatal("QR or PIN")
	}
	pair, _ := readActivePairFile(activePairFilePath(s.auth.root))
	call(remote, "POST", "/api/auth/pair", map[string]string{"code": pair}, 200)
	call(remote, "GET", "/api/status", nil, 200)
	call(remote, "POST", "/api/auth/pair", map[string]string{"code": pair}, 401)
	call(remote, "POST", "/__sim/stop", nil, 403)
	call(remote, "POST", "/__sim/phone", nil, 403)
	call(local, "POST", "/__sim/disconnect", nil, 200)
	call(remote, "GET", "/api/status", nil, 403)
	for _, origin := range []string{"", "http://example.org"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+local+"/__sim/phone", nil)
		r.Header.Set("Origin", origin)
		if origin != "" {
			r.Header.Set("X-Box-Simulator", "1")
		}
		for _, cookie := range cookies[local] {
			r.AddCookie(cookie)
		}
		s.handler(local, true).ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("unexpected access to phone control")
		}
	}
}
