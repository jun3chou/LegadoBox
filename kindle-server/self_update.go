package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	SelfUpdateRepo              = "legadobox/releases"
	SelfUpdateCNBRepo           = "legadobox-jun3chou/legadobox-releases"
	maxSelfUpdateZipSize        = 32 << 20
	autoSelfUpdateInterval      = 24 * time.Hour
	autoSelfUpdateRetryCooldown = 1 * time.Hour
)

var (
	selfUpdateAPIBase       = "https://api.github.com"
	selfUpdateGitHubBase    = "https://github.com"
	selfUpdateCNBBase       = "https://cnb.cool"
	selfUpdateStallTimeout  = 15 * time.Second
	selfUpdateProxyPrefixes = []string{
		"https://edgeone.gh-proxy.org/",
		"https://cdn.gh-proxy.org/",
		"https://hk.gh-proxy.org/",
		"https://gh-proxy.com/",
		"https://gh-proxy.org/",
		"https://gh.ddlc.top/",
	}
	restartSelfFn     = platformRestartSelf
	checkSelfUpdateFn = CheckSelfUpdate
	selfUpdateNowFn   = time.Now
)

type SelfUpdateCache struct {
	LastCheckedUnix int64                  `json:"lastCheckedUnix,omitempty"`
	Result          *SelfUpdateCheckResult `json:"result,omitempty"`
}

type SelfUpdateStatus struct {
	LastCheckedUnix int64                  `json:"lastCheckedUnix,omitempty"`
	Checking        bool                   `json:"checking,omitempty"`
	Result          *SelfUpdateCheckResult `json:"result,omitempty"`
}

type SelfUpdateCheckResult struct {
	OK              bool     `json:"ok"`
	CurrentVersion  string   `json:"currentVersion"`
	LatestVersion   string   `json:"latestVersion"`
	HasUpdate       bool     `json:"hasUpdate"`
	ReleaseNotes    string   `json:"releaseNotes,omitempty"`
	PublishedAt     string   `json:"publishedAt,omitempty"`
	AssetName       string   `json:"assetName,omitempty"`
	AssetSize       int64    `json:"assetSize,omitempty"`
	ExpectedSha256  string   `json:"expectedSha256,omitempty"`
	DownloadURL     string   `json:"downloadUrl,omitempty"`
	AcceleratedURLs []string `json:"acceleratedUrls,omitempty"`
	ReleasePageURL  string   `json:"releasePageUrl,omitempty"`
	Message         string   `json:"message,omitempty"`
}

type SelfUpdateResult struct {
	OK           bool   `json:"ok"`
	OldVersion   string `json:"oldVersion"`
	FilesUpdated int    `json:"filesUpdated"`
	Restarting   bool   `json:"restarting"`
	Message      string `json:"message"`
}

type githubReleaseDoc struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

type githubAtomFeed struct {
	Entries []githubAtomEntry `xml:"entry"`
}

type githubAtomEntry struct {
	ID      string `xml:"id"`
	Updated string `xml:"updated"`
	Title   string `xml:"title"`
	Content string `xml:"content"`
	Links   []struct {
		Rel  string `xml:"rel,attr"`
		Href string `xml:"href,attr"`
	} `xml:"link"`
}

var (
	releaseTagRegex   = regexp.MustCompile(`/releases/tag/(v?\d+\.\d+(?:\.\d+){0,2}(?:[-+][A-Za-z0-9._-]+)?)`)
	semverStrictRegex = regexp.MustCompile(`^\d+(?:\.\d+){1,3}$`)
	sha256HexRegex    = regexp.MustCompile(`(?i)\b([0-9a-f]{64})\b`)
	atomLiOpenRegex   = regexp.MustCompile(`(?is)<li[^>]*>`)
	atomHeadingRegex  = regexp.MustCompile(`(?is)<h[1-6][^>]*>`)
	atomBreakRegex    = regexp.MustCompile(`(?is)<br\s*/?>|</(?:p|div|li|h[1-6]|ul|ol|blockquote)>`)
	atomCodeRegex     = regexp.MustCompile(`(?is)</?code[^>]*>`)
	atomStrongRegex   = regexp.MustCompile(`(?is)</?(?:strong|b)[^>]*>`)
	atomAnyTagRegex   = regexp.MustCompile(`(?s)<[^>]+>`)
)

func isValidSemver(v string) bool {
	return semverStrictRegex.MatchString(normalizeVersionStr(v))
}

func normalizeVersionStr(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	return strings.TrimSpace(v)
}

func compareSemver(a, b string) int {
	pa := strings.Split(normalizeVersionStr(a), ".")
	pb := strings.Split(normalizeVersionStr(b), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(strings.TrimSpace(pa[i]))
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(strings.TrimSpace(pb[i]))
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

type cnbReleaseDoc struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		Path               string `json:"path"`
		BrowserDownloadURL string `json:"browser_download_url"`
		HashAlgo           string `json:"hash_algo"`
		HashValue          string `json:"hash_value"`
	} `json:"assets"`
}

func buildCNBMirrorURL(downloadURL string) string {
	cnbBase := strings.TrimRight(strings.TrimSpace(selfUpdateCNBBase), "/")
	if cnbBase == "" {
		return ""
	}
	cnbPrefix := cnbBase + "/" + SelfUpdateCNBRepo + "/-/releases/download/"
	if strings.HasPrefix(downloadURL, cnbPrefix) {
		return downloadURL
	}
	ghBase := strings.TrimRight(strings.TrimSpace(selfUpdateGitHubBase), "/")
	for _, prefix := range []string{
		ghBase + "/" + SelfUpdateRepo + "/releases/download/",
		"https://github.com/" + SelfUpdateRepo + "/releases/download/",
	} {
		if strings.HasPrefix(downloadURL, prefix) {
			rest := strings.TrimPrefix(downloadURL, prefix)
			if rest != "" {
				return cnbPrefix + rest
			}
		}
	}
	return ""
}

