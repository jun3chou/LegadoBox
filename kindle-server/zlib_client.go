package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	zlibDefaultUA        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	zlibEAPITimeout      = 25 * time.Second
	zlibProbeTimeout     = 10 * time.Second
	zlibStallTimeout     = 90 * time.Second
	zlibMaxEAPIBytes     = 4 << 20
	zlibMaxCoverBytes    = 1 << 20
	zlibMaxProbeBytes    = 64 << 10
	zlibDownloadRetries  = 2
	zlibSearchPageLimit  = 12
	zlibWebPagePeekBytes = 8 << 10
)

var (
	zlibChallengeRe     = regexp.MustCompile(`'([0-9A-Fa-f]{40})','c_token=`)
	zlibDiamWallTitleRe = regexp.MustCompile(`(?is)<title[^>]*>[^<]*diamwall[^<]*</title>`)
	zlibFilenameCleanRe = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
	zlibMultiSpaceRe    = regexp.MustCompile(`\s+`)
	zlibHTMLBreakRe     = regexp.MustCompile(`(?i)<(?:br\s*/?|/p|/div|/li)>`)
	zlibHTMLTagRe       = regexp.MustCompile(`<[^>]+>`)

	zlibRetryBaseDelay = 600 * time.Millisecond

	// zlibTransportFactory allows tests to inject a custom RoundTripper (e.g. httptest TLS client).
	zlibTransportFactory func(proxyURL string) (http.RoundTripper, error)
)

type zlibFailoverError struct {
	Err        error
	CanFailover bool
}

func (e *zlibFailoverError) Error() string {
	return e.Err.Error()
}

func (e *zlibFailoverError) Unwrap() error {
	return e.Err
}

type ZLibProbeResult struct {
	Input     string `json:"input,omitempty"`
	Domain    string `json:"domain"`
	OK        bool   `json:"ok"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latencyMs,omitempty"`
	Message   string `json:"message"`
}

type ZLibBook struct {
	ID         string `json:"id"`
	Hash       string `json:"hash"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	Year       string `json:"year,omitempty"`
	Extension  string `json:"extension"`
	Filesize   string `json:"filesize,omitempty"`
	Publisher  string `json:"publisher,omitempty"`
	Language   string `json:"language,omitempty"`
	Cover      string `json:"cover,omitempty"`
	DownloadDL string `json:"dl,omitempty"`
	OnShelf    bool   `json:"onShelf,omitempty"`
}

type ZLibSearchResult struct {
	Books        []ZLibBook `json:"books"`
	Page         int        `json:"page"`
	TotalPages   int        `json:"totalPages"`
	ActiveDomain string     `json:"activeDomain"`
}

type ZLibBookDetail struct {
	ID          string `json:"id"`
	Hash        string `json:"hash"`
	Title       string `json:"title"`
	Author      string `json:"author,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	Year        string `json:"year,omitempty"`
	Language    string `json:"language,omitempty"`
	Extension   string `json:"extension,omitempty"`
	Filesize    string `json:"filesize,omitempty"`
	Pages       string `json:"pages,omitempty"`
	ISBN        string `json:"isbn,omitempty"`
	Description string `json:"description,omitempty"`
	Cover       string `json:"cover,omitempty"`
	OnShelf     bool   `json:"onShelf,omitempty"`
}

type ZLibProfileResult struct {
	Quota        ZLibQuota
	AccountLabel string
	ActiveDomain string
}

type zlibEAPIBook struct {
	ID             any    `json:"id"`
	Hash           string `json:"hash"`
	Title          string `json:"title"`
	Author         string `json:"author"`
	Year           any    `json:"year"`
	Cover          string `json:"cover"`
	Publisher      string `json:"publisher"`
	Language       string `json:"language"`
	Extension      string `json:"extension"`
	Filesize       any    `json:"filesize"`
	FilesizeString string `json:"filesizeString"`
	DownloadPath   string `json:"dl"`
}

func buildZLibTransport(proxyURL string) (http.RoundTripper, error) {
	if zlibTransportFactory != nil {
		return zlibTransportFactory(proxyURL)
	}
	var proxyFunc func(*http.Request) (*url.URL, error)
	trimmed := strings.TrimSpace(proxyURL)
	if trimmed != "" {
		valid, err := validateZLibProxyURL(trimmed)
		if err != nil {
			return nil, err
		}
		u, err := url.Parse(valid)
		if err != nil {
			return nil, err
		}
		proxyFunc = http.ProxyURL(u)
	} else {
		proxyFunc = http.ProxyFromEnvironment
	}
	return &http.Transport{
		Proxy: proxyFunc,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			RootCAs:    mergedRootCAs(),
			MinVersion: tls.VersionTLS12,
		},
	}, nil
}

func newZLibHTTPClient(proxyURL string, timeout time.Duration, checkRedirect func(*http.Request, []*http.Request) error) (*http.Client, error) {
	tr, err := buildZLibTransport(proxyURL)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     tr,
		CheckRedirect: checkRedirect,
	}, nil
}

func zlibSanitizedRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("重定向次数过多")
	}
	if len(via) > 0 {
		prev := via[0].URL
		if !strings.EqualFold(req.URL.Host, prev.Host) || !strings.EqualFold(req.URL.Scheme, prev.Scheme) {
			req.Header.Del("Cookie")
			req.Header.Del("Authorization")
			req.Header.Del("remix-userid")
			req.Header.Del("remix-userkey")
		}
	}
	return nil
}

func zlibSameSiteHost(a, b string) bool {
	ha := strings.ToLower(strings.TrimSuffix(strings.Split(a, ":")[0], "."))
	hb := strings.ToLower(strings.TrimSuffix(strings.Split(b, ":")[0], "."))
	if ha == "" || hb == "" {
		return false
	}
	if ha == hb {
		return true
	}
	return strings.HasSuffix(ha, "."+hb) || strings.HasSuffix(hb, "."+ha)
}

func zlibEAPIRequest(ctx context.Context, proxyURL, domain, method, reqPath string, form url.Values, userID, userKey string) ([]byte, error) {
	return zlibJSONRequest(ctx, proxyURL, domain, method, reqPath, form, userID, userKey, zlibMaxEAPIBytes)
}

