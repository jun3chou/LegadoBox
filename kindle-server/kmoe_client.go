package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"math"
	"mime"
	"mime/multipart"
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
	"unicode/utf8"
)

const (
	kmoeAPIVersion       = "KMOE/3.0.0"
	kmoeProbeTimeout     = 10 * time.Second
	kmoeRequestTimeout   = 25 * time.Second
	kmoeDownloadTimeout  = 15 * time.Minute
	kmoeMaxPageBytes     = 4 << 20
	kmoeMaxJSONBytes     = 4 << 20
	kmoeMaxCoverBytes    = 1 << 20
	kmoeMaxCoverCache    = 32
	kmoeThrottleBaseMs   = int64(30 * 60 * 1000)
	kmoeThrottleMaxMs    = int64(120 * 60 * 1000)
	kmoeThrottleForgetMs = int64(4 * 3600 * 1000)
)

var (
	kmoeStallTimeout      = 35 * time.Second
	kmoePacingMinInterval = 400 * time.Millisecond
	kmoePacingPerMinute   = 25
	kmoeDownloadRetries   = 2
	kmoeRetryDelay        = 1200 * time.Millisecond
	kmoeTransportFactory  func(proxyURL string) (http.RoundTripper, error)

	kmoePaceMu          sync.Mutex
	kmoePaceLastAt      time.Time
	kmoePaceRecentTimes []time.Time

	kmoeCoverCacheMu sync.Mutex
	kmoeCoverCache   = map[string]kmoeCoverEntry{}
	kmoeCoverOrder   []string

	kmoeDeflectionHostRe = regexp.MustCompile(`(?i)(?:^|\.)(?:google|bing|baidu|yahoo|duckduckgo|yandex)\.[a-z.]+$`)
	kmoeHTMLTagRe        = regexp.MustCompile(`<[^>]+>`)
	kmoeScriptStyleRe    = regexp.MustCompile(`(?is)<(?:script|style)\b[^>]*>.*?</(?:script|style)>`)
	kmoeHTMLBreakRe      = regexp.MustCompile(`(?i)<br\s*/?>`)
	kmoeMultiSpaceRe     = regexp.MustCompile(`\s+`)
	kmoeTitleTagRe       = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	kmoePageNowRe        = regexp.MustCompile(`\bvar\s+page_now\s*=\s*['"](\d+)['"]`)
	kmoeDetailPathRe     = regexp.MustCompile(`^/(?:m/)?c/([A-Za-z0-9]+)\.htm$`)
	kmoeComicKeyRe       = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)
	kmoeDataHashRe       = regexp.MustCompile(`^[0-9a-zA-Z]{8,512}$`)
	kmoeBlockedTitleRe   = regexp.MustCompile(`內容已屏蔽|内容已屏蔽|內容已被屏蔽|内容已被屏蔽|內容已遮蔽`)
	kmoeBookIDInputRe1   = regexp.MustCompile(`(?is)<input[^>]*name=["']bookid["'][^>]*value=["'](\d+)["']`)
	kmoeBookIDInputRe2   = regexp.MustCompile(`(?is)<input[^>]*value=["'](\d+)["'][^>]*name=["']bookid["']`)
	kmoeBookIDScriptRe   = regexp.MustCompile(`\bvar\s+bookid\s*=\s*["']?(\d+)["']?\s*;`)
	kmoeOgImageRe1       = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']og:image["'][^>]+content=["']([^"']+)["']`)
	kmoeOgImageRe2       = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']og:image["']`)
	kmoeImgBookRe1       = regexp.MustCompile(`(?is)<img[^>]+class=["'][^"']*img_book[^"']*["'][^>]+src=["']([^"']+)["']`)
	kmoeImgBookRe2       = regexp.MustCompile(`(?is)<img[^>]+src=["']([^"']+)["'][^>]+class=["'][^"']*img_book[^"']*["']`)
	kmoeFontTitleRe      = regexp.MustCompile(`(?is)<font[^>]+class=["'][^"']*text_bglight_big[^"']*["'][^>]*>(.*?)</font>`)
	kmoeAuthorCellRe     = regexp.MustCompile(`(?is)<td[^>]+class=["'][^"']*author[^"']*["'][^>]*>(.*?)</td>`)
	kmoeAuthorLinkRe     = regexp.MustCompile(`(?is)<a[^>]+href=["'][^"']*list\.php\?s=[^"']*["'][^>]*>(.*?)</a>`)
	kmoeBookStatusVarRe  = regexp.MustCompile(`\bvar\s+bookstatus\s*=\s*"([^"]*)"`)
	kmoeStatusCellRe     = regexp.MustCompile(`狀態\s*[：:]\s*(\S+)`)
	kmoeLangCellRe       = regexp.MustCompile(`語言\s*[：:]\s*([^\s|/]+)`)
	kmoeDescAssignRe     = regexp.MustCompile(`(?i)div_desc_content[^;]*?\.innerHTML\s*=\s*`)
	kmoeLoginActRe       = regexp.MustCompile(`['"](/login_act\.php)['"]`)
	kmoeLoginDoRe        = regexp.MustCompile(`(?i)<form[^>]+action=['"](/login_do\.php)['"]`)
	kmoeLoginFormRe      = regexp.MustCompile(`(?i)<form[^>]+action=["'][^"']*login`)
	kmoeNicknameRowRe    = regexp.MustCompile(`(?is)<tr[^>]+id=["']div_nickname_display["'][^>]*>.*?<td[^>]*>.*?</td>\s*<td[^>]*>(.*?)</td>`)
	kmoeNicknameDivRe    = regexp.MustCompile(`(?is)<div[^>]+id=["']div_nickname_display["'][^>]*>(.*?)</div>`)
	kmoeButtonTagRe      = regexp.MustCompile(`(?is)<button\b[^>]*>.*?</button>`)
	kmoeVIPDivVisibleRe  = regexp.MustCompile(`(?is)<div[^>]+id=["']div_user_vip["'][^>]*>`)
	kmoeFreeTotalRe      = regexp.MustCompile(`(?:Lv\d+\s*每月額度|每月免費額度)\s*[:：]\s*([\d.]+)\s*M`)
	kmoeFreeUsedRe       = regexp.MustCompile(`(?:本月已用免費額度|本月已用額度)\s*[:：]\s*([\d.]+)\s*M`)
	kmoeFreeResetRe      = regexp.MustCompile(`(?:Lv\d+\s*額度\s*[:：]\s*每月\s*(\d+)\s*日|每月\s*(\d+)\s*日\s*0\s*時更新額度)`)
	kmoeExtraQuotaRe     = regexp.MustCompile(`額外額度剩餘\s*[:：]\s*([\d.]+)\s*M`)
	kmoeVIPTotalRe       = regexp.MustCompile(`VIP\s*每月額度\s*[:：]\s*([\d.]+)\s*M`)
	kmoeVIPUsedRe        = regexp.MustCompile(`本月已經用VIP額度\s*[:：]\s*([\d.]+)\s*M`)
	kmoeVIPResetRe       = regexp.MustCompile(`VIP\s*額度\s*[:：]\s*每月\s*(\d+)\s*日`)
	kmoeDailyQuotaRe     = regexp.MustCompile(`每天額度\s*[:：]\s*([\d.]+)\s*M\s*[,，]\s*今天剩餘\s*[:：]\s*([\d.]+)\s*M`)
	kmoeFollowRowRe      = regexp.MustCompile(`(?is)<tr\b[^>]*\bstyle=["'][^"']*height\s*:\s*36px[^"']*["'][^>]*>(.*?)</tr>`)
	kmoeAnyTRRe          = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	kmoeTDCellRe         = regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	kmoeAnchorHrefRe     = regexp.MustCompile(`(?is)<a\b[^>]*\bhref=["']([^"']+)["'][^>]*>`)
)

type kmoeCoverEntry struct {
	data        []byte
	contentType string
	storedAt    time.Time
}

type kmoeError struct {
	Code        string
	Message     string
	CanFailover bool
}

func (e *kmoeError) Error() string {
	return e.Message
}

func kmoeErrCode(err error) string {
	var ke *kmoeError
	if errors.As(err, &ke) {
		return ke.Code
	}
	return ""
}

func kmoeIsFatalQueueError(err error) bool {
	switch kmoeErrCode(err) {
	case "quota_exhausted", "rate_limited", "auth_required", "account_disabled", "disk_space":
		return true
	default:
		return false
	}
}

type KmoeProbeResult struct {
	Input     string `json:"input,omitempty"`
	Domain    string `json:"domain"`
	OK        bool   `json:"ok"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latencyMs,omitempty"`
	Message   string `json:"message"`
}

