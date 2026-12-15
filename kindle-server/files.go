package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	filePreviewMaxBytes    int64  = 256 * 1024
	fileNoExtPreviewMax    int64  = 512 * 1024
	fileUploadSpaceReserve uint64 = 20 << 20
	fileTouchInterval             = 5 * time.Second
)

type FileListItem struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	IsDir         bool   `json:"isDir"`
	Size          int64  `json:"size"`
	ModTime       int64  `json:"modTime"`
	Hidden        bool   `json:"hidden,omitempty"`
	Protected     bool   `json:"protected,omitempty"`
	ProtectReason string `json:"protectReason,omitempty"`
	Previewable   bool   `json:"previewable,omitempty"`
}

type FileShortcut struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type FileOpError struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

var protectedTopDirs = map[string]bool{
	"system":                  true,
	"legado-box":              true,
	"documents":               true,
	"extensions":              true,
	"kindle-legado":           true,
	"koreader":                true,
	"fonts":                   true,
	"wallpapers":              true,
	"dictionaries":            true,
	"audible":                 true,
	"voice":                   true,
	"music":                   true,
	"pictures":                true,
	".active_content_sandbox": true,
	".assets":                 true,
}

var fileShortcutCandidates = []string{
	"documents",
	"extensions",
	"kindle-legado",
	"koreader",
	"fonts",
	"wallpapers",
}

var textPreviewExts = map[string]bool{
	".log": true, ".txt": true, ".json": true, ".xml": true, ".sh": true,
	".conf": true, ".cfg": true, ".ini": true, ".md": true, ".yaml": true,
	".yml": true, ".css": true, ".js": true, ".ts": true, ".lua": true,
	".csv": true, ".properties": true, ".plist": true, ".html": true,
	".htm": true, ".svg": true, ".toml": true, ".env": true,
}

var textPreviewNoExtNames = map[string]bool{
	"version": true, "readme": true, "license": true, "config": true,
	"hosts": true, "changelog": true, "makefile": true, "notice": true,
	"authors": true,
}

func cleanFileRelPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) || strings.ContainsRune(raw, '\\') {
		return "", errors.New("路径包含非法字符")
	}
	parts := strings.Split(raw, "/")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		if p == "." || p == ".." {
			return "", errors.New("路径不能包含 . 或 ..")
		}
		cleaned = append(cleaned, p)
	}
	return strings.Join(cleaned, "/"), nil
}

func validateFileEntryName(name string) error {
	if name == "" || name == "." || name == ".." {
		return errors.New("名称不能为空或为 . / ..")
	}
	if strings.TrimSpace(name) == "" {
		return errors.New("名称不能为空白")
	}
	if len(name) > 255 {
		return errors.New("名称长度不能超过 255 字节")
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return errors.New("名称不能以空格或点结尾")
	}
	for _, r := range name {
		if r < 32 || r == '/' || r == '\\' {
			return errors.New("名称包含非法控制字符或斜杠")
		}
		switch r {
		case ':', '*', '?', '"', '<', '>', '|':
			return errors.New("名称包含 FAT32 不支持的字符 (: * ? \" < > |)")
		}
	}
	return nil
}

func validateRelUploadSubPath(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("上传相对路径不能为空")
	}
	if strings.ContainsRune(raw, 0) || strings.ContainsRune(raw, '\\') {
		return "", errors.New("相对路径包含非法字符")
	}
	if strings.HasPrefix(raw, "/") || strings.HasSuffix(raw, "/") {
		return "", errors.New("相对路径格式无效")
	}
	parts := strings.Split(raw, "/")
	for _, p := range parts {
		if err := validateFileEntryName(p); err != nil {
			return "", err
		}
	}
	return strings.Join(parts, "/"), nil
}

func isWithinRealRoot(realRoot, candidate string) bool {
	if candidate == realRoot {
		return true
	}
	sep := string(filepath.Separator)
	if strings.HasSuffix(realRoot, sep) {
		return strings.HasPrefix(candidate, realRoot)
	}
	return strings.HasPrefix(candidate, realRoot+sep)
}