func zlibJSONRequest(ctx context.Context, proxyURL, domain, method, reqPath string, form url.Values, userID, userKey string, maxBytes int64) ([]byte, error) {
	client, err := newZLibHTTPClient(proxyURL, zlibEAPITimeout, func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	})
	if err != nil {
		return nil, err
	}

	endpoint := strings.TrimRight(domain, "/") + reqPath
	if method == http.MethodGet && len(form) > 0 {
		endpoint += "?" + form.Encode()
	}
	encodedForm := ""
	if method != http.MethodGet && len(form) > 0 {
		encodedForm = form.Encode()
	}

	currentURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	originHost := currentURL.Host
	seen := make(map[string]struct{})
	sawDiamWall := false

	for hops := 0; hops < 6; hops++ {
		uStr := currentURL.String()
		if _, exists := seen[uStr]; exists {
			if sawDiamWall {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 触发反爬重定向拦截，请更换镜像或代理", domain), CanFailover: true}
			}
			return nil, &zlibFailoverError{Err: fmt.Errorf("%s 发生重定向循环", domain), CanFailover: true}
		}
		seen[uStr] = struct{}{}

		var bodyReader io.Reader
		if method != http.MethodGet && encodedForm != "" {
			bodyReader = strings.NewReader(encodedForm)
		}

		req, err := http.NewRequestWithContext(ctx, method, uStr, bodyReader)
		if err != nil {
			return nil, err
		}
		if method != http.MethodGet {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("source", "android")
		req.Header.Set("User-Agent", zlibDefaultUA)

		if strings.TrimSpace(userID) != "" && strings.TrimSpace(userKey) != "" && zlibSameSiteHost(currentURL.Host, originHost) {
			req.Header.Set("remix-userid", userID)
			req.Header.Set("remix-userkey", userKey)
			req.AddCookie(&http.Cookie{Name: "remix_userid", Value: userID})
			req.AddCookie(&http.Cookie{Name: "remix_userkey", Value: userKey})
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, &zlibFailoverError{Err: fmt.Errorf("连接 %s 失败: %w", domain, err), CanFailover: true}
		}

		if zlibHasDiamWallCookie(resp) {
			sawDiamWall = true
		}

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc, locErr := resp.Location()
			body, _ := io.ReadAll(io.LimitReader(resp.Body, zlibMaxProbeBytes))
			resp.Body.Close()
			if zlibIsDiamWallResponse(resp, body) {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 触发风控拦截，请更换镜像或代理", domain), CanFailover: true}
			}
			if locErr != nil || loc == nil {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 返回无效重定向（HTTP %d）", domain, resp.StatusCode), CanFailover: true}
			}
			nextURL := currentURL.ResolveReference(loc)
			if !strings.EqualFold(nextURL.Scheme, "https") {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 重定向到非 HTTPS 地址", domain), CanFailover: true}
			}
			if !zlibSameSiteHost(nextURL.Host, originHost) {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 跨站跳转到 %s，已中断以保护账号安全", domain, nextURL.Host), CanFailover: true}
			}
			currentURL = nextURL
			continue
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		resp.Body.Close()
		if err != nil {
			return nil, &zlibFailoverError{Err: fmt.Errorf("读取 %s 响应失败: %w", domain, err), CanFailover: true}
		}
		if int64(len(body)) > maxBytes {
			return nil, &zlibFailoverError{Err: fmt.Errorf("%s 返回数据过大", domain), CanFailover: true}
		}

		if zlibIsDiamWallResponse(resp, body) || (zlibIsHTMLContentType(resp.Header.Get("Content-Type")) && zlibIsChallengeHTML(string(body))) {
			return nil, &zlibFailoverError{Err: fmt.Errorf("%s 触发风控拦截，请更换镜像或代理", domain), CanFailover: true}
		}

		if resp.StatusCode == http.StatusNotFound {
			return nil, &zlibFailoverError{Err: fmt.Errorf("%s 不支持客户端接口（HTTP 404），请更换其他镜像", domain), CanFailover: true}
		}

		if resp.StatusCode >= 500 {
			if !zlibLooksLikeJSONEnvelope(body) {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 服务异常（HTTP %d）", domain, resp.StatusCode), CanFailover: true}
			}
		} else if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if !zlibLooksLikeJSONEnvelope(body) {
				return nil, &zlibFailoverError{Err: fmt.Errorf("%s 请求失败（HTTP %d）", domain, resp.StatusCode), CanFailover: resp.StatusCode == 403 || resp.StatusCode == 429}
			}
		}

		return body, nil
	}

	return nil, &zlibFailoverError{Err: fmt.Errorf("%s 重定向次数过多", domain), CanFailover: true}
}

func zlibLooksLikeJSONEnvelope(body []byte) bool {
	trimmed := strings.TrimSpace(string(body))
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var obj map[string]any
	return json.Unmarshal([]byte(trimmed), &obj) == nil
}

func zlibIsHTMLContentType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mt == "text/html" || mt == "application/xhtml+xml"
}

func zlibIsChallengeHTML(html string) bool {
	return len(html) < 20000 && zlibChallengeRe.MatchString(html)
}

func zlibHasDiamWallCookie(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	for _, c := range resp.Cookies() {
		if c.Name == "__diamwall" {
			return true
		}
	}
	return false
}

func zlibIsDiamWallResponse(resp *http.Response, body []byte) bool {
	if zlibHasDiamWallCookie(resp) {
		return true
	}
	if resp != nil && zlibIsHTMLContentType(resp.Header.Get("Content-Type")) && zlibDiamWallTitleRe.Match(body) {
		return true
	}
	return false
}

