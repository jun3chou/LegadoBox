package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	webdavProxyHopHeader = "X-LegadoBox-Proxy-Hop"
	syncPeerTokenHeader  = "X-LegadoBox-Peer-Token"
	syncPeerPinHeader    = "X-LegadoBox-Pin"
	maxWebDavFileBytes   = 512 << 20
)

var errWebDavPayloadTooLarge = errors.New("payload too large")

func newWebDavStreamClient(responseHeaderTimeout time.Duration) *http.Client {
	if responseHeaderTimeout <= 0 {
		responseHeaderTimeout = 45 * time.Second
	}
	return &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   8 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ResponseHeaderTimeout: responseHeaderTimeout,
			IdleConnTimeout:       30 * time.Second,
			MaxIdleConnsPerHost:   4,
		},
	}
}

type webdavETagEntry struct {
	size        int64
	modUnixNano int64
	etag        string
}

type WebDavManifestItem struct {
	RelPath     string `json:"relPath"`
	Size        int64  `json:"size"`
	ModTimeUnix int64  `json:"modTimeUnix"`
	SHA256      string `json:"sha256"`
}

type WebDavSyncResult struct {
	PulledFiles  int `json:"pulledFiles"`
	PushedFiles  int `json:"pushedFiles"`
	SkippedFiles int `json:"skippedFiles"`
}

type LegadoWebDavStatus struct {
	Configured bool   `json:"configured"`
	MatchesBox bool   `json:"matchesBox"`
	URL        string `json:"url,omitempty"`
	AutoSync   bool   `json:"autoSync"`
	AllowHttp  bool   `json:"allowHttp"`
	Expected   string `json:"expectedUrl"`
}

func webdavStoreDir(root string) string {
	return filepath.Join(root, "legado-box", "webdav-store")
}

func (a *App) getWebDavRev() int64 {
	a.webdavMu.RLock()
	rev := a.webdavRev
	a.webdavMu.RUnlock()
	if rev > 0 {
		return rev
	}
	store := webdavStoreDir(a.root)
	var latest int64
	_ = filepath.Walk(store, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || strings.HasSuffix(info.Name(), ".tmp") {
			return nil
		}
		if t := info.ModTime().Unix(); t > latest {
			latest = t
		}
		return nil
	})
	if latest > 0 {
		a.webdavMu.Lock()
		if a.webdavRev == 0 {
			a.webdavRev = latest
		}
		rev = a.webdavRev
		a.webdavMu.Unlock()
	}
	return rev
}

func (a *App) bumpWebDavRev() int64 {
	now := time.Now().Unix()
	if now <= a.webdavRev {
		now = a.webdavRev + 1
	}
	a.webdavRev = now
	return now
}

func (a *App) clearProxyHubCache() {
	a.activeProxyHubMu.Lock()
	a.activeProxyHubURL = ""
	a.activeProxyHubUntil = time.Time{}
	a.activeProxyHubMu.Unlock()
}

func isLoopbackRemote(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (a *App) matchCurrentPin(candidate string) bool {
	expected := a.currentPin()
	got := strings.TrimSpace(candidate)
	if len(expected) != 4 || len(got) != 4 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func (a *App) requireWebDavAuth(r *http.Request) bool {
	if !a.isPinRequired() {
		return true
	}
	if isLoopbackRemote(r.RemoteAddr) {
		return true
	}
	if tok := r.Header.Get(syncPeerTokenHeader); tok != "" && a.isValidTrustedPeerToken(tok) {
		return true
	}
	if pin := r.Header.Get(syncPeerPinHeader); pin != "" && a.matchCurrentPin(pin) {
		return true
	}
	if _, pass, ok := r.BasicAuth(); ok && a.matchCurrentPin(pass) {
		return true
	}
	return false
}

func cleanWebDavRelPath(rawURLPath string) (string, bool) {
	trimmed := strings.TrimPrefix(rawURLPath, "/webdav")
	if trimmed == "" || trimmed == "/" {
		return "", true
	}
	if strings.ContainsRune(trimmed, 0) || strings.ContainsRune(trimmed, '\\') {
		return "", false
	}
	parts := strings.Split(trimmed, "/")
	cleanParts := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", false
		}
		cleanParts = append(cleanParts, seg)
	}
	return strings.Join(cleanParts, "/"), true
}

func isTempWebDavFile(name string) bool {
	return strings.HasPrefix(name, ".lb-put-") && strings.HasSuffix(name, ".tmp")
}

func (a *App) computeStrongETagLocked(relPath, absPath string, info os.FileInfo) (string, string, error) {
	modNano := info.ModTime().UnixNano()
	sz := info.Size()
	if a.webdavETagCache != nil {
		if cached, ok := a.webdavETagCache[relPath]; ok && cached.size == sz && cached.modUnixNano == modNano && cached.etag != "" {
			return cached.etag, strings.Trim(cached.etag, `"`), nil
		}
	}
	sumHex, err := sha256FileHex(absPath)
	if err != nil {
		return "", "", err
	}
	etag := `"` + sumHex + `"`
	if a.webdavETagCache == nil {
		a.webdavETagCache = make(map[string]webdavETagEntry)
	}
	a.webdavETagCache[relPath] = webdavETagEntry{
		size:        sz,
		modUnixNano: modNano,
		etag:        etag,
	}
	return etag, sumHex, nil
}

