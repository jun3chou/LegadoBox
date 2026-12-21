package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const propfindRequestBody = `<?xml version="1.0" encoding="utf-8" ?>
<D:propfind xmlns:D="DAV:">
  <D:prop>
    <D:displayname/>
    <D:resourcetype/>
    <D:getcontentlength/>
    <D:getlastmodified/>
  </D:prop>
</D:propfind>`

type WebDavBookEntry struct {
	PendingImport bool   `json:"pendingImport,omitempty"`
	Type          string `json:"type"` // "dir" | "file"
	Name          string `json:"name"`
	Path          string `json:"path"` // relative path from configured root, e.g. "/科幻/三体.epub"
	Ext           string `json:"ext,omitempty"`
	Size          int64  `json:"size,omitempty"`
	SizeText      string `json:"sizeText,omitempty"`
	ModTime       string `json:"modTime,omitempty"`
	ModTimeUnix   int64  `json:"modTimeUnix,omitempty"`
	Imported      bool   `json:"imported,omitempty"`
}

func newWebDavBooksHTTPClient(src WebDavBookSource, responseHeaderTimeout time.Duration) (*http.Client, error) {
	if responseHeaderTimeout <= 0 {
		responseHeaderTimeout = 25 * time.Second
	}
	var proxyFunc func(*http.Request) (*url.URL, error)
	if strings.TrimSpace(src.ProxyURL) != "" {
		pu, err := url.Parse(strings.TrimSpace(src.ProxyURL))
		if err != nil {
			return nil, fmt.Errorf("代理地址无效: %w", err)
		}
		proxyFunc = http.ProxyURL(pu)
	}
	tr := &http.Transport{
		Proxy: proxyFunc,
		DialContext: (&net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ResponseHeaderTimeout: responseHeaderTimeout,
		TLSHandshakeTimeout:   10 * time.Second,
		TLSClientConfig:       &tls.Config{RootCAs: mergedRootCAs(), InsecureSkipVerify: src.InsecureSkipVerify},
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConnsPerHost:   4,
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return errors.New("重定向次数过多")
			}
			if len(via) > 0 {
				orig := via[0].URL
				if !sameWebDavOrigin(orig, req.URL) {
					req.Header.Del("Authorization")
					req.Header.Del("Cookie")
				}
			}
			return nil
		},
	}, nil
}

func sameWebDavOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func sanitizeWebDavRelPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return "/", nil
	}
	trimmed = strings.ReplaceAll(trimmed, "\\", "/")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", errors.New("非法的目录路径")
		}
	}
	cleaned := path.Clean("/" + trimmed)
	if cleaned == "." {
		return "/", nil
	}
	return cleaned, nil
}

func buildWebDavTargetURL(baseURL, relPath string, isDir bool) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", errors.New("WebDAV 地址格式无效")
	}
	basePath := strings.TrimRight(u.Path, "/")
	rel := strings.TrimPrefix(relPath, "/")
	if rel == "" {
		if isDir {
			u.Path = basePath + "/"
		} else {
			u.Path = basePath
			if u.Path == "" {
				u.Path = "/"
			}
		}
		return u.String(), nil
	}
	joined := basePath + "/" + rel
	if isDir && !strings.HasSuffix(joined, "/") {
		joined += "/"
	}
	u.Path = joined
	return u.String(), nil
}

func encodeBasicAuthHeader(username, password string) string {
	token := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	return "Basic " + token
}

func parseDigestChallenge(header string) map[string]string {
	idx := strings.Index(strings.ToLower(header), "digest ")
	if idx < 0 {
		return nil
	}
	rest := strings.TrimSpace(header[idx+len("digest "):])
	out := make(map[string]string)
	for len(rest) > 0 {
		rest = strings.TrimLeft(rest, ", ")
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(rest[:eq]))
		rest = strings.TrimSpace(rest[eq+1:])
		var val string
		if strings.HasPrefix(rest, `"`) {
			rest = rest[1:]
			end := strings.IndexByte(rest, '"')
			if end < 0 {
				val = rest
				rest = ""
			} else {
				val = rest[:end]
				rest = rest[end+1:]
			}
		} else {
			comma := strings.IndexByte(rest, ',')
			if comma < 0 {
				val = strings.TrimSpace(rest)
				rest = ""
			} else {
				val = strings.TrimSpace(rest[:comma])
				rest = rest[comma+1:]
			}
		}
		out[key] = val
	}
	return out
}

