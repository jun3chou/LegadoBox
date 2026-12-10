package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type ZLibDownloadTask struct {
	TaskID        string `json:"taskId"`
	BookID        string `json:"bookId"`
	Title         string `json:"title"`
	State         string `json:"state"` // downloading | importing | done | error | cancelled
	Written       int64  `json:"written"`
	Total         int64  `json:"total"`
	Percent       int    `json:"percent"`
	FileName      string `json:"fileName,omitempty"`
	PendingImport bool   `json:"pendingImport,omitempty"`
	Message       string `json:"message,omitempty"`
	UpdatedAt     int64  `json:"updatedAt"`
}

func (a *App) getZLibConfig() ZLibConfig {
	a.zlibMu.Lock()
	defer a.zlibMu.Unlock()
	return loadZLibConfig(a.root)
}

func (a *App) updateZLibConfig(mutator func(cfg *ZLibConfig) error) (ZLibConfig, error) {
	a.zlibMu.Lock()
	defer a.zlibMu.Unlock()
	cfg := loadZLibConfig(a.root)
	if err := mutator(&cfg); err != nil {
		return cfg, err
	}
	if err := saveZLibConfig(a.root, cfg); err != nil {
		return cfg, err
	}
	return cloneZLibConfig(cfg), nil
}

func (a *App) snapshotZLibTask() *ZLibDownloadTask {
	a.zlibTaskMu.Lock()
	defer a.zlibTaskMu.Unlock()
	if a.zlibTask == nil {
		return nil
	}
	cp := *a.zlibTask
	return &cp
}

func (a *App) handleZLibStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	cfg := a.getZLibConfig()
	if r.URL.Query().Get("refresh") == "1" && strings.TrimSpace(cfg.RemixUserID) != "" && strings.TrimSpace(cfg.RemixUserKey) != "" && len(cfg.Domains) > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		prof, err := fetchZLibProfile(ctx, orderedZLibDomains(cfg), cfg.ProxyURL, cfg.RemixUserID, cfg.RemixUserKey)
		cancel()
		if err == nil {
			updated, saveErr := a.updateZLibConfig(func(c *ZLibConfig) error {
				q := prof.Quota
				c.LastQuota = &q
				if prof.AccountLabel != "" {
					c.AccountLabel = prof.AccountLabel
				}
				if prof.ActiveDomain != "" {
					c.ActiveDomain = prof.ActiveDomain
				}
				return nil
			})
			if saveErr == nil {
				cfg = updated
			}
		}
	}
	writeJSON(w, http.StatusOK, buildZLibPublicStatus(cfg))
}

func (a *App) handleZLibProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		Domains  []string `json:"domains"`
		ProxyURL string   `json:"proxyUrl"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	proxyURL, err := validateZLibProxyURL(req.ProxyURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	rawDomains := make([]string, 0, maxZLibDomains)
	for _, d := range req.Domains {
		trimmed := strings.TrimSpace(d)
		if trimmed == "" {
			continue
		}
		rawDomains = append(rawDomains, trimmed)
		if len(rawDomains) > maxZLibDomains {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("服务地址最多配置 %d 个", maxZLibDomains))
			return
		}
	}
	if len(rawDomains) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请填写至少一个服务地址")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	results := probeZLibDomains(ctx, rawDomains, proxyURL)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"results": results,
	})
}

func (a *App) handleZLibLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		Mode         string   `json:"mode"`
		Email        string   `json:"email"`
		Password     string   `json:"password"`
		CookieText   string   `json:"cookieText"`
		RemixUserID  string   `json:"remixUserId"`
		RemixUserKey string   `json:"remixUserKey"`
		Domains      []string `json:"domains"`
		ProxyURL     string   `json:"proxyUrl"`
		ShowCover    bool     `json:"showCover"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	domains, err := normalizeZLibDomains(req.Domains)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(domains) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请填写至少一个 https:// 服务地址")
		return
	}
	proxyURL, err := validateZLibProxyURL(req.ProxyURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	var userID, userKey, activeDomain string
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "password"
	}
	switch mode {
	case "password":
		userID, userKey, activeDomain, err = loginZLibPassword(ctx, domains, proxyURL, req.Email, req.Password)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	case "cookie":
		userID, userKey, err = parseZLibCookieInput(req.CookieText, req.RemixUserID, req.RemixUserKey)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		activeDomain = domains[0]
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的登录方式")
		return
	}

	checkOrder := append([]string{activeDomain}, domains...)
	dedupOrder, _ := normalizeZLibDomains(checkOrder)
	prof, err := fetchZLibProfile(ctx, dedupOrder, proxyURL, userID, userKey)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	label := prof.AccountLabel
	if label == "" && req.Email != "" {
		label = maskZLibAccount(req.Email, "", userID)
	}
	if prof.ActiveDomain != "" {
		activeDomain = prof.ActiveDomain
	}

	saved, err := a.updateZLibConfig(func(c *ZLibConfig) error {
		c.Domains = domains
		c.ActiveDomain = activeDomain
		c.ProxyURL = proxyURL
		c.ShowCover = req.ShowCover
		c.RemixUserID = userID
		c.RemixUserKey = userKey
		c.AccountLabel = label
		q := prof.Quota
		c.LastQuota = &q
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": buildZLibPublicStatus(saved),
	})
}