func probeZLibDomain(ctx context.Context, domain, proxyURL string) ZLibProbeResult {
	rawInput := strings.TrimSpace(domain)
	norm, err := normalizeSingleZLibDomain(rawInput)
	if err != nil {
		return ZLibProbeResult{Input: rawInput, Domain: rawInput, OK: false, Status: "invalid", Message: err.Error()}
	}
	res := ZLibProbeResult{Input: rawInput, Domain: norm}
	probeCtx, cancel := context.WithTimeout(ctx, zlibProbeTimeout)
	defer cancel()

	client, err := newZLibHTTPClient(proxyURL, zlibProbeTimeout, func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	})
	if err != nil {
		res.Status = "proxy_error"
		res.Message = err.Error()
		return res
	}

	start := time.Now()
	current, err := url.Parse(norm + "/eapi/info/domains")
	if err != nil {
		res.Status = "invalid"
		res.Message = err.Error()
		return res
	}

	sawDiamWall := false
	seen := make(map[string]struct{})
	for redirects := 0; redirects < 6; redirects++ {
		uStr := current.String()
		if _, exists := seen[uStr]; exists {
			res.Status = "blocked"
			if sawDiamWall {
				res.Message = "被反爬重定向拦截"
			} else {
				res.Message = "发生重定向循环"
			}
			return res
		}
		seen[uStr] = struct{}{}

		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, uStr, nil)
		if err != nil {
			res.Status = "invalid"
			res.Message = err.Error()
			return res
		}
		req.Header.Set("User-Agent", zlibDefaultUA)
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			res.Status = "unreachable"
			res.Message = "连接超时或不可达"
			return res
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, zlibMaxProbeBytes))
		resp.Body.Close()
		if readErr != nil {
			res.Status = "unreachable"
			res.Message = "读取响应失败"
			return res
		}

		if zlibHasDiamWallCookie(resp) {
			sawDiamWall = true
		}
		if zlibIsDiamWallResponse(resp, body) || zlibIsChallengeHTML(string(body)) {
			res.Status = "blocked"
			res.Message = "触发风控拦截"
			return res
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			var info struct {
				Success int `json:"success"`
			}
			if err := json.Unmarshal(body, &info); err != nil || info.Success != 1 {
				res.Status = "invalid_api"
				res.Message = "接口响应异常"
				return res
			}
			res.OK = true
			res.Status = "ok"
			res.LatencyMs = time.Since(start).Milliseconds()
			res.Message = fmt.Sprintf("可用 · %dms", res.LatencyMs)
			return res
		}

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc, err := resp.Location()
			if err != nil || loc == nil {
				res.Status = "error"
				res.Message = fmt.Sprintf("HTTP %d", resp.StatusCode)
				return res
			}
			current = current.ResolveReference(loc)
			continue
		}

		if resp.StatusCode == http.StatusNotFound {
			res.Status = "http_404"
			res.Message = "不支持客户端接口（HTTP 404）"
			return res
		}

		res.Status = "http_error"
		res.Message = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return res
	}

	res.Status = "redirect_loop"
	res.Message = "重定向次数过多"
	return res
}

func probeZLibDomains(ctx context.Context, domains []string, proxyURL string) []ZLibProbeResult {
	results := make([]ZLibProbeResult, len(domains))
	var wg sync.WaitGroup
	for i, d := range domains {
		wg.Add(1)
		go func(idx int, raw string) {
			defer wg.Done()
			results[idx] = probeZLibDomain(ctx, raw, proxyURL)
		}(i, d)
	}
	wg.Wait()
	return results
}

func loginZLibPassword(ctx context.Context, domains []string, proxyURL, email, password string) (userID, userKey, activeDomain string, err error) {
	if len(domains) == 0 {
		return "", "", "", errors.New("请先填写至少一个服务地址")
	}
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return "", "", "", errors.New("请输入邮箱和密码")
	}

	var lastErr error
	for _, domain := range domains {
		body, reqErr := zlibEAPIRequest(ctx, proxyURL, domain, http.MethodPost, "/eapi/user/login", url.Values{
			"email":    {email},
			"password": {password},
		}, "", "")
		if reqErr != nil {
			lastErr = reqErr
			var fo *zlibFailoverError
			if errors.As(reqErr, &fo) && fo.CanFailover {
				continue
			}
			return "", "", "", reqErr
		}

		var result struct {
			Success int    `json:"success"`
			Error   string `json:"error"`
			User    struct {
				ID             json.Number `json:"id"`
				RemixUserKey   string      `json:"remix_userkey"`
				LegacyRemixKey string      `json:"remix_user_key"`
			} `json:"user"`
		}
		if decErr := json.Unmarshal(body, &result); decErr != nil {
			lastErr = fmt.Errorf("%s 返回格式异常", domain)
			continue
		}
		if result.Success != 1 {
			msg := strings.TrimSpace(result.Error)
			if msg == "" {
				msg = "账号或密码错误"
			}
			return "", "", "", errors.New(msg)
		}
		key := strings.TrimSpace(result.User.RemixUserKey)
		if key == "" {
			key = strings.TrimSpace(result.User.LegacyRemixKey)
		}
		uid := strings.TrimSpace(result.User.ID.String())
		if uid == "" || key == "" {
			return "", "", "", errors.New("登录成功但未返回有效会话凭证，请改用 Cookie 导入")
		}
		return uid, key, domain, nil
	}
	if lastErr != nil {
		return "", "", "", lastErr
	}
	return "", "", "", errors.New("所有服务地址均不可用")
}

func fetchZLibProfile(ctx context.Context, domains []string, proxyURL, userID, userKey string) (ZLibProfileResult, error) {
	if len(domains) == 0 {
		return ZLibProfileResult{}, errors.New("请先配置至少一个服务地址")
	}
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(userKey) == "" {
		return ZLibProfileResult{}, errors.New("尚未登录 Z-Library")
	}

	var lastErr error
	for _, domain := range domains {
		body, reqErr := zlibEAPIRequest(ctx, proxyURL, domain, http.MethodGet, "/eapi/user/profile", nil, userID, userKey)
		if reqErr != nil {
			lastErr = reqErr
			var fo *zlibFailoverError
			if errors.As(reqErr, &fo) && fo.CanFailover {
				continue
			}
			return ZLibProfileResult{}, reqErr
		}

		var result struct {
			Success int    `json:"success"`
			Error   string `json:"error"`
			User    *struct {
				ID                  any    `json:"id"`
				Name                string `json:"name"`
				Email               string `json:"email"`
				DownloadsToday      any    `json:"downloads_today"`
				DownloadsLimit      any    `json:"downloads_limit"`
				DailyDownloadsCount any    `json:"dailyDownloadsCount"`
				DailyDownloadLimit  any    `json:"dailyDownloadLimit"`
			} `json:"user"`
		}
		if decErr := json.Unmarshal(body, &result); decErr != nil {
			lastErr = fmt.Errorf("%s 账号信息解析失败", domain)
			continue
		}
		if result.Success != 1 || result.User == nil {
			msg := strings.TrimSpace(result.Error)
			if msg == "" {
				msg = "登录凭证已失效，请重新登录"
			}
			return ZLibProfileResult{}, errors.New(msg)
		}

		todayRaw := result.User.DownloadsToday
		if todayRaw == nil {
			todayRaw = result.User.DailyDownloadsCount
		}
		limitRaw := result.User.DownloadsLimit
		if limitRaw == nil {
			limitRaw = result.User.DailyDownloadLimit
		}
		used := zlibAnyInt(todayRaw)
		limit := zlibAnyInt(limitRaw)
		rem := limit - used
		if rem < 0 {
			rem = 0
		}
		return ZLibProfileResult{
			Quota: ZLibQuota{
				Used:      used,
				Limit:     limit,
				Remaining: rem,
				Known:     limitRaw != nil,
				UpdatedAt: time.Now().Unix(),
			},
			AccountLabel: maskZLibAccount(result.User.Email, result.User.Name, zlibAnyString(result.User.ID)),
			ActiveDomain: domain,
		}, nil
	}
	if lastErr != nil {
		return ZLibProfileResult{}, lastErr
	}
	return ZLibProfileResult{}, errors.New("所有服务地址均不可用")
}