func parseETagHeaderTokens(header string) []string {
	var tokens []string
	i := 0
	n := len(header)
	for i < n {
		for i < n && (header[i] == ' ' || header[i] == '\t' || header[i] == ',') {
			i++
		}
		if i >= n {
			break
		}
		if header[i] == '*' {
			tokens = append(tokens, "*")
			i++
			continue
		}
		start := i
		if i+2 <= n && (header[i] == 'W' || header[i] == 'w') && header[i+1] == '/' {
			i += 2
		}
		if i < n && header[i] == '"' {
			i++
			for i < n {
				if header[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if header[i] == '"' {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, strings.TrimSpace(header[start:i]))
			continue
		}
		for i < n && header[i] != ',' {
			i++
		}
		tok := strings.TrimSpace(header[start:i])
		if tok != "" {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

func normalizeStrongETagToken(tok string) (string, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.HasPrefix(tok, "W/") || strings.HasPrefix(tok, "w/") {
		return "", false
	}
	if !strings.HasPrefix(tok, `"`) {
		tok = `"` + strings.Trim(tok, `"`) + `"`
	}
	return tok, true
}

func matchIfMatch(header, currentETag string, exists bool) bool {
	tokens := parseETagHeaderTokens(header)
	if len(tokens) == 0 {
		return true
	}
	if !exists {
		return false
	}
	for _, tok := range tokens {
		if tok == "*" {
			return true
		}
		norm, strong := normalizeStrongETagToken(tok)
		if strong && norm == currentETag {
			return true
		}
	}
	return false
}

func matchIfNoneMatch(header, currentETag string, exists bool, strongOnly bool) bool {
	tokens := parseETagHeaderTokens(header)
	if len(tokens) == 0 {
		return false
	}
	if !exists {
		return false
	}
	for _, tok := range tokens {
		if tok == "*" {
			return true
		}
		if strongOnly {
			norm, strong := normalizeStrongETagToken(tok)
			if strong && norm == currentETag {
				return true
			}
		} else {
			clean := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(tok), "W/"), "w/")
			if !strings.HasPrefix(clean, `"`) {
				clean = `"` + strings.Trim(clean, `"`) + `"`
			}
			if clean == currentETag {
				return true
			}
		}
	}
	return false
}

func (a *App) discoverOnlineWebDavPeers(ctx context.Context, excludeDeviceID string) []DiscoveredPeer {
	selfID := a.getDeviceID()
	candidates := make(map[string]DiscoveredPeer)
	if discovered, err := discoverAppUDPPeersFn(a, a.getDiscoverPort(), 400*time.Millisecond); err == nil {
		for _, p := range discovered {
			if p.DeviceID != "" && p.DeviceID != selfID && p.DeviceID != excludeDeviceID {
				candidates[p.DeviceID] = p
			}
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	for _, kp := range a.listKnownPeers() {
		if kp.DeviceID == "" || kp.DeviceID == selfID || kp.DeviceID == excludeDeviceID || kp.IP == "" || kp.Port <= 0 {
			continue
		}
		if _, already := candidates[kp.DeviceID]; already {
			continue
		}
		if probed, err := probePeerInfo(probeCtx, kp.IP, kp.Port); err == nil && probed.DeviceID != "" && probed.DeviceID != selfID && probed.DeviceID != excludeDeviceID {
			candidates[probed.DeviceID] = probed
		}
	}

	peers := make([]DiscoveredPeer, 0, len(candidates))
	for _, p := range candidates {
		if p.IP == "" || p.Port <= 0 {
			continue
		}
		if p.RequirePin && a.getPeerToken(p.DeviceID) == "" {
			continue
		}
		peers = append(peers, p)
	}
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].WebDavRev != peers[j].WebDavRev {
			return peers[i].WebDavRev > peers[j].WebDavRev
		}
		return peers[i].DeviceID < peers[j].DeviceID
	})
	return peers
}

func (a *App) resolveWebDavProxyTarget(ctx context.Context) (string, string, string) {
	if !a.isLanSyncEnabled() {
		return "", "", ""
	}
	a.activeProxyHubMu.Lock()
	if time.Now().Before(a.activeProxyHubUntil) {
		cached := a.activeProxyHubURL
		a.activeProxyHubMu.Unlock()
		if cached == "" {
			return "", "", ""
		}
		// Cached format: "http://ip:port|deviceId"
		parts := strings.SplitN(cached, "|", 2)
		if len(parts) == 2 {
			return parts[0], a.getPeerToken(parts[1]), parts[1]
		}
		return cached, "", ""
	}
	a.activeProxyHubMu.Unlock()

	selfID := a.getDeviceID()
	selfRev := a.getWebDavRev()
	peers := a.discoverOnlineWebDavPeers(ctx, "")

	var chosen *DiscoveredPeer
	for i := range peers {
		p := peers[i]
		if p.WebDavRev > selfRev || (p.WebDavRev == selfRev && p.DeviceID < selfID) {
			chosen = &p
			break
		}
	}

	target := ""
	peerID := ""
	peerTok := ""
	cacheVal := ""
	if chosen != nil && chosen.IP != "" && chosen.Port > 0 {
		target = fmt.Sprintf("http://%s", net.JoinHostPort(chosen.IP, strconv.Itoa(chosen.Port)))
		peerID = chosen.DeviceID
		peerTok = a.getPeerToken(peerID)
		cacheVal = target + "|" + peerID
	}

	a.activeProxyHubMu.Lock()
	a.activeProxyHubURL = cacheVal
	a.activeProxyHubUntil = time.Now().Add(20 * time.Second)
	a.activeProxyHubMu.Unlock()
	return target, peerTok, peerID
}

func (a *App) proxyWebDavRequest(w http.ResponseWriter, r *http.Request, targetBase, peerToken, peerID string) bool {
	targetURL := strings.TrimRight(targetBase, "/") + r.URL.RequestURI()
	var bodyReader io.Reader
	if r.Body != nil {
		bodyReader = r.Body
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, bodyReader)
	if err != nil {
		return false
	}
	if r.ContentLength >= 0 {
		req.ContentLength = r.ContentLength
	}
	req.Header.Set(webdavProxyHopHeader, "1")
	if peerToken != "" {
		req.Header.Set(syncPeerTokenHeader, peerToken)
	}
	for _, hdr := range []string{"Depth", "If-Match", "If-None-Match", "Content-Type", "Range", "Overwrite", "Destination"} {
		if v := r.Header.Get(hdr); v != "" {
			req.Header.Set(hdr, v)
		}
	}

	client := newWebDavStreamClient(45 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("webdav proxy to %s failed, falling back to local store: %v", targetBase, err)
		a.clearProxyHubCache()
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		a.clearPeerToken(peerID)
		a.clearProxyHubCache()
		return false
	}
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false
	}

	for k, vals := range resp.Header {
		if strings.EqualFold(k, "Transfer-Encoding") || strings.EqualFold(k, "Connection") {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-LegadoBox-Proxy-Target", targetBase)
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
	return true
}

func (a *App) handleWebDav(w http.ResponseWriter, r *http.Request) {
	a.touchActivity()
	if !a.requireWebDavAuth(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="LegadoBox WebDAV"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	relPath, ok := cleanWebDavRelPath(r.URL.Path)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	triedPeerID := ""
	if r.Header.Get(webdavProxyHopHeader) == "" {
		if targetBase, peerToken, peerID := a.resolveWebDavProxyTarget(r.Context()); targetBase != "" {
			if a.proxyWebDavRequest(w, r, targetBase, peerToken, peerID) {
				return
			}
			triedPeerID = peerID
		}
	}

	storeRoot := webdavStoreDir(a.root)
	if err := os.MkdirAll(storeRoot, 0o755); err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	absPath := storeRoot
	if relPath != "" {
		absPath = filepath.Join(storeRoot, filepath.FromSlash(relPath))
	}

	switch r.Method {
	case http.MethodOptions:
		w.Header().Set("DAV", "1, 2")
		w.Header().Set("MS-Author-Via", "DAV")
		w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, PROPFIND")
		w.WriteHeader(http.StatusOK)
	case "PROPFIND":
		a.handleWebDavPropfind(w, r, storeRoot, relPath, absPath)
	case "MKCOL":
		a.handleWebDavMkcol(w, relPath, absPath)
	case http.MethodGet, http.MethodHead:
		a.handleWebDavGet(w, r, relPath, absPath, triedPeerID)
	case http.MethodPut:
		a.handleWebDavPut(w, r, relPath, absPath)
	case http.MethodDelete:
		a.handleWebDavDelete(w, r, relPath, absPath)
	default:
		w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, PROPFIND")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func formatWebDavHref(relPath string, isDir bool) string {
	if relPath == "" {
		return "/webdav/"
	}
	parts := strings.Split(relPath, "/")
	escaped := make([]string, 0, len(parts))
	for _, p := range parts {
		escaped = append(escaped, url.PathEscape(p))
	}
	h := "/webdav/" + strings.Join(escaped, "/")
	if isDir && !strings.HasSuffix(h, "/") {
		h += "/"
	}
	return h
}

type davPropStat struct {
	XMLName xml.Name `xml:"d:propstat"`
	Prop    davProp  `xml:"d:prop"`
	Status  string   `xml:"d:status"`
}

type davProp struct {
	ResourceType     davResourceType `xml:"d:resourcetype"`
	GetContentLength *int64          `xml:"d:getcontentlength,omitempty"`
	GetETag          string          `xml:"d:getetag,omitempty"`
	GetLastModified  string          `xml:"d:getlastmodified,omitempty"`
}

type davResourceType struct {
	Collection *struct{} `xml:"d:collection,omitempty"`
}

type davResponse struct {
	XMLName  xml.Name    `xml:"d:response"`
	Href     string      `xml:"d:href"`
	PropStat davPropStat `xml:"d:propstat"`
}

type davMultiStatus struct {
	XMLName   xml.Name      `xml:"d:multistatus"`
	XmlnsD    string        `xml:"xmlns:d,attr"`
	Responses []davResponse `xml:"d:response"`
}

func (a *App) handleWebDavPropfind(w http.ResponseWriter, r *http.Request, storeRoot, relPath, absPath string) {
	depth := strings.ToLower(strings.TrimSpace(r.Header.Get("Depth")))
	if depth == "" {
		depth = "1"
	}
	if depth != "0" && depth != "1" && depth != "infinity" {
		http.Error(w, "Invalid Depth", http.StatusBadRequest)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 256*1024))

	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	info, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var responses []davResponse
	addEntry := func(rel, abs string, st os.FileInfo) error {
		isDir := st.IsDir()
		prop := davProp{
			GetLastModified: st.ModTime().UTC().Format(http.TimeFormat),
		}
		if isDir {
			prop.ResourceType = davResourceType{Collection: &struct{}{}}
		} else {
			sz := st.Size()
			prop.GetContentLength = &sz
			etag, _, err := a.computeStrongETagLocked(rel, abs, st)
			if err != nil {
				return err
			}
			prop.GetETag = etag
		}
		responses = append(responses, davResponse{
			Href: formatWebDavHref(rel, isDir),
			PropStat: davPropStat{
				Prop:   prop,
				Status: "HTTP/1.1 200 OK",
			},
		})
		return nil
	}

	var walkPropfind func(curRel, curAbs string, curInfo os.FileInfo, remainingDepth int) error
	walkPropfind = func(curRel, curAbs string, curInfo os.FileInfo, remainingDepth int) error {
		if err := addEntry(curRel, curAbs, curInfo); err != nil {
			return err
		}
		if !curInfo.IsDir() || remainingDepth <= 0 {
			return nil
		}
		entries, err := os.ReadDir(curAbs)
		if err != nil {
			return err
		}
		for _, ent := range entries {
			if isTempWebDavFile(ent.Name()) {
				continue
			}
			childRel := ent.Name()
			if curRel != "" {
				childRel = path.Join(curRel, ent.Name())
			}
			childAbs := filepath.Join(curAbs, ent.Name())
			childInfo, err := ent.Info()
			if err != nil {
				continue
			}
			if err := walkPropfind(childRel, childAbs, childInfo, remainingDepth-1); err != nil {
				return err
			}
		}
		return nil
	}

	maxDepth := 0
	if depth == "1" {
		maxDepth = 1
	} else if depth == "infinity" {
		maxDepth = 4
	}
	if err := walkPropfind(relPath, absPath, info, maxDepth); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	doc := davMultiStatus{
		XmlnsD:    "DAV:",
		Responses: responses,
	}
	xmlBytes, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(xmlBytes)
}

func (a *App) handleWebDavMkcol(w http.ResponseWriter, relPath, absPath string) {
	if relPath == "" {
		http.Error(w, "Collection already exists", http.StatusMethodNotAllowed)
		return
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	if _, err := os.Stat(absPath); err == nil {
		http.Error(w, "Already exists", http.StatusMethodNotAllowed)
		return
	}
	parent := filepath.Dir(absPath)
	pInfo, err := os.Stat(parent)
	if err != nil || !pInfo.IsDir() {
		http.Error(w, "Parent collection missing", http.StatusConflict)
		return
	}
	if err := os.Mkdir(absPath, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.bumpWebDavRev()
	w.WriteHeader(http.StatusCreated)
}

func (a *App) fetchWebDavFileFromOnlinePeers(ctx context.Context, relPath, excludePeerID string) bool {
	peers := a.discoverOnlineWebDavPeers(ctx, excludePeerID)
	if len(peers) == 0 {
		return false
	}
	client := newWebDavStreamClient(20 * time.Second)
	for _, p := range peers {
		if ctx.Err() != nil {
			return false
		}
		targetURL := fmt.Sprintf(
			"http://%s/api/sync/peer/webdav-file?path=%s",
			net.JoinHostPort(p.IP, strconv.Itoa(p.Port)),
			url.QueryEscape(relPath),
		)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set(webdavProxyHopHeader, "1")
		a.setPeerAuthHeaders(req, a.getPeerToken(p.DeviceID))
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			a.clearPeerToken(p.DeviceID)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			continue
		}
		var mtime int64
		if mh := strings.TrimSpace(resp.Header.Get("X-LegadoBox-MTime")); mh != "" {
			if parsed, perr := strconv.ParseInt(mh, 10, 64); perr == nil && parsed > 0 {
				mtime = parsed
			}
		}
		_, writeErr := a.writeWebDavLocalFileFromReader(relPath, resp.Body, mtime, false)
		resp.Body.Close()
		if writeErr == nil {
			return true
		}
		log.Printf("webdav fallback heal %s from %s failed: %v", relPath, p.IP, writeErr)
	}
	return false
}

func (a *App) handleWebDavGet(w http.ResponseWriter, r *http.Request, relPath, absPath, excludePeerID string) {
	a.webdavMu.Lock()
	info, err := os.Stat(absPath)
	if err != nil && os.IsNotExist(err) && r.Header.Get(webdavProxyHopHeader) == "" && a.isLanSyncEnabled() && relPath != "" {
		a.webdavMu.Unlock()
		if a.fetchWebDavFileFromOnlinePeers(r.Context(), relPath, excludePeerID) {
			a.webdavMu.Lock()
			info, err = os.Stat(absPath)
		} else {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
	}
	if err != nil {
		a.webdavMu.Unlock()
		if os.IsNotExist(err) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		a.webdavMu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		return
	}
	etag, _, err := a.computeStrongETagLocked(relPath, absPath, info)
	a.webdavMu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if inm := r.Header.Get("If-None-Match"); inm != "" && matchIfNoneMatch(inm, etag, true, false) {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}

	f, err := os.Open(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(absPath), info.ModTime(), f)
}

func (a *App) handleWebDavPut(w http.ResponseWriter, r *http.Request, relPath, absPath string) {
	if relPath == "" {
		http.Error(w, "Cannot PUT to root collection", http.StatusMethodNotAllowed)
		return
	}

	parent := filepath.Dir(absPath)
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	if pInfo, err := os.Stat(parent); err != nil {
		if !os.IsNotExist(err) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if mkErr := os.MkdirAll(parent, 0o755); mkErr != nil {
			http.Error(w, mkErr.Error(), http.StatusInternalServerError)
			return
		}
	} else if !pInfo.IsDir() {
		http.Error(w, "Parent collection missing", http.StatusConflict)
		return
	}

	var exists bool
	var currentETag string
	if st, err := os.Stat(absPath); err == nil {
		if st.IsDir() {
			http.Error(w, "Target is a collection", http.StatusMethodNotAllowed)
			return
		}
		exists = true
		etag, _, err := a.computeStrongETagLocked(relPath, absPath, st)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		currentETag = etag
	} else if !os.IsNotExist(err) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if inm := r.Header.Get("If-None-Match"); inm != "" {
		if matchIfNoneMatch(inm, currentETag, exists, true) {
			if exists {
				w.Header().Set("ETag", currentETag)
			}
			http.Error(w, "Precondition Failed", http.StatusPreconditionFailed)
			return
		}
	}
	if im := r.Header.Get("If-Match"); im != "" {
		if !matchIfMatch(im, currentETag, exists) {
			if exists {
				w.Header().Set("ETag", currentETag)
			}
			http.Error(w, "Precondition Failed", http.StatusPreconditionFailed)
			return
		}
	}

	tmpPath := filepath.Join(parent, fmt.Sprintf(".lb-put-%d.tmp", time.Now().UnixNano()))
	tmpFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmpFile, h), io.LimitReader(r.Body, maxWebDavFileBytes+1))
	closeErr := tmpFile.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		http.Error(w, "Write failed", http.StatusInternalServerError)
		return
	}
	if written > maxWebDavFileBytes {
		_ = os.Remove(tmpPath)
		http.Error(w, "Payload too large", http.StatusRequestEntityTooLarge)
		return
	}

	if err := os.Rename(tmpPath, absPath); err != nil {
		_ = os.Remove(tmpPath)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	newETag := `"` + hex.EncodeToString(h.Sum(nil)) + `"`
	if st, err := os.Stat(absPath); err == nil {
		if a.webdavETagCache == nil {
			a.webdavETagCache = make(map[string]webdavETagEntry)
		}
		a.webdavETagCache[relPath] = webdavETagEntry{
			size:        st.Size(),
			modUnixNano: st.ModTime().UnixNano(),
			etag:        newETag,
		}
	}
	a.bumpWebDavRev()

	w.Header().Set("ETag", newETag)
	if exists {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
	if a.isLanSyncEnabled() && relPath != "" {
		a.scheduleWebDavFileMirror(relPath)
	}
}

func (a *App) scheduleWebDavFileMirror(relPath string) {
	if relPath == "" {
		return
	}
	select {
	case <-a.shutdownCh:
		return
	default:
	}
	a.webdavMirrorMu.Lock()
	if a.webdavMirrorPending == nil {
		a.webdavMirrorPending = make(map[string]bool)
	}
	a.webdavMirrorPending[relPath] = true
	shouldStart := !a.webdavMirrorRunning
	if shouldStart {
		a.webdavMirrorRunning = true
	}
	a.webdavMirrorMu.Unlock()
	if shouldStart {
		go a.runWebDavMirrorLoop()
	}
}

func (a *App) runWebDavMirrorLoop() {
	for {
		select {
		case <-a.shutdownCh:
			a.webdavMirrorMu.Lock()
			a.webdavMirrorRunning = false
			a.webdavMirrorPending = nil
			a.webdavMirrorMu.Unlock()
			return
		default:
		}

		a.webdavMirrorMu.Lock()
		var batch []string
		for p := range a.webdavMirrorPending {
			batch = append(batch, p)
		}
		a.webdavMirrorPending = make(map[string]bool)
		if len(batch) == 0 {
			a.webdavMirrorRunning = false
			a.webdavMirrorMu.Unlock()
			return
		}
		a.webdavMirrorMu.Unlock()

		sort.Strings(batch)
		for _, relPath := range batch {
			select {
			case <-a.shutdownCh:
				a.webdavMirrorMu.Lock()
				a.webdavMirrorRunning = false
				a.webdavMirrorPending = nil
				a.webdavMirrorMu.Unlock()
				return
			default:
			}
			a.mirrorWebDavFileToPeers(relPath)
		}
	}
}

func (a *App) mirrorWebDavFileToPeers(relPath string) {
	if !a.isLanSyncEnabled() || relPath == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		select {
		case <-a.shutdownCh:
			cancel()
		case <-done:
		}
	}()
	defer close(done)

	peers := a.discoverOnlineWebDavPeers(ctx, "")
	if len(peers) == 0 {
		return
	}

	client := newWebDavStreamClient(30 * time.Second)
	for _, p := range peers {
		if ctx.Err() != nil {
			return
		}
		f, info, exists, err := a.openWebDavLocalFile(relPath)
		if err != nil || !exists {
			if f != nil {
				_ = f.Close()
			}
			return
		}
		targetURL := fmt.Sprintf(
			"http://%s/api/sync/peer/webdav-file?path=%s&mtime=%d&ifNewer=1",
			net.JoinHostPort(p.IP, strconv.Itoa(p.Port)),
			url.QueryEscape(relPath),
			info.ModTime().Unix(),
		)
		var body io.Reader = f
		if info.Size() == 0 {
			body = http.NoBody
		}
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, body)
		if reqErr != nil {
			_ = f.Close()
			continue
		}
		req.ContentLength = info.Size()
		req.Header.Set(webdavProxyHopHeader, "1")
		a.setPeerAuthHeaders(req, a.getPeerToken(p.DeviceID))

		resp, doErr := client.Do(req)
		_ = f.Close()
		if doErr != nil {
			log.Printf("webdav mirror %s to %s failed: %v", relPath, p.IP, doErr)
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			a.clearPeerToken(p.DeviceID)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			log.Printf("webdav mirror %s to %s returned HTTP %d", relPath, p.IP, resp.StatusCode)
		}
	}
}

func (a *App) handleWebDavDelete(w http.ResponseWriter, r *http.Request, relPath, absPath string) {
	if relPath == "" {
		http.Error(w, "Cannot delete root collection", http.StatusForbidden)
		return
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	st, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !st.IsDir() {
		if im := r.Header.Get("If-Match"); im != "" {
			etag, _, err := a.computeStrongETagLocked(relPath, absPath, st)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if !matchIfMatch(im, etag, true) {
				w.Header().Set("ETag", etag)
				http.Error(w, "Precondition Failed", http.StatusPreconditionFailed)
				return
			}
		}
	}
	if err := os.RemoveAll(absPath); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if a.webdavETagCache != nil {
		delete(a.webdavETagCache, relPath)
		prefix := relPath + "/"
		for k := range a.webdavETagCache {
			if strings.HasPrefix(k, prefix) {
				delete(a.webdavETagCache, k)
			}
		}
	}
	a.bumpWebDavRev()
	w.WriteHeader(http.StatusNoContent)
}

func legadoWebDavConfigPath(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "webdav.json")
}

func legadoWebDavSyncConfigPath(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json")
}

// WebDavSyncContentConfig mirrors 0.6.0's inbox/webdav-sync.json sync scope switches.
type WebDavSyncContentConfig struct {
	Library     bool `json:"library"`
	ShelfData   bool `json:"shelfData"`
	Annotations bool `json:"annotations"`
}

// ReadLegadoWebDavSyncContent reads inbox/webdav-sync.json with 0.6.0 defaults (all enabled).
func ReadLegadoWebDavSyncContent(root string) WebDavSyncContentConfig {
	out := WebDavSyncContentConfig{
		Library:     true,
		ShelfData:   true,
		Annotations: true,
	}
	b, err := os.ReadFile(legadoWebDavSyncConfigPath(root))
	if err != nil {
		return out
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m == nil {
		return out
	}
	if v, ok := m["library"].(bool); ok {
		out.Library = v
	}
	if v, ok := m["shelfData"].(bool); ok {
		out.ShelfData = v
	}
	if v, ok := m["annotations"].(bool); ok {
		out.Annotations = v
	}
	return out
}

func saveLegadoWebDavSyncContent(root string, sc WebDavSyncContentConfig) error {
	p := legadoWebDavSyncConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建 inbox 目录失败: %w", err)
	}
	obj := make(map[string]any)
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &obj)
		if obj == nil {
			obj = make(map[string]any)
		}
	}
	obj["library"] = sc.Library
	obj["shelfData"] = sc.ShelfData
	obj["annotations"] = sc.Annotations
	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 webdav-sync.json 失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 webdav-sync.json 失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 webdav-sync.json 失败: %w", err)
	}
	return nil
}

