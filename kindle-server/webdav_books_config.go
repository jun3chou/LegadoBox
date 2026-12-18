package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const maxWebDavBookSources = 10

type WebDavBookSource struct {
	// A reference pins the approved server and account, never their credentials.
	DeviceRevision     string `json:"deviceRevision,omitempty"`
	ID                 string `json:"id"`
	Name               string `json:"name"`
	URL                string `json:"url,omitempty"`
	Username           string `json:"username,omitempty"`
	Password           string `json:"password,omitempty"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify,omitempty"`
	ProxyURL           string `json:"proxyUrl,omitempty"`
}

type WebDavBooksConfig struct {
	InboxNames      map[string]string  `json:"inboxNames,omitempty"`
	ActiveID        string             `json:"activeId,omitempty"`
	Sources         []WebDavBookSource `json:"sources,omitempty"`
	DownloadedBooks map[string]string  `json:"downloadedBooks,omitempty"`
}

type WebDavBookSourcePublic struct {
	UseDevice          bool   `json:"useDevice,omitempty"`
	Revision           string `json:"revision"`
	ID                 string `json:"id"`
	Name               string `json:"name"`
	URL                string `json:"url"`
	HostHint           string `json:"hostHint"`
	Username           string `json:"username,omitempty"`
	HasPassword        bool   `json:"hasPassword"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify,omitempty"`
	ProxyURL           string `json:"proxyUrl,omitempty"`
}

type WebDavBooksPublicStatus struct {
	Configured bool                     `json:"configured"`
	ActiveID   string                   `json:"activeId,omitempty"`
	Sources    []WebDavBookSourcePublic `json:"sources"`
}

func webdavBooksConfigFilePath(root string) string {
	return filepath.Join(root, "legado-box", "webdav-books.json")
}

func newWebDavBookSourceID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "wd_" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("wd_%d", os.Getpid())
}

func cloneWebDavBooksConfig(cfg WebDavBooksConfig) WebDavBooksConfig {
	cp := cfg
	if len(cfg.Sources) > 0 {
		cp.Sources = append([]WebDavBookSource(nil), cfg.Sources...)
	}
	cp.DownloadedBooks = maps.Clone(cfg.DownloadedBooks)
	cp.InboxNames = maps.Clone(cfg.InboxNames)
	return cp
}

func normalizeWebDavBookURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("请填写 WebDAV 地址")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("WebDAV 地址格式无效")
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", errors.New("WebDAV 地址仅支持 http 或 https")
	}
	if u.User != nil {
		return "", errors.New("请将账号和密码填入独立输入框")
	}
	if strings.TrimSpace(u.Hostname()) == "" {
		return "", errors.New("WebDAV 地址缺少主机名")
	}
	u.Scheme = scheme
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func validateWebDavProxyURL(raw string) (string, error) {
	proxy, err := validateZLibProxyURL(raw)
	if err != nil || proxy == "" {
		return proxy, err
	}
	u, err := url.Parse(proxy)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("代理地址请勿包含账号、密码或查询参数")
	}
	return proxy, nil
}

// The root and account identify a directory listing. Do not include the password.
func (s WebDavBookSource) revision() string {
	if s.DeviceRevision != "" {
		return s.DeviceRevision
	}
	return stableBookHash12(s.URL, s.Username)
}

func (cfg *WebDavBooksConfig) forgetDownloads(id string) {
	for key := range cfg.DownloadedBooks {
		if strings.HasPrefix(key, id+":") {
			delete(cfg.DownloadedBooks, key)
			delete(cfg.InboxNames, key)
		}
	}
}

func formatWebDavHostHint(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return strings.TrimSpace(rawURL)
	}
	p := strings.TrimRight(u.Path, "/")
	if p == "" {
		return u.Host
	}
	return u.Host + p
}

