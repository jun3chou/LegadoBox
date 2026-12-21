package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type WebDavBooksDownloadTask struct {
	Revision      string `json:"revision"`
	TaskID        string `json:"taskId"`
	SourceID      string `json:"sourceId"`
	Path          string `json:"path"`
	Key           string `json:"key"`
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

func newWebDavTaskID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "wdl_" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("wdl_%d", time.Now().UnixNano())
}

func (a *App) getWebDavBooksConfig() WebDavBooksConfig {
	a.webdavBooksMu.Lock()
	defer a.webdavBooksMu.Unlock()
	return loadWebDavBooksConfig(a.root)
}

func (a *App) updateWebDavBooksConfig(mutator func(cfg *WebDavBooksConfig) error) (WebDavBooksConfig, error) {
	a.webdavBooksMu.Lock()
	defer a.webdavBooksMu.Unlock()
	cfg := loadWebDavBooksConfig(a.root)
	if err := mutator(&cfg); err != nil {
		return cfg, err
	}
	if err := saveWebDavBooksConfig(a.root, cfg); err != nil {
		return cfg, err
	}
	return cloneWebDavBooksConfig(cfg), nil
}

func (a *App) snapshotWebDavBooksTask() *WebDavBooksDownloadTask {
	a.webdavBooksTaskMu.Lock()
	defer a.webdavBooksTaskMu.Unlock()
	if a.webdavBooksTask == nil {
		return nil
	}
	cp := *a.webdavBooksTask
	return &cp
}

// Only called on explicit setup or use of a linked library. Normal status and
// task progress requests do not read the device configuration.
func (a *App) deviceBookSource() (WebDavBookSource, error) {
	snap := ReadRawExternalWebDav(a.root, a.port)
	if snap == nil {
		return WebDavBookSource{}, errors.New("请先在「设备 → 设置 → WebDAV 同步」配置外部 WebDAV")
	}
	u, err := url.Parse(snap.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && snap.AllowHttp)) {
		return WebDavBookSource{}, errors.New("请在设备页检查 WebDAV 地址和 HTTP 设置")
	}
	root, err := normalizeWebDavBookURL(snap.URL)
	if err != nil {
		return WebDavBookSource{}, err
	}
	// Password rotation is transparent. Changes to the root or user require
	// a new confirmation and must not carry over old download markers.
	rev := sha256.Sum256([]byte(root + "\x00" + snap.Username))
	return WebDavBookSource{DeviceRevision: "device-" + hex.EncodeToString(rev[:]),
		URL: root, Username: snap.Username, Password: snap.Password}, nil
}

func (a *App) resolveBookConnection(src WebDavBookSource) (WebDavBookSource, error) {
	if src.DeviceRevision == "" {
		return src, nil
	}
	current, err := a.deviceBookSource()
	if err != nil {
		return WebDavBookSource{}, err
	}
	if current.DeviceRevision != src.DeviceRevision {
		return WebDavBookSource{}, errors.New("设备 WebDAV 已变更，请在「管理」中编辑书库并重新确认")
	}
	current.ID, current.Name = src.ID, src.Name
	return current, nil
}

func (a *App) handleWebDavBooksStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	if r.URL.Query().Get("device") == "1" {
		src, err := a.deviceBookSource()
		w.Header().Set("Cache-Control", "no-store")
		if err != nil {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "revision": src.DeviceRevision, "url": src.URL, "username": src.Username,
		})
		return
	}
	cfg := a.getWebDavBooksConfig()
	pub := buildWebDavBooksPublicStatus(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"configured": pub.Configured,
		"activeId":   pub.ActiveID,
		"sources":    pub.Sources,
		"task":       a.snapshotWebDavBooksTask(),
	})
}