type KmoeSearchBook struct {
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	Author    string   `json:"author"`
	Cover     string   `json:"cover,omitempty"`
	Language  string   `json:"language,omitempty"`
	Marks     []string `json:"marks,omitempty"`
	Latest    string   `json:"latest,omitempty"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
}

type KmoeSearchResult struct {
	Books        []KmoeSearchBook `json:"books"`
	Page         int              `json:"page"`
	TotalPages   int              `json:"totalPages"`
	ActiveDomain string           `json:"activeDomain"`
}

type KmoeVolume struct {
	ID             string  `json:"id"`
	Type           string  `json:"type"` // volume | extra | serial | other
	RawType        string  `json:"rawType,omitempty"`
	Name           string  `json:"name"`
	Order          int     `json:"order,omitempty"`
	Pages          int     `json:"pages,omitempty"`
	EpubMB         float64 `json:"epubMb"`
	MobiMB         float64 `json:"mobiMb"`
	MobiOverLimit  bool    `json:"mobiOverLimit,omitempty"`
	EpubLarge      bool    `json:"epubLarge,omitempty"`
	SiteDownloaded bool    `json:"siteDownloaded,omitempty"`
	DownloadedEpub bool    `json:"downloadedEpub,omitempty"`
	DownloadedMobi bool    `json:"downloadedMobi,omitempty"`
	OnShelfEpub    bool    `json:"onShelfEpub,omitempty"`
	OnShelfMobi    bool    `json:"onShelfMobi,omitempty"`
}

type KmoeComicDetail struct {
	Key          string       `json:"key"`
	BookID       string       `json:"bookId"`
	Title        string       `json:"title"`
	Author       string       `json:"author,omitempty"`
	Cover        string       `json:"cover,omitempty"`
	Status       string       `json:"status,omitempty"`
	Language     string       `json:"language,omitempty"`
	Description  string       `json:"description,omitempty"`
	Volumes      []KmoeVolume `json:"volumes"`
	ActiveDomain string       `json:"activeDomain,omitempty"`
}

type KmoeDownloadItemInput struct {
	Key       string  `json:"key"`
	BookID    string  `json:"bookId"`
	BookTitle string  `json:"bookTitle"`
	VolID     string  `json:"volId"`
	VolName   string  `json:"volName"`
	Format    string  `json:"format"`
	SizeMB    float64 `json:"sizeMb"`
}

func newKmoeHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	var tr http.RoundTripper
	var err error
	if kmoeTransportFactory != nil {
		tr, err = kmoeTransportFactory(proxyURL)
	} else {
		tr, err = buildZLibTransport(proxyURL)
	}
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func waitKmoePacing(ctx context.Context) error {
	for {
		kmoePaceMu.Lock()
		now := time.Now()
		cutoff := now.Add(-time.Minute)
		kept := kmoePaceRecentTimes[:0]
		for _, ts := range kmoePaceRecentTimes {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		kmoePaceRecentTimes = kept

		var wait time.Duration
		if kmoePacingMinInterval > 0 && !kmoePaceLastAt.IsZero() {
			if d := kmoePaceLastAt.Add(kmoePacingMinInterval).Sub(now); d > wait {
				wait = d
			}
		}
		if kmoePacingPerMinute > 0 && len(kmoePaceRecentTimes) >= kmoePacingPerMinute {
			if d := kmoePaceRecentTimes[0].Add(time.Minute).Sub(now); d > wait {
				wait = d
			}
		}
		if wait <= 0 {
			kmoePaceLastAt = now
			kmoePaceRecentTimes = append(kmoePaceRecentTimes, now)
			kmoePaceMu.Unlock()
			return nil
		}
		kmoePaceMu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func checkKmoeThrottle(cfg KmoeConfig) error {
	if cfg.Throttle == nil || cfg.Throttle.Until <= 0 {
		return nil
	}
	nowMs := time.Now().UnixMilli()
	if cfg.Throttle.Until <= nowMs {
		return nil
	}
	mins := int(math.Ceil(float64(cfg.Throttle.Until-nowMs) / 60000.0))
	if mins < 1 {
		mins = 1
	}
	host := cfg.Throttle.Host
	if host == "" {
		host = "外部站点"
	}
	return &kmoeError{
		Code:    "rate_limited",
		Message: fmt.Sprintf("Kmoe 暂时限制了访问频率（请求被转到了 %s），约 %d 分钟后自动恢复", host, mins),
	}
}

func nextKmoeThrottleState(prev *KmoeThrottleState, host string) KmoeThrottleState {
	nowMs := time.Now().UnixMilli()
	strikes := 0
	if prev != nil && nowMs-prev.Last <= kmoeThrottleForgetMs {
		strikes = prev.Strikes
	}
	strikes++
	cooldown := kmoeThrottleBaseMs << uint(min(strikes-1, 4))
	if cooldown > kmoeThrottleMaxMs {
		cooldown = kmoeThrottleMaxMs
	}
	return KmoeThrottleState{
		Until:   nowMs + cooldown,
		Strikes: strikes,
		Last:    nowMs,
		Host:    host,
	}
}

func mergeKmoeSetCookies(jar map[string]string, resp *http.Response) map[string]string {
	if resp == nil || jar == nil {
		return nil
	}
	changes := make(map[string]string)
	for _, c := range resp.Cookies() {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		expired := c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now()))
		val := strings.TrimSpace(c.Value)
		if expired || val == "" || val == "deleted" {
			delete(jar, name)
			changes[name] = ""
		} else {
			jar[name] = val
			changes[name] = val
		}
	}
	return changes
}

func cloneCookieMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func formatKmoeCookieHeader(jar map[string]string) string {
	if len(jar) == 0 {
		return ""
	}
	parts := make([]string, 0, len(jar))
	for k, v := range jar {
		if k != "" && v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, "; ")
}

type kmoeReqOpts struct {
	Method     string
	Path       string
	Query      url.Values
	Form       map[string]string
	XHRFrom    string
	Referer    string
	AcceptJSON bool
}

type kmoeHTTPResponse struct {
	Status int
	URL    *url.URL
	Body   []byte
	Header http.Header
}

func doKmoeRequest(
	ctx context.Context,
	client *http.Client,
	origin string,
	jar map[string]string,
	opts kmoeReqOpts,
	onCookieUpdate func(map[string]string),
	onThrottle func(host string) KmoeThrottleState,
) (kmoeHTTPResponse, error) {
	baseURL, err := url.Parse(strings.TrimRight(origin, "/"))
	if err != nil {
		return kmoeHTTPResponse{}, &kmoeError{Code: "site_changed", Message: "Kmoe 域名格式无效"}
	}
	relURL, err := url.Parse(opts.Path)
	if err != nil {
		return kmoeHTTPResponse{}, &kmoeError{Code: "site_changed", Message: "Kmoe 请求路径无效"}
	}
	curURL := baseURL.ResolveReference(relURL)
	if len(opts.Query) > 0 {
		q := curURL.Query()
		for k, vals := range opts.Query {
			for _, v := range vals {
				q.Set(k, v)
			}
		}
		curURL.RawQuery = q.Encode()
	}

	method := opts.Method
	if method == "" {
		method = http.MethodGet
	}
	formValues := opts.Form

	for hop := 0; hop < 6; hop++ {
		if !strings.EqualFold(curURL.Scheme, baseURL.Scheme) || !strings.EqualFold(curURL.Host, baseURL.Host) {
			if kmoeDeflectionHostRe.MatchString(curURL.Hostname()) {
				if onThrottle != nil {
					st := onThrottle(curURL.Host)
					mins := max(1, int(math.Ceil(float64(st.Until-time.Now().UnixMilli())/60000.0)))
					return kmoeHTTPResponse{}, &kmoeError{
						Code:    "rate_limited",
						Message: fmt.Sprintf("Kmoe 暂时限制了访问频率（请求被转到了 %s），约 %d 分钟后自动恢复", curURL.Host, mins),
					}
				}
				return kmoeHTTPResponse{}, &kmoeError{
					Code:    "rate_limited",
					Message: fmt.Sprintf("Kmoe 暂时限制了访问频率（请求被转到了 %s），请稍后再试", curURL.Host),
				}
			}
			return kmoeHTTPResponse{}, &kmoeError{
				Code:        "site_changed",
				Message:     fmt.Sprintf("Kmoe 跳转到了其他站点（%s）", curURL.Host),
				CanFailover: true,
			}
		}

		if err := waitKmoePacing(ctx); err != nil {
			return kmoeHTTPResponse{}, err
		}

		var bodyReader io.Reader
		var contentType string
		if len(formValues) > 0 && method == http.MethodPost {
			var buf bytes.Buffer
			mw := multipart.NewWriter(&buf)
			for k, v := range formValues {
				_ = mw.WriteField(k, v)
			}
			_ = mw.Close()
			bodyReader = &buf
			contentType = mw.FormDataContentType()
		}

		req, err := http.NewRequestWithContext(ctx, method, curURL.String(), bodyReader)
		if err != nil {
			return kmoeHTTPResponse{}, err
		}
		req.Header.Set("User-Agent", zlibDefaultUA)
		req.Header.Set("Accept-Language", "zh-CN,zh-TW;q=0.9,zh;q=0.8,en;q=0.6")
		if opts.AcceptJSON {
			req.Header.Set("Accept", "application/json, text/plain, */*")
		} else {
			req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if opts.Referer != "" {
			ref := baseURL.ResolveReference(&url.URL{Path: opts.Referer})
			req.Header.Set("Referer", ref.String())
		} else {
			req.Header.Set("Referer", baseURL.String()+"/")
		}
		if opts.XHRFrom != "" {
			req.Header.Set("X-KM-FROM", fmt.Sprintf("%s(WEB) %s %s", kmoeAPIVersion, method, opts.XHRFrom))
		}
		if cookieHeader := formatKmoeCookieHeader(jar); cookieHeader != "" {
			req.Header.Set("Cookie", cookieHeader)
		}

		resp, err := client.Do(req)
		if err != nil {
			return kmoeHTTPResponse{}, &kmoeError{
				Code:        "network",
				Message:     fmt.Sprintf("连接 %s 失败: %v", baseURL.Host, err),
				CanFailover: true,
			}
		}
		changes := mergeKmoeSetCookies(jar, resp)
		if len(changes) > 0 && onCookieUpdate != nil {
			onCookieUpdate(jar)
		}

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			_ = resp.Body.Close()
			if strings.TrimSpace(loc) == "" {
				return kmoeHTTPResponse{}, &kmoeError{Code: "site_changed", Message: "Kmoe 返回了无目标的跳转"}
			}
			nextURL, err := curURL.Parse(loc)
			if err != nil {
				return kmoeHTTPResponse{}, &kmoeError{Code: "site_changed", Message: "Kmoe 返回了无效的跳转地址"}
			}
			curURL = nextURL
			if resp.StatusCode != http.StatusTemporaryRedirect && resp.StatusCode != http.StatusPermanentRedirect {
				method = http.MethodGet
				formValues = nil
			}
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, kmoeMaxPageBytes+1))
		_ = resp.Body.Close()
		if readErr != nil {
			return kmoeHTTPResponse{}, &kmoeError{
				Code:        "network",
				Message:     fmt.Sprintf("读取 %s 响应失败: %v", baseURL.Host, readErr),
				CanFailover: true,
			}
		}
		if len(body) > kmoeMaxPageBytes {
			return kmoeHTTPResponse{}, &kmoeError{Code: "site_changed", Message: "Kmoe 响应体积超出预期"}
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			return kmoeHTTPResponse{}, &kmoeError{Code: "rate_limited", Message: "Kmoe 请求过于频繁，请稍后再试"}
		}
		if resp.StatusCode >= 500 {
			return kmoeHTTPResponse{}, &kmoeError{
				Code:        "network",
				Message:     fmt.Sprintf("Kmoe 服务暂时不可用（HTTP %d）", resp.StatusCode),
				CanFailover: true,
			}
		}
		if resp.StatusCode == http.StatusNotFound {
			return kmoeHTTPResponse{}, &kmoeError{Code: "not_found", Message: "在 Kmoe 上找不到该页面"}
		}
		if resp.StatusCode == http.StatusForbidden {
			return kmoeHTTPResponse{}, &kmoeError{
				Code:        "network",
				Message:     fmt.Sprintf("访问 %s 被拒绝（HTTP 403，可能触发站点防护，请尝试更换域名或粘贴 Cookie）", baseURL.Host),
				CanFailover: true,
			}
		}

		return kmoeHTTPResponse{
			Status: resp.StatusCode,
			URL:    curURL,
			Body:   body,
			Header: resp.Header,
		}, nil
	}
	return kmoeHTTPResponse{}, &kmoeError{Code: "site_changed", Message: "Kmoe 跳转次数过多"}
}

// ==================== JS / HTML / JSON Parsers ====================

func kmoePlainText(s string) string {
	s = kmoeScriptStyleRe.ReplaceAllString(s, " ")
	s = kmoeHTMLBreakRe.ReplaceAllString(s, "\n")
	s = kmoeHTMLTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.NewReplacer("\u00a0", " ", "\u3000", " ").Replace(s)
	return strings.TrimSpace(kmoeMultiSpaceRe.ReplaceAllString(s, " "))
}

func readKmoeJSString(source string, start int) (string, int, error) {
	if start >= len(source) || (source[start] != '"' && source[start] != '\'') {
		return "", start, errors.New("not a string")
	}
	quote := source[start]
	pos := start + 1
	var out strings.Builder
	for pos < len(source) {
		ch := source[pos]
		pos++
		if ch == quote {
			return out.String(), pos, nil
		}
		if ch != '\\' {
			out.WriteByte(ch)
			continue
		}
		if pos >= len(source) {
			break
		}
		esc := source[pos]
		pos++
		switch esc {
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'v':
			out.WriteByte('\v')
		case 'u':
			if pos+4 > len(source) {
				return "", pos, errors.New("bad unicode escape")
			}
			v, err := strconv.ParseUint(source[pos:pos+4], 16, 16)
			if err != nil {
				return "", pos, err
			}
			out.WriteRune(rune(v))
			pos += 4
		case 'x':
			if pos+2 > len(source) {
				return "", pos, errors.New("bad hex escape")
			}
			v, err := strconv.ParseUint(source[pos:pos+2], 16, 8)
			if err != nil {
				return "", pos, err
			}
			out.WriteByte(byte(v))
			pos += 2
		default:
			out.WriteByte(esc)
		}
	}
	return "", pos, errors.New("unterminated JS string")
}

func readKmoeJSArguments(source string, start int) ([]string, int, error) {
	var args []string
	pos := start
	skipWS := func() {
		for pos < len(source) && (source[pos] == ' ' || source[pos] == '\t' || source[pos] == '\n' || source[pos] == '\r') {
			pos++
		}
	}
	for pos < len(source) {
		skipWS()
		if pos >= len(source) {
			break
		}
		if source[pos] == ')' {
			return args, pos + 1, nil
		}
		var val string
		if source[pos] == '"' || source[pos] == '\'' {
			s, next, err := readKmoeJSString(source, pos)
			if err != nil {
				return nil, pos, err
			}
			val = s
			pos = next
			for {
				skipWS()
				if pos < len(source) && source[pos] == '+' {
					pos++
					skipWS()
					part, next2, err := readKmoeJSString(source, pos)
					if err != nil {
						return nil, pos, err
					}
					val += part
					pos = next2
					continue
				}
				break
			}
		} else {
			from := pos
			for pos < len(source) && source[pos] != ',' && source[pos] != ')' {
				pos++
			}
			val = strings.TrimSpace(source[from:pos])
		}
		args = append(args, val)
		skipWS()
		if pos < len(source) && source[pos] == ',' {
			pos++
			continue
		}
		if pos < len(source) && source[pos] == ')' {
			return args, pos + 1, nil
		}
		break
	}
	return nil, pos, errors.New("unterminated JS call")
}

func parseKmoeJSCalls(source, name string) [][]string {
	var calls [][]string
	marker := name + "("
	pos := 0
	for {
		idx := strings.Index(source[pos:], marker)
		if idx < 0 {
			return calls
		}
		start := pos + idx
		if start > 0 {
			prev := source[start-1]
			if (prev >= 'a' && prev <= 'z') || (prev >= 'A' && prev <= 'Z') || (prev >= '0' && prev <= '9') || prev == '_' || prev == '$' || prev == '.' {
				pos = start + len(marker)
				continue
			}
		}
		prefix := source[max(0, start-32):start]
		if strings.HasSuffix(strings.TrimSpace(prefix), "function") {
			pos = start + len(marker)
			continue
		}
		args, next, err := readKmoeJSArguments(source, start+len(marker))
		if err != nil {
			pos = start + len(marker)
			continue
		}
		calls = append(calls, args)
		pos = next
	}
}

func kmoeKeyFromURL(raw string, trustedHosts []string) string {
	input := strings.TrimSpace(raw)
	if kmoeComicKeyRe.MatchString(input) {
		return input
	}
	u, err := url.Parse(input)
	if err != nil {
		return ""
	}
	if u.Host != "" {
		host := strings.ToLower(u.Hostname())
		trusted := false
		for _, th := range trustedHosts {
			th = strings.ToLower(strings.TrimSpace(th))
			if th == "" {
				continue
			}
			if host == th || strings.HasSuffix(host, "."+th) {
				trusted = true
				break
			}
		}
		if !trusted {
			return ""
		}
	}
	if m := kmoeDetailPathRe.FindStringSubmatch(u.Path); len(m) == 2 {
		return m[1]
	}
	return ""
}

func kmoeResolveHTTPSURL(raw, origin string) string {
	trimmed := strings.TrimSpace(html.UnescapeString(raw))
	if trimmed == "" {
		return ""
	}
	base, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	u, err := base.Parse(trimmed)
	if err != nil {
		return ""
	}
	if strings.EqualFold(u.Scheme, "https") || (strings.EqualFold(u.Scheme, base.Scheme) && strings.EqualFold(u.Host, base.Host)) {
		return u.String()
	}
	return ""
}

func kmoeExtractVarInt(htmlStr, name string) (int, bool) {
	re := regexp.MustCompile(`\bvar\s+` + regexp.QuoteMeta(name) + `\s*=\s*(?:parseInt\(\s*)?['"]?(\d+)`)
	m := re.FindStringSubmatch(htmlStr)
	if len(m) != 2 {
		return 0, false
	}
	v, err := strconv.Atoi(m[1])
	return v, err == nil
}

func kmoeFirstFloat(re *regexp.Regexp, text string) (float64, bool) {
	m := re.FindStringSubmatch(text)
	if len(m) != 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	return v, err == nil
}

func kmoeFirstInt(re *regexp.Regexp, text string) (int, bool) {
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return 0, false
	}
	for _, g := range m[1:] {
		if g == "" {
			continue
		}
		v, err := strconv.Atoi(g)
		if err == nil {
			return v, true
		}
	}
	return 0, false
}

func parseKmoeAccountHTML(htmlStr string) (KmoeAccountInfo, error) {
	loggedIn := strings.Contains(htmlStr, "/logout.php") ||
		strings.Contains(htmlStr, "登出") ||
		strings.Contains(htmlStr, "退出登入") ||
		strings.Contains(htmlStr, "退出登錄")
	if !loggedIn {
		return KmoeAccountInfo{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
	}

	text := kmoePlainText(htmlStr)
	var nickname string
	if m := kmoeNicknameDivRe.FindStringSubmatch(htmlStr); len(m) == 2 {
		cleaned := kmoeButtonTagRe.ReplaceAllString(m[1], " ")
		nickname = kmoePlainText(cleaned)
	}
	if nickname == "" {
		if m := kmoeNicknameRowRe.FindStringSubmatch(htmlStr); len(m) == 2 {
			cleaned := kmoeButtonTagRe.ReplaceAllString(m[1], " ")
			nickname = kmoePlainText(cleaned)
		}
	}
	level, _ := kmoeExtractVarInt(htmlStr, "user_level")
	isVIPInt, hasVIPVar := kmoeExtractVarInt(htmlStr, "is_vip")

	buildQuota := func(totalRe, usedRe, resetRe *regexp.Regexp) *KmoeQuota {
		total, hasTotal := kmoeFirstFloat(totalRe, text)
		used, hasUsed := kmoeFirstFloat(usedRe, text)
		reset, hasReset := kmoeFirstInt(resetRe, text)
		if !hasTotal && !hasUsed && !hasReset {
			return nil
		}
		rem := total - used
		if rem < 0 {
			rem = 0
		}
		return &KmoeQuota{
			TotalMB:     math.Round(total*10) / 10,
			UsedMB:      math.Round(used*10) / 10,
			RemainingMB: math.Round(rem*10) / 10,
			ResetDay:    reset,
			Known:       hasTotal,
			UpdatedAt:   time.Now().Unix(),
		}
	}

	freeQ := buildQuota(kmoeFreeTotalRe, kmoeFreeUsedRe, kmoeFreeResetRe)
	if freeQ != nil && freeQ.Known {
		if extra, ok := kmoeFirstFloat(kmoeExtraQuotaRe, text); ok && extra > 0 {
			freeQ.RemainingMB = math.Round((freeQ.RemainingMB+extra)*10) / 10
		}
	}

	isVIP := false
	if hasVIPVar {
		isVIP = isVIPInt > 0
	} else if tag := kmoeVIPDivVisibleRe.FindString(htmlStr); tag != "" {
		compactStyle := strings.ReplaceAll(strings.ToLower(tag), " ", "")
		isVIP = !strings.Contains(compactStyle, "display:none")
	}

	var vipQ *KmoeQuota
	if isVIP {
		vipQ = buildQuota(kmoeVIPTotalRe, kmoeVIPUsedRe, kmoeVIPResetRe)
	}

	var dailyLimitMB, dailyRemainingMB float64
	if !isVIP && level > 0 && level <= 1 {
		if m := kmoeDailyQuotaRe.FindStringSubmatch(text); len(m) == 3 {
			dailyLimitMB, _ = strconv.ParseFloat(m[1], 64)
			dailyRemainingMB, _ = strconv.ParseFloat(m[2], 64)
		}
	}

	return KmoeAccountInfo{
		Nickname:         nickname,
		Level:            level,
		IsVIP:            isVIP,
		FreeQuota:        freeQ,
		VIPQuota:         vipQ,
		DailyLimitMB:     math.Round(dailyLimitMB*10) / 10,
		DailyRemainingMB: math.Round(dailyRemainingMB*10) / 10,
		UpdatedAt:        time.Now().Unix(),
	}, nil
}

func parseKmoeFollowedHTML(htmlStr, origin string, trustedHosts []string) ([]KmoeSearchBook, error) {
	if kmoeLoginFormRe.MatchString(htmlStr) && !strings.Contains(htmlStr, "/logout.php") && !strings.Contains(htmlStr, "訂閱收藏") && !strings.Contains(htmlStr, "订阅收藏") {
		return nil, &kmoeError{Code: "auth_required", Message: "查看订阅收藏需要登录 Kmoe"}
	}

	rowMatches := kmoeFollowRowRe.FindAllStringSubmatch(htmlStr, -1)
	if len(rowMatches) == 0 {
		for _, rm := range kmoeAnyTRRe.FindAllStringSubmatch(htmlStr, -1) {
			if strings.Contains(rm[1], "/c/") && strings.Contains(rm[1], ".htm") {
				rowMatches = append(rowMatches, rm)
			}
		}
	}

	seen := make(map[string]struct{}, len(rowMatches))
	books := make([]KmoeSearchBook, 0, len(rowMatches))
	for _, rm := range rowMatches {
		cells := kmoeTDCellRe.FindAllStringSubmatch(rm[1], -1)
		if len(cells) < 2 {
			continue
		}
		title := kmoePlainText(cells[1][1])
		if title == "" || title == "書名" || title == "书名" {
			continue
		}
		hrefMatch := kmoeAnchorHrefRe.FindStringSubmatch(cells[1][1])
		if len(hrefMatch) != 2 {
			continue
		}
		key := kmoeKeyFromURL(html.UnescapeString(hrefMatch[1]), trustedHosts)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		var author, updatedAt, latest string
		if len(cells) >= 3 {
			author = kmoePlainText(cells[2][1])
		}
		if len(cells) >= 5 {
			updatedAt = kmoePlainText(cells[len(cells)-2][1])
			latest = kmoePlainText(cells[len(cells)-1][1])
		}
		books = append(books, KmoeSearchBook{
			Key:       key,
			Title:     title,
			Author:    author,
			Latest:    latest,
			UpdatedAt: updatedAt,
		})
	}
	return books, nil
}

func parseKmoeSearchHTML(htmlStr string, requestedPage int, origin string, trustedHosts []string) (KmoeSearchResult, error) {
	if kmoeLoginFormRe.MatchString(htmlStr) && !strings.Contains(htmlStr, "disp_divinfo") {
		return KmoeSearchResult{}, &kmoeError{Code: "auth_required", Message: "搜索需要登录 Kmoe"}
	}
	results := parseKmoeJSCalls(htmlStr, "disp_divinfo")
	pages := parseKmoeJSCalls(htmlStr, "disp_divpage")
	pageMatch := kmoePageNowRe.FindStringSubmatch(htmlStr)
	if len(results) == 0 && len(pages) == 0 {
		return KmoeSearchResult{}, &kmoeError{Code: "site_changed", Message: "Kmoe 搜索页面结构已变更或未返回结果区块"}
	}
	if len(pageMatch) != 2 {
		return KmoeSearchResult{}, &kmoeError{Code: "site_changed", Message: "Kmoe 搜索页码解析失败"}
	}
	currentPage, _ := strconv.Atoi(pageMatch[1])
	if currentPage < 1 {
		currentPage = requestedPage
	}
	totalPages := 1
	if len(pages) > 0 && len(pages[0]) >= 3 {
		if tp, err := strconv.Atoi(pages[0][2]); err == nil && tp > 0 {
			totalPages = tp
		}
	}
	if totalPages < currentPage {
		totalPages = currentPage
	}

	seen := make(map[string]struct{}, len(results))
	books := make([]KmoeSearchBook, 0, len(results))
	for _, args := range results {
		if len(args) < 11 {
			continue
		}
		key := kmoeKeyFromURL(html.UnescapeString(args[1]), trustedHosts)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		title := kmoePlainText(args[9])
		if title == "" {
			continue
		}
		author := kmoePlainText(args[10])
		var lang string
		var marks []string
		if args[4] == "" {
			lang = "日文"
			marks = append(marks, "日文")
		} else if args[5] == "" {
			lang = "英文"
			marks = append(marks, "英文")
		}
		if args[6] == "" {
			marks = append(marks, "完結")
		}
		if args[7] == "" {
			marks = append(marks, "停更")
		}
		var latest, updatedAt string
		if len(args) > 11 {
			latest = kmoePlainText(args[11])
		}
		if len(args) > 12 {
			updatedAt = kmoePlainText(args[12])
		}
		books = append(books, KmoeSearchBook{
			Key:       key,
			Title:     title,
			Author:    author,
			Cover:     kmoeResolveHTTPSURL(args[2], origin),
			Language:  lang,
			Marks:     marks,
			Latest:    latest,
			UpdatedAt: updatedAt,
		})
	}

	return KmoeSearchResult{
		Books:        books,
		Page:         currentPage,
		TotalPages:   totalPages,
		ActiveDomain: origin,
	}, nil
}

func parseKmoeDetailHTML(htmlStr, key, origin string) (KmoeComicDetail, string, error) {
	var bookID string
	if m := kmoeBookIDInputRe1.FindStringSubmatch(htmlStr); len(m) == 2 {
		bookID = m[1]
	} else if m := kmoeBookIDInputRe2.FindStringSubmatch(htmlStr); len(m) == 2 {
		bookID = m[1]
	} else if m := kmoeBookIDScriptRe.FindStringSubmatch(htmlStr); len(m) == 2 {
		bookID = m[1]
	}
	if bookID == "" {
		return KmoeComicDetail{}, "", &kmoeError{Code: "site_changed", Message: "未能解析漫画编号"}
	}

	var title string
	if m := kmoeFontTitleRe.FindStringSubmatch(htmlStr); len(m) == 2 {
		title = kmoePlainText(m[1])
	}
	if title == "" {
		if m := kmoeTitleTagRe.FindStringSubmatch(htmlStr); len(m) == 2 {
			rawTitle := kmoePlainText(m[1])
			if idx := strings.IndexAny(rawTitle, ":："); idx > 0 {
				rawTitle = strings.TrimSpace(rawTitle[:idx])
			}
			title = rawTitle
		}
	}
	if title == "" {
		return KmoeComicDetail{}, "", &kmoeError{Code: "site_changed", Message: "未能解析漫画标题"}
	}
	if kmoeBlockedTitleRe.MatchString(title) {
		return KmoeComicDetail{}, "", &kmoeError{Code: "content_blocked", Message: "Kmoe 屏蔽了这部漫画"}
	}

	var dataHash string
	for _, args := range parseKmoeJSCalls(htmlStr, "Kmoe.book") {
		if len(args) == 2 && kmoeDataHashRe.MatchString(strings.TrimSpace(args[1])) {
			dataHash = strings.TrimSpace(args[1])
			break
		}
		if len(args) == 1 && kmoeDataHashRe.MatchString(strings.TrimSpace(args[0])) {
			dataHash = strings.TrimSpace(args[0])
			break
		}
	}
	if dataHash == "" {
		for _, args := range parseKmoeJSCalls(htmlStr, "data_book") {
			if len(args) == 1 && kmoeDataHashRe.MatchString(strings.TrimSpace(args[0])) {
				dataHash = strings.TrimSpace(args[0])
				break
			}
		}
	}
	if dataHash == "" {
		return KmoeComicDetail{}, "", &kmoeError{Code: "site_changed", Message: "未能解析章节数据标识"}
	}

	var authors []string
	var cellText string
	if m := kmoeAuthorCellRe.FindStringSubmatch(htmlStr); len(m) == 2 {
		cellHTML := m[1]
		cellText = kmoePlainText(cellHTML)
		seenAuthor := map[string]struct{}{}
		for _, lm := range kmoeAuthorLinkRe.FindAllStringSubmatch(cellHTML, -1) {
			a := kmoePlainText(lm[1])
			if a != "" {
				if _, ok := seenAuthor[a]; !ok {
					seenAuthor[a] = struct{}{}
					authors = append(authors, a)
				}
			}
		}
	}

	var coverRaw string
	if m := kmoeOgImageRe1.FindStringSubmatch(htmlStr); len(m) == 2 {
		coverRaw = m[1]
	} else if m := kmoeOgImageRe2.FindStringSubmatch(htmlStr); len(m) == 2 {
		coverRaw = m[1]
	} else if m := kmoeImgBookRe1.FindStringSubmatch(htmlStr); len(m) == 2 {
		coverRaw = m[1]
	} else if m := kmoeImgBookRe2.FindStringSubmatch(htmlStr); len(m) == 2 {
		coverRaw = m[1]
	}

	var status string
	if m := kmoeBookStatusVarRe.FindStringSubmatch(htmlStr); len(m) == 2 {
		status = strings.TrimSpace(m[1])
	}
	if status == "" && cellText != "" {
		if m := kmoeStatusCellRe.FindStringSubmatch(cellText); len(m) == 2 {
			status = strings.TrimSpace(m[1])
		}
	}
	var lang string
	if cellText != "" {
		if m := kmoeLangCellRe.FindStringSubmatch(cellText); len(m) == 2 {
			lang = strings.TrimSpace(m[1])
		}
	}

	var desc string
	if loc := kmoeDescAssignRe.FindStringIndex(htmlStr); loc != nil {
		pos := loc[1]
		for pos < len(htmlStr) && (htmlStr[pos] == ' ' || htmlStr[pos] == '\t' || htmlStr[pos] == '\n' || htmlStr[pos] == '\r') {
			pos++
		}
		if pos < len(htmlStr) && (htmlStr[pos] == '"' || htmlStr[pos] == '\'') {
			if rawDesc, _, err := readKmoeJSString(htmlStr, pos); err == nil {
				desc = kmoePlainText(rawDesc)
			}
		}
	}

	return KmoeComicDetail{
		Key:          key,
		BookID:       bookID,
		Title:        title,
		Author:       strings.Join(authors, " / "),
		Cover:        kmoeResolveHTTPSURL(coverRaw, origin),
		Status:       status,
		Language:     lang,
		Description:  desc,
		ActiveDomain: origin,
	}, dataHash, nil
}

func kmoeAnyFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	default:
		return 0
	}
}

