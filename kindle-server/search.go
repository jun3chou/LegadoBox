package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type workerOpError struct {
	Status            int
	Code              string
	Msg               string
	Detail            string
	HTTPStatus        int
	HTTPMethod        string
	RetryAfterSeconds int
}

func (e *workerOpError) Error() string {
	return e.Msg
}

var runWorkerOpFn = platformRunWorkerOp

type WorkerSourceItem struct {
	Source       string   `json:"source"`
	Name         string   `json:"name"`
	Enabled      bool     `json:"enabled"`
	URL          string   `json:"url,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type SearchBookItem struct {
	Name        string `json:"name"`
	Author      string `json:"author"`
	BookURL     string `json:"bookUrl"`
	Source      string `json:"source"`
	SourceName  string `json:"sourceName,omitempty"`
	TocURL      string `json:"tocUrl,omitempty"`
	CoverURL    string `json:"coverUrl,omitempty"`
	CoverFile   string `json:"coverFile,omitempty"`
	HasCover    bool   `json:"hasCover,omitempty"`
	LastChapter string `json:"lastChapter,omitempty"`
	WordCount   string `json:"wordCount,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Intro       string `json:"intro,omitempty"`
	OnShelf     bool   `json:"onShelf,omitempty"`
	ShelfID     string `json:"shelfId,omitempty"`
}

type SearchBatchStats struct {
	Total                int  `json:"total"`
	Successful           int  `json:"successful"`
	Failed               int  `json:"failed"`
	Unfinished           int  `json:"unfinished"`
	Truncated            bool `json:"truncated"`
	WebViewRequired      int  `json:"webViewRequired"`
	JSTimedOut           int  `json:"jsTimedOut"`
	LoginRequired        int  `json:"loginRequired"`
	OversizedResponses   int  `json:"oversizedResponses"`
	RateLimited          int  `json:"rateLimited"`
	VerificationRequired int  `json:"verificationRequired"`
	LoginCheckFailed     int  `json:"loginCheckFailed"`
}

type SearchTocChapter struct {
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
}

type workerEnvelope struct {
	OK                *bool           `json:"ok"`
	Error             string          `json:"error"`
	Message           string          `json:"message"`
	ErrorCode         string          `json:"errorCode"`
	OfferLogin        bool            `json:"offerLogin"`
	SourceName        string          `json:"sourceName"`
	HTTPStatus        int             `json:"httpStatus"`
	HTTPMethod        string          `json:"httpMethod"`
	RetryAfterSeconds int             `json:"retryAfterSeconds"`
	Result            json.RawMessage `json:"result"`
}

func writeWorkerOpError(w http.ResponseWriter, err error) {
	var wErr *workerOpError
	if errors.As(err, &wErr) && wErr.Status > 0 {
		payload := map[string]any{
			"ok":    false,
			"error": wErr.Msg,
		}
		if wErr.Code != "" {
			payload["code"] = wErr.Code
		}
		if wErr.Detail != "" {
			payload["detail"] = wErr.Detail
		}
		if wErr.HTTPStatus > 0 {
			payload["httpStatus"] = wErr.HTTPStatus
		}
		if wErr.HTTPMethod != "" {
			payload["httpMethod"] = wErr.HTTPMethod
		}
		if wErr.RetryAfterSeconds > 0 {
			payload["retryAfterSeconds"] = wErr.RetryAfterSeconds
		}
		writeJSON(w, wErr.Status, payload)
		return
	}
	writeJSONError(w, http.StatusInternalServerError, err.Error())
}

func (a *App) acquireOpLock(ctx context.Context, wait time.Duration) error {
	if a.opMu.TryLock() {
		return nil
	}
	deadline := time.Now().Add(wait)
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return &workerOpError{
				Status: http.StatusRequestTimeout,
				Code:   "cancelled",
				Msg:    "操作已取消",
			}
		case <-ticker.C:
			if a.opMu.TryLock() {
				return nil
			}
			if time.Now().After(deadline) {
				return &workerOpError{
					Status: http.StatusConflict,
					Code:   "busy",
					Msg:    "后台正忙（正在执行搜索、导入或更新），请稍后再试",
				}
			}
		}
	}
}

func (a *App) beginActiveSearch(parent context.Context) (context.Context, func()) {
	a.searchCancelMu.Lock()
	if a.activeSearchCancel != nil {
		a.activeSearchCancel()
	}
	a.activeSearchGen++
	gen := a.activeSearchGen
	ctx, cancel := context.WithCancel(parent)
	a.activeSearchCancel = cancel
	a.searchCancelMu.Unlock()

	return ctx, func() {
		cancel()
		a.searchCancelMu.Lock()
		if a.activeSearchGen == gen {
			a.activeSearchCancel = nil
		}
		a.searchCancelMu.Unlock()
	}
}

func extractLastJSONLine(rawStdout []byte) (string, error) {
	trimmed := bytes.TrimSpace(rawStdout)
	if len(trimmed) == 0 {
		return "", fmt.Errorf("worker returned empty stdout")
	}
	lines := strings.Split(string(trimmed), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		s := strings.TrimSpace(lines[i])
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			return s, nil
		}
	}
	return "", fmt.Errorf("unexpected worker output: %s", truncateStr(string(trimmed), 160))
}