func searchZLibBooks(ctx context.Context, cfg ZLibConfig, query, extFilter string, page int) (ZLibSearchResult, error) {
	domains := orderedZLibDomains(cfg)
	if len(domains) == 0 {
		return ZLibSearchResult{}, errors.New("请先配置至少一个服务地址")
	}
	if strings.TrimSpace(cfg.RemixUserID) == "" || strings.TrimSpace(cfg.RemixUserKey) == "" {
		return ZLibSearchResult{}, errors.New("请先登录 Z-Library")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return ZLibSearchResult{}, errors.New("请输入搜索关键词")
	}
	if page <= 0 {
		page = 1
	}

	values := url.Values{
		"message": {query},
		"page":    {strconv.Itoa(page)},
		"limit":   {strconv.Itoa(zlibSearchPageLimit)},
	}
	switch strings.ToLower(strings.TrimSpace(extFilter)) {
	case "", "epub":
		values.Add("extensions[]", "epub")
	case "kindle":
		values.Add("extensions[]", "azw3")
		values.Add("extensions[]", "mobi")
	case "pdf":
		values.Add("extensions[]", "pdf")
	case "all":
	default:
		values.Add("extensions[]", strings.ToLower(strings.TrimSpace(extFilter)))
	}

	var lastErr error
	for _, domain := range domains {
		body, reqErr := zlibEAPIRequest(ctx, cfg.ProxyURL, domain, http.MethodPost, "/eapi/book/search", values, cfg.RemixUserID, cfg.RemixUserKey)
		if reqErr != nil {
			lastErr = reqErr
			var fo *zlibFailoverError
			if errors.As(reqErr, &fo) && fo.CanFailover {
				continue
			}
			return ZLibSearchResult{}, reqErr
		}

		var result struct {
			Success    int            `json:"success"`
			Error      string         `json:"error"`
			Books      []zlibEAPIBook `json:"books"`
			Pagination struct {
				Current    int `json:"current"`
				TotalPages int `json:"total_pages"`
			} `json:"pagination"`
		}
		if decErr := json.Unmarshal(body, &result); decErr != nil {
			lastErr = fmt.Errorf("%s 搜索响应解析失败", domain)
			continue
		}
		if result.Success != 1 {
			msg := strings.TrimSpace(result.Error)
			if msg == "" {
				msg = "搜索失败"
			}
			return ZLibSearchResult{}, errors.New(msg)
		}

		books := parseZLibEAPIBooks(result.Books, domain)
		cur := result.Pagination.Current
		if cur <= 0 {
			cur = page
		}
		total := result.Pagination.TotalPages
		if total < cur && len(books) > 0 {
			total = cur
		}
		return ZLibSearchResult{
			Books:        books,
			Page:         cur,
			TotalPages:   total,
			ActiveDomain: domain,
		}, nil
	}
	if lastErr != nil {
		return ZLibSearchResult{}, lastErr
	}
	return ZLibSearchResult{}, errors.New("所有服务地址均不可用")
}

func parseZLibEAPIBooks(raw []zlibEAPIBook, domain string) []ZLibBook {
	books := make([]ZLibBook, 0, len(raw))
	for _, item := range raw {
		id := zlibAnyString(item.ID)
		hash := strings.TrimSpace(item.Hash)
		if id == "" || hash == "" {
			continue
		}
		ext := strings.ToUpper(strings.TrimSpace(item.Extension))
		if ext == "" {
			ext = "EPUB"
		}
		sizeStr := strings.TrimSpace(item.FilesizeString)
		if sizeStr == "" {
			if n := zlibAnyInt(item.Filesize); n > 0 {
				sizeStr = formatBytesCompact(int64(n))
			}
		}
		books = append(books, ZLibBook{
			ID:         id,
			Hash:       hash,
			Title:      strings.TrimSpace(item.Title),
			Author:     strings.TrimSpace(item.Author),
			Year:       zlibCleanYear(zlibAnyString(item.Year)),
			Extension:  ext,
			Filesize:   sizeStr,
			Publisher:  zlibCleanPublisher(item.Publisher),
			Language:   zlibNormalizeLanguageTag(item.Language),
			Cover:      normalizeZLibCoverURL(item.Cover, domain),
			DownloadDL: strings.TrimSpace(item.DownloadPath),
		})
	}
	return books
}

func zlibStripHTML(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = zlibHTMLBreakRe.ReplaceAllString(s, "\n")
	s = zlibHTMLTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	blankStreak := 0
	for _, line := range lines {
		t := strings.TrimSpace(zlibMultiSpaceRe.ReplaceAllString(line, " "))
		if t == "" {
			if len(cleaned) > 0 && blankStreak == 0 {
				cleaned = append(cleaned, "")
			}
			blankStreak++
			continue
		}
		blankStreak = 0
		cleaned = append(cleaned, t)
	}
	out := strings.TrimSpace(strings.Join(cleaned, "\n"))
	runes := []rune(out)
	if len(runes) > 2000 {
		out = strings.TrimSpace(string(runes[:2000])) + "…"
	}
	return out
}