func buildGitHubFallbackURL(downloadURL string) string {
	ghBase := strings.TrimRight(strings.TrimSpace(selfUpdateGitHubBase), "/")
	if ghBase == "" {
		ghBase = "https://github.com"
	}
	ghPrefix := ghBase + "/" + SelfUpdateRepo + "/releases/download/"
	if strings.HasPrefix(downloadURL, ghPrefix) {
		return downloadURL
	}
	cnbBase := strings.TrimRight(strings.TrimSpace(selfUpdateCNBBase), "/")
	for _, prefix := range []string{
		cnbBase + "/" + SelfUpdateCNBRepo + "/-/releases/download/",
		"https://cnb.cool/" + SelfUpdateCNBRepo + "/-/releases/download/",
	} {
		if cnbBase == "" && strings.HasPrefix(prefix, "/") {
			continue
		}
		if strings.HasPrefix(downloadURL, prefix) {
			rest := strings.TrimPrefix(downloadURL, prefix)
			if rest != "" {
				return ghPrefix + rest
			}
		}
	}
	return ""
}

func buildAcceleratedURLs(downloadURL string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	if cnbURL := buildCNBMirrorURL(downloadURL); cnbURL != "" {
		add(cnbURL)
	}
	ghURL := downloadURL
	if fb := buildGitHubFallbackURL(downloadURL); fb != "" {
		ghURL = fb
	}
	if strings.HasPrefix(ghURL, "https://github.com/") {
		for _, p := range selfUpdateProxyPrefixes {
			p = strings.TrimRight(strings.TrimSpace(p), "/")
			if p == "" {
				continue
			}
			add(p + "/" + ghURL)
		}
	}
	return out
}

func shouldCheckCNB() bool {
	cnbBase := strings.TrimRight(strings.TrimSpace(selfUpdateCNBBase), "/")
	if cnbBase == "" {
		return false
	}
	ghBase := strings.TrimRight(strings.TrimSpace(selfUpdateGitHubBase), "/")
	return ghBase == "https://github.com" || cnbBase != "https://cnb.cool"
}

func checkReleaseViaCNB(ctx context.Context) (SelfUpdateCheckResult, error) {
	cnbBase := strings.TrimRight(strings.TrimSpace(selfUpdateCNBBase), "/")
	if cnbBase == "" {
		return SelfUpdateCheckResult{}, errors.New("未配置 CNB 镜像地址")
	}
	apiURL := cnbBase + "/" + SelfUpdateCNBRepo + "/-/releases?page=1&page_size=20"
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return SelfUpdateCheckResult{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := newOutboundHTTPClient(6*time.Second, 6*time.Second, selfUpdateRedirectGuard(5))
	resp, err := client.Do(req)
	if err != nil {
		return SelfUpdateCheckResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return SelfUpdateCheckResult{}, fmt.Errorf("CNB HTTP %d", resp.StatusCode)
	}
	var releases []cnbReleaseDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return SelfUpdateCheckResult{}, err
	}

	var best *SelfUpdateCheckResult
	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		tag := strings.TrimSpace(rel.TagName)
		lowTag := strings.ToLower(tag)
		if strings.HasPrefix(lowTag, "android-") {
			continue
		}
		ver := normalizeVersionStr(tag)
		if !isValidSemver(ver) {
			ver = normalizeVersionStr(rel.Name)
		}
		if !isValidSemver(ver) {
			continue
		}
		var assetName, dlURL, expectedSha, shaURL string
		var assetSize int64
		for _, a := range rel.Assets {
			name := strings.TrimSpace(a.Name)
			low := strings.ToLower(name)
			if !strings.HasSuffix(low, ".zip") {
				continue
			}
			if strings.HasPrefix(low, "legado-box-kindle-") || dlURL == "" {
				assetName = name
				if strings.TrimSpace(a.BrowserDownloadURL) != "" {
					dlURL = strings.TrimSpace(a.BrowserDownloadURL)
				} else if strings.TrimSpace(a.Path) != "" {
					dlURL = cnbBase + "/" + strings.TrimLeft(strings.TrimSpace(a.Path), "/")
				} else {
					dlURL = cnbBase + "/" + SelfUpdateCNBRepo + "/-/releases/download/" + tag + "/" + name
				}
				assetSize = a.Size
				if strings.EqualFold(strings.TrimSpace(a.HashAlgo), "sha256") {
					expectedSha = extractSha256Hex(a.HashValue)
				}
				if strings.HasPrefix(low, "legado-box-kindle-") {
					break
				}
			}
		}
		if dlURL == "" {
			continue
		}
		if expectedSha == "" {
			wantShaName := strings.ToLower(assetName + ".sha256")
			for _, a := range rel.Assets {
				if strings.ToLower(strings.TrimSpace(a.Name)) == wantShaName {
					if strings.TrimSpace(a.BrowserDownloadURL) != "" {
						shaURL = strings.TrimSpace(a.BrowserDownloadURL)
					} else if strings.TrimSpace(a.Path) != "" {
						shaURL = cnbBase + "/" + strings.TrimLeft(strings.TrimSpace(a.Path), "/")
					}
					break
				}
			}
		}
		if best == nil || compareSemver(best.LatestVersion, ver) < 0 {
			if expectedSha == "" && shaURL != "" {
				expectedSha = fetchSelfUpdateSha256(ctx, shaURL)
			}
			hasUpdate := compareSemver(AppVersion, ver) < 0
			msg := "当前已是最新版本"
			if hasUpdate {
				msg = "发现新版本 v" + ver
			}
			cand := SelfUpdateCheckResult{
				OK:              true,
				CurrentVersion:  AppVersion,
				LatestVersion:   ver,
				HasUpdate:       hasUpdate,
				ReleaseNotes:    strings.TrimSpace(rel.Body),
				PublishedAt:     strings.TrimSpace(rel.PublishedAt),
				AssetName:       assetName,
				AssetSize:       assetSize,
				ExpectedSha256:  expectedSha,
				DownloadURL:     dlURL,
				AcceleratedURLs: buildAcceleratedURLs(dlURL),
				ReleasePageURL:  cnbBase + "/" + SelfUpdateCNBRepo + "/-/releases/tag/" + tag,
				Message:         msg,
			}
			best = &cand
		}
	}
	if best != nil {
		return *best, nil
	}
	return SelfUpdateCheckResult{}, errors.New("CNB 仓库暂无可用 Release 安装包")
}