func digestHashHex(alg, s string) string {
	var h hash.Hash
	if strings.EqualFold(alg, "SHA-256") || strings.EqualFold(alg, "SHA-256-sess") {
		h = sha256.New()
	} else {
		h = md5.New()
	}
	_, _ = io.WriteString(h, s)
	return hex.EncodeToString(h.Sum(nil))
}

func buildDigestAuthHeader(method, reqURI, username, password string, params map[string]string) string {
	realm := params["realm"]
	nonce := params["nonce"]
	alg := params["algorithm"]
	if alg == "" {
		alg = "MD5"
	}
	opaque := params["opaque"]
	qopRaw := params["qop"]
	qop := ""
	for _, part := range strings.Split(qopRaw, ",") {
		if strings.TrimSpace(strings.ToLower(part)) == "auth" {
			qop = "auth"
			break
		}
	}

	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	cnonce := hex.EncodeToString(rnd[:])
	nc := "00000001"

	ha1 := digestHashHex(alg, username+":"+realm+":"+password)
	if strings.HasSuffix(strings.ToLower(alg), "-sess") {
		ha1 = digestHashHex(alg, ha1+":"+nonce+":"+cnonce)
	}
	ha2 := digestHashHex(alg, method+":"+reqURI)

	var resp string
	if qop != "" {
		resp = digestHashHex(alg, ha1+":"+nonce+":"+nc+":"+cnonce+":"+qop+":"+ha2)
	} else {
		resp = digestHashHex(alg, ha1+":"+nonce+":"+ha2)
	}

	parts := []string{
		fmt.Sprintf(`username="%s"`, username),
		fmt.Sprintf(`realm="%s"`, realm),
		fmt.Sprintf(`nonce="%s"`, nonce),
		fmt.Sprintf(`uri="%s"`, reqURI),
		fmt.Sprintf(`response="%s"`, resp),
	}
	if alg != "" {
		parts = append(parts, fmt.Sprintf(`algorithm=%s`, alg))
	}
	if opaque != "" {
		parts = append(parts, fmt.Sprintf(`opaque="%s"`, opaque))
	}
	if qop != "" {
		parts = append(parts, fmt.Sprintf(`qop=%s`, qop), fmt.Sprintf(`nc=%s`, nc), fmt.Sprintf(`cnonce="%s"`, cnonce))
	}
	return "Digest " + strings.Join(parts, ", ")
}

func doWebDavRequest(ctx context.Context, client *http.Client, src WebDavBookSource, method, targetURL string, headers map[string]string, body []byte) (*http.Response, error) {
	makeReq := func(authHeader string) (*http.Request, error) {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, targetURL, rdr)
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if authHeader != "" {
			req.Header.Set("Authorization", authHeader)
		}
		return req, nil
	}

	var initAuth string
	if src.Username != "" || src.Password != "" {
		initAuth = encodeBasicAuthHeader(src.Username, src.Password)
	}
	req, err := makeReq(initAuth)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && (src.Username != "" || src.Password != "") {
		wwwAuth := resp.Header.Get("WWW-Authenticate")
		if params := parseDigestChallenge(wwwAuth); params != nil && params["nonce"] != "" {
			_ = resp.Body.Close()
			u, _ := url.Parse(targetURL)
			reqURI := "/"
			if u != nil {
				reqURI = u.RequestURI()
			}
			digestAuth := buildDigestAuthHeader(method, reqURI, src.Username, src.Password, params)
			retryReq, rErr := makeReq(digestAuth)
			if rErr != nil {
				return nil, rErr
			}
			return client.Do(retryReq)
		}
	}
	return resp, nil
}