func resolveSafeFilePath(root, rawRel string) (string, string, error) {
	cleanRoot := filepath.Clean(root)
	cleanRel, err := cleanFileRelPath(rawRel)
	if err != nil {
		return "", "", err
	}

	absPath := cleanRoot
	if cleanRel != "" {
		absPath = filepath.Join(cleanRoot, filepath.FromSlash(cleanRel))
	}
	if !isWithinRealRoot(cleanRoot, absPath) {
		return "", "", errors.New("路径越界")
	}

	realRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		return "", "", fmt.Errorf("根目录不可访问: %w", err)
	}

	// Verify the deepest existing ancestor stays within realRoot.
	probe := absPath
	for {
		if _, lerr := os.Lstat(probe); lerr == nil {
			break
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return "", "", fmt.Errorf("检查路径失败: %w", lerr)
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", "", errors.New("无法解析上级目录")
		}
		probe = parent
	}

	realProbe, err := filepath.EvalSymlinks(probe)
	if err != nil {
		// Dangling symlink or broken link target.
		return "", "", errors.New("不支持访问无效或跨目录符号链接")
	}
	if !isWithinRealRoot(realRoot, realProbe) {
		return "", "", errors.New("禁止访问根目录之外的路径")
	}

	// Check every existing path segment from cleanRoot down to absPath so no
	// intermediate symlink escapes realRoot even if probe wasn't reached directly.
	if cleanRel != "" {
		cur := cleanRoot
		for _, seg := range strings.Split(cleanRel, "/") {
			cur = filepath.Join(cur, seg)
			info, lerr := os.Lstat(cur)
			if errors.Is(lerr, os.ErrNotExist) {
				break
			}
			if lerr != nil {
				return "", "", fmt.Errorf("检查路径段失败: %w", lerr)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, rerr := filepath.EvalSymlinks(cur)
				if rerr != nil || !isWithinRealRoot(realRoot, resolved) {
					return "", "", errors.New("禁止访问指向根目录外的符号链接")
				}
			}
		}
	}

	return cleanRel, absPath, nil
}

func firstPathSegment(cleanRel string) string {
	if cleanRel == "" {
		return ""
	}
	if idx := strings.IndexByte(cleanRel, '/'); idx >= 0 {
		return cleanRel[:idx]
	}
	return cleanRel
}

func isProtectedTopDir(name string) bool {
	return protectedTopDirs[strings.ToLower(name)]
}

func isReadOnlyTree(cleanRel string) bool {
	top := strings.ToLower(firstPathSegment(cleanRel))
	return top == "system" || top == "legado-box"
}

func isLegadoDataTree(cleanRel string) bool {
	low := strings.ToLower(cleanRel)
	return low == "kindle-legado/data" || strings.HasPrefix(low, "kindle-legado/data/") ||
		low == "kindle-legado/backups" || strings.HasPrefix(low, "kindle-legado/backups/")
}

func canWriteIntoDir(cleanRel string, legadoRunning bool) (int, string) {
	if isReadOnlyTree(cleanRel) {
		return http.StatusForbidden, "系统或服务目录为只读"
	}
	if legadoRunning && isLegadoDataTree(cleanRel) {
		return http.StatusConflict, "开源阅读运行中，数据目录已锁定"
	}
	return 0, ""
}

func fileMutationPolicy(cleanRel string, isDir bool, legadoRunning bool) (int, string) {
	if cleanRel == "" {
		return http.StatusForbidden, "禁止操作根目录"
	}
	if isReadOnlyTree(cleanRel) {
		return http.StatusForbidden, "系统或服务目录受保护"
	}
	if strings.EqualFold(cleanRel, "documents/LegadoBox.sh") {
		return http.StatusForbidden, "入口脚本受保护"
	}
	if !strings.Contains(cleanRel, "/") && isDir && isProtectedTopDir(cleanRel) {
		return http.StatusForbidden, "预设一级目录受保护"
	}
	if legadoRunning && isLegadoDataTree(cleanRel) {
		return http.StatusConflict, "开源阅读运行中，数据目录已锁定"
	}
	return 0, ""
}