func humanizeWorkerError(raw string) *workerOpError {
	msg := strings.TrimSpace(raw)
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "unknown variant") || strings.Contains(low, "did not match any variant"):
		return &workerOpError{
			Status: http.StatusNotImplemented,
			Code:   "unsupported_worker_op",
			Msg:    "当前开源阅读版本不支持该搜书接口，请升级至 kindle-legado 0.3.0+",
			Detail: msg,
		}
	case strings.Contains(low, "source is disabled or missing"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "source_unavailable",
			Msg:    "所选书源不存在或未启用，请先刷新书源列表",
			Detail: msg,
		}
	case strings.Contains(low, "search requires a keyword"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "invalid_query",
			Msg:    "请输入有效的搜索关键词",
			Detail: msg,
		}
	case strings.Contains(low, "dictionary_syn_missing"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "dictionary_syn_missing",
			Msg:    "请放入同名 .syn 别名文件后重试",
			Detail: msg,
		}
	case strings.Contains(low, "dictionary_syn_invalid"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "dictionary_syn_invalid",
			Msg:    ".syn 别名文件损坏或与词典不匹配",
			Detail: msg,
		}
	case strings.Contains(low, "dictionary_entry_limit"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "dictionary_entry_limit",
			Msg:    "词条和别名合计不能超过 50 万条",
			Detail: msg,
		}
	case strings.Contains(low, "dictionary_integrity"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "dictionary_integrity",
			Msg:    "词典索引校验失败，请重新导入",
			Detail: msg,
		}
	case strings.Contains(low, "source_login_check_failed"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_login_check_failed",
			Msg:    "书源登录检查失败",
			Detail: msg,
		}
	case strings.Contains(low, "source_verification_required"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_verification_required",
			Msg:    "书源需要验证码",
			Detail: msg,
		}
	case strings.Contains(low, "missing dictionary"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "missing_dictionary",
			Msg:    "未找到可索引的词典，请先上传词典文件",
			Detail: msg,
		}
	case strings.Contains(low, "expected dictionary directory"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "missing_dictionary_dir",
			Msg:    "词典收件箱目录不存在，请先上传词典文件",
			Detail: msg,
		}
	case strings.Contains(low, "unknown dictionary operation"):
		return &workerOpError{
			Status: http.StatusNotImplemented,
			Code:   "unsupported_dict_op",
			Msg:    "当前开源阅读版本不支持该词典操作",
			Detail: msg,
		}
	case strings.Contains(low, "unknown dictionary"):
		return &workerOpError{
			Status: http.StatusNotFound,
			Code:   "unknown_dictionary",
			Msg:    "未找到指定词典，请刷新后重试",
			Detail: msg,
		}
	case strings.Contains(low, "no usable entries"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "empty_dictionary",
			Msg:    "词典文件中未解析到有效词条",
			Detail: msg,
		}
	case strings.Contains(low, "dictionary exceeds limit"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "dictionary_too_large",
			Msg:    "词典文件超过开源阅读体积限制",
			Detail: msg,
		}
	case strings.Contains(low, "invalid dictionary file") || strings.Contains(low, "unsupported stardict") || strings.Contains(low, "bad stardict header"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "invalid_dictionary",
			Msg:    "词典文件格式无效或不受开源阅读支持",
			Detail: msg,
		}
	case strings.Contains(low, "rate limit") || strings.Contains(low, "ratelimit"):
		return &workerOpError{
			Status: http.StatusTooManyRequests,
			Code:   "rate_limited",
			Msg:    "书源请求过于频繁，请稍后再试",
			Detail: msg,
		}
	case strings.Contains(low, "login"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "login_required",
			Msg:    "该书源需要登录验证，暂不支持直接抓取",
			Detail: msg,
		}
	case strings.Contains(low, "webview"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "webview_required",
			Msg:    "该书源依赖 WebView 浏览器环境，暂不支持直接抓取",
			Detail: msg,
		}
	case strings.Contains(low, "source_test_no_book"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_test_no_book",
			Msg:    "书源测活未搜到匹配书籍（可更换常见书名再试）",
			Detail: msg,
		}
	case strings.Contains(low, "source_test_no_detail"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_test_no_detail",
			Msg:    "书源详情页解析失败",
			Detail: msg,
		}
	case strings.Contains(low, "source_test_no_toc"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_test_no_toc",
			Msg:    "书源目录解析为空",
			Detail: msg,
		}
	case strings.Contains(low, "source_test_no_content"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_test_no_content",
			Msg:    "书源正文解析为空",
			Detail: msg,
		}
	case strings.Contains(low, "source_test_paid"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "source_test_paid",
			Msg:    "书源测试章节为付费或受限内容",
			Detail: msg,
		}
	case strings.Contains(low, "source_test_timeout"):
		return &workerOpError{
			Status: http.StatusGatewayTimeout,
			Code:   "source_test_timeout",
			Msg:    "书源测活请求超时，请稍后重试",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_strong_etag_required"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "webdav_strong_etag_required",
			Msg:    "WebDAV 服务器未返回强 ETag，不满足 0.6.0 安全同步要求",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_auth_failed"):
		return &workerOpError{
			Status: http.StatusUnauthorized,
			Code:   "webdav_auth_failed",
			Msg:    "WebDAV 账号或密码验证失败",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_directory_missing"):
		return &workerOpError{
			Status: http.StatusNotFound,
			Code:   "webdav_directory_missing",
			Msg:    "WebDAV 远端目录尚未建立",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_endpoint_invalid"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "webdav_endpoint_invalid",
			Msg:    "WebDAV 服务器地址无效",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_forbidden"):
		return &workerOpError{
			Status: http.StatusForbidden,
			Code:   "webdav_forbidden",
			Msg:    "WebDAV 拒绝访问，请检查目录权限",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_directory_conflict"):
		return &workerOpError{
			Status: http.StatusConflict,
			Code:   "webdav_directory_conflict",
			Msg:    "WebDAV 云端目录冲突，请检查同步路径或稍后重试",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_changed"):
		return &workerOpError{
			Status: http.StatusConflict,
			Code:   "webdav_changed",
			Msg:    "WebDAV 远端数据已被其他设备更新，请重试同步",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_rate_limited"):
		return &workerOpError{
			Status: http.StatusTooManyRequests,
			Code:   "webdav_rate_limited",
			Msg:    "WebDAV 请求过于频繁，请稍后重试",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_storage_full"):
		return &workerOpError{
			Status: http.StatusInsufficientStorage,
			Code:   "webdav_storage_full",
			Msg:    "WebDAV 云端存储空间不足",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_timeout"):
		return &workerOpError{
			Status: http.StatusGatewayTimeout,
			Code:   "webdav_timeout",
			Msg:    "WebDAV 请求超时，请检查网络或稍后重试",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_server_error"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "webdav_server_error",
			Msg:    "WebDAV 服务器内部错误，请稍后重试",
			Detail: msg,
		}
	case strings.Contains(low, "webdav_http_error"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "webdav_http_error",
			Msg:    "WebDAV 请求失败，请检查地址与服务器状态",
			Detail: msg,
		}
	case strings.Contains(low, "book title or author did not match"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "book_mismatch",
			Msg:    "目标书源的书名或作者与当前书籍不一致",
			Detail: msg,
		}
	case strings.Contains(low, "empty chapter list page"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "empty_chapter_list",
			Msg:    "目标书源目录为空（书源可能已失效或被反爬）",
			Detail: msg,
		}
	case strings.Contains(low, "empty chapter content page") || strings.Contains(low, "invalid chapter content"):
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "empty_chapter_content",
			Msg:    "目标书源章节正文抓取失败（书源可能已失效）",
			Detail: msg,
		}
	case strings.Contains(low, "the target already belongs to a different shelf book"):
		return &workerOpError{
			Status: http.StatusConflict,
			Code:   "target_already_on_shelf",
			Msg:    "该书源下的这本书已在书架中",
			Detail: msg,
		}
	case strings.Contains(low, "choose a different book source"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "same_book_source",
			Msg:    "已在当前书源，请选择其他书源",
			Detail: msg,
		}
	case strings.Contains(low, "local books have no alternate source"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "local_book_unsupported",
			Msg:    "本地书籍不支持换源",
			Detail: msg,
		}
	case strings.Contains(low, "book source changed before"):
		return &workerOpError{
			Status: http.StatusConflict,
			Code:   "shelf_changed",
			Msg:    "书架条目已变化，请刷新后重试",
			Detail: msg,
		}
	case strings.Contains(low, "invalid bookmark location"):
		return &workerOpError{
			Status: http.StatusBadRequest,
			Code:   "invalid_bookmark",
			Msg:    "原书签位置无效，请手动选择章节",
			Detail: msg,
		}
	case strings.Contains(low, "timeout") || strings.Contains(low, "timed out"):
		return &workerOpError{
			Status: http.StatusGatewayTimeout,
			Code:   "timeout",
			Msg:    "书源响应超时，请稍后重试",
			Detail: msg,
		}
	default:
		if msg == "" {
			msg = "搜书引擎返回失败"
		}
		return &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "worker_failed",
			Msg:    truncateStr(msg, 180),
			Detail: msg,
		}
	}
}

func formatWorkerHTTPTag(method string, status int) string {
	if status <= 0 {
		return ""
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	if m != "" {
		return fmt.Sprintf("（%s HTTP %d）", m, status)
	}
	return fmt.Sprintf("（HTTP %d）", status)
}

func humanizeWorkerEnvelopeError(env workerEnvelope) *workerOpError {
	rawErr := strings.TrimSpace(env.Error)
	if rawErr == "" {
		rawErr = strings.TrimSpace(env.Message)
	}
	code := strings.ToUpper(strings.TrimSpace(env.ErrorCode))
	method := strings.ToUpper(strings.TrimSpace(env.HTTPMethod))
	httpTag := formatWorkerHTTPTag(method, env.HTTPStatus)

	var wErr *workerOpError
	switch code {
	case "DICTIONARY_ALREADY_INSTALLED":
		wErr = &workerOpError{Status: http.StatusConflict, Code: "dictionary_already_installed", Msg: "该词典已安装，无需重复导入"}
	case "DICTIONARY_CATALOG_FULL":
		wErr = &workerOpError{Status: http.StatusBadRequest, Code: "dictionary_catalog_full", Msg: "已安装词典已达 16 本上限，请先移除部分词典"}
	case "DICTIONARY_SYN_MISSING":
		wErr = &workerOpError{Status: http.StatusBadRequest, Code: "dictionary_syn_missing", Msg: "请放入同名 .syn 别名文件后重试"}
	case "DICTIONARY_SYN_INVALID":
		wErr = &workerOpError{Status: http.StatusBadRequest, Code: "dictionary_syn_invalid", Msg: ".syn 别名文件损坏或与词典不匹配"}
	case "DICTIONARY_ENTRY_LIMIT":
		wErr = &workerOpError{Status: http.StatusBadRequest, Code: "dictionary_entry_limit", Msg: "词条和别名合计不能超过 50 万条"}
	case "DICTIONARY_INTEGRITY":
		wErr = &workerOpError{Status: http.StatusBadRequest, Code: "dictionary_integrity", Msg: "词典索引校验失败，请重新导入"}
	case "SOURCE_LOGIN_REQUIRED":
		msg := "该书源需要登录后访问，请在 Kindle 开源阅读的「搜书 → 书源列表」中登录"
		if name := strings.TrimSpace(env.SourceName); name != "" {
			msg = fmt.Sprintf("书源「%s」需要登录后访问，请在 Kindle 开源阅读中登录", name)
		}
		wErr = &workerOpError{Status: http.StatusBadGateway, Code: "source_login_required", Msg: msg}
	case "SOURCE_LOGIN_CHECK_FAILED":
		wErr = &workerOpError{Status: http.StatusBadGateway, Code: "source_login_check_failed", Msg: "书源登录检查失败"}
	case "SOURCE_VERIFICATION_REQUIRED":
		wErr = &workerOpError{Status: http.StatusBadGateway, Code: "source_verification_required", Msg: "书源需要验证码"}
	case "WEBDAV_AUTH_FAILED":
		wErr = &workerOpError{Status: http.StatusUnauthorized, Code: "webdav_auth_failed", Msg: "WebDAV 账号或密码验证失败" + httpTag}
	case "WEBDAV_FORBIDDEN":
		wErr = &workerOpError{Status: http.StatusForbidden, Code: "webdav_forbidden", Msg: "WebDAV 拒绝访问，请检查目录权限" + httpTag}
	case "WEBDAV_DIRECTORY_MISSING":
		wErr = &workerOpError{Status: http.StatusNotFound, Code: "webdav_directory_missing", Msg: "WebDAV 远端目录尚未建立" + httpTag}
	case "WEBDAV_DIRECTORY_CONFLICT":
		wErr = &workerOpError{Status: http.StatusConflict, Code: "webdav_directory_conflict", Msg: "WebDAV 云端目录冲突，请检查同步路径或稍后重试" + httpTag}
	case "WEBDAV_CHANGED":
		wErr = &workerOpError{Status: http.StatusConflict, Code: "webdav_changed", Msg: "WebDAV 远端数据已被其他设备更新，请重试同步" + httpTag}
	case "WEBDAV_RATE_LIMITED":
		msg := "WebDAV 请求过于频繁"
		if env.RetryAfterSeconds > 0 {
			msg = fmt.Sprintf("WebDAV 请求过于频繁，请 %d 秒后重试", env.RetryAfterSeconds)
		} else {
			msg += "，请稍后重试"
		}
		wErr = &workerOpError{Status: http.StatusTooManyRequests, Code: "webdav_rate_limited", Msg: msg + httpTag}
	case "WEBDAV_STORAGE_FULL":
		wErr = &workerOpError{Status: http.StatusInsufficientStorage, Code: "webdav_storage_full", Msg: "WebDAV 云端存储空间不足" + httpTag}
	case "WEBDAV_TIMEOUT":
		wErr = &workerOpError{Status: http.StatusGatewayTimeout, Code: "webdav_timeout", Msg: "WebDAV 请求超时，请检查网络或稍后重试" + httpTag}
	case "WEBDAV_STRONG_ETAG_REQUIRED":
		wErr = &workerOpError{Status: http.StatusBadGateway, Code: "webdav_strong_etag_required", Msg: "WebDAV 服务器未返回强 ETag，不满足安全同步要求" + httpTag}
	case "WEBDAV_ENDPOINT_INVALID":
		wErr = &workerOpError{Status: http.StatusBadRequest, Code: "webdav_endpoint_invalid", Msg: "WebDAV 服务器地址无效" + httpTag}
	case "WEBDAV_SERVER_ERROR":
		wErr = &workerOpError{Status: http.StatusBadGateway, Code: "webdav_server_error", Msg: "WebDAV 服务器内部错误，请稍后重试" + httpTag}
	case "WEBDAV_HTTP_ERROR":
		wErr = &workerOpError{Status: http.StatusBadGateway, Code: "webdav_http_error", Msg: "WebDAV 请求失败，请检查地址与服务器状态" + httpTag}
	default:
		wErr = humanizeWorkerError(rawErr)
		if httpTag != "" && !strings.Contains(wErr.Msg, "HTTP ") {
			wErr.Msg += httpTag
		}
	}
	wErr.Detail = rawErr
	wErr.HTTPStatus = env.HTTPStatus
	wErr.HTTPMethod = method
	wErr.RetryAfterSeconds = env.RetryAfterSeconds
	return wErr
}

func runAndDecodeWorkerOp(ctx context.Context, root string, req any, timeout time.Duration) (json.RawMessage, error) {
	stdoutBytes, stderrBytes, runErr := runWorkerOpFn(ctx, root, req, timeout)

	if line, lineErr := extractLastJSONLine(stdoutBytes); lineErr == nil {
		var env workerEnvelope
		if jsonErr := json.Unmarshal([]byte(line), &env); jsonErr == nil {
			if strings.TrimSpace(env.Error) != "" || (env.OK != nil && !*env.OK) {
				return nil, humanizeWorkerEnvelopeError(env)
			}
			if runErr == nil {
				if len(bytes.TrimSpace(env.Result)) == 0 {
					return json.RawMessage("{}"), nil
				}
				return env.Result, nil
			}
		}
	}

	if runErr != nil {
		var wErr *workerOpError
		if errors.As(runErr, &wErr) {
			return nil, wErr
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, &workerOpError{
				Status: http.StatusRequestTimeout,
				Code:   "cancelled",
				Msg:    "搜书已取消",
			}
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(runErr, context.DeadlineExceeded) {
			return nil, &workerOpError{
				Status: http.StatusGatewayTimeout,
				Code:   "timeout",
				Msg:    "搜书引擎响应超时，请重试或缩小书源范围",
				Detail: runErr.Error(),
			}
		}
		stderrStr := strings.TrimSpace(string(stderrBytes))
		if stderrStr != "" {
			wErr := humanizeWorkerError(stderrStr)
			wErr.Detail = fmt.Sprintf("%v | %s", runErr, truncateStr(stderrStr, 200))
			return nil, wErr
		}
		return nil, &workerOpError{
			Status: http.StatusBadGateway,
			Code:   "worker_exec_failed",
			Msg:    "调用搜书引擎失败: " + truncateStr(runErr.Error(), 120),
			Detail: runErr.Error(),
		}
	}

	return nil, &workerOpError{
		Status: http.StatusBadGateway,
		Code:   "invalid_worker_output",
		Msg:    "搜书引擎返回格式异常，请确认开源阅读版本兼容性",
		Detail: truncateStr(string(stdoutBytes), 200),
	}
}

func coverFileExists(root, coverFile string) bool {
	safe := sanitizeUploadFilename(coverFile)
	if safe == "" {
		return false
	}
	p := filepath.Join(root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", safe)
	return fileExists(p)
}

func buildShelfLookup(root string) map[string]string {
	shelf := ReadLegadoShelf(root)
	m := make(map[string]string, len(shelf)*2)
	for _, b := range shelf {
		bu := strings.TrimSpace(b.BookURL)
		if bu == "" {
			continue
		}
		src := strings.TrimSpace(b.Source)
		if src != "" {
			m[src+"\x00"+bu] = b.ID
		}
		if _, exists := m["url\x00"+bu]; !exists {
			m["url\x00"+bu] = b.ID
		}
	}
	return m
}

func matchShelfID(lookup map[string]string, source, bookURL string) (string, bool) {
	bu := strings.TrimSpace(bookURL)
	if bu == "" || len(lookup) == 0 {
		return "", false
	}
	src := strings.TrimSpace(source)
	if src != "" {
		if id, ok := lookup[src+"\x00"+bu]; ok {
			return id, true
		}
	}
	if id, ok := lookup["url\x00"+bu]; ok {
		return id, true
	}
	return "", false
}

func parseWorkerSourcesList(raw json.RawMessage) ([]WorkerSourceItem, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []WorkerSourceItem{}, nil
	}

	type rawSource struct {
		Source       string   `json:"source"`
		Name         string   `json:"name"`
		Enabled      bool     `json:"enabled"`
		URL          string   `json:"url"`
		Capabilities []string `json:"capabilities"`
	}

	var rows []rawSource
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return nil, fmt.Errorf("解析书源列表失败: %w", err)
		}
	case '{':
		var wrapped struct {
			Items   []rawSource `json:"items"`
			Sources []rawSource `json:"sources"`
		}
		if err := json.Unmarshal(trimmed, &wrapped); err != nil {
			return nil, fmt.Errorf("解析书源列表失败: %w", err)
		}
		if len(wrapped.Items) > 0 {
			rows = wrapped.Items
		} else {
			rows = wrapped.Sources
		}
	default:
		return nil, fmt.Errorf("书源列表格式不受支持")
	}

	items := make([]WorkerSourceItem, 0, len(rows))
	for _, r := range rows {
		src := strings.TrimSpace(r.Source)
		u := strings.TrimSpace(r.URL)
		if src == "" {
			src = u
		}
		if src == "" {
			continue
		}
		name := strings.TrimSpace(r.Name)
		if name == "" {
			name = src
		}
		items = append(items, WorkerSourceItem{
			Source:       src,
			Name:         name,
			Enabled:      r.Enabled,
			URL:          u,
			Capabilities: r.Capabilities,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Enabled != items[j].Enabled {
			return items[i].Enabled
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

type rawWorkerSearchBook struct {
	Name          string `json:"name"`
	Author        string `json:"author"`
	BookURL       string `json:"bookUrl"`
	URL           string `json:"url"`
	Source        string `json:"source"`
	SourceName    string `json:"sourceName"`
	TocURL        string `json:"tocUrl"`
	CoverURL      string `json:"coverUrl"`
	CoverFile     string `json:"coverFile"`
	LastChapter   string `json:"lastChapter"`
	LatestChapter string `json:"latestChapter"`
	WordCount     string `json:"wordCount"`
	Kind          string `json:"kind"`
	Intro         string `json:"intro"`
}

func normalizeRawSearchBook(root string, r rawWorkerSearchBook, fallbackSource string, shelfLookup map[string]string) SearchBookItem {
	bookURL := strings.TrimSpace(r.BookURL)
	if bookURL == "" {
		bookURL = strings.TrimSpace(r.URL)
	}
	source := strings.TrimSpace(r.Source)
	if source == "" {
		source = strings.TrimSpace(fallbackSource)
	}
	lastChap := strings.TrimSpace(r.LastChapter)
	if lastChap == "" {
		lastChap = strings.TrimSpace(r.LatestChapter)
	}
	safeCover := sanitizeUploadFilename(r.CoverFile)
	hasCover := coverFileExists(root, safeCover)
	shelfID, onShelf := matchShelfID(shelfLookup, source, bookURL)

	return SearchBookItem{
		Name:        strings.TrimSpace(r.Name),
		Author:      strings.TrimSpace(r.Author),
		BookURL:     bookURL,
		Source:      source,
		SourceName:  strings.TrimSpace(r.SourceName),
		TocURL:      strings.TrimSpace(r.TocURL),
		CoverURL:    strings.TrimSpace(r.CoverURL),
		CoverFile:   safeCover,
		HasCover:    hasCover,
		LastChapter: lastChap,
		WordCount:   strings.TrimSpace(r.WordCount),
		Kind:        strings.TrimSpace(r.Kind),
		Intro:       strings.TrimSpace(r.Intro),
		OnShelf:     onShelf,
		ShelfID:     shelfID,
	}
}

func parseWorkerSearchBatch(root string, raw json.RawMessage, fallbackSource string, sourceOffset int) ([]SearchBookItem, SearchBatchStats, int, bool, error) {
	var res struct {
		Books                []rawWorkerSearchBook `json:"books"`
		Items                []rawWorkerSearchBook `json:"items"`
		Total                int                   `json:"total"`
		Successful           int                   `json:"successful"`
		Failed               int                   `json:"failed"`
		Unfinished           int                   `json:"unfinished"`
		Truncated            bool                  `json:"truncated"`
		WebViewRequired      int                   `json:"webViewRequired"`
		JSTimedOut           int                   `json:"jsTimedOut"`
		LoginRequired        int                   `json:"loginRequired"`
		OversizedResponses   int                   `json:"oversizedResponses"`
		RateLimited          int                   `json:"rateLimited"`
		VerificationRequired int                   `json:"verificationRequired"`
		LoginCheckFailed     int                   `json:"loginCheckFailed"`
		NextSourceOffset     int                   `json:"nextSourceOffset"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, SearchBatchStats{}, 0, false, fmt.Errorf("解析搜索结果失败: %w", err)
	}

	rawBooks := res.Books
	if len(rawBooks) == 0 && len(res.Items) > 0 {
		rawBooks = res.Items
	}
	shelfLookup := buildShelfLookup(root)
	books := make([]SearchBookItem, 0, len(rawBooks))
	for _, rb := range rawBooks {
		item := normalizeRawSearchBook(root, rb, fallbackSource, shelfLookup)
		if item.Name == "" && item.BookURL == "" {
			continue
		}
		books = append(books, item)
	}

	stats := SearchBatchStats{
		Total:                res.Total,
		Successful:           res.Successful,
		Failed:               res.Failed,
		Unfinished:           res.Unfinished,
		Truncated:            res.Truncated,
		WebViewRequired:      res.WebViewRequired,
		JSTimedOut:           res.JSTimedOut,
		LoginRequired:        res.LoginRequired,
		OversizedResponses:   res.OversizedResponses,
		RateLimited:          res.RateLimited,
		VerificationRequired: res.VerificationRequired,
		LoginCheckFailed:     res.LoginCheckFailed,
	}

	nextOffset := res.NextSourceOffset
	hasMore := nextOffset > 0 && nextOffset > sourceOffset
	if !hasMore {
		nextOffset = 0
	}
	return books, stats, nextOffset, hasMore, nil
}

func parseWorkerDetail(root string, raw json.RawMessage, fallbackSource, fallbackBookURL string) (SearchBookItem, error) {
	var r rawWorkerSearchBook
	if err := json.Unmarshal(raw, &r); err != nil {
		return SearchBookItem{}, fmt.Errorf("解析书籍详情失败: %w", err)
	}
	if strings.TrimSpace(r.BookURL) == "" && strings.TrimSpace(r.URL) == "" {
		r.BookURL = fallbackBookURL
	}
	shelfLookup := buildShelfLookup(root)
	return normalizeRawSearchBook(root, r, fallbackSource, shelfLookup), nil
}

func parseWorkerToc(raw json.RawMessage) (int, []SearchTocChapter, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, []SearchTocChapter{}, nil
	}
	type rawChap struct {
		Title string `json:"title"`
		Name  string `json:"name"`
		URL   string `json:"url"`
		Href  string `json:"href"`
	}
	var rows []rawChap
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return 0, nil, fmt.Errorf("解析目录失败: %w", err)
		}
	} else {
		var obj struct {
			Chapters []rawChap `json:"chapters"`
			Items    []rawChap `json:"items"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return 0, nil, fmt.Errorf("解析目录失败: %w", err)
		}
		if len(obj.Chapters) > 0 {
			rows = obj.Chapters
		} else {
			rows = obj.Items
		}
	}
	total := len(rows)
	const maxChapters = 5000
	limit := total
	if limit > maxChapters {
		limit = maxChapters
	}
	chapters := make([]SearchTocChapter, 0, limit)
	for i := 0; i < limit; i++ {
		title := strings.TrimSpace(rows[i].Title)
		if title == "" {
			title = strings.TrimSpace(rows[i].Name)
		}
		u := strings.TrimSpace(rows[i].URL)
		if u == "" {
			u = strings.TrimSpace(rows[i].Href)
		}
		if title == "" && u == "" {
			continue
		}
		chapters = append(chapters, SearchTocChapter{Title: title, URL: u})
	}
	return total, chapters, nil
}

func (a *App) handleSearchSources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{"op": "sources"}, 15*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	items, err := parseWorkerSourcesList(rawRes)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	enabledCount := 0
	for _, it := range items {
		if it.Enabled {
			enabledCount++
		}
	}
	a.setCachedWorkerSources(enrichWorkerSourcesWithInbox(items, filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"total":        len(items),
		"enabledCount": enabledCount,
		"items":        items,
	})
}

func (a *App) handleBookSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Key          string `json:"key"`
		Source       string `json:"source"`
		Page         int    `json:"page"`
		SourceOffset int    `json:"sourceOffset"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" {
		writeJSONError(w, http.StatusBadRequest, "请输入搜索关键词")
		return
	}
	if utf8.RuneCountInString(key) > 120 {
		writeJSONError(w, http.StatusBadRequest, "搜索关键词过长（最多 120 字）")
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.SourceOffset < 0 {
		writeJSONError(w, http.StatusBadRequest, "无效的 sourceOffset 参数")
		return
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	searchCtx, cancel := a.beginActiveSearch(r.Context())
	defer cancel()

	if err := a.acquireOpLock(searchCtx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	sourceTrim := strings.TrimSpace(req.Source)
	var sourceField any = nil
	if sourceTrim != "" {
		sourceField = sourceTrim
	}
	workerReq := map[string]any{
		"op":     "search_sources",
		"source": sourceField,
		"key":    key,
		"page":   req.Page,
	}
	if req.SourceOffset > 0 {
		workerReq["sourceOffset"] = req.SourceOffset
	}

	rawRes, err := runAndDecodeWorkerOp(searchCtx, a.root, workerReq, 35*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	books, stats, nextOffset, hasMore, err := parseWorkerSearchBatch(a.root, rawRes, sourceTrim, req.SourceOffset)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"key":              key,
		"source":           sourceTrim,
		"page":             req.Page,
		"sourceOffset":     req.SourceOffset,
		"nextSourceOffset": nextOffset,
		"hasMore":          hasMore,
		"books":            books,
		"stats":            stats,
	})
}

func (a *App) handleBookSearchDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Source     string `json:"source"`
		BookURL    string `json:"bookUrl"`
		FetchCover *bool  `json:"fetchCover"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	source := strings.TrimSpace(req.Source)
	bookURL := strings.TrimSpace(req.BookURL)
	if source == "" || bookURL == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 source 或 bookUrl 参数")
		return
	}
	fetchCover := true
	if req.FetchCover != nil {
		fetchCover = *req.FetchCover
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	workerReq := map[string]any{
		"op":          "detail",
		"source":      source,
		"url":         bookURL,
		"fetch_cover": fetchCover,
	}
	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, workerReq, 25*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	book, err := parseWorkerDetail(a.root, rawRes, source, bookURL)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"book":    book,
		"onShelf": book.OnShelf,
		"shelfId": book.ShelfID,
	})
}

func (a *App) handleBookSearchToc(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Source     string `json:"source"`
		TocURL     string `json:"tocUrl"`
		BookURL    string `json:"bookUrl"`
		BookName   string `json:"bookName"`
		BookAuthor string `json:"bookAuthor"`
		Refresh    bool   `json:"refresh"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	source := strings.TrimSpace(req.Source)
	bookURL := strings.TrimSpace(req.BookURL)
	tocURL := strings.TrimSpace(req.TocURL)
	if tocURL == "" {
		tocURL = bookURL
	}
	if source == "" || tocURL == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 source 或目录链接参数")
		return
	}
	if bookURL == "" {
		bookURL = tocURL
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	workerReq := map[string]any{
		"op":       "toc",
		"source":   source,
		"url":      tocURL,
		"book_url": bookURL,
	}
	if bn := strings.TrimSpace(req.BookName); bn != "" {
		workerReq["book_name"] = bn
	}
	if ba := strings.TrimSpace(req.BookAuthor); ba != "" {
		workerReq["book_author"] = ba
	}
	if req.Refresh {
		workerReq["refresh"] = true
	}
	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, workerReq, 25*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	total, chapters, err := parseWorkerToc(rawRes)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"total":    total,
		"chapters": chapters,
	})
}

func (a *App) handleBookSearchAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Source    string `json:"source"`
		Name      string `json:"name"`
		Author    string `json:"author"`
		BookURL   string `json:"bookUrl"`
		TocURL    string `json:"tocUrl"`
		CoverFile string `json:"coverFile"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	source := strings.TrimSpace(req.Source)
	bookURL := strings.TrimSpace(req.BookURL)
	name := strings.TrimSpace(req.Name)
	author := strings.TrimSpace(req.Author)
	tocURL := strings.TrimSpace(req.TocURL)
	coverFile := sanitizeUploadFilename(req.CoverFile)
	if source == "" || bookURL == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 source 或 bookUrl 参数")
		return
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	// Ensure tocUrl (and coverFile if missing) by querying detail transparently when needed.
	if tocURL == "" || name == "" {
		detailReq := map[string]any{
			"op":          "detail",
			"source":      source,
			"url":         bookURL,
			"fetch_cover": true,
		}
		rawDetail, err := runAndDecodeWorkerOp(r.Context(), a.root, detailReq, 25*time.Second)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		detailBook, err := parseWorkerDetail(a.root, rawDetail, source, bookURL)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		if tocURL == "" {
			tocURL = detailBook.TocURL
		}
		if name == "" {
			name = detailBook.Name
		}
		if author == "" {
			author = detailBook.Author
		}
		if coverFile == "" {
			coverFile = detailBook.CoverFile
		}
	}
	if tocURL == "" {
		tocURL = bookURL
	}
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "无法获取书名，暂不能加入书架")
		return
	}

	addReq := map[string]any{
		"op": "add_book",
		"book": map[string]any{
			"source":    source,
			"name":      name,
			"author":    author,
			"bookUrl":   bookURL,
			"tocUrl":    tocURL,
			"coverFile": coverFile,
		},
	}
	rawAdd, err := runAndDecodeWorkerOp(r.Context(), a.root, addReq, 15*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	var addRes struct {
		ID        string `json:"id"`
		Added     *bool  `json:"added"`
		Source    string `json:"source"`
		BookURL   string `json:"bookUrl"`
		TocURL    string `json:"tocUrl"`
		CoverFile string `json:"coverFile"`
	}
	if err := json.Unmarshal(rawAdd, &addRes); err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("解析加入书架结果失败: %v", err))
		return
	}
	added := true
	if addRes.Added != nil {
		added = *addRes.Added
	}
	finalCover := sanitizeUploadFilename(addRes.CoverFile)
	if finalCover == "" {
		finalCover = coverFile
	}
	finalToc := strings.TrimSpace(addRes.TocURL)
	if finalToc == "" {
		finalToc = tocURL
	}
	finalBookURL := strings.TrimSpace(addRes.BookURL)
	if finalBookURL == "" {
		finalBookURL = bookURL
	}
	finalSource := strings.TrimSpace(addRes.Source)
	if finalSource == "" {
		finalSource = source
	}

	a.invalidateStatusCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"id":            strings.TrimSpace(addRes.ID),
		"added":         added,
		"source":        finalSource,
		"bookUrl":       finalBookURL,
		"tocUrl":        finalToc,
		"coverFile":     finalCover,
		"hasCover":      coverFileExists(a.root, finalCover),
		"legadoRunning": isLegadoRunningFn(),
	})
}

func (a *App) handleBookSearchPreviewLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeJSONError(w, http.StatusBadRequest, "请粘贴书籍链接或分享文本")
		return
	}
	if utf8.RuneCountInString(text) > 2000 {
		writeJSONError(w, http.StatusBadRequest, "输入内容过长（最多 2000 字）")
		return
	}

	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":   "preview_book_link",
		"text": text,
	}, 25*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	book, err := parseWorkerDetail(a.root, rawRes, "", "")
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if book.Name == "" && book.BookURL == "" {
		writeJSONError(w, http.StatusNotFound, "未能从该链接匹配到书籍，请检查书源或链接格式")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"book":    book,
		"onShelf": book.OnShelf,
		"shelfId": book.ShelfID,
	})
}