func fetchZLibBookDetail(ctx context.Context, cfg ZLibConfig, bookID, bookHash string) (ZLibBookDetail, string, error) {
	domains := orderedZLibDomains(cfg)
	if len(domains) == 0 {
		return ZLibBookDetail{}, "", errors.New("请先配置至少一个服务地址")
	}
	if strings.TrimSpace(cfg.RemixUserID) == "" || strings.TrimSpace(cfg.RemixUserKey) == "" {
		return ZLibBookDetail{}, "", errors.New("请先登录 Z-Library")
	}
	bookID = strings.TrimSpace(bookID)
	bookHash = strings.TrimSpace(bookHash)
	if bookID == "" || bookHash == "" {
		return ZLibBookDetail{}, "", errors.New("缺少书籍标识")
	}

	apiPath := fmt.Sprintf("/eapi/book/%s/%s", url.PathEscape(bookID), url.PathEscape(bookHash))
	var lastErr error
	for _, domain := range domains {
		body, reqErr := zlibEAPIRequest(ctx, cfg.ProxyURL, domain, http.MethodGet, apiPath, nil, cfg.RemixUserID, cfg.RemixUserKey)
		if reqErr != nil {
			lastErr = reqErr
			var fo *zlibFailoverError
			if errors.As(reqErr, &fo) && fo.CanFailover {
				continue
			}
			return ZLibBookDetail{}, "", reqErr
		}
		var result struct {
			Success int    `json:"success"`
			Error   string `json:"error"`
			Book    *struct {
				ID             any               `json:"id"`
				Hash           string            `json:"hash"`
				Title          string            `json:"title"`
				Author         string            `json:"author"`
				Authors        []json.RawMessage `json:"authors"`
				Publisher      string            `json:"publisher"`
				Year           any               `json:"year"`
				Language       string            `json:"language"`
				Extension      string            `json:"extension"`
				Filesize       any               `json:"filesize"`
				FilesizeString string            `json:"filesizeString"`
				Pages          any               `json:"pages"`
				Identifier     string            `json:"identifier"`
				ISBN           string            `json:"isbn"`
				ISBN13         string            `json:"isbn13"`
				ISBN10         string            `json:"isbn10"`
				Description    string            `json:"description"`
				Cover          string            `json:"cover"`
			} `json:"book"`
		}
		if decErr := json.Unmarshal(body, &result); decErr != nil {
			lastErr = fmt.Errorf("%s 书籍详情解析失败", domain)
			continue
		}
		if result.Success != 1 || result.Book == nil {
			msg := strings.TrimSpace(result.Error)
			if msg == "" {
				msg = "获取书籍详情失败"
			}
			return ZLibBookDetail{}, "", errors.New(msg)
		}
		b := result.Book
		author := strings.TrimSpace(b.Author)
		if author == "" && len(b.Authors) > 0 {
			var names []string
			for _, raw := range b.Authors {
				var s string
				if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
					names = append(names, strings.TrimSpace(s))
					continue
				}
				var obj struct {
					Author string `json:"author"`
					Name   string `json:"name"`
				}
				if json.Unmarshal(raw, &obj) == nil {
					if aName := strings.TrimSpace(obj.Author); aName != "" {
						names = append(names, aName)
					} else if aName := strings.TrimSpace(obj.Name); aName != "" {
						names = append(names, aName)
					}
				}
			}
			author = strings.Join(names, ", ")
		}
		isbn := strings.TrimSpace(b.ISBN13)
		if isbn == "" {
			isbn = strings.TrimSpace(b.ISBN)
		}
		if isbn == "" {
			isbn = strings.TrimSpace(b.ISBN10)
		}
		if isbn == "" {
			isbn = strings.TrimSpace(b.Identifier)
		}
		sizeStr := strings.TrimSpace(b.FilesizeString)
		if sizeStr == "" {
			if n := zlibAnyInt(b.Filesize); n > 0 {
				sizeStr = formatBytesCompact(int64(n))
			}
		}
		idOut := zlibAnyString(b.ID)
		if idOut == "" {
			idOut = bookID
		}
		hashOut := strings.TrimSpace(b.Hash)
		if hashOut == "" {
			hashOut = bookHash
		}
		return ZLibBookDetail{
			ID:          idOut,
			Hash:        hashOut,
			Title:       strings.TrimSpace(b.Title),
			Author:      author,
			Publisher:   zlibCleanPublisher(b.Publisher),
			Year:        zlibCleanYear(zlibAnyString(b.Year)),
			Language:    zlibNormalizeLanguageTag(b.Language),
			Extension:   strings.ToUpper(strings.TrimSpace(b.Extension)),
			Filesize:    sizeStr,
			Pages:       zlibCleanYear(zlibAnyString(b.Pages)),
			ISBN:        isbn,
			Description: zlibStripHTML(b.Description),
			Cover:       normalizeZLibCoverURL(b.Cover, domain),
		}, domain, nil
	}
	if lastErr != nil {
		return ZLibBookDetail{}, "", lastErr
	}
	return ZLibBookDetail{}, "", errors.New("所有服务地址均不可用")
}