// ReadLegadoWebDavStatus inspects kindle-legado/inbox/webdav.json and checks whether it points to local LegadoBox.
func ReadLegadoWebDavStatus(root string, port int) LegadoWebDavStatus {
	expectedURL := fmt.Sprintf("http://127.0.0.1:%d/webdav", port)
	out := LegadoWebDavStatus{Expected: expectedURL}
	b, err := os.ReadFile(legadoWebDavConfigPath(root))
	if err != nil {
		return out
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return out
	}
	u, _ := m["url"].(string)
	autoSync, _ := m["autoSync"].(bool)
	allowHttp, _ := m["allowHttp"].(bool)

	out.URL = strings.TrimSpace(u)
	out.AutoSync = autoSync
	out.AllowHttp = allowHttp
	out.Configured = out.URL != ""
	normGot := strings.TrimRight(out.URL, "/")
	normExp := strings.TrimRight(expectedURL, "/")
	out.MatchesBox = normGot == normExp && allowHttp && autoSync
	return out
}

// ApplyLegadoWebDavConfig updates kindle-legado/inbox/webdav.json while preserving unknown fields like androidProgress.
func ApplyLegadoWebDavConfig(root string, port int) error {
	p := legadoWebDavConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建 inbox 目录失败: %w", err)
	}
	obj := make(map[string]any)
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &obj)
		if obj == nil {
			obj = make(map[string]any)
		}
	}
	obj["url"] = fmt.Sprintf("http://127.0.0.1:%d/webdav", port)
	obj["username"] = "legadobox"
	obj["password"] = "legadobox"
	obj["autoSync"] = true
	obj["allowHttp"] = true

	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 WebDAV 配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 webdav.json 失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 webdav.json 失败: %w", err)
	}
	return nil
}

