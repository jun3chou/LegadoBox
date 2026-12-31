package main

import (
	"bytes"
	"context"

	"crypto/subtle"

	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"

	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	davV2BooksDir      = "LegadoPlus/Books/"
	davV2CoversDir     = "LegadoPlus/Covers/"
	davV2FontsDir      = "LegadoPlus/Fonts/"
	davV2DictsDir      = "LegadoPlus/Dictionaries/"
	davV2LibraryPath   = "LegadoPlus/Sync/library.json"
	davV2ProgressPath  = "LegadoPlus/Sync/progress.json"
	davV2ResourcesPath = "LegadoPlus/Sync/resources.json"
	davV2GroupsPath    = "LegadoPlus/Sync/groups.json"
	davV2OrderPath     = "LegadoPlus/Sync/order.json"
	davV2EditionsPath  = "LegadoPlus/Sync/editions.json"
	davV2SourceRules   = "LegadoPlus/Sources/rules.json"
	davV2CoverIndex    = "LegadoPlus/Covers/index.json"
	davV2FontsIndex    = "LegadoPlus/Fonts/index.json"
	davV2DictsIndex    = "LegadoPlus/Dictionaries/index.json"
)

const (
	webdavProxyHopHeader = "X-LegadoBox-Proxy-Hop"
	syncPeerTokenHeader  = "X-LegadoBox-Peer-Token"
	syncPeerPinHeader    = "X-LegadoBox-Pin"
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

type WebDavSyncResult struct {
	bookPaths             []string
	readingHint           string
	applyPeer             bool
	catalogIn, catalogOut int
	keptOrder             *lanKeptOrder
	PulledFiles           int `json:"pulledFiles"`
	PushedFiles           int `json:"pushedFiles"`
	SkippedFiles          int `json:"skippedFiles"`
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
	defer a.webdavMu.RUnlock()
	return a.webdavRev
}

func (a *App) bumpWebDavRev() int64 {
	now := time.Now().Unix()
	if now <= a.webdavRev {
		now = a.webdavRev + 1
	}
	a.webdavRev = now
	return now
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
	return a.strongETagContext(context.Background(), relPath, absPath, info)
}
func (a *App) strongETagContext(ctx context.Context, relPath, absPath string, info os.FileInfo) (string, string, error) {
	modNano := info.ModTime().UnixNano()
	sz := info.Size()
	if a.webdavETagCache != nil {
		if cached, ok := a.webdavETagCache[relPath]; ok && cached.size == sz && cached.modUnixNano == modNano && cached.etag != "" {
			return cached.etag, strings.Trim(cached.etag, `"`), nil
		}
	}
	sumHex, err := lanDigest(ctx, absPath)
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

func (a *App) probeKnownWebDavPeers(ctx context.Context, selfID, excludeDeviceID string, known []KnownPeer, candidates map[string]DiscoveredPeer) {
	var toProbe []KnownPeer
	for _, kp := range known {
		if kp.DeviceID == "" || kp.DeviceID == selfID || kp.DeviceID == excludeDeviceID || kp.IP == "" || kp.Port <= 0 {
			continue
		}
		if _, already := candidates[kp.DeviceID]; already {
			continue
		}
		toProbe = append(toProbe, kp)
	}
	if len(toProbe) == 0 || ctx.Err() != nil {
		return
	}
	probeCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, kp := range toProbe {
		wg.Add(1)
		go func(target KnownPeer) {
			defer wg.Done()
			if probed, err := probePeerInfo(probeCtx, target.IP, target.Port); err == nil && probed.DeviceID == target.DeviceID {
				mu.Lock()
				candidates[probed.DeviceID] = probed
				mu.Unlock()
			}
		}(kp)
	}
	wg.Wait()
}

func (a *App) filterOnlineWebDavPeers(ctx context.Context, excludeDeviceID string, known []KnownPeer, candidates map[string]DiscoveredPeer) []DiscoveredPeer {
	peers := make([]DiscoveredPeer, 0, len(candidates))
	for _, p := range candidates {
		if ctx.Err() != nil || a.isDeviceSleeping() {
			return nil
		}
		if p.DeviceID == excludeDeviceID || reusedAddress(known, p.DeviceID, p.IP, p.Port) {
			continue
		}
		if p.IP == "" || p.Port <= 0 || p.LANProtocol != lanProtocol {
			continue
		}
		if p.RequirePin && a.getPeerToken(p.DeviceID) == "" {
			continue
		}
		peers = append(peers, p)
	}
	sort.Slice(peers, func(i, j int) bool {
		return peers[i].DeviceID < peers[j].DeviceID
	})
	return peers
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

	known := a.listKnownPeers()
	a.probeKnownWebDavPeers(ctx, selfID, excludeDeviceID, known, candidates)
	a.findMissingLAN(ctx, known, candidates)
	return a.filterOnlineWebDavPeers(ctx, excludeDeviceID, known, candidates)
}

// Retry unreached known peers and recent hints with the single-connection
// manual probe budget so a Kindle waking from Wi-Fi power save can answer
// without needing a full subnet scan.
func (a *App) retryMissingKnownWebDavPeers(ctx context.Context, excludeDeviceID string, already map[string]DiscoveredPeer) []DiscoveredPeer {
	if ctx.Err() != nil || a.isDeviceSleeping() || a.lanProtocol() == 0 {
		return nil
	}
	selfID := a.getDeviceID()
	known := a.listKnownPeers()
	knownMap := make(map[string]KnownPeer, len(known))
	missing := make(map[string]bool)
	for _, kp := range known {
		if kp.DeviceID == "" || kp.DeviceID == selfID || kp.DeviceID == excludeDeviceID {
			continue
		}
		knownMap[kp.DeviceID] = kp
		if _, existed := already[kp.DeviceID]; !existed && kp.IP != "" && kp.Port > 0 {
			missing[kp.DeviceID] = true
		}
	}
	if len(missing) == 0 {
		return nil
	}
	candidates := make(map[string]DiscoveredPeer, len(already))
	for id, p := range already {
		candidates[id] = p
	}
	a.lan.recent.retry(ctx, candidates, knownMap, missing)
	fresh := make(map[string]DiscoveredPeer)
	for id, p := range candidates {
		if id == "" || id == selfID || id == excludeDeviceID {
			continue
		}
		if _, existed := already[id]; !existed {
			a.noteLANAddress(p)
			fresh[id] = p
		}
	}
	return a.filterOnlineWebDavPeers(ctx, excludeDeviceID, known, fresh)
}

func (a *App) discoverMissingWebDavPeers(ctx context.Context, excludeDeviceID string, already map[string]DiscoveredPeer) []DiscoveredPeer {
	if ctx.Err() != nil || a.isDeviceSleeping() || a.lanProtocol() == 0 {
		return nil
	}
	selfID := a.getDeviceID()
	known := a.listKnownPeers()
	candidates := make(map[string]DiscoveredPeer, len(already))
	for id, p := range already {
		candidates[id] = p
	}
	if m := movesFor(ctx); m != nil && !m.auto {
		sub, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		if peers, _ := discoverSubnetPeersFn(sub, a.port, selfID); len(peers) > 0 {
			for _, p := range peers {
				if p.DeviceID != "" && p.DeviceID != selfID && p.DeviceID != excludeDeviceID && ctx.Err() == nil {
					if _, existed := candidates[p.DeviceID]; !existed {
						candidates[p.DeviceID] = p
					}
				}
			}
		}
	} else {
		a.findMissingLAN(ctx, known, candidates)
	}
	fresh := make(map[string]DiscoveredPeer)
	for id, p := range candidates {
		if id == "" || id == selfID || id == excludeDeviceID {
			continue
		}
		if _, existed := already[id]; !existed {
			a.noteLANAddress(p)
			fresh[id] = p
		}
	}
	return a.filterOnlineWebDavPeers(ctx, excludeDeviceID, known, fresh)
}

func (a *App) handleWebDav(w http.ResponseWriter, r *http.Request) {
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

	if !isLoopbackRemote(r.RemoteAddr) && (!a.isLanSyncEnabled() || a.isDeviceSleeping() || r.Header.Get(webdavProxyHopHeader) != "") {
		http.Error(w, "局域网同步未开启或对端版本过旧", http.StatusForbidden)
		return
	}
	if !a.isDeviceSleeping() {
		a.touchActivity()
	}
	a.webdavMu.Lock()
	recoverErr := a.loadIndexLocked()
	a.webdavMu.Unlock()
	if recoverErr != nil {
		lanHTTPError(w, recoverErr)
		return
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
		w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, COPY, DELETE, MKCOL, PROPFIND")
		w.WriteHeader(http.StatusOK)
	case "PROPFIND":
		if isLoopbackRemote(r.RemoteAddr) && a.lanProtocol() != 0 && bookCollection(relPath) == "" {
			a.retryLANPending()
		}
		a.handleWebDavPropfind(w, r, storeRoot, relPath, absPath)
	case "MKCOL":
		a.handleWebDavMkcol(w, relPath, absPath)
	case "COPY":
		a.handleWebDavCopy(w, r, relPath, absPath)
	case http.MethodGet, http.MethodHead:
		a.handleWebDavGet(w, r, relPath, absPath)
	case http.MethodPut:
		a.handleWebDavPut(w, r, relPath, absPath)
	case http.MethodDelete:
		a.handleWebDavDelete(w, r, relPath, absPath)
	default:
		w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, COPY, DELETE, MKCOL, PROPFIND")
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

func bookCollection(key string) string {
	if key == "LegadoPlus/Books" || strings.HasPrefix(key, "LegadoPlus/Books/") {
		return "LegadoPlus/Books"
	}
	return ""
}

func originalProps(it WebDavManifestItem) davProp {
	return davProp{GetContentLength: &it.Size, GetETag: `"` + it.SHA256 + `"`, GetLastModified: time.Unix(it.ModTimeUnix, 0).UTC().Format(http.TimeFormat)}
}

// The reader can open a directory before any file or parent exists locally.
// Build only the requested levels from the last successful sync, without
// discovery, peer requests or placeholder files.
func (a *App) directoryPropsLocked(ctx context.Context, rel string, depth int) (map[string]davProp, error) {
	root := bookCollection(rel)
	if root == "" || a.lanProtocol() == 0 {
		return nil, nil
	}
	books, err := a.catalogLocked()
	if err != nil {
		return nil, err
	}
	view, err := a.bookViewLocked(ctx, root, books)
	if err != nil {
		return nil, err
	}
	props := map[string]davProp{}
	dir := davProp{ResourceType: davResourceType{Collection: &struct{}{}}}
	for key, it := range view {
		if key == rel {
			props[rel] = originalProps(it)
			continue
		}
		suffix, ok := strings.CutPrefix(key, rel+"/")
		if !ok {
			continue
		}
		props[rel] = dir
		cur := rel
		for i := 0; i < depth; i++ {
			part, tail, more := strings.Cut(suffix, "/")
			cur += "/" + part
			if !more {
				props[cur] = originalProps(it)
				break
			}
			props[cur] = dir
			suffix = tail
		}
	}
	return props, nil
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

	maxDepth := 0
	if depth == "1" {
		maxDepth = 1
	} else if depth == "infinity" {
		maxDepth = 4
	}
	virtual, err := a.directoryPropsLocked(r.Context(), relPath, maxDepth)
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	info, err := os.Stat(absPath)
	if err != nil && !(os.IsNotExist(err) && len(virtual) > 0) {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var responses []davResponse
	addEntry := func(rel, abs string, st os.FileInfo) error {
		isDir := st.IsDir()
		if v, ok := virtual[rel]; ok {
			if !isDir && v.GetETag != "" {
				return nil
			}
			delete(virtual, rel)
		}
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

	if info != nil {
		if err := walkPropfind(relPath, absPath, info, maxDepth); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	names := make([]string, 0, len(virtual))
	for name := range virtual {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		prop := virtual[name]
		responses = append(responses, davResponse{Href: formatWebDavHref(name, prop.ResourceType.Collection != nil), PropStat: davPropStat{Prop: prop, Status: "HTTP/1.1 200 OK"}})
	}

	doc := davMultiStatus{
		XmlnsD:    "DAV:",
		Responses: responses,
	}
	xmlBytes, err := xml.Marshal(doc)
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

func resolveWebDavDestination(r *http.Request, raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, r.Host) {
		return "", false
	}
	if !strings.HasPrefix(u.Path, "/webdav/") {
		return "", false
	}
	rel, ok := cleanWebDavRelPath(u.Path)
	if !ok || rel == "" || !validLANPath(rel) {
		return "", false
	}
	return rel, true
}

func (a *App) handleWebDavCopy(w http.ResponseWriter, r *http.Request, relPath, absPath string) {
	if relPath == "" {
		http.Error(w, "Cannot COPY root collection", http.StatusMethodNotAllowed)
		return
	}
	dstRel, ok := resolveWebDavDestination(r, r.Header.Get("Destination"))
	if !ok || dstRel == relPath {
		http.Error(w, "Invalid Destination", http.StatusBadRequest)
		return
	}
	noOverwrite := strings.EqualFold(strings.TrimSpace(r.Header.Get("Overwrite")), "F")
	dstAbs := a.lanPath(dstRel)

	a.webdavMu.Lock()
	srcInfo, err := os.Stat(absPath)
	if err != nil {
		a.webdavMu.Unlock()
		if os.IsNotExist(err) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srcInfo.IsDir() || !srcInfo.Mode().IsRegular() {
		a.webdavMu.Unlock()
		http.Error(w, "Only regular files can be copied", http.StatusMethodNotAllowed)
		return
	}
	if pInfo, err := os.Stat(filepath.Dir(dstAbs)); err != nil || !pInfo.IsDir() {
		a.webdavMu.Unlock()
		http.Error(w, "Parent collection missing", http.StatusConflict)
		return
	}
	_, dstItem, err := a.davItemLocked(dstRel)
	if err != nil {
		a.webdavMu.Unlock()
		lanHTTPError(w, err)
		return
	}
	exists := dstItem.SHA256 != "" && !dstItem.Deleted
	if noOverwrite && exists {
		a.webdavMu.Unlock()
		w.Header().Set("ETag", `"`+dstItem.SHA256+`"`)
		http.Error(w, "Precondition Failed", http.StatusPreconditionFailed)
		return
	}
	srcFile, err := os.Open(absPath)
	a.webdavMu.Unlock()
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	defer srcFile.Close()

	tmp, sum, size, err := a.stageReader(srcFile, srcInfo.Size())
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	defer os.Remove(tmp)

	newETag := `"` + sum + `"`
	a.webdavMu.Lock()
	physical, now, err := a.davItemLocked(dstRel)
	if err == nil && !now.lanVersion.same(dstItem.lanVersion) {
		err = errLANChanged
	}
	if err == nil {
		after := dstItem.next(a.getDeviceID(), sum, false)
		c := lanChange{Path: dstRel, Before: physical.lanVersion, After: after, Size: size, stage: tmp}
		err = a.commitLocked([]lanChange{c}, true)
	}
	a.webdavMu.Unlock()
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	w.Header().Set("ETag", newETag)
	if exists {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
	if a.isLanSyncEnabled() && !a.isDeviceSleeping() {
		a.scheduleWebDavFileMirror(dstRel)
	}
}

func (a *App) handleWebDavGet(w http.ResponseWriter, r *http.Request, relPath, absPath string) {
	a.webdavMu.Lock()
	info, err := os.Stat(absPath)
	canFetch := r.Header.Get(webdavProxyHopHeader) == "" && a.lanProtocol() != 0
	var expected WebDavManifestItem
	if r.Header.Get(webdavProxyHopHeader) == "" && a.isLanSyncEnabled() && lanOriginal(relPath) {
		books, e := a.catalogLocked()
		if e == nil {
			expected = books[relPath]
			if root := bookCollection(relPath); root != "" && os.IsNotExist(err) && expected.SHA256 == "" {
				var view lanCatalog
				view, e = a.bookViewLocked(r.Context(), root, books)
				if alias, ok := view[relPath]; ok {
					expected = alias
					relPath = alias.RelPath
					absPath = a.lanPath(relPath)
					info, err = os.Stat(absPath)
				}
			}
		}
		if e != nil {
			a.webdavMu.Unlock()
			lanHTTPError(w, e)
			return
		}
		if canFetch && r.Method == http.MethodHead && expected.SHA256 != "" {
			a.webdavMu.Unlock()
			prop := originalProps(expected)
			w.Header().Set("ETag", prop.GetETag)
			w.Header().Set("Content-Length", fmt.Sprint(expected.Size))
			w.Header().Set("Last-Modified", prop.GetLastModified)
			w.WriteHeader(200)
			return
		}
	}
	outdated := expected.SHA256 != "" && a.lan.index.Versions[relPath].SHA256 != expected.SHA256
	if canFetch && relPath != "" && (os.IsNotExist(err) || outdated) && (r.Method != http.MethodHead || !lanOriginal(relPath)) {
		a.webdavMu.Unlock()
		if e := a.healLAN(r.Context(), relPath); e != nil {
			lanHTTPError(w, e)
			return
		}
		a.webdavMu.Lock()
		if loadErr := a.loadIndexLocked(); loadErr != nil {
			a.webdavMu.Unlock()
			lanHTTPError(w, loadErr)
			return
		}
		info, err = os.Stat(absPath)
	}
	if expected.SHA256 != "" && err == nil && !a.lan.index.Versions[relPath].Clock.covers(expected.Clock) {
		a.webdavMu.Unlock()
		http.Error(w, "原书所在设备暂不在线，请确认对端已开启并重试", http.StatusServiceUnavailable)
		return
	}

	if err != nil {
		deleted := expected.SHA256 != "" && a.lan.index.Versions[relPath].Deleted && a.lan.index.Versions[relPath].Clock.covers(expected.Clock)
		a.webdavMu.Unlock()
		if os.IsNotExist(err) {
			if expected.SHA256 != "" && !deleted {
				http.Error(w, "原书所在设备暂不在线，请确认对端已开启并重试", http.StatusServiceUnavailable)
				return
			}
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
	if err != nil {
		a.webdavMu.Unlock()
		lanHTTPError(w, err)
		return
	}
	f, err := os.Open(absPath)
	a.webdavMu.Unlock()
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	defer f.Close()
	if inm := r.Header.Get("If-None-Match"); inm != "" && matchIfNoneMatch(inm, etag, true, false) {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(absPath), info.ModTime(), f)
}

// A published name reserves its WebDAV path even before its bytes arrive.
// Evaluate conditions on that version but commit against the physical file.
func (a *App) davItemLocked(key string) (WebDavManifestItem, WebDavManifestItem, error) {
	physical, err := a.itemLocked(key)
	if err != nil || !lanOriginal(key) || a.lanProtocol() == 0 {
		return physical, physical, err
	}
	books, err := a.catalogLocked()
	if err != nil {
		return physical, physical, err
	}
	current, err := books.current(physical)
	return physical, current, err
}

func (a *App) handleWebDavPut(w http.ResponseWriter, r *http.Request, relPath, absPath string) {
	if relPath == "" {
		http.Error(w, "Cannot PUT to root collection", http.StatusMethodNotAllowed)
		return
	}

	a.webdavMu.Lock()
	_, it, err := a.davItemLocked(relPath)
	a.webdavMu.Unlock()
	if err != nil {
		if st, e := os.Stat(absPath); e == nil && st.IsDir() {
			http.Error(w, "Target is a collection", 405)
			return
		}
		lanHTTPError(w, err)
		return
	}
	exists := it.SHA256 != "" && !it.Deleted
	currentETag := ""
	if exists {
		currentETag = `"` + it.SHA256 + `"`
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

	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(lanTransferTimeout))
	tmp, sum, size, err := a.stageReader(r.Body, r.ContentLength)
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	defer os.Remove(tmp)
	if r.Header.Get("If-Match") == "" && a.lanProtocol() != 0 {
		if e := a.checkPositionPut(it, tmp, sum, size); e != nil {
			lanHTTPError(w, e)
			return
		}
	}
	newETag := `"` + sum + `"`
	a.webdavMu.Lock()
	physical, now, err := a.davItemLocked(relPath)
	if err == nil && !now.lanVersion.same(it.lanVersion) {
		err = errLANChanged
	}
	if err == nil && !isLoopbackRemote(r.RemoteAddr) && a.lanProtocol() == 0 {
		err = errLANChanged
	}
	if err == nil && (currentETag != newETag || !physical.lanVersion.same(it.lanVersion)) {
		after := it.lanVersion
		if currentETag != newETag {
			after = it.next(a.getDeviceID(), sum, false)
		}
		c := lanChange{Path: relPath, Before: physical.lanVersion, After: after, Size: size, stage: tmp}
		err = a.commitLocked([]lanChange{c}, true)
	}
	a.webdavMu.Unlock()
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	w.Header().Set("ETag", newETag)
	if exists {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
	if a.isLanSyncEnabled() && relPath != "" && !a.isDeviceSleeping() {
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

		a.mirrorLANBatch(batch)
	}
}

func (a *App) handleWebDavDelete(w http.ResponseWriter, r *http.Request, relPath, absPath string) {
	if relPath == "" {
		http.Error(w, "Cannot delete root collection", http.StatusForbidden)
		return
	}
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()

	if lanOriginal(relPath) && a.lanProtocol() != 0 {
		physical, it, err := a.davItemLocked(relPath)
		if err != nil {
			lanHTTPError(w, err)
			return
		}
		if it.SHA256 == "" || it.Deleted {
			http.NotFound(w, r)
			return
		}
		etag := originalProps(it).GetETag
		if im := r.Header.Get("If-Match"); im != "" && !matchIfMatch(im, etag, true) {
			w.Header().Set("ETag", etag)
			http.Error(w, "Precondition Failed", 412)
			return
		}
		c := lanChange{Path: relPath, Before: physical.lanVersion, After: it.next(a.getDeviceID(), it.SHA256, true)}
		if err = a.commitLocked([]lanChange{c}, true); err != nil {
			lanHTTPError(w, err)
			return
		}
		a.scheduleWebDavFileMirror(relPath)
		w.WriteHeader(http.StatusNoContent)
		return
	}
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
	var changes []lanChange
	err = filepath.WalkDir(absPath, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() || isTempWebDavFile(d.Name()) {
			return nil
		}
		rel, e := filepath.Rel(webdavStoreDir(a.root), p)
		if e != nil {
			return e
		}
		it, e := a.itemLocked(filepath.ToSlash(rel))
		if e != nil {
			return e
		}
		changes = append(changes, lanChange{Path: it.RelPath, Before: it.lanVersion, After: it.next(a.getDeviceID(), it.SHA256, true)})
		return nil
	})
	if err == nil {
		err = a.commitLocked(changes, true)
	}
	if err == nil && st.IsDir() {
		err = os.RemoveAll(absPath)
	}
	if err != nil {
		lanHTTPError(w, err)
		return
	}
	if a.isLanSyncEnabled() {
		for _, c := range changes {
			a.scheduleWebDavFileMirror(c.Path)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func legadoWebDavConfigPath(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "webdav.json")
}

func legadoWebDavSyncConfigPath(root string) string {
	return filepath.Join(root, "kindle-legado", "inbox", "webdav-sync.json")
}

// WebDavSyncContentConfig mirrors 0.7.6's inbox/webdav-sync.json sync scope switches.
type WebDavSyncContentConfig struct {
	Library      bool `json:"library"`
	ShelfData    bool `json:"shelfData"`
	Annotations  bool `json:"annotations"`
	Fonts        bool `json:"fonts"`
	Dictionaries bool `json:"dictionaries"`
}

// ReadLegadoWebDavSyncContent reads inbox/webdav-sync.json with 0.7.6 defaults.
func ReadLegadoWebDavSyncContent(root string) WebDavSyncContentConfig {
	out := WebDavSyncContentConfig{
		Library:      true,
		ShelfData:    true,
		Annotations:  true,
		Fonts:        false,
		Dictionaries: false,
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
	if v, ok := m["fonts"].(bool); ok {
		out.Fonts = v
	}
	if v, ok := m["dictionaries"].(bool); ok {
		out.Dictionaries = v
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
	obj["fonts"] = sc.Fonts
	obj["dictionaries"] = sc.Dictionaries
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
	if _, has := m["autoSync"]; !has {
		autoSync = true
	}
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
	if _, has := m["autoSync"]; !has {
		autoSync = true
	}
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
	AutoSync          bool    `json:"-"`
	ExplicitAutoSync  bool    `json:"-"`
	ReplacementRules  bool    `json:"replacementRules,omitempty"`
	Directory         string  `json:"directory"`
	ParagraphIndent   string  `json:"paragraphIndent"`
	ShowChapterTitle  bool    `json:"showChapterTitle"`
	InlineImages      bool    `json:"inlineImages"`
	ChineseConversion *string `json:"chineseConversion,omitempty"`
}

type LegadoWebDavFullConfig struct {
	Warning         string                  `json:"warning,omitempty"`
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
	AndroidProgress     *AndroidProgressConfig   `json:"androidProgress,omitempty"`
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
		AutoSync:    true, // Native default when the file or key is absent.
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
	out.Warning = configWarning(m)
	if enabled, ok := m["autoSync"].(bool); ok {
		out.AutoSync = enabled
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
		out.AndroidProgress.AutoSync, out.AndroidProgress.ExplicitAutoSync = ap["autoSync"].(bool)
		out.AndroidProgress.ReplacementRules, _ = ap["replacementRules"].(bool)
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
	if req.OnlyAndroidProgress && req.AndroidProgress == nil {
		return fmt.Errorf("%w: 缺少手机进度配置", ErrShelfBadInput)
	}
	p := legadoWebDavConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建 inbox 目录失败: %w", err)
	}
	obj := make(map[string]any)
	if b, err := os.ReadFile(p); err == nil {
		if json.Unmarshal(b, &obj) != nil || obj == nil {
			return errors.New("WebDAV 配置格式异常，已保留原文件")
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("读取 WebDAV 配置失败: %w", err)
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

	// Older clients can still explicitly edit this object. A normal save
	// must neither create it nor reset an existing Android library mapping.
	if ap := req.AndroidProgress; ap != nil {
		if !validIndent(ap.ParagraphIndent) {
			return fmt.Errorf("%w: 缩进仅支持半角或全角空格且最多 48 字节", ErrShelfBadInput)
		}
		apDir := strings.TrimSpace(ap.Directory)
		if apDir == "" {
			apDir = "legado"
		}
		if strings.Contains(apDir, "..") || strings.ContainsAny(apDir, "/\\") {
			return fmt.Errorf("%w: 手机进度子目录不能包含路径分隔符或 ..", ErrShelfBadInput)
		}
		apObj, _ := obj["androidProgress"].(map[string]any)
		if apObj == nil {
			apObj = make(map[string]any)
		}
		apObj["directory"] = apDir
		apObj["paragraphIndent"] = ap.ParagraphIndent
		apObj["showChapterTitle"] = ap.ShowChapterTitle
		apObj["inlineImages"] = ap.InlineImages
		if ap.ChineseConversion != nil {
			cc := strings.TrimSpace(*ap.ChineseConversion)
			switch cc {
			case "s2t":
				cc = "simplified_to_traditional"
			case "t2s":
				cc = "traditional_to_simplified"
			}
			if cc != "" && !nativeConversion(cc) {
				return fmt.Errorf("%w: 不支持的简繁转换", ErrShelfBadInput)
			}
			if cc == "" {
				delete(apObj, "chineseConversion")
			} else {
				apObj["chineseConversion"] = cc
			}
		}
		obj["androidProgress"] = apObj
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
	if req.SyncContent != nil {
		if err := saveLegadoWebDavSyncContent(root, *req.SyncContent); err != nil {
			return err
		}
	}
	return nil
}

// Seed a local revision using the same journal as the native WebDAV writer.
func (a *App) writeWebDavLocalFile(relPath string, data []byte, mtime int64) error {
	tmp, sum, n, e := a.stageReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return e
	}
	defer os.Remove(tmp)
	a.webdavMu.Lock()
	defer a.webdavMu.Unlock()
	it, e := a.itemLocked(relPath)
	if e != nil {
		return e
	}
	return a.commitLocked([]lanChange{{Path: relPath, Before: it.lanVersion, After: it.next(a.getDeviceID(), sum, false), Size: n, MTime: mtime, stage: tmp}}, true)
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