func isTextPreviewable(name string, size int64) bool {
	ext := strings.ToLower(path.Ext(name))
	if ext != "" {
		return textPreviewExts[ext]
	}
	if size <= fileNoExtPreviewMax && textPreviewNoExtNames[strings.ToLower(name)] {
		return true
	}
	return false
}

func isLikelyBinarySample(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	limit := len(buf)
	if limit > 8192 {
		limit = 8192
	}
	ctrl := 0
	for _, b := range buf[:limit] {
		if b == 0 {
			return true
		}
		if b < 0x20 && b != '\n' && b != '\r' && b != '\t' && b != '\f' && b != '\b' && b != 0x1b {
			ctrl++
		}
	}
	return ctrl*20 > limit // > 5% control bytes
}

type textPreviewResult struct {
	Mode       string
	Truncated  bool
	ShownBytes int
	LineCount  int
	Content    string
}

func readTextPreview(absPath string, mode string, maxBytes int64) (textPreviewResult, error) {
	if mode == "" {
		mode = "head"
	}
	if mode != "head" && mode != "tail" {
		return textPreviewResult{}, errors.New("无效的预览模式，仅支持 head 或 tail")
	}
	if maxBytes <= 0 {
		maxBytes = filePreviewMaxBytes
	}

	f, err := os.Open(absPath)
	if err != nil {
		return textPreviewResult{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return textPreviewResult{}, err
	}
	if info.IsDir() {
		return textPreviewResult{}, errors.New("不能预览文件夹")
	}

	size := info.Size()
	if size == 0 {
		return textPreviewResult{Mode: mode}, nil
	}

	truncated := size > maxBytes
	var raw []byte
	if mode == "tail" && truncated {
		offset := size - maxBytes
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return textPreviewResult{}, err
		}
		raw, err = io.ReadAll(io.LimitReader(f, maxBytes))
		if err != nil {
			return textPreviewResult{}, err
		}
		// Align past any leading UTF-8 continuation bytes.
		trimStart := 0
		for trimStart < len(raw) && trimStart < 3 && (raw[trimStart]&0xC0) == 0x80 {
			trimStart++
		}
		raw = raw[trimStart:]
		// Jump to the next newline so tail preview begins cleanly on a line boundary.
		if nl := indexByteLimited(raw, '\n', 4096); nl >= 0 && nl+1 < len(raw) {
			raw = raw[nl+1:]
		}
	} else {
		readLimit := maxBytes
		if !truncated {
			readLimit = size
		}
		raw, err = io.ReadAll(io.LimitReader(f, readLimit))
		if err != nil {
			return textPreviewResult{}, err
		}
		if truncated {
			raw = trimIncompleteTrailingUTF8(raw)
		}
	}

	if isLikelyBinarySample(raw) {
		return textPreviewResult{}, errors.New("二进制文件不支持预览")
	}

	content := strings.ToValidUTF8(string(raw), "\uFFFD")
	lineCount := 0
	if len(content) > 0 {
		trimmed := strings.TrimSuffix(content, "\n")
		lineCount = strings.Count(trimmed, "\n") + 1
	}

	return textPreviewResult{
		Mode:       mode,
		Truncated:  truncated,
		ShownBytes: len(raw),
		LineCount:  lineCount,
		Content:    content,
	}, nil
}

func indexByteLimited(b []byte, target byte, limit int) int {
	if limit > len(b) {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if b[i] == target {
			return i
		}
	}
	return -1
}

func trimIncompleteTrailingUTF8(b []byte) []byte {
	n := len(b)
	if n == 0 {
		return b
	}
	// Check up to the last 3 bytes for an incomplete multi-byte rune sequence.
	start := n - 3
	if start < 0 {
		start = 0
	}
	for i := n - 1; i >= start; i-- {
		if (b[i] & 0xC0) != 0x80 {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			break
		}
	}
	return b
}