func CheckSelfUpdate(ctx context.Context) (SelfUpdateCheckResult, error) {
	useCNB := shouldCheckCNB()
	if !useCNB && len(selfUpdateProxyPrefixes) == 0 {
		res, statusCode, err := checkReleaseViaAPI(ctx)
		if err == nil {
			return res, nil
		}
		if statusCode == http.StatusNotFound {
			return SelfUpdateCheckResult{
				OK:             true,
				CurrentVersion: AppVersion,
				LatestVersion:  AppVersion,
				HasUpdate:      false,
				ReleasePageURL: strings.TrimRight(selfUpdateGitHubBase, "/") + "/" + SelfUpdateRepo + "/releases",
				Message:        "仓库尚未发布 Release 版本",
			}, nil
		}
		if fb, fbErr := checkReleaseViaLatestRedirect(ctx); fbErr == nil {
			return fb, nil
		}
		return SelfUpdateCheckResult{}, fmt.Errorf("检查更新失败（无法连接 GitHub 及加速源，可改用「本地更新」上传安装包）: %w", err)
	}

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type raceOutcome struct {
		src        string
		res        SelfUpdateCheckResult
		statusCode int
		err        error
	}

	total := 1
	ch := make(chan raceOutcome, 3)
	go func() {
		res, statusCode, err := checkReleaseViaAPI(subCtx)
		ch <- raceOutcome{src: "api", res: res, statusCode: statusCode, err: err}
	}()
	if len(selfUpdateProxyPrefixes) > 0 {
		total++
		go func() {
			res, err := checkReleaseViaProxy(subCtx)
			ch <- raceOutcome{src: "proxy", res: res, err: err}
		}()
	}
	if useCNB {
		total++
		go func() {
			res, err := checkReleaseViaCNB(subCtx)
			ch <- raceOutcome{src: "cnb", res: res, err: err}
		}()
	}

	var apiOut, proxyOut, cnbOut raceOutcome
	for i := 0; i < total; i++ {
		out := <-ch
		switch out.src {
		case "api":
			apiOut = out
		case "proxy":
			proxyOut = out
		case "cnb":
			cnbOut = out
		}
		if out.err == nil && out.res.OK {
			cancel()
			return out.res, nil
		}
	}

	if apiOut.statusCode == http.StatusNotFound {
		return SelfUpdateCheckResult{
			OK:             true,
			CurrentVersion: AppVersion,
			LatestVersion:  AppVersion,
			HasUpdate:      false,
			ReleasePageURL: strings.TrimRight(selfUpdateGitHubBase, "/") + "/" + SelfUpdateRepo + "/releases",
			Message:        "仓库尚未发布 Release 版本",
		}, nil
	}

	if fb, fbErr := checkReleaseViaLatestRedirect(ctx); fbErr == nil {
		return fb, nil
	}

	var errs []string
	if cnbOut.err != nil {
		errs = append(errs, "CNB: "+cnbOut.err.Error())
	}
	if apiOut.err != nil {
		errs = append(errs, apiOut.err.Error())
	}
	if proxyOut.err != nil {
		errs = append(errs, "加速源: "+proxyOut.err.Error())
	}
	cause := errors.New(strings.Join(errs, "; "))
	if len(errs) == 0 {
		cause = errors.New("未找到可用更新源")
	}
	return SelfUpdateCheckResult{}, fmt.Errorf("检查更新失败（无法连接更新源，可改用「本地更新」上传安装包）: %w", cause)
}

func checkReleaseViaAPI(ctx context.Context) (SelfUpdateCheckResult, int, error) {
	apiURL := strings.TrimRight(selfUpdateAPIBase, "/") + "/repos/" + SelfUpdateRepo + "/releases/latest"
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return SelfUpdateCheckResult{}, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := newOutboundHTTPClient(6*time.Second, 6*time.Second, nil)
	resp, err := client.Do(req)
	if err != nil {
		return SelfUpdateCheckResult{}, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return SelfUpdateCheckResult{}, resp.StatusCode, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}

	var doc githubReleaseDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&doc); err != nil {
		return SelfUpdateCheckResult{}, resp.StatusCode, err
	}

	latest := normalizeVersionStr(doc.TagName)
	if !isValidSemver(latest) {
		latest = normalizeVersionStr(doc.Name)
	}
	if !isValidSemver(latest) {
		return SelfUpdateCheckResult{}, resp.StatusCode, errors.New("未识别到有效的 Release 版本号")
	}

	var assetName, dlURL, expectedSha string
	var assetSize int64
	for _, a := range doc.Assets {
		low := strings.ToLower(a.Name)
		if !strings.HasSuffix(low, ".zip") {
			continue
		}
		if strings.HasPrefix(low, "legado-box-kindle-") || dlURL == "" {
			assetName = a.Name
			dlURL = a.BrowserDownloadURL
			assetSize = a.Size
			if strings.HasPrefix(strings.ToLower(a.Digest), "sha256:") {
				expectedSha = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(a.Digest), "sha256:"))
			}
			if strings.HasPrefix(low, "legado-box-kindle-") {
				break
			}
		}
	}

	hasUpdate := compareSemver(AppVersion, latest) < 0 && dlURL != ""
	msg := "当前已是最新版本"
	if hasUpdate {
		msg = "发现新版本 v" + latest
	} else if compareSemver(AppVersion, latest) < 0 && dlURL == "" {
		msg = "发现新版本 v" + latest + "，但未附带 .zip 安装包"
	}

	return SelfUpdateCheckResult{
		OK:              true,
		CurrentVersion:  AppVersion,
		LatestVersion:   latest,
		HasUpdate:       hasUpdate,
		ReleaseNotes:    strings.TrimSpace(doc.Body),
		PublishedAt:     doc.PublishedAt,
		AssetName:       assetName,
		AssetSize:       assetSize,
		ExpectedSha256:  expectedSha,
		DownloadURL:     dlURL,
		AcceleratedURLs: buildAcceleratedURLs(dlURL),
		ReleasePageURL:  doc.HTMLURL,
		Message:         msg,
	}, http.StatusOK, nil
}

