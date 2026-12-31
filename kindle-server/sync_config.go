package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// KnownPeer persists discovered or manually added Kindle peers in config.json.
type KnownPeer struct {
	DeviceID       string `json:"deviceId"`
	DeviceAlias    string `json:"deviceAlias,omitempty"`
	DeviceName     string `json:"deviceName,omitempty"`
	Model          string `json:"model,omitempty"`
	ModelCode      string `json:"modelCode,omitempty"`
	ModelFamily    string `json:"modelFamily,omitempty"`
	SerialTail     string `json:"serialTail,omitempty"`
	MdnsHost       string `json:"mdnsHost,omitempty"`
	IP             string `json:"ip"`
	Port           int    `json:"port"`
	RequirePin     bool   `json:"requirePin,omitempty"`
	PeerToken      string `json:"peerToken,omitempty"`
	PreviousIP     string `json:"previousIp,omitempty"`
	PreviousPort   int    `json:"previousPort,omitempty"`
	Manual         bool   `json:"manual,omitempty"`
	LastSeenUnix   int64  `json:"lastSeenUnix,omitempty"`
	LastSyncUnix   int64  `json:"lastSyncUnix,omitempty"`
	LastSyncStatus string `json:"lastSyncStatus,omitempty"`
}

// SavedWebDavSnapshot backs up the user's external WebDAV config before LAN sync takes over.
type SavedWebDavSnapshot struct {
	URL       string `json:"url"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	AutoSync  bool   `json:"autoSync"`
	AllowHttp bool   `json:"allowHttp"`
}

// ReceiptAutoConfig persists Kindle-side automatic reading receipt wallpaper settings and state.
type ReceiptAutoConfig struct {
	Enabled          bool               `json:"enabled"`
	Style            string             `json:"style,omitempty"`
	TemplateVersion  int                `json:"templateVersion,omitempty"`
	ShowNote         *bool              `json:"showNote,omitempty"`
	ShowEstRemain    *bool              `json:"showEstRemain,omitempty"`
	LeftMetric       string             `json:"leftMetric,omitempty"`
	RightMetric      string             `json:"rightMetric,omitempty"`
	BillPeriod       string             `json:"billPeriod,omitempty"`
	BillLimit        int                `json:"billLimit,omitempty"`
	BillShowExcerpt  *bool              `json:"billShowExcerpt,omitempty"`
	BillShowProgress *bool              `json:"billShowProgress,omitempty"`
	CalWeekStart     string             `json:"calWeekStart,omitempty"`
	CalShowDailyMin  *bool              `json:"calShowDailyMin,omitempty"`
	CalMaxBars       int                `json:"calMaxBars,omitempty"`
	PulseRange         string             `json:"pulseRange,omitempty"`
	PulseShowTodayWeek *bool              `json:"pulseShowTodayWeek,omitempty"`
	PulseShowCurrent   *bool              `json:"pulseShowCurrent,omitempty"`
	PulseShowTop       *bool              `json:"pulseShowTop,omitempty"`
	PulseTopMode       string             `json:"pulseTopMode,omitempty"`
	CooldownSec      int                `json:"cooldownSec,omitempty"`
	PrevRunMode      string             `json:"prevRunMode,omitempty"`
	PrevWallpaper    *WallpaperSettings `json:"prevWallpaper,omitempty"`
	TemplateWidth    int                `json:"templateWidth,omitempty"`
	TemplateHeight   int                `json:"templateHeight,omitempty"`
	TemplateFont     string             `json:"templateFont,omitempty"`
	LastRenderedAt   int64              `json:"lastRenderedAt,omitempty"`
	LastRenderedBook string             `json:"lastRenderedBook,omitempty"`
	LastRenderedDate string             `json:"lastRenderedDate,omitempty"`
	LastSignature    string             `json:"lastSignature,omitempty"`
	LastNoteQuote    string             `json:"lastNoteQuote,omitempty"`
	LastNoteText     string             `json:"lastNoteText,omitempty"`
	LastError        string             `json:"lastError,omitempty"`
}

// CalendarAutoConfig persists Kindle-side automatic daily calendar wallpaper settings and state.
type CalendarAutoConfig struct {
	Enabled        bool               `json:"enabled"`
	PrevRunMode    string             `json:"prevRunMode,omitempty"`
	PrevWallpaper  *WallpaperSettings `json:"prevWallpaper,omitempty"`
	LastRenderedAt int64              `json:"lastRenderedAt,omitempty"`
	LastDate       string             `json:"lastDate,omitempty"`
	LastQuoteHash  string             `json:"lastQuoteHash,omitempty"`
	LastBookName   string             `json:"lastBookName,omitempty"`
	LastYiJi       string             `json:"lastYiJi,omitempty"`
	LastError      string             `json:"lastError,omitempty"`
}

// SystemScreensaverConfig persists Kindle-side system lockscreen wallpaper sync settings and state.
type SystemScreensaverConfig struct {
	Enabled       bool   `json:"enabled"`
	LastSyncedAt  int64  `json:"lastSyncedAt,omitempty"`
	LastSyncedTip string `json:"lastSyncedTip,omitempty"`
}

// TrustedClient persists an authenticated client binding in config.json.
type TrustedClient struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ClientKey    string `json:"clientKey,omitempty"`
	TokenHash    string `json:"tokenHash"`
	CreatedUnix  int64  `json:"createdUnix"`
	LastSeenUnix int64  `json:"lastSeenUnix"`
}

// TrustedClientView is the sanitized client entry returned by security settings APIs.
type TrustedClientView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CreatedUnix  int64  `json:"createdUnix"`
	LastSeenUnix int64  `json:"lastSeenUnix"`
	Current      bool   `json:"current,omitempty"`
}

// MedalState persists claimed medal baselines and the engraved card nickname in config.json.
type MedalState struct {
	Version   int            `json:"v,omitempty"`
	LastToday string         `json:"lastToday,omitempty"`
	Seen      map[string]int `json:"seen,omitempty"`
	Nickname  *string        `json:"nickname,omitempty"`
}

// BoxConfig is the unified configuration persisted in <root>/legado-box/config.json.
type BoxConfig struct {
	PageTapOnly            bool                     `json:"pageTapOnly,omitempty"`
	BLETurnEnabled         bool                     `json:"bleTurnEnabled,omitempty"`
	ButtonMapperConfigPath string                   `json:"buttonMapperConfigPath,omitempty"`
	RequirePin             *bool                    `json:"requirePin,omitempty"`
	RunMode                string                   `json:"runMode,omitempty"`
	LanSyncEnabled         bool                     `json:"lanSyncEnabled,omitempty"`
	AutoStartWithLegado    bool                     `json:"autoStartWithLegado,omitempty"`
	DeviceID               string                   `json:"deviceId,omitempty"`
	DeviceAlias            string                   `json:"deviceAlias,omitempty"`
	SavedExternalWebDav    *SavedWebDavSnapshot     `json:"savedExternalWebDav,omitempty"`
	TrustedPeers           map[string]string        `json:"trustedPeers,omitempty"`
	KnownPeers             []KnownPeer              `json:"knownPeers,omitempty"`
	TrustedClients         []TrustedClient          `json:"trustedClients,omitempty"`
	ReceiptAuto            *ReceiptAutoConfig       `json:"receiptAuto,omitempty"`
	CalendarAuto           *CalendarAutoConfig      `json:"calendarAuto,omitempty"`
	SystemScreensaver      *SystemScreensaverConfig `json:"systemScreensaver,omitempty"`
	Medals                 *MedalState              `json:"medals,omitempty"`
}

var (
	deviceSerialFn     = platformDeviceSerial
	nativeDeviceNameFn = platformNativeDeviceName
)

func boolPtr(v bool) *bool {
	return &v
}

func cloneBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneBoxConfig(cfg BoxConfig) BoxConfig {
	cp := cfg
	cp.RequirePin = cloneBoolPtr(cfg.RequirePin)
	if cfg.SavedExternalWebDav != nil {
		snap := *cfg.SavedExternalWebDav
		cp.SavedExternalWebDav = &snap
	}
	if len(cfg.TrustedPeers) > 0 {
		cp.TrustedPeers = make(map[string]string, len(cfg.TrustedPeers))
		for k, v := range cfg.TrustedPeers {
			cp.TrustedPeers[k] = v
		}
	}
	if len(cfg.KnownPeers) > 0 {
		cp.KnownPeers = append([]KnownPeer(nil), cfg.KnownPeers...)
	}
	if len(cfg.TrustedClients) > 0 {
		cp.TrustedClients = append([]TrustedClient(nil), cfg.TrustedClients...)
	}
	if cfg.ReceiptAuto != nil {
		ra := *cfg.ReceiptAuto
		ra.ShowNote = cloneBoolPtr(cfg.ReceiptAuto.ShowNote)
		ra.ShowEstRemain = cloneBoolPtr(cfg.ReceiptAuto.ShowEstRemain)
		ra.BillShowExcerpt = cloneBoolPtr(cfg.ReceiptAuto.BillShowExcerpt)
		ra.BillShowProgress = cloneBoolPtr(cfg.ReceiptAuto.BillShowProgress)
		ra.CalShowDailyMin = cloneBoolPtr(cfg.ReceiptAuto.CalShowDailyMin)
		ra.PulseShowTodayWeek = cloneBoolPtr(cfg.ReceiptAuto.PulseShowTodayWeek)
		ra.PulseShowCurrent = cloneBoolPtr(cfg.ReceiptAuto.PulseShowCurrent)
		ra.PulseShowTop = cloneBoolPtr(cfg.ReceiptAuto.PulseShowTop)
		if cfg.ReceiptAuto.PrevWallpaper != nil {
			wp := *cfg.ReceiptAuto.PrevWallpaper
			ra.PrevWallpaper = &wp
		}
		cp.ReceiptAuto = &ra
	}
	if cfg.CalendarAuto != nil {
		ca := *cfg.CalendarAuto
		if cfg.CalendarAuto.PrevWallpaper != nil {
			wp := *cfg.CalendarAuto.PrevWallpaper
			ca.PrevWallpaper = &wp
		}
		cp.CalendarAuto = &ca
	}
	if cfg.SystemScreensaver != nil {
		ss := *cfg.SystemScreensaver
		cp.SystemScreensaver = &ss
	}
	cp.Medals = cloneMedalState(cfg.Medals)
	return cp
}

func loadBoxConfig(root string) BoxConfig {
	b, err := os.ReadFile(configFilePath(root))
	if err != nil {
		return BoxConfig{}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return BoxConfig{}
	}
	var cfg BoxConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return BoxConfig{}
	}
	return cfg
}

func saveBoxConfig(root string, cfg BoxConfig) error {
	p := configFilePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置文件失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存配置文件失败: %w", err)
	}
	return nil
}

func generatePeerToken() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("lb-peer-%d", time.Now().UnixNano())))
		return hex.EncodeToString(sum[:16])
	}
	return hex.EncodeToString(buf[:])
}

func deviceSerialTail(serial, deviceID string) string {
	pickTail := func(s string) string {
		var clean []byte
		for i := 0; i < len(s); i++ {
			c := s[i]
			if (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
				if c >= 'a' && c <= 'z' {
					c -= 'a' - 'A'
				}
				clean = append(clean, c)
			}
		}
		if len(clean) >= 4 {
			return string(clean[len(clean)-4:])
		}
		return string(clean)
	}
	if t := pickTail(serial); t != "" {
		return t
	}
	return pickTail(deviceID)
}

func generateDeviceID(serial string) string {
	if s := strings.TrimSpace(serial); s != "" {
		sum := sha256.Sum256([]byte("legadobox-v1:" + s))
		return "kl-" + hex.EncodeToString(sum[:])[:12]
	}
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("legadobox-rand-%d", time.Now().UnixNano())))
		return "kl-" + hex.EncodeToString(sum[:])[:12]
	}
	return "kl-" + hex.EncodeToString(buf[:])
}

func ensureBoxIdentity(root string) (BoxConfig, string, error) {
	cfg := loadBoxConfig(root)
	serial := strings.TrimSpace(deviceSerialFn())
	oldID := strings.TrimSpace(cfg.DeviceID)
	dirty := false

	if serial != "" {
		expected := generateDeviceID(serial)
		if oldID != expected {
			if oldID != "" {
				log.Printf("[sync] 检测到本机 deviceId(%s) 与当前硬件序列号不匹配，已自动修正为 %s (尾号 %s)", oldID, expected, deviceSerialTail(serial, expected))
			}
			cfg.DeviceID = expected
			dirty = true
		}
	} else if oldID == "" {
		cfg.DeviceID = generateDeviceID("")
		dirty = true
	}

	if cfg.DeviceID != "" {
		if len(cfg.KnownPeers) > 0 {
			kept := make([]KnownPeer, 0, len(cfg.KnownPeers))
			for _, p := range cfg.KnownPeers {
				if strings.TrimSpace(p.DeviceID) == cfg.DeviceID {
					dirty = true
					continue
				}
				kept = append(kept, p)
			}
			if len(kept) != len(cfg.KnownPeers) {
				cfg.KnownPeers = kept
			}
		}
		if _, ok := cfg.TrustedPeers[cfg.DeviceID]; ok {
			delete(cfg.TrustedPeers, cfg.DeviceID)
			dirty = true
		}
	}

	tail := deviceSerialTail(serial, cfg.DeviceID)
	if dirty {
		if err := saveBoxConfig(root, cfg); err != nil {
			return cfg, tail, err
		}
	}
	if oldID != "" && oldID != cfg.DeviceID {
		migrateSelfReadingLedgerDeviceID(root, oldID, cfg.DeviceID, tail)
	}
	return cfg, tail, nil
}

func (a *App) initSyncState() {
	cfg, tail, _ := ensureBoxIdentity(a.root)
	a.configMu.Lock()
	a.boxCfg = cfg
	a.serialTail = tail
	a.configMu.Unlock()

	a.webdavMu.Lock()
	if a.webdavETagCache == nil {
		a.webdavETagCache = make(map[string]webdavETagEntry)
	}
	a.webdavMu.Unlock()

	_ = a.IngestLocalReadingTime()
}

func (a *App) getBoxConfig() BoxConfig {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return cloneBoxConfig(a.boxCfg)
}

func (a *App) isLanSyncEnabled() bool {
	return a.getBoxConfig().LanSyncEnabled
}

func (a *App) updateBoxConfig(fn func(*BoxConfig) error) (BoxConfig, error) {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	next := cloneBoxConfig(a.boxCfg)
	if err := fn(&next); err != nil {
		return BoxConfig{}, err
	}
	if err := saveBoxConfig(a.root, next); err != nil {
		return BoxConfig{}, err
	}
	a.boxCfg = next
	return cloneBoxConfig(next), nil
}

func cloneMedalState(src *MedalState) *MedalState {
	if src == nil {
		return nil
	}
	cp := &MedalState{
		Version:   src.Version,
		LastToday: src.LastToday,
	}
	if len(src.Seen) > 0 {
		cp.Seen = make(map[string]int, len(src.Seen))
		for k, v := range src.Seen {
			cp.Seen[k] = v
		}
	}
	if src.Nickname != nil {
		nick := *src.Nickname
		cp.Nickname = &nick
	}
	return cp
}

func medalStateEqual(a, b *MedalState) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Version != b.Version || a.LastToday != b.LastToday {
		return false
	}
	if (a.Nickname == nil) != (b.Nickname == nil) {
		return false
	}
	if a.Nickname != nil && *a.Nickname != *b.Nickname {
		return false
	}
	if len(a.Seen) != len(b.Seen) {
		return false
	}
	for k, v := range a.Seen {
		if bv, ok := b.Seen[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func applyMedalStateMerge(cur *MedalState, in MedalState) (*MedalState, bool) {
	next := cloneMedalState(cur)
	if next == nil {
		next = &MedalState{}
	}
	day := strings.TrimSpace(in.LastToday)
	if len(day) == 10 {
		if _, err := time.Parse("2006-01-02", day); err == nil {
			if next.LastToday == "" || day > next.LastToday {
				next.LastToday = day
			}
		}
	}
	if len(in.Seen) > 0 {
		if next.Seen == nil {
			next.Seen = make(map[string]int, len(in.Seen))
		}
		for rawKey, lvl := range in.Seen {
			key := strings.TrimSpace(rawKey)
			if key == "" || len(key) > 64 || lvl <= 0 {
				continue
			}
			if lvl > 10 {
				lvl = 10
			}
			prev, exists := next.Seen[key]
			if !exists && len(next.Seen) >= 512 {
				continue
			}
			if lvl > prev {
				next.Seen[key] = lvl
			}
		}
		if len(next.Seen) == 0 {
			next.Seen = nil
		}
	}
	if in.Nickname != nil {
		nick := strings.TrimSpace(*in.Nickname)
		runes := []rune(nick)
		if len(runes) > 12 {
			nick = strings.TrimSpace(string(runes[:12]))
		}
		next.Nickname = &nick
	}
	if next.LastToday == "" && len(next.Seen) == 0 && next.Nickname == nil {
		return cloneMedalState(cur), false
	}
	next.Version = 1
	if medalStateEqual(cur, next) {
		return cloneMedalState(cur), false
	}
	return next, true
}

func (a *App) getMedalState() *MedalState {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return cloneMedalState(a.boxCfg.Medals)
}

func (a *App) mergeMedalState(in MedalState) (*MedalState, error) {
	a.configMu.Lock()
	_, changed := applyMedalStateMerge(a.boxCfg.Medals, in)
	current := cloneMedalState(a.boxCfg.Medals)
	a.configMu.Unlock()
	if !changed {
		return current, nil
	}
	updated, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		if next, ok := applyMedalStateMerge(cfg.Medals, in); ok {
			cfg.Medals = next
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cloneMedalState(updated.Medals), nil
}

func (a *App) getDeviceID() string {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return a.boxCfg.DeviceID
}

func (a *App) getSerialTail() string {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return a.serialTail
}

func (a *App) getDeviceAlias() string {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return strings.TrimSpace(a.boxCfg.DeviceAlias)
}

func unescapeJavaProperties(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			if i+4 < len(s) {
				if v1, err := strconv.ParseUint(s[i+1:i+5], 16, 16); err == nil {
					r1 := rune(v1)
					i += 4
					if utf16.IsSurrogate(r1) && r1 >= 0xD800 && r1 <= 0xDBFF && i+6 < len(s) && s[i+1] == '\\' && s[i+2] == 'u' {
						if v2, err2 := strconv.ParseUint(s[i+3:i+7], 16, 16); err2 == nil && v2 >= 0xDC00 && v2 <= 0xDFFF {
							b.WriteRune(utf16.DecodeRune(r1, rune(v2)))
							i += 6
							continue
						}
					}
					b.WriteRune(r1)
					continue
				}
			}
			b.WriteByte('u')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func hasOddTrailingBackslashes(s string) bool {
	cnt := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		cnt++
	}
	return cnt%2 == 1
}

func trimPropValueCap(v string) string {
	v = cleanShelfText(v)
	if v == "" {
		return ""
	}
	if runes := []rune(v); len(runes) > 64 {
		return strings.TrimSpace(string(runes[:64]))
	}
	return v
}

func parseKindleReginfoDeviceName(raw []byte) string {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ""
	}
	text := string(trimmed)
	lowText := strings.ToLower(text)

	// Legacy XML reginfo fallback.
	for _, tag := range []string{"user_device_name", "devicename", "device_name"} {
		openTok := "<" + tag + ">"
		closeTok := "</" + tag + ">"
		if start := strings.Index(lowText, openTok); start >= 0 {
			valStart := start + len(openTok)
			if relEnd := strings.Index(lowText[valStart:], closeTok); relEnd >= 0 {
				val := html.UnescapeString(text[valStart : valStart+relEnd])
				if cleaned := trimPropValueCap(val); cleaned != "" {
					return cleaned
				}
			}
		}
	}

	// Standard Java .properties logical line parsing.
	rawLines := strings.Split(text, "\n")
	logicalLines := make([]string, 0, len(rawLines))
	var cur strings.Builder
	continuing := false
	for _, rl := range rawLines {
		line := strings.TrimSuffix(rl, "\r")
		if continuing {
			line = strings.TrimLeft(line, " \t\f")
		} else {
			trimmedLine := strings.TrimLeft(line, " \t\f")
			if trimmedLine == "" || trimmedLine[0] == '#' || trimmedLine[0] == '!' {
				continue
			}
			line = trimmedLine
		}
		if hasOddTrailingBackslashes(line) {
			cur.WriteString(line[:len(line)-1])
			continuing = true
			continue
		}
		cur.WriteString(line)
		logicalLines = append(logicalLines, cur.String())
		cur.Reset()
		continuing = false
	}
	if continuing && cur.Len() > 0 {
		logicalLines = append(logicalLines, cur.String())
	}

	var candDeviceName, candUserDeviceName, candSnakeDeviceName string
	for _, line := range logicalLines {
		if line == "" {
			continue
		}
		keyEnd := len(line)
		valStart := len(line)
		hasEsc := false
		for i := 0; i < len(line); i++ {
			if hasEsc {
				hasEsc = false
				continue
			}
			c := line[i]
			if c == '\\' {
				hasEsc = true
				continue
			}
			if c == '=' || c == ':' {
				keyEnd = i
				valStart = i + 1
				break
			}
			if c == ' ' || c == '\t' || c == '\f' {
				keyEnd = i
				j := i + 1
				for j < len(line) && (line[j] == ' ' || line[j] == '\t' || line[j] == '\f') {
					j++
				}
				if j < len(line) && (line[j] == '=' || line[j] == ':') {
					j++
				}
				valStart = j
				break
			}
		}
		key := strings.ToLower(strings.TrimSpace(unescapeJavaProperties(line[:keyEnd])))
		if valStart > len(line) {
			valStart = len(line)
		}
		rawVal := strings.TrimLeft(line[valStart:], " \t\f")
		switch key {
		case "devicename":
			if candDeviceName == "" {
				candDeviceName = trimPropValueCap(unescapeJavaProperties(rawVal))
			}
		case "user_device_name":
			if candUserDeviceName == "" {
				candUserDeviceName = trimPropValueCap(unescapeJavaProperties(rawVal))
			}
		case "device_name":
			if candSnakeDeviceName == "" {
				candSnakeDeviceName = trimPropValueCap(unescapeJavaProperties(rawVal))
			}
		}
	}
	if candDeviceName != "" {
		return candDeviceName
	}
	if candUserDeviceName != "" {
		return candUserDeviceName
	}
	return candSnakeDeviceName
}

func (a *App) displayDeviceName() string {
	a.configMu.Lock()
	alias := strings.TrimSpace(a.boxCfg.DeviceAlias)
	tail := a.serialTail
	a.configMu.Unlock()

	if alias != "" {
		return alias
	}
	if native := cleanShelfText(nativeDeviceNameFn()); native != "" {
		return native
	}
	tel := platformTelemetry()
	base := strings.TrimSpace(tel.ModelCode)
	if base == "" {
		base = strings.TrimSpace(tel.Model)
	}
	if base == "" {
		base = strings.TrimSpace(a.deviceName)
	}
	if base == "" {
		base = "Kindle"
	}
	if tail != "" {
		return base + " · " + tail
	}
	return base
}

func (a *App) issueTrustedPeerToken(peerDeviceID string) (string, error) {
	peerDeviceID = strings.TrimSpace(peerDeviceID)
	if peerDeviceID == "" {
		peerDeviceID = "peer-" + generatePeerToken()[:8]
	}
	tok := generatePeerToken()
	_, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		if cfg.TrustedPeers == nil {
			cfg.TrustedPeers = make(map[string]string)
		}
		if existing := strings.TrimSpace(cfg.TrustedPeers[peerDeviceID]); existing != "" {
			tok = existing
			return nil
		}
		cfg.TrustedPeers[peerDeviceID] = tok
		return nil
	})
	if err != nil {
		return "", err
	}
	return tok, nil
}

func (a *App) trustedPeerIDForToken(tok string) string {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return ""
	}
	a.configMu.Lock()
	defer a.configMu.Unlock()
	for id, expected := range a.boxCfg.TrustedPeers {
		if expected != "" && len(tok) == len(expected) && subtle.ConstantTimeCompare([]byte(tok), []byte(expected)) == 1 {
			return id
		}
	}
	return ""
}

func (a *App) isValidTrustedPeerToken(tok string) bool {
	return a.trustedPeerIDForToken(tok) != ""
}

func peerTokenFingerprint(tok string) string {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("legadobox-peer-fp-v1:" + tok))
	return hex.EncodeToString(sum[:8])
}

func (a *App) trustedPeerTokenFingerprint(peerDeviceID string) string {
	peerDeviceID = strings.TrimSpace(peerDeviceID)
	if peerDeviceID == "" {
		return ""
	}
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return peerTokenFingerprint(a.boxCfg.TrustedPeers[peerDeviceID])
}

func (a *App) rebindTrustedPeerToken(oldKey, newDeviceID, tok string) {
	oldKey = strings.TrimSpace(oldKey)
	newDeviceID = strings.TrimSpace(newDeviceID)
	tok = strings.TrimSpace(tok)
	if oldKey == "" || newDeviceID == "" || tok == "" || oldKey == newDeviceID {
		return
	}
	_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
		if cfg.TrustedPeers == nil {
			return nil
		}
		if strings.TrimSpace(cfg.TrustedPeers[oldKey]) != tok {
			return nil
		}
		if strings.TrimSpace(cfg.TrustedPeers[newDeviceID]) == "" {
			cfg.TrustedPeers[newDeviceID] = tok
		}
		delete(cfg.TrustedPeers, oldKey)
		return nil
	})
}

func (a *App) getPeerToken(peerDeviceID string) string {
	peerDeviceID = strings.TrimSpace(peerDeviceID)
	if peerDeviceID == "" {
		return ""
	}
	a.configMu.Lock()
	defer a.configMu.Unlock()
	for _, kp := range a.boxCfg.KnownPeers {
		if kp.DeviceID == peerDeviceID {
			return strings.TrimSpace(kp.PeerToken)
		}
	}
	return ""
}

func (a *App) clearPeerToken(peerDeviceID string) {
	peerDeviceID = strings.TrimSpace(peerDeviceID)
	if peerDeviceID == "" {
		return
	}
	_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
		for i := range cfg.KnownPeers {
			if cfg.KnownPeers[i].DeviceID == peerDeviceID {
				cfg.KnownPeers[i].PeerToken = ""
			}
		}
		return nil
	})
}

func (a *App) listKnownPeers() []KnownPeer {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return append([]KnownPeer(nil), a.boxCfg.KnownPeers...)
}

func (a *App) upsertKnownPeer(peer KnownPeer) error {
	peer.DeviceID = strings.TrimSpace(peer.DeviceID)
	peer.IP = strings.TrimSpace(peer.IP)
	if peer.DeviceID == "" {
		return fmt.Errorf("缺少设备 ID")
	}
	_, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		idx := -1
		for i, existing := range cfg.KnownPeers {
			if existing.DeviceID == peer.DeviceID {
				idx = i
				break
			}
		}
		if idx >= 0 {
			prev := cfg.KnownPeers[idx]
			if peer.DeviceAlias == "" {
				peer.DeviceAlias = prev.DeviceAlias
			}
			if peer.DeviceName == "" {
				peer.DeviceName = prev.DeviceName
			}
			if peer.Model == "" {
				peer.Model = prev.Model
			}
			if peer.ModelCode == "" {
				peer.ModelCode = prev.ModelCode
			}
			if peer.ModelFamily == "" {
				peer.ModelFamily = prev.ModelFamily
			}
			if peer.SerialTail == "" {
				peer.SerialTail = prev.SerialTail
			}
			if peer.MdnsHost == "" {
				peer.MdnsHost = prev.MdnsHost
			}
			if peer.IP == "" {
				peer.IP = prev.IP
			}
			if peer.Port <= 0 {
				peer.Port = prev.Port
			}
			peer.PreviousIP, peer.PreviousPort = prev.PreviousIP, prev.PreviousPort
			if prev.IP != "" && (peer.IP != prev.IP || peer.Port != prev.Port) {
				peer.PreviousIP, peer.PreviousPort = prev.IP, prev.Port
			}
			if peer.PeerToken == "" {
				peer.PeerToken = prev.PeerToken
			}
			if !peer.Manual && prev.Manual {
				peer.Manual = true
			}
			if peer.LastSeenUnix == 0 {
				peer.LastSeenUnix = prev.LastSeenUnix
			}
			if peer.LastSyncUnix == 0 {
				peer.LastSyncUnix = prev.LastSyncUnix
			}
			if peer.LastSyncStatus == "" {
				peer.LastSyncStatus = prev.LastSyncStatus
			}
			cfg.KnownPeers[idx] = peer
		} else {
			cfg.KnownPeers = append(cfg.KnownPeers, peer)
		}
		return nil
	})
	return err
}

func (a *App) removeKnownPeer(deviceID string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil
	}
	_, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		kept := make([]KnownPeer, 0, len(cfg.KnownPeers))
		for _, p := range cfg.KnownPeers {
			if p.DeviceID != deviceID {
				kept = append(kept, p)
			}
		}
		cfg.KnownPeers = kept
		delete(cfg.TrustedPeers, deviceID)
		return nil
	})
	return err
}

func generateClientAuthToken() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("lb-client-%d", time.Now().UnixNano())))
		return hex.EncodeToString(sum[:])
	}
	return hex.EncodeToString(buf[:])
}

func hashClientToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func (a *App) createTrustedClient(name string) (TrustedClient, string, error) {
	return a.upsertTrustedClient(name, "")
}

func (a *App) upsertTrustedClient(name, clientKey string) (TrustedClient, string, error) {
	const maxTrustedClients = 32
	cleanName := cleanShelfText(name)
	if cleanName == "" {
		cleanName = "已绑定设备"
	}
	if len([]rune(cleanName)) > 40 {
		cleanName = string([]rune(cleanName)[:40])
	}
	cleanKey := strings.TrimSpace(clientKey)
	if len(cleanKey) > 80 {
		cleanKey = cleanKey[:80]
	}

	rawToken := generateClientAuthToken()
	tokenHash := hashClientToken(rawToken)
	now := time.Now().Unix()
	var resultClient TrustedClient

	if _, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		clients := append([]TrustedClient(nil), cfg.TrustedClients...)
		if cleanKey != "" {
			matchedIdx := -1
			filtered := make([]TrustedClient, 0, len(clients))
			for _, tc := range clients {
				if tc.ClientKey == cleanKey {
					if matchedIdx == -1 {
						tc.Name = cleanName
						tc.TokenHash = tokenHash
						tc.LastSeenUnix = now
						if tc.CreatedUnix == 0 {
							tc.CreatedUnix = now
						}
						if tc.ID == "" {
							tc.ID = "cl-" + generatePeerToken()[:10]
						}
						matchedIdx = len(filtered)
						filtered = append(filtered, tc)
						resultClient = tc
					}
					continue
				}
				filtered = append(filtered, tc)
			}
			if matchedIdx >= 0 {
				cfg.TrustedClients = filtered
				return nil
			}
		}

		resultClient = TrustedClient{
			ID:           "cl-" + generatePeerToken()[:10],
			Name:         cleanName,
			ClientKey:    cleanKey,
			TokenHash:    tokenHash,
			CreatedUnix:  now,
			LastSeenUnix: now,
		}
		clients = append(clients, resultClient)
		if len(clients) > maxTrustedClients {
			// Evict oldest LastSeenUnix entries while keeping newest.
			for len(clients) > maxTrustedClients {
				oldestIdx := 0
				for i := 1; i < len(clients); i++ {
					if clients[i].LastSeenUnix < clients[oldestIdx].LastSeenUnix {
						oldestIdx = i
					}
				}
				clients = append(clients[:oldestIdx], clients[oldestIdx+1:]...)
			}
		}
		cfg.TrustedClients = clients
		return nil
	}); err != nil {
		return TrustedClient{}, "", err
	}
	return resultClient, rawToken, nil
}

func (a *App) syncTrustedClientMeta(clientID, name, clientKey string) {
	if strings.TrimSpace(clientID) == "" {
		return
	}
	cleanName := cleanShelfText(name)
	if len([]rune(cleanName)) > 40 {
		cleanName = string([]rune(cleanName)[:40])
	}
	cleanKey := strings.TrimSpace(clientKey)
	if len(cleanKey) > 80 {
		cleanKey = cleanKey[:80]
	}
	if cleanName == "" && cleanKey == "" {
		return
	}

	a.configMu.Lock()
	var needUpdate bool
	var found bool
	for _, tc := range a.boxCfg.TrustedClients {
		if tc.ID == clientID {
			found = true
			if (cleanName != "" && tc.Name != cleanName) || (cleanKey != "" && tc.ClientKey != cleanKey) {
				needUpdate = true
			}
		} else if cleanKey != "" && tc.ClientKey == cleanKey {
			needUpdate = true
		}
	}
	a.configMu.Unlock()
	if !found || !needUpdate {
		return
	}

	_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
		filtered := make([]TrustedClient, 0, len(cfg.TrustedClients))
		for _, tc := range cfg.TrustedClients {
			if tc.ID == clientID {
				if cleanName != "" {
					tc.Name = cleanName
				}
				if cleanKey != "" {
					tc.ClientKey = cleanKey
				}
				filtered = append(filtered, tc)
				continue
			}
			if cleanKey != "" && tc.ClientKey == cleanKey {
				continue
			}
			filtered = append(filtered, tc)
		}
		cfg.TrustedClients = filtered
		return nil
	})
}

func (a *App) matchTrustedClient(rawToken string) (TrustedClient, bool) {
	tok := strings.TrimSpace(rawToken)
	if tok == "" {
		return TrustedClient{}, false
	}
	tokHash := hashClientToken(tok)
	now := time.Now().Unix()

	var matched TrustedClient
	var found bool
	var needRefreshLastSeen bool

	a.configMu.Lock()
	for _, tc := range a.boxCfg.TrustedClients {
		if tc.TokenHash != "" && len(tokHash) == len(tc.TokenHash) && subtle.ConstantTimeCompare([]byte(tokHash), []byte(tc.TokenHash)) == 1 {
			matched = tc
			found = true
			if now-tc.LastSeenUnix >= 600 {
				needRefreshLastSeen = true
			}
			break
		}
	}
	a.configMu.Unlock()

	if !found {
		return TrustedClient{}, false
	}
	if needRefreshLastSeen {
		_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
			for i := range cfg.TrustedClients {
				if cfg.TrustedClients[i].ID == matched.ID {
					cfg.TrustedClients[i].LastSeenUnix = now
					matched.LastSeenUnix = now
					break
				}
			}
			return nil
		})
	}
	return matched, true
}

func (a *App) listTrustedClients(currentID string) []TrustedClientView {
	a.configMu.Lock()
	clients := append([]TrustedClient(nil), a.boxCfg.TrustedClients...)
	a.configMu.Unlock()

	// Sort newest LastSeenUnix first.
	for i := 0; i < len(clients); i++ {
		for j := i + 1; j < len(clients); j++ {
			if clients[j].LastSeenUnix > clients[i].LastSeenUnix {
				clients[i], clients[j] = clients[j], clients[i]
			}
		}
	}

	out := make([]TrustedClientView, 0, len(clients))
	for _, tc := range clients {
		out = append(out, TrustedClientView{
			ID:           tc.ID,
			Name:         tc.Name,
			CreatedUnix:  tc.CreatedUnix,
			LastSeenUnix: tc.LastSeenUnix,
			Current:      currentID != "" && tc.ID == currentID,
		})
	}
	return out
}

func (a *App) revokeTrustedClient(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	_, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		kept := make([]TrustedClient, 0, len(cfg.TrustedClients))
		for _, tc := range cfg.TrustedClients {
			if tc.ID != id {
				kept = append(kept, tc)
			}
		}
		cfg.TrustedClients = kept
		return nil
	})
	return err
}

func (a *App) revokeAllTrustedClients() error {
	_, err := a.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.TrustedClients = nil
		return nil
	})
	return err
}