func parseKmoeVolumeData(rawJSON []byte) ([]KmoeVolume, error) {
	var payload struct {
		VolCount int     `json:"volcount"`
		BookName string  `json:"bookname"`
		VolData  [][]any `json:"voldata"`
	}
	dec := json.NewDecoder(bytes.NewReader(rawJSON))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return nil, &kmoeError{Code: "site_changed", Message: "Kmoe 章节数据格式无效"}
	}
	if len(payload.VolData) == 0 && strings.TrimSpace(payload.BookName) == "" {
		return nil, &kmoeError{Code: "auth_required", Message: "Kmoe 没有返回章节数据，请重新登录"}
	}

	vols := make([]KmoeVolume, 0, len(payload.VolData))
	for _, row := range payload.VolData {
		if len(row) < 12 {
			continue
		}
		id := zlibAnyString(row[0])
		rawType := strings.TrimSpace(zlibAnyString(row[3]))
		name := strings.TrimSpace(html.UnescapeString(zlibAnyString(row[5])))
		if id == "" || name == "" {
			continue
		}
		typ := "other"
		switch rawType {
		case "單行本", "单行本":
			typ = "volume"
		case "番外篇", "番外":
			typ = "extra"
		case "話", "话":
			typ = "serial"
		}
		pages := zlibAnyInt(row[7])
		if pages <= 0 {
			pages = zlibAnyInt(row[6])
		}
		mobiMB := math.Round(kmoeAnyFloat(row[9])*100) / 100
		epubMB := math.Round(kmoeAnyFloat(row[11])*100) / 100
		vols = append(vols, KmoeVolume{
			ID:             id,
			Type:           typ,
			RawType:        rawType,
			Name:           name,
			Order:          zlibAnyInt(row[4]),
			Pages:          pages,
			EpubMB:         epubMB,
			MobiMB:         mobiMB,
			EpubLarge:      epubMB > kmoeLargeWarnMB,
			SiteDownloaded: zlibAnyInt(row[1]) == 2,
		})
	}
	return vols, nil
}