func (a *App) handleZLibConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		Domains   []string `json:"domains"`
		ProxyURL  string   `json:"proxyUrl"`
		ShowCover bool     `json:"showCover"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	domains, err := normalizeZLibDomains(req.Domains)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(domains) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请保留至少一个服务地址")
		return
	}
	proxyURL, err := validateZLibProxyURL(req.ProxyURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	cur := a.getZLibConfig()
	var refreshedProf *ZLibProfileResult
	if strings.TrimSpace(cur.RemixUserID) != "" && strings.TrimSpace(cur.RemixUserKey) != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		prof, profErr := fetchZLibProfile(ctx, domains, proxyURL, cur.RemixUserID, cur.RemixUserKey)
		cancel()
		if profErr == nil {
			refreshedProf = &prof
		}
	}

	saved, err := a.updateZLibConfig(func(c *ZLibConfig) error {
		c.Domains = domains
		c.ProxyURL = proxyURL
		c.ShowCover = req.ShowCover
		if refreshedProf != nil {
			q := refreshedProf.Quota
			c.LastQuota = &q
			if refreshedProf.AccountLabel != "" {
				c.AccountLabel = refreshedProf.AccountLabel
			}
			if refreshedProf.ActiveDomain != "" {
				c.ActiveDomain = refreshedProf.ActiveDomain
			}
		} else if !containsStringFold(domains, c.ActiveDomain) {
			c.ActiveDomain = domains[0]
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": buildZLibPublicStatus(saved),
	})
}

func (a *App) handleZLibLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	saved, err := a.updateZLibConfig(func(c *ZLibConfig) error {
		c.RemixUserID = ""
		c.RemixUserKey = ""
		c.AccountLabel = ""
		c.LastQuota = nil
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": buildZLibPublicStatus(saved),
	})
}

func (a *App) readLocalShelfHashSet() map[string]bool {
	shelf := ReadLegadoShelf(a.root)
	set := make(map[string]bool, len(shelf))
	for _, b := range shelf {
		if strings.HasPrefix(b.BookURL, "local://") {
			if h := strings.TrimSpace(strings.TrimPrefix(b.BookURL, "local://")); h != "" {
				set[strings.ToLower(h)] = true
			}
		}
	}
	return set
}

func (a *App) annotateZLibBooksOnShelf(cfg ZLibConfig, books []ZLibBook) {
	if len(cfg.DownloadedBooks) == 0 || len(books) == 0 {
		return
	}
	shelfHashes := a.readLocalShelfHashSet()
	for i := range books {
		if h := strings.TrimSpace(cfg.DownloadedBooks[books[i].ID]); h != "" && shelfHashes[strings.ToLower(h)] {
			books[i].OnShelf = true
		}
	}
}

func (a *App) handleZLibSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		Query string `json:"query"`
		Ext   string `json:"ext"`
		Page  int    `json:"page"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	cfg := a.getZLibConfig()
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	res, err := searchZLibBooks(ctx, cfg, req.Query, req.Ext, req.Page)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if res.ActiveDomain != "" && !strings.EqualFold(res.ActiveDomain, cfg.ActiveDomain) {
		_, _ = a.updateZLibConfig(func(c *ZLibConfig) error {
			if containsStringFold(c.Domains, res.ActiveDomain) {
				c.ActiveDomain = res.ActiveDomain
			}
			return nil
		})
	}
	a.annotateZLibBooksOnShelf(cfg, res.Books)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"books":      res.Books,
		"page":       res.Page,
		"totalPages": res.TotalPages,
	})
}