// Classify the cause without displaying URLs, proxy credentials or server text.
func webDavConnectionError(err error) error {
	var request *url.Error
	if errors.As(err, &request) {
		err = request.Err
	}
	var dns *net.DNSError
	var op *net.OpError
	var timeout net.Error
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var unknownCA x509.UnknownAuthorityError
	var cert *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.As(err, &dns):
		if dns.IsTimeout {
			return errors.New("Kindle 查询 DNS 超时，请检查网络和 DNS 设置")
		}
		if dns.IsNotFound {
			return errors.New("DNS 找不到该域名，请检查服务器地址")
		}
		return errors.New("Kindle 无法解析域名，请检查 DNS 设置")
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return errors.New("HTTPS 证书已过期或尚未生效，请检查 Kindle 时间")
	case errors.As(err, &hostname):
		return errors.New("HTTPS 证书与服务器域名不匹配")
	case errors.As(err, &unknownCA):
		return errors.New("Kindle 不信任该 HTTPS 证书的签发机构")
	case errors.As(err, &cert):
		return errors.New("HTTPS 证书校验失败，请检查地址、设备时间和证书")
	case errors.As(err, &op) && op.Op == "proxyconnect":
		return errors.New("Kindle 无法连接代理服务器，请检查代理地址和端口")
	case errors.Is(err, syscall.ECONNREFUSED):
		return errors.New("服务器拒绝连接，请检查地址和端口")
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return errors.New("Kindle 无法到达服务器，请检查网络和路由")
	case errors.Is(err, syscall.ECONNRESET):
		return errors.New("连接被对端重置")
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return errors.New("服务器在响应完成前关闭了连接")
	case strings.Contains(err.Error(), "TLS handshake timeout"):
		return errors.New("与服务器进行 HTTPS 握手超时")
	case errors.Is(err, http.ErrSchemeMismatch):
		return errors.New("HTTPS 请求收到了明文 HTTP 响应，请检查地址和端口")
	case strings.HasPrefix(err.Error(), "tls:"), strings.HasPrefix(err.Error(), "remote error: tls:"):
		return errors.New("HTTPS 握手失败，请检查服务器的 TLS 配置")
	case errors.As(err, &timeout) && timeout.Timeout():
		if op != nil && op.Op == "dial" {
			return errors.New("Kindle 连接服务器超时，请检查网络和端口")
		}
		return errors.New("等待 WebDAV 服务器响应超时")
	}
	return errors.New("连接 WebDAV 失败，请检查网络、地址和代理设置")
}

func friendlyWebDavError(status int, err error) error {
	if err != nil {
		return webDavConnectionError(err)
	}
	switch status {
	case http.StatusUnauthorized:
		return errors.New("WebDAV 认证失败（401），请检查用户名或密码")
	case http.StatusProxyAuthRequired:
		return errors.New("代理认证失败（407），请检查代理账号和密码")
	case http.StatusForbidden:
		return errors.New("WebDAV 无访问权限（403）")
	case http.StatusNotFound:
		return errors.New("WebDAV 目录或文件不存在（404）")
	case http.StatusMethodNotAllowed:
		return errors.New("目标服务不支持 WebDAV PROPFIND（405），请确认填写的是 WebDAV 挂载地址")
	case http.StatusTooManyRequests:
		return errors.New("WebDAV 请求过于频繁（429），请稍后再试")
	case http.StatusBadGateway:
		return errors.New("WebDAV 网关收到无效的上游响应（502）")
	case http.StatusServiceUnavailable:
		return errors.New("WebDAV 服务暂不可用（503）")
	case http.StatusGatewayTimeout:
		return errors.New("WebDAV 网关等待上游响应超时（504）")
	default:
		if status >= 500 {
			return fmt.Errorf("WebDAV 服务端异常（HTTP %d）", status)
		}
		return fmt.Errorf("WebDAV 返回异常状态（HTTP %d）", status)
	}
}

type wdBookMultiStatus struct {
	XMLName   xml.Name         `xml:"multistatus"`
	Responses []wdBookResponse `xml:"response"`
}

type wdBookResponse struct {
	Status    string           `xml:"status"`
	Href      string           `xml:"href"`
	PropStats []wdBookPropStat `xml:"propstat"`
}

type wdBookPropStat struct {
	Prop   wdBookProp `xml:"prop"`
	Status string     `xml:"status"`
}

type wdBookProp struct {
	DisplayName      string              `xml:"displayname"`
	ResourceType     *wdBookResourceType `xml:"resourcetype"`
	GetContentLength string              `xml:"getcontentlength"`
	GetLastModified  string              `xml:"getlastmodified"`
}

type wdBookResourceType struct {
	Collection *struct{} `xml:"collection"`
}