func parseKmoeDownloadLink(rawJSON []byte) (string, string, error) {
	var data map[string]any
	if err := json.Unmarshal(rawJSON, &data); err != nil {
		text := kmoePlainText(string(rawJSON))
		if strings.Contains(text, "額度") || strings.Contains(text, "额度") {
			return "", "", &kmoeError{Code: "quota_exhausted", Message: "Kmoe 下载额度不足"}
		}
		if strings.Contains(text, "登入") || strings.Contains(text, "登录") || strings.Contains(text, "登錄") || strings.Contains(text, "非法") {
			return "", "", &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		return "", "", &kmoeError{Code: "site_changed", Message: "Kmoe 下载链接接口未返回 JSON"}
	}

	codeStr := zlibAnyString(data["code"])
	msgAll := strings.Join([]string{zlibAnyString(data["msg"]), zlibAnyString(data["message"]), zlibAnyString(data["msgid"])}, " ")
	if codeStr == "e403" || strings.Contains(msgAll, "額度不足") || strings.Contains(msgAll, "额度不足") || strings.Contains(msgAll, "達到下載額度限制") {
		return "", "", &kmoeError{Code: "quota_exhausted", Message: "Kmoe 下载额度不足"}
	}
	rawURL := zlibAnyString(data["url"])
	if codeStr != "200" || rawURL == "" {
		text := kmoePlainText(zlibAnyString(data["msg"]))
		if text == "" {
			text = kmoePlainText(zlibAnyString(data["message"]))
		}
		if strings.Contains(text, "登入") || strings.Contains(text, "登录") || strings.Contains(text, "登錄") {
			return "", "", &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		if text == "" {
			text = "Kmoe 拒绝了下载请求，请在网站确认账号状态"
		}
		return "", "", &kmoeError{Code: "refused", Message: text}
	}

	u, err := url.Parse(rawURL)
	if err != nil || (!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) || u.Host == "" || u.User != nil {
		return "", "", &kmoeError{Code: "refused", Message: "Kmoe 返回了无效的下载地址"}
	}
	name := zlibAnyString(data["name"])
	if len(name) > 300 {
		name = name[:300]
	}
	return u.String(), name, nil
}

// ==================== High-Level Operations ====================

func kmoeTrustedHosts(domains []string, active string) []string {
	seen := map[string]struct{}{}
	var hosts []string
	add := func(raw string) {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Hostname() == "" {
			return
		}
		h := strings.ToLower(u.Hostname())
		if _, ok := seen[h]; !ok {
			seen[h] = struct{}{}
			hosts = append(hosts, h)
		}
	}
	add(active)
	for _, d := range domains {
		add(d)
	}
	for _, d := range kmoeDefaultDomains {
		add(d)
	}
	return hosts
}

func probeKmoeDomain(ctx context.Context, rawDomain, proxyURL string) KmoeProbeResult {
	res := KmoeProbeResult{Input: rawDomain}
	norm, err := normalizeSingleZLibDomain(rawDomain)
	if err != nil {
		res.Status = "invalid"
		res.Message = err.Error()
		return res
	}
	res.Domain = norm

	client, err := newKmoeHTTPClient(proxyURL, kmoeProbeTimeout)
	if err != nil {
		res.Status = "error"
		res.Message = err.Error()
		return res
	}

	started := time.Now()
	resp, err := doKmoeRequest(ctx, client, norm, map[string]string{}, kmoeReqOpts{
		Method: http.MethodGet,
		Path:   "/login.php",
	}, nil, nil)
	res.LatencyMs = time.Since(started).Milliseconds()
	if err != nil {
		res.Status = "unreachable"
		res.Message = err.Error()
		return res
	}
	if resp.Status == http.StatusOK && (strings.Contains(string(resp.Body), "login_act.php") || strings.Contains(string(resp.Body), "login_do.php") || strings.Contains(string(resp.Body), "Kmoe")) {
		res.OK = true
		res.Status = "ok"
		res.Message = fmt.Sprintf("可用（%dms）", res.LatencyMs)
		return res
	}
	res.Status = "blocked"
	res.Message = fmt.Sprintf("返回异常（HTTP %d）", resp.Status)
	return res
}

func loginKmoeWithPassword(
	ctx context.Context,
	domains []string,
	proxyURL, email, password string,
) (string, map[string]string, KmoeAccountInfo, error) {
	if len(domains) == 0 {
		return "", nil, KmoeAccountInfo{}, errors.New("请至少配置一个 Kmoe 服务地址")
	}
	client, err := newKmoeHTTPClient(proxyURL, kmoeRequestTimeout)
	if err != nil {
		return "", nil, KmoeAccountInfo{}, err
	}

	var lastErr error
	for _, origin := range domains {
		jar := map[string]string{}
		page, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method: http.MethodGet,
			Path:   "/login.php",
		}, nil, nil)
		if err != nil {
			lastErr = err
			if ke, ok := err.(*kmoeError); ok && ke.CanFailover {
				continue
			}
			return "", nil, KmoeAccountInfo{}, err
		}

		htmlStr := string(page.Body)
		endpoint := ""
		if m := kmoeLoginActRe.FindStringSubmatch(htmlStr); len(m) == 2 {
			endpoint = m[1]
		} else if m := kmoeLoginDoRe.FindStringSubmatch(htmlStr); len(m) == 2 {
			endpoint = m[1]
		}
		if endpoint == "" {
			lastErr = &kmoeError{Code: "site_changed", Message: "Kmoe 登录页结构变化，请改用 Cookie 导入", CanFailover: true}
			continue
		}

		// Password is posted at most ONCE to the first reachable mirror.
		resp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method:     http.MethodPost,
			Path:       endpoint,
			Form:       map[string]string{"email": email, "passwd": password, "keepalive": "on"},
			XHRFrom:    "/login.php",
			Referer:    "/login.php",
			AcceptJSON: true,
		}, nil, nil)
		if err != nil {
			return "", nil, KmoeAccountInfo{}, err
		}

		var loginData struct {
			MsgID string `json:"msgid"`
			Msg   string `json:"msg"`
		}
		if err := json.Unmarshal(resp.Body, &loginData); err != nil {
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "site_changed", Message: "Kmoe 登录未返回预期 JSON，请改用 Cookie 导入"}
		}
		switch loginData.MsgID {
		case "m100":
		case "e400":
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "invalid_credentials", Message: "Kmoe 邮箱或密码错误"}
		case "e402":
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "account_disabled", Message: "Kmoe 账号已停用"}
		case "e401":
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "login_challenge", Message: "Kmoe 拒绝了此次登录，请先在浏览器登录后导入 Cookie"}
		case "e403":
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "login_challenge", Message: "Kmoe 登录验证已过期，请稍后再试或导入 Cookie"}
		default:
			msg := kmoePlainText(loginData.Msg)
			if msg == "" {
				msg = fmt.Sprintf("Kmoe 登录失败（%s）", loginData.MsgID)
			}
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "refused", Message: msg}
		}

		if len(jar) == 0 {
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录后未返回会话 Cookie"}
		}

		myResp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method: http.MethodGet,
			Path:   "/my.php",
		}, nil, nil)
		if err != nil {
			return "", nil, KmoeAccountInfo{}, err
		}
		if strings.HasSuffix(myResp.URL.Path, "/login.php") {
			return "", nil, KmoeAccountInfo{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录后会话校验未通过，请导入浏览器 Cookie"}
		}
		acct, err := parseKmoeAccountHTML(string(myResp.Body))
		if err != nil {
			return "", nil, KmoeAccountInfo{}, err
		}
		return origin, jar, acct, nil
	}
	if lastErr != nil {
		return "", nil, KmoeAccountInfo{}, lastErr
	}
	return "", nil, KmoeAccountInfo{}, errors.New("所有 Kmoe 服务地址均不可达")
}

