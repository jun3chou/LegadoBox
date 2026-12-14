//go:build webtest

package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Run via npm --prefix tests/web test. Use the embedded page and API on loopback,
// without starting device discovery, background jobs or the update checker.
func TestWebInteractions(t *testing.T) {
	root := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("kindle-legado/VERSION", "0.6.1\n")
	write("kindle-legado/data/source-state/kindle-shelf.json", `[
		{"id":"b1","name":"江南游记","author":"林青","source":"local-book","bookUrl":"local://one","lastOpened":200},
		{"id":"b2","name":"山海笔记","author":"顾明","source":"local-book","bookUrl":"local://two","lastOpened":100}
	]`)
	write("documents/example.txt", "sample")
	app := newTestAppNoPin(root, 9527, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()
	server := httptest.NewServer(app.routes())
	defer server.Close()

	cmd := exec.Command("node", "--test", "interactions.test.mjs")
	cmd.Dir = filepath.Join("..", "tests", "web")
	cmd.Env = append(os.Environ(), "BOX_TEST_URL="+server.URL)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