type webdavBookSourcePayload struct {
	DeviceRevision     string `json:"deviceRevision"`
	Revision           string `json:"revision"`
	ID                 string `json:"id"`
	Name               string `json:"name"`
	URL                string `json:"url"`
	Username           string `json:"username"`
	Password           string `json:"password"`
	KeepPassword       bool   `json:"keepPassword"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	ProxyURL           string `json:"proxyUrl"`
}

func resolveSourceFromPayload(cfg WebDavBooksConfig, req webdavBookSourcePayload) (WebDavBookSource, error) {
	if req.DeviceRevision != "" {
		if req.URL != "" || req.Username != "" || req.Password != "" || req.KeepPassword ||
			req.ProxyURL != "" || req.InsecureSkipVerify {
			return WebDavBookSource{}, errors.New("设备引用不能覆盖连接参数")
		}
		if req.ID != "" {
			old, ok := findWebDavBookSource(cfg, req.ID)
			if !ok || old.DeviceRevision == "" || old.revision() != req.Revision {
				return WebDavBookSource{}, errors.New("书库已变更，请刷新后重试")
			}
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = "设备 WebDAV"
		}
		return WebDavBookSource{ID: req.ID, Name: name, DeviceRevision: req.DeviceRevision}, nil
	}
	normURL, err := normalizeWebDavBookURL(req.URL)
	if err != nil {
		return WebDavBookSource{}, err
	}
	proxyURL, err := validateWebDavProxyURL(req.ProxyURL)
	if err != nil {
		return WebDavBookSource{}, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = formatWebDavHostHint(normURL)
	}
	password := req.Password
	if strings.TrimSpace(req.ID) != "" {
		existing, ok := findWebDavBookSource(cfg, req.ID)
		if !ok || existing.DeviceRevision != "" || (req.Revision != "" && req.Revision != existing.revision()) {
			return WebDavBookSource{}, errors.New("书库已变更，请刷新后重试")
		}
		if req.KeepPassword && existing.Password != "" {
			oldURL, _ := url.Parse(existing.URL)
			newURL, _ := url.Parse(normURL)
			if !sameWebDavOrigin(oldURL, newURL) || existing.Username != strings.TrimSpace(req.Username) {
				return WebDavBookSource{}, errors.New("服务器或账号已变更，请重新输入或清空密码")
			}
			password = existing.Password
		}
	}
	return WebDavBookSource{
		ID:                 strings.TrimSpace(req.ID),
		Name:               name,
		URL:                normURL,
		Username:           strings.TrimSpace(req.Username),
		Password:           password,
		InsecureSkipVerify: req.InsecureSkipVerify,
		ProxyURL:           proxyURL,
	}, nil
}

func (a *App) handleWebDavBooksSourceTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req webdavBookSourcePayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	cfg := a.getWebDavBooksConfig()
	src, err := resolveSourceFromPayload(cfg, req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if src.ID != "" && src.DeviceRevision != "" && req.Revision != src.DeviceRevision {
		writeJSONError(w, http.StatusConflict, "请先确认设备 WebDAV 的变更")
		return
	}
	src, err = a.resolveBookConnection(src)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	const testTimeout = 15 * time.Second
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	count, err := testWebDavBookSource(ctx, a.root, src)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) && r.Context().Err() == nil {
			err = fmt.Errorf("WebDAV 测试超时，Kindle 在 %d 秒内未收到完整的目录响应", testTimeout/time.Second)
		}
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"count": count,
	})
}

func (a *App) handleWebDavBooksSourceSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req webdavBookSourcePayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	var savedID string
	updated, err := a.updateWebDavBooksConfig(func(cfg *WebDavBooksConfig) error {
		src, err := resolveSourceFromPayload(*cfg, req)
		if err != nil {
			return err
		}
		if _, err := a.resolveBookConnection(src); err != nil {
			return err
		}
		if src.ID != "" {
			for i := range cfg.Sources {
				if cfg.Sources[i].ID == src.ID {
					if cfg.Sources[i].revision() != src.revision() {
						cfg.forgetDownloads(src.ID)
					}
					cfg.Sources[i] = src
					savedID = src.ID
					if cfg.ActiveID == "" {
						cfg.ActiveID = src.ID
					}
					return nil
				}
			}
		}
		if len(cfg.Sources) >= maxWebDavBookSources {
			return fmt.Errorf("最多可添加 %d 个 WebDAV 书库", maxWebDavBookSources)
		}
		if src.ID == "" {
			src.ID = newWebDavBookSourceID()
		}
		cfg.Sources = append(cfg.Sources, src)
		cfg.ActiveID = src.ID
		savedID = src.ID
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	pub := buildWebDavBooksPublicStatus(updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"savedId":    savedID,
		"configured": pub.Configured,
		"activeId":   pub.ActiveID,
		"sources":    pub.Sources,
	})
}

func (a *App) handleWebDavBooksSourceDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书库 ID")
		return
	}
	updated, err := a.updateWebDavBooksConfig(func(cfg *WebDavBooksConfig) error {
		next := make([]WebDavBookSource, 0, len(cfg.Sources))
		found := false
		for _, s := range cfg.Sources {
			if s.ID == id {
				found = true
				continue
			}
			next = append(next, s)
		}
		if !found {
			return errors.New("未找到指定书库")
		}
		cfg.Sources = next
		cfg.forgetDownloads(id)
		if cfg.ActiveID == id {
			if len(next) > 0 {
				cfg.ActiveID = next[0].ID
			} else {
				cfg.ActiveID = ""
			}
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	pub := buildWebDavBooksPublicStatus(updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"configured": pub.Configured,
		"activeId":   pub.ActiveID,
		"sources":    pub.Sources,
	})
}

func (a *App) handleWebDavBooksSourceReorder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	updated, err := a.updateWebDavBooksConfig(func(cfg *WebDavBooksConfig) error {
		byID := make(map[string]WebDavBookSource, len(cfg.Sources))
		for _, s := range cfg.Sources {
			byID[s.ID] = s
		}
		reordered := make([]WebDavBookSource, 0, len(cfg.Sources))
		used := make(map[string]bool, len(cfg.Sources))
		for _, rawID := range req.IDs {
			id := strings.TrimSpace(rawID)
			if s, ok := byID[id]; ok && !used[id] {
				reordered = append(reordered, s)
				used[id] = true
			}
		}
		for _, s := range cfg.Sources {
			if !used[s.ID] {
				reordered = append(reordered, s)
			}
		}
		cfg.Sources = reordered
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	pub := buildWebDavBooksPublicStatus(updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"configured": pub.Configured,
		"activeId":   pub.ActiveID,
		"sources":    pub.Sources,
	})
}

func (a *App) handleWebDavBooksActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	id := strings.TrimSpace(req.ID)
	updated, err := a.updateWebDavBooksConfig(func(cfg *WebDavBooksConfig) error {
		if _, ok := findWebDavBookSource(*cfg, id); !ok {
			return errors.New("未找到指定书库")
		}
		cfg.ActiveID = id
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	pub := buildWebDavBooksPublicStatus(updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"activeId": pub.ActiveID,
	})
}

// Only read book URLs. ReadLegadoShelf also loads progress, covers and notes.
func webDavLocalShelfHashes(root string) map[string]bool {
	f, err := os.Open(filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json"))
	if err != nil {
		return nil
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil
	}
	hashes := make(map[string]bool)
	for dec.More() {
		var b struct {
			BookURL string `json:"bookUrl"`
		}
		if dec.Decode(&b) != nil {
			return nil
		}
		if h, ok := strings.CutPrefix(b.BookURL, "local://"); ok && h != "" {
			hashes[strings.ToLower(h)] = true
		}
	}
	return hashes
}

func (a *App) handleWebDavBooksList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	cfg := a.getWebDavBooksConfig()
	if len(cfg.Sources) == 0 {
		writeJSONError(w, http.StatusBadRequest, "尚未配置 WebDAV 书库")
		return
	}
	sourceID := strings.TrimSpace(r.URL.Query().Get("id"))
	if sourceID == "" {
		sourceID = cfg.ActiveID
	}
	src, ok := findWebDavBookSource(cfg, sourceID)
	if rev := r.URL.Query().Get("revision"); !ok || (rev != "" && rev != src.revision()) {
		writeJSONError(w, http.StatusConflict, "书库已变更，请刷新后重试")
		return
	}
	src, err := a.resolveBookConnection(src)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	relPath := r.URL.Query().Get("path")
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	entries, cleanRel, err := listWebDavBooksDir(ctx, a.root, src, relPath)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	var shelfHashes map[string]bool
	checked := false
	for i := range entries {
		if entries[i].Type != "file" {
			continue
		}
		key := src.ID + ":" + entries[i].Path
		h := cfg.DownloadedBooks[key]
		if h == "" {
			continue
		}
		if !checked {
			shelfHashes = webDavLocalShelfHashes(a.root)
			checked = true
		}
		entries[i].Imported = shelfHashes[strings.ToLower(h)]
		if !entries[i].Imported {
			if name := sanitizeUploadFilename(cfg.InboxNames[key]); name != "" {
				entries[i].PendingImport = fileExists(filepath.Join(a.root, "kindle-legado", "inbox", "books", name))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"sourceId": src.ID,
		"revision": src.revision(),
		"path":     cleanRel,
		"items":    entries,
	})
}

func (a *App) handleWebDavBooksDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	var req struct {
		ID       string `json:"id"`
		Revision string `json:"revision"`
		Path     string `json:"path"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	cfg := a.getWebDavBooksConfig()
	sourceID := strings.TrimSpace(req.ID)
	if sourceID == "" {
		sourceID = cfg.ActiveID
	}
	src, ok := findWebDavBookSource(cfg, sourceID)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "未找到指定的 WebDAV 书库")
		return
	}
	if req.Revision != "" && req.Revision != src.revision() {
		writeJSONError(w, http.StatusConflict, "书库已变更，请刷新后重试")
		return
	}
	src, err := a.resolveBookConnection(src)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	cleanRel, err := sanitizeWebDavRelPath(req.Path)
	if err != nil || cleanRel == "/" || req.Size < 0 {
		writeJSONError(w, http.StatusBadRequest, "无效的文件路径")
		return
	}
	title := strings.TrimSpace(req.Name)
	if title == "" {
		title = filepath.Base(cleanRel)
	}
	safeName := sanitizeUploadFilename(filepath.Base(cleanRel))
	if statusCode, msg := validateBookUploadBudget(a.root, safeName, req.Size); statusCode != 0 {
		writeJSONError(w, statusCode, msg)
		return
	}

	a.webdavBooksTaskMu.Lock()
	if a.webdavBooksTask != nil && (a.webdavBooksTask.State == "downloading" || a.webdavBooksTask.State == "importing") {
		a.webdavBooksTaskMu.Unlock()
		writeJSONError(w, http.StatusConflict, "已有书库下载任务正在进行中")
		return
	}
	dlCtx, cancel := context.WithCancel(context.Background())
	task := &WebDavBooksDownloadTask{
		TaskID:    newWebDavTaskID(),
		SourceID:  src.ID,
		Revision:  src.revision(),
		Path:      cleanRel,
		Key:       src.ID + ":" + cleanRel,
		Title:     title,
		State:     "downloading",
		Total:     req.Size,
		UpdatedAt: time.Now().UnixMilli(),
	}
	a.webdavBooksTask = task
	a.webdavBooksTaskCancel = cancel
	snap := *task
	a.webdavBooksTaskMu.Unlock()

	go a.runWebDavBooksDownloadTask(dlCtx, cancel, snap.TaskID, src, cleanRel, req.Size)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"task": &snap,
	})
}

func (a *App) handleWebDavBooksDownloadStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	task := a.snapshotWebDavBooksTask()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if task == nil || (id != "" && task.TaskID != id) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"task": nil,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"task": task,
	})
}

func (a *App) handleWebDavBooksDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少下载任务 ID")
		return
	}
	a.webdavBooksTaskMu.Lock()
	t := a.webdavBooksTask
	accepted := t != nil && t.TaskID == id && t.State == "downloading" && a.webdavBooksTaskCancel != nil
	if accepted {
		// The worker owns cleanup. Do not release the slot until the part is gone.
		a.webdavBooksTaskCancel()
		t.Message = "正在取消下载"
	}
	a.webdavBooksTaskMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": accepted})
}

func (a *App) runWebDavBooksDownloadTask(ctx context.Context, cancel context.CancelFunc, taskID string, src WebDavBookSource, relPath string, declaredSize int64) {
	defer cancel()
	update := func(fn func(*WebDavBooksDownloadTask)) {
		a.webdavBooksTaskMu.Lock()
		defer a.webdavBooksTaskMu.Unlock()
		if t := a.webdavBooksTask; t != nil && t.TaskID == taskID {
			fn(t)
			t.UpdatedAt = time.Now().UnixMilli()
		}
	}
	lastPct := -1
	var lastBytes int64
	book, err := stageWebDavBook(ctx, a.root, src, relPath, declaredSize, filepath.Join(a.root, "kindle-legado", "inbox", "books"), 45*time.Second, func(cur, total int64) {
		pct := 0
		if total > 0 {
			pct = min(99, int(cur*100/total))
		}
		if pct == lastPct && (total > 0 || cur-lastBytes < 256<<10) {
			return
		}
		lastPct, lastBytes = pct, cur
		update(func(t *WebDavBooksDownloadTask) {
			t.Written, t.Total, t.Percent = cur, total, pct
			if pct > 0 {
				t.Message = fmt.Sprintf("下载中 %d%%", pct)
			} else {
				t.Message = "下载中 " + formatBytesCompact(cur)
			}
		})
	})
	// Cancellation and the hand-off to the importer must be mutually exclusive.
	a.webdavBooksTaskMu.Lock()
	t := a.webdavBooksTask
	if t == nil || t.TaskID != taskID {
		a.webdavBooksTaskMu.Unlock()
		if err == nil {
			_ = os.Remove(book.tempPath)
		}
		return
	}
	a.webdavBooksTaskCancel = nil
	t.UpdatedAt = time.Now().UnixMilli()
	if ctx.Err() != nil {
		if err == nil {
			_ = os.Remove(book.tempPath)
		}
		t.State, t.Message = "cancelled", "已取消下载"
	} else if err != nil {
		t.State, t.Message = "error", err.Error()
	} else {
		t.State, t.Message = "importing", "正在加入书架…"
		t.Written, t.Total, t.Percent = book.size, book.size, 100
	}
	importing := t.State == "importing"
	a.webdavBooksTaskMu.Unlock()
	if !importing {
		return
	}

	dst, err := book.publish()
	if err != nil {
		_ = os.Remove(book.tempPath)
		update(func(t *WebDavBooksDownloadTask) { t.State, t.Message = "error", err.Error() })
		return
	}
	fileName := filepath.Base(dst)
	update(func(t *WebDavBooksDownloadTask) { t.FileName = fileName })
	key := src.ID + ":" + relPath
	_, saveErr := a.updateWebDavBooksConfig(func(c *WebDavBooksConfig) error {
		current, ok := findWebDavBookSource(*c, src.ID)
		if !ok || current.revision() != src.revision() {
			return errors.New("书库已变更")
		}
		if c.DownloadedBooks == nil {
			c.DownloadedBooks = make(map[string]string)
		}
		c.DownloadedBooks[key] = book.hash
		if c.InboxNames == nil {
			c.InboxNames = make(map[string]string)
		}
		for other, name := range c.InboxNames {
			if name == fileName {
				delete(c.InboxNames, other)
			}
		}
		c.InboxNames[key] = fileName
		return nil
	})
	a.invalidateStatusCache()
	running := isLegadoRunningFn()
	result := a.runAutoImport()
	a.invalidateStatusCache()
	// A batch can include unrelated failures. Prefer the actual shelf over batch counts.
	imported := webDavLocalShelfHashes(a.root)[book.hash]
	if !imported {
		for _, item := range result.Items {
			if filepath.Base(item.Name) != fileName {
				continue
			}
			switch strings.ToLower(item.Status) {
			case "imported", "added", "unchanged", "success":
				imported = true
			}
		}
	}
	if !imported && result.AutoImported && result.FailedCount == 0 && len(result.Items) == 0 {
		imported = !fileExists(dst)
	}
	msg := strings.TrimSpace(result.FallbackReason)
	if imported {
		msg = "已加入书架"
		if running || isLegadoRunningFn() {
			msg += "，进退任意书籍即可刷新书架"
		}
	} else if msg == "" {
		msg = "已下载至待导入书箱"
	}
	if saveErr != nil {
		msg += "，下载记录未保存"
	}
	update(func(t *WebDavBooksDownloadTask) {
		t.State, t.PendingImport, t.Message = "done", !imported, msg
	})
}