func runKmoeAcrossMirrors[T any](
	ctx context.Context,
	cfg KmoeConfig,
	onCookieUpdate func(map[string]string),
	onThrottle func(string) KmoeThrottleState,
	fn func(client *http.Client, origin string, jar map[string]string) (T, error),
) (T, string, error) {
	var zero T
	if err := checkKmoeThrottle(cfg); err != nil {
		return zero, "", err
	}
	domains := orderedKmoeDomains(cfg)
	if len(domains) == 0 {
		return zero, "", errors.New("尚未配置 Kmoe 服务地址")
	}
	if len(cfg.Cookies) == 0 {
		return zero, "", &kmoeError{Code: "auth_required", Message: "尚未登录 Kmoe 账号"}
	}
	client, err := newKmoeHTTPClient(cfg.ProxyURL, kmoeRequestTimeout)
	if err != nil {
		return zero, "", err
	}
	jar := cloneCookieMap(cfg.Cookies)

	var lastErr error
	for _, origin := range domains {
		out, err := fn(client, origin, jar)
		if err == nil {
			return out, origin, nil
		}
		lastErr = err
		var ke *kmoeError
		if errors.As(err, &ke) && ke.CanFailover {
			continue
		}
		return zero, "", err
	}
	if lastErr != nil {
		return zero, "", lastErr
	}
	return zero, "", errors.New("所有 Kmoe 服务地址均不可达")
}