func (a *App) maybeInvalidateStatusForRel(cleanRel string) {
	top := strings.ToLower(firstPathSegment(cleanRel))
	switch top {
	case "documents", "fonts", "wallpapers", "kindle-legado":
		a.invalidateStatusCache()
	}
}

func copyStreamToFileAllowEmpty(src io.Reader, dstPath string, onTouch func()) (int64, error) {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败: %w", err)
	}

	buf := make([]byte, 64*1024)
	var total int64
	lastTouch := time.Now()
	for {
		nr, rerr := src.Read(buf)
		if nr > 0 {
			nw, werr := out.Write(buf[:nr])
			if nw > 0 {
				total += int64(nw)
			}
			if werr != nil {
				_ = out.Close()
				return total, fmt.Errorf("写入文件失败: %w", werr)
			}
			if nw != nr {
				_ = out.Close()
				return total, fmt.Errorf("写入文件失败: %w", io.ErrShortWrite)
			}
			if onTouch != nil && time.Since(lastTouch) >= fileTouchInterval {
				onTouch()
				lastTouch = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = out.Close()
			return total, fmt.Errorf("读取上传流失败: %w", rerr)
		}
	}
	if err := out.Close(); err != nil {
		return total, fmt.Errorf("写入文件失败: %w", err)
	}
	return total, nil
}

func (a *App) listShortcuts(realRoot string) []FileShortcut {
	out := make([]FileShortcut, 0, len(fileShortcutCandidates))
	for _, name := range fileShortcutCandidates {
		p := filepath.Join(realRoot, name)
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(p); err != nil || !isWithinRealRoot(realRoot, resolved) {
			continue
		}
		out = append(out, FileShortcut{Name: name, Path: name})
	}
	return out
}

func (a *App) handleFilesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}

	cleanRel, absDir, err := resolveSafeFilePath(a.root, r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dirInfo, err := os.Stat(absDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "目录不存在")
		} else {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取目录失败: %v", err))
		}
		return
	}
	if !dirInfo.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "目标路径不是文件夹")
		return
	}

	showHidden := r.URL.Query().Get("showHidden") == "1" || strings.EqualFold(r.URL.Query().Get("showHidden"), "true")
	dirsOnly := r.URL.Query().Get("dirsOnly") == "1" || strings.EqualFold(r.URL.Query().Get("dirsOnly"), "true")

	entries, err := os.ReadDir(absDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取目录失败: %v", err))
		return
	}

	realRoot, _ := filepath.EvalSymlinks(filepath.Clean(a.root))
	legadoRunning := isLegadoRunningFn()
	items := make([]FileListItem, 0, len(entries))
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".upload-") && strings.HasSuffix(name, ".tmp") {
			continue
		}
		hidden := strings.HasPrefix(name, ".")
		if hidden && !showHidden {
			continue
		}
		fullPath := filepath.Join(absDir, name)
		if ent.Type()&os.ModeSymlink != 0 && realRoot != "" {
			if resolved, rerr := filepath.EvalSymlinks(fullPath); rerr != nil || !isWithinRealRoot(realRoot, resolved) {
				continue
			}
		}
		info, err := os.Stat(fullPath)
		if err != nil {
			continue
		}
		isDir := info.IsDir()
		if dirsOnly && !isDir {
			continue
		}
		itemRel := name
		if cleanRel != "" {
			itemRel = cleanRel + "/" + name
		}
		status, reason := fileMutationPolicy(itemRel, isDir, legadoRunning)
		sz := info.Size()
		if isDir {
			sz = 0
		}
		items = append(items, FileListItem{
			Name:          name,
			Path:          itemRel,
			IsDir:         isDir,
			Size:          sz,
			ModTime:       info.ModTime().Unix(),
			Hidden:        hidden,
			Protected:     status != 0,
			ProtectReason: reason,
			Previewable:   !isDir && isTextPreviewable(name, sz),
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		li := strings.ToLower(items[i].Name)
		lj := strings.ToLower(items[j].Name)
		if li != lj {
			return li < lj
		}
		return items[i].Name < items[j].Name
	})

	freeBytes, totalBytes, _ := platformDiskUsage(a.root)
	writeStatus, writeReason := canWriteIntoDir(cleanRel, legadoRunning)
	var shortcuts []FileShortcut
	if realRoot != "" {
		shortcuts = a.listShortcuts(realRoot)
	} else {
		shortcuts = []FileShortcut{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"path":               cleanRel,
		"readOnly":           writeStatus != 0,
		"writeBlockedReason": writeReason,
		"freeBytes":          freeBytes,
		"totalBytes":         totalBytes,
		"legadoRunning":      legadoRunning,
		"shortcuts":          shortcuts,
		"items":              items,
	})
}