// ReadRawExternalWebDav reads inbox/webdav.json and returns a snapshot if it holds a non-LegadoBox external WebDAV config.
func ReadRawExternalWebDav(root string, port int) *SavedWebDavSnapshot {
	b, err := os.ReadFile(legadoWebDavConfigPath(root))
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return nil
	}
	rawURL, _ := m["url"].(string)
	trimmedURL := strings.TrimSpace(rawURL)
	if trimmedURL == "" {
		return nil
	}
	expectedURL := fmt.Sprintf("http://127.0.0.1:%d/webdav", port)
	if strings.TrimRight(trimmedURL, "/") == strings.TrimRight(expectedURL, "/") {
		return nil
	}
	user, _ := m["username"].(string)
	pass, _ := m["password"].(string)
	autoSync, _ := m["autoSync"].(bool)
	allowHttp, _ := m["allowHttp"].(bool)
	return &SavedWebDavSnapshot{
		URL:       trimmedURL,
		Username:  strings.TrimSpace(user),
		Password:  pass,
		AutoSync:  autoSync,
		AllowHttp: allowHttp,
	}
}

// DisableLegadoWebDavConfig clears local LegadoBox WebDAV settings or restores a backed-up external WebDAV config, preserving androidProgress.
func DisableLegadoWebDavConfig(root string, restore *SavedWebDavSnapshot) error {
	p := legadoWebDavConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建 inbox 目录失败: %w", err)
	}
	obj := make(map[string]any)
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &obj)
		if obj == nil {
			obj = make(map[string]any)
		}
	}
	if restore != nil && strings.TrimSpace(restore.URL) != "" {
		obj["url"] = strings.TrimSpace(restore.URL)
		obj["username"] = strings.TrimSpace(restore.Username)
		obj["password"] = restore.Password
		obj["autoSync"] = restore.AutoSync
		obj["allowHttp"] = restore.AllowHttp
	} else {
		obj["url"] = ""
		obj["username"] = ""
		obj["password"] = ""
		obj["autoSync"] = false
		obj["allowHttp"] = false
	}

	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 WebDAV 配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 webdav.json 失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 webdav.json 失败: %w", err)
	}
	return nil
}

