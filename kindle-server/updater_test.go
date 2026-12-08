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

func TestApplyLegadoUpdateUnknownTopDirSyncAndRollback(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "extensions", "kindle-legado"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "resources", "custom"), 0o755)

	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho 0.4.0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "documents", "开源阅读.sh"), []byte("doc-040"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "documents", "UserBook.epub"), []byte("my-book"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "extensions", "kindle-legado", "config.xml"), []byte("<ext-040/>"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "resources", "user-note.txt"), []byte("keep-user-note"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "resources", "shared.cfg"), []byte("old-cfg"), 0o644)

	zipPath := buildTestLegadoZip(t, "0.5.0", map[string][]byte{
		"CHANGELOG.md":                          []byte("# changelog"),
		"themes/dark.json":                      []byte(`{"theme":"dark"}`),
		"themes/.DS_Store":                      []byte("junk"),
		"resources/shared.cfg":                  []byte("new-cfg"),
		"resources/custom/icon.png":             []byte("png"),
		"documents/开源阅读.sh":                    []byte("doc-050"),
		"documents/开源阅读工具.sh":                  []byte("tool-050"),
		"extensions/kindle-legado/config.xml":   []byte("<ext-050/>"),
		"extensions/kindle-helper/menu.json":    []byte(`{"helper":true}`),
	}, false)

	res, err := ApplyLegadoUpdate(root, zipPath)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate 0.5.0 failed: %v", err)
	}
	if !res.OK || res.NewVersion != "0.5.0" {
		t.Fatalf("unexpected UpdateResult: %+v", res)
	}
	if strings.Join(res.NewTopDirs, ",") != "resources,themes" {
		t.Fatalf("expected NewTopDirs=[resources themes], got %v", res.NewTopDirs)
	}
	if !strings.Contains(res.Message, "resources、themes") {
		t.Fatalf("expected Message to list new dirs, got %q", res.Message)
	}
	if fileExists(filepath.Join(root, "CHANGELOG.md")) {
		t.Fatalf("expected root CHANGELOG.md not copied to Kindle root")
	}
	if fileExists(filepath.Join(root, "themes", ".DS_Store")) {
		t.Fatalf("expected .DS_Store skipped in themes/")
	}
	if b, err := os.ReadFile(filepath.Join(root, "themes", "dark.json")); err != nil || string(b) != `{"theme":"dark"}` {
		t.Fatalf("expected themes/dark.json synced, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "resources", "shared.cfg")); err != nil || string(b) != "new-cfg" {
		t.Fatalf("expected resources/shared.cfg updated, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "resources", "user-note.txt")); err != nil || string(b) != "keep-user-note" {
		t.Fatalf("expected non-destructive merge to preserve user-note.txt, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "documents", "开源阅读工具.sh")); err != nil || string(b) != "tool-050" {
		t.Fatalf("expected new documents script synced, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "extensions", "kindle-helper", "menu.json")); err != nil || string(b) != `{"helper":true}` {
		t.Fatalf("expected extra extension dir synced, got %q err=%v", string(b), err)
	}

	if _, err := RollbackLegado(root, res.BackupName); err != nil {
		t.Fatalf("RollbackLegado failed: %v", err)
	}
	if got := ReadLegadoVersion(root); got != "0.4.0" {
		t.Fatalf("expected VERSION restored to 0.4.0, got %q", got)
	}
	if fileExists(filepath.Join(root, "themes", "dark.json")) || dirExists(filepath.Join(root, "themes")) {
		t.Fatalf("expected added themes/ removed on rollback")
	}
	if fileExists(filepath.Join(root, "documents", "开源阅读工具.sh")) {
		t.Fatalf("expected added document script removed on rollback")
	}
	if dirExists(filepath.Join(root, "extensions", "kindle-helper")) {
		t.Fatalf("expected added extension dir removed on rollback")
	}
	if b, err := os.ReadFile(filepath.Join(root, "documents", "开源阅读.sh")); err != nil || string(b) != "doc-040" {
		t.Fatalf("expected documents/开源阅读.sh restored, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "documents", "UserBook.epub")); err != nil || string(b) != "my-book" {
		t.Fatalf("expected user book preserved on rollback, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "resources", "shared.cfg")); err != nil || string(b) != "old-cfg" {
		t.Fatalf("expected resources/shared.cfg restored, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "resources", "user-note.txt")); err != nil || string(b) != "keep-user-note" {
		t.Fatalf("expected user-note.txt preserved on rollback, got %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "extensions", "kindle-legado", "config.xml")); err != nil || string(b) != "<ext-040/>" {
		t.Fatalf("expected extensions/kindle-legado restored, got %q err=%v", string(b), err)
	}
}

func TestApplyLegadoUpdateBlockedTopDirRejected(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	for _, blockedEntry := range []string{
		"system/patch.bin",
		"legado-box/start.sh",
		"extensions/legado-box/menu.json",
	} {
		root := t.TempDir()
		_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
		_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644)
		_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("0.4.0"), 0o755)

		zipPath := buildTestLegadoZip(t, "0.5.0", map[string][]byte{
			blockedEntry: []byte("blocked"),
		}, false)
		if _, err := ApplyLegadoUpdate(root, zipPath); err == nil {
			t.Fatalf("expected blocked entry %s rejected", blockedEntry)
		}
		if got := ReadLegadoVersion(root); got != "0.4.0" {
			t.Fatalf("expected existing VERSION untouched for %s, got %q", blockedEntry, got)
		}
		if bks := ListBackups(root); len(bks) != 0 {
			t.Fatalf("expected no backup created when rejected (%s), got %v", blockedEntry, bks)
		}
	}
}

func TestVerifyInstalledPayloadDetectsMissingFile(t *testing.T) {
	root := t.TempDir()
	staging := t.TempDir()
	_ = os.MkdirAll(filepath.Join(staging, "kindle-legado"), 0o755)
	_ = os.MkdirAll(filepath.Join(staging, "themes"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(staging, "kindle-legado", "start.sh"), []byte("s"), 0o755)
	_ = os.WriteFile(filepath.Join(staging, "themes", "dark.json"), []byte("{}"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("s"), 0o755)

	synced := map[string]bool{"kindle-legado": true, "themes": true}
	err := verifyInstalledPayload(root, staging, nil, synced)
	if err == nil || !strings.Contains(err.Error(), "themes/dark.json") {
		t.Fatalf("expected missing themes/dark.json error, got %v", err)
	}
}

func TestApplyLegadoUpdatePreservesCustomDictionary(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := setupTestLegado040Root(t, "旧词\tbuiltin-v040\n")
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "data"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado", "inbox"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "start.sh"), []byte("#!/bin/sh\necho 0.4.0\n"), 0o755)

	customSrc := filepath.Join(t.TempDir(), "custom.tsv")
	if err := os.WriteFile(customSrc, []byte("词典\t我的自定义释义\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportDictionaryFromFile(root, customSrc, "custom.tsv", "汉语词典", "upload", "custom.tsv", "", "", "replace"); err != nil {
		t.Fatalf("ImportDictionaryFromFile: %v", err)
	}

	zipPath := buildTestLegadoZip(t, "0.4.1", map[string][]byte{
		"kindle-legado/assets/cedict.tsv": []byte("新词\tbuiltin-v041\n"),
	}, false)

	res, err := ApplyLegadoUpdate(root, zipPath)
	if err != nil {
		t.Fatalf("ApplyLegadoUpdate failed: %v", err)
	}
	activeBytes, err := os.ReadFile(activeDictPath(root))
	if err != nil || string(activeBytes) != "词典\t我的自定义释义\n" {
		t.Fatalf("expected custom cedict.tsv preserved after upgrade, got %q err=%v", string(activeBytes), err)
	}
	backupBytes, err := os.ReadFile(dictBuiltinBackupPath(root))
	if err != nil || string(backupBytes) != "新词\tbuiltin-v041\n" {
		t.Fatalf("expected builtin-backup.tsv updated from 0.4.1 package, got %q err=%v", string(backupBytes), err)
	}
	foundPreserved := false
	for _, p := range res.Preserved {
		if p == "assets/cedict.tsv" {
			foundPreserved = true
			break
		}
	}
	if !foundPreserved {
		t.Fatalf("expected assets/cedict.tsv in Preserved, got %v", res.Preserved)
	}
}
