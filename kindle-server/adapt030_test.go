package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSharedFontsManagementP0(t *testing.T) {
	root := t.TempDir()
	sharedDir := filepath.Join(root, "fonts")
	legacyDir := filepath.Join(root, "kindle-legado", "fonts")
	_ = os.MkdirAll(sharedDir, 0o755)
	_ = os.MkdirAll(legacyDir, 0o755)

	// Legacy fonts must be completely ignored now; only /fonts is managed.
	_ = os.WriteFile(filepath.Join(legacyDir, "LXGWWenKai-Regular.ttf"), []byte("legacy-builtin"), 0o644)
	_ = os.WriteFile(filepath.Join(legacyDir, "LegacyCustom.otf"), []byte("legacy-custom"), 0o644)
	_ = os.WriteFile(filepath.Join(sharedDir, "AlibabaPuHuiTi-3-55-Regular.ttf"), []byte("shared-menu-font"), 0o644)
	_ = os.WriteFile(filepath.Join(sharedDir, "LXGWWenKai-Regular.ttf"), []byte("shared-override-kai"), 0o644)

	if got := countCustomFonts(root); got != 2 {
		t.Fatalf("expected countCustomFonts=2 (shared /fonts only), got %d", got)
	}

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Upload new font goes to shared /fonts
	upRes := postMultipartFile(t, ts.URL+"/api/fonts", "NewShared.ttf", []byte("new-shared-bytes"))
	if upRes["ok"] != true || upRes["scope"] != "shared" {
		t.Fatalf("expected upload scope=shared, got %+v", upRes)
	}
	if !fileExists(filepath.Join(sharedDir, "NewShared.ttf")) {
		t.Fatalf("expected NewShared.ttf in shared dir")
	}

	// Upload with scope=legacy must still write to shared /fonts, never legacyDir
	upLegRes := postMultipartFile(t, ts.URL+"/api/fonts?scope=legacy", "IgnoredScope.ttf", []byte("ignored-scope-bytes"))
	if upLegRes["ok"] != true || upLegRes["scope"] != "shared" {
		t.Fatalf("expected upload scope=shared even when scope=legacy passed, got %+v", upLegRes)
	}
	if !fileExists(filepath.Join(sharedDir, "IgnoredScope.ttf")) || fileExists(filepath.Join(legacyDir, "IgnoredScope.ttf")) {
		t.Fatalf("expected upload to target shared /fonts only")
	}

	// GET /api/fonts returns shared /fonts only (no legacy fonts)
	resp, err := http.Get(ts.URL + "/api/fonts")
	if err != nil {
		t.Fatalf("GET /api/fonts: %v", err)
	}
	var listRes struct {
		OK        bool        `json:"ok"`
		SharedDir string      `json:"sharedDir"`
		Items     []FileEntry `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if listRes.SharedDir != "/mnt/us/fonts" {
		t.Fatalf("unexpected sharedDir: %q", listRes.SharedDir)
	}
	if len(listRes.Items) != 4 {
		t.Fatalf("expected 4 shared fonts, got %d (%+v)", len(listRes.Items), listRes.Items)
	}

	foundMenuHint := false
	foundSharedKai := false
	for _, it := range listRes.Items {
		if it.Scope != "shared" || it.Builtin {
			t.Fatalf("unexpected non-shared or builtin item: %+v", it)
		}
		if it.Name == "LegacyCustom.otf" {
			t.Fatalf("legacy font should not be listed: %+v", it)
		}
		if it.Name == "AlibabaPuHuiTi-3-55-Regular.ttf" && it.RoleHint == "菜单优先字体" {
			foundMenuHint = true
		}
		if it.Name == "LXGWWenKai-Regular.ttf" && it.RoleHint == "正文优先字体" {
			foundSharedKai = true
		}
	}
	if !foundMenuHint || !foundSharedKai {
		t.Fatalf("missing expected font metadata: menu=%v sharedKai=%v items=%+v", foundMenuHint, foundSharedKai, listRes.Items)
	}

	// Preview resolves shared /fonts and returns 404 for legacy-only files
	rDef, _ := http.Get(ts.URL + "/api/fonts/file?name=LXGWWenKai-Regular.ttf")
	bDef, _ := io.ReadAll(rDef.Body)
	rDef.Body.Close()
	if string(bDef) != "shared-override-kai" {
		t.Fatalf("expected shared font bytes, got %q", string(bDef))
	}

	rLeg, _ := http.Get(ts.URL + "/api/fonts/file?name=LegacyCustom.otf")
	rLeg.Body.Close()
	if rLeg.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for legacy-only font file, got %d", rLeg.StatusCode)
	}

	// Deleting legacy-only font returns 404 and leaves legacy file untouched
	delLeg, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/fonts?name=LegacyCustom.otf", nil)
	dlResp, _ := http.DefaultClient.Do(delLeg)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusNotFound || !fileExists(filepath.Join(legacyDir, "LegacyCustom.otf")) {
		t.Fatalf("expected 404 deleting legacy-only font, status=%d", dlResp.StatusCode)
	}

	// Deleting LXGWWenKai-Regular.ttf from /fonts succeeds
	delSh, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/fonts?name=LXGWWenKai-Regular.ttf", nil)
	dsResp, _ := http.DefaultClient.Do(delSh)
	dsResp.Body.Close()
	if dsResp.StatusCode != http.StatusOK || fileExists(filepath.Join(sharedDir, "LXGWWenKai-Regular.ttf")) {
		t.Fatalf("expected shared font deletion to succeed, status=%d", dsResp.StatusCode)
	}
}

func TestShelfMultiFormatOriginalDownloadAndAnnotationCleanupP0(t *testing.T) {
	root := t.TempDir()
	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLockFn }()

	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"pdf1","name":"深入理解计算机系统","author":"Randal","source":"local-book","bookUrl":"local://hashpdf","lastOpened":200},
		{"id":"idx1","name":"三体","author":"刘慈欣","source":"local-book","bookUrl":"local://hashidx","lastOpened":100}
	]`), 0o644)

	// PDF with fixed.json + pdf-outline.json + original.pdf (alongside converted book.epub) + fixedPage + annotations
	pdfDir := filepath.Join(booksDir, "hashpdf")
	_ = os.MkdirAll(pdfDir, 0o755)
	_ = os.WriteFile(filepath.Join(pdfDir, "fixed.json"), []byte(`{"pageCount":10}`), 0o644)
	_ = os.WriteFile(filepath.Join(pdfDir, "pdf-outline.json"), []byte(`{"entries":[{"page":0,"depth":0,"label":"序言"},{"page":3,"depth":0,"label":"第三章 程序的机器级表示"}]}`), 0o644)
	_ = os.WriteFile(filepath.Join(pdfDir, "book.epub"), []byte("intermediate"), 0o644)
	_ = os.WriteFile(filepath.Join(pdfDir, "original.pdf"), []byte("real-pdf-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "pdf1.json"), []byte(`{"fixedPage":4,"context":"寄存器与指令"}`), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "pdf1.json.annotations.json"), []byte(`{"version":1,"items":[{"quote":"核心摘录","note":"好句","fixedPage":4}]}`), 0o644)

	// Generic 0.3.0 index.json book
	idxDir := filepath.Join(booksDir, "hashidx")
	_ = os.MkdirAll(idxDir, 0o755)
	_ = os.WriteFile(filepath.Join(idxDir, "index.json"), []byte(`{"chapters":[{"title":"第1章 科学边界"},{"title":"第2章 台球"}]}`), 0o644)
	_ = os.WriteFile(filepath.Join(idxDir, "original.mobi"), []byte("real-mobi"), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "idx1.json"), []byte(`{"chapter":"local://hashidx/1"}`), 0o644)

	shelf := ReadLegadoShelf(root)
	if len(shelf) != 2 {
		t.Fatalf("expected 2 shelf books, got %d", len(shelf))
	}
	pdfBook := shelf[0]
	if !pdfBook.PageMode || pdfBook.ChapterIndex != 5 || pdfBook.ChapterTotal != 10 || pdfBook.ProgressPct != 50 {
		t.Fatalf("unexpected fixed PDF progress: %+v", pdfBook)
	}
	if pdfBook.ChapterTitle != "第三章 程序的机器级表示" || pdfBook.AnnotationsCount != 1 {
		t.Fatalf("expected outline title and annotationsCount=1, got %+v", pdfBook)
	}

	idxBook := shelf[1]
	if idxBook.PageMode || idxBook.ChapterIndex != 2 || idxBook.ChapterTotal != 2 || idxBook.ChapterTitle != "第2章 台球" || idxBook.ProgressPct != 100 {
		t.Fatalf("unexpected index.json book progress: %+v", idxBook)
	}

	// original.* prioritized over book.epub
	p, dlName, ok := findShelfBookDownload(root, "pdf1")
	if !ok || filepath.Base(p) != "original.pdf" || dlName != "深入理解计算机系统.pdf" {
		t.Fatalf("expected original.pdf download, got path=%q name=%q ok=%v", p, dlName, ok)
	}

	// DeleteShelfBook cleans up .json.annotations.json and .annotations.json too
	_ = os.WriteFile(filepath.Join(progDir, "pdf1.annotations.json"), []byte(`{"version":1,"items":[]}`), 0o644)
	if err := DeleteShelfBook(root, "pdf1"); err != nil {
		t.Fatalf("DeleteShelfBook: %v", err)
	}
	if fileExists(filepath.Join(progDir, "pdf1.json.annotations.json")) || fileExists(filepath.Join(progDir, "pdf1.annotations.json")) {
		t.Fatalf("expected orphaned annotation files to be removed")
	}
}

