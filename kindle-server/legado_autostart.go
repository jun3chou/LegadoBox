package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func isKT7VeraPatchInstalled(root string) bool {
	return fileExists(filepath.Join(root, "legado-box", "LegadoBox.run_legadobox")) ||
		fileExists(filepath.Join(root, "documents", "LegadoBox.run_legadobox"))
}

func buildDocumentLauncherScript(iconPath string) string {
	lines := []string{
		"#!/bin/sh",
		"# Name: 开源阅读工具箱",
		"# Author: LegadoBox",
	}
	if iconPath != "" {
		lines = append(lines, "# Icon: "+iconPath)
	}
	lines = append(lines,
		"# DontUseFBInk",
		"export LEGADO_BOX_DOC_LAUNCH=1",
		"nohup /bin/sh /mnt/us/legado-box/start.sh qr </dev/null >/dev/null 2>&1 &",
		"exit 0",
	)
	return strings.Join(lines, "\n") + "\n"
}

func hasOtherDocumentScriptlets(docsDir string) bool {
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasSuffix(strings.ToLower(name), ".sh") && !strings.EqualFold(name, "LegadoBox.sh") {
			return true
		}
	}
	return false
}

// reconcileDocumentLauncher repairs missing or stale documents/LegadoBox.sh on scriptlet-capable Kindles.
func reconcileDocumentLauncher(root string) bool {
	if isKT7VeraPatchInstalled(root) {
		return false
	}
	docsDir := filepath.Join(root, "documents")
	if !dirExists(docsDir) {
		return false
	}
	txtPath := filepath.Join(docsDir, "LegadoBox.sh.txt")
	cleanedTxt := false
	if fileExists(txtPath) {
		if os.Remove(txtPath) == nil {
			cleanedTxt = true
		}
	}

	v2CoverRel := filepath.Join(root, "legado-box", "assets", "document-cover-v2.png")
	oldCoverRel := filepath.Join(root, "legado-box", "assets", "launch-cover.png")
	iconPath := ""
	if fileExists(v2CoverRel) {
		iconPath = "/mnt/us/legado-box/assets/document-cover-v2.png"
	} else if fileExists(oldCoverRel) {
		iconPath = "/mnt/us/legado-box/assets/launch-cover.png"
	}
	desired := buildDocumentLauncherScript(iconPath)

	docShPath := filepath.Join(docsDir, "LegadoBox.sh")
	raw, err := os.ReadFile(docShPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return false
		}
		if !cleanedTxt && !hasOtherDocumentScriptlets(docsDir) {
			return false
		}
		return writeBytesAtomic(docShPath, []byte(desired), 0o755) == nil
	}

	s := string(raw)
	needsUpdate := strings.Contains(s, "\r") ||
		!strings.HasSuffix(s, "\n") ||
		!strings.Contains(s, "# Author:") ||
		(iconPath == "/mnt/us/legado-box/assets/document-cover-v2.png" && strings.Contains(s, "launch-cover.png") && !fileExists(oldCoverRel))
	if !needsUpdate {
		return false
	}
	return writeBytesAtomic(docShPath, []byte(desired), 0o755) == nil
}

const (
	legadoAutoStartBegin = "# LEGADOBOX_AUTOSTART_BEGIN"
	legadoAutoStartEnd   = "# LEGADOBOX_AUTOSTART_END"
)

func legadoStartScriptPath(root string) string {
	return filepath.Join(root, "kindle-legado", "start.sh")
}

func isLegadoAutoStartHookActive(root string) bool {
	b, err := os.ReadFile(legadoStartScriptPath(root))
	if err != nil {
		return false
	}
	s := string(b)
	return strings.Contains(s, legadoAutoStartBegin) && strings.Contains(s, legadoAutoStartEnd)
}

func readAutoStartEnabledFromDisk(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, "legado-box", "config.json"))
	if err != nil {
		return false
	}
	var cfg struct {
		AutoStartWithLegado bool `json:"autoStartWithLegado"`
	}
	if json.Unmarshal(b, &cfg) != nil {
		return false
	}
	return cfg.AutoStartWithLegado
}

