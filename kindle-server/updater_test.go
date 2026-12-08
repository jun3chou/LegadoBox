package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestLegadoZip(t *testing.T, version string, extraEntries map[string][]byte, corruptManifest bool) string {
	t.Helper()
	startBytes := []byte("#!/bin/sh\necho " + version + "\n")
	verBytes := []byte(version + "\n")
	sumStart := sha256.Sum256(startBytes)
	sumVer := sha256.Sum256(verBytes)
	verHash := hex.EncodeToString(sumVer[:])
	if corruptManifest {
		verHash = strings.Repeat("0", 64)
	}
	manifestJSON, err := json.Marshal(map[string]any{
		"files": map[string]any{
			"kindle-legado/start.sh": map[string]any{
				"bytes":  len(startBytes),
				"mode":   "0755",
				"sha256": hex.EncodeToString(sumStart[:]),
			},
			"kindle-legado/VERSION": map[string]any{
				"bytes":  len(verBytes),
				"mode":   "0644",
				"sha256": verHash,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	entries := map[string][]byte{
		"kindle-legado/start.sh": startBytes,
		"kindle-legado/VERSION":  verBytes,
		"MANIFEST.json":          manifestJSON,
	}
	for k, v := range extraEntries {
		entries[k] = v
	}

	zipBytes := makeInMemoryZip(t, entries)
	zipPath := filepath.Join(t.TempDir(), "kindle-legado-"+version+".zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func TestApplyLegadoUpdateLightweightBackupAndRollback(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "books", "b1"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox", "books"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "extensions", "kindle-legado"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)

	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.3.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho 0.3.0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "books", "b1", "book.epub"), []byte("epub-payload"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json"), []byte(`[{"name":"src1"}]`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "extensions", "kindle-legado", "config.xml"), []byte("<ext-030/>"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "documents", "开源阅读.sh"), []byte("doc-030"), 0o755)

	zipPath := buildTestLegadoZip(t, "0.4.0", map[string][]byte{
		"kindle-legado/inbox/":              nil,
		"kindle-legado/data/template.txt":   []byte("default-template"),
		"extensions/kindle-legado/config.xml": []byte("<ext-040/>"),
		"documents/开源阅读.sh":                  []byte("doc-040"),
	}, false)

	res, err := ApplyLegadoUpdate(root, zipPath)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate failed: %v", err)
	}
	if !res.OK || res.OldVersion != "0.3.0" || res.NewVersion != "0.4.0" || res.BackupName == "" {
		t.Fatalf("unexpected UpdateResult: %+v", res)
	}
	if got := ReadLegadoVersion(root); got != "0.4.0" {
		t.Fatalf("expected VERSION 0.4.0, got %q", got)
	}

	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "books", "b1", "book.epub")); err != nil || string(b) != "epub-payload" {
		t.Fatalf("expected user epub preserved, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json")); err != nil || string(b) != `[{"name":"src1"}]` {
		t.Fatalf("expected sources.json preserved, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "template.txt")); err != nil || string(b) != "default-template" {
		t.Fatalf("expected new data/template.txt merged, got %q err=%v", string(b), err)
	}
	if !dirExists(filepath.Join(root, "kindle-legado", "inbox", "books")) || !dirExists(filepath.Join(root, "kindle-legado", "inbox", "covers")) {
		t.Fatalf("expected inbox/books and inbox/covers to exist")
	}

	bakKL := filepath.Join(root, "kindle-legado-backup", res.BackupName, "kindle-legado")
	if b, err := os.ReadFile(filepath.Join(bakKL, "VERSION")); err != nil || strings.TrimSpace(string(b)) != "0.3.0" {
		t.Fatalf("expected backup VERSION 0.3.0, got %q err=%v", string(b), err)
	}
	if !fileExists(filepath.Join(bakKL, "start.sh")) {
		t.Fatalf("expected backup start.sh to exist")
	}
	if dirExists(filepath.Join(bakKL, "data")) || fileExists(filepath.Join(bakKL, "data")) {
		t.Fatalf("expected lightweight backup to exclude data/")
	}
	if dirExists(filepath.Join(bakKL, "inbox")) || fileExists(filepath.Join(bakKL, "inbox")) {
		t.Fatalf("expected lightweight backup to exclude inbox/")
	}

	// Simulate post-upgrade user data created under 0.4.0, then roll back.
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "data", "after-upgrade.txt"), []byte("post-upgrade"), 0o644); err != nil {
		t.Fatal(err)
	}
	rbRes, err := RollbackLegado(root, res.BackupName)
	if err != nil {
		t.Fatalf("RollbackLegado failed: %v", err)
	}
	if !rbRes.OK || rbRes.RestoredVersion != "0.3.0" {
		t.Fatalf("unexpected RollbackResult: %+v", rbRes)
	}
	if got := ReadLegadoVersion(root); got != "0.3.0" {
		t.Fatalf("expected VERSION 0.3.0 after rollback, got %q", got)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "books", "b1", "book.epub")); err != nil || string(b) != "epub-payload" {
		t.Fatalf("expected book.epub preserved after rollback, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "after-upgrade.txt")); err != nil || string(b) != "post-upgrade" {
		t.Fatalf("expected after-upgrade.txt preserved after rollback, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json")); err != nil || string(b) != `[{"name":"src1"}]` {
		t.Fatalf("expected sources.json preserved after rollback, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "extensions", "kindle-legado", "config.xml")); err != nil || string(b) != "<ext-030/>" {
		t.Fatalf("expected extension launcher restored, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "documents", "开源阅读.sh")); err != nil || string(b) != "doc-030" {
		t.Fatalf("expected document launcher restored, got %q err=%v", string(b), err)
	}
	if !fileExists(filepath.Join(bakKL, "VERSION")) || !fileExists(filepath.Join(bakKL, "start.sh")) {
		t.Fatalf("expected backup directory to remain reusable after rollback")
	}
}

func TestApplyLegadoUpdateBadZipPreservesExisting(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "books", "b1"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.3.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho 0.3.0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "books", "b1", "book.epub"), []byte("keep-epub"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json"), []byte("keep-sources"), 0o644)

	badZip := buildTestLegadoZip(t, "0.4.0", nil, true)
	if _, err := ApplyLegadoUpdate(root, badZip); err == nil {
		t.Fatalf("expected error on bad SHA-256 zip")
	}
	if got := ReadLegadoVersion(root); got != "0.3.0" {
		t.Fatalf("expected VERSION untouched at 0.3.0, got %q", got)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "books", "b1", "book.epub")); err != nil || string(b) != "keep-epub" {
		t.Fatalf("expected data untouched, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "inbox", "sources.json")); err != nil || string(b) != "keep-sources" {
		t.Fatalf("expected inbox untouched, got %q err=%v", string(b), err)
	}
	if bks := ListBackups(root); len(bks) != 0 {
		t.Fatalf("expected no backup created on failed zip, got %v", bks)
	}
}

func TestApplyLegadoUpdateRapidSuccessiveUniqueBackups(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.3.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho 0.3.0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "data", "shelf.db"), []byte("shelf"), 0o644)

	z040 := buildTestLegadoZip(t, "0.4.0", nil, false)
	z041 := buildTestLegadoZip(t, "0.4.1", nil, false)
	z042 := buildTestLegadoZip(t, "0.4.2", nil, false)

	if _, err := ApplyLegadoUpdate(root, z040); err != nil {
		t.Fatalf("update 0.3.0 -> 0.4.0 failed: %v", err)
	}
	if _, err := ApplyLegadoUpdate(root, z041); err != nil {
		t.Fatalf("update 0.4.0 -> 0.4.1 failed: %v", err)
	}
	if _, err := ApplyLegadoUpdate(root, z042); err != nil {
		t.Fatalf("update 0.4.1 -> 0.4.2 failed: %v", err)
	}

	if got := ReadLegadoVersion(root); got != "0.4.2" {
		t.Fatalf("expected VERSION 0.4.2, got %q", got)
	}
	bks := ListBackups(root)
	if len(bks) != 2 {
		t.Fatalf("expected pruneOldBackups to keep 2 backups, got %v", bks)
	}
	if b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "data", "shelf.db")); err != nil || string(b) != "shelf" {
		t.Fatalf("expected data/shelf.db preserved across rapid updates, got %q err=%v", string(b), err)
	}

	// Verify uniqueBackupDir appends a disambiguating suffix on same-second collisions.
	nameA, dirA, err := uniqueBackupDir(root, "0.4.2")
	if err != nil {
		t.Fatalf("uniqueBackupDir first call failed: %v", err)
	}
	nameB, dirB, err := uniqueBackupDir(root, "0.4.2")
	if err != nil {
		t.Fatalf("uniqueBackupDir second call failed: %v", err)
	}
	if nameA == nameB || dirA == dirB {
		t.Fatalf("expected unique backup names on collision, got %q and %q", nameA, nameB)
	}
}