func selfUpdateRedirectGuard(maxRedirects int) func(*http.Request, []*http.Request) error {
	return func(next *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("重定向次数过多")
		}
		if !isAllowedSelfUpdateURL(next.URL.String()) {
			return fmt.Errorf("重定向目标不在白名单: %s", next.URL.Hostname())
		}
		return nil
	}
}

type atomReleaseCandidate struct {
	tag       string
	latest    string
	updated   string
	updatedAt time.Time
	content   string
}

func parseAtomReleaseCandidates(atomBytes []byte) ([]atomReleaseCandidate, error) {
	var feed githubAtomFeed
	if err := xml.Unmarshal(atomBytes, &feed); err != nil {
		return nil, err
	}
	var out []atomReleaseCandidate
	for _, entry := range feed.Entries {
		var tag string
		for _, link := range entry.Links {
			if link.Rel == "" || link.Rel == "alternate" {
				if t := extractReleaseTag(link.Href); t != "" && isValidSemver(t) {
					tag = t
					break
				}
			}
		}
		if tag == "" && entry.ID != "" {
			if idx := strings.LastIndex(entry.ID, "/"); idx >= 0 && idx+1 < len(entry.ID) {
				cand := strings.TrimSpace(entry.ID[idx+1:])
				if isValidSemver(cand) {
					tag = cand
				}
			}
		}
		if tag == "" || !isValidSemver(tag) {
			continue
		}
		latest := normalizeVersionStr(tag)
		if !isValidSemver(latest) {
			continue
		}
		var updatedAt time.Time
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(entry.Updated)); err == nil {
			updatedAt = t
		}
		out = append(out, atomReleaseCandidate{
			tag:       tag,
			latest:    latest,
			updated:   strings.TrimSpace(entry.Updated),
			updatedAt: updatedAt,
			content:   entry.Content,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].updatedAt.Equal(out[j].updatedAt) {
			return out[i].updatedAt.After(out[j].updatedAt)
		}
		return compareSemver(out[i].latest, out[j].latest) > 0
	})
	return out, nil
}

func atomHTMLToReleaseNotes(rawHTML string) string {
	s := strings.TrimSpace(rawHTML)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = atomLiOpenRegex.ReplaceAllString(s, "- ")
	s = atomHeadingRegex.ReplaceAllString(s, "### ")
	s = atomBreakRegex.ReplaceAllString(s, "\n")
	s = atomCodeRegex.ReplaceAllString(s, "`")
	s = atomStrongRegex.ReplaceAllString(s, "**")
	s = atomAnyTagRegex.ReplaceAllString(s, "")
	s = html.UnescapeString(s)

	var lines []string
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lines = append(lines, trimmed)
	}
	return strings.Join(lines, "\n")
}

func extractSha256Hex(raw string) string {
	m := sha256HexRegex.FindStringSubmatch(raw)
	if len(m) >= 2 {
		return strings.ToLower(m[1])
	}
	return ""
}

func probeSelfUpdateAsset(ctx context.Context, assetURL string) (int64, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	client := newOutboundHTTPClient(5*time.Second, 5*time.Second, selfUpdateRedirectGuard(5))
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, assetURL, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	if resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented {
		// Fallback for mirrors that reject HEAD: verify first 4 ZIP magic bytes via Range GET.
		getReq, gErr := http.NewRequestWithContext(reqCtx, http.MethodGet, assetURL, nil)
		if gErr != nil {
			return 0, false
		}
		getReq.Header.Set("User-Agent", "LegadoBox/"+AppVersion)
		getReq.Header.Set("Range", "bytes=0-3")
		getResp, gErr := client.Do(getReq)
		if gErr != nil {
			return 0, false
		}
		defer getResp.Body.Close()
		ct := strings.ToLower(strings.TrimSpace(getResp.Header.Get("Content-Type")))
		if (getResp.StatusCode != http.StatusOK && getResp.StatusCode != http.StatusPartialContent) || strings.HasPrefix(ct, "text/html") {
			return 0, false
		}
		var magic [4]byte
		if _, rErr := io.ReadFull(getResp.Body, magic[:]); rErr != nil {
			return 0, false
		}
		if magic != [4]byte{'P', 'K', 0x03, 0x04} {
			return 0, false
		}
		sz := getResp.ContentLength
		if sz < 0 {
			sz = 0
		}
		return sz, true
	}

	if resp.StatusCode != http.StatusOK {
		return 0, false
	}
	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/html") {
		return 0, false
	}
	if resp.ContentLength > 0 && resp.ContentLength < 1024 {
		return 0, false
	}
	sz := resp.ContentLength
	if sz < 0 {
		sz = 0
	}
	return sz, true
}