func (a *App) handleFilesMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if err := validateFileEntryName(req.Name); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	cleanParent, absParent, err := resolveSafeFilePath(a.root, req.Path)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	parentInfo, err := os.Stat(absParent)
	if err != nil || !parentInfo.IsDir() {
		writeJSONError(w, http.StatusNotFound, "父目录不存在")
		return
	}

	legadoRunning := isLegadoRunningFn()
	if status, reason := canWriteIntoDir(cleanParent, legadoRunning); status != 0 {
		writeJSONError(w, status, reason)
		return
	}

	newRel := req.Name
	if cleanParent != "" {
		newRel = cleanParent + "/" + req.Name
	}
	_, absNew, err := resolveSafeFilePath(a.root, newRel)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := os.Lstat(absNew); err == nil {
		writeJSONError(w, http.StatusConflict, "已存在同名文件或文件夹")
		return
	}
	if err := os.Mkdir(absNew, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("新建文件夹失败: %v", err))
		return
	}

	a.maybeInvalidateStatusForRel(newRel)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"path": newRel,
		"name": req.Name,
	})
}

func (a *App) handleFilesUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	cleanDir, absDir, err := resolveSafeFilePath(a.root, r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dirInfo, err := os.Stat(absDir)
	if err != nil || !dirInfo.IsDir() {
		writeJSONError(w, http.StatusNotFound, "目标目录不存在")
		return
	}

	legadoRunning := isLegadoRunningFn()
	if status, reason := canWriteIntoDir(cleanDir, legadoRunning); status != 0 {
		writeJSONError(w, status, reason)
		return
	}

	rawRel := strings.TrimSpace(r.URL.Query().Get("relPath"))
	if rawRel == "" {
		rawRel = strings.TrimSpace(r.Header.Get("X-Rel-Path"))
	}
	var validSubRel string
	if rawRel != "" {
		rawRel = strings.ReplaceAll(rawRel, "\\", "/")
		validSubRel, err = validateRelUploadSubPath(rawRel)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	var declaredSize int64 = -1
	if rawSz := strings.TrimSpace(r.Header.Get("X-File-Size")); rawSz != "" {
		if v, pErr := strconv.ParseInt(rawSz, 10, 64); pErr == nil && v >= 0 {
			declaredSize = v
		}
	} else if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/") && r.ContentLength >= 0 {
		declaredSize = r.ContentLength
	}
	if declaredSize >= 0 {
		if free, total, uerr := platformDiskUsage(a.root); uerr == nil && total > 0 {
			need := uint64(declaredSize) + fileUploadSpaceReserve
			if free < need {
				writeJSONError(w, http.StatusInsufficientStorage, fmt.Sprintf("Kindle 剩余空间不足（需预留 %s，当前可用 %s）", formatBytes(need), formatBytes(free)))
				return
			}
		}
	}

	// Stream body to a staging temp file in absDir first, then move to final target.
	tmpPath := filepath.Join(absDir, fmt.Sprintf(".upload-%d.tmp", time.Now().UnixNano()))
	origName, written, err := a.streamAnyFileUpload(r, tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if validSubRel == "" {
		base := sanitizeUploadFilename(origName)
		if err := validateFileEntryName(base); err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		validSubRel = base
	}

	targetRel := validSubRel
	if cleanDir != "" {
		targetRel = cleanDir + "/" + validSubRel
	}
	targetRel, dstPath, err := resolveSafeFilePath(a.root, targetRel)
	if err != nil {
		_ = os.Remove(tmpPath)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if status, reason := canWriteIntoDir(targetRel, legadoRunning); status != 0 {
		_ = os.Remove(tmpPath)
		writeJSONError(w, status, reason)
		return
	}
	if existing, lerr := os.Lstat(dstPath); lerr == nil {
		if existing.IsDir() {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusConflict, "目标位置已存在同名文件夹")
			return
		}
		if status, reason := fileMutationPolicy(targetRel, false, legadoRunning); status != 0 {
			_ = os.Remove(tmpPath)
			writeJSONError(w, status, reason)
			return
		}
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		_ = os.Remove(tmpPath)
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建子目录失败: %v", err))
		return
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存文件失败: %v", err))
		return
	}

	a.maybeInvalidateStatusForRel(targetRel)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"path": targetRel,
		"name": path.Base(targetRel),
		"size": written,
	})
}