type AndroidProgressConfig struct {
	Directory         string  `json:"directory"`
	ParagraphIndent   string  `json:"paragraphIndent"`
	ShowChapterTitle  bool    `json:"showChapterTitle"`
	InlineImages      bool    `json:"inlineImages"`
	ChineseConversion *string `json:"chineseConversion,omitempty"`
}

type LegadoWebDavFullConfig struct {
	Configured      bool                    `json:"configured"`
	MatchesBox      bool                    `json:"matchesBox"`
	URL             string                  `json:"url"`
	ExpectedURL     string                  `json:"expectedUrl"`
	Username        string                  `json:"username"`
	HasPassword     bool                    `json:"hasPassword"`
	PasswordMasked  string                  `json:"passwordMasked,omitempty"`
	AutoSync        bool                    `json:"autoSync"`
	AllowHttp       bool                    `json:"allowHttp"`
	AndroidProgress AndroidProgressConfig   `json:"androidProgress"`
	SyncContent     WebDavSyncContentConfig `json:"syncContent"`
}

type SaveLegadoWebDavRequest struct {
	OnlyAndroidProgress bool                     `json:"onlyAndroidProgress"`
	URL                 string                   `json:"url"`
	Username            string                   `json:"username"`
	Password            string                   `json:"password"`
	KeepPassword        bool                     `json:"keepPassword"`
	AutoSync            bool                     `json:"autoSync"`
	AllowHttp           bool                     `json:"allowHttp"`
	AndroidProgress     AndroidProgressConfig    `json:"androidProgress"`
	SyncContent         *WebDavSyncContentConfig `json:"syncContent,omitempty"`
}

