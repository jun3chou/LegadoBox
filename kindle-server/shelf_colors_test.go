package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShelfColors(t *testing.T) {
	root := t.TempDir()
	groups := shelfGroupsPath(root)
	original := `{"groups":[{"id":"g","name":"读完"},{"id":"b","name":"待看"}]}`
	write := func(name, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(groups, original)
	write(filepath.Join(filepath.Dir(groups), "kindle-shelf.json"), "[]")
	a := newTestAppNoPin(root, 9527, "manual", "test", time.Hour)
	defer a.triggerShutdown()
	routes := a.routes()
	request := func(path, body string, want int) map[string]string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s got %d want %d: %s", path, rec.Code, want, rec.Body.String())
		}
		var result struct {
			Colors map[string]string `json:"bagColors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Colors
	}
	if c := request("/api/shelf", "", 200); c == nil || len(c) != 0 {
		t.Fatal(c)
	}
	const url = "/api/shelf/colors"
	prefix := `{"device":"` + a.getDeviceID() + `",`
	request(url, `{"device":"wrong","colors":{"g":"rose"}}`, 409)
	request(url, prefix+`"colors":{"g":"red","b":"blue"}}`, 400)
	request(url, prefix+`"colors":{"missing":"iris"}}`, 409)
	request(url, prefix+`"legacy":{"g":"mint","b":"rose"}}`, 200)
	if c := request(url, prefix+`"legacy":{"g":"slate"},"colors":{"b":"blue"}}`, 200); c["g"] != "mint" || c["b"] != "blue" {
		t.Fatal(c)
	}
	if c := request("/api/shelf?reader=1", "", 200); c["g"] != "mint" || c["b"] != "blue" {
		t.Fatal(c)
	}
	if data, err := os.ReadFile(groups); err != nil || string(data) != original {
		t.Fatal("reader group data changed")
	}
	write(groups, `{"groups":[{"id":"b","name":"待看"},{"id":"g","name":"改名"}]}`)
	if c := request("/api/shelf", "", 200); c["g"] != "mint" {
		t.Fatal(c)
	}
	if err := forgetShelfColor(root, "g"); err != nil {
		t.Fatal(err)
	}
	if c := request("/api/shelf", "", 200); len(c) != 1 || c["b"] != "blue" {
		t.Fatal(c)
	}
	write(shelfColorPath(root), "{")
	request(url, prefix+`"colors":{"b":"mint"}}`, 500)
	if data, _ := os.ReadFile(shelfColorPath(root)); string(data) != "{" {
		t.Fatal("overwrote an unreadable file")
	}
}