func (a *App) handleZLibDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		ID   string `json:"id"`
		Hash string `json:"hash"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	bookID := strings.TrimSpace(req.ID)
	bookHash := strings.TrimSpace(req.Hash)
	if bookID == "" || bookHash == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍标识")
		return
	}
	cfg := a.getZLibConfig()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	detail, activeDomain, err := fetchZLibBookDetail(ctx, cfg, bookID, bookHash)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if activeDomain != "" && !strings.EqualFold(activeDomain, cfg.ActiveDomain) {
		_, _ = a.updateZLibConfig(func(c *ZLibConfig) error {
			if containsStringFold(c.Domains, activeDomain) {
				c.ActiveDomain = activeDomain
			}
			return nil
		})
	}
	if h := strings.TrimSpace(cfg.DownloadedBooks[detail.ID]); h != "" && a.readLocalShelfHashSet()[strings.ToLower(h)] {
		detail.OnShelf = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"book": detail,
	})
}

func (a *App) handleZLibDownloaded(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	page := 1
	if p, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("page"))); err == nil && p > 0 {
		page = p
	}
	limit := 10
	if l, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit"))); err == nil && l > 0 {
		if l > 20 {
			l = 20
		}
		limit = l
	}

	cfg := a.getZLibConfig()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	res, err := fetchZLibDownloadedBooks(ctx, cfg, page, limit)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if res.ActiveDomain != "" && !strings.EqualFold(res.ActiveDomain, cfg.ActiveDomain) {
		_, _ = a.updateZLibConfig(func(c *ZLibConfig) error {
			if containsStringFold(c.Domains, res.ActiveDomain) {
				c.ActiveDomain = res.ActiveDomain
			}
			return nil
		})
	}
	a.annotateZLibBooksOnShelf(cfg, res.Books)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"books":      res.Books,
		"page":       res.Page,
		"totalPages": res.TotalPages,
	})
}

func (a *App) handleZLibDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		ID    string `json:"id"`
		Hash  string `json:"hash"`
		Title string `json:"title"`
		Ext   string `json:"ext"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	bookID := strings.TrimSpace(req.ID)
	bookHash := strings.TrimSpace(req.Hash)
	if bookID == "" || bookHash == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍标识")
		return
	}
	cfg := a.getZLibConfig()
	if len(cfg.Domains) == 0 || strings.TrimSpace(cfg.RemixUserID) == "" || strings.TrimSpace(cfg.RemixUserKey) == "" {
		writeJSONError(w, http.StatusBadRequest, "请先配置并登录 Z-Library")
		return
	}
	if h := strings.TrimSpace(cfg.DownloadedBooks[bookID]); h != "" && a.readLocalShelfHashSet()[strings.ToLower(h)] {
		writeJSONError(w, http.StatusConflict, "该书已在书架中，无需重复下载")
		return
	}

	taskID := fmt.Sprintf("zlib-%d", time.Now().UnixNano())
	dlCtx, cancel := context.WithCancel(context.Background())
	a.zlibTaskMu.Lock()
	if a.zlibTask != nil && (a.zlibTask.State == "downloading" || a.zlibTask.State == "importing") {
		a.zlibTaskMu.Unlock()
		cancel()
		writeJSONError(w, http.StatusConflict, "已有书籍正在下载中，请稍候")
		return
	}
	task := &ZLibDownloadTask{
		TaskID:    taskID,
		BookID:    bookID,
		Title:     strings.TrimSpace(req.Title),
		State:     "downloading",
		Message:   "正在准备下载…",
		UpdatedAt: time.Now().UnixMilli(),
	}
	a.zlibTask = task
	a.zlibTaskCancel = cancel
	a.zlibTaskMu.Unlock()

	go a.runZLibDownloadTask(dlCtx, cancel, taskID, cfg, bookID, bookHash, strings.TrimSpace(req.Title), strings.TrimSpace(req.Ext))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"taskId": taskID,
		"task":   a.snapshotZLibTask(),
	})
}