// ReadLegadoWebDavFullConfig returns masked WebDAV and androidProgress config from inbox/webdav.json.
func ReadLegadoWebDavFullConfig(root string, port int) LegadoWebDavFullConfig {
	st := ReadLegadoWebDavStatus(root, port)
	out := LegadoWebDavFullConfig{
		Configured:  st.Configured,
		MatchesBox:  st.MatchesBox,
		URL:         st.URL,
		ExpectedURL: st.Expected,
		AutoSync:    st.AutoSync,
		AllowHttp:   st.AllowHttp,
		AndroidProgress: AndroidProgressConfig{
			Directory:        "legado",
			ParagraphIndent:  "\u3000\u3000",
			ShowChapterTitle: true,
			InlineImages:     false,
		},
		SyncContent: ReadLegadoWebDavSyncContent(root),
	}

	b, err := os.ReadFile(legadoWebDavConfigPath(root))
	if err != nil {
		return out
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return out
	}
	if u, ok := m["username"].(string); ok {
		out.Username = strings.TrimSpace(u)
	}
	if pw, ok := m["password"].(string); ok && pw != "" {
		out.HasPassword = true
		out.PasswordMasked = "••••••••"
	}
	if ap, ok := m["androidProgress"].(map[string]any); ok && ap != nil {
		if dir, ok := ap["directory"].(string); ok && strings.TrimSpace(dir) != "" {
			out.AndroidProgress.Directory = strings.TrimSpace(dir)
		}
		if ind, ok := ap["paragraphIndent"].(string); ok {
			out.AndroidProgress.ParagraphIndent = ind
		}
		if sct, ok := ap["showChapterTitle"].(bool); ok {
			out.AndroidProgress.ShowChapterTitle = sct
		}
		if ii, ok := ap["inlineImages"].(bool); ok {
			out.AndroidProgress.InlineImages = ii
		}
		if cc, ok := ap["chineseConversion"].(string); ok {
			trimmed := strings.TrimSpace(cc)
			if trimmed != "" {
				out.AndroidProgress.ChineseConversion = &trimmed
			}
		}
	}
	return out
}