func fetchZLibDownloadedBooks(ctx context.Context, cfg ZLibConfig, page, limit int) (ZLibSearchResult, error) {
	domains := orderedZLibDomains(cfg)
	if len(domains) == 0 {
		return ZLibSearchResult{}, errors.New("请先配置至少一个服务地址")
	}
	if strings.TrimSpace(cfg.RemixUserID) == "" || strings.TrimSpace(cfg.RemixUserKey) == "" {
		return ZLibSearchResult{}, errors.New("请先登录 Z-Library")
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 20 {
		limit = 10
	}

	apiPath := fmt.Sprintf("/eapi/user/book/downloaded?page=%d&limit=%d&order=date_saved", page, limit)
	var lastErr error
	for _, domain := range domains {
		body, reqErr := zlibEAPIRequest(ctx, cfg.ProxyURL, domain, http.MethodGet, apiPath, nil, cfg.RemixUserID, cfg.RemixUserKey)
		if reqErr != nil {
			lastErr = reqErr
			var fo *zlibFailoverError
			if errors.As(reqErr, &fo) && fo.CanFailover {
				continue
			}
			return ZLibSearchResult{}, reqErr
		}
		var result struct {
			Success    int            `json:"success"`
			Error      string         `json:"error"`
			Books      []zlibEAPIBook `json:"books"`
			Pagination struct {
				Current    int `json:"current"`
				TotalPages int `json:"total_pages"`
			} `json:"pagination"`
		}
		if decErr := json.Unmarshal(body, &result); decErr != nil {
			lastErr = fmt.Errorf("%s 下载记录解析失败", domain)
			continue
		}
		if result.Success != 1 {
			msg := strings.TrimSpace(result.Error)
			if msg == "" {
				msg = "获取下载记录失败"
			}
			return ZLibSearchResult{}, errors.New(msg)
		}
		books := parseZLibEAPIBooks(result.Books, domain)
		cur := result.Pagination.Current
		if cur <= 0 {
			cur = page
		}
		total := result.Pagination.TotalPages
		if total < cur && len(books) > 0 {
			total = cur
		}
		return ZLibSearchResult{
			Books:        books,
			Page:         cur,
			TotalPages:   total,
			ActiveDomain: domain,
		}, nil
	}
	if lastErr != nil {
		return ZLibSearchResult{}, lastErr
	}
	return ZLibSearchResult{}, errors.New("所有服务地址均不可用")
}

func resolveZLibFileURL(ctx context.Context, cfg ZLibConfig, bookID, bookHash string) (downloadURL, activeDomain string, err error) {
	domains := orderedZLibDomains(cfg)
	if len(domains) == 0 {
		return "", "", errors.New("请先配置服务地址")
	}
	filePath := "/eapi/book/" + url.PathEscape(strings.TrimSpace(bookID)) + "/" + url.PathEscape(strings.TrimSpace(bookHash)) + "/file"

	var lastErr error
	for _, domain := range domains {
		body, reqErr := zlibEAPIRequest(ctx, cfg.ProxyURL, domain, http.MethodGet, filePath, nil, cfg.RemixUserID, cfg.RemixUserKey)
		if reqErr != nil {
			lastErr = reqErr
			var fo *zlibFailoverError
			if errors.As(reqErr, &fo) && fo.CanFailover {
				continue
			}
			return "", "", reqErr
		}

		var result struct {
			Success int    `json:"success"`
			Error   string `json:"error"`
			File    struct {
				DownloadLink string `json:"downloadLink"`
			} `json:"file"`
			DownloadLink string `json:"downloadLink"`
			URL          string `json:"url"`
			Link         string `json:"link"`
		}
		if decErr := json.Unmarshal(body, &result); decErr != nil {
			lastErr = fmt.Errorf("%s 下载地址解析失败", domain)
			continue
		}
		if result.Success != 1 {
			msg := strings.TrimSpace(result.Error)
			if msg == "" {
				msg = "获取文件下载链接失败"
			}
			return "", "", errors.New(msg)
		}
		link := strings.TrimSpace(result.File.DownloadLink)
		if link == "" {
			link = strings.TrimSpace(result.DownloadLink)
		}
		if link == "" {
			link = strings.TrimSpace(result.URL)
		}
		if link == "" {
			link = strings.TrimSpace(result.Link)
		}
		if link == "" {
			return "", "", errors.New("未返回有效下载链接")
		}
		if strings.HasPrefix(link, "/") {
			link = strings.TrimRight(domain, "/") + link
		}
		return link, domain, nil
	}
	if lastErr != nil {
		return "", "", lastErr
	}
	return "", "", errors.New("所有服务地址均不可用")
}

func downloadZLibBookToDir(ctx context.Context, cfg ZLibConfig, bookID, bookHash, titleHint, extHint, destDir string, progressFn func(written, total int64)) (filePath string, written int64, activeDomain string, err error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", 0, "", fmt.Errorf("创建导入目录失败: %w", err)
	}
	dlURL, hitDomain, err := resolveZLibFileURL(ctx, cfg, bookID, bookHash)
	if err != nil {
		return "", 0, "", err
	}

	dlCtx, cancelCause := context.WithCancelCause(ctx)
	defer cancelCause(nil)
	errStalled := errors.New("下载连接长时间无数据")
	stallTimer := time.AfterFunc(zlibStallTimeout, func() {
		cancelCause(errStalled)
	})
	defer stallTimer.Stop()

	client, err := newZLibHTTPClient(cfg.ProxyURL, 0, zlibSanitizedRedirect)
	if err != nil {
		return "", 0, hitDomain, err
	}

	parsedOrigin, err := url.Parse(hitDomain)
	if err != nil {
		return "", 0, hitDomain, err
	}
	parsedTarget, err := url.Parse(dlURL)
	if err != nil {
		return "", 0, hitDomain, fmt.Errorf("下载地址无效: %w", err)
	}

	var resp *http.Response
	for attempt := 0; attempt <= zlibDownloadRetries; attempt++ {
		if attempt > 0 {
			stallTimer.Stop()
			wait := zlibRetryBaseDelay << (attempt - 1)
			t := time.NewTimer(wait)
			select {
			case <-dlCtx.Done():
				t.Stop()
				if errors.Is(context.Cause(dlCtx), errStalled) {
					return "", 0, hitDomain, errStalled
				}
				return "", 0, hitDomain, dlCtx.Err()
			case <-t.C:
			}
			stallTimer.Reset(zlibStallTimeout)
		}

		req, reqErr := http.NewRequestWithContext(dlCtx, http.MethodGet, dlURL, nil)
		if reqErr != nil {
			return "", 0, hitDomain, reqErr
		}
		req.Header.Set("User-Agent", zlibDefaultUA)
		if strings.EqualFold(parsedTarget.Host, parsedOrigin.Host) && strings.EqualFold(parsedTarget.Scheme, parsedOrigin.Scheme) {
			req.Header.Set("remix-userid", cfg.RemixUserID)
			req.Header.Set("remix-userkey", cfg.RemixUserKey)
			req.AddCookie(&http.Cookie{Name: "remix_userid", Value: cfg.RemixUserID})
			req.AddCookie(&http.Cookie{Name: "remix_userkey", Value: cfg.RemixUserKey})
		}

		resp, err = client.Do(req)
		if err != nil {
			if attempt < zlibDownloadRetries && dlCtx.Err() == nil {
				continue
			}
			if errors.Is(context.Cause(dlCtx), errStalled) {
				return "", 0, hitDomain, errStalled
			}
			return "", 0, hitDomain, fmt.Errorf("下载请求失败: %w", err)
		}

		if resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout || resp.StatusCode == http.StatusTooManyRequests {
			_ = resp.Body.Close()
			if attempt < zlibDownloadRetries {
				continue
			}
			return "", 0, hitDomain, fmt.Errorf("下载服务暂时不可用（HTTP %d）", resp.StatusCode)
		}
		break
	}
	if resp == nil {
		return "", 0, hitDomain, errors.New("下载未收到响应")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", 0, hitDomain, fmt.Errorf("下载失败（HTTP %d）", resp.StatusCode)
	}

	filename := buildSafeZLibFilename(resp, dlURL, titleHint, extHint)
	br := bufio.NewReaderSize(resp.Body, zlibWebPagePeekBytes)
	if err := rejectZLibWebPage(resp, br, filename); err != nil {
		return "", 0, hitDomain, err
	}

	destPath := uniqueZLibDestPath(destDir, filename)
	tmpFile, err := os.CreateTemp(destDir, ".zlib-*.part")
	if err != nil {
		return "", 0, hitDomain, fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	total := resp.ContentLength
	buf := make([]byte, 32*1024)
	for {
		n, readErr := br.Read(buf)
		if n > 0 {
			stallTimer.Reset(zlibStallTimeout)
			if _, writeErr := tmpFile.Write(buf[:n]); writeErr != nil {
				return "", written, hitDomain, fmt.Errorf("写入文件失败: %w", writeErr)
			}
			written += int64(n)
			if progressFn != nil {
				progressFn(written, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if errors.Is(context.Cause(dlCtx), errStalled) {
				return "", written, hitDomain, errStalled
			}
			return "", written, hitDomain, fmt.Errorf("读取下载流失败: %w", readErr)
		}
	}

	if written == 0 {
		return "", 0, hitDomain, errors.New("下载内容为空")
	}
	if err := tmpFile.Close(); err != nil {
		return "", written, hitDomain, err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return "", written, hitDomain, fmt.Errorf("保存文件失败: %w", err)
	}
	committed = true
	return destPath, written, hitDomain, nil
}

func rejectZLibWebPage(resp *http.Response, br *bufio.Reader, filename string) error {
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err == nil && (mt == "text/html" || mt == "application/xhtml+xml") {
		head, _ := br.Peek(zlibWebPagePeekBytes)
		if zlibIsDiamWallResponse(resp, head) || zlibIsChallengeHTML(string(head)) {
			return errors.New("下载链接被反爬拦截，请稍后重试或更换镜像")
		}
		return errors.New("服务器返回了网页而非电子书文件（可能今日配额已用尽）")
	}
	head, _ := br.Peek(512)
	trimmed := strings.ToLower(strings.TrimSpace(string(head)))
	if (strings.HasPrefix(trimmed, "<!doctype html") || strings.HasPrefix(trimmed, "<html")) &&
		!strings.EqualFold(filepath.Ext(filename), ".html") {
		return errors.New("服务器返回了网页而非电子书文件")
	}
	return nil
}

func buildSafeZLibFilename(resp *http.Response, dlURL, titleHint, extHint string) string {
	var rawName string
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if fn := strings.TrimSpace(params["filename"]); fn != "" {
				rawName = fn
			}
		}
	}
	if rawName == "" {
		if u, err := url.Parse(dlURL); err == nil {
			base := path.Base(u.Path)
			if base != "" && base != "." && base != "/" && !strings.EqualFold(base, "file") {
				rawName = base
			}
		}
	}

	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extHint), "."))
	if rawExt := strings.ToLower(strings.TrimPrefix(filepath.Ext(rawName), ".")); rawExt != "" && len(rawExt) <= 8 {
		ext = rawExt
	}
	if ext == "" {
		ext = "epub"
	}

	baseName := strings.TrimSuffix(rawName, filepath.Ext(rawName))
	if strings.TrimSpace(baseName) == "" {
		baseName = titleHint
	}
	baseName = sanitizeZLibBaseName(baseName)
	if baseName == "" {
		baseName = "zlib-book"
	}
	return baseName + "." + ext
}

