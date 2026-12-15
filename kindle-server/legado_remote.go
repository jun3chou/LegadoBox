package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	LegadoRemoteCNBRepo       = "legadobox-jun3chou/legado-kindle"
	legadoRemoteCheckCacheTTL = 5 * time.Minute
)

var (
	legadoRemoteCNBBase      = "https://cnb.cool"
	maxLegadoRemoteZipSize   = int64(256 << 20)
	legadoRemoteStallTimeout = 20 * time.Second
	checkLegadoRemoteFn      = CheckLegadoRemoteUpdate
	downloadLegadoRemoteFn   = DownloadLegadoRemoteZip
	legadoSemverScanRegex    = regexp.MustCompile(`(?i)(?:^|[^0-9.])v?(\d+\.\d+(?:\.\d+){0,2})(?:$|[^0-9.])`)
)

type LegadoRemoteCheckResult struct {
	history []releaseNote // Immutable. Only the on-demand notes endpoint returns it.

	OK             bool   `json:"ok"`
	CurrentVersion string `json:"currentVersion"`
	Installed      bool   `json:"installed"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	AssetSize      int64  `json:"assetSize,omitempty"`
	ExpectedSha256 string `json:"expectedSha256,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	ReleasePageURL string `json:"releasePageUrl,omitempty"`
	Message        string `json:"message,omitempty"`
}

func extractLegadoReleaseVersion(tag, name string) string {
	candidates := []string{
		strings.TrimSpace(tag),
	}
	trimmedTag := strings.TrimSpace(tag)
	for _, p := range []string{"kindle-legado-", "kindle-legado_", "legado-", "legado_"} {
		if len(trimmedTag) > len(p) && strings.EqualFold(trimmedTag[:len(p)], p) {
			candidates = append(candidates, trimmedTag[len(p):])
		}
	}
	candidates = append(candidates, strings.TrimSpace(name))

	for _, c := range candidates {
		if c == "" {
			continue
		}
		v := normalizeVersionStr(c)
		if isValidSemver(v) {
			return v
		}
	}
	for _, raw := range []string{tag, name} {
		if m := legadoSemverScanRegex.FindStringSubmatch(raw); len(m) >= 2 {
			v := normalizeVersionStr(m[1])
			if isValidSemver(v) {
				return v
			}
		}
	}
	return ""
}

func isAllowedLegadoRemoteURL(rawURL string) bool {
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
	return host == "cnb.cool" || host == "asset.cnb.cool" || strings.HasSuffix(host, ".cnb.cool")
}

func legadoRemoteRedirectGuard(maxRedirects int) func(*http.Request, []*http.Request) error {
	return func(next *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("重定向次数过多")
		}
		if !isAllowedLegadoRemoteURL(next.URL.String()) {
			return fmt.Errorf("重定向目标不在白名单: %s", next.URL.Hostname())
		}
		return nil
	}
}

func fetchLegadoRemoteSha256(ctx context.Context, shaURL string) string {
	if !isAllowedLegadoRemoteURL(shaURL) {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	client := newOutboundHTTPClient(5*time.Second, 5*time.Second, legadoRemoteRedirectGuard(5))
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

func resolveCNBAssetURL(cnbBase, tag, name, browserURL, assetPath string) string {
	if u := strings.TrimSpace(browserURL); u != "" {
		return u
	}
	if p := strings.TrimLeft(strings.TrimSpace(assetPath), "/"); p != "" {
		return cnbBase + "/" + p
	}
	return cnbBase + "/" + LegadoRemoteCNBRepo + "/-/releases/download/" + tag + "/" + name
}

func refreshLegadoRemoteResultForVersion(res LegadoRemoteCheckResult, currentVersion string) LegadoRemoteCheckResult {
	cur := strings.TrimSpace(currentVersion)
	installed := cur != ""
	hasUpdate := res.DownloadURL != "" && (!installed || compareSemver(cur, res.LatestVersion) < 0)
	msg := "当前已是最新版本"
	if !installed && res.DownloadURL != "" {
		msg = "可在线安装 v" + res.LatestVersion
	} else if hasUpdate {
		msg = "发现新版本 v" + res.LatestVersion
	}
	res.CurrentVersion = cur
	res.Installed = installed
	res.HasUpdate = hasUpdate
	res.Message = msg
	return res
}

func cloneLegadoRemoteCheckResult(r *LegadoRemoteCheckResult) *LegadoRemoteCheckResult {
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}

func fetchLegadoReleases(ctx context.Context, cnbBase string) ([]cnbReleaseDoc, error) {
	if cnbBase == "" {
		return nil, errors.New("未配置 CNB 仓库地址")
	}
	apiURL := cnbBase + "/" + LegadoRemoteCNBRepo + "/-/releases?page=1&page_size=20"
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := newOutboundHTTPClient(8*time.Second, 8*time.Second, legadoRemoteRedirectGuard(5))
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("CNB HTTP %d", resp.StatusCode)
	}
	var releases []cnbReleaseDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return nil, err
	}

	return releases, nil
}