// SaveLegadoWebDavFullConfig validates and persists WebDAV and/or androidProgress settings to inbox/webdav.json.
func SaveLegadoWebDavFullConfig(root string, req SaveLegadoWebDavRequest) error {
	apDir := strings.TrimSpace(req.AndroidProgress.Directory)
	if apDir == "" {
		apDir = "legado"
	}
	if strings.Contains(apDir, "..") || strings.ContainsAny(apDir, "/\\") {
		return fmt.Errorf("%w: 手机进度子目录不能包含路径分隔符或 ..", ErrShelfBadInput)
	}

	p := legadoWebDavConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建 inbox 目录失败: %w", err)
	}
	obj := make(map[string]any)
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &obj)
		if obj == nil {
			obj = make(map[string]any)
		}
	}

	if !req.OnlyAndroidProgress {
		rawURL := strings.TrimSpace(req.URL)
		if rawURL != "" {
			lower := strings.ToLower(rawURL)
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				return fmt.Errorf("%w: WebDAV 地址必须以 http:// 或 https:// 开头", ErrShelfBadInput)
			}
			if strings.HasPrefix(lower, "http://") && !req.AllowHttp {
				return fmt.Errorf("%w: 当前地址为 HTTP，请开启「允许 HTTP」或改用 HTTPS", ErrShelfBadInput)
			}
		}
		obj["url"] = rawURL
		obj["username"] = strings.TrimSpace(req.Username)
		if !req.KeepPassword || req.Password != "" {
			obj["password"] = req.Password
		}
		obj["autoSync"] = req.AutoSync
		obj["allowHttp"] = req.AllowHttp
	}

	apObj, _ := obj["androidProgress"].(map[string]any)
	if apObj == nil {
		apObj = make(map[string]any)
	}
	apObj["directory"] = apDir
	apObj["paragraphIndent"] = req.AndroidProgress.ParagraphIndent
	apObj["showChapterTitle"] = req.AndroidProgress.ShowChapterTitle
	apObj["inlineImages"] = req.AndroidProgress.InlineImages
	if req.AndroidProgress.ChineseConversion != nil {
		cc := strings.TrimSpace(*req.AndroidProgress.ChineseConversion)
		if cc == "" {
			delete(apObj, "chineseConversion")
		} else {
			apObj["chineseConversion"] = cc
		}
	}
	obj["androidProgress"] = apObj

	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 WebDAV 配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 webdav.json 失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 webdav.json 失败: %w", err)
	}
	if req.SyncContent != nil {
		if err := saveLegadoWebDavSyncContent(root, *req.SyncContent); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) listWebDavManifest() ([]WebDavManifestItem, error) {
	store := webdavStoreDir(a.root)
	if !dirExists(store) {
		return []WebDavManifestItem{}, nil
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	var items []WebDavManifestItem
	err := filepath.Walk(store, func(p string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() || isTempWebDavFile(info.Name()) {
			return nil
		}
		rel, err := filepath.Rel(store, p)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		_, sumHex, err := a.computeStrongETagLocked(relSlash, p, info)
		if err != nil {
			log.Printf("webdav manifest skipped %s: %v", relSlash, err)
			return nil
		}
		items = append(items, WebDavManifestItem{
			RelPath:     relSlash,
			Size:        info.Size(),
			ModTimeUnix: info.ModTime().Unix(),
			SHA256:      sumHex,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].RelPath < items[j].RelPath
	})
	return items, nil
}

func (a *App) writeWebDavLocalFileFromReader(relPath string, r io.Reader, modTimeUnix int64, onlyIfNewer bool) (bool, error) {
	cleanRel, ok := cleanWebDavRelPath("/webdav/" + strings.TrimLeft(relPath, "/"))
	if !ok || cleanRel == "" {
		return false, fmt.Errorf("非法 WebDAV 文件路径: %s", relPath)
	}
	store := webdavStoreDir(a.root)
	absPath := filepath.Join(store, filepath.FromSlash(cleanRel))
	parent := filepath.Dir(absPath)

	if onlyIfNewer && modTimeUnix > 0 {
		a.webdavMu.RLock()
		if st, err := os.Stat(absPath); err == nil && !st.IsDir() && st.Size() > 0 && st.ModTime().Unix() >= modTimeUnix {
			a.webdavMu.RUnlock()
			_, _ = io.Copy(io.Discard, io.LimitReader(r, 64<<10))
			return false, nil
		}
		a.webdavMu.RUnlock()
	}

	if err := os.MkdirAll(parent, 0o755); err != nil {
		return false, err
	}
	tmp := filepath.Join(parent, fmt.Sprintf(".lb-put-%d.tmp", time.Now().UnixNano()))
	tmpFile, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return false, err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmpFile, h), io.LimitReader(r, maxWebDavFileBytes+1))
	closeErr := tmpFile.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return false, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return false, closeErr
	}
	if written > maxWebDavFileBytes {
		_ = os.Remove(tmp)
		return false, errWebDavPayloadTooLarge
	}
	if modTimeUnix > 0 {
		t := time.Unix(modTimeUnix, 0)
		_ = os.Chtimes(tmp, t, t)
	}

	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	if onlyIfNewer && modTimeUnix > 0 {
		if st, err := os.Stat(absPath); err == nil && !st.IsDir() && st.Size() > 0 && st.ModTime().Unix() >= modTimeUnix {
			_ = os.Remove(tmp)
			return false, nil
		}
	}
	if err := os.Rename(tmp, absPath); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	etag := `"` + hex.EncodeToString(h.Sum(nil)) + `"`
	if st, err := os.Stat(absPath); err == nil {
		if a.webdavETagCache == nil {
			a.webdavETagCache = make(map[string]webdavETagEntry)
		}
		a.webdavETagCache[cleanRel] = webdavETagEntry{
			size:        st.Size(),
			modUnixNano: st.ModTime().UnixNano(),
			etag:        etag,
		}
	}
	a.bumpWebDavRev()
	return true, nil
}

