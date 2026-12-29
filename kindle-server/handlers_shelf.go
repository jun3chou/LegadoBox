package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (a *App) booksDirForTarget(target string) (string, error) {
	switch target {
	case "", "legado":
		return filepath.Join(a.root, "kindle-legado", "inbox", "books"), nil
	case "documents":
		return filepath.Join(a.root, "documents"), nil
	default:
		return "", errors.New("无效的 target 参数，仅支持 legado 或 documents")
	}
}

func (a *App) handleBooks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		dir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if target == "legado" {
			a.maybeCleanupImportedInboxBooks()
		}
		items := listBooksInDir(dir, target == "documents")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"target": target,
			"items":  items,
		})
	case http.MethodPost:
		a.touchActivity()
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		destDir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建目标目录失败: %v", err))
			return
		}
		if target == "legado" {
			declaredName := sanitizeUploadFilename(r.Header.Get("X-Filename"))
			if declaredName == "" {
				declaredName = sanitizeUploadFilename(r.URL.Query().Get("filename"))
			}
			var declaredSize int64
			if rawSz := strings.TrimSpace(r.Header.Get("X-File-Size")); rawSz != "" {
				if v, pErr := strconv.ParseInt(rawSz, 10, 64); pErr == nil && v > 0 {
					declaredSize = v
				}
			} else if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/") && r.ContentLength > 0 {
				declaredSize = r.ContentLength
			}
			if declaredName != "" && declaredSize > 0 {
				if status, msg := validateBookUploadBudget(a.root, declaredName, declaredSize); status != 0 {
					writeJSONError(w, status, msg)
					return
				}
			}
		}
		tmpPath := filepath.Join(destDir, fmt.Sprintf(".upload-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmpPath)
		if err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safeName := sanitizeUploadFilename(origName)
		if safeName == "" {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, "无法识别上传的文件名")
			return
		}
		if target == "legado" {
			if status, msg := validateBookUploadBudget(a.root, safeName, written); status != 0 {
				_ = os.Remove(tmpPath)
				writeJSONError(w, status, msg)
				return
			}
		}
		dstPath := filepath.Join(destDir, safeName)
		if err := os.Rename(tmpPath, dstPath); err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存文件失败: %v", err))
			return
		}
		resp := map[string]any{
			"ok":       true,
			"target":   target,
			"fileName": safeName,
			"size":     written,
			"path":     filepath.ToSlash(dstPath),
		}
		if target == "legado" && r.URL.Query().Get("autoImport") != "0" {
			imp := a.runAutoImport()
			resp["autoImported"] = imp.AutoImported
			resp["importedCount"] = imp.ImportedCount
			resp["unchangedCount"] = imp.UnchangedCount
			resp["failedCount"] = imp.FailedCount
			if imp.FallbackCode != "" {
				resp["fallbackCode"] = imp.FallbackCode
			}
			if imp.FallbackReason != "" {
				resp["fallbackReason"] = imp.FallbackReason
			}
			if imp.Detail != "" {
				resp["importDetail"] = imp.Detail
			}
			if len(imp.Items) > 0 {
				resp["importItems"] = imp.Items
			}
		}
		a.invalidateStatusCache()
		a.notifySyncLifecycle()
		writeJSON(w, http.StatusOK, resp)
	case http.MethodDelete:
		a.touchActivity()
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		dir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		if name == "" || (target == "documents" && strings.HasSuffix(strings.ToLower(name), ".sh")) {
			writeJSONError(w, http.StatusBadRequest, "无效或受保护的文件名")
			return
		}
		p := filepath.Join(dir, name)
		if !fileExists(p) {
			writeJSONError(w, http.StatusNotFound, "文件不存在")
			return
		}
		if err := os.Remove(p); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("删除失败: %v", err))
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleBookDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	target := r.URL.Query().Get("target")
	if target == "" {
		target = "legado"
	}
	dir, err := a.booksDirForTarget(target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "无效的文件名")
		return
	}
	p := filepath.Join(dir, name)
	if !fileExists(p) {
		writeJSONError(w, http.StatusNotFound, "文件不存在")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeFile(w, r, p)
}