func fetchSelfUpdateSha256(ctx context.Context, shaURL string) string {
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	client := newOutboundHTTPClient(4*time.Second, 4*time.Second, selfUpdateRedirectGuard(5))
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, shaURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if resp.StatusCode != http.StatusOK || strings.HasPrefix(ct, "text/html") {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if err != nil {
		return ""
	}
	return extractSha256Hex(string(body))
}

func checkReleaseViaProxy(ctx context.Context) (SelfUpdateCheckResult, error) {
	ghBase := strings.TrimRight(selfUpdateGitHubBase, "/")
	atomURL := ghBase + "/" + SelfUpdateRepo + "/releases.atom"
	client := newOutboundHTTPClient(6*time.Second, 5*time.Second, selfUpdateRedirectGuard(5))

	for _, prefix := range selfUpdateProxyPrefixes {
		if ctx.Err() != nil {
			return SelfUpdateCheckResult{}, ctx.Err()
		}
		p := strings.TrimRight(strings.TrimSpace(prefix), "/")
		if p == "" {
			continue
		}
		target := p + "/" + atomURL
		reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
		resp.Body.Close()
		cancel()
		if readErr != nil || resp.StatusCode != http.StatusOK || strings.HasPrefix(ct, "text/html") {
			continue
		}

		candidates, parseErr := parseAtomReleaseCandidates(bodyBytes)
		if parseErr != nil || len(candidates) == 0 {
			continue
		}

		limit := 6
		if len(candidates) < limit {
			limit = len(candidates)
		}
		for _, cand := range candidates[:limit] {
			if ctx.Err() != nil {
				return SelfUpdateCheckResult{}, ctx.Err()
			}
			assetName := fmt.Sprintf("legado-box-kindle-v%s.zip", cand.latest)
			dlURL := fmt.Sprintf("%s/%s/releases/download/%s/%s", ghBase, SelfUpdateRepo, cand.tag, assetName)
			proxyDL := p + "/" + dlURL

			assetSize, ok := probeSelfUpdateAsset(ctx, proxyDL)
			if !ok {
				continue
			}

			expectedSha := fetchSelfUpdateSha256(ctx, proxyDL+".sha256")
			hasUpdate := compareSemver(AppVersion, cand.latest) < 0
			msg := "当前已是最新版本"
			if hasUpdate {
				msg = "发现新版本 v" + cand.latest
			}
			return SelfUpdateCheckResult{
				OK:              true,
				CurrentVersion:  AppVersion,
				LatestVersion:   cand.latest,
				HasUpdate:       hasUpdate,
				ReleaseNotes:    atomHTMLToReleaseNotes(cand.content),
				PublishedAt:     cand.updated,
				AssetName:       assetName,
				AssetSize:       assetSize,
				ExpectedSha256:  expectedSha,
				DownloadURL:     dlURL,
				AcceleratedURLs: buildAcceleratedURLs(dlURL),
				ReleasePageURL:  ghBase + "/" + SelfUpdateRepo + "/releases/tag/" + cand.tag,
				Message:         msg,
			}, nil
		}
	}
	return SelfUpdateCheckResult{}, errors.New("所有公共加速源均不可达")
}

func checkReleaseViaLatestRedirect(ctx context.Context) (SelfUpdateCheckResult, error) {
	ghBase := strings.TrimRight(selfUpdateGitHubBase, "/")
	latestURL := ghBase + "/" + SelfUpdateRepo + "/releases/latest"
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, latestURL, nil)
	if err != nil {
		return SelfUpdateCheckResult{}, err
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := newOutboundHTTPClient(6*time.Second, 5*time.Second, func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	})
	resp, err := client.Do(req)
	if err != nil {
		return SelfUpdateCheckResult{}, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	tag := extractReleaseTag(resp.Header.Get("Location"))
	if tag == "" || !isValidSemver(tag) {
		return SelfUpdateCheckResult{}, errors.New("未从重定向获取有效 Release 版本")
	}
	latest := normalizeVersionStr(tag)
	if !isValidSemver(latest) {
		return SelfUpdateCheckResult{}, errors.New("未从重定向获取有效版本号")
	}

	assetName := fmt.Sprintf("legado-box-kindle-v%s.zip", latest)
	dlURL := fmt.Sprintf("%s/%s/releases/download/%s/%s", ghBase, SelfUpdateRepo, tag, assetName)
	expectedSha := fetchSelfUpdateSha256(ctx, dlURL+".sha256")
	hasUpdate := compareSemver(AppVersion, latest) < 0
	msg := "当前已是最新版本"
	if hasUpdate {
		msg = "发现新版本 v" + latest
	}
	return SelfUpdateCheckResult{
		OK:              true,
		CurrentVersion:  AppVersion,
		LatestVersion:   latest,
		HasUpdate:       hasUpdate,
		AssetName:       assetName,
		ExpectedSha256:  expectedSha,
		DownloadURL:     dlURL,
		AcceleratedURLs: buildAcceleratedURLs(dlURL),
		ReleasePageURL:  ghBase + "/" + SelfUpdateRepo + "/releases/tag/" + tag,
		Message:         msg,
	}, nil
}

func extractReleaseTag(s string) string {
	m := releaseTagRegex.FindStringSubmatch(s)
	if len(m) >= 2 {
		tag := strings.TrimSpace(m[1])
		if isValidSemver(tag) {
			return tag
		}
	}
	return ""
}

func isAllowedSelfUpdateURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	if u.Scheme == "http" {
		return host == "127.0.0.1" || host == "localhost"
	}
	if u.Scheme != "https" {
		return false
	}
	switch host {
	case "github.com",
		"objects.githubusercontent.com",
		"release-assets.githubusercontent.com",
		"cnb.cool",
		"asset.cnb.cool",
		"gh-proxy.com",
		"gh-proxy.org",
		"edgeone.gh-proxy.org",
		"cdn.gh-proxy.org",
		"hk.gh-proxy.org",
		"gh.ddlc.top",
		"gh.dpik.top":
		return true
	default:
		return strings.HasSuffix(host, ".githubusercontent.com") ||
			strings.HasSuffix(host, ".cnb.cool") ||
			strings.HasSuffix(host, ".gh-proxy.org") ||
			strings.HasSuffix(host, ".gh-proxy.com")
	}
}