func CheckLegadoRemoteUpdate(ctx context.Context, currentVersion string) (LegadoRemoteCheckResult, error) {
	cnbBase := strings.TrimRight(strings.TrimSpace(legadoRemoteCNBBase), "/")
	releases, err := fetchLegadoReleases(ctx, cnbBase)
	if err != nil {
		return LegadoRemoteCheckResult{}, err
	}
	var best *LegadoRemoteCheckResult
	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		tag := strings.TrimSpace(rel.TagName)
		ver := extractLegadoReleaseVersion(tag, rel.Name)
		if ver == "" {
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
			if strings.HasPrefix(low, "kindle-legado-") || dlURL == "" {
				assetName = name
				dlURL = resolveCNBAssetURL(cnbBase, tag, name, a.BrowserDownloadURL, a.Path)
				assetSize = a.Size
				if strings.EqualFold(strings.TrimSpace(a.HashAlgo), "sha256") {
					expectedSha = extractSha256Hex(a.HashValue)
				}
				if strings.HasPrefix(low, "kindle-legado-") {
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
					shaURL = resolveCNBAssetURL(cnbBase, tag, strings.TrimSpace(a.Name), a.BrowserDownloadURL, a.Path)
					break
				}
			}
		}
		if best == nil || compareSemver(best.LatestVersion, ver) < 0 {
			if expectedSha == "" && shaURL != "" {
				expectedSha = fetchLegadoRemoteSha256(ctx, shaURL)
			}
			cand := LegadoRemoteCheckResult{
				OK:             true,
				LatestVersion:  ver,
				ReleaseNotes:   strings.TrimSpace(rel.Body),
				PublishedAt:    strings.TrimSpace(rel.PublishedAt),
				AssetName:      assetName,
				AssetSize:      assetSize,
				ExpectedSha256: expectedSha,
				DownloadURL:    dlURL,
				ReleasePageURL: cnbBase + "/" + LegadoRemoteCNBRepo + "/-/releases/tag/" + tag,
			}
			best = &cand
		}
	}
	if best == nil {
		return LegadoRemoteCheckResult{}, errors.New("CNB 仓库暂无可用开源阅读安装包")
	}
	best.history = legadoReleaseNotes(releases)
	return refreshLegadoRemoteResultForVersion(*best, currentVersion), nil
}