func (a *App) writeWebDavLocalFile(relPath string, data []byte, modTimeUnix int64) error {
	_, err := a.writeWebDavLocalFileFromReader(relPath, bytes.NewReader(data), modTimeUnix, false)
	return err
}

func (a *App) openWebDavLocalFile(relPath string) (*os.File, os.FileInfo, bool, error) {
	cleanRel, ok := cleanWebDavRelPath("/webdav/" + strings.TrimLeft(relPath, "/"))
	if !ok || cleanRel == "" {
		return nil, nil, false, fmt.Errorf("非法 WebDAV 文件路径: %s", relPath)
	}
	absPath := filepath.Join(webdavStoreDir(a.root), filepath.FromSlash(cleanRel))
	a.webdavMu.RLock()
	defer a.webdavMu.RUnlock()

	st, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, false, nil
		}
		return nil, nil, false, err
	}
	if st.IsDir() {
		return nil, nil, false, nil
	}
	f, err := os.Open(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, false, nil
		}
		return nil, nil, false, err
	}
	return f, st, true, nil
}

func (a *App) readWebDavLocalFile(relPath string) ([]byte, int64, bool, error) {
	cleanRel, ok := cleanWebDavRelPath("/webdav/" + strings.TrimLeft(relPath, "/"))
	if !ok || cleanRel == "" {
		return nil, 0, false, fmt.Errorf("非法 WebDAV 文件路径: %s", relPath)
	}
	absPath := filepath.Join(webdavStoreDir(a.root), filepath.FromSlash(cleanRel))
	a.webdavMu.RLock()
	defer a.webdavMu.RUnlock()

	st, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, false, nil
		}
		return nil, 0, false, err
	}
	if st.IsDir() {
		return nil, 0, false, nil
	}
	b, err := os.ReadFile(absPath)
	if err != nil {
		return nil, 0, false, err
	}
	return b, st.ModTime().Unix(), true, nil
}
