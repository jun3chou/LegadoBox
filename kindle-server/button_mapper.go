package main

import (
	"bytes"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed kindle-pkg/legado-box/bm.sh
var embeddedBmSh []byte

const (
	buttonMapperMaxConfigBytes = 256 * 1024
	buttonMapperBackupSuffix   = ".legadobox.bak"
	buttonMapperFallbackFile   = "bm-fallback.conf"
)

var (
	findButtonMapperProcFn   = platformFindButtonMapperProc
	signalButtonMapperProcFn = platformSignalButtonMapper
)

type buttonMapperMapping struct {
	Section    string `json:"section"`
	Key        string `json:"key"`
	Direction  string `json:"direction"`
	Current    string `json:"current"`
	Target     string `json:"target"`
	Bridged    bool   `json:"bridged"`
	lineIdx    int
	needsPatch bool
}

type buttonMapperStatus struct {
	OK            bool                  `json:"ok"`
	State         string                `json:"state"`
	DaemonRunning bool                  `json:"daemonRunning"`
	ConfigPath    string                `json:"configPath"`
	BackupExists  bool                  `json:"backupExists"`
	BmScriptPath  string                `json:"bmScriptPath"`
	NextCmd       string                `json:"nextCmd"`
	PrevCmd       string                `json:"prevCmd"`
	Mappings      []buttonMapperMapping `json:"mappings"`
	LegadoRunning bool                  `json:"legadoRunning"`
	Reloaded      bool                  `json:"reloaded,omitempty"`
	Message       string                `json:"message,omitempty"`
	Error         string                `json:"error,omitempty"`
}

func (a *App) bmScriptPath() string {
	return filepath.Join(filepath.Clean(a.root), "legado-box", "bm.sh")
}

func (a *App) bmFallbackConfPath() string {
	return filepath.Join(filepath.Clean(a.root), "legado-box", buttonMapperFallbackFile)
}

func formatBmCommand(scriptPath, dir string) string {
	return "sh " + shellQuoteIfNeeded(scriptPath) + " " + dir
}

func shellQuoteIfNeeded(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`&;|<>()*?[]#~!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func posixSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writeFileAtomicWithMode(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.tmp.%d.%d", filepath.Base(path), os.Getpid(), time.Now().UnixNano()))
	if err := os.WriteFile(tmp, data, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (a *App) ensureBmScript() error {
	return writeFileAtomicWithMode(a.bmScriptPath(), embeddedBmSh, 0o755)
}

func (a *App) resolveSafeButtonMapperConfig(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("请填写 config.ini 路径")
	}
	cleanRoot := filepath.Clean(a.root)
	if !filepath.IsAbs(trimmed) {
		trimmed = filepath.Join(cleanRoot, trimmed)
	}
	cleanPath := filepath.Clean(trimmed)
	if !strings.EqualFold(filepath.Ext(cleanPath), ".ini") {
		return "", fmt.Errorf("配置文件必须以 .ini 结尾")
	}
	realRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		realRoot = cleanRoot
	}
	relClean, err := filepath.Rel(cleanRoot, cleanPath)
	if err != nil || relClean == "." || relClean == ".." || strings.HasPrefix(relClean, ".."+string(filepath.Separator)) || filepath.IsAbs(relClean) {
		return "", fmt.Errorf("配置文件必须位于 Kindle 用户目录内")
	}
	info, err := os.Lstat(cleanPath)
	if err != nil {
		return "", fmt.Errorf("未找到配置文件: %s", cleanPath)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("不支持符号链接配置文件")
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("指定路径不是普通文件")
	}
	if info.Size() > buttonMapperMaxConfigBytes {
		return "", fmt.Errorf("配置文件过大（超过 256 KB）")
	}
	realPath, err := filepath.EvalSymlinks(cleanPath)
	if err != nil {
		return "", fmt.Errorf("无法解析配置文件路径: %v", err)
	}
	rel, err := filepath.Rel(realRoot, realPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("配置文件必须位于 Kindle 用户目录内")
	}
	return cleanPath, nil
}

func looksLikeButtonMapperConfig(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > buttonMapperMaxConfigBytes {
		return false
	}
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "[device.") &&
		(strings.Contains(lower, "auto.sh") || strings.Contains(lower, "kindle.sh") || strings.Contains(lower, "bm.sh"))
}

func (a *App) discoverButtonMapperConfig(customPath string) (configPath string, pids []int, err error) {
	pids, procCfg := findButtonMapperProcFn("/proc")
	if strings.TrimSpace(customPath) != "" {
		safe, err := a.resolveSafeButtonMapperConfig(customPath)
		return safe, pids, err
	}
	if procCfg != "" {
		if safe, err := a.resolveSafeButtonMapperConfig(procCfg); err == nil {
			return safe, pids, nil
		}
	}
	if saved := strings.TrimSpace(a.getBoxConfig().ButtonMapperConfigPath); saved != "" {
		if safe, err := a.resolveSafeButtonMapperConfig(saved); err == nil {
			return safe, pids, nil
		}
	}
	cleanRoot := filepath.Clean(a.root)
	defaultCand := filepath.Join(cleanRoot, "kindle-button-mapper", "config.ini")
	if safe, err := a.resolveSafeButtonMapperConfig(defaultCand); err == nil {
		return safe, pids, nil
	}
	patterns := []string{
		filepath.Join(cleanRoot, "extensions", "*", "config.ini"),
		filepath.Join(cleanRoot, "extensions", "*", "*", "config.ini"),
	}
	for _, pat := range patterns {
		matches, _ := filepath.Glob(pat)
		for _, m := range matches {
			if safe, err := a.resolveSafeButtonMapperConfig(m); err == nil && looksLikeButtonMapperConfig(safe) {
				return safe, pids, nil
			}
		}
	}
	return "", pids, nil
}

func isButtonMapperMappingSection(section string) bool {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(section)), ".")
	if len(parts) < 3 || parts[0] != "device" {
		return false
	}
	kind := parts[len(parts)-1]
	switch kind {
	case "buttons", "dpad", "triggers", "gestures", "longpress", "dpad_longpress", "triggers_longpress", "stick_left", "stick_right":
		return true
	default:
		return false
	}
}

func splitShellCommandTokens(s string) []string {
	var tokens []string
	var cur strings.Builder
	var quote byte
	inTok := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			if c == '\\' && quote == '"' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			inTok = true
		case ' ', '\t':
			if inTok {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inTok = false
			}
		default:
			cur.WriteByte(c)
			inTok = true
		}
	}
	if inTok {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func parsePageTurnAction(rhs, bmPath string) (direction string, bridged bool, isBm bool, ok bool) {
	tokens := splitShellCommandTokens(strings.TrimSpace(rhs))
	if len(tokens) < 2 {
		return "", false, false, false
	}
	idx := 0
	hasSh := false
	exeBase := strings.ToLower(filepath.Base(tokens[0]))
	if exeBase == "sh" {
		hasSh = true
		idx = 1
		if len(tokens) < 3 {
			return "", false, false, false
		}
	}
	scriptBase := strings.ToLower(filepath.Base(tokens[idx]))
	arg := strings.ToLower(tokens[idx+1])
	switch scriptBase {
	case "auto.sh", "kindle.sh":
		switch arg {
		case "next_page", "next_page_tap":
			return "next", false, false, true
		case "prev_page", "prev_page_tap":
			return "prev", false, false, true
		}
	case "bm.sh":
		if idx+2 == len(tokens) {
			switch arg {
			case "next", "prev":
				canonical := hasSh && (bmPath == "" || filepath.Clean(tokens[idx]) == filepath.Clean(bmPath))
				return arg, canonical, true, true
			}
		}
	}
	return "", false, false, false
}

type parsedConfigLines struct {
	lines             []string
	hasCRLF           bool
	trailingNL        bool
	mappings          []buttonMapperMapping
	unbridged         int
	bridgedCount      int
	needsConfigPatch  bool
	hasNonBmUnbridged bool
}

func parseButtonMapperConfig(data []byte, bmPath string, bmScriptExists bool) parsedConfigLines {
	hasCRLF := bytes.Contains(data, []byte("\r\n"))
	trailingNL := bytes.HasSuffix(data, []byte("\n"))
	norm := strings.ReplaceAll(string(data), "\r\n", "\n")
	if trailingNL {
		norm = strings.TrimSuffix(norm, "\n")
	}
	var lines []string
	if norm != "" {
		lines = strings.Split(norm, "\n")
	}
	nextCmd := formatBmCommand(bmPath, "next")
	prevCmd := formatBmCommand(bmPath, "prev")

	var out parsedConfigLines
	out.lines = lines
	out.hasCRLF = hasCRLF
	out.trailingNL = trailingNL

	section := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			continue
		}
		if !isButtonMapperMappingSection(section) {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" || val == "" {
			continue
		}
		dir, canonical, isBm, ok := parsePageTurnAction(val, bmPath)
		if !ok {
			continue
		}
		needsPatch := !canonical
		bridged := canonical && bmScriptExists
		target := nextCmd
		if dir == "prev" {
			target = prevCmd
		}
		out.mappings = append(out.mappings, buttonMapperMapping{
			Section:    section,
			Key:        key,
			Direction:  dir,
			Current:    val,
			Target:     target,
			Bridged:    bridged,
			lineIdx:    i,
			needsPatch: needsPatch,
		})
		if needsPatch {
			out.needsConfigPatch = true
		}
		if !isBm {
			out.hasNonBmUnbridged = true
		}
		if bridged {
			out.bridgedCount++
		} else {
			out.unbridged++
		}
	}
	return out
}

func renderPatchedButtonMapperConfig(parsed parsedConfigLines) []byte {
	lines := make([]string, len(parsed.lines))
	copy(lines, parsed.lines)
	for _, m := range parsed.mappings {
		if !m.needsPatch || m.lineIdx < 0 || m.lineIdx >= len(lines) {
			continue
		}
		raw := lines[m.lineIdx]
		eq := strings.IndexByte(raw, '=')
		if eq < 0 {
			continue
		}
		left := raw[:eq]
		afterEq := raw[eq+1:]
		leadLen := len(afterEq) - len(strings.TrimLeft(afterEq, " \t"))
		lines[m.lineIdx] = left + "=" + afterEq[:leadLen] + m.Target
	}
	sep := "\n"
	if parsed.hasCRLF {
		sep = "\r\n"
	}
	joined := strings.Join(lines, sep)
	if parsed.trailingNL {
		joined += sep
	}
	return []byte(joined)
}

func parseFallbackConf(path string) (nextCmd, prevCmd string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if k, v, ok := strings.Cut(line, "="); ok {
			val := unquotePosixSingle(strings.TrimSpace(v))
			if strings.Contains(val, "bm.sh") {
				continue
			}
			switch k {
			case "NEXT_FALLBACK":
				nextCmd = val
			case "PREV_FALLBACK":
				prevCmd = val
			}
		}
	}
	return nextCmd, prevCmd
}

func unquotePosixSingle(s string) string {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], `'\''`, "'")
	}
	return s
}

func (a *App) buildButtonMapperStatus(customPath string) buttonMapperStatus {
	bmPath := a.bmScriptPath()
	st := buttonMapperStatus{
		OK:            true,
		State:         "missing",
		BmScriptPath:  bmPath,
		NextCmd:       formatBmCommand(bmPath, "next"),
		PrevCmd:       formatBmCommand(bmPath, "prev"),
		Mappings:      []buttonMapperMapping{},
		LegadoRunning: isLegadoRunningFn(),
	}
	cfgPath, pids, err := a.discoverButtonMapperConfig(customPath)
	st.DaemonRunning = len(pids) > 0
	if err != nil {
		st.Error = err.Error()
		st.ConfigPath = strings.TrimSpace(customPath)
		return st
	}
	if cfgPath == "" {
		return st
	}
	st.ConfigPath = cfgPath
	st.BackupExists = fileExists(cfgPath + buttonMapperBackupSuffix)
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		st.Error = fmt.Sprintf("无法读取配置文件: %v", err)
		return st
	}
	parsed := parseButtonMapperConfig(data, bmPath, fileExists(bmPath))
	st.Mappings = parsed.mappings
	if st.Mappings == nil {
		st.Mappings = []buttonMapperMapping{}
	}
	switch {
	case parsed.unbridged > 0 && parsed.bridgedCount > 0:
		st.State = "ready"
	case parsed.unbridged > 0:
		st.State = "ready"
	case parsed.bridgedCount > 0:
		st.State = "active"
	default:
		st.State = "ready"
	}
	return st
}

func reloadButtonMapperProcesses(pids []int) bool {
	reloaded := false
	for _, pid := range pids {
		if err := signalButtonMapperProcFn(pid); err == nil {
			reloaded = true
		}
	}
	return reloaded
}

func (a *App) applyButtonMapperBridge(customPath string) (buttonMapperStatus, int, string) {
	bmPath := a.bmScriptPath()
	cfgPath, pids, err := a.discoverButtonMapperConfig(customPath)
	if err != nil {
		st := a.buildButtonMapperStatus(customPath)
		return st, http.StatusBadRequest, err.Error()
	}
	if cfgPath == "" {
		st := a.buildButtonMapperStatus(customPath)
		return st, http.StatusNotFound, "未检测到 Button Mapper 配置文件"
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		st := a.buildButtonMapperStatus(cfgPath)
		return st, http.StatusInternalServerError, fmt.Sprintf("无法读取配置文件: %v", err)
	}
	parsed := parseButtonMapperConfig(data, bmPath, fileExists(bmPath))
	if len(parsed.mappings) == 0 {
		st := a.buildButtonMapperStatus(cfgPath)
		return st, http.StatusBadRequest, "配置文件中未找到指向 auto.sh / kindle.sh 的翻页映射，请先绑定翻页键或使用手动命令"
	}
	if err := a.ensureBmScript(); err != nil {
		st := a.buildButtonMapperStatus(cfgPath)
		return st, http.StatusInternalServerError, fmt.Sprintf("写入桥接脚本失败: %v", err)
	}
	if parsed.unbridged == 0 {
		reloaded := reloadButtonMapperProcesses(pids)
		st := a.buildButtonMapperStatus(cfgPath)
		st.Reloaded = reloaded
		st.Message = "当前已接入开源阅读翻页桥接"
		return st, http.StatusOK, ""
	}

	if parsed.hasNonBmUnbridged {
		nextFB, prevFB := parseFallbackConf(a.bmFallbackConfPath())
		for _, m := range parsed.mappings {
			if m.Bridged || strings.Contains(m.Current, "bm.sh") {
				continue
			}
			if m.Direction == "next" && nextFB == "" {
				nextFB = m.Current
			}
			if m.Direction == "prev" && prevFB == "" {
				prevFB = m.Current
			}
		}
		fbLines := []string{
			"NEXT_FALLBACK=" + posixSingleQuote(nextFB),
			"PREV_FALLBACK=" + posixSingleQuote(prevFB),
		}
		if err := writeFileAtomicWithMode(a.bmFallbackConfPath(), []byte(strings.Join(fbLines, "\n")+"\n"), 0o600); err != nil {
			st := a.buildButtonMapperStatus(cfgPath)
			return st, http.StatusInternalServerError, fmt.Sprintf("写入回退配置失败: %v", err)
		}

		bakPath := cfgPath + buttonMapperBackupSuffix
		if !fileExists(bakPath) {
			if err := writeFileAtomicWithMode(bakPath, data, 0o644); err != nil {
				st := a.buildButtonMapperStatus(cfgPath)
				return st, http.StatusInternalServerError, fmt.Sprintf("备份原配置失败: %v", err)
			}
		}
	}

	if parsed.needsConfigPatch {
		patched := renderPatchedButtonMapperConfig(parsed)
		if err := writeFileAtomicWithMode(cfgPath, patched, 0o644); err != nil {
			st := a.buildButtonMapperStatus(cfgPath)
			return st, http.StatusInternalServerError, fmt.Sprintf("写入配置文件失败: %v", err)
		}
	}

	defaultPath := filepath.Join(filepath.Clean(a.root), "kindle-button-mapper", "config.ini")
	if strings.TrimSpace(customPath) != "" || cfgPath != defaultPath {
		_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
			c.ButtonMapperConfigPath = cfgPath
			return nil
		})
	}

	reloaded := reloadButtonMapperProcesses(pids)
	st := a.buildButtonMapperStatus(cfgPath)
	st.Reloaded = reloaded
	switch {
	case !parsed.hasNonBmUnbridged && reloaded:
		st.Message = "已补全翻页桥接配置并热重载 Button Mapper"
	case !parsed.hasNonBmUnbridged:
		st.Message = "已补全翻页桥接配置；启动 Button Mapper 后生效"
	case reloaded:
		st.Message = "已备份原配置、接入翻页桥接并热重载 Button Mapper"
	default:
		st.Message = "已备份原配置并接入翻页桥接；启动 Button Mapper 后生效"
	}
	return st, http.StatusOK, ""
}

func (a *App) restoreButtonMapperBridge(customPath string) (buttonMapperStatus, int, string) {
	cfgPath, pids, err := a.discoverButtonMapperConfig(customPath)
	if err != nil {
		st := a.buildButtonMapperStatus(customPath)
		return st, http.StatusBadRequest, err.Error()
	}
	if cfgPath == "" {
		st := a.buildButtonMapperStatus(customPath)
		return st, http.StatusNotFound, "未检测到 Button Mapper 配置文件"
	}
	bakPath := cfgPath + buttonMapperBackupSuffix
	bakData, err := os.ReadFile(bakPath)
	if err != nil {
		st := a.buildButtonMapperStatus(cfgPath)
		return st, http.StatusNotFound, "未找到原始备份文件，无法自动还原"
	}
	if len(bakData) > buttonMapperMaxConfigBytes {
		st := a.buildButtonMapperStatus(cfgPath)
		return st, http.StatusInternalServerError, "备份文件异常（超过 256 KB）"
	}
	if err := writeFileAtomicWithMode(cfgPath, bakData, 0o644); err != nil {
		st := a.buildButtonMapperStatus(cfgPath)
		return st, http.StatusInternalServerError, fmt.Sprintf("还原配置文件失败: %v", err)
	}
	_ = os.Remove(bakPath)
	_ = os.Remove(a.bmFallbackConfPath())
	reloaded := reloadButtonMapperProcesses(pids)
	st := a.buildButtonMapperStatus(cfgPath)
	st.Reloaded = reloaded
	if reloaded {
		st.Message = "已从备份还原原配置并热重载 Button Mapper"
	} else {
		st.Message = "已从备份还原原配置"
	}
	return st, http.StatusOK, ""
}

func (a *App) handleLocalLegadoTurnPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	ip := net.ParseIP(clientIPFromRequest(r))
	if ip == nil || !ip.IsLoopback() {
		writeJSONError(w, http.StatusForbidden, "仅限本机回环调用")
		return
	}
	token := strings.TrimSpace(r.Header.Get("X-Local-Token"))
	a.mu.Lock()
	expected := a.localToken
	a.mu.Unlock()
	if expected == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
		writeJSONError(w, http.StatusUnauthorized, "本机令牌无效")
		return
	}

	var req struct {
		Direction string `json:"direction"`
	}
	d := json.NewDecoder(io.LimitReader(r.Body, 1024))
	if err := d.Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
		return
	}
	dir, xRatio, yRatio, err := normalizeTurnPageRatios(TurnPageRequest{Direction: req.Direction})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if a.isDeviceSleeping() {
		writeJSON(w, http.StatusLocked, map[string]any{
			"ok":       false,
			"sleeping": true,
			"error":    "Kindle 当前处于休眠状态，已忽略翻页",
		})
		return
	}
	if !isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":            false,
			"legadoRunning": false,
			"error":         "开源阅读未运行",
		})
		return
	}

	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()
	if a.isDeviceSleeping() {
		writeJSON(w, http.StatusLocked, map[string]any{
			"ok":       false,
			"sleeping": true,
			"error":    "Kindle 当前处于休眠状态，已忽略翻页",
		})
		return
	}
	if !isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":            false,
			"legadoRunning": false,
			"error":         "开源阅读未运行",
		})
		return
	}
	if err := a.remotePage(dir, xRatio, yRatio, false); err != nil {
		log.Printf("local legado turn-page %s failed: %v", dir, err)
		writeLegadoControlError(w, err)
		return
	}
	// Do not call touchActivity: never clear a concurrent sleep transition.
	a.mu.Lock()
	a.lastActive = time.Now()
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"direction": dir,
	})
}

func (a *App) handleDeviceButtonMapper(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st := a.buildButtonMapperStatus(r.URL.Query().Get("path"))
		writeJSON(w, http.StatusOK, st)
	case http.MethodPost:
		var req struct {
			Action string `json:"action"`
			Path   string `json:"path"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
			return
		}
		switch strings.ToLower(strings.TrimSpace(req.Action)) {
		case "probe":
			st := a.buildButtonMapperStatus(req.Path)
			writeJSON(w, http.StatusOK, st)
		case "apply":
			st, code, errMsg := a.applyButtonMapperBridge(req.Path)
			if errMsg != "" {
				st.OK = false
				st.Error = errMsg
				writeJSON(w, code, st)
				return
			}
			writeJSON(w, http.StatusOK, st)
		case "restore":
			st, code, errMsg := a.restoreButtonMapperBridge(req.Path)
			if errMsg != "" {
				st.OK = false
				st.Error = errMsg
				writeJSON(w, code, st)
				return
			}
			writeJSON(w, http.StatusOK, st)
		case "test":
			if a.isDeviceSleeping() {
				writeJSON(w, http.StatusLocked, map[string]any{
					"ok":       false,
					"sleeping": true,
					"error":    "Kindle 当前处于休眠状态，请唤醒后再测试",
				})
				return
			}
			if !isLegadoRunningFn() {
				writeJSON(w, http.StatusConflict, map[string]any{
					"ok":            false,
					"legadoRunning": false,
					"error":         "请先在 Kindle 上打开开源阅读正文后再测试",
				})
				return
			}
			_, xRatio, yRatio, _ := normalizeTurnPageRatios(TurnPageRequest{Direction: "next"})
			a.deviceCtrlMu.Lock()
			err := a.remotePage("next", xRatio, yRatio, false)
			a.deviceCtrlMu.Unlock()
			if err != nil {
				writeLegadoControlError(w, err)
				return
			}
			a.mu.Lock()
			a.lastActive = time.Now()
			a.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"message": "已发送一次「下一页」测试指令",
			})
		default:
			writeJSONError(w, http.StatusBadRequest, "不支持的操作")
		}
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}