func (a *App) streamAnyFileUpload(r *http.Request, dstPath string) (string, int64, error) {
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", 0, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", 0, fmt.Errorf("读取上传表单失败: %w", err)
			}
			fn := part.FileName()
			if fn == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			if fn == "" {
				fn = r.Header.Get("X-Filename")
			}
			if fn == "" {
				fn = r.URL.Query().Get("filename")
			}
			n, copyErr := copyStreamToFileAllowEmpty(part, dstPath, a.touchActivity)
			_ = part.Close()
			if copyErr != nil {
				return "", 0, copyErr
			}
			return fn, n, nil
		}
		return "", 0, errors.New("未找到上传的文件字段")
	}

	fn := r.Header.Get("X-Filename")
	if fn == "" {
		fn = r.URL.Query().Get("filename")
	}
	n, copyErr := copyStreamToFileAllowEmpty(r.Body, dstPath, a.touchActivity)
	if copyErr != nil {
		return "", 0, copyErr
	}
	return fn, n, nil
}

func (a *App) handleFilesDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	cleanRel, absPath, err := resolveSafeFilePath(a.root, r.URL.Query().Get("path"))
	if err != nil || cleanRel == "" {
		writeJSONError(w, http.StatusBadRequest, "无效的文件路径")
		return
	}
	info, err := os.Stat(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "文件不存在")
		} else {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取文件失败: %v", err))
		}
		return
	}
	if info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "不支持直接下载文件夹")
		return
	}

	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, absPath)
}

func (a *App) handleFilesPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}

	cleanRel, absPath, err := resolveSafeFilePath(a.root, r.URL.Query().Get("path"))
	if err != nil || cleanRel == "" {
		writeJSONError(w, http.StatusBadRequest, "无效的文件路径")
		return
	}
	info, err := os.Stat(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "文件不存在")
		} else {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取文件失败: %v", err))
		}
		return
	}
	if info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "不支持预览文件夹")
		return
	}
	if !isTextPreviewable(info.Name(), info.Size()) {
		writeJSONError(w, http.StatusBadRequest, "当前文件格式不支持文本预览")
		return
	}

	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "head"
	}
	res, err := readTextPreview(absPath, mode, filePreviewMaxBytes)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"path":       cleanRel,
		"name":       info.Name(),
		"size":       info.Size(),
		"modTime":    info.ModTime().Unix(),
		"mode":       res.Mode,
		"truncated":  res.Truncated,
		"shownBytes": res.ShownBytes,
		"lineCount":  res.LineCount,
		"content":    res.Content,
	})
}

