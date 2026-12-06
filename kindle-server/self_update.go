package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	SelfUpdateRepo              = "legadobox/releases"
	maxSelfUpdateZipSize        = 32 << 20
	autoSelfUpdateInterval      = 24 * time.Hour
	autoSelfUpdateRetryCooldown = 1 * time.Hour
)

var (
	selfUpdateAPIBase       = "https://api.github.com"
	selfUpdateGitHubBase    = "https://github.com"
	selfUpdateProxyPrefixes = []string{
		"https://gh-proxy.com/",
		"https://ghfast.top/",
		"https://github.akams.cn/",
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

var releaseTagRegex = regexp.MustCompile(`/releases/tag/([^"/?#<>\s]+)`)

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

func buildAcceleratedURLs(downloadURL string) []string {
	if !strings.HasPrefix(downloadURL, "https://github.com/") {
		return nil
	}
	out := make([]string, 0, len(selfUpdateProxyPrefixes))
	for _, p := range selfUpdateProxyPrefixes {
		if p == "" {
			continue
		}
		out = append(out, strings.TrimRight(p, "/")+"/"+downloadURL)
	}
	return out
}

func CheckSelfUpdate(ctx context.Context) (SelfUpdateCheckResult, error) {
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
			ReleasePageURL: selfUpdateGitHubBase + "/" + SelfUpdateRepo + "/releases",
			Message:        "仓库尚未发布 Release 版本",
		}, nil
	}

	// Fallback: resolve latest release tag via proxy prefixes.
	if fb, fbErr := checkReleaseViaProxy(ctx); fbErr == nil {
		return fb, nil
	}
	return SelfUpdateCheckResult{}, fmt.Errorf("检查更新失败（无法连接 GitHub）: %w", err)
}

func checkReleaseViaAPI(ctx context.Context) (SelfUpdateCheckResult, int, error) {
	apiURL := strings.TrimRight(selfUpdateAPIBase, "/") + "/repos/" + SelfUpdateRepo + "/releases/latest"
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return SelfUpdateCheckResult{}, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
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
	if latest == "" {
		latest = normalizeVersionStr(doc.Name)
	}
	if latest == "" {
		return SelfUpdateCheckResult{}, resp.StatusCode, errors.New("未识别到 Release 版本号")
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

func checkReleaseViaProxy(ctx context.Context) (SelfUpdateCheckResult, error) {
	latestURL := strings.TrimRight(selfUpdateGitHubBase, "/") + "/" + SelfUpdateRepo + "/releases/latest"
	for _, prefix := range selfUpdateProxyPrefixes {
		if prefix == "" {
			continue
		}
		target := strings.TrimRight(prefix, "/") + "/" + latestURL
		reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)
		client := &http.Client{
			Timeout: 8 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		loc := resp.Header.Get("Location")
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		cancel()

		tag := extractReleaseTag(loc)
		if tag == "" {
			tag = extractReleaseTag(string(bodyBytes))
		}
		if tag == "" {
			continue
		}
		latest := normalizeVersionStr(tag)
		if latest == "" {
			continue
		}
		assetName := fmt.Sprintf("legado-box-kindle-v%s.zip", latest)
		dlURL := fmt.Sprintf("%s/%s/releases/download/%s/%s",
			strings.TrimRight(selfUpdateGitHubBase, "/"), SelfUpdateRepo, tag, assetName)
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
			DownloadURL:     dlURL,
			AcceleratedURLs: buildAcceleratedURLs(dlURL),
			ReleasePageURL:  strings.TrimRight(selfUpdateGitHubBase, "/") + "/" + SelfUpdateRepo + "/releases/tag/" + tag,
			Message:         msg,
		}, nil
	}
	return SelfUpdateCheckResult{}, errors.New("所有公共加速源均不可达")
}

func extractReleaseTag(s string) string {
	m := releaseTagRegex.FindStringSubmatch(s)
	if len(m) >= 2 {
		return strings.TrimSpace(m[1])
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
		"gh-proxy.com",
		"ghfast.top",
		"github.akams.cn":
		return true
	default:
		return strings.HasSuffix(host, ".githubusercontent.com")
	}
}

func DownloadSelfUpdateZip(ctx context.Context, rawURL, dstPath string) error {
	rawURL = strings.TrimSpace(rawURL)
	if !isAllowedSelfUpdateURL(rawURL) {
		return errors.New("不支持的更新下载地址")
	}

	var candidates []string
	if strings.HasPrefix(rawURL, "https://github.com/") {
		candidates = append(candidates, buildAcceleratedURLs(rawURL)...)
		candidates = append(candidates, rawURL)
	} else {
		candidates = []string{rawURL}
	}

	var lastErr error
	for _, cand := range candidates {
		if !isAllowedSelfUpdateURL(cand) {
			continue
		}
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
	reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return errors.New("重定向次数过多")
			}
			if !isAllowedSelfUpdateURL(next.URL.String()) {
				return fmt.Errorf("重定向目标不在白名单: %s", next.URL.Hostname())
			}
			return nil
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(resp.Body, maxSelfUpdateZipSize+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 {
		return errors.New("下载的更新包为空")
	}
	if n > maxSelfUpdateZipSize {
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

	tmpStart := dstStart + ".new"
	if err := copyFile(newStart, tmpStart, 0o755); err != nil {
		_ = os.Remove(tmpStart)
		return SelfUpdateResult{}, fmt.Errorf("写入启动脚本失败: %w", err)
	}
	if err := os.Rename(tmpStart, dstStart); err != nil {
		_ = os.Remove(tmpStart)
		return SelfUpdateResult{}, fmt.Errorf("替换启动脚本失败: %w", err)
	}

	extSrc := filepath.Join(staging, "extensions", "legado-box")
	if dirExists(filepath.Join(root, "extensions")) && dirExists(extSrc) {
		dstExt := filepath.Join(root, "extensions", "legado-box")
		if err := copyDir(extSrc, dstExt); err != nil {
			return SelfUpdateResult{}, fmt.Errorf("更新 KUAL 入口失败: %w", err)
		}
	}
	docSrc := filepath.Join(staging, "documents", "LegadoBox.sh")
	if dirExists(filepath.Join(root, "documents")) && fileExists(docSrc) {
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
	if hasWifi() {
		a.maybeTriggerAutoSelfUpdate()
	}

	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-a.shutdownCh:
			return
		case <-ticker.C:
			if hasWifi() {
				a.maybeTriggerAutoSelfUpdate()
			}
		}
	}
}
