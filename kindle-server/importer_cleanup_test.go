package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupInboxCleanupFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dirs := []string{
		filepath.Join(root, "kindle-legado", "inbox", "books"),
		filepath.Join(root, "kindle-legado", "data", "source-state"),
		filepath.Join(root, "kindle-legado", "data", "books"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	return root
}

func writeInboxBookFixture(t *testing.T, root, name, content string) string {
	t.Helper()
	p := filepath.Join(root, "kindle-legado", "inbox", "books", name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func writeShelfAndDataFixture(t *testing.T, root string, shelfHashes []string, dataHashes []string) {
	t.Helper()
	var raw []map[string]any
	for i, h := range shelfHashes {
		raw = append(raw, map[string]any{
			"id":      "book-" + h[:8],
			"name":    "Book",
			"source":  "local-book",
			"bookUrl": "local://" + h,
			"index":   i,
		})
	}
	if raw == nil {
		raw = []map[string]any{}
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal shelf: %v", err)
	}
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	if err := os.WriteFile(shelfPath, b, 0o644); err != nil {
		t.Fatalf("write shelf: %v", err)
	}
	for _, h := range dataHashes {
		dir := filepath.Join(root, "kindle-legado", "data", "books", h)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir data dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "0001.txt"), []byte("chapter"), 0o644); err != nil {
			t.Fatalf("write data file: %v", err)
		}
	}
}

func TestInboxPartialBatchFailureCleansImported(t *testing.T) {
	root := setupInboxCleanupFixture(t)
	hashA := writeInboxBookFixture(t, root, "good.epub", "epub-content-ok")
	writeInboxBookFixture(t, root, "broken.mobi", "mobi-content-fail")

	origRunning := isLegadoRunningFn
	origImport := runLocalBookImportFn
	defer func() {
		isLegadoRunningFn = origRunning
		runLocalBookImportFn = origImport
	}()

	isLegadoRunningFn = func() bool { return false }
	runLocalBookImportFn = func(r string) ImportResult {
		writeShelfAndDataFixture(t, r, []string{hashA}, []string{hashA})
		return ImportResult{
			AutoImported:   false,
			ImportedCount:  1,
			FailedCount:    1,
			FallbackReason: "已入架 1 本，另有 1 本解析失败并留在待导入书箱",
		}
	}

	app := newTestAppNoPin(root, 0, "manual", "Kindle", time.Minute)
	res := app.runAutoImport()
	if res.AutoImported {
		t.Fatalf("expected AutoImported=false on partial failure")
	}

	inboxDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	if _, err := os.Stat(filepath.Join(inboxDir, "good.epub")); !os.IsNotExist(err) {
		t.Fatalf("expected imported good.epub to be cleaned up, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(inboxDir, "broken.mobi")); err != nil {
		t.Fatalf("expected failed broken.mobi to remain in inbox, stat err=%v", err)
	}
}

func TestInboxAutoCleanupOnGetBooksSkipsWhileRunning(t *testing.T) {
	root := setupInboxCleanupFixture(t)
	hashA := writeInboxBookFixture(t, root, "manual_usb.epub", "usb-imported-book")
	writeShelfAndDataFixture(t, root, []string{hashA}, []string{hashA})

	origRunning := isLegadoRunningFn
	defer func() { isLegadoRunningFn = origRunning }()

	running := true
	isLegadoRunningFn = func() bool { return running }

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", time.Minute)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/api/books?target=legado", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/books while running status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "manual_usb.epub") {
		t.Fatalf("expected manual_usb.epub to remain while legado is running, body=%s", rec.Body.String())
	}

	running = false
	req2 := httptest.NewRequest(http.MethodGet, "/api/books?target=legado", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /api/books after exit status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if strings.Contains(rec2.Body.String(), "manual_usb.epub") {
		t.Fatalf("expected manual_usb.epub to be auto-cleaned after exit, body=%s", rec2.Body.String())
	}
	inboxPath := filepath.Join(root, "kindle-legado", "inbox", "books", "manual_usb.epub")
	if _, err := os.Stat(inboxPath); !os.IsNotExist(err) {
		t.Fatalf("expected file removed from disk, err=%v", err)
	}
}

func TestInboxCleanupNeverDeletesUnverifiedBooks(t *testing.T) {
	root := setupInboxCleanupFixture(t)
	hashShelfOnly := writeInboxBookFixture(t, root, "shelf_only.epub", "shelf-no-data")
	hashDataOnly := writeInboxBookFixture(t, root, "data_only.epub", "data-no-shelf")

	// Case A: in shelf but empty data dir; Case B: has data dir but not in shelf.
	if err := os.MkdirAll(filepath.Join(root, "kindle-legado", "data", "books", hashShelfOnly), 0o755); err != nil {
		t.Fatalf("mkdir empty data dir: %v", err)
	}
	writeShelfAndDataFixture(t, root, []string{hashShelfOnly}, []string{hashDataOnly})

	if removed := cleanupImportedInboxBooks(root); removed != 0 {
		t.Fatalf("expected removed=0 for unverified books, got %d", removed)
	}
	inboxDir := filepath.Join(root, "kindle-legado", "inbox", "books")
	for _, name := range []string{"shelf_only.epub", "data_only.epub"} {
		if _, err := os.Stat(filepath.Join(inboxDir, name)); err != nil {
			t.Fatalf("expected %s to remain untouched, err=%v", name, err)
		}
	}
}

func TestBooksUploadRejectsUnsupportedExtension(t *testing.T) {
	root := setupInboxCleanupFixture(t)
	app := newTestAppNoPin(root, 0, "manual", "Kindle", time.Minute)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/api/books?target=legado&autoImport=0&filename=book.kfx", strings.NewReader("kfx-data"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsupported .kfx extension, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "暂不被开源阅读支持") {
		t.Fatalf("expected format rejection message, got %s", rec.Body.String())
	}
	p := filepath.Join(root, "kindle-legado", "inbox", "books", "book.kfx")
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected unsupported file not saved on disk, err=%v", err)
	}
}