func DownloadLegadoRemoteZip(ctx context.Context, rawURL, dstPath string, onProgress func(downloaded, total int64)) error {
	rawURL = strings.TrimSpace(rawURL)
	if !isAllowedLegadoRemoteURL(rawURL) {
		return errors.New("不支持的开源阅读下载地址（仅支持 CNB 下载源）")
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	stall := legadoRemoteStallTimeout
	if stall <= 0 {
		stall = 20 * time.Second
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

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)

	client := newOutboundHTTPClient(10*time.Minute, 15*time.Second, legadoRemoteRedirectGuard(8))
	resp, err := client.Do(req)
	if err != nil {
		if stalled {
			return errors.New("CNB 下载源响应超时，请稍后重试或改用本地上传")
		}
		return err
	}
	defer resp.Body.Close()
	resetStall()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("CNB 下载失败 (HTTP %d)", resp.StatusCode)
	}
	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/html") {
		return errors.New("CNB 下载源返回了网页而非压缩包")
	}

	var magic [4]byte
	if _, err := io.ReadFull(resp.Body, magic[:]); err != nil {
		if stalled {
			return errors.New("CNB 下载连接停滞，请改用本地上传")
		}
		return errors.New("下载内容不是有效的 ZIP 压缩包")
	}
	if magic != [4]byte{'P', 'K', 0x03, 0x04} {
		return errors.New("下载内容不是有效的 ZIP 压缩包")
	}
	resetStall()

	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	removeOnErr := func(retErr error) error {
		_ = out.Close()
		_ = os.Remove(dstPath)
		return retErr
	}

	if _, err := out.Write(magic[:]); err != nil {
		return removeOnErr(err)
	}

	contentLen := resp.ContentLength
	total := int64(4)
	lastReportAt := time.Now()
	lastReportBytes := int64(0)
	if onProgress != nil {
		onProgress(total, contentLen)
	}

	buf := make([]byte, 32*1024)
	limited := io.LimitReader(resp.Body, maxLegadoRemoteZipSize+1-4)
	for {
		n, rErr := limited.Read(buf)
		if n > 0 {
			resetStall()
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				return removeOnErr(wErr)
			}
			total += int64(n)
			if total > maxLegadoRemoteZipSize {
				return removeOnErr(fmt.Errorf("安装包超过 %dMB 限制", maxLegadoRemoteZipSize>>20))
			}
			if onProgress != nil && (total-lastReportBytes >= 128*1024 || time.Since(lastReportAt) >= 200*time.Millisecond) {
				lastReportBytes = total
				lastReportAt = time.Now()
				onProgress(total, contentLen)
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			if stalled {
				return removeOnErr(errors.New("CNB 下载长时间无数据，请改用本地上传"))
			}
			return removeOnErr(rErr)
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dstPath)
		return err
	}
	if onProgress != nil {
		onProgress(total, contentLen)
	}
	return nil
}

func checkDiskSpaceForLegadoRemote(root string, assetSize int64) error {
	free, total, err := platformDiskUsage(root)
	if err != nil || total == 0 {
		return nil
	}
	minNeed := uint64(48 << 20)
	if assetSize > 0 {
		need := uint64(assetSize) * 3
		if need > minNeed {
			minNeed = need
		}
	}
	if free < minNeed {
		return fmt.Errorf("Kindle 剩余存储空间不足（当前可用 %.1f MB，在线安装至少需要 %.1f MB）",
			float64(free)/(1024*1024), float64(minNeed)/(1024*1024))
	}
	return nil
}

func formatLegadoDownloadProgress(downloaded, total int64) (string, int) {
	dlMB := float64(downloaded) / (1024 * 1024)
	if total > 0 {
		totMB := float64(total) / (1024 * 1024)
		pct := 2 + int(downloaded*53/total)
		if pct < 2 {
			pct = 2
		}
		if pct > 55 {
			pct = 55
		}
		return fmt.Sprintf("正在从 CNB 下载安装包（%.1f / %.1f MB）…", dlMB, totMB), pct
	}
	return fmt.Sprintf("正在从 CNB 下载安装包（已下载 %.1f MB）…", dlMB), 25
}