func fetchKmoeAccount(
	ctx context.Context,
	cfg KmoeConfig,
	onCookieUpdate func(map[string]string),
	onThrottle func(string) KmoeThrottleState,
) (KmoeAccountInfo, string, error) {
	return runKmoeAcrossMirrors(ctx, cfg, onCookieUpdate, onThrottle, func(client *http.Client, origin string, jar map[string]string) (KmoeAccountInfo, error) {
		resp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method: http.MethodGet,
			Path:   "/my.php",
		}, onCookieUpdate, onThrottle)
		if err != nil {
			return KmoeAccountInfo{}, err
		}
		if strings.HasSuffix(resp.URL.Path, "/login.php") {
			return KmoeAccountInfo{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		return parseKmoeAccountHTML(string(resp.Body))
	})
}

func fetchKmoeFollowed(
	ctx context.Context,
	cfg KmoeConfig,
	onCookieUpdate func(map[string]string),
	onThrottle func(string) KmoeThrottleState,
) ([]KmoeSearchBook, string, error) {
	trusted := kmoeTrustedHosts(cfg.Domains, cfg.ActiveDomain)
	return runKmoeAcrossMirrors(ctx, cfg, onCookieUpdate, onThrottle, func(client *http.Client, origin string, jar map[string]string) ([]KmoeSearchBook, error) {
		resp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method: http.MethodGet,
			Path:   "/myfollow.php",
		}, onCookieUpdate, onThrottle)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(resp.URL.Path, "/login.php") {
			return nil, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		return parseKmoeFollowedHTML(string(resp.Body), origin, trusted)
	})
}

func searchKmoeComics(
	ctx context.Context,
	cfg KmoeConfig,
	query string,
	page int,
	onCookieUpdate func(map[string]string),
	onThrottle func(string) KmoeThrottleState,
) (KmoeSearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return KmoeSearchResult{}, errors.New("请输入搜索关键词")
	}
	if page < 1 {
		page = 1
	}
	trusted := kmoeTrustedHosts(cfg.Domains, cfg.ActiveDomain)

	res, _, err := runKmoeAcrossMirrors(ctx, cfg, onCookieUpdate, onThrottle, func(client *http.Client, origin string, jar map[string]string) (KmoeSearchResult, error) {
		opts := kmoeReqOpts{Method: http.MethodGet}
		if page == 1 {
			opts.Path = "/list.php"
			opts.Query = url.Values{"s": []string{q}}
		} else {
			opts.Path = fmt.Sprintf("/l/%s,all,all,sortpoint,all,all,none/%d.htm", url.PathEscape(q), page)
		}
		resp, err := doKmoeRequest(ctx, client, origin, jar, opts, onCookieUpdate, onThrottle)
		if err != nil {
			return KmoeSearchResult{}, err
		}
		if strings.HasSuffix(resp.URL.Path, "/login.php") {
			return KmoeSearchResult{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		return parseKmoeSearchHTML(string(resp.Body), page, origin, trusted)
	})
	return res, err
}

func fetchKmoeComicAndVolumes(
	ctx context.Context,
	cfg KmoeConfig,
	key string,
	onCookieUpdate func(map[string]string),
	onThrottle func(string) KmoeThrottleState,
) (KmoeComicDetail, error) {
	cleanKey := strings.TrimSpace(key)
	if !kmoeComicKeyRe.MatchString(cleanKey) {
		return KmoeComicDetail{}, errors.New("漫画标识无效")
	}
	detail, _, err := runKmoeAcrossMirrors(ctx, cfg, onCookieUpdate, onThrottle, func(client *http.Client, origin string, jar map[string]string) (KmoeComicDetail, error) {
		detailPath := "/c/" + cleanKey + ".htm"
		pageResp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method: http.MethodGet,
			Path:   detailPath,
		}, onCookieUpdate, onThrottle)
		if err != nil {
			return KmoeComicDetail{}, err
		}
		if strings.HasSuffix(pageResp.URL.Path, "/login.php") {
			return KmoeComicDetail{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		if pageResp.URL.Path != detailPath {
			return KmoeComicDetail{}, &kmoeError{Code: "not_found", Message: "在 Kmoe 上找不到这部漫画"}
		}
		detail, dataHash, err := parseKmoeDetailHTML(string(pageResp.Body), cleanKey, origin)
		if err != nil {
			return KmoeComicDetail{}, err
		}

		// dataHash is bound to this mirror & session; fetch /data_book.php on the exact same origin + jar.
		volResp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method:     http.MethodGet,
			Path:       "/data_book.php",
			Query:      url.Values{"h": []string{dataHash}},
			XHRFrom:    detailPath,
			Referer:    detailPath,
			AcceptJSON: true,
		}, onCookieUpdate, onThrottle)
		if err != nil {
			return KmoeComicDetail{}, err
		}
		if strings.HasSuffix(volResp.URL.Path, "/login.php") {
			return KmoeComicDetail{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		vols, err := parseKmoeVolumeData(volResp.Body)
		if err != nil {
			return KmoeComicDetail{}, err
		}
		detail.Volumes = vols
		return detail, nil
	})
	return detail, err
}

func buildSafeKmoeFilename(resp *http.Response, dlURL, apiName, bookTitle, volName, format string) string {
	ext := "." + normalizeKmoeFormat(format)
	var rawName string
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if fn := strings.TrimSpace(params["filename"]); fn != "" {
				rawName = fn
			}
		}
	}
	if rawName == "" && strings.TrimSpace(apiName) != "" {
		rawName = strings.TrimSpace(apiName)
	}
	if rawName == "" {
		if u, err := url.Parse(dlURL); err == nil {
			base := path.Base(u.Path)
			if base != "" && base != "/" && base != "." {
				if unesc, err := url.PathUnescape(base); err == nil {
					rawName = unesc
				} else {
					rawName = base
				}
			}
		}
	}
	if rawName == "" {
		rawName = strings.TrimSpace(bookTitle)
		if vn := strings.TrimSpace(volName); vn != "" {
			if rawName != "" {
				rawName += " - " + vn
			} else {
				rawName = vn
			}
		}
	}
	if rawName == "" {
		rawName = "kmoe_manga"
	}

	rawName = filepath.Base(strings.ReplaceAll(rawName, "\\", "/"))
	rawName = zlibFilenameCleanRe.ReplaceAllString(rawName, "_")
	rawName = strings.Trim(strings.TrimSpace(kmoeMultiSpaceRe.ReplaceAllString(rawName, " ")), ". ")
	if rawName == "" {
		rawName = "kmoe_manga"
	}

	curExt := strings.ToLower(filepath.Ext(rawName))
	if curExt == ".epub" || curExt == ".mobi" {
		ext = curExt
		rawName = strings.TrimSuffix(rawName, filepath.Ext(rawName))
	}
	if len(rawName) > 120 {
		for len(rawName) > 120 {
			_, size := utf8.DecodeLastRuneInString(rawName)
			if size <= 0 {
				break
			}
			rawName = rawName[:len(rawName)-size]
		}
		rawName = strings.TrimSpace(rawName)
	}
	if rawName == "" {
		rawName = "kmoe_manga"
	}
	return rawName + ext
}