func (a *App) handleZLibDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		TaskID string `json:"taskId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	reqID := strings.TrimSpace(req.TaskID)

	a.zlibTaskMu.Lock()
	t := a.zlibTask
	if t == nil || (reqID != "" && t.TaskID != reqID) {
		var snap *ZLibDownloadTask
		if t != nil {
			cp := *t
			snap = &cp
		}
		a.zlibTaskMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"cancelled": false,
			"task":      snap,
		})
		return
	}
	if t.State == "importing" {
		a.zlibTaskMu.Unlock()
		writeJSONError(w, http.StatusConflict, "已下载完成，正在加入书架，无法取消")
		return
	}
	if t.State != "downloading" {
		cp := *t
		a.zlibTaskMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"cancelled": false,
			"task":      &cp,
		})
		return
	}
	t.State = "cancelled"
	t.Message = "已取消下载"
	t.UpdatedAt = time.Now().UnixMilli()
	cancel := a.zlibTaskCancel
	a.zlibTaskCancel = nil
	snap := *t
	a.zlibTaskMu.Unlock()

	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"cancelled": true,
		"task":      &snap,
	})
}

func (a *App) runZLibDownloadTask(dlCtx context.Context, cancel context.CancelFunc, taskID string, cfg ZLibConfig, bookID, bookHash, titleHint, extHint string) {
	defer func() {
		cancel()
		a.zlibTaskMu.Lock()
		if a.zlibTask != nil && a.zlibTask.TaskID == taskID {
			a.zlibTaskCancel = nil
		}
		a.zlibTaskMu.Unlock()
	}()

	updateTask := func(fn func(t *ZLibDownloadTask)) {
		a.zlibTaskMu.Lock()
		defer a.zlibTaskMu.Unlock()
		if a.zlibTask == nil || a.zlibTask.TaskID != taskID || a.zlibTask.State == "cancelled" {
			return
		}
		fn(a.zlibTask)
		a.zlibTask.UpdatedAt = time.Now().UnixMilli()
	}

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	lastPct := -1
	dstPath, written, hitDomain, err := downloadZLibBookToDir(
		dlCtx,
		cfg,
		bookID,
		bookHash,
		titleHint,
		extHint,
		inboxDir,
		func(cur, total int64) {
			pct := 0
			if total > 0 {
				pct = int((cur * 100) / total)
				if pct > 99 {
					pct = 99
				}
			}
			if pct != lastPct {
				lastPct = pct
				updateTask(func(t *ZLibDownloadTask) {
					t.Written = cur
					t.Total = total
					t.Percent = pct
					if pct > 0 {
						t.Message = fmt.Sprintf("下载中 %d%%", pct)
					} else {
						t.Message = fmt.Sprintf("下载中 %s", formatBytesCompact(cur))
					}
				})
			}
		},
	)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(dlCtx.Err(), context.Canceled) {
			updateTask(func(t *ZLibDownloadTask) {
				t.State = "cancelled"
				t.Message = "已取消下载"
			})
			return
		}
		updateTask(func(t *ZLibDownloadTask) {
			t.State = "error"
			t.Message = err.Error()
		})
		return
	}

	a.zlibTaskMu.Lock()
	cancelledNow := dlCtx.Err() != nil || (a.zlibTask != nil && a.zlibTask.TaskID == taskID && a.zlibTask.State == "cancelled")
	if a.zlibTask != nil && a.zlibTask.TaskID == taskID {
		if cancelledNow {
			a.zlibTask.State = "cancelled"
			a.zlibTask.Message = "已取消下载"
			a.zlibTask.UpdatedAt = time.Now().UnixMilli()
		}
		a.zlibTaskCancel = nil
	}
	a.zlibTaskMu.Unlock()
	if cancelledNow {
		_ = os.Remove(dstPath)
		return
	}

	fileName := filepath.Base(dstPath)
	fileHash, hashErr := sha256FileHex(dstPath)
	_, _ = a.updateZLibConfig(func(c *ZLibConfig) error {
		if hitDomain != "" && containsStringFold(c.Domains, hitDomain) {
			c.ActiveDomain = hitDomain
		}
		if hashErr == nil && fileHash != "" && bookID != "" {
			if c.DownloadedBooks == nil {
				c.DownloadedBooks = make(map[string]string)
			}
			c.DownloadedBooks[bookID] = strings.ToLower(fileHash)
		}
		if c.LastQuota != nil && c.LastQuota.Known {
			c.LastQuota.Used++
			if c.LastQuota.Remaining > 0 {
				c.LastQuota.Remaining--
			}
			c.LastQuota.UpdatedAt = time.Now().Unix()
		}
		return nil
	})
	a.invalidateStatusCache()

	runningBeforeImport := isLegadoRunningFn()
	updateTask(func(t *ZLibDownloadTask) {
		t.State = "importing"
		t.Written = written
		t.Total = written
		t.Percent = 100
		t.FileName = fileName
		t.Message = "正在导入开源阅读书架…"
	})

	imp := a.runAutoImport()
	a.invalidateStatusCache()

	if imp.AutoImported && imp.FailedCount == 0 {
		msg := "已加入书架"
		if runningBeforeImport || isLegadoRunningFn() {
			msg = "已加入书架，进退任意书籍即可刷新书架"
		}
		updateTask(func(t *ZLibDownloadTask) {
			t.State = "done"
			t.PendingImport = false
			t.Message = msg
		})
		return
	}

	msg := strings.TrimSpace(imp.FallbackReason)
	if msg == "" {
		msg = strings.TrimSpace(imp.Detail)
	}
	if msg == "" {
		msg = "已下载至待导入书箱"
	}
	updateTask(func(t *ZLibDownloadTask) {
		t.State = "done"
		t.PendingImport = true
		t.Message = msg
	})
}

func (a *App) handleZLibDownloadStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	task := a.snapshotZLibTask()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if task == nil || (id != "" && task.TaskID != id) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"task": nil,
		})
		return
	}
	cfg := a.getZLibConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"task":  task,
		"quota": buildZLibPublicStatus(cfg).Quota,
	})
}

func (a *App) handleZLibCover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cfg := a.getZLibConfig()
	if !cfg.ShowCover {
		http.NotFound(w, r)
		return
	}
	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawURL == "" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	data, ct, err := fetchZLibCoverBytes(ctx, cfg, rawURL)
	if err != nil {
		log.Printf("zlib cover fetch failed: %v", err)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}