func decodeWebDavHrefPath(rawHref string) string {
	trimmed := strings.TrimSpace(rawHref)
	if trimmed == "" {
		return ""
	}
	// url.Parse decodes Path once for absolute and origin-relative hrefs.
	u, err := url.Parse(trimmed)
	if err != nil || u.Path == "" {
		return ""
	}
	trimmed = u.Path
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	return trimmed
}

func isHiddenOrSystemWebDavName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "@eaDir", "#recycle", "Thumbs.db", "desktop.ini":
		return true
	default:
		return false
	}
}

func parseWebDavModTime(raw string) (string, int64) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0
	}
	layouts := []string{
		time.RFC1123,
		time.RFC1123Z,
		time.RFC822,
		time.RFC3339,
		"Mon, 02 Jan 2006 15:04:05 MST",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			local := t.Local()
			return local.Format("01-02"), local.Unix()
		}
	}
	return "", 0
}

func parseWebDavPropfindXML(body []byte, baseURL, currentRelPath string, root string) ([]WebDavBookEntry, error) {
	var ms wdBookMultiStatus
	if err := xml.Unmarshal(body, &ms); err != nil {
		return nil, errors.New("未收到有效的 WebDAV 目录，请检查挂载地址和登录状态")
	}
	if ms.XMLName.Space != "" && ms.XMLName.Space != "DAV:" {
		return nil, errors.New("无效的 WebDAV 目录响应")
	}
	is070 := isLegadoAtLeast(root, 0, 7, 0)
	baseParsed, _ := url.Parse(baseURL)
	basePath := "/"
	if baseParsed != nil && strings.TrimRight(baseParsed.Path, "/") != "" {
		basePath = strings.TrimRight(baseParsed.Path, "/")
	}
	curFull := basePath
	if currentRelPath != "/" {
		if basePath == "/" {
			curFull = currentRelPath
		} else {
			curFull = basePath + currentRelPath
		}
	}
	curFullClean := strings.TrimRight(curFull, "/")
	if curFullClean == "" {
		curFullClean = "/"
	}

	entries := make([]WebDavBookEntry, 0, len(ms.Responses))
	seenPath := make(map[string]bool)

	for _, resp := range ms.Responses {
		decodedPath := decodeWebDavHrefPath(resp.Href)
		if decodedPath == "" {
			continue
		}
		cleanHref := strings.TrimRight(decodedPath, "/")
		if cleanHref == "" {
			cleanHref = "/"
		}
		if fields := strings.Fields(resp.Status); len(fields) >= 2 {
			if code, _ := strconv.Atoi(fields[1]); code >= 400 {
				if cleanHref == curFullClean {
					return nil, friendlyWebDavError(code, nil)
				}
				continue
			}
		}
		if cleanHref == curFullClean {
			continue
		}

		// Map full DAV path back to relative path under configured root.
		var relPath string
		if basePath == "/" {
			relPath = cleanHref
		} else if strings.HasPrefix(cleanHref, basePath+"/") {
			relPath = strings.TrimPrefix(cleanHref, basePath)
		} else if cleanHref == basePath {
			continue
		} else {
			continue
		}
		if relPath == "" || relPath == "/" || relPath == currentRelPath {
			continue
		}
		if path.Dir(cleanHref) != curFullClean || seenPath[relPath] {
			continue
		}

		var chosenProp *wdBookProp
		for i := range resp.PropStats {
			ps := &resp.PropStats[i]
			if ps.Status == "" || strings.Contains(ps.Status, " 200 ") {
				chosenProp = &ps.Prop
				break
			}
		}
		if chosenProp == nil && len(resp.PropStats) > 0 {
			continue
		}

		filename := path.Base(relPath)
		if isHiddenOrSystemWebDavName(filename) {
			continue
		}
		name := filename
		if chosenProp != nil && strings.TrimSpace(chosenProp.DisplayName) != "" {
			dn := strings.TrimSpace(chosenProp.DisplayName)
			if !strings.Contains(dn, "/") && !strings.Contains(dn, "\\") {
				name = dn
			}
		}
		if isHiddenOrSystemWebDavName(name) {
			continue
		}

		isDir := strings.HasSuffix(decodedPath, "/")
		if chosenProp != nil && chosenProp.ResourceType != nil && chosenProp.ResourceType.Collection != nil {
			isDir = true
		}

		if isDir {
			seenPath[relPath] = true
			entries = append(entries, WebDavBookEntry{
				Type: "dir",
				Name: name,
				Path: relPath,
			})
			continue
		}

		if _, _, known := legadoBookLimitsForVersion(is070, filename); !known {
			continue
		}

		var size int64
		if chosenProp != nil && strings.TrimSpace(chosenProp.GetContentLength) != "" {
			if n, err := strconv.ParseInt(strings.TrimSpace(chosenProp.GetContentLength), 10, 64); err == nil && n >= 0 {
				size = n
			}
		}
		modText, modUnix := "", int64(0)
		if chosenProp != nil {
			modText, modUnix = parseWebDavModTime(chosenProp.GetLastModified)
		}
		ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(filename), "."))
		if strings.HasSuffix(strings.ToLower(filename), ".fb2.zip") {
			ext = "FB2.ZIP"
		}

		seenPath[relPath] = true
		entries = append(entries, WebDavBookEntry{
			Type:        "file",
			Name:        name,
			Path:        relPath,
			Ext:         ext,
			Size:        size,
			SizeText:    formatBytesCompact(size),
			ModTime:     modText,
			ModTimeUnix: modUnix,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Type != entries[j].Type {
			return entries[i].Type == "dir"
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	return entries, nil
}

func listWebDavBooksDir(ctx context.Context, root string, src WebDavBookSource, relPath string) ([]WebDavBookEntry, string, error) {
	cleanRel, err := sanitizeWebDavRelPath(relPath)
	if err != nil {
		return nil, "", err
	}
	targetURL, err := buildWebDavTargetURL(src.URL, cleanRel, true)
	if err != nil {
		return nil, "", err
	}
	client, err := newWebDavBooksHTTPClient(src, 25*time.Second)
	if err != nil {
		return nil, "", err
	}
	defer client.CloseIdleConnections()
	resp, err := doWebDavRequest(ctx, client, src, "PROPFIND", targetURL, map[string]string{
		"Depth":        "1",
		"Content-Type": "application/xml; charset=utf-8",
	}, []byte(propfindRequestBody))
	if err != nil {
		return nil, "", friendlyWebDavError(0, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		return nil, "", friendlyWebDavError(resp.StatusCode, nil)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取 WebDAV 目录失败，%w", webDavConnectionError(err))
	}
	if len(body) > 8<<20 {
		return nil, "", errors.New("目录过大，请选择更小的子目录作为书库")
	}
	entries, err := parseWebDavPropfindXML(body, src.URL, cleanRel, root)
	if err != nil {
		return nil, "", err
	}
	return entries, cleanRel, nil
}

func testWebDavBookSource(ctx context.Context, root string, src WebDavBookSource) (int, error) {
	entries, _, err := listWebDavBooksDir(ctx, root, src, "/")
	return len(entries), err
}

type webDavStagedBook struct {
	tempPath, name, hash string
	size                 int64
}

// Kindle user storage can be FAT. Reserve an unused name without relying on hard links.
func (b webDavStagedBook) publish() (string, error) {
	dir := filepath.Dir(b.tempPath)
	ext := filepath.Ext(b.name)
	if strings.HasSuffix(strings.ToLower(b.name), ".fb2.zip") {
		ext = b.name[len(b.name)-len(".fb2.zip"):]
	}
	for n := 0; n <= 999; n++ {
		name := b.name
		if n > 0 {
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(b.name, ext), n, ext)
		}
		dst := filepath.Join(dir, name)
		reservation, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("创建收件箱文件失败: %w", err)
		}
		if err = reservation.Close(); err == nil {
			err = os.Rename(b.tempPath, dst)
		}
		if err != nil {
			_ = os.Remove(dst)
			return "", fmt.Errorf("保存电子书失败: %w", err)
		}
		return dst, nil
	}
	return "", errors.New("收件箱内同名文件过多，请先整理")
}

func stageWebDavBook(ctx context.Context, root string, src WebDavBookSource, relPath string, declaredSize int64, destDir string, idle time.Duration, onProgress func(int64, int64)) (book webDavStagedBook, err error) {
	cleanRel, err := sanitizeWebDavRelPath(relPath)
	if err != nil || cleanRel == "/" || declaredSize < 0 {
		return book, errors.New("无效的电子书路径或大小")
	}
	book.name = sanitizeUploadFilename(path.Base(cleanRel))
	if status, msg := validateBookUploadBudget(root, book.name, declaredSize); status != 0 {
		return book, errors.New(msg)
	}
	targetURL, err := buildWebDavTargetURL(src.URL, cleanRel, false)
	if err != nil {
		return book, err
	}
	client, err := newWebDavBooksHTTPClient(src, 45*time.Second)
	if err != nil {
		return book, err
	}
	defer client.CloseIdleConnections()
	transfer, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := doWebDavRequest(transfer, client, src, http.MethodGet, targetURL, map[string]string{"Accept-Encoding": "identity"}, nil)
	if err != nil {
		return book, friendlyWebDavError(0, err)
	}
	defer resp.Body.Close()
	// No Range was requested. Never publish a partial response.
	if resp.StatusCode == http.StatusPartialContent || resp.Header.Get("Content-Range") != "" {
		return book, errors.New("书库只返回了部分文件，请重新下载")
	}
	if resp.StatusCode != http.StatusOK {
		return book, friendlyWebDavError(resp.StatusCode, nil)
	}
	total := declaredSize
	if resp.ContentLength >= 0 {
		if total > 0 && total != resp.ContentLength {
			return book, errors.New("文件大小与目录不符，请刷新后重试")
		}
		total = resp.ContentLength
	}
	if status, msg := validateBookUploadBudget(root, book.name, total); status != 0 {
		return book, errors.New(msg)
	}
	maxBytes, _, _ := legadoBookLimitsForRoot(root, book.name)
	if err = os.MkdirAll(destDir, 0755); err != nil {
		return book, fmt.Errorf("创建收件箱失败: %w", err)
	}
	f, err := os.CreateTemp(destDir, ".webdav-*.part")
	if err != nil {
		return book, fmt.Errorf("创建临时文件失败: %w", err)
	}
	book.tempPath = f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(book.tempPath)
		}
	}()
	stalled := errors.New("下载长时间没有进度，请检查网络后重试")
	timer := time.AfterFunc(idle, func() { cancel(stalled) })
	defer timer.Stop()
	buf := make([]byte, 32*1024)
	sum := sha256.New()
	var head []byte
	for {
		n, readErr := resp.Body.Read(buf)
		if cause := context.Cause(transfer); cause != nil {
			return book, cause
		}
		if n > 0 {
			timer.Reset(idle)
			if book.size+int64(n) > maxBytes || (total > 0 && book.size+int64(n) > total) {
				return book, errors.New("文件超出预期大小或导入上限")
			}
			if total == 0 && (book.size>>22) != ((book.size+int64(n))>>22) {
				if status, msg := validateBookUploadBudget(root, book.name, book.size+int64(n)); status != 0 {
					return book, errors.New(msg)
				}
			}
			if len(head) < 512 {
				head = append(head, buf[:min(n, 512-len(head))]...)
			}
			if _, err = f.Write(buf[:n]); err != nil {
				return book, fmt.Errorf("写入电子书失败: %w", err)
			}
			_, _ = sum.Write(buf[:n])
			book.size += int64(n)
			if onProgress != nil {
				onProgress(book.size, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return book, fmt.Errorf("下载中断: %w", readErr)
		}
	}
	timer.Stop()
	if book.size == 0 || (total > 0 && book.size != total) {
		return book, errors.New("下载文件为空或不完整，请重试")
	}
	ext := strings.ToLower(filepath.Ext(book.name))
	if ext != ".html" && ext != ".htm" {
		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		start := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(string(head), "\uFEFF")))
		if strings.HasPrefix(contentType, "text/html") || strings.HasPrefix(contentType, "application/xhtml+xml") || strings.HasPrefix(start, "<!doctype html") || strings.HasPrefix(start, "<html") {
			return book, errors.New("下载地址返回了网页，请检查书库登录状态")
		}
	}
	if err = f.Close(); err != nil {
		return book, fmt.Errorf("关闭电子书失败: %w", err)
	}
	book.hash = hex.EncodeToString(sum.Sum(nil))
	return book, nil
}