func buildKmoeDownloadTransport(proxyURL string) (http.RoundTripper, error) {
	if kmoeTransportFactory != nil {
		return kmoeTransportFactory(proxyURL)
	}
	tr, err := buildZLibTransport(proxyURL)
	if err != nil {
		return nil, err
	}
	if ht, ok := tr.(*http.Transport); ok {
		cloned := ht.Clone()
		cloned.ForceAttemptHTTP2 = false
		cloned.TLSNextProto = make(map[string]func(authority string, c *tls.Conn) http.RoundTripper)
		if cloned.TLSClientConfig == nil {
			cloned.TLSClientConfig = &tls.Config{
				RootCAs:    mergedRootCAs(),
				MinVersion: tls.VersionTLS12,
			}
		}
		// ht.Clone() triggers onceSetNextProtoDefaults() on the HTTP/2-enabled source
		// transport, populating NextProtos with ["h2", "http/1.1"]. Override it so TLS
		// ALPN strictly advertises HTTP/1.1 and never negotiates h2 with the CDN.
		cloned.TLSClientConfig.NextProtos = []string{"http/1.1"}
		cloned.DisableCompression = true
		cloned.DisableKeepAlives = true
		cloned.DialContext = (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 15 * time.Second,
		}).DialContext
		cloned.TLSHandshakeTimeout = 25 * time.Second
		cloned.ResponseHeaderTimeout = 45 * time.Second
		cloned.ReadBufferSize = 32 << 10
		return cloned, nil
	}
	return tr, nil
}

func kmoeSanitizedHost(linkURL string) string {
	if u, err := url.Parse(linkURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "下载节点"
}

func kmoeSanitizedOrigin(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "none"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "invalid"
	}
	return u.Scheme + "://" + u.Host
}

func kmoeSanitizedErr(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.URL != "" {
		return fmt.Sprintf("%s %q: %v", ue.Op, kmoeSanitizedOrigin(ue.URL), ue.Err)
	}
	return err.Error()
}

func formatKmoeCDNError(linkURL string, err error) error {
	cdnHost := kmoeSanitizedHost(linkURL)
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "tls handshake timeout") ||
		strings.Contains(low, "i/o timeout") ||
		strings.Contains(low, "deadline exceeded") ||
		strings.Contains(low, "无响应") {
		return fmt.Errorf("下载节点（%s）连接或传输超时，建议在「高级与网络」配置局域网代理，或稍后重试（24h 内重下同卷不重复扣额度）", cdnHost)
	}
	if strings.Contains(low, "proxyconnect") ||
		strings.Contains(low, "connection refused") ||
		strings.Contains(low, "proxy") {
		return fmt.Errorf("下载节点（%s）代理连接失败，请检查局域网代理地址、端口与允许局域网开关", cdnHost)
	}
	if strings.Contains(low, "x509:") || strings.Contains(low, "tls:") {
		return fmt.Errorf("下载节点（%s）证书或 TLS 握手失败，请检查系统时间或代理设置", cdnHost)
	}
	if strings.Contains(low, "no such host") {
		return fmt.Errorf("下载节点（%s）域名解析失败，请检查网络或代理设置", cdnHost)
	}
	if strings.Contains(low, "unexpected eof") ||
		strings.Contains(low, "connection reset") ||
		strings.Contains(low, "broken pipe") ||
		strings.Contains(low, "eof") {
		return fmt.Errorf("下载节点（%s）传输中断，请稍后重试或配置代理（24h 内重下同卷不重复扣额度）", cdnHost)
	}
	return fmt.Errorf("下载节点（%s）请求失败，请检查网络或代理设置", cdnHost)
}

