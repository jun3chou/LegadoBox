package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxKmoeDomains    = 3
	kmoeLargeWarnMB   = 32.0
	kmoeDefaultFormat = "epub"
)

var kmoeDefaultDomains = []string{
	"https://kxx.moe",
	"https://kxo.moe",
	"https://mox.moe",
}

type KmoeQuota struct {
	TotalMB     float64 `json:"totalMb"`
	UsedMB      float64 `json:"usedMb"`
	RemainingMB float64 `json:"remainingMb"`
	ResetDay    int     `json:"resetDay,omitempty"`
	Known       bool    `json:"known"`
	UpdatedAt   int64   `json:"updatedAt,omitempty"`
}

type KmoeAccountInfo struct {
	Nickname         string     `json:"nickname,omitempty"`
	Level            int        `json:"level,omitempty"`
	IsVIP            bool       `json:"isVip,omitempty"`
	FreeQuota        *KmoeQuota `json:"freeQuota,omitempty"`
	VIPQuota         *KmoeQuota `json:"vipQuota,omitempty"`
	DailyLimitMB     float64    `json:"dailyLimitMb,omitempty"`
	DailyRemainingMB float64    `json:"dailyRemainingMb,omitempty"`
	UpdatedAt        int64      `json:"updatedAt,omitempty"`
}

type KmoeThrottleState struct {
	Until   int64  `json:"until"`
	Strikes int    `json:"strikes"`
	Last    int64  `json:"last"`
	Host    string `json:"host,omitempty"`
}

type KmoeConfig struct {
	Domains        []string           `json:"domains,omitempty"`
	ActiveDomain   string             `json:"activeDomain,omitempty"`
	ProxyURL       string             `json:"proxyUrl,omitempty"`
	ShowCover      bool               `json:"showCover,omitempty"`
	PreferFormat   string             `json:"preferFormat,omitempty"`
	UseVIPLine     bool               `json:"useVipLine,omitempty"`
	Cookies        map[string]string  `json:"cookies,omitempty"`
	AccountLabel   string             `json:"accountLabel,omitempty"`
	Account        *KmoeAccountInfo   `json:"account,omitempty"`
	Throttle       *KmoeThrottleState `json:"throttle,omitempty"`
	DownloadedVols map[string]string  `json:"downloadedVols,omitempty"`
}

type KmoePublicStatus struct {
	Configured    bool             `json:"configured"`
	LoggedIn      bool             `json:"loggedIn"`
	Domains       []string         `json:"domains"`
	ActiveDomain  string           `json:"activeDomain,omitempty"`
	ProxyURL      string           `json:"proxyUrl,omitempty"`
	HasProxy      bool             `json:"hasProxy"`
	ShowCover     bool             `json:"showCover"`
	PreferFormat  string           `json:"preferFormat"`
	UseVIPLine    bool             `json:"useVipLine"`
	AccountLabel  string           `json:"accountLabel,omitempty"`
	Account       *KmoeAccountInfo `json:"account,omitempty"`
	ThrottleUntil int64            `json:"throttleUntil,omitempty"`
	ThrottleHost  string           `json:"throttleHost,omitempty"`
	FreeDiskBytes uint64           `json:"freeDiskBytes,omitempty"`
}

func kmoeConfigFilePath(root string) string {
	return filepath.Join(root, "legado-box", "kmoe.json")
}

func normalizeKmoeFormat(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "mobi") {
		return "mobi"
	}
	return kmoeDefaultFormat
}

func cloneKmoeQuota(q *KmoeQuota) *KmoeQuota {
	if q == nil {
		return nil
	}
	cp := *q
	return &cp
}

func cloneKmoeAccountInfo(a *KmoeAccountInfo) *KmoeAccountInfo {
	if a == nil {
		return nil
	}
	cp := *a
	cp.FreeQuota = cloneKmoeQuota(a.FreeQuota)
	cp.VIPQuota = cloneKmoeQuota(a.VIPQuota)
	return &cp
}

func cloneKmoeConfig(cfg KmoeConfig) KmoeConfig {
	cp := cfg
	if len(cfg.Domains) > 0 {
		cp.Domains = append([]string(nil), cfg.Domains...)
	}
	if len(cfg.Cookies) > 0 {
		m := make(map[string]string, len(cfg.Cookies))
		for k, v := range cfg.Cookies {
			m[k] = v
		}
		cp.Cookies = m
	}
	cp.Account = cloneKmoeAccountInfo(cfg.Account)
	if cfg.Throttle != nil {
		t := *cfg.Throttle
		cp.Throttle = &t
	}
	if len(cfg.DownloadedVols) > 0 {
		m := make(map[string]string, len(cfg.DownloadedVols))
		for k, v := range cfg.DownloadedVols {
			m[k] = v
		}
		cp.DownloadedVols = m
	}
	cp.PreferFormat = normalizeKmoeFormat(cfg.PreferFormat)
	return cp
}