func (a *App) handleBooksImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	imp := a.runAutoImport()
	a.invalidateStatusCache()
	inboxCount := len(listBooksInDir(filepath.Join(a.root, "kindle-legado", "inbox", "books"), false))
	shelfCount := len(ReadLegadoShelf(a.root))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"autoImported":    imp.AutoImported,
		"importedCount":   imp.ImportedCount,
		"unchangedCount":  imp.UnchangedCount,
		"failedCount":     imp.FailedCount,
		"fallbackCode":    imp.FallbackCode,
		"fallbackReason":  imp.FallbackReason,
		"detail":          imp.Detail,
		"items":           imp.Items,
		"shelfCount":      shelfCount,
		"inboxBooksCount": inboxCount,
	})
}

func (a *App) handleShelf(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.maybeCleanupImportedInboxBooks()
		var items []ShelfBook
		var groups []ShelfGroup
		if r.URL.Query().Get("live") == "1" {
			items, groups = ReadLegadoShelfLive(r.Context(), a.root)
		} else {
			items, groups = shelfForDisplay(a.root)
		}
		if r.URL.Query().Get("reader") == "1" {
			for i := range items {
				b := &items[i]
				if b.IsLocal && b.HasLocalFile && !b.PageMode {
					dir, path, _ := readerFile(a.root, b.BookURL)
					b.ReaderVersion = readerVersion(dir, path)
					if b.ReaderVersion != "" {
						progress := readReaderProgressState(a.root, b.ID, b.BookURL)
						b.ReaderProgress = &progress
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"total":       len(items),
			"items":       items,
			"bagDevice":   a.getDeviceID(),
			"bagColors":   visibleShelfColors(a.root, groups),
			"groups":      groups,
			"shelfOrder":  readShelfOrderModeDisk(a.root),
			"supports040": isLegadoAtLeast(a.root, 0, 4, 0) || len(groups) > 0,
			"supports060": isLegadoAtLeast(a.root, 0, 6, 0),
			"supports070": isLegadoAtLeast(a.root, 0, 7, 0),
		})
	case http.MethodPatch:
		if !a.beginShelfAction(w) {
			return
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		var req struct {
			Expected *rawShelfEntry `json:"expected"`
			ID       string         `json:"id"`
			Name     string         `json:"name"`
			Author   *string        `json:"author"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		var fields editFields
		updated, err := updateShelfMeta(a.root, req.ID, req.Name, req.Author, &fields, req.Expected, a)
		if err != nil {
			var we *workerOpError
			if errors.As(err, &we) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"book":        updated,
			"syncWarning": a.noteShelfEdit(updated.ID, fields),
		})
	case http.MethodDelete:
		a.touchActivity()
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		id := strings.TrimSpace(r.URL.Query().Get("id"))
		purgeParam := strings.TrimSpace(r.URL.Query().Get("purge"))
		purge := purgeParam == "1" || strings.EqualFold(purgeParam, "true")
		delLocalParam := strings.TrimSpace(r.URL.Query().Get("deleteLocal"))
		deleteLocal := delLocalParam == "1" || strings.EqualFold(delLocalParam, "true")
		if _, err := removeShelfBooksWithOptions(r.Context(), a.root, []string{id}, purge, deleteLocal); err != nil {
			var wErr *workerOpError
			if errors.As(err, &wErr) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"id":           id,
			"purged":       purge,
			"deletedLocal": deleteLocal,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET、PATCH 或 DELETE")
	}
}

func (a *App) handleShelfCover(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		name := sanitizeUploadFilename(r.URL.Query().Get("file"))
		if name == "" {
			http.NotFound(w, r)
			return
		}
		if path := nativeCoverPath(a.root, name); path != "" {
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, path)
			return
		}
		if hash, ok := parseEpubCoverFilename(name); ok {
			if data, ct, etag, found := readEpubOriginalCoverBytes(a.root, hash); found {
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Content-Type", ct)
				w.Header().Set("ETag", etag)
				w.Header().Set("Cache-Control", "public, max-age=86400")
				if etagMatches(r.Header.Get("If-None-Match"), etag) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				_, _ = w.Write(data)
				return
			}
			if fb := epubFallbackCachedCoverPath(a.root, hash); fb != "" {
				w.Header().Set("Cache-Control", "public, max-age=3600")
				http.ServeFile(w, r, fb)
				return
			}
			http.NotFound(w, r)
			return
		}
		p := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", name)
		if !fileExists(p) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeFile(w, r, p)
	case http.MethodPost:
		if !a.beginShelfAction(w) {
			return
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		id := strings.TrimSpace(r.URL.Query().Get("id"))
		ctx, err := a.shelfContext(r.Context(), "set_shelf_cover", id)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		native := ReadLegadoVersion(a.root) == "0.7.1" && isValidLegadoBookID(id)
		if !native && isLegadoRunningFn() {
			writeJSONError(w, 409, "无法校验封面目标")
			return
		}
		limit := int64(10 << 20)
		if native {
			limit = nativeCoverLimit
		}
		origName, imgData, err := readUploadBytesWithName(r, limit)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		var updated ShelfBook
		if native {
			if len(imgData) == 0 {
				writeJSONError(w, 400, "请选择封面图片")
				return
			}
			if err = setNativeCover(ctx, a.root, id, imgData); err != nil {
				writeWorkerOpError(w, err)
				return
			}
			for _, book := range ReadLegadoShelf(a.root) {
				if book.ID == id {
					updated = book
					overlayCustomCover(a.root, &updated)
					break
				}
			}
			if updated.ID == "" {
				writeJSONError(w, 409, "书架已变化，请刷新后重试")
				return
			}
		} else {
			updated, err = UpdateShelfBookCover(a.root, id, origName, imgData)
		}
		if err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"book":        updated,
			"syncWarning": a.noteShelfEdit(updated.ID, editFields{cover: true}),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleShelfDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	p, dlName, ok := findShelfBookDownload(a.root, id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "未找到该书的本地文件")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": dlName}))
	http.ServeFile(w, r, p)
}

func (a *App) handleShelfAnnotations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	res, err := ReadBookAnnotations(a.root, id)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusBadRequest
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err.Error())
		return
	}

	safeTitle := sanitizeUploadFilename(res.Book.Name)
	if safeTitle == "" {
		safeTitle = sanitizeUploadFilename(res.Book.ID)
	}
	if safeTitle == "" {
		safeTitle = "book"
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "md", "markdown":
		md := FormatAnnotationsMarkdown(res)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeTitle + "-标注笔记.md"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, md)
	case "json":
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeTitle + "-标注笔记.json"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, res)
	}
}

func (a *App) handleAllAnnotations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("format")) != "" {
		a.touchActivity()
	}

	var bookIDs []string
	if rawIDs := strings.TrimSpace(r.URL.Query().Get("ids")); rawIDs != "" {
		for _, part := range strings.Split(rawIDs, ",") {
			if t := strings.TrimSpace(part); t != "" {
				bookIDs = append(bookIDs, t)
			}
		}
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	style := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("style")))
	switch format {
	case "md", "markdown":
		md, count := FormatAllShelfAnnotationsMarkdown(a.root, bookIDs)
		if count == 0 {
			writeJSONError(w, http.StatusNotFound, "暂无可导出的标注或笔记")
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "全书架阅读笔记.md"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, md)
	case "zip":
		obsidian := style == "obsidian"
		var buf bytes.Buffer
		count, err := WriteAnnotationsZip(&buf, a.root, bookIDs, obsidian)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if count == 0 {
			writeJSONError(w, http.StatusNotFound, "暂无可导出的标注或笔记")
			return
		}
		zipName := "全书架阅读笔记.zip"
		if obsidian {
			zipName = "Obsidian-阅读笔记.zip"
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": zipName}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	default:
		res := ReadAllShelfAnnotations(a.root)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, res)
	}
}

func (a *App) handleShelfBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
		Style  string   `json:"style"`
		Purge  bool     `json:"purge"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	cleanIDs := make([]string, 0, len(req.IDs))
	seen := make(map[string]bool, len(req.IDs))
	for _, raw := range req.IDs {
		id := strings.TrimSpace(raw)
		if id != "" && !seen[id] {
			seen[id] = true
			cleanIDs = append(cleanIDs, id)
		}
	}
	if len(cleanIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请先选择至少一本书籍")
		return
	}
	if len(cleanIDs) > 200 {
		writeJSONError(w, http.StatusBadRequest, "单次最多操作 200 本书籍")
		return
	}

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "sync-info":
		if !a.opMu.TryLock() {
			writeJSONError(w, 409, "后台正忙，请稍后重试")
			return
		}
		defer a.opMu.Unlock()
		ctx, guardErr := a.shelfContext(r.Context(), "sync-info", "")
		if guardErr != nil {
			writeWorkerOpError(w, guardErr)
			return
		}
		n, err := a.recordEdits(ctx, cleanIDs, editFields{name: true, author: true, cover: true}, true)
		if err != nil {
			var we *workerOpError
			if errors.As(err, &we) {
				writeWorkerOpError(w, err)
				return
			}
			if errors.Is(err, ErrShelfConflict) {
				writeJSONError(w, 409, err.Error())
				return
			}
			writeJSONError(w, 400, "未能补同步，请检查书籍和封面后重试："+err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "queued": n})
	case "delete-local":
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		deleted, err := removeShelfBooksWithOptions(r.Context(), a.root, cleanIDs, false, true)
		if deleted > 0 {
			a.invalidateStatusCache()
		}
		if err != nil {
			var wErr *workerOpError
			if errors.As(err, &wErr) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"deleted":      deleted,
			"deletedLocal": true,
		})
	case "delete":
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		deleted, err := removeShelfBooks(r.Context(), a.root, cleanIDs, req.Purge)
		if err != nil {
			var wErr *workerOpError
			if errors.As(err, &wErr) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"deleted": deleted,
			"purged":  req.Purge,
		})
	case "exportannotations":
		obsidian := strings.EqualFold(strings.TrimSpace(req.Style), "obsidian")
		var buf bytes.Buffer
		count, err := WriteAnnotationsZip(&buf, a.root, cleanIDs, obsidian)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if count == 0 {
			writeJSONError(w, http.StatusNotFound, "所选书籍暂无书签、划线或笔记")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "书架笔记批量导出.zip"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	case "exportbooks":
		type bookFileItem struct {
			path string
			name string
		}
		var files []bookFileItem
		for _, id := range cleanIDs {
			p, dlName, ok := findShelfBookDownload(a.root, id)
			if ok {
				files = append(files, bookFileItem{path: p, name: dlName})
			}
		}
		if len(files) == 0 {
			writeJSONError(w, http.StatusBadRequest, "所选书籍中没有可导出的本地图书文件")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "书架书籍批量导出.zip"}))
		w.Header().Set("Cache-Control", "no-store")

		zw := zip.NewWriter(w)
		usedNames := make(map[string]int, len(files))
		for _, item := range files {
			entryName := item.name
			lower := strings.ToLower(entryName)
			if n := usedNames[lower]; n > 0 {
				ext := filepath.Ext(entryName)
				stem := strings.TrimSuffix(entryName, ext)
				entryName = fmt.Sprintf("%s-%d%s", stem, n+1, ext)
			}
			usedNames[lower]++
			f, err := os.Open(item.path)
			if err != nil {
				continue
			}
			fw, err := zw.Create(entryName)
			if err != nil {
				_ = f.Close()
				break
			}
			_, _ = io.Copy(fw, f)
			_ = f.Close()
		}
		_ = zw.Close()
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的批量操作")
	}
}