func DownloadSelfUpdateZip(ctx context.Context, rawURL, dstPath string) error {
	rawURL = strings.TrimSpace(rawURL)
	if !isAllowedSelfUpdateURL(rawURL) {
		return errors.New("不支持的更新下载地址")
	}

	var candidates []string
	seen := make(map[string]bool)
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] || !isAllowedSelfUpdateURL(u) {
			return
		}
		seen[u] = true
		candidates = append(candidates, u)
	}

	if cnbURL := buildCNBMirrorURL(rawURL); cnbURL != "" {
		add(cnbURL)
	}
	for _, u := range buildAcceleratedURLs(rawURL) {
		add(u)
	}
	if ghURL := buildGitHubFallbackURL(rawURL); ghURL != "" {
		add(ghURL)
	}
	add(rawURL)

	var lastErr error
	for _, cand := range candidates {
		if err := downloadSingleUpdateZip(ctx, cand, dstPath); err != nil {
			lastErr = err
			_ = os.Remove(dstPath)
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("未找到可用的下载源")
	}
	return fmt.Errorf("下载更新包失败: %w", lastErr)
}

func downloadSingleUpdateZip(ctx context.Context, targetURL, dstPath string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()

	stall := selfUpdateStallTimeout
	if stall <= 0 {
		stall = 15 * time.Second
	}
	var stalled bool
	timer := time.AfterFunc(stall, func() {
		stalled = true
		cancel()
	})
	defer timer.Stop()
	resetStall := func() {
		timer.Reset(stall)
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := newOutboundHTTPClient(75*time.Second, 10*time.Second, selfUpdateRedirectGuard(8))

	resp, err := client.Do(req)
	if err != nil {
		if stalled {
			return errors.New("下载源响应超时")
		}
		return err
	}
	defer resp.Body.Close()
	resetStall()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/html") {
		return errors.New("下载源返回了网页而非压缩包")
	}

	var magic [4]byte
	if _, err := io.ReadFull(resp.Body, magic[:]); err != nil {
		if stalled {
			return errors.New("下载源连接停滞")
		}
		return errors.New("下载源返回内容不是有效的 ZIP 压缩包")
	}
	if magic != [4]byte{'P', 'K', 0x03, 0x04} {
		return errors.New("下载源返回内容不是有效的 ZIP 压缩包")
	}
	resetStall()

	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := out.Write(magic[:]); err != nil {
		_ = out.Close()
		return err
	}

	buf := make([]byte, 32*1024)
	total := int64(4)
	limited := io.LimitReader(resp.Body, maxSelfUpdateZipSize+1-4)
	var copyErr error
	for {
		n, rErr := limited.Read(buf)
		if n > 0 {
			resetStall()
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				copyErr = wErr
				break
			}
			total += int64(n)
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			if stalled {
				copyErr = errors.New("下载源长时间无数据，已切换备用源")
			} else {
				copyErr = rErr
			}
			break
		}
	}
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if total > maxSelfUpdateZipSize {
		return errors.New("更新包超过 32MB 限制")
	}
	return nil
}

func verifyFileSha256(path, expectedHex string) error {
	expectedHex = strings.TrimSpace(strings.ToLower(expectedHex))
	if expectedHex == "" {
		return nil
	}
	actual, err := fileSha256(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(actual, expectedHex) {
		return fmt.Errorf("更新包 SHA-256 校验失败: 期望 %s 实际 %s", expectedHex, actual)
	}
	return nil
}

func verifyARM32LinuxELF(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var hdr [20]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return errors.New("legado-box 二进制文件损坏")
	}
	if hdr[0] != 0x7F || hdr[1] != 'E' || hdr[2] != 'L' || hdr[3] != 'F' {
		return errors.New("legado-box 不是有效的 ELF 可执行文件")
	}
	if hdr[4] != 1 || binary.LittleEndian.Uint16(hdr[18:20]) != 40 {
		return errors.New("legado-box 架构不是 32 位 ARM Linux")
	}
	return nil
}