func (a *App) handleFilesRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Path    string `json:"path"`
		NewName string `json:"newName"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if err := validateFileEntryName(req.NewName); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	cleanRel, absPath, err := resolveSafeFilePath(a.root, req.Path)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cleanRel == "" {
		writeJSONError(w, http.StatusForbidden, "禁止重命名根目录")
		return
	}
	info, err := os.Lstat(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "文件或文件夹不存在")
		} else {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("检查路径失败: %v", err))
		}
		return
	}

	legadoRunning := isLegadoRunningFn()
	if status, reason := fileMutationPolicy(cleanRel, info.IsDir(), legadoRunning); status != 0 {
		writeJSONError(w, status, reason)
		return
	}

	oldName := info.Name()
	if req.NewName == oldName {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"path": cleanRel,
			"name": oldName,
		})
		return
	}

	parentRel := path.Dir(cleanRel)
	if parentRel == "." {
		parentRel = ""
	}
	dstRel := req.NewName
	if parentRel != "" {
		dstRel = parentRel + "/" + req.NewName
	}
	if status, reason := fileMutationPolicy(dstRel, info.IsDir(), legadoRunning); status != 0 {
		writeJSONError(w, status, reason)
		return
	}

	parentAbs := filepath.Dir(absPath)
	dstAbs := filepath.Join(parentAbs, req.NewName)

	caseOnlyChange := strings.EqualFold(oldName, req.NewName)
	if dstInfo, derr := os.Lstat(dstAbs); derr == nil {
		if !caseOnlyChange || !os.SameFile(info, dstInfo) {
			writeJSONError(w, http.StatusConflict, "目标名称已存在")
			return
		}
	}

	if caseOnlyChange {
		tmpAbs := filepath.Join(parentAbs, fmt.Sprintf(".rename-%d-%s", time.Now().UnixNano(), oldName))
		if err := os.Rename(absPath, tmpAbs); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("重命名失败: %v", err))
			return
		}
		if err := os.Rename(tmpAbs, dstAbs); err != nil {
			_ = os.Rename(tmpAbs, absPath)
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("重命名失败: %v", err))
			return
		}
	} else {
		if err := os.Rename(absPath, dstAbs); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("重命名失败: %v", err))
			return
		}
	}

	a.maybeInvalidateStatusForRel(cleanRel)
	a.maybeInvalidateStatusForRel(dstRel)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"path": dstRel,
		"name": req.NewName,
	})
}

func (a *App) handleFilesMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Paths     []string `json:"paths"`
		TargetDir string   `json:"targetDir"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请选择要移动的项目")
		return
	}

	targetRel, targetAbs, err := resolveSafeFilePath(a.root, req.TargetDir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	targetInfo, err := os.Stat(targetAbs)
	if err != nil || !targetInfo.IsDir() {
		writeJSONError(w, http.StatusNotFound, "目标文件夹不存在")
		return
	}

	legadoRunning := isLegadoRunningFn()
	if status, reason := canWriteIntoDir(targetRel, legadoRunning); status != 0 {
		writeJSONError(w, status, reason)
		return
	}

	seen := make(map[string]bool, len(req.Paths))
	moved := 0
	errs := make([]FileOpError, 0)
	firstStatus := 0
	recordErr := func(p string, status int, msg string) {
		if firstStatus == 0 {
			firstStatus = status
		}
		errs = append(errs, FileOpError{Path: p, Error: msg})
	}

	for _, rawP := range req.Paths {
		srcRel, srcAbs, rerr := resolveSafeFilePath(a.root, rawP)
		if rerr != nil {
			recordErr(rawP, http.StatusBadRequest, rerr.Error())
			continue
		}
		if seen[srcRel] {
			continue
		}
		seen[srcRel] = true

		if srcRel == "" {
			recordErr(rawP, http.StatusForbidden, "禁止移动根目录")
			continue
		}
		srcInfo, serr := os.Lstat(srcAbs)
		if serr != nil {
			if errors.Is(serr, os.ErrNotExist) {
				recordErr(srcRel, http.StatusNotFound, "文件或文件夹不存在")
			} else {
				recordErr(srcRel, http.StatusInternalServerError, serr.Error())
			}
			continue
		}
		if status, reason := fileMutationPolicy(srcRel, srcInfo.IsDir(), legadoRunning); status != 0 {
			recordErr(srcRel, status, reason)
			continue
		}
		parentRel := path.Dir(srcRel)
		if parentRel == "." {
			parentRel = ""
		}
		if parentRel == targetRel {
			recordErr(srcRel, http.StatusBadRequest, "已在目标目录中")
			continue
		}
		if srcInfo.IsDir() && (targetRel == srcRel || strings.HasPrefix(targetRel, srcRel+"/")) {
			recordErr(srcRel, http.StatusBadRequest, "不能将文件夹移动到自身或子目录中")
			continue
		}

		dstRel := srcInfo.Name()
		if targetRel != "" {
			dstRel = targetRel + "/" + srcInfo.Name()
		}
		if status, reason := fileMutationPolicy(dstRel, srcInfo.IsDir(), legadoRunning); status != 0 {
			recordErr(srcRel, status, reason)
			continue
		}

		dstAbs := filepath.Join(targetAbs, srcInfo.Name())
		if _, derr := os.Lstat(dstAbs); derr == nil {
			recordErr(srcRel, http.StatusConflict, "目标目录已存在同名项")
			continue
		}
		if err := os.Rename(srcAbs, dstAbs); err != nil {
			recordErr(srcRel, http.StatusInternalServerError, fmt.Sprintf("移动失败: %v", err))
			continue
		}

		moved++
		a.maybeInvalidateStatusForRel(srcRel)
		a.maybeInvalidateStatusForRel(dstRel)
	}

	if moved == 0 && len(errs) > 0 {
		if firstStatus == 0 {
			firstStatus = http.StatusBadRequest
		}
		writeJSON(w, firstStatus, map[string]any{
			"ok":     false,
			"error":  errs[0].Error,
			"moved":  0,
			"failed": len(errs),
			"errors": errs,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"moved":  moved,
		"failed": len(errs),
		"errors": errs,
	})
}

func (a *App) handleFilesDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请选择要删除的项目")
		return
	}

	legadoRunning := isLegadoRunningFn()
	seen := make(map[string]bool, len(req.Paths))
	deleted := 0
	errs := make([]FileOpError, 0)
	firstStatus := 0
	recordErr := func(p string, status int, msg string) {
		if firstStatus == 0 {
			firstStatus = status
		}
		errs = append(errs, FileOpError{Path: p, Error: msg})
	}

	for _, rawP := range req.Paths {
		cleanRel, absPath, rerr := resolveSafeFilePath(a.root, rawP)
		if rerr != nil {
			recordErr(rawP, http.StatusBadRequest, rerr.Error())
			continue
		}
		if seen[cleanRel] {
			continue
		}
		seen[cleanRel] = true

		info, lerr := os.Lstat(absPath)
		if lerr != nil {
			if errors.Is(lerr, os.ErrNotExist) {
				recordErr(cleanRel, http.StatusNotFound, "文件或文件夹不存在")
			} else {
				recordErr(cleanRel, http.StatusInternalServerError, lerr.Error())
			}
			continue
		}
		if status, reason := fileMutationPolicy(cleanRel, info.IsDir(), legadoRunning); status != 0 {
			recordErr(cleanRel, status, reason)
			continue
		}

		if err := os.RemoveAll(absPath); err != nil {
			recordErr(cleanRel, http.StatusInternalServerError, fmt.Sprintf("删除失败: %v", err))
			continue
		}
		deleted++
		a.maybeInvalidateStatusForRel(cleanRel)
	}

	if deleted == 0 && len(errs) > 0 {
		if firstStatus == 0 {
			firstStatus = http.StatusBadRequest
		}
		writeJSON(w, firstStatus, map[string]any{
			"ok":      false,
			"error":   errs[0].Error,
			"deleted": 0,
			"failed":  len(errs),
			"errors":  errs,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"deleted": deleted,
		"failed":  len(errs),
		"errors":  errs,
	})
}
