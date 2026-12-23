package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type LegadoExportFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

type LegadoStorageStatus struct {
	BackupGroups    map[string]int64   `json:"backupGroups"`
	BackupSource    string             `json:"backupSource"`
	RestorePending  bool               `json:"restorePending"`
	OK              bool               `json:"ok"`
	Supported       bool               `json:"supported"`
	LegadoRunning   bool               `json:"legadoRunning"`
	DataBytes       int64              `json:"dataBytes"`
	CacheBytes      int64              `json:"cacheBytes"`
	MetadataBytes   int64              `json:"metadataBytes"`
	BackupReady     bool               `json:"backupReady"`
	BackupClearable bool               `json:"backupClearable"`
	BackupBytes     int64              `json:"backupBytes"`
	BackupModTime   int64              `json:"backupModTime,omitempty"`
	Exports         []LegadoExportFile `json:"exports"`
}

func dirSizeBytes(dir string) int64 {
	if !dirExists(dir) {
		return 0
	}
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

func listLegadoExportFiles(root string) []LegadoExportFile {
	dir := filepath.Join(root, "kindle-legado", "exports")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []LegadoExportFile{}
	}
	out := make([]LegadoExportFile, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") || isJunkSyncName(name) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".md" && ext != ".txt" {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, LegadoExportFile{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}
		return out[i].Name < out[j].Name
	})
	return out
}

var oldRestoreName = regexp.MustCompile("^before-[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$")
var tempSnapshotName = regexp.MustCompile("^[.]snapshot-[a-zA-Z0-9]{6}$")

// Enumerate only managed directories. The worker verifies the complete
// checksum at restore time. No bulk reads of backup contents on the dashboard.
func backupGroups(root string) (map[string][]string, string) {
	groups := map[string][]string{}
	if st, err := os.Lstat(root); err != nil || !st.IsDir() {
		return groups, ""
	}
	entries, _ := os.ReadDir(root)
	ready := ""
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		dir := filepath.Join(root, name)
		group := ""
		switch {
		case name == "latest" || name == "previous":
			sum := filepath.Join(dir, "kindle-legado-v1.sha256")
			valid := false
			if st, err := os.Lstat(sum); err == nil && st.Mode().IsRegular() && st.Size() == 64 {
				b, err := os.ReadFile(sum)
				valid = err == nil && isLowerHexLen(string(b), 64) && dirExists(filepath.Join(dir, "data", "source-state"))
			}
			if !valid && !(name == "latest" && fileExists(filepath.Join(dir, "ready"))) {
				continue
			}
			group = "snapshots"
			if name == "latest" || !dirExists(filepath.Join(root, "latest")) {
				ready = name
			}
		case name == "before-restore" || oldRestoreName.MatchString(name):
			if !dirExists(filepath.Join(dir, "source-state")) {
				continue
			}
			group = "copies"
		case tempSnapshotName.MatchString(name) && dirExists(filepath.Join(dir, "data")):
			group = "temporary"
		default:
			continue
		}
		groups[group] = append(groups[group], name)
	}
	return groups, ready
}

func ReadLegadoStorageStatus(root string) LegadoStorageStatus {
	supported := isLegadoAtLeast(root, 0, 7, 0)
	if !supported {
		return LegadoStorageStatus{
			OK:            true,
			Supported:     false,
			LegadoRunning: isLegadoRunningFn(),
			Exports:       []LegadoExportFile{},
		}
	}

	dataDir := filepath.Join(root, "kindle-legado", "data")
	stateDir := filepath.Join(dataDir, "source-state")
	cacheBytes := dirSizeBytes(filepath.Join(stateDir, "reader", "cache", "chapters"))
	metadataBytes := dirSizeBytes(filepath.Join(stateDir, "reader", "data", "local", "chapters")) + dirSizeBytes(filepath.Join(stateDir, "reader", "cache", "intros")) + dirSizeBytes(filepath.Join(stateDir, "reader", "data", "local", "book_sources"))
	backupsRoot := filepath.Join(root, "kindle-legado", "backups")
	groups, source := backupGroups(backupsRoot)
	restorePending := fileExists(filepath.Join(backupsRoot, ".restore-pending"))
	var backupModTime, backupBytes int64
	sizes := map[string]int64{}
	for key, names := range groups {
		for _, name := range names {
			n := dirSizeBytes(filepath.Join(backupsRoot, name))
			sizes[key] += n
			backupBytes += n
		}
	}
	if source != "" {
		if st, err := os.Stat(filepath.Join(backupsRoot, source)); err == nil {
			backupModTime = st.ModTime().Unix()
		}
	}
	backupReady := source != "" && !restorePending
	backupClearable := len(groups) > 0 && !restorePending
	return LegadoStorageStatus{
		OK:            true,
		Supported:     true,
		LegadoRunning: isLegadoRunningFn(),
		DataBytes:     dirSizeBytes(dataDir),
		CacheBytes:    cacheBytes,
		MetadataBytes: metadataBytes,
		BackupReady:   backupReady, BackupGroups: sizes, BackupSource: source, RestorePending: restorePending,
		BackupClearable: backupClearable,
		BackupBytes:     backupBytes,
		BackupModTime:   backupModTime,
		Exports:         listLegadoExportFiles(root),
	}
}

