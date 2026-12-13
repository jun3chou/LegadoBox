package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type KmoeDownloadItemState struct {
	Key           string  `json:"key,omitempty"`
	BookID        string  `json:"bookId"`
	BookTitle     string  `json:"bookTitle,omitempty"`
	VolID         string  `json:"volId"`
	VolName       string  `json:"volName"`
	Format        string  `json:"format"`
	SizeMB        float64 `json:"sizeMb,omitempty"`
	State         string  `json:"state"` // queued | downloading | importing | done | error | cancelled
	Written       int64   `json:"written"`
	Total         int64   `json:"total"`
	Percent       int     `json:"percent"`
	FileName      string  `json:"fileName,omitempty"`
	PendingImport bool    `json:"pendingImport,omitempty"`
	Message       string  `json:"message,omitempty"`
}

type KmoeDownloadTask struct {
	TaskID      string                  `json:"taskId"`
	BookKey     string                  `json:"bookKey,omitempty"`
	BookID      string                  `json:"bookId,omitempty"`
	BookTitle   string                  `json:"bookTitle,omitempty"`
	State       string                  `json:"state"` // running | done | error | cancelled
	CurrentIdx  int                     `json:"currentIdx"`
	TotalCount  int                     `json:"totalCount"`
	DoneCount   int                     `json:"doneCount"`
	FailedCount int                     `json:"failedCount"`
	Message     string                  `json:"message,omitempty"`
	Items       []KmoeDownloadItemState `json:"items"`
	UpdatedAt   int64                   `json:"updatedAt"`
}

func (a *App) getKmoeConfig() KmoeConfig {
	a.kmoeMu.Lock()
	defer a.kmoeMu.Unlock()
	return loadKmoeConfig(a.root)
}

func (a *App) updateKmoeConfig(mutator func(cfg *KmoeConfig) error) (KmoeConfig, error) {
	a.kmoeMu.Lock()
	defer a.kmoeMu.Unlock()
	cfg := loadKmoeConfig(a.root)
	if err := mutator(&cfg); err != nil {
		return cfg, err
	}
	if err := saveKmoeConfig(a.root, cfg); err != nil {
		return cfg, err
	}
	return cloneKmoeConfig(cfg), nil
}

func (a *App) kmoeFreeDiskBytes() uint64 {
	if free, _, err := platformDiskUsage(a.root); err == nil {
		return free
	}
	return 0
}

func (a *App) kmoeCookieCallback() func(map[string]string) {
	return func(jar map[string]string) {
		if len(jar) == 0 {
			return
		}
		_, _ = a.updateKmoeConfig(func(c *KmoeConfig) error {
			c.Cookies = cloneCookieMap(jar)
			return nil
		})
	}
}

func (a *App) kmoeThrottleCallback() func(string) KmoeThrottleState {
	return func(host string) KmoeThrottleState {
		var st KmoeThrottleState
		_, _ = a.updateKmoeConfig(func(c *KmoeConfig) error {
			st = nextKmoeThrottleState(c.Throttle, host)
			c.Throttle = &st
			return nil
		})
		return st
	}
}

func (a *App) snapshotKmoeTask() *KmoeDownloadTask {
	a.kmoeTaskMu.Lock()
	defer a.kmoeTaskMu.Unlock()
	if a.kmoeTask == nil {
		return nil
	}
	cp := *a.kmoeTask
	if len(a.kmoeTask.Items) > 0 {
		cp.Items = make([]KmoeDownloadItemState, len(a.kmoeTask.Items))
		copy(cp.Items, a.kmoeTask.Items)
	}
	return &cp
}