func TestAnnotationsViewerAndExportP1(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	progDir := filepath.Join(root, "kindle-legado", "data", "progress")
	bDir := filepath.Join(root, "kindle-legado", "data", "books", "h1")
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(progDir, 0o755)
	_ = os.MkdirAll(bDir, 0o755)

	_ = os.WriteFile(filepath.Join(stateDir, "kindle-shelf.json"), []byte(`[
		{"id":"b1","name":"测试书","author":"作者甲","source":"local-book","bookUrl":"local://h1","lastOpened":200},
		{"id":"b2","name":"兼容书","author":"作者乙","source":"local-book","bookUrl":"local://h1","lastOpened":100}
	]`), 0o644)
	_ = os.WriteFile(filepath.Join(bDir, "epub.json"), []byte(`{"chapters":[{"title":"第一章 启程"},{"title":"第二章 归途"}]}`), 0o644)
	// Primary 0.3.0 filename (<id>.json.annotations.json) takes precedence if legacy also exists.
	_ = os.WriteFile(filepath.Join(progDir, "b1.json.annotations.json"), []byte(`{
		"version": 1,
		"items": [
			{"chapter":"local://h1/0","document":"a007e076b9c9afc9","start":10,"end":10},
			{"chapter":"local://h1/0","document":"a007e076b9c9afc9","start":20,"end":50,"quote":"这是划线原文","before":"前缀","after":"后缀","uniqueQuote":true},
			{"chapter":"local://h1/1","document":"a007e076b9c9afc9","start":5,"end":25,"quote":"重点段落","note":"我的读书笔记","before":"上文","after":"下文","uniqueQuote":true}
		]
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(progDir, "b1.annotations.json"), []byte(`{"version":1,"items":[{"chapter":"local://h1/0","quote":"旧文件"}]}`), 0o644)
	// Fallback legacy filename (<id>.annotations.json) still works.
	_ = os.WriteFile(filepath.Join(progDir, "b2.annotations.json"), []byte(`{
		"version": 1,
		"items": [
			{"chapter":"local://h1/1","start":1,"end":8,"quote":"兼容划线"}
		]
	}`), 0o644)

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/shelf/annotations?id=b1")
	if err != nil {
		t.Fatalf("GET annotations: %v", err)
	}
	var annRes BookAnnotationsResponse
	_ = json.NewDecoder(resp.Body).Decode(&annRes)
	resp.Body.Close()

	if !annRes.OK || annRes.Total != 3 || annRes.Bookmarks != 1 || annRes.Highlights != 1 || annRes.Notes != 1 {
		t.Fatalf("unexpected annotation counts: %+v", annRes)
	}
	if annRes.Items[0].ChapterTitle != "第一章 启程" || annRes.Items[2].ChapterTitle != "第二章 归途" {
		t.Fatalf("expected resolved chapter titles, got %+v", annRes.Items)
	}

	respB2, err := http.Get(ts.URL + "/api/shelf/annotations?id=b2")
	if err != nil {
		t.Fatalf("GET b2 annotations: %v", err)
	}
	var annResB2 BookAnnotationsResponse
	_ = json.NewDecoder(respB2.Body).Decode(&annResB2)
	respB2.Body.Close()
	if !annResB2.OK || annResB2.Total != 1 || annResB2.Highlights != 1 || annResB2.Items[0].Quote != "兼容划线" {
		t.Fatalf("unexpected fallback b2 annotations: %+v", annResB2)
	}

	mdResp, err := http.Get(ts.URL + "/api/shelf/annotations?id=b1&format=md")
	if err != nil {
		t.Fatalf("GET annotations md: %v", err)
	}
	mdBytes, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	mdText := string(mdBytes)
	if !strings.Contains(mdText, "# 测试书") || !strings.Contains(mdText, "> 重点段落") || !strings.Contains(mdText, "**笔记**：我的读书笔记") {
		t.Fatalf("unexpected markdown export:\n%s", mdText)
	}
}

func TestWebDavConfigAndSyncCoexistenceP1(t *testing.T) {
	origDiscover := discoverLANPeersFn
	discoverLANPeersFn = func(_ int, _ string, _ time.Duration) ([]DiscoveredPeer, error) {
		return nil, nil
	}
	defer func() { discoverLANPeersFn = origDiscover }()

	root := t.TempDir()
	origLockFn := isLegadoRunningFn
	running := false
	isLegadoRunningFn = func() bool { return running }
	defer func() { isLegadoRunningFn = origLockFn }()

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// 1. Apply LAN sync WebDAV bridge first
	applyResp, err := http.Post(ts.URL+"/api/sync/apply-legado-webdav", "application/json", nil)
	if err != nil {
		t.Fatalf("apply-legado-webdav: %v", err)
	}
	applyResp.Body.Close()
	if applyResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on apply-legado-webdav, got %d", applyResp.StatusCode)
	}

	// 2. Read full config via /api/webdav-config -> matchesBox=true, password masked
	getResp, err := http.Get(ts.URL + "/api/webdav-config")
	if err != nil {
		t.Fatalf("GET /api/webdav-config: %v", err)
	}
	var got struct {
		OK     bool                   `json:"ok"`
		Config LegadoWebDavFullConfig `json:"config"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&got)
	getResp.Body.Close()
	if !got.OK || !got.Config.MatchesBox || !got.Config.HasPassword || got.Config.PasswordMasked == "" || got.Config.PasswordMasked == "legadobox" {
		t.Fatalf("unexpected masked webdav config: %+v", got)
	}

	// 3. Save ONLY androidProgress -> must NOT break LAN sync URL/password or /webdav auth
	onlyApBody := `{"onlyAndroidProgress":true,"androidProgress":{"directory":"my-android","paragraphIndent":"  ","showChapterTitle":false,"inlineImages":true}}`
	postAp, _ := http.Post(ts.URL+"/api/webdav-config", "application/json", strings.NewReader(onlyApBody))
	var apRes struct {
		OK     bool                   `json:"ok"`
		Config LegadoWebDavFullConfig `json:"config"`
	}
	_ = json.NewDecoder(postAp.Body).Decode(&apRes)
	postAp.Body.Close()
	if postAp.StatusCode != http.StatusOK || !apRes.Config.MatchesBox || apRes.Config.AndroidProgress.Directory != "my-android" || !apRes.Config.AndroidProgress.InlineImages {
		t.Fatalf("expected matchesBox preserved and androidProgress updated, got status=%d %+v", postAp.StatusCode, apRes)
	}

	// Verify /webdav endpoint still works after androidProgress save
	davReq, _ := http.NewRequest(http.MethodOptions, ts.URL+"/webdav/", nil)
	davReq.SetBasicAuth("legadobox", "legadobox")
	davResp, err := http.DefaultClient.Do(davReq)
	if err != nil {
		t.Fatalf("OPTIONS /webdav/: %v", err)
	}
	davResp.Body.Close()
	if davResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /webdav/ after androidProgress save, got %d", davResp.StatusCode)
	}

	// 4. Validation: http URL without allowHttp fails with 400
	badHttp := `{"url":"http://nas.local:8080/dav","username":"u","password":"secret","allowHttp":false,"autoSync":true,"androidProgress":{"directory":"legado"}}`
	badResp, _ := http.Post(ts.URL+"/api/webdav-config", "application/json", strings.NewReader(badHttp))
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when http without allowHttp, got %d", badResp.StatusCode)
	}

	// 5. Running lock returns 409
	running = true
	lockResp, _ := http.Post(ts.URL+"/api/webdav-config", "application/json", strings.NewReader(onlyApBody))
	lockResp.Body.Close()
	if lockResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 when running, got %d", lockResp.StatusCode)
	}
	running = false

	// 6. KeepPassword preserves password when empty string passed
	saveExt := `{"url":"https://dav.example.com/dav","username":"alice","password":"pw1","autoSync":true,"allowHttp":false,"androidProgress":{"directory":"legado"}}`
	rExt, _ := http.Post(ts.URL+"/api/webdav-config", "application/json", strings.NewReader(saveExt))
	rExt.Body.Close()
	if rExt.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving external webdav, got %d", rExt.StatusCode)
	}
	saveKeep := `{"url":"https://dav.example.com/dav2","username":"alice","password":"","keepPassword":true,"autoSync":true,"allowHttp":false,"androidProgress":{"directory":"legado"}}`
	rKeep, _ := http.Post(ts.URL+"/api/webdav-config", "application/json", strings.NewReader(saveKeep))
	rKeep.Body.Close()
	rawSaved, _ := os.ReadFile(legadoWebDavConfigPath(root))
	var savedMap map[string]any
	_ = json.Unmarshal(rawSaved, &savedMap)
	if savedMap["password"] != "pw1" {
		t.Fatalf("expected password pw1 preserved with keepPassword=true, got %v", savedMap["password"])
	}
}