func loadWebDavBooksConfig(root string) WebDavBooksConfig {
	b, err := os.ReadFile(webdavBooksConfigFilePath(root))
	if err != nil {
		return WebDavBooksConfig{}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return WebDavBooksConfig{}
	}
	var cfg WebDavBooksConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return WebDavBooksConfig{}
	}
	validSources := make([]WebDavBookSource, 0, len(cfg.Sources))
	seen := make(map[string]bool, len(cfg.Sources))
	for _, s := range cfg.Sources {
		s.ID = strings.TrimSpace(s.ID)
		if s.ID == "" {
			s.ID = newWebDavBookSourceID()
		}
		if seen[s.ID] {
			continue
		}
		if s.DeviceRevision != "" {
			seen[s.ID] = true
			validSources = append(validSources, s.referenceOnly())
			if len(validSources) >= maxWebDavBookSources {
				break
			}
			continue
		}
		// Older configurations could store credentials inside the URL.
		if u, err := url.Parse(s.URL); err == nil && u.User != nil {
			if s.Username == "" && s.Password == "" {
				s.Username = u.User.Username()
				s.Password, _ = u.User.Password()
			}
			u.User = nil
			s.URL = u.String()
		}
		normURL, err := normalizeWebDavBookURL(s.URL)
		if err != nil {
			continue
		}
		s.URL = normURL
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			s.Name = formatWebDavHostHint(normURL)
		}
		s.Username = strings.TrimSpace(s.Username)
		if p, err := validateZLibProxyURL(s.ProxyURL); err == nil {
			s.ProxyURL = p
		} else {
			s.ProxyURL = ""
		}
		seen[s.ID] = true
		validSources = append(validSources, s)
		if len(validSources) >= maxWebDavBookSources {
			break
		}
	}
	cfg.Sources = validSources
	if cfg.ActiveID != "" {
		found := false
		for _, s := range cfg.Sources {
			if s.ID == cfg.ActiveID {
				found = true
				break
			}
		}
		if !found {
			cfg.ActiveID = ""
		}
	}
	if cfg.ActiveID == "" && len(cfg.Sources) > 0 {
		cfg.ActiveID = cfg.Sources[0].ID
	}
	return cfg
}

// Never serialize or return a resolved device account, even during a download.
func (s WebDavBookSource) referenceOnly() WebDavBookSource {
	if s.DeviceRevision == "" {
		return s
	}
	return WebDavBookSource{ID: s.ID, Name: s.Name, DeviceRevision: s.DeviceRevision}
}

func saveWebDavBooksConfig(root string, cfg WebDavBooksConfig) error {
	cfg.Sources = append([]WebDavBookSource(nil), cfg.Sources...)
	for i, src := range cfg.Sources {
		cfg.Sources[i] = src.referenceOnly()
	}
	p := webdavBooksConfigFilePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 WebDAV 书库配置失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 WebDAV 书库配置失败: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("设置 WebDAV 书库配置权限失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存 WebDAV 书库配置失败: %w", err)
	}
	return nil
}

func buildWebDavBooksPublicStatus(cfg WebDavBooksConfig) WebDavBooksPublicStatus {
	sources := make([]WebDavBookSourcePublic, 0, len(cfg.Sources))
	for _, s := range cfg.Sources {
		s = s.referenceOnly()
		safeURL, _ := normalizeWebDavBookURL(s.URL)
		safeProxy, _ := validateWebDavProxyURL(s.ProxyURL)
		sources = append(sources, WebDavBookSourcePublic{
			UseDevice:          s.DeviceRevision != "",
			Revision:           s.revision(),
			ID:                 s.ID,
			Name:               s.Name,
			URL:                safeURL,
			HostHint:           formatWebDavHostHint(safeURL),
			Username:           s.Username,
			HasPassword:        s.Password != "",
			InsecureSkipVerify: s.InsecureSkipVerify,
			ProxyURL:           safeProxy,
		})
	}
	activeID := cfg.ActiveID
	if activeID == "" && len(sources) > 0 {
		activeID = sources[0].ID
	}
	return WebDavBooksPublicStatus{
		Configured: len(sources) > 0,
		ActiveID:   activeID,
		Sources:    sources,
	}
}

func findWebDavBookSource(cfg WebDavBooksConfig, id string) (WebDavBookSource, bool) {
	id = strings.TrimSpace(id)
	for _, s := range cfg.Sources {
		if s.ID == id {
			return s, true
		}
	}
	return WebDavBookSource{}, false
}