func loadKmoeConfig(root string) KmoeConfig {
	b, err := os.ReadFile(kmoeConfigFilePath(root))
	if err != nil {
		return KmoeConfig{PreferFormat: kmoeDefaultFormat}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return KmoeConfig{PreferFormat: kmoeDefaultFormat}
	}
	var cfg KmoeConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return KmoeConfig{PreferFormat: kmoeDefaultFormat}
	}
	if norm, err := normalizeKmoeDomains(cfg.Domains); err == nil {
		cfg.Domains = norm
	}
	if cfg.ActiveDomain != "" && !containsStringFold(cfg.Domains, cfg.ActiveDomain) {
		cfg.ActiveDomain = ""
	}
	cfg.PreferFormat = normalizeKmoeFormat(cfg.PreferFormat)
	return cfg
}

func saveKmoeConfig(root string, cfg KmoeConfig) error {
	p := kmoeConfigFilePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	cfg.PreferFormat = normalizeKmoeFormat(cfg.PreferFormat)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 Kmoe 配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 Kmoe 配置失败: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("设置 Kmoe 配置权限失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 Kmoe 配置失败: %w", err)
	}
	return nil
}

func buildKmoePublicStatus(cfg KmoeConfig, freeDiskBytes uint64) KmoePublicStatus {
	domains := append([]string(nil), cfg.Domains...)
	if domains == nil {
		domains = []string{}
	}
	loggedIn := len(cfg.Cookies) > 0
	var acctCopy *KmoeAccountInfo
	if loggedIn && cfg.Account != nil {
		acctCopy = cloneKmoeAccountInfo(cfg.Account)
		if !acctCopy.IsVIP {
			acctCopy.VIPQuota = nil
		}
	}
	var throttleUntil int64
	var throttleHost string
	if cfg.Throttle != nil && cfg.Throttle.Until > 0 {
		throttleUntil = cfg.Throttle.Until
		throttleHost = cfg.Throttle.Host
	}
	return KmoePublicStatus{
		Configured:    loggedIn && len(domains) > 0,
		LoggedIn:      loggedIn,
		Domains:       domains,
		ActiveDomain:  cfg.ActiveDomain,
		ProxyURL:      strings.TrimSpace(cfg.ProxyURL),
		HasProxy:      strings.TrimSpace(cfg.ProxyURL) != "",
		ShowCover:     cfg.ShowCover,
		PreferFormat:  normalizeKmoeFormat(cfg.PreferFormat),
		UseVIPLine:    cfg.UseVIPLine,
		AccountLabel:  cfg.AccountLabel,
		Account:       acctCopy,
		ThrottleUntil: throttleUntil,
		ThrottleHost:  throttleHost,
		FreeDiskBytes: freeDiskBytes,
	}
}

func normalizeKmoeDomains(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		norm, err := normalizeSingleZLibDomain(trimmed)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(norm)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, norm)
		if len(out) > maxKmoeDomains {
			return nil, fmt.Errorf("服务地址最多配置 %d 个", maxKmoeDomains)
		}
	}
	return out, nil
}

func orderedKmoeDomains(cfg KmoeConfig) []string {
	if len(cfg.Domains) == 0 {
		return nil
	}
	out := make([]string, 0, len(cfg.Domains))
	if cfg.ActiveDomain != "" && containsStringFold(cfg.Domains, cfg.ActiveDomain) {
		out = append(out, cfg.ActiveDomain)
	}
	for _, d := range cfg.Domains {
		if !containsStringFold(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func parseKmoeCookieInput(cookieText string) (map[string]string, error) {
	raw := strings.TrimSpace(cookieText)
	if raw == "" {
		return nil, errors.New("请输入 Kmoe Cookie 内容")
	}
	raw = strings.TrimPrefix(raw, "Cookie:")
	raw = strings.TrimPrefix(raw, "cookie:")

	cookies := make(map[string]string)
	if strings.Contains(raw, "\t") {
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Split(line, "\t")
			if len(fields) >= 7 {
				name := strings.TrimSpace(fields[5])
				val := strings.TrimSpace(fields[6])
				if name != "" && val != "" && val != "deleted" {
					cookies[name] = val
				}
			}
		}
	}

	if len(cookies) == 0 {
		normalized := strings.NewReplacer("\r\n", ";", "\n", ";", "\r", ";").Replace(raw)
		for _, part := range strings.Split(normalized, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			eq := strings.IndexByte(part, '=')
			if eq <= 0 {
				continue
			}
			name := strings.TrimSpace(part[:eq])
			val := strings.Trim(strings.TrimSpace(part[eq+1:]), `"'`)
			if name == "" || val == "" || val == "deleted" {
				continue
			}
			// Ignore standard cookie attribute names if a raw Set-Cookie header was pasted.
			switch strings.ToLower(name) {
			case "path", "domain", "expires", "max-age", "samesite", "secure", "httponly":
				continue
			}
			cookies[name] = val
		}
	}

	if len(cookies) == 0 {
		return nil, errors.New("未识别到有效的 Cookie 键值对，请检查输入内容")
	}
	return cookies, nil
}

func kmoeDownloadedVolKey(bookID, volID, format string) string {
	return strings.TrimSpace(bookID) + ":" + strings.TrimSpace(volID) + ":" + normalizeKmoeFormat(format)
}