func sanitizeZLibBaseName(name string) string {
	s := filepath.Base(strings.TrimSpace(name))
	if s == "." || s == ".." {
		return ""
	}
	s = zlibFilenameCleanRe.ReplaceAllString(s, " ")
	s = zlibMultiSpaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
	s = strings.Trim(s, ". ")
	runes := []rune(s)
	if len(runes) > 80 {
		s = strings.TrimSpace(string(runes[:80]))
	}
	return s
}

func uniqueZLibDestPath(dir, filename string) string {
	candidate := filepath.Join(dir, filename)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	for i := 1; i <= 99; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext))
}

const (
	zlibCoverMaxCacheBytes     = 192 << 10
	zlibCoverMaxCacheEntries   = 24
	zlibCoverCacheTTL          = 15 * time.Minute
	zlibCoverHostFailThreshold = 3
	zlibCoverHostCooldown      = 45 * time.Second
)

type zlibCoverCacheEntry struct {
	data      []byte
	ct        string
	expiresAt time.Time
}

type zlibCoverHostState struct {
	consecutiveFails int
	cooldownUntil    time.Time
}

var (
	zlibCoverCacheMu sync.Mutex
	zlibCoverCache   = make(map[string]zlibCoverCacheEntry)

	zlibCoverTransportMu sync.Mutex
	zlibCoverTransports  = make(map[string]http.RoundTripper)

	zlibCoverHostMu     sync.Mutex
	zlibCoverHostStates = make(map[string]zlibCoverHostState)

	zlibCoverSem = make(chan struct{}, 2)
)

func isZLibCoverHostCoolingDown(host string) bool {
	key := strings.ToLower(strings.TrimSpace(host))
	if key == "" {
		return false
	}
	now := time.Now()
	zlibCoverHostMu.Lock()
	defer zlibCoverHostMu.Unlock()
	st, ok := zlibCoverHostStates[key]
	if !ok || st.cooldownUntil.IsZero() {
		return false
	}
	if !now.Before(st.cooldownUntil) {
		delete(zlibCoverHostStates, key)
		return false
	}
	return true
}

func recordZLibCoverHostFailure(host string) {
	key := strings.ToLower(strings.TrimSpace(host))
	if key == "" {
		return
	}
	now := time.Now()
	zlibCoverHostMu.Lock()
	defer zlibCoverHostMu.Unlock()
	st := zlibCoverHostStates[key]
	st.consecutiveFails++
	if st.consecutiveFails >= zlibCoverHostFailThreshold {
		st.cooldownUntil = now.Add(zlibCoverHostCooldown)
	}
	zlibCoverHostStates[key] = st
}

func resetZLibCoverHostFailure(host string) {
	key := strings.ToLower(strings.TrimSpace(host))
	if key == "" {
		return
	}
	zlibCoverHostMu.Lock()
	delete(zlibCoverHostStates, key)
	zlibCoverHostMu.Unlock()
}

func zlibCleanPublisher(raw string) string {
	s := strings.TrimSpace(raw)
	switch strings.ToLower(s) {
	case "", "-", "n/a", "none", "unknown":
		return ""
	default:
		return s
	}
}