func (a *App) handleLegadoRemoteCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	force := r.URL.Query().Get("force") == "1"
	curVer := ReadLegadoVersion(a.root)

	if !force {
		a.legadoRemoteMu.Lock()
		cached := cloneLegadoRemoteCheckResult(a.legadoRemoteCache)
		cachedAt := a.legadoRemoteCacheAt
		a.legadoRemoteMu.Unlock()
		if cached != nil && time.Since(cachedAt) < legadoRemoteCheckCacheTTL {
			writeJSON(w, http.StatusOK, refreshLegadoRemoteResultForVersion(*cached, curVer))
			return
		}
	}

	res, err := checkLegadoRemoteFn(r.Context(), curVer)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "无法连接 CNB 下载源，请改用本地上传安装/更新: "+err.Error())
		return
	}
	a.legadoRemoteMu.Lock()
	a.legadoRemoteCache = cloneLegadoRemoteCheckResult(&res)
	a.legadoRemoteCacheAt = time.Now()
	a.legadoRemoteMu.Unlock()
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleLegadoRemoteUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		URL       string `json:"url"`
		Sha256    string `json:"sha256"`
		AssetSize int64  `json:"assetSize"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)

	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "已有更新操作正在执行，请稍后再试")
		return
	}
	if isLegadoRunningFn() {
		a.opMu.Unlock()
		writeJSONError(w, http.StatusConflict, "检测到开源阅读正在运行，请先在 Kindle 顶部「设置」→「退出开源阅读」后再更新")
		return
	}

	asyncMode := r.URL.Query().Get("async") == "1"
	keepAliveStop := make(chan struct{})
	startSuspendKeepAlive(keepAliveStop)
	cleanup := func() {
		close(keepAliveStop)
		a.opMu.Unlock()
	}

	dlURL := strings.TrimSpace(req.URL)
	expectedSha := strings.TrimSpace(req.Sha256)
	assetSize := req.AssetSize
	if dlURL == "" {
		chk, err := checkLegadoRemoteFn(r.Context(), ReadLegadoVersion(a.root))
		if err != nil {
			cleanup()
			writeJSONError(w, http.StatusBadGateway, "无法连接 CNB 下载源，请改用本地上传安装/更新: "+err.Error())
			return
		}
		if chk.DownloadURL == "" {
			cleanup()
			writeJSONError(w, http.StatusBadRequest, "CNB 仓库暂无可用的远程安装包")
			return
		}
		dlURL = chk.DownloadURL
		if expectedSha == "" {
			expectedSha = chk.ExpectedSha256
		}
		if assetSize <= 0 {
			assetSize = chk.AssetSize
		}
	}
	if !isAllowedLegadoRemoteURL(dlURL) {
		cleanup()
		writeJSONError(w, http.StatusBadRequest, "不支持的开源阅读下载地址（仅支持 CNB 下载源）")
		return
	}
	if err := checkDiskSpaceForLegadoRemote(a.root, assetSize); err != nil {
		cleanup()
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	tmpZip := filepath.Join(a.root, ".kindle-legado-remote.zip")
	_ = os.Remove(tmpZip)

	if !asyncMode {
		defer cleanup()
		defer os.Remove(tmpZip)

		if err := downloadLegadoRemoteFn(r.Context(), dlURL, tmpZip, nil); err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		if err := verifyFileSha256(tmpZip, expectedSha); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := ApplyLegadoUpdate(a.root, tmpZip)
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "正在运行") {
				status = http.StatusConflict
			}
			writeJSONError(w, status, err.Error())
			return
		}
		platformCleanupWorkerCache()
		a.invalidateStatusCache()
		a.touchActivity()
		writeJSON(w, http.StatusOK, res)
		return
	}

	now := time.Now()
	job := &LegadoUpdateJob{
		ID:        fmt.Sprintf("upd-%d", now.UnixNano()),
		Status:    "running",
		Stage:     "downloading",
		Detail:    "正在从 CNB 下载安装包…",
		Progress:  2,
		StartedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	}
	a.setUpdateJob(job)
	snap := a.snapshotUpdateJob()

	go func(jobID, targetURL, wantSha, zipPath string, knownSize int64) {
		defer cleanup()
		defer os.Remove(zipPath)

		dlErr := downloadLegadoRemoteFn(context.Background(), targetURL, zipPath, func(downloaded, total int64) {
			if total <= 0 && knownSize > 0 {
				total = knownSize
			}
			detail, pct := formatLegadoDownloadProgress(downloaded, total)
			a.updateJobProgress(jobID, "downloading", detail, pct)
		})
		if dlErr != nil {
			a.finishUpdateJob(jobID, nil, dlErr)
			return
		}

		a.updateJobProgress(jobID, "verifying", "正在校验安装包完整性…", 56)
		if err := verifyFileSha256(zipPath, wantSha); err != nil {
			a.finishUpdateJob(jobID, nil, err)
			return
		}

		res, err := ApplyLegadoUpdateWithProgress(a.root, zipPath, func(stage, detail string, pct int) {
			mapped := 56 + (pct * 44 / 100)
			if mapped < 56 {
				mapped = 56
			}
			if mapped > 100 {
				mapped = 100
			}
			a.updateJobProgress(jobID, stage, detail, mapped)
		})
		if err != nil {
			a.finishUpdateJob(jobID, nil, err)
			return
		}
		platformCleanupWorkerCache()
		a.invalidateStatusCache()
		a.touchActivity()
		a.finishUpdateJob(jobID, &res, nil)
	}(job.ID, dlURL, expectedSha, tmpZip, assetSize)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":    true,
		"async": true,
		"job":   snap,
	})
}