func TestBookPreflightSourceStatsAndBackupOptimizationsP1(t *testing.T) {
	root := t.TempDir()
	origLockFn := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origLockFn }()

	app := newTestAppNoPin(root, 9527, "manual", "Kindle", time.Hour)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// P1-6: oversized TXT (> 16 MiB) rejected at preflight via filename + X-File-Size
	reqOver, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/books?target=legado&autoImport=0&filename=big.txt", strings.NewReader("tiny"))
	reqOver.Header.Set("X-File-Size", "17825792")
	overResp, err := http.DefaultClient.Do(reqOver)
	if err != nil {
		t.Fatalf("POST oversized preflight: %v", err)
	}
	overResp.Body.Close()
	if overResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for >16MiB TXT preflight, got %d", overResp.StatusCode)
	}

	// P1-6: parseWorkerImportResponse extracts per-book items
	impRes, err := parseWorkerImportResponse([]byte(`{"ok":true,"added":1,"unchanged":1,"items":[{"name":"a.epub","status":"imported"},{"name":"b.pdf","status":"unchanged"}]}`), 2)
	if err != nil || len(impRes.Items) != 2 || impRes.Items[1].Name != "b.pdf" || impRes.Items[1].Status != "unchanged" {
		t.Fatalf("unexpected parsed import items: res=%+v err=%v", impRes, err)
	}

	// P1-7: Book source array skips invalid items & detects review rules + sizeWarning
	srcPayload := `[
		{"bookSourceName":"好书源","bookSourceUrl":"https://good.example","reviewUrl":"https://good.example/review"},
		{"invalid":123},
		{},
		"not-an-object",
		{"bookSourceName":"普通书源","bookSourceUrl":"https://plain.example"}
	]`
	srcPost, err := http.Post(ts.URL+"/api/sources", "application/json", strings.NewReader(`{"mode":"replace","rawJson":`+string(mustMarshalJSON(t, srcPayload))+`}`))
	if err != nil {
		t.Fatalf("POST /api/sources: %v", err)
	}
	var srcPostRes struct {
		OK      bool `json:"ok"`
		Total   int  `json:"total"`
		Skipped int  `json:"skipped"`
	}
	_ = json.NewDecoder(srcPost.Body).Decode(&srcPostRes)
	srcPost.Body.Close()
	if !srcPostRes.OK || srcPostRes.Total != 2 || srcPostRes.Skipped != 3 {
		t.Fatalf("expected total=2 skipped=3, got %+v", srcPostRes)
	}

	srcGet, _ := http.Get(ts.URL + "/api/sources")
	var srcGetRes struct {
		Items []SourceSummary `json:"items"`
	}
	_ = json.NewDecoder(srcGet.Body).Decode(&srcGetRes)
	srcGet.Body.Close()
	if len(srcGetRes.Items) != 2 || !srcGetRes.Items[0].HasReview || srcGetRes.Items[1].HasReview {
		t.Fatalf("expected first source hasReview=true and second false, got %+v", srcGetRes.Items)
	}
	if w := sourceSizeWarning(17 << 20); !strings.Contains(w, "16 MiB") {
		t.Fatalf("expected 16 MiB size warning, got %q", w)
	}

	// P1-8: storeZipExts includes .cbz/.fbz/.docx
	for _, ext := range []string{".cbz", ".fbz", ".docx"} {
		if !storeZipExts[ext] {
			t.Fatalf("expected %s in storeZipExts", ext)
		}
	}
	// Verify backup-data stores .cbz without Deflate compression
	bookData := filepath.Join(root, "kindle-legado", "data", "books", "cbzh")
	_ = os.MkdirAll(bookData, 0o755)
	_ = os.WriteFile(filepath.Join(bookData, "original.cbz"), []byte("cbz-data-payload"), 0o644)
	bkResp, err := http.Get(ts.URL + "/api/backup-data")
	if err != nil {
		t.Fatalf("GET /api/backup-data: %v", err)
	}
	bkBytes, _ := io.ReadAll(bkResp.Body)
	bkResp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(bkBytes), int64(len(bkBytes)))
	if err != nil {
		t.Fatalf("open backup zip: %v", err)
	}
	foundStoredCbz := false
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "original.cbz") && f.Method == zip.Store {
			foundStoredCbz = true
		}
	}
	if !foundStoredCbz {
		t.Fatalf("expected original.cbz to use zip.Store")
	}

	// P1-8: backupCurrentLegado & RollbackLegado preserve apps/tech.isword.legado/
	_ = os.MkdirAll(filepath.Join(root, "kindle-legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.3.0\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "apps", "tech.isword.legado"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "apps", "tech.isword.legado", "manifest.json"), []byte(`{"v":"0.3.0"}`), 0o644)

	bakDir := filepath.Join(root, "kindle-legado-backup", "0.3.0-20261206-160000")
	if err := backupCurrentLegado(root, bakDir); err != nil {
		t.Fatalf("backupCurrentLegado: %v", err)
	}
	if !fileExists(filepath.Join(bakDir, "apps", "tech.isword.legado", "manifest.json")) {
		t.Fatalf("expected apps/tech.isword.legado backed up")
	}
	_ = os.WriteFile(filepath.Join(root, "apps", "tech.isword.legado", "manifest.json"), []byte(`{"v":"0.4.0"}`), 0o644)
	if _, err := RollbackLegado(root, "0.3.0-20261206-160000"); err != nil {
		t.Fatalf("RollbackLegado: %v", err)
	}
	restored, _ := os.ReadFile(filepath.Join(root, "apps", "tech.isword.legado", "manifest.json"))
	if string(restored) != `{"v":"0.3.0"}` {
		t.Fatalf("expected apps/tech.isword.legado restored, got %q", string(restored))
	}
}

func mustMarshalJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}
