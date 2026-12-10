package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const maxZLibDomains = 3

type ZLibQuota struct {
	Used      int   `json:"used"`
	Limit     int   `json:"limit"`
	Remaining int   `json:"remaining"`
	Known     bool  `json:"known"`
	UpdatedAt int64 `json:"updatedAt,omitempty"`
}

type ZLibConfig struct {
	Domains      []string   `json:"domains,omitempty"`
	ActiveDomain string     `json:"activeDomain,omitempty"`
	ProxyURL     string     `json:"proxyUrl,omitempty"`
	ShowCover    bool       `json:"showCover,omitempty"`
	RemixUserID  string     `json:"remixUserId,omitempty"`
	RemixUserKey string     `json:"remixUserKey,omitempty"`
	AccountLabel    string            `json:"accountLabel,omitempty"`
	LastQuota       *ZLibQuota        `json:"lastQuota,omitempty"`
	DownloadedBooks map[string]string `json:"downloadedBooks,omitempty"`
}

type ZLibPublicStatus struct {
	Configured   bool       `json:"configured"`
	LoggedIn     bool       `json:"loggedIn"`
	Domains      []string   `json:"domains"`
	ActiveDomain string     `json:"activeDomain,omitempty"`
	ProxyURL     string     `json:"proxyUrl,omitempty"`
	HasProxy     bool       `json:"hasProxy"`
	ShowCover    bool       `json:"showCover"`
	AccountLabel string     `json:"accountLabel,omitempty"`
	Quota        *ZLibQuota `json:"quota,omitempty"`
}

func zlibConfigFilePath(root string) string {
	return filepath.Join(root, "legado-box", "zlib.json")
}

func cloneZLibConfig(cfg ZLibConfig) ZLibConfig {
	cp := cfg
	if len(cfg.Domains) > 0 {
		cp.Domains = append([]string(nil), cfg.Domains...)
	}
	if cfg.LastQuota != nil {
		q := *cfg.LastQuota
		cp.LastQuota = &q
	}
	if len(cfg.DownloadedBooks) > 0 {
		m := make(map[string]string, len(cfg.DownloadedBooks))
		for k, v := range cfg.DownloadedBooks {
			m[k] = v
		}
		cp.DownloadedBooks = m
	}
	return cp
}

func loadZLibConfig(root string) ZLibConfig {
	b, err := os.ReadFile(zlibConfigFilePath(root))
	if err != nil {
		return ZLibConfig{}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ZLibConfig{}
	}
	var cfg ZLibConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return ZLibConfig{}
	}
	if norm, err := normalizeZLibDomains(cfg.Domains); err == nil {
		cfg.Domains = norm
	}
	if cfg.ActiveDomain != "" && !containsStringFold(cfg.Domains, cfg.ActiveDomain) {
		cfg.ActiveDomain = ""
	}
	return cfg
}

func saveZLibConfig(root string, cfg ZLibConfig) error {
	p := zlibConfigFilePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 Z-Library 配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 Z-Library 配置失败: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("设置 Z-Library 配置权限失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 Z-Library 配置失败: %w", err)
	}
	return nil
}

func buildZLibPublicStatus(cfg ZLibConfig) ZLibPublicStatus {
	domains := append([]string(nil), cfg.Domains...)
	if domains == nil {
		domains = []string{}
	}
	loggedIn := strings.TrimSpace(cfg.RemixUserID) != "" && strings.TrimSpace(cfg.RemixUserKey) != ""
	var quotaCopy *ZLibQuota
	if loggedIn && cfg.LastQuota != nil {
		q := *cfg.LastQuota
		quotaCopy = &q
	}
	return ZLibPublicStatus{
		Configured:   loggedIn && len(domains) > 0,
		LoggedIn:     loggedIn,
		Domains:      domains,
		ActiveDomain: cfg.ActiveDomain,
		ProxyURL:     strings.TrimSpace(cfg.ProxyURL),
		HasProxy:     strings.TrimSpace(cfg.ProxyURL) != "",
		ShowCover:    cfg.ShowCover,
		AccountLabel: cfg.AccountLabel,
		Quota:        quotaCopy,
	}
}

func normalizeSingleZLibDomain(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("服务地址不能为空")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	u, err := url.ParseRequestURI(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("服务地址须为有效的 https:// 域名（%s）", trimmed)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("服务地址仅填写协议与域名，不要包含路径或参数（%s）", trimmed)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return "", fmt.Errorf("服务地址域名无效（%s）", trimmed)
	}
	port := u.Port()
	if port != "" {
		return "https://" + host + ":" + port, nil
	}
	return "https://" + host, nil
}

func normalizeZLibDomains(raw []string) ([]string, error) {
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
		if len(out) > maxZLibDomains {
			return nil, fmt.Errorf("服务地址最多配置 %d 个", maxZLibDomains)
		}
	}
	return out, nil
}

func validateZLibProxyURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", errors.New("代理地址格式无效，示例：http://192.168.1.10:7890")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return trimmed, nil
	default:
		return "", errors.New("代理仅支持 http / https / socks5 协议")
	}
}

func parseZLibCookieInput(cookieText, explicitID, explicitKey string) (string, string, error) {
	id := strings.TrimSpace(explicitID)
	key := strings.TrimSpace(explicitKey)
	if id != "" && key != "" {
		return id, key, nil
	}

	raw := strings.TrimSpace(cookieText)
	if raw == "" {
		return "", "", errors.New("请输入包含 remix_userid 和 remix_userkey 的 Cookie")
	}
	raw = strings.TrimPrefix(raw, "Cookie:")
	raw = strings.TrimPrefix(raw, "cookie:")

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
				if name == "remix_userid" && val != "" {
					id = val
				} else if (name == "remix_userkey" || name == "remix_user_key") && val != "" {
					key = val
				}
			}
		}
	}

	if id == "" || key == "" {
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
			switch name {
			case "remix_userid":
				if val != "" {
					id = val
				}
			case "remix_userkey", "remix_user_key":
				if val != "" {
					key = val
				}
			}
		}
	}

	if id == "" || key == "" {
		return "", "", errors.New("未识别到 remix_userid 或 remix_userkey，请检查 Cookie 内容")
	}
	return id, key, nil
}

func maskZLibAccount(email, name, userID string) string {
	em := strings.TrimSpace(email)
	if at := strings.IndexByte(em, '@'); at > 0 && at < len(em)-1 {
		local := em[:at]
		domain := em[at:]
		prefix := local[:1]
		if len([]rune(local)) > 0 {
			runes := []rune(local)
			prefix = string(runes[0])
		}
		return prefix + "***" + domain
	}
	nm := strings.TrimSpace(name)
	if nm != "" {
		runes := []rune(nm)
		if len(runes) <= 2 {
			return string(runes[0]) + "***"
		}
		return string(runes[:2]) + "***"
	}
	uid := strings.TrimSpace(userID)
	if uid != "" {
		if len(uid) > 4 {
			return "ID " + uid[:2] + "***" + uid[len(uid)-2:]
		}
		return "ID " + uid
	}
	return "已登录"
}

func orderedZLibDomains(cfg ZLibConfig) []string {
	if len(cfg.Domains) == 0 {
		return nil
	}
	out := make([]string, 0, len(cfg.Domains))
	active := strings.TrimSpace(cfg.ActiveDomain)
	if active != "" && containsStringFold(cfg.Domains, active) {
		for _, d := range cfg.Domains {
			if strings.EqualFold(d, active) {
				out = append(out, d)
				break
			}
		}
	}
	for _, d := range cfg.Domains {
		if !containsStringFold(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func containsStringFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}