func (a *App) handleLegadoStorage(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, ReadLegadoStorageStatus(a.root))
	case http.MethodPost:
		a.touchActivity()
		if !isLegadoAtLeast(a.root, 0, 7, 0) {
			writeJSONError(w, http.StatusBadRequest, "存储与备份功能需要开源阅读 0.7.0+")
			return
		}
		if isLegadoRunningFn() {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":    false,
				"code":  "legado_running",
				"error": "开源阅读运行中，请先退出后再执行存储或备份操作",
			})
			return
		}

		var req struct {
			Group  string `json:"group"`
			Action string `json:"action"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		action := strings.ToLower(strings.TrimSpace(req.Action))
		if nativeOperationPending(a.root) {
			writeJSONError(w, 409, "升级或恢复尚未结束，请先完成原生启动")
			return
		}
		if action == "clear_backup" {
			backupsRoot := filepath.Join(a.root, "kindle-legado", "backups")
			if fileExists(filepath.Join(backupsRoot, ".restore-pending")) {
				writeJSONError(w, http.StatusConflict, "检测到未完成的备份恢复任务，暂不允许清理备份")
				return
			}
			if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
				writeWorkerOpError(w, err)
				return
			}
			defer a.opMu.Unlock()

			release, err := lockNativeFiles(a.root, true)
			if err != nil {
				writeJSONError(w, 409, "原生维护正在进行，请稍后重试")
				return
			}
			defer release()
			if nativeOperationPending(a.root) || isLegadoRunningFn() {
				writeJSONError(w, 409, "升级、恢复或阅读正在进行，已保留备份")
				return
			}
			groups, _ := backupGroups(backupsRoot)
			if req.Group != "" && len(groups[req.Group]) == 0 {
				writeJSONError(w, 409, "备份已变化，请刷新后重试")
				return
			}
			for group, names := range groups {
				if req.Group != "" && group != req.Group {
					continue
				}
				for _, name := range names {
					if req.Group == "" && name != "latest" && name != "before-restore" {
						continue
					}
					if err := os.RemoveAll(filepath.Join(backupsRoot, name)); err != nil {
						writeJSONError(w, 500, fmt.Sprintf("清理备份失败: %v", err))
						return
					}
				}
			}
			a.invalidateStatusCache()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"action":  action,
				"message": "已清理本机备份文件",
				"storage": ReadLegadoStorageStatus(a.root),
			})
			return
		}

		var timeout time.Duration
		var msg string
		switch action {
		case "clear_cache":
			timeout = 45 * time.Second
			msg = "已清理正文章节缓存"
		case "clear_metadata":
			timeout = 45 * time.Second
			msg = "已清理书籍元信息与封面缓存"
		case "backup":
			timeout = 120 * time.Second
			msg = "已生成本机阅读数据备份"
		case "restore":
			timeout = 120 * time.Second
			msg = "已从本机备份恢复阅读数据"
		default:
			writeJSONError(w, http.StatusBadRequest, "不支持的存储操作: "+action)
			return
		}

		if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
			writeWorkerOpError(w, err)
			return
		}
		defer a.opMu.Unlock()

		raw, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
			"op":     "storage",
			"action": action,
		}, timeout)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}

		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"action":  action,
			"message": msg,
			"result":  parsed,
			"storage": ReadLegadoStorageStatus(a.root),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleLegadoExportsDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	rawFile := strings.TrimSpace(r.URL.Query().Get("file"))
	safeName := sanitizeUploadFilename(rawFile)
	ext := strings.ToLower(filepath.Ext(safeName))
	if safeName == "" || safeName != rawFile || (ext != ".md" && ext != ".txt") {
		writeJSONError(w, http.StatusBadRequest, "不支持下载该导出文件")
		return
	}

	p := filepath.Join(a.root, "kindle-legado", "exports", safeName)
	if !fileExists(p) {
		writeJSONError(w, http.StatusNotFound, "导出文件不存在")
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}