func zlibNormalizeLanguageTag(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	switch strings.ToLower(s) {
	case "chinese", "zh", "zh-cn", "zh-tw", "zh-hk", "中文", "简体中文", "繁体中文", "繁體中文", "simplified chinese", "traditional chinese":
		return ""
	case "english", "en":
		return "EN"
	case "japanese", "ja", "jp":
		return "JA"
	case "korean", "ko":
		return "KO"
	case "french", "fr":
		return "FR"
	case "german", "de":
		return "DE"
	case "spanish", "es":
		return "ES"
	case "russian", "ru":
		return "RU"
	case "italian", "it":
		return "IT"
	case "portuguese", "pt":
		return "PT"
	}
	runes := []rune(s)
	if len(runes) > 16 {
		return string(runes[:16])
	}
	return s
}

func normalizeZLibCoverURL(raw, domain string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.Contains(strings.ToLower(s), "cover-not-exists") {
		return ""
	}
	if strings.HasPrefix(s, "//") {
		return "https:" + s
	}
	if strings.HasPrefix(s, "/") {
		base := strings.TrimRight(strings.TrimSpace(domain), "/")
		if base == "" {
			return ""
		}
		return base + s
	}
	return s
}

func getZLibCoverTransport(proxyURL string) (http.RoundTripper, error) {
	if zlibTransportFactory != nil {
		return zlibTransportFactory(proxyURL)
	}
	key := strings.TrimSpace(proxyURL)
	zlibCoverTransportMu.Lock()
	defer zlibCoverTransportMu.Unlock()
	if tr, ok := zlibCoverTransports[key]; ok {
		return tr, nil
	}
	tr, err := buildZLibTransport(key)
	if err != nil {
		return nil, err
	}
	zlibCoverTransports[key] = tr
	return tr, nil
}

func getCachedZLibCover(key string) ([]byte, string, bool) {
	now := time.Now()
	zlibCoverCacheMu.Lock()
	defer zlibCoverCacheMu.Unlock()
	ent, ok := zlibCoverCache[key]
	if !ok {
		return nil, "", false
	}
	if now.After(ent.expiresAt) {
		delete(zlibCoverCache, key)
		return nil, "", false
	}
	return ent.data, ent.ct, true
}

func putCachedZLibCover(key string, data []byte, ct string) {
	if len(data) == 0 || len(data) > zlibCoverMaxCacheBytes {
		return
	}
	now := time.Now()
	cp := append([]byte(nil), data...)
	zlibCoverCacheMu.Lock()
	defer zlibCoverCacheMu.Unlock()
	if len(zlibCoverCache) >= zlibCoverMaxCacheEntries {
		for k, v := range zlibCoverCache {
			if now.After(v.expiresAt) {
				delete(zlibCoverCache, k)
			}
		}
		for k := range zlibCoverCache {
			if len(zlibCoverCache) < zlibCoverMaxCacheEntries {
				break
			}
			delete(zlibCoverCache, k)
		}
	}
	zlibCoverCache[key] = zlibCoverCacheEntry{
		data:      cp,
		ct:        ct,
		expiresAt: now.Add(zlibCoverCacheTTL),
	}
}

func fetchZLibCoverBytes(ctx context.Context, cfg ZLibConfig, rawURL string) ([]byte, string, error) {
	normalized := normalizeZLibCoverURL(rawURL, cfg.ActiveDomain)
	u, err := url.ParseRequestURI(normalized)
	if err != nil || (!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) || u.Host == "" {
		return nil, "", errors.New("封面地址无效")
	}
	targetURL := u.String()
	cacheKey := strings.TrimSpace(cfg.ProxyURL) + "|" + targetURL
	if data, ct, ok := getCachedZLibCover(cacheKey); ok {
		return data, ct, nil
	}
	if isZLibCoverHostCoolingDown(u.Host) {
		return nil, "", errors.New("封面图床暂时不可达")
	}

	select {
	case zlibCoverSem <- struct{}{}:
		defer func() { <-zlibCoverSem }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}

	if data, ct, ok := getCachedZLibCover(cacheKey); ok {
		return data, ct, nil
	}
	if isZLibCoverHostCoolingDown(u.Host) {
		return nil, "", errors.New("封面图床暂时不可达")
	}

	tr, err := getZLibCoverTransport(cfg.ProxyURL)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{
		Timeout:       8 * time.Second,
		Transport:     tr,
		CheckRedirect: zlibSanitizedRedirect,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", zlibDefaultUA)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	if refBase := strings.TrimRight(strings.TrimSpace(cfg.ActiveDomain), "/"); refBase != "" {
		req.Header.Set("Referer", refBase+"/")
		if refURL, err := url.Parse(refBase); err == nil && strings.EqualFold(u.Host, refURL.Host) {
			if strings.TrimSpace(cfg.RemixUserID) != "" && strings.TrimSpace(cfg.RemixUserKey) != "" {
				req.AddCookie(&http.Cookie{Name: "remix_userid", Value: cfg.RemixUserID})
				req.AddCookie(&http.Cookie{Name: "remix_userkey", Value: cfg.RemixUserKey})
			}
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		recordZLibCoverHostFailure(u.Host)
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode >= http.StatusInternalServerError {
			recordZLibCoverHostFailure(u.Host)
		}
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	resetZLibCoverHostFailure(u.Host)
	data, err := io.ReadAll(io.LimitReader(resp.Body, zlibMaxCoverBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 || len(data) > zlibMaxCoverBytes {
		return nil, "", errors.New("封面体积超限")
	}
	ct := resp.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	if !strings.HasPrefix(mt, "image/") {
		detected := http.DetectContentType(data)
		dmt, _, _ := mime.ParseMediaType(detected)
		if !strings.HasPrefix(dmt, "image/") {
			return nil, "", errors.New("非图片响应")
		}
		mt = dmt
	}
	putCachedZLibCover(cacheKey, data, mt)
	return data, mt, nil
}

func zlibAnyString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", x))
	}
}

func zlibAnyInt(v any) int {
	switch x := v.(type) {
	case nil:
		return 0
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n)
		}
		if f, err := x.Float64(); err == nil {
			return int(f)
		}
		return 0
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func zlibCleanYear(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" {
		return ""
	}
	return s
}

func formatBytesCompact(n int64) string {
	if n <= 0 {
		return ""
	}
	if n < 1024*1024 {
		kb := float64(n) / 1024.0
		if kb < 10 {
			return fmt.Sprintf("%.1f KB", kb)
		}
		return fmt.Sprintf("%.0f KB", kb)
	}
	mb := float64(n) / (1024.0 * 1024.0)
	return fmt.Sprintf("%.1f MB", mb)
}