// ApplySelfUpdate extracts, verifies (ARM32 ELF + required layout), and atomically
// installs a LegadoBox update package into root.
func ApplySelfUpdate(root, zipPath string) (SelfUpdateResult, error) {
	staging := filepath.Join(root, ".legado-box-staging")
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return SelfUpdateResult{}, fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return SelfUpdateResult{}, fmt.Errorf("无法打开更新压缩包: %w", err)
	}
	defer zr.Close()

	extracted := 0
	for _, f := range zr.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		if rel == "" || strings.HasPrefix(rel, "__MACOSX/") {
			continue
		}
		cleanRel := filepath.Clean(filepath.FromSlash(rel))
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			return SelfUpdateResult{}, fmt.Errorf("压缩包包含非法路径: %s", rel)
		}
		dstPath := filepath.Join(staging, cleanRel)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return SelfUpdateResult{}, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return SelfUpdateResult{}, err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if err := extractZipEntryWithMode(f, dstPath, mode); err != nil {
			return SelfUpdateResult{}, err
		}
		extracted++
	}

	newBin := filepath.Join(staging, "legado-box", "bin", "legado-box")
	newStart := filepath.Join(staging, "legado-box", "start.sh")
	if !fileExists(newBin) || !fileExists(newStart) {
		return SelfUpdateResult{}, errors.New("压缩包中缺少 legado-box/bin/legado-box 或 start.sh，请确认选择了 LegadoBox 安装包")
	}
	if err := verifyARM32LinuxELF(newBin); err != nil {
		return SelfUpdateResult{}, err
	}

	dstBin := filepath.Join(root, "legado-box", "bin", "legado-box")
	dstStart := filepath.Join(root, "legado-box", "start.sh")
	if err := os.MkdirAll(filepath.Dir(dstBin), 0o755); err != nil {
		return SelfUpdateResult{}, err
	}
	if fileExists(dstBin) {
		_ = copyFile(dstBin, dstBin+".bak", 0o755)
	}
	tmpBin := dstBin + ".new"
	if err := copyFile(newBin, tmpBin, 0o755); err != nil {
		_ = os.Remove(tmpBin)
		return SelfUpdateResult{}, fmt.Errorf("写入新版本主程序失败: %w", err)
	}
	if err := os.Rename(tmpBin, dstBin); err != nil {
		_ = os.Remove(tmpBin)
		return SelfUpdateResult{}, fmt.Errorf("替换主程序失败: %w", err)
	}
	_ = os.Remove("/tmp/legado-box.bin.sig")

	tmpStart := dstStart + ".new"
	if err := copyFile(newStart, tmpStart, 0o755); err != nil {
		_ = os.Remove(tmpStart)
		return SelfUpdateResult{}, fmt.Errorf("写入启动脚本失败: %w", err)
	}
	if err := os.Rename(tmpStart, dstStart); err != nil {
		_ = os.Remove(tmpStart)
		return SelfUpdateResult{}, fmt.Errorf("替换启动脚本失败: %w", err)
	}

	newBm := filepath.Join(staging, "legado-box", "bm.sh")
	if fileExists(newBm) {
		dstBm := filepath.Join(root, "legado-box", "bm.sh")
		tmpBm := dstBm + ".new"
		if err := copyFile(newBm, tmpBm, 0o755); err != nil {
			_ = os.Remove(tmpBm)
			return SelfUpdateResult{}, fmt.Errorf("写入翻页桥接脚本失败: %w", err)
		}
		if err := os.Rename(tmpBm, dstBm); err != nil {
			_ = os.Remove(tmpBm)
			return SelfUpdateResult{}, fmt.Errorf("替换翻页桥接脚本失败: %w", err)
		}
	}

	assetsSrc := filepath.Join(staging, "legado-box", "assets")
	if dirExists(assetsSrc) {
		dstAssets := filepath.Join(root, "legado-box", "assets")
		if err := copyDir(assetsSrc, dstAssets); err != nil {
			return SelfUpdateResult{}, fmt.Errorf("更新封面资源失败: %w", err)
		}
	}

	extSrc := filepath.Join(staging, "extensions", "legado-box")
	if dirExists(filepath.Join(root, "extensions")) && dirExists(extSrc) {
		dstExt := filepath.Join(root, "extensions", "legado-box")
		if err := copyDir(extSrc, dstExt); err != nil {
			return SelfUpdateResult{}, fmt.Errorf("更新 KUAL 入口失败: %w", err)
		}
	}
	docSrc := filepath.Join(staging, "documents", "LegadoBox.sh")
	if !isKT7VeraPatchInstalled(root) && dirExists(filepath.Join(root, "documents")) && fileExists(docSrc) {
		_ = os.Remove(filepath.Join(root, "documents", "LegadoBox.sh.txt"))
		if err := copyFile(docSrc, filepath.Join(root, "documents", "LegadoBox.sh"), 0o755); err != nil {
			return SelfUpdateResult{}, fmt.Errorf("更新书库入口失败: %w", err)
		}
	}

	return SelfUpdateResult{
		OK:           true,
		OldVersion:   AppVersion,
		FilesUpdated: extracted,
		Restarting:   true,
		Message:      "LegadoBox 更新已安装，服务正在重启…",
	}, nil
}

// ComputeSha256Hex returns lowercase SHA-256 hex digest for data (used in tests and helpers).
func ComputeSha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func selfUpdateCachePath(root string) string {
	return filepath.Join(root, "legado-box", "update-cache.json")
}

func cloneSelfUpdateCheckResult(r *SelfUpdateCheckResult) *SelfUpdateCheckResult {
	if r == nil {
		return nil
	}
	cp := *r
	if len(r.AcceleratedURLs) > 0 {
		cp.AcceleratedURLs = append([]string(nil), r.AcceleratedURLs...)
	}
	return &cp
}

func loadSelfUpdateCache(root string) SelfUpdateCache {
	b, err := os.ReadFile(selfUpdateCachePath(root))
	if err != nil {
		return SelfUpdateCache{}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return SelfUpdateCache{}
	}
	var c SelfUpdateCache
	if err := json.Unmarshal(trimmed, &c); err != nil {
		return SelfUpdateCache{}
	}
	if c.Result != nil && c.Result.LatestVersion != "" && !isValidSemver(c.Result.LatestVersion) {
		return SelfUpdateCache{}
	}
	return c
}

