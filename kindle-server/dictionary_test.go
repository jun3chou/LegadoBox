package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestLegado040Root(t *testing.T, builtinTSV string) string {
	t.Helper()
	root := t.TempDir()
	assetsDir := filepath.Join(root, "kindle-legado", "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "kindle-legado", "VERSION"), []byte("0.4.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if builtinTSV != "" {
		if err := os.WriteFile(filepath.Join(assetsDir, "cedict.tsv"), []byte(builtinTSV), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assetsDir, "cedict-NOTICE.txt"), []byte("# CC-CEDICT\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func makeStarDictTestZip(t *testing.T, entries []dictEntry) []byte {
	t.Helper()
	var dictBuf bytes.Buffer
	var idxBuf bytes.Buffer
	for _, e := range entries {
		off := uint32(dictBuf.Len())
		htmlBody := "<p>" + e.Def + "</p><br/><b>end</b>"
		dictBuf.WriteString(htmlBody)
		sz := uint32(len(htmlBody))

		idxBuf.WriteString(e.Word)
		idxBuf.WriteByte(0)
		var meta [8]byte
		binary.BigEndian.PutUint32(meta[0:4], off)
		binary.BigEndian.PutUint32(meta[4:8], sz)
		idxBuf.Write(meta[:])
	}

	var dzBuf bytes.Buffer
	gz := gzip.NewWriter(&dzBuf)
	if _, err := gz.Write(dictBuf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	ifo := "StarDict's dict ifo file\nversion=2.4.2\nbookname=测试StarDict词典\nsametypesequence=h\n"
	return makeInMemoryZip(t, map[string][]byte{
		"demo/test.ifo":     []byte(ifo),
		"demo/test.idx":     idxBuf.Bytes(),
		"demo/test.dict.dz": dzBuf.Bytes(),
	})
}

func TestDictionaryImportFormatsSortLookupAndMerge(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	builtin := "中国\t[Zhong1 guo2] China\n开源\t[kai1 yuan2] open source\n"
	root := setupTestLegado040Root(t, builtin)

	// 1. TSV with BOM, CRLF, comment, unsorted headwords, and duplicate headword merging.
	tsvSrc := filepath.Join(t.TempDir(), "custom.tsv")
	tsvData := "\xEF\xBB\xBF# comment\r\n茶\t茶树嫩叶\r\nbad word\tshould skip space\r\n书\t第一义\r\n书\t第二义\r\n"
	if err := os.WriteFile(tsvSrc, []byte(tsvData), 0o644); err != nil {
		t.Fatal(err)
	}
	out1, err := ImportDictionaryFromFile(root, tsvSrc, "custom.tsv", "自制词表", "upload", "custom.tsv", "", "", "replace")
	if err != nil {
		t.Fatalf("ImportDictionaryFromFile TSV: %v", err)
	}
	if !out1.Activated || out1.Pack.Entries != 2 {
		t.Fatalf("expected activated TSV with 2 entries, got %+v", out1)
	}
	if !fileExists(dictBuiltinBackupPath(root)) {
		t.Fatalf("expected builtin backup created automatically")
	}

	// Lookup exact match + duplicate merge check.
	lk, err := LookupActiveDictionary(root, "书")
	if err != nil {
		t.Fatalf("LookupActiveDictionary: %v", err)
	}
	if !lk.Found || lk.Headword != "书" || !strings.Contains(lk.Definition, "第一义") || !strings.Contains(lk.Definition, "第二义") {
		t.Fatalf("unexpected lookup for 书: %+v", lk)
	}

	// 2. Xinhua JSON array (word + idiom + ci schemas).
	jsonSrc := filepath.Join(t.TempDir(), "xinhua.json")
	jsonData := `[
		{"word":"书","oldword":"書","strokes":4,"pinyin":"shū","radicals":"乛","explanation":"书籍\n写字"},
		{"word":"卧薪尝胆","pinyin":"wò xīn cháng dǎn","explanation":"形容刻苦自励","derivation":"《史记》","example":"越王勾践卧薪尝胆"},
		{"ci":"开源阅读","explanation":"一款开源的电子书阅读工具"}
	]`
	if err := os.WriteFile(jsonSrc, []byte(jsonData), 0o644); err != nil {
		t.Fatal(err)
	}
	out2, err := ImportDictionaryFromFile(root, jsonSrc, "xinhua.json", "新华混合", "upload", "xinhua.json", "", "", "merge")
	if err != nil {
		t.Fatalf("ImportDictionaryFromFile JSON: %v", err)
	}
	if !out2.Activated || len(out2.Status.ActiveIDs) != 2 {
		t.Fatalf("expected merged active IDs len 2, got %+v", out2.Status)
	}

	// Verify merged definition for 书 contains both TSV and JSON content.
	lk2, err := LookupActiveDictionary(root, "书")
	if err != nil || !lk2.Found || !strings.Contains(lk2.Definition, "第一义") || !strings.Contains(lk2.Definition, "[shū]") || !strings.Contains(lk2.Definition, "繁:書") {
		t.Fatalf("expected merged definition for 书, got %+v err=%v", lk2, err)
	}

	// Verify prefix suggestion when searching prefix "开源".
	lkPref, err := LookupActiveDictionary(root, "开源")
	if err != nil || lkPref.Found {
		t.Fatalf("expected miss for 开源 in custom packs, got %+v err=%v", lkPref, err)
	}
	if len(lkPref.Suggestions) == 0 || lkPref.Suggestions[0].Headword != "开源阅读" {
		t.Fatalf("expected prefix suggestion 开源阅读, got %+v", lkPref.Suggestions)
	}

	// 3. StarDict ZIP (.ifo + .idx + .dict.dz).
	sdBytes := makeStarDictTestZip(t, []dictEntry{
		{Word: "月", Def: "月亮"},
		{Word: "星", Def: "星辰"},
	})
	sdSrc := filepath.Join(t.TempDir(), "demo-stardict.zip")
	if err := os.WriteFile(sdSrc, sdBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	out3, err := ImportDictionaryFromFile(root, sdSrc, "demo-stardict.zip", "", "upload", "demo-stardict.zip", "", "", "replace")
	if err != nil {
		t.Fatalf("ImportDictionaryFromFile StarDict ZIP: %v", err)
	}
	if out3.Pack.Name != "测试StarDict词典" || out3.Pack.Entries != 2 {
		t.Fatalf("unexpected StarDict pack metadata: %+v", out3.Pack)
	}
	lkSD, err := LookupActiveDictionary(root, "星")
	if err != nil || !lkSD.Found || !strings.Contains(lkSD.Definition, "星辰") || strings.Contains(lkSD.Definition, "<p>") {
		t.Fatalf("unexpected StarDict lookup: %+v err=%v", lkSD, err)
	}

	// 4. Delete active StarDict pack -> should automatically fall back to builtin.
	stAfterDel, err := DeleteDictionaryPack(root, out3.Pack.ID)
	if err != nil {
		t.Fatalf("DeleteDictionaryPack: %v", err)
	}
	if stAfterDel.IsCustom || len(stAfterDel.ActiveIDs) != 1 || stAfterDel.ActiveIDs[0] != "builtin" {
		t.Fatalf("expected fallback to builtin after deleting active pack, got %+v", stAfterDel)
	}
	lkBuiltin, err := LookupActiveDictionary(root, "开源")
	if err != nil || !lkBuiltin.Found || !strings.Contains(lkBuiltin.Definition, "open source") {
		t.Fatalf("expected builtin entry 开源 after fallback, got %+v err=%v", lkBuiltin, err)
	}
}

func TestExternalChunkSortAndSizeGuard(t *testing.T) {
	sw, err := newTSVSortWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer sw.Close()

	// Force two chunks without allocating 25k entries.
	_ = sw.Add("c", "third", maxLegadoDictDefBytes)
	_ = sw.Add("a", "first", maxLegadoDictDefBytes)
	if err := sw.flushChunk(); err != nil {
		t.Fatal(err)
	}
	_ = sw.Add("b", "second", maxLegadoDictDefBytes)
	_ = sw.Add("a", "first-dup", maxLegadoDictDefBytes)
	if err := sw.flushChunk(); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(t.TempDir(), "merged.tsv")
	entries, size, err := sw.Finish(outPath, 0)
	if err != nil {
		t.Fatalf("Finish external sort: %v", err)
	}
	if entries != 3 || size == 0 {
		t.Fatalf("expected 3 deduplicated entries, got entries=%d size=%d", entries, size)
	}
	raw, _ := os.ReadFile(outPath)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "a\tfirst | first-dup") || !strings.HasPrefix(lines[1], "b\t") || !strings.HasPrefix(lines[2], "c\t") {
		t.Fatalf("unexpected external sort output:\n%s", string(raw))
	}

	// Enforce size limit on merge.
	sw2, _ := newTSVSortWriter()
	defer sw2.Close()
	_ = sw2.Add("x", strings.Repeat("字", 100), maxLegadoDictDefBytes)
	_ = sw2.Add("y", strings.Repeat("词", 100), maxLegadoDictDefBytes)
	if _, _, err := sw2.Finish(filepath.Join(t.TempDir(), "too-big.tsv"), 100); err == nil || !strings.Contains(err.Error(), "32 MiB") {
		t.Fatalf("expected size limit error, got %v", err)
	}
}

func TestDictionaryHTTPEndpointsAndOnlineImport(t *testing.T) {
	origRunning := isLegadoRunningFn
	isLegadoRunningFn = func() bool { return false }
	defer func() { isLegadoRunningFn = origRunning }()

	root := setupTestLegado040Root(t, "汉\t[han4] Han\n")
	app := newTestAppNoPin(root, 0, "daemon", "KT6", 0)
	ts := httptest.NewServer(app.routes())
	defer ts.Close()

	// Remote JSON dictionary server for /api/dictionary/online test.
	remoteDict := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"汉字":"记录汉语的文字","画龙点睛":"比喻关键一笔"}`)
	}))
	defer remoteDict.Close()

	// 1. Index page renders 3-tab Management and dictionary.js versioned asset.
	idxResp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	idxBytes, _ := io.ReadAll(idxResp.Body)
	idxResp.Body.Close()
	idxHTML := string(idxBytes)
	if !strings.Contains(idxHTML, `setMgmtTab('wallpaper', 0)`) || !strings.Contains(idxHTML, `setMgmtTab('settings', 2)`) || !strings.Contains(idxHTML, `/assets/dictionary.js?v=`) {
		t.Fatalf("expected 3-tab Management and versioned dictionary.js in index.html")
	}

	assetResp, err := http.Get(ts.URL + "/assets/dictionary.js")
	if err != nil || assetResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /assets/dictionary.js, got resp=%v err=%v", assetResp, err)
	}
	assetResp.Body.Close()

	// 2. GET /api/dictionary
	stResp, err := http.Get(ts.URL + "/api/dictionary")
	if err != nil {
		t.Fatal(err)
	}
	var st DictStatus
	if err := json.NewDecoder(stResp.Body).Decode(&st); err != nil {
		stResp.Body.Close()
		t.Fatal(err)
	}
	stResp.Body.Close()
	if !st.OK || !st.Supported || st.ActiveEntries != 1 || st.IsCustom {
		t.Fatalf("unexpected initial DictStatus: %+v", st)
	}

	// 3. POST /api/dictionary/online
	onReq, _ := json.Marshal(map[string]any{
		"url":          remoteDict.URL + "/zh-dict.json",
		"name":         "在线汉语词表",
		"activateMode": "replace",
	})
	onResp, err := http.Post(ts.URL+"/api/dictionary/online", "application/json", bytes.NewReader(onReq))
	if err != nil {
		t.Fatal(err)
	}
	var onOut DictImportOutcome
	if err := json.NewDecoder(onResp.Body).Decode(&onOut); err != nil {
		onResp.Body.Close()
		t.Fatal(err)
	}
	onResp.Body.Close()
	if onResp.StatusCode != http.StatusOK || !onOut.OK || !onOut.Activated || !onOut.Status.IsCustom || onOut.Pack.Entries != 2 {
		t.Fatalf("unexpected online import response (status=%d): %+v", onResp.StatusCode, onOut)
	}

	// 4. GET /api/dictionary/lookup
	lkResp, err := http.Get(ts.URL + "/api/dictionary/lookup?q=%E6%B1%89%E5%AD%97")
	if err != nil {
		t.Fatal(err)
	}
	var lk DictLookupResult
	_ = json.NewDecoder(lkResp.Body).Decode(&lk)
	lkResp.Body.Close()
	if !lk.Found || lk.Headword != "汉字" || lk.Definition != "记录汉语的文字" {
		t.Fatalf("unexpected HTTP lookup result: %+v", lk)
	}

	// 5. POST /api/dictionary/import multipart TSV
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "extra.tsv")
	_, _ = fw.Write([]byte("墨水屏\t电子纸显示屏幕\n"))
	_ = mw.Close()
	impReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/dictionary/import?activate=merge", &body)
	impReq.Header.Set("Content-Type", mw.FormDataContentType())
	impResp, err := http.DefaultClient.Do(impReq)
	if err != nil {
		t.Fatal(err)
	}
	var impOut DictImportOutcome
	_ = json.NewDecoder(impResp.Body).Decode(&impOut)
	impResp.Body.Close()
	if impResp.StatusCode != http.StatusOK || !impOut.Activated || impOut.Status.ActiveEntries != 3 {
		t.Fatalf("unexpected multipart import response: %+v", impOut)
	}

	// 6. Hot-swap activate, restore builtin, and delete active pack all succeed while kindle-legado is running.
	isLegadoRunningFn = func() bool { return true }
	if _, err := ActivateDictionaryPacks(root, []string{onOut.Pack.ID}); err != nil {
		t.Fatalf("expected ActivateDictionaryPacks while running to succeed, got %v", err)
	}
	lkRun, err := LookupActiveDictionary(root, "汉字")
	if err != nil || !lkRun.Found {
		t.Fatalf("expected custom entry available after hot activate while running, got %+v err=%v", lkRun, err)
	}

	restResp, err := http.Post(ts.URL+"/api/dictionary/restore", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	restResp.Body.Close()
	if restResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on restore while running, got %d", restResp.StatusCode)
	}
	lkRest, err := LookupActiveDictionary(root, "汉")
	if err != nil || !lkRest.Found || !strings.Contains(lkRest.Definition, "Han") {
		t.Fatalf("expected builtin restored while running, got %+v err=%v", lkRest, err)
	}

	// Also verify DeleteDictionaryPack on an active pack falls back cleanly while running.
	if _, err := ActivateDictionaryPacks(root, []string{impOut.Pack.ID}); err != nil {
		t.Fatalf("expected ActivateDictionaryPacks(extra) while running to succeed, got %v", err)
	}
	stAfterRunDel, err := DeleteDictionaryPack(root, impOut.Pack.ID)
	if err != nil {
		t.Fatalf("expected DeleteDictionaryPack(active) while running to succeed, got %v", err)
	}
	if stAfterRunDel.IsCustom || len(stAfterRunDel.ActiveIDs) != 1 || stAfterRunDel.ActiveIDs[0] != "builtin" {
		t.Fatalf("expected fallback to builtin after deleting active pack while running, got %+v", stAfterRunDel)
	}
}