func (a *App) handleKmoeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	cfg := a.getKmoeConfig()
	if r.URL.Query().Get("refresh") == "1" && len(cfg.Cookies) > 0 && len(cfg.Domains) > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		acct, hitDomain, err := fetchKmoeAccount(ctx, cfg, a.kmoeCookieCallback(), a.kmoeThrottleCallback())
		cancel()
		if err == nil {
			updated, saveErr := a.updateKmoeConfig(func(c *KmoeConfig) error {
				c.Account = cloneKmoeAccountInfo(&acct)
				if acct.Nickname != "" {
					c.AccountLabel = acct.Nickname
				}
				if hitDomain != "" && containsStringFold(c.Domains, hitDomain) {
					c.ActiveDomain = hitDomain
				}
				if c.Throttle != nil && c.Throttle.Until <= time.Now().UnixMilli() {
					c.Throttle = nil
				}
				return nil
			})
			if saveErr == nil {
				cfg = updated
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, buildKmoePublicStatus(cfg, a.kmoeFreeDiskBytes()))
}

func (a *App) handleKmoeProbe(w http.ResponseWriter, r *http.Request) {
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
	rawDomains := make([]string, 0, maxKmoeDomains)
	for _, d := range req.Domains {
		trimmed := strings.TrimSpace(d)
		if trimmed == "" {
			continue
		}
		rawDomains = append(rawDomains, trimmed)
		if len(rawDomains) > maxKmoeDomains {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("服务地址最多配置 %d 个", maxKmoeDomains))
			return
		}
	}
	if len(rawDomains) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请至少填写一个 Kmoe 服务地址")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	results := make([]KmoeProbeResult, len(rawDomains))
	for i, d := range rawDomains {
		results[i] = probeKmoeDomain(ctx, d, proxyURL)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (a *App) handleKmoeLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		Mode         string   `json:"mode"` // password | cookie
		Email        string   `json:"email"`
		Password     string   `json:"password"`
		CookieText   string   `json:"cookieText"`
		Domains      []string `json:"domains"`
		ProxyURL     string   `json:"proxyUrl"`
		ShowCover    *bool    `json:"showCover"`
		PreferFormat string   `json:"preferFormat"`
		UseVIPLine   *bool    `json:"useVipLine"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	domains, err := normalizeKmoeDomains(req.Domains)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(domains) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请至少填写一个 Kmoe 服务地址")
		return
	}
	proxyURL, err := validateZLibProxyURL(req.ProxyURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		if strings.TrimSpace(req.CookieText) != "" {
			mode = "cookie"
		} else {
			mode = "password"
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	var (
		hitDomain string
		jar       map[string]string
		acct      KmoeAccountInfo
		acctLabel string
	)

	switch mode {
	case "password":
		email := strings.TrimSpace(req.Email)
		if email == "" || req.Password == "" {
			writeJSONError(w, http.StatusBadRequest, "请输入 Kmoe 邮箱和密码")
			return
		}
		hitDomain, jar, acct, err = loginKmoeWithPassword(ctx, domains, proxyURL, email, req.Password)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		acctLabel = acct.Nickname
		if acctLabel == "" {
			acctLabel = maskZLibAccount(email, "", "")
		}
	case "cookie":
		jar, err = parseKmoeCookieInput(req.CookieText)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		tmpCfg := KmoeConfig{
			Domains:  domains,
			ProxyURL: proxyURL,
			Cookies:  jar,
		}
		acct, hitDomain, err = fetchKmoeAccount(ctx, tmpCfg, func(next map[string]string) {
			jar = cloneCookieMap(next)
		}, a.kmoeThrottleCallback())
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "凭证校验失败: "+err.Error())
			return
		}
		acctLabel = acct.Nickname
		if acctLabel == "" {
			acctLabel = "Kmoe 用户"
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的登录方式")
		return
	}

	saved, err := a.updateKmoeConfig(func(c *KmoeConfig) error {
		c.Domains = domains
		c.ActiveDomain = hitDomain
		c.ProxyURL = proxyURL
		if req.ShowCover != nil {
			c.ShowCover = *req.ShowCover
		}
		if strings.TrimSpace(req.PreferFormat) != "" {
			c.PreferFormat = normalizeKmoeFormat(req.PreferFormat)
		}
		if req.UseVIPLine != nil {
			c.UseVIPLine = *req.UseVIPLine
		}
		c.Cookies = cloneCookieMap(jar)
		c.AccountLabel = acctLabel
		c.Account = cloneKmoeAccountInfo(&acct)
		c.Throttle = nil
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": buildKmoePublicStatus(saved, a.kmoeFreeDiskBytes()),
	})
}

func (a *App) handleKmoeConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		Domains      []string `json:"domains"`
		ProxyURL     string   `json:"proxyUrl"`
		ShowCover    *bool    `json:"showCover"`
		PreferFormat *string  `json:"preferFormat"`
		UseVIPLine   *bool    `json:"useVipLine"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	domains, err := normalizeKmoeDomains(req.Domains)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	proxyURL, err := validateZLibProxyURL(req.ProxyURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	saved, err := a.updateKmoeConfig(func(c *KmoeConfig) error {
		if len(domains) == 0 && len(c.Cookies) > 0 {
			return errors.New("已登录状态下至少保留一个服务地址")
		}
		c.Domains = domains
		if !containsStringFold(domains, c.ActiveDomain) {
			c.ActiveDomain = ""
		}
		c.ProxyURL = proxyURL
		if req.ShowCover != nil {
			c.ShowCover = *req.ShowCover
		}
		if req.PreferFormat != nil {
			c.PreferFormat = normalizeKmoeFormat(*req.PreferFormat)
		}
		if req.UseVIPLine != nil {
			c.UseVIPLine = *req.UseVIPLine
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": buildKmoePublicStatus(saved, a.kmoeFreeDiskBytes()),
	})
}

func (a *App) handleKmoeLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	a.kmoeTaskMu.Lock()
	if a.kmoeTaskCancel != nil {
		a.kmoeTaskCancel()
	}
	a.kmoeTask = nil
	a.kmoeTaskCancel = nil
	a.kmoeTaskMu.Unlock()

	saved, err := a.updateKmoeConfig(func(c *KmoeConfig) error {
		c.Cookies = nil
		c.AccountLabel = ""
		c.Account = nil
		c.ActiveDomain = ""
		c.Throttle = nil
		c.UseVIPLine = false
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": buildKmoePublicStatus(saved, a.kmoeFreeDiskBytes()),
	})
}

func (a *App) handleKmoeSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSONError(w, http.StatusBadRequest, "请输入搜索关键词")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	cfg := a.getKmoeConfig()
	if len(cfg.Cookies) == 0 || len(cfg.Domains) == 0 {
		writeJSONError(w, http.StatusPreconditionRequired, "请先配置并登录 Kmoe")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()
	res, err := searchKmoeComics(ctx, cfg, q, page, a.kmoeCookieCallback(), a.kmoeThrottleCallback())
	if err != nil {
		code := kmoeErrCode(err)
		statusCode := http.StatusBadGateway
		if code == "auth_required" {
			statusCode = http.StatusBadRequest
		} else if code == "rate_limited" {
			statusCode = http.StatusTooManyRequests
		}
		writeJSONError(w, statusCode, err.Error())
		return
	}

	if res.ActiveDomain != "" && res.ActiveDomain != cfg.ActiveDomain && containsStringFold(cfg.Domains, res.ActiveDomain) {
		_, _ = a.updateKmoeConfig(func(c *KmoeConfig) error {
			c.ActiveDomain = res.ActiveDomain
			return nil
		})
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleKmoeComic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if !kmoeComicKeyRe.MatchString(key) {
		writeJSONError(w, http.StatusBadRequest, "漫画标识无效")
		return
	}
	cfg := a.getKmoeConfig()
	if len(cfg.Cookies) == 0 || len(cfg.Domains) == 0 {
		writeJSONError(w, http.StatusPreconditionRequired, "请先配置并登录 Kmoe")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()
	detail, err := fetchKmoeComicAndVolumes(ctx, cfg, key, a.kmoeCookieCallback(), a.kmoeThrottleCallback())
	if err != nil {
		code := kmoeErrCode(err)
		statusCode := http.StatusBadGateway
		switch code {
		case "auth_required":
			statusCode = http.StatusBadRequest
		case "rate_limited":
			statusCode = http.StatusTooManyRequests
		case "not_found", "content_blocked":
			statusCode = http.StatusNotFound
		}
		writeJSONError(w, statusCode, err.Error())
		return
	}

	if len(cfg.DownloadedVols) > 0 {
		shelfHashes := a.readLocalShelfHashSet()
		kindleMobiDir := filepath.Join(a.root, "documents", "Kmoe")
		for i := range detail.Volumes {
			v := &detail.Volumes[i]
			if h := strings.TrimSpace(cfg.DownloadedVols[kmoeDownloadedVolKey(detail.BookID, v.ID, "epub")]); h != "" {
				v.DownloadedEpub = true
				if shelfHashes[strings.ToLower(h)] {
					v.OnShelfEpub = true
				}
			}
			if val := strings.TrimSpace(cfg.DownloadedVols[kmoeDownloadedVolKey(detail.BookID, v.ID, "mobi")]); val != "" {
				v.DownloadedMobi = true
				if strings.HasPrefix(val, "kindle:") {
					name := filepath.Base(strings.TrimPrefix(val, "kindle:"))
					if name != "" && name != "." && fileExists(filepath.Join(kindleMobiDir, name)) {
						v.OnShelfMobi = true
					}
				} else if shelfHashes[strings.ToLower(val)] {
					v.OnShelfMobi = true
				}
			}
		}
	}
	if detail.ActiveDomain != "" && detail.ActiveDomain != cfg.ActiveDomain && containsStringFold(cfg.Domains, detail.ActiveDomain) {
		_, _ = a.updateKmoeConfig(func(c *KmoeConfig) error {
			c.ActiveDomain = detail.ActiveDomain
			return nil
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"comic":         detail,
		"freeDiskBytes": a.kmoeFreeDiskBytes(),
	})
}

func (a *App) handleKmoeFollowed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	cfg := a.getKmoeConfig()
	if len(cfg.Cookies) == 0 || len(cfg.Domains) == 0 {
		writeJSONError(w, http.StatusPreconditionRequired, "请先配置并登录 Kmoe")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()
	books, hitDomain, err := fetchKmoeFollowed(ctx, cfg, a.kmoeCookieCallback(), a.kmoeThrottleCallback())
	if err != nil {
		code := kmoeErrCode(err)
		statusCode := http.StatusBadGateway
		if code == "auth_required" {
			statusCode = http.StatusBadRequest
		} else if code == "rate_limited" {
			statusCode = http.StatusTooManyRequests
		}
		writeJSONError(w, statusCode, err.Error())
		return
	}
	if hitDomain != "" && hitDomain != cfg.ActiveDomain && containsStringFold(cfg.Domains, hitDomain) {
		_, _ = a.updateKmoeConfig(func(c *KmoeConfig) error {
			c.ActiveDomain = hitDomain
			return nil
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"books":        books,
		"activeDomain": hitDomain,
	})
}

func (a *App) handleKmoeDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Items      []KmoeDownloadItemInput `json:"items"`
		UseVIPLine *bool                   `json:"useVipLine"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	if len(req.Items) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请至少选择一卷漫画")
		return
	}
	if len(req.Items) > 30 {
		writeJSONError(w, http.StatusBadRequest, "单次最多排队下载 30 卷")
		return
	}

	cfg := a.getKmoeConfig()
	if len(cfg.Cookies) == 0 || len(cfg.Domains) == 0 {
		writeJSONError(w, http.StatusPreconditionRequired, "请先配置并登录 Kmoe")
		return
	}
	if err := checkKmoeThrottle(cfg); err != nil {
		writeJSONError(w, http.StatusTooManyRequests, err.Error())
		return
	}

	useVIPLine := cfg.UseVIPLine
	if req.UseVIPLine != nil {
		useVIPLine = *req.UseVIPLine
	}

	states := make([]KmoeDownloadItemState, 0, len(req.Items))
	for _, it := range req.Items {
		bid := strings.TrimSpace(it.BookID)
		vid := strings.TrimSpace(it.VolID)
		if bid == "" || vid == "" {
			writeJSONError(w, http.StatusBadRequest, "分卷参数不完整")
			return
		}
		fmtStr := normalizeKmoeFormat(it.Format)
		states = append(states, KmoeDownloadItemState{
			Key:       strings.TrimSpace(it.Key),
			BookID:    bid,
			BookTitle: strings.TrimSpace(it.BookTitle),
			VolID:     vid,
			VolName:   strings.TrimSpace(it.VolName),
			Format:    fmtStr,
			SizeMB:    it.SizeMB,
			State:     "queued",
			Message:   "排队中",
		})
	}

	taskID := strconv.FormatInt(time.Now().UnixNano(), 36)
	dlCtx, cancel := context.WithCancel(context.Background())

	a.kmoeTaskMu.Lock()
	if a.kmoeTask != nil && a.kmoeTask.State == "running" {
		a.kmoeTaskMu.Unlock()
		cancel()
		writeJSONError(w, http.StatusConflict, "已有 Kmoe 下载队列正在进行，请等待完成或取消")
		return
	}
	task := &KmoeDownloadTask{
		TaskID:     taskID,
		BookKey:    states[0].Key,
		BookID:     states[0].BookID,
		BookTitle:  states[0].BookTitle,
		State:      "running",
		CurrentIdx: 0,
		TotalCount: len(states),
		Items:      states,
		Message:    fmt.Sprintf("准备下载 %d 卷…", len(states)),
		UpdatedAt:  time.Now().UnixMilli(),
	}
	a.kmoeTask = task
	a.kmoeTaskCancel = cancel
	a.kmoeTaskMu.Unlock()

	go a.runKmoeDownloadTask(dlCtx, cancel, taskID, cfg, useVIPLine)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"task": a.snapshotKmoeTask(),
	})
}

func (a *App) runKmoeDownloadTask(dlCtx context.Context, cancel context.CancelFunc, taskID string, cfg KmoeConfig, useVIPLine bool) {
	defer func() {
		cancel()
		a.kmoeTaskMu.Lock()
		if a.kmoeTask != nil && a.kmoeTask.TaskID == taskID {
			a.kmoeTaskCancel = nil
		}
		a.kmoeTaskMu.Unlock()
	}()

	updateTask := func(fn func(t *KmoeDownloadTask)) {
		a.kmoeTaskMu.Lock()
		defer a.kmoeTaskMu.Unlock()
		if a.kmoeTask == nil || a.kmoeTask.TaskID != taskID || a.kmoeTask.State == "cancelled" {
			return
		}
		fn(a.kmoeTask)
		a.kmoeTask.UpdatedAt = time.Now().UnixMilli()
	}

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	kindleMobiDir := filepath.Join(a.root, "documents", "Kmoe")
	snapshot := a.snapshotKmoeTask()
	if snapshot == nil {
		return
	}

	for idx, item := range snapshot.Items {
		if dlCtx.Err() != nil {
			break
		}
		if idx > 0 {
			timer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-dlCtx.Done():
				timer.Stop()
			case <-timer.C:
			}
			if dlCtx.Err() != nil {
				break
			}
		}

		curCfg := a.getKmoeConfig()
		if len(curCfg.Cookies) == 0 {
			curCfg = cfg
		}

		prefix := item.VolName
		if snapshot.TotalCount > 1 {
			prefix = fmt.Sprintf("(%d/%d) %s", idx+1, snapshot.TotalCount, item.VolName)
		}
		updateTask(func(t *KmoeDownloadTask) {
			t.CurrentIdx = idx
			t.Items[idx].State = "downloading"
			t.Items[idx].Message = "获取链接…"
			t.Message = prefix + " · 获取链接…"
		})

		lastPct := -1
		var lastBytes int64
		dlStart := time.Now()
		lastUpdate := time.Time{}
		speedSampleAt := dlStart
		var speedSampleBytes int64
		var lastSpeedBps float64
		dlInput := KmoeDownloadItemInput{
			Key:       item.Key,
			BookID:    item.BookID,
			BookTitle: item.BookTitle,
			VolID:     item.VolID,
			VolName:   item.VolName,
			Format:    item.Format,
			SizeMB:    item.SizeMB,
		}
		destDir := inboxDir
		if item.Format == "mobi" {
			destDir = kindleMobiDir
		}
		dstPath, written, hitDomain, err := downloadKmoeVolumeToDir(
			dlCtx,
			curCfg,
			dlInput,
			useVIPLine,
			destDir,
			a.kmoeFreeDiskBytes(),
			a.kmoeCookieCallback(),
			a.kmoeThrottleCallback(),
			func(stage string) {
				updateTask(func(t *KmoeDownloadTask) {
					t.Items[idx].Message = stage
					t.Message = prefix + " · " + stage
				})
			},
			func(cur, total int64) {
				now := time.Now()
				if cur < lastBytes {
					lastPct = -1
					lastBytes = 0
					dlStart = now
					lastUpdate = time.Time{}
					speedSampleAt = now
					speedSampleBytes = 0
					lastSpeedBps = 0
				}
				pct := 0
				if total > 0 {
					pct = int((cur * 100) / total)
					if pct > 99 {
						pct = 99
					}
				}
				if dt := now.Sub(speedSampleAt).Seconds(); dt >= 0.8 && cur > speedSampleBytes {
					lastSpeedBps = float64(cur-speedSampleBytes) / dt
					speedSampleAt = now
					speedSampleBytes = cur
				} else if lastSpeedBps == 0 && cur > 0 {
					if totalDt := now.Sub(dlStart).Seconds(); totalDt >= 0.3 {
						lastSpeedBps = float64(cur) / totalDt
					}
				}
				firstData := cur > 0 && lastBytes == 0
				if (cur == 0 && lastPct < 0) || firstData || pct != lastPct || cur-lastBytes >= 32*1024 || now.Sub(lastUpdate) >= 500*time.Millisecond {
					lastPct = pct
					lastBytes = cur
					lastUpdate = now
					speedSuffix := formatKmoeSpeedSuffix(lastSpeedBps)
					var progText string
					if cur == 0 {
						progText = "开始传输…"
					} else if total > 0 && pct > 0 {
						progText = fmt.Sprintf("%d%% · %s/%s%s", pct, formatBytesCompact(cur), formatBytesCompact(total), speedSuffix)
					} else if total > 0 {
						progText = fmt.Sprintf("已下 %s/%s%s", formatBytesCompact(cur), formatBytesCompact(total), speedSuffix)
					} else {
						progText = fmt.Sprintf("已下 %s%s", formatBytesCompact(cur), speedSuffix)
					}
					updateTask(func(t *KmoeDownloadTask) {
						t.Items[idx].Written = cur
						t.Items[idx].Total = total
						t.Items[idx].Percent = pct
						t.Items[idx].Message = progText
						t.Message = prefix + " · " + progText
					})
				}
			},
		)

		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(dlCtx.Err(), context.Canceled) {
				updateTask(func(t *KmoeDownloadTask) {
					t.Items[idx].State = "cancelled"
					t.Items[idx].Message = "已取消"
				})
				break
			}
			fatal := kmoeIsFatalQueueError(err)
			updateTask(func(t *KmoeDownloadTask) {
				t.Items[idx].State = "error"
				t.Items[idx].Message = err.Error()
				t.FailedCount++
				if fatal {
					for j := idx + 1; j < len(t.Items); j++ {
						if t.Items[j].State == "queued" {
							t.Items[j].State = "cancelled"
							t.Items[j].Message = "已中止"
						}
					}
				}
			})
			if fatal {
				break
			}
			continue
		}

		// Re-check cancellation right before committing/importing.
		a.kmoeTaskMu.Lock()
		cancelledNow := dlCtx.Err() != nil || (a.kmoeTask != nil && a.kmoeTask.TaskID == taskID && a.kmoeTask.State == "cancelled")
		a.kmoeTaskMu.Unlock()
		if cancelledNow {
			_ = os.Remove(dstPath)
			break
		}

		fileName := filepath.Base(dstPath)
		var fileHash string
		var hashErr error
		if item.Format != "mobi" {
			fileHash, hashErr = sha256FileHex(dstPath)
		}
		usedMB := math.Round((float64(written)/(1024*1024))*10) / 10
		_, _ = a.updateKmoeConfig(func(c *KmoeConfig) error {
			if hitDomain != "" && containsStringFold(c.Domains, hitDomain) {
				c.ActiveDomain = hitDomain
			}
			if item.Format == "mobi" {
				if c.DownloadedVols == nil {
					c.DownloadedVols = make(map[string]string)
				}
				c.DownloadedVols[kmoeDownloadedVolKey(item.BookID, item.VolID, item.Format)] = "kindle:" + fileName
			} else if hashErr == nil && fileHash != "" {
				if c.DownloadedVols == nil {
					c.DownloadedVols = make(map[string]string)
				}
				c.DownloadedVols[kmoeDownloadedVolKey(item.BookID, item.VolID, item.Format)] = strings.ToLower(fileHash)
			}
			if c.Account != nil {
				q := c.Account.FreeQuota
				if useVIPLine && c.Account.VIPQuota != nil && c.Account.VIPQuota.Known {
					q = c.Account.VIPQuota
				}
				if q != nil && q.Known && usedMB > 0 {
					q.UsedMB = math.Round((q.UsedMB+usedMB)*10) / 10
					rem := q.TotalMB - q.UsedMB
					if rem < 0 {
						rem = 0
					}
					q.RemainingMB = math.Round(rem*10) / 10
					q.UpdatedAt = time.Now().Unix()
				}
			}
			return nil
		})
		a.invalidateStatusCache()

		if item.Format == "mobi" {
			log.Printf("[kmoe] download mobi saved directly to Kindle native library: %s", dstPath)
			updateTask(func(t *KmoeDownloadTask) {
				t.Items[idx].State = "done"
				t.Items[idx].Written = written
				t.Items[idx].Total = written
				t.Items[idx].Percent = 100
				t.Items[idx].FileName = fileName
				t.Items[idx].PendingImport = false
				t.Items[idx].Message = "已存入 Kindle（documents/Kmoe）"
				t.DoneCount++
			})
			continue
		}

		runningBeforeImport := isLegadoRunningFn()
		updateTask(func(t *KmoeDownloadTask) {
			t.Items[idx].State = "importing"
			t.Items[idx].Written = written
			t.Items[idx].Total = written
			t.Items[idx].Percent = 100
			t.Items[idx].FileName = fileName
			t.Items[idx].Message = "导入书架…"
			t.Message = fmt.Sprintf("正在入库（%d/%d）%s", idx+1, t.TotalCount, item.VolName)
		})

		imp := a.runAutoImport()
		a.invalidateStatusCache()

		if imp.AutoImported && imp.FailedCount == 0 {
			msg := "已入书架"
			if runningBeforeImport || isLegadoRunningFn() {
				msg = "已入书架（进退任意书刷新）"
			}
			updateTask(func(t *KmoeDownloadTask) {
				t.Items[idx].State = "done"
				t.Items[idx].PendingImport = false
				t.Items[idx].Message = msg
				t.DoneCount++
			})
		} else {
			msg := strings.TrimSpace(imp.FallbackReason)
			if msg == "" {
				msg = strings.TrimSpace(imp.Detail)
			}
			if msg == "" {
				msg = "已保存，待退出开源阅读后自动入库"
			}
			log.Printf("[kmoe] download %s saved at %s, auto-import pending: %s", fileName, dstPath, msg)
			updateTask(func(t *KmoeDownloadTask) {
				t.Items[idx].State = "done"
				t.Items[idx].PendingImport = true
				t.Items[idx].Message = msg
				t.DoneCount++
			})
		}
	}

	a.kmoeTaskMu.Lock()
	defer a.kmoeTaskMu.Unlock()
	if a.kmoeTask == nil || a.kmoeTask.TaskID != taskID {
		return
	}
	if dlCtx.Err() != nil || a.kmoeTask.State == "cancelled" {
		a.kmoeTask.State = "cancelled"
		for i := range a.kmoeTask.Items {
			if a.kmoeTask.Items[i].State == "queued" || a.kmoeTask.Items[i].State == "downloading" {
				a.kmoeTask.Items[i].State = "cancelled"
				a.kmoeTask.Items[i].Message = "已取消"
			}
		}
		a.kmoeTask.Message = fmt.Sprintf("已取消（完成 %d/%d）", a.kmoeTask.DoneCount, a.kmoeTask.TotalCount)
	} else if a.kmoeTask.DoneCount == 0 && a.kmoeTask.FailedCount > 0 {
		a.kmoeTask.State = "error"
		a.kmoeTask.Message = a.kmoeTask.Items[0].Message
		for _, it := range a.kmoeTask.Items {
			if it.State == "error" && it.Message != "" {
				a.kmoeTask.Message = it.Message
				break
			}
		}
	} else {
		a.kmoeTask.State = "done"
		if a.kmoeTask.FailedCount > 0 {
			a.kmoeTask.Message = fmt.Sprintf("完成 %d 卷，失败 %d 卷", a.kmoeTask.DoneCount, a.kmoeTask.FailedCount)
		} else if a.kmoeTask.TotalCount == 1 {
			a.kmoeTask.Message = a.kmoeTask.Items[0].Message
		} else {
			allMobi := true
			for _, it := range a.kmoeTask.Items {
				if it.Format != "mobi" {
					allMobi = false
					break
				}
			}
			if allMobi {
				a.kmoeTask.Message = fmt.Sprintf("已存入 Kindle %d 卷", a.kmoeTask.DoneCount)
			} else {
				a.kmoeTask.Message = fmt.Sprintf("已入书架 %d 卷", a.kmoeTask.DoneCount)
			}
		}
	}
	a.kmoeTask.UpdatedAt = time.Now().UnixMilli()
}

func formatKmoeSpeedSuffix(bps float64) string {
	if bps <= 0 {
		return ""
	}
	if bps >= 1024*1024 {
		return fmt.Sprintf(" · %.1f MB/s", bps/(1024*1024))
	}
	if bps >= 1024 {
		return fmt.Sprintf(" · %.0f KB/s", bps/1024)
	}
	return fmt.Sprintf(" · %.0f B/s", bps)
}

func (a *App) handleKmoeDownloadStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"task": a.snapshotKmoeTask(),
	})
}

func (a *App) handleKmoeDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	a.kmoeTaskMu.Lock()
	if a.kmoeTask == nil {
		a.kmoeTaskMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": nil})
		return
	}
	if a.kmoeTask.State == "running" {
		a.kmoeTask.State = "cancelled"
		a.kmoeTask.Message = "已取消下载"
		a.kmoeTask.UpdatedAt = time.Now().UnixMilli()
		for i := range a.kmoeTask.Items {
			if a.kmoeTask.Items[i].State == "queued" || a.kmoeTask.Items[i].State == "downloading" {
				a.kmoeTask.Items[i].State = "cancelled"
				a.kmoeTask.Items[i].Message = "已取消"
			}
		}
		if a.kmoeTaskCancel != nil {
			a.kmoeTaskCancel()
			a.kmoeTaskCancel = nil
		}
	}
	cp := *a.kmoeTask
	cp.Items = append([]KmoeDownloadItemState(nil), a.kmoeTask.Items...)
	a.kmoeTaskMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"task": &cp,
	})
}

func (a *App) handleKmoeCover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawURL == "" {
		http.NotFound(w, r)
		return
	}
	cfg := a.getKmoeConfig()
	if !cfg.ShowCover {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	data, ct, err := fetchKmoeCover(ctx, cfg, rawURL)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}