func (a *App) handleShelfFinished(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		ID       string   `json:"id"`
		IDs      []string `json:"ids"`
		Finished bool     `json:"finished"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	rawIDs := req.IDs
	if len(rawIDs) == 0 && strings.TrimSpace(req.ID) != "" {
		rawIDs = []string{req.ID}
	}
	cleanIDs := make([]string, 0, len(rawIDs))
	seen := make(map[string]bool, len(rawIDs))
	for _, raw := range rawIDs {
		id := strings.TrimSpace(raw)
		if id != "" && !seen[id] {
			seen[id] = true
			cleanIDs = append(cleanIDs, id)
		}
	}
	if len(cleanIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请先选择至少一本书籍")
		return
	}
	if len(cleanIDs) > 200 {
		writeJSONError(w, http.StatusBadRequest, "单次最多操作 200 本书籍")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再修改已读完状态",
		})
		return
	}
	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	updated, err := SetShelfBooksFinished(a.root, cleanIDs, req.Finished)
	if err != nil {
		status := http.StatusInternalServerError
		code := ""
		switch {
		case errors.Is(err, ErrShelfConflict):
			status = http.StatusConflict
			if isLegadoRunningFn() {
				code = "legado_running"
			}
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusBadRequest
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		if code != "" {
			writeJSON(w, status, map[string]any{
				"ok":    false,
				"code":  code,
				"error": publicShelfMessage(err.Error()),
			})
			return
		}
		writeJSONError(w, status, err.Error())
		return
	}

	a.invalidateStatusCache()
	a.receiptAutoMu.Lock()
	a.receiptStateSig = ""
	a.receiptAutoMu.Unlock()
	a.notifyReceiptWatch()

	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"updated":  updated,
		"finished": req.Finished,
		"items":    items,
		"groups":   groups,
	})
}

func (a *App) handleWebDavConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg := ReadLegadoWebDavFullConfig(a.root, a.port)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"config":     cfg,
			"readerDual": 1,
		})
	case http.MethodPost:
		a.touchActivity()
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		var req SaveLegadoWebDavRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		previous := ReadRawExternalWebDav(a.root, a.port)
		wasEnabled := previous != nil && ReadLegadoWebDavSyncContent(a.root).Library
		if err := SaveLegadoWebDavFullConfig(a.root, req); err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		cfg := ReadLegadoWebDavFullConfig(a.root, a.port)
		if !cfg.MatchesBox && a.isLanSyncEnabled() {
			_, _ = a.updateBoxConfig(func(cfgBox *BoxConfig) error {
				cfgBox.LanSyncEnabled = false
				return nil
			})
		}
		response := map[string]any{"ok": true, "config": cfg}
		if !req.OnlyAndroidProgress && cfg.Configured && !cfg.MatchesBox && cfg.SyncContent.Library {
			current := ReadRawExternalWebDav(a.root, a.port)
			if current != nil && (!wasEnabled || previous.URL != current.URL || previous.Username != current.Username || previous.Password != current.Password) {
				if err := a.backfillPhoneHistory(r.Context(), current); err != nil {
					response["historyPending"] = true
				}
			}
		}
		writeJSON(w, http.StatusOK, response)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

var storeZipExts = map[string]bool{
	".epub": true, ".zip": true, ".jpg": true, ".jpeg": true, ".png": true,
	".webp": true, ".gif": true, ".gz": true, ".xz": true, ".7z": true,
	".pdf": true, ".azw3": true, ".mobi": true,
	".cbz": true, ".fbz": true, ".docx": true,
}

func legadoBookLimits(filename string) (maxBytes int64, spaceMultiplier int64, known bool) {
	return legadoBookLimitsForVersion(false, filename)
}

func legadoBookLimitsForRoot(root, filename string) (maxBytes int64, spaceMultiplier int64, known bool) {
	return legadoBookLimitsForVersion(isLegadoAtLeast(root, 0, 7, 0), filename)
}

func legadoBookLimitsForVersion(is070Plus bool, filename string) (maxBytes int64, spaceMultiplier int64, known bool) {
	lower := strings.ToLower(strings.TrimSpace(filename))
	if strings.HasSuffix(lower, ".fb2.zip") {
		return 16 << 20, 3, true
	}
	switch filepath.Ext(lower) {
	case ".epub", ".pdf", ".cbz":
		return (4 << 30) - 1, 2, true
	case ".mobi", ".azw3":
		if is070Plus {
			return 512 << 20, 3, true
		}
		return 32 << 20, 3, true
	case ".txt":
		if is070Plus {
			return 256 << 20, 3, true
		}
		return 16 << 20, 3, true
	case ".fb2", ".fbz", ".html", ".htm", ".docx", ".rtf":
		return 16 << 20, 3, true
	default:
		return 0, 0, false
	}
}

func validateBookUploadBudget(root, filename string, size int64) (int, string) {
	is070 := isLegadoAtLeast(root, 0, 7, 0)
	maxBytes, spaceMult, known := legadoBookLimitsForVersion(is070, filename)
	if !known {
		return http.StatusBadRequest, fmt.Sprintf("「%s」格式暂不被开源阅读支持", filename)
	}
	if size > maxBytes {
		verTag := "0.3.0+"
		if is070 {
			verTag = "0.7.0+"
		}
		return http.StatusBadRequest, fmt.Sprintf("「%s」超过开源阅读 %s 单文件上限（当前 %s，上限 %s）", filename, verTag, formatBytes(uint64(size)), formatBytes(uint64(maxBytes)))
	}
	if free, _, err := platformDiskUsage(root); err == nil && free > 0 {
		required := uint64(size)*uint64(spaceMult) + (16 << 20)
		if free < required {
			return http.StatusInsufficientStorage, fmt.Sprintf("Kindle 剩余空间不足（导入「%s」至少需 %s，当前可用 %s）", filename, formatBytes(required), formatBytes(free))
		}
	}
	return 0, ""
}

func listBooksInDir(dir string, filterDocuments bool) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FileEntry{}
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		lower := strings.ToLower(name)
		if filterDocuments && (strings.HasSuffix(lower, ".sh") || strings.HasSuffix(lower, ".tgz") || strings.HasSuffix(lower, ".sdr")) {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func listFilesWithExt(dir string, allowedExt map[string]bool, builtins map[string]bool) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FileEntry{}
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if len(allowedExt) > 0 && !allowedExt[ext] {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
			Builtin: builtins != nil && builtins[name],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return !out[i].Builtin
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func streamUploadToFile(r *http.Request, dstPath string) (string, int64, error) {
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
			n, copyErr := copyStreamToFile(part, dstPath)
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
	n, copyErr := copyStreamToFile(r.Body, dstPath)
	if copyErr != nil {
		return "", 0, copyErr
	}
	return fn, n, nil
}

func copyStreamToFile(src io.Reader, dstPath string) (int64, error) {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败: %w", err)
	}
	buf := make([]byte, 256*1024)
	n, err := io.CopyBuffer(out, src, buf)
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("写入文件失败: %w", err)
	}
	if n == 0 {
		return 0, errors.New("上传的文件为空")
	}
	return n, nil
}

func readUploadBytes(r *http.Request, maxBytes int64) ([]byte, error) {
	_, data, err := readUploadBytesWithName(r, maxBytes)
	return data, err
}

func readUploadBytesWithName(r *http.Request, maxBytes int64) (string, []byte, error) {
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", nil, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", nil, fmt.Errorf("读取表单失败: %w", err)
			}
			if part.FileName() == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			fn := part.FileName()
			if fn == "" {
				fn = r.Header.Get("X-Filename")
			}
			data, readErr := io.ReadAll(io.LimitReader(part, maxBytes+1))
			_ = part.Close()
			if readErr != nil {
				return "", nil, readErr
			}
			if int64(len(data)) > maxBytes {
				return "", nil, errors.New("上传内容过大")
			}
			return fn, data, nil
		}
		return "", nil, errors.New("未找到上传的文件")
	}

	fn := r.Header.Get("X-Filename")
	if fn == "" {
		fn = r.URL.Query().Get("filename")
	}
	data, readErr := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if readErr != nil {
		return "", nil, readErr
	}
	if int64(len(data)) > maxBytes {
		return "", nil, errors.New("上传内容过大")
	}
	return fn, data, nil
}

func sanitizeUploadFilename(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || base == "/" {
		return ""
	}
	clean := strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == 0 {
			return -1
		}
		return r
	}, base)
	return strings.TrimSpace(clean)
}