func downloadKmoeVolumeToDir(
	ctx context.Context,
	cfg KmoeConfig,
	item KmoeDownloadItemInput,
	useVIPLine bool,
	destDir string,
	freeDiskBytes uint64,
	onCookieUpdate func(map[string]string),
	onThrottle func(string) KmoeThrottleState,
	stageFn func(msg string),
	progressFn func(written, total int64),
) (string, int64, string, error) {
	format := normalizeKmoeFormat(item.Format)
	if freeDiskBytes > 0 && item.SizeMB > 0 {
		expectedBytes := uint64(item.SizeMB * 1024 * 1024)
		mult := uint64(2)
		if format == "mobi" {
			// MOBI is written directly into documents/Kmoe without secondary unpack/import copy.
			mult = 1
		}
		required := expectedBytes*mult + (16 << 20)
		if freeDiskBytes < required {
			return "", 0, "", &kmoeError{
				Code:    "disk_space",
				Message: fmt.Sprintf("Kindle 剩余空间不足（约需 %s，当前可用 %s）", formatBytes(required), formatBytes(freeDiskBytes)),
			}
		}
	}

	if err := checkKmoeThrottle(cfg); err != nil {
		return "", 0, "", err
	}
	if strings.TrimSpace(item.BookID) == "" || strings.TrimSpace(item.VolID) == "" {
		return "", 0, "", errors.New("缺少漫画或分卷标识")
	}

	mobiArg := "2"
	if format == "mobi" {
		mobiArg = "1"
	}
	vipArg := "0"
	if useVIPLine {
		vipArg = "1"
	}
	refererPath := "/"
	if kmoeComicKeyRe.MatchString(strings.TrimSpace(item.Key)) {
		refererPath = "/c/" + strings.TrimSpace(item.Key) + ".htm"
	}

	type dlLink struct {
		url  string
		name string
	}
	link, hitDomain, err := runKmoeAcrossMirrors(ctx, cfg, onCookieUpdate, onThrottle, func(client *http.Client, origin string, jar map[string]string) (dlLink, error) {
		resp, err := doKmoeRequest(ctx, client, origin, jar, kmoeReqOpts{
			Method: http.MethodGet,
			Path:   "/getdownurl.php",
			Query: url.Values{
				"b":    []string{strings.TrimSpace(item.BookID)},
				"v":    []string{strings.TrimSpace(item.VolID)},
				"mobi": []string{mobiArg},
				"vip":  []string{vipArg},
				"json": []string{"1"},
			},
			XHRFrom:    refererPath,
			Referer:    refererPath,
			AcceptJSON: true,
		}, onCookieUpdate, onThrottle)
		if err != nil {
			return dlLink{}, err
		}
		if strings.HasSuffix(resp.URL.Path, "/login.php") {
			return dlLink{}, &kmoeError{Code: "auth_required", Message: "Kmoe 登录已失效，请重新登录"}
		}
		u, name, err := parseKmoeDownloadLink(resp.Body)
		if err != nil {
			return dlLink{}, err
		}
		return dlLink{url: u, name: name}, nil
	})
	if err != nil {
		return "", 0, "", err
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", 0, hitDomain, fmt.Errorf("创建下载目录失败: %w", err)
	}

	if stageFn != nil {
		stageFn("连接下载节点…")
	}

	tr, err := buildKmoeDownloadTransport(cfg.ProxyURL)
	if err != nil {
		return "", 0, hitDomain, err
	}
	dlClient := &http.Client{
		Timeout:       kmoeDownloadTimeout,
		Transport:     tr,
		CheckRedirect: zlibSanitizedRedirect,
	}

	cdnHost := kmoeSanitizedHost(link.url)
	targetOrigin := kmoeSanitizedOrigin(link.url)
	proxyOrigin := kmoeSanitizedOrigin(cfg.ProxyURL)
	errStalled := errors.New("下载连接长时间无响应")

	attemptDownload := func(attempt int) (string, int64, bool, bool, error) {
		attemptStart := time.Now()
		attemptCtx, cancelAttempt := context.WithCancelCause(ctx)
		defer cancelAttempt(nil)

		stallTimer := time.AfterFunc(kmoeStallTimeout, func() {
			cancelAttempt(errStalled)
		})
		defer stallTimer.Stop()

		req, reqErr := http.NewRequestWithContext(attemptCtx, http.MethodGet, link.url, nil)
		if reqErr != nil {
			return "", 0, false, false, reqErr
		}
		req.Header.Set("User-Agent", zlibDefaultUA)
		req.Header.Set("Accept", "*/*")
		req.Header.Set("X-Km-From", "kb_http_down")
		req.Header.Set("X-KAPI-FROM", fmt.Sprintf("%s Brower(1) FETCH %s", kmoeAPIVersion, refererPath))
		if hitDomain != "" {
			req.Header.Set("Referer", hitDomain+refererPath)
		}

		resp, err := dlClient.Do(req)
		if err != nil {
			log.Printf("[kmoe] download request error attempt=%d/%d target=%s proxy=%s rawErr=%s",
				attempt+1, kmoeDownloadRetries+1, targetOrigin, proxyOrigin, kmoeSanitizedErr(err))
			if errors.Is(context.Cause(attemptCtx), errStalled) {
				return "", 0, true, false, errStalled
			}
			if ctx.Err() != nil {
				return "", 0, false, false, ctx.Err()
			}
			return "", 0, true, false, formatKmoeCDNError(link.url, err)
		}
		defer resp.Body.Close()

		log.Printf("[kmoe] download response attempt=%d/%d target=%s proxy=%s proto=%s status=%d contentLength=%d",
			attempt+1, kmoeDownloadRetries+1, targetOrigin, proxyOrigin, resp.Proto, resp.StatusCode, resp.ContentLength)

		if resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusBadGateway ||
			resp.StatusCode == http.StatusServiceUnavailable ||
			resp.StatusCode == http.StatusGatewayTimeout {
			return "", 0, true, false, fmt.Errorf("下载节点暂时不可用（HTTP %d）", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			return "", 0, false, false, fmt.Errorf("下载失败（HTTP %d）", resp.StatusCode)
		}

		if freeDiskBytes > 0 && resp.ContentLength > 0 {
			mult := uint64(2)
			if format == "mobi" {
				mult = 1
			}
			required := uint64(resp.ContentLength)*mult + (16 << 20)
			if freeDiskBytes < required {
				return "", 0, false, false, &kmoeError{
					Code:    "disk_space",
					Message: fmt.Sprintf("Kindle 剩余空间不足（至少需 %s，当前可用 %s）", formatBytes(required), formatBytes(freeDiskBytes)),
				}
			}
		}

		filename := buildSafeKmoeFilename(resp, link.url, link.name, item.BookTitle, item.VolName, format)
		br := bufio.NewReaderSize(resp.Body, zlibWebPagePeekBytes)
		mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if mt == "text/html" || mt == "application/xhtml+xml" {
			return "", 0, false, true, errors.New("服务器返回了网页而非漫画文件（可能额度不足或链接已过期）")
		}
		head, peekErr := br.Peek(512)
		if peekErr != nil && peekErr != io.EOF {
			log.Printf("[kmoe] download peek error attempt=%d/%d target=%s proxy=%s rawErr=%s",
				attempt+1, kmoeDownloadRetries+1, targetOrigin, proxyOrigin, kmoeSanitizedErr(peekErr))
			if errors.Is(context.Cause(attemptCtx), errStalled) {
				return "", 0, true, true, errStalled
			}
			if ctx.Err() != nil {
				return "", 0, false, true, ctx.Err()
			}
			return "", 0, true, true, formatKmoeCDNError(link.url, peekErr)
		}
		trimmedHead := strings.ToLower(strings.TrimSpace(string(head)))
		if strings.HasPrefix(trimmedHead, "<!doctype html") || strings.HasPrefix(trimmedHead, "<html") {
			return "", 0, false, true, errors.New("服务器返回了网页而非漫画文件")
		}

		destPath := uniqueZLibDestPath(destDir, filename)
		tmpFile, err := os.CreateTemp(destDir, ".kmoe-*.part")
		if err != nil {
			return "", 0, false, true, fmt.Errorf("创建临时文件失败: %w", err)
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
		if total <= 0 && item.SizeMB > 0 {
			total = int64(item.SizeMB * 1024 * 1024)
		}
		if progressFn != nil {
			progressFn(0, total)
		}
		var written int64
		buf := make([]byte, 32*1024)
		for {
			n, readErr := br.Read(buf)
			if n > 0 {
				stallTimer.Reset(kmoeStallTimeout)
				if _, writeErr := tmpFile.Write(buf[:n]); writeErr != nil {
					return "", written, false, true, fmt.Errorf("写入文件失败: %w", writeErr)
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
				log.Printf("[kmoe] download read error attempt=%d/%d target=%s proxy=%s written=%d rawErr=%s",
					attempt+1, kmoeDownloadRetries+1, targetOrigin, proxyOrigin, written, kmoeSanitizedErr(readErr))
				if errors.Is(context.Cause(attemptCtx), errStalled) {
					return "", written, true, true, errStalled
				}
				if ctx.Err() != nil {
					return "", written, false, true, ctx.Err()
				}
				return "", written, true, true, formatKmoeCDNError(link.url, readErr)
			}
		}

		if written == 0 {
			return "", 0, true, true, errors.New("下载内容为空")
		}
		if err := tmpFile.Close(); err != nil {
			return "", written, false, true, err
		}
		if err := os.Rename(tmpPath, destPath); err != nil {
			return "", written, false, true, fmt.Errorf("保存文件失败: %w", err)
		}
		committed = true
		log.Printf("[kmoe] download ok host=%s proto=%s status=%d written=%d elapsed=%s",
			cdnHost, resp.Proto, resp.StatusCode, written, time.Since(attemptStart).Round(time.Millisecond))
		return destPath, written, false, true, nil
	}

	var prevHadResp bool
	for attempt := 0; attempt <= kmoeDownloadRetries; attempt++ {
		if attempt > 0 {
			if stageFn != nil {
				if prevHadResp {
					stageFn(fmt.Sprintf("传输中断，重连 (%d/%d)…", attempt+1, kmoeDownloadRetries+1))
				} else {
					stageFn(fmt.Sprintf("连接重试 (%d/%d)…", attempt+1, kmoeDownloadRetries+1))
				}
			}
			if kmoeRetryDelay > 0 {
				delay := kmoeRetryDelay * time.Duration(attempt)
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return "", 0, hitDomain, ctx.Err()
				case <-timer.C:
				}
			}
		}

		destPath, written, retryable, hadResp, attemptErr := attemptDownload(attempt)
		if attemptErr == nil {
			return destPath, written, hitDomain, nil
		}
		prevHadResp = hadResp
		log.Printf("[kmoe] download attempt=%d/%d host=%s retryable=%v written=%d err=%v",
			attempt+1, kmoeDownloadRetries+1, cdnHost, retryable, written, attemptErr)
		if !retryable || attempt >= kmoeDownloadRetries {
			if errors.Is(attemptErr, errStalled) {
				return "", written, hitDomain, formatKmoeCDNError(link.url, attemptErr)
			}
			return "", written, hitDomain, attemptErr
		}
	}
	return "", 0, hitDomain, errors.New("下载未收到响应")
}

func fetchKmoeCover(ctx context.Context, cfg KmoeConfig, targetURL string) ([]byte, string, error) {
	u, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil || (!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) || u.Host == "" {
		return nil, "", errors.New("无效封面地址")
	}
	cacheKey := targetURL
	kmoeCoverCacheMu.Lock()
	if ent, ok := kmoeCoverCache[cacheKey]; ok && time.Since(ent.storedAt) < 10*time.Minute {
		kmoeCoverCacheMu.Unlock()
		return ent.data, ent.contentType, nil
	}
	kmoeCoverCacheMu.Unlock()

	var tr http.RoundTripper
	if kmoeTransportFactory != nil {
		tr, err = kmoeTransportFactory(cfg.ProxyURL)
	} else {
		tr, err = getZLibCoverTransport(cfg.ProxyURL)
	}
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
			if c := formatKmoeCookieHeader(cfg.Cookies); c != "" {
				req.Header.Set("Cookie", c)
			}
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, kmoeMaxCoverBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 || len(data) > kmoeMaxCoverBytes {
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

	kmoeCoverCacheMu.Lock()
	if _, exists := kmoeCoverCache[cacheKey]; !exists && len(kmoeCoverOrder) >= kmoeMaxCoverCache {
		oldest := kmoeCoverOrder[0]
		kmoeCoverOrder = kmoeCoverOrder[1:]
		delete(kmoeCoverCache, oldest)
	}
	kmoeCoverCache[cacheKey] = kmoeCoverEntry{data: data, contentType: mt, storedAt: time.Now()}
	kmoeCoverOrder = append(kmoeCoverOrder, cacheKey)
	kmoeCoverCacheMu.Unlock()
	return data, mt, nil
}
