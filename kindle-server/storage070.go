package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	OK            bool               `json:"ok"`
	Supported     bool               `json:"supported"`
	LegadoRunning bool               `json:"legadoRunning"`
	DataBytes     int64              `json:"dataBytes"`
	CacheBytes    int64              `json:"cacheBytes"`
	MetadataBytes int64              `json:"metadataBytes"`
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
	cacheBytes := dirSizeBytes(filepath.Join(stateDir, "reader", "cache", "chapters")) +
		dirSizeBytes(filepath.Join(stateDir, "reader", "data", "local", "chapters"))
	metadataBytes := dirSizeBytes(filepath.Join(stateDir, "reader", "cache", "intros")) +
		dirSizeBytes(filepath.Join(stateDir, "reader", "cache", "covers"))

	backupsRoot := filepath.Join(root, "kindle-legado", "backups")
	latestDir := filepath.Join(backupsRoot, "latest")
	beforeRestoreDir := filepath.Join(backupsRoot, "before-restore")
	restorePending := fileExists(filepath.Join(backupsRoot, ".restore-pending"))
	backupReady := false
	backupClearable := false
	var backupBytes int64
	var backupModTime int64
	if dirExists(latestDir) {
		readyPath := filepath.Join(latestDir, "ready")
		backupReady = fileExists(readyPath) ||
			fileExists(filepath.Join(latestDir, "kindle-legado-v1.sha256"))
		backupBytes += dirSizeBytes(latestDir)
		if st, err := os.Stat(readyPath); err == nil {
			backupModTime = st.ModTime().Unix()
		} else if st, err := os.Stat(latestDir); err == nil {
			backupModTime = st.ModTime().Unix()
		}
		backupClearable = !restorePending
	}
	if dirExists(beforeRestoreDir) {
		backupBytes += dirSizeBytes(beforeRestoreDir)
		if !restorePending {
			backupClearable = true
		}
	}
	if entries, err := os.ReadDir(backupsRoot); err == nil {
		for _, ent := range entries {
			if strings.HasPrefix(ent.Name(), ".snapshot-") {
				backupBytes += dirSizeBytes(filepath.Join(backupsRoot, ent.Name()))
				if !restorePending {
					backupClearable = true
				}
			}
		}
	}

	return LegadoStorageStatus{
		OK:              true,
		Supported:       true,
		LegadoRunning:   isLegadoRunningFn(),
		DataBytes:       dirSizeBytes(dataDir),
		CacheBytes:      cacheBytes,
		MetadataBytes:   metadataBytes,
		BackupReady:     backupReady,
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
			Action string `json:"action"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		action := strings.ToLower(strings.TrimSpace(req.Action))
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

			for _, sub := range []string{"latest", "before-restore"} {
				if err := os.RemoveAll(filepath.Join(backupsRoot, sub)); err != nil {
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("清理备份失败: %v", err))
					return
				}
			}
			if entries, err := os.ReadDir(backupsRoot); err == nil {
				for _, ent := range entries {
					if strings.HasPrefix(ent.Name(), ".snapshot-") {
						_ = os.RemoveAll(filepath.Join(backupsRoot, ent.Name()))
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
