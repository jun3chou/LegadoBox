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

// Run with go test -tags=webtest -run '^TestBookcaseWeb$' after installing
// Playwright and Chromium in tests/web (or set NODE_PATH to node_modules).
func TestBookcaseWeb(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "kindle-legado"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.6.1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	app := newTestAppNoPin(root, 0, "manual", "TestKindle", time.Hour)
	defer app.triggerShutdown()
	server := httptest.NewServer(app.routes())
	defer server.Close()

	cmd := exec.Command("node", "--test", "testdata/bookcase.test.cjs")
	deps, err := filepath.Abs("../tests/web/node_modules")
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "BOX_TEST_URL="+server.URL,
		"NODE_PATH="+deps+string(os.PathListSeparator)+os.Getenv("NODE_PATH"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