func stripLegadoAutoStartHook(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	skipping := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == legadoAutoStartBegin {
			skipping = true
			continue
		}
		if skipping {
			if trimmed == legadoAutoStartEnd {
				skipping = false
			}
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func syncLegadoAutoStartHook(root string, enabled bool) error {
	if nativeUpdatePending(root) {
		return errors.New("原生在线升级或回退尚未结束，暂不修改启动脚本")
	}
	p := legadoStartScriptPath(root)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			if !enabled {
				return nil
			}
			return errors.New("未检测到开源阅读安装目录（缺少 kindle-legado/start.sh）")
		}
		return fmt.Errorf("读取 start.sh 失败: %w", err)
	}

	if strings.Count(string(raw), legadoAutoStartBegin) != strings.Count(string(raw), legadoAutoStartEnd) || strings.Index(string(raw), legadoAutoStartBegin) > strings.Index(string(raw), legadoAutoStartEnd) {
		return errors.New("启动脚本标记不完整，已保留原件")
	}
	cleaned := stripLegadoAutoStartHook(string(raw))
	if !enabled {
		if cleaned == string(raw) {
			return nil
		}
		return writeBytesAtomic(p, []byte(cleaned), 0o755)
	}

	hookBlock := strings.Join([]string{
		legadoAutoStartBegin,
		`if [ -z "${1:-}" ] && [ "${KL_DOCUMENT_LAUNCH:-}" != "resume" ] && [ -f /mnt/us/legado-box/start.sh ]; then`,
		`    ( trap '' HUP; /bin/sh /mnt/us/legado-box/start.sh start-with-legado ) </dev/null >/dev/null 2>&1 9>&- &`,
		`fi`,
		legadoAutoStartEnd,
	}, "\n")

	lines := strings.Split(cleaned, "\n")
	var updated string
	if len(lines) > 0 && strings.HasPrefix(lines[0], "#!") {
		updated = lines[0] + "\n" + hookBlock + "\n" + strings.Join(lines[1:], "\n")
	} else {
		updated = hookBlock + "\n" + cleaned
	}
	return writeBytesAtomic(p, []byte(updated), 0o755)
}

func (a *App) reconcileLegadoAutoStartHook() {
	if !a.getBoxConfig().AutoStartWithLegado || isLegadoRunningFn() || nativeOperationPending(a.root) {
		return
	}
	raw, err := os.ReadFile(legadoStartScriptPath(a.root))
	if err != nil {
		return
	}
	s := string(raw)
	if !strings.Contains(s, "start-with-legado") || !strings.Contains(s, "9>&-") {
		_ = syncLegadoAutoStartHook(a.root, true)
	}
}

func (a *App) handleLegadoAutoStart(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg := a.getBoxConfig()
		installed := fileExists(legadoStartScriptPath(a.root))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"enabled":   cfg.AutoStartWithLegado,
			"installed": installed, "pending": nativeOperationPending(a.root),
			"hookActive": isLegadoAutoStartHookActive(a.root),
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		if isLegadoRunningFn() {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":    false,
				"code":  "legado_running",
				"error": "开源阅读运行中，请先退出后再调整自启动设置",
			})
			return
		}
		if nativeOperationPending(a.root) {
			writeJSONError(w, 409, "升级或恢复尚未完成，暂不调整启动脚本")
			return
		}
		if err := syncLegadoAutoStartHook(a.root, req.Enabled); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if _, err := a.updateBoxConfig(func(c *BoxConfig) error {
			c.AutoStartWithLegado = req.Enabled
			return nil
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"enabled":    req.Enabled,
			"installed":  fileExists(legadoStartScriptPath(a.root)),
			"hookActive": isLegadoAutoStartHookActive(a.root),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET / POST")
	}
}

// A staged native trial may replace start.sh or roll it back. Inspect the
// transaction only on an explicit management action or existing startup path.
func nativeUpdatePending(root string) bool {
	dir := filepath.Join(root, "kindle-legado", ".app-update")
	paths := []string{filepath.Join(dir, "ready"), filepath.Join(dir, "previous")}
	if filepath.Clean(root) == "/mnt/us" {
		for _, name := range []string{"update.ready", "update.applying", "update.testing"} {
			paths = append(paths, filepath.Join("/var/local/kindle-legado", name))
		}
	}
	for _, p := range paths {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			return true
		}
	}
	return false
}
func nativeOperationPending(root string) bool {
	return nativeUpdatePending(root) || fileExists(filepath.Join(root, "kindle-legado", "backups", ".restore-pending"))
}
