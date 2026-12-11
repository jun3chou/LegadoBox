package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServeDiscoveryListenerAndPortExclusivity(t *testing.T) {
	root := t.TempDir()

	// Occupy a TCP port first to simulate an already-running LegadoBox instance.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp4: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Pre-create an active pin & pair file as if owned by the running instance.
	pinPath := activePinFilePath(root)
	pairPath := activePairFilePath(root)
	if err := writeActivePinFile(pinPath, "2468"); err != nil {
		t.Fatalf("writeActivePinFile: %v", err)
	}
	exp := time.Now().Add(10 * time.Minute).Unix()
	if err := writeActivePairFile(pairPath, "aabbccddeeff", exp); err != nil {
		t.Fatalf("writeActivePairFile: %v", err)
	}

	// Binding the same port must fail before NewApp/initAuth is ever called.
	if secondLn, lerr := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port)); lerr == nil {
		_ = secondLn.Close()
		t.Fatalf("expected second bind on port %d to fail", port)
	}

	// Verify existing pin & pair files remain untouched.
	gotPin, err := os.ReadFile(pinPath)
	if err != nil || strings.TrimSpace(string(gotPin)) != "2468" {
		t.Fatalf("expected pin 2468 preserved, got %q (err=%v)", string(gotPin), err)
	}
	gotPair, _ := readActivePairFile(pairPath)
	if gotPair != "aabbccddeeff" {
		t.Fatalf("expected pair code preserved, got %q", gotPair)
	}

	// Verify serveDiscoveryListener binds and cleans up cleanly.
	udpPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp4: %v", err)
	}
	app := newTestAppNoPin(root, port, "manual", "KT6", time.Hour)
	defer app.triggerShutdown()
	served := serveDiscoveryListener(udpPC, app)
	if served != udpPC {
		t.Fatalf("expected serveDiscoveryListener to return same PacketConn")
	}
	_ = served.Close()
}

func TestWriteActiveAuthFilesAtomic(t *testing.T) {
	dir := t.TempDir()
	pinPath := filepath.Join(dir, "legado-box", ".active-pin")
	pairPath := filepath.Join(dir, "legado-box", ".active-pair")

	if err := writeActivePinFile(pinPath, "1357"); err != nil {
		t.Fatalf("writeActivePinFile: %v", err)
	}
	b, err := os.ReadFile(pinPath)
	if err != nil || strings.TrimSpace(string(b)) != "1357" {
		t.Fatalf("unexpected pin file content: %q err=%v", string(b), err)
	}

	exp := time.Now().Add(5 * time.Minute).Unix()
	if err := writeActivePairFile(pairPath, "0123456789ab", exp); err != nil {
		t.Fatalf("writeActivePairFile: %v", err)
	}
	gotCode, gotExp := readActivePairFile(pairPath)
	if gotCode != "0123456789ab" || gotExp != exp {
		t.Fatalf("unexpected pair file: code=%q exp=%d (want %d)", gotCode, gotExp, exp)
	}

	entries, err := os.ReadDir(filepath.Dir(pinPath))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, ent := range entries {
		if strings.Contains(ent.Name(), ".tmp.") {
			t.Fatalf("unexpected leftover temp file: %s", ent.Name())
		}
	}
}