func saveSelfUpdateCache(root string, c SelfUpdateCache) error {
	p := selfUpdateCachePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (a *App) initSelfUpdateState() {
	c := loadSelfUpdateCache(a.root)
	a.selfUpdateMu.Lock()
	a.selfUpdateCache = c
	a.selfUpdateMu.Unlock()
}

func (a *App) recordSelfUpdateResult(res SelfUpdateCheckResult) {
	if res.LatestVersion != "" && !isValidSemver(res.LatestVersion) {
		return
	}
	nowUnix := selfUpdateNowFn().Unix()
	cp := cloneSelfUpdateCheckResult(&res)
	a.selfUpdateMu.Lock()
	a.selfUpdateCache = SelfUpdateCache{
		LastCheckedUnix: nowUnix,
		Result:          cp,
	}
	toSave := SelfUpdateCache{
		LastCheckedUnix: nowUnix,
		Result:          cloneSelfUpdateCheckResult(cp),
	}
	a.selfUpdateMu.Unlock()
	if err := saveSelfUpdateCache(a.root, toSave); err != nil {
		log.Printf("save self-update cache failed: %v", err)
	}
}

func (a *App) getSelfUpdateSnapshot() *SelfUpdateStatus {
	a.selfUpdateMu.Lock()
	lastUnix := a.selfUpdateCache.LastCheckedUnix
	checking := a.selfUpdateChecking
	resCopy := cloneSelfUpdateCheckResult(a.selfUpdateCache.Result)
	a.selfUpdateMu.Unlock()

	if lastUnix == 0 && resCopy == nil && !checking {
		return nil
	}
	if resCopy != nil {
		if resCopy.LatestVersion != "" && !isValidSemver(resCopy.LatestVersion) {
			if !checking {
				return nil
			}
			resCopy = nil
		}
	}
	if resCopy != nil {
		resCopy.CurrentVersion = AppVersion
		hasUpdate := resCopy.LatestVersion != "" && compareSemver(AppVersion, resCopy.LatestVersion) < 0
		resCopy.HasUpdate = hasUpdate
		if !hasUpdate && resCopy.LatestVersion != "" && (resCopy.Message == "" || strings.HasPrefix(resCopy.Message, "发现新版本")) {
			resCopy.Message = "当前已是最新版本"
		}
	}
	return &SelfUpdateStatus{
		LastCheckedUnix: lastUnix,
		Checking:        checking,
		Result:          resCopy,
	}
}

func (a *App) maybeTriggerAutoSelfUpdate() bool {
	now := selfUpdateNowFn()

	a.selfUpdateMu.Lock()
	if !a.autoUpdateEnabled || a.selfUpdateChecking {
		a.selfUpdateMu.Unlock()
		return false
	}
	select {
	case <-a.shutdownCh:
		a.selfUpdateMu.Unlock()
		return false
	default:
	}
	if a.selfUpdateCache.LastCheckedUnix > 0 {
		elapsed := now.Sub(time.Unix(a.selfUpdateCache.LastCheckedUnix, 0))
		if elapsed >= 0 && elapsed < autoSelfUpdateInterval {
			a.selfUpdateMu.Unlock()
			return false
		}
	}
	if !a.selfUpdateLastAttempt.IsZero() && now.Sub(a.selfUpdateLastAttempt) < autoSelfUpdateRetryCooldown {
		a.selfUpdateMu.Unlock()
		return false
	}
	a.selfUpdateChecking = true
	a.selfUpdateLastAttempt = now
	a.selfUpdateMu.Unlock()

	go func() {
		defer func() {
			a.selfUpdateMu.Lock()
			a.selfUpdateChecking = false
			a.selfUpdateMu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		doneCh := make(chan struct{})
		defer close(doneCh)
		go func() {
			select {
			case <-a.shutdownCh:
				cancel()
			case <-doneCh:
			}
		}()

		res, err := checkSelfUpdateFn(ctx)
		if err != nil {
			log.Printf("auto self-update check failed: %v", err)
			return
		}
		if !res.OK {
			return
		}
		select {
		case <-a.shutdownCh:
			return
		default:
			a.recordSelfUpdateResult(res)
		}
	}()
	return true
}

func (a *App) startAutoSelfUpdate() {
	a.selfUpdateMu.Lock()
	a.autoUpdateEnabled = true
	a.selfUpdateMu.Unlock()
	go a.watchAutoSelfUpdate()
}

func (a *App) needsAutoSelfUpdateCheck(now time.Time) bool {
	a.selfUpdateMu.Lock()
	defer a.selfUpdateMu.Unlock()
	if !a.autoUpdateEnabled || a.selfUpdateChecking {
		return false
	}
	if a.selfUpdateCache.LastCheckedUnix > 0 {
		elapsed := now.Sub(time.Unix(a.selfUpdateCache.LastCheckedUnix, 0))
		if elapsed >= 0 && elapsed < autoSelfUpdateInterval {
			return false
		}
	}
	if !a.selfUpdateLastAttempt.IsZero() && now.Sub(a.selfUpdateLastAttempt) < autoSelfUpdateRetryCooldown {
		return false
	}
	return true
}

func (a *App) watchAutoSelfUpdate() {
	hasWifi := func() bool {
		ip := strings.TrimSpace(platformWlanIP())
		return ip != "" && ip != "127.0.0.1"
	}

	initTimer := time.NewTimer(5 * time.Second)
	select {
	case <-a.shutdownCh:
		initTimer.Stop()
		return
	case <-initTimer.C:
	}
	if !a.isDeviceSleeping() && a.needsAutoSelfUpdateCheck(selfUpdateNowFn()) && hasWifi() {
		a.maybeTriggerAutoSelfUpdate()
	}

	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-a.shutdownCh:
			return
		case <-ticker.C:
			if a.isDeviceSleeping() || !a.needsAutoSelfUpdateCheck(selfUpdateNowFn()) {
				continue
			}
			if hasWifi() {
				a.maybeTriggerAutoSelfUpdate()
			}
		}
	}
}