func TestLiveAutoImportAndGuardrails(t *testing.T) {
	root := setupInboxCleanupFixture(t)
	hashA := writeInboxBookFixture(t, root, "live.epub", "live-epub-payload")

	origRunning := isLegadoRunningFn
	origImport := runLocalBookImportFn
	origMem := liveMemAvailableBytesFn
	origBusy := liveLegadoImportBusyFn
	t.Cleanup(func() {
		isLegadoRunningFn = origRunning
		runLocalBookImportFn = origImport
		liveMemAvailableBytesFn = origMem
		liveLegadoImportBusyFn = origBusy
	})

	running := true
	isLegadoRunningFn = func() bool { return running }
	liveMemAvailableBytesFn = func() (uint64, bool) { return 32 << 20, true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	importCalls := 0
	runLocalBookImportFn = func(r string) ImportResult {
		importCalls++
		writeShelfAndDataFixture(t, r, []string{hashA}, []string{hashA})
		return ImportResult{AutoImported: true, ImportedCount: 1}
	}

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", time.Minute)

	// Guardrail 1: low memory blocks while running
	resLowMem := app.runAutoImport()
	if resLowMem.AutoImported || resLowMem.FallbackCode != "low_memory" || importCalls != 0 {
		t.Fatalf("expected low_memory guard, got %#v calls=%d", resLowMem, importCalls)
	}

	// Guardrail 2: busy upload/import blocks while running
	liveMemAvailableBytesFn = func() (uint64, bool) { return 128 << 20, true }
	liveLegadoImportBusyFn = func(string) (bool, string) { return true, "开源阅读正在进行内置 Wi-Fi 传书" }
	resBusy := app.runAutoImport()
	if resBusy.AutoImported || resBusy.FallbackCode != "legado_import_busy" || importCalls != 0 {
		t.Fatalf("expected legado_import_busy guard, got %#v calls=%d", resBusy, importCalls)
	}

	// Clear guardrails: seamless import while running + cleans inbox
	liveLegadoImportBusyFn = func(string) (bool, string) { return false, "" }
	resLive := app.runAutoImport()
	if !resLive.AutoImported || resLive.ImportedCount != 1 || importCalls != 1 {
		t.Fatalf("expected live auto import to succeed, got %#v calls=%d", resLive, importCalls)
	}
	if _, err := os.Stat(filepath.Join(root, "kindle-legado", "inbox", "books", "live.epub")); !os.IsNotExist(err) {
		t.Fatalf("expected live.epub cleaned after live import, err=%v", err)
	}

	// Guardrail 3: auto-import queued books upon Legado exit
	hashB := writeInboxBookFixture(t, root, "queued.epub", "queued-epub-payload")
	runLocalBookImportFn = func(r string) ImportResult {
		importCalls++
		writeShelfAndDataFixture(t, r, []string{hashA, hashB}, []string{hashA, hashB})
		return ImportResult{AutoImported: true, ImportedCount: 1}
	}
	liveMemAvailableBytesFn = func() (uint64, bool) { return 32 << 20, true } // should not block after Legado exits
	running = false
	app.autoImportInboxOnLegadoExit()
	if importCalls != 2 {
		t.Fatalf("expected exit auto-import to run, importCalls=%d", importCalls)
	}
	if _, err := os.Stat(filepath.Join(root, "kindle-legado", "inbox", "books", "queued.epub")); !os.IsNotExist(err) {
		t.Fatalf("expected queued.epub cleaned after exit auto-import, err=%v", err)
	}

	if !isLiveAllowedWorkerOp(workerReqOp(map[string]any{"op": "sources"})) ||
		!isLiveAllowedWorkerOp(workerReqOp(map[string]any{"op": "set_source"})) ||
		!isLiveAllowedWorkerOp(workerReqOp(map[string]any{"op": "add_book"})) ||
		isLiveAllowedWorkerOp(workerReqOp(map[string]any{"op": "shelf_edit"})) ||
		isLiveAllowedWorkerOp(workerReqOp(map[string]any{"op": "remove_book"})) {
		t.Fatalf("unexpected live worker op allowlist evaluation")
	}
}

func TestInboxCleanupEmptySkipsProcessScan(t *testing.T) {
	root := setupInboxCleanupFixture(t)
	origRunning := isLegadoRunningFn
	defer func() { isLegadoRunningFn = origRunning }()

	called := false
	isLegadoRunningFn = func() bool {
		called = true
		return false
	}

	app := newTestAppNoPin(root, 0, "daemon", "Kindle", 0)
	if n := app.maybeCleanupImportedInboxBooks(); n != 0 {
		t.Fatalf("expected 0 removed when inbox is empty, got %d", n)
	}
	if called {
		t.Fatalf("expected isLegadoRunningFn not called when inbox is empty")
	}
}
