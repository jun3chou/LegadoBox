package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type idleDeadlineReader struct {
	r       io.Reader
	rc      *http.ResponseController
	timeout time.Duration
}

func (ir *idleDeadlineReader) Read(p []byte) (int, error) {
	if ir.rc != nil && ir.timeout > 0 {
		_ = ir.rc.SetReadDeadline(time.Now().Add(ir.timeout))
	}
	return ir.r.Read(p)
}

func startSuspendKeepAlive(stopCh <-chan struct{}) {
	platformDeferSuspend(60000)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				platformDeferSuspend(60000)
			}
		}
	}()
}

func (a *App) setUpdateJob(job *LegadoUpdateJob) {
	a.updateJobMu.Lock()
	a.updateJob = job
	a.updateJobMu.Unlock()
}

func (a *App) updateJobProgress(jobID, stage, detail string, pct int) {
	a.updateJobMu.Lock()
	defer a.updateJobMu.Unlock()
	if a.updateJob == nil || a.updateJob.ID != jobID {
		return
	}
	a.updateJob.Stage = stage
	a.updateJob.Detail = detail
	a.updateJob.Progress = pct
	a.updateJob.UpdatedAt = time.Now().Unix()
}

func (a *App) finishUpdateJob(jobID string, res *UpdateResult, err error) {
	a.updateJobMu.Lock()
	defer a.updateJobMu.Unlock()
	if a.updateJob == nil || a.updateJob.ID != jobID {
		return
	}
	now := time.Now().Unix()
	a.updateJob.UpdatedAt = now
	if err != nil {
		a.updateJob.Status = "error"
		a.updateJob.Stage = "error"
		a.updateJob.Error = err.Error()
		a.updateJob.Detail = err.Error()
		return
	}
	a.updateJob.Status = "done"
	a.updateJob.Stage = "done"
	a.updateJob.Detail = "更新完成"
	a.updateJob.Progress = 100
	a.updateJob.Result = res
}

func (a *App) snapshotUpdateJob() *LegadoUpdateJob {
	a.updateJobMu.Lock()
	defer a.updateJobMu.Unlock()
	if a.updateJob == nil {
		return nil
	}
	cp := *a.updateJob
	if a.updateJob.Result != nil {
		resCp := *a.updateJob.Result
		cp.Result = &resCp
	}
	return &cp
}

func (a *App) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"job": a.snapshotUpdateJob(),
	})
}

func (a *App) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "已有更新操作正在执行，请稍后再试")
		return
	}

	asyncMode := r.URL.Query().Get("async") == "1"
	keepAliveStop := make(chan struct{})
	startSuspendKeepAlive(keepAliveStop)

	cleanupSync := func() {
		close(keepAliveStop)
		a.opMu.Unlock()
	}

	tmpZip := filepath.Join(a.root, ".kindle-drop-upload.zip")
	_ = os.Remove(tmpZip)

	rc := http.NewResponseController(w)
	origBody := r.Body
	r.Body = io.NopCloser(&idleDeadlineReader{
		r:       origBody,
		rc:      rc,
		timeout: 30 * time.Second,
	})
	_, _, err := streamUploadToFile(r, tmpZip)
	r.Body = origBody
	_ = rc.SetReadDeadline(time.Time{})
	if err != nil {
		_ = os.Remove(tmpZip)
		cleanupSync()
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if !asyncMode {
		defer cleanupSync()
		defer os.Remove(tmpZip)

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

	if isLegadoRunningFn() {
		_ = os.Remove(tmpZip)
		cleanupSync()
		writeJSONError(w, http.StatusConflict, "检测到开源阅读正在运行，请先在 Kindle 顶部「设置」→「退出开源阅读」后再更新")
		return
	}

	now := time.Now()
	job := &LegadoUpdateJob{
		ID:        fmt.Sprintf("upd-%d", now.UnixNano()),
		Status:    "running",
		Stage:     "unpacking",
		Detail:    "正在准备解压安装包…",
		Progress:  5,
		StartedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	}
	a.setUpdateJob(job)
	snap := a.snapshotUpdateJob()

	go func(jobID, zipPath string) {
		defer cleanupSync()
		defer os.Remove(zipPath)

		res, err := ApplyLegadoUpdateWithProgress(a.root, zipPath, func(stage, detail string, pct int) {
			a.updateJobProgress(jobID, stage, detail, pct)
		})
		if err != nil {
			a.finishUpdateJob(jobID, nil, err)
			return
		}
		platformCleanupWorkerCache()
		a.invalidateStatusCache()
		a.touchActivity()
		a.finishUpdateJob(jobID, &res, nil)
	}(job.ID, tmpZip)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":    true,
		"async": true,
		"job":   snap,
	})
}

func (a *App) handleSelfUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	res, err := checkSelfUpdateFn(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if res.OK {
		a.recordSelfUpdateResult(res)
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleSelfUpdateUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "已有更新或导入操作正在执行，请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	tmpZip := filepath.Join(a.root, ".legado-box-self-upload.zip")
	_ = os.Remove(tmpZip)
	_, _, err := streamUploadToFile(r, tmpZip)
	if err != nil {
		_ = os.Remove(tmpZip)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer os.Remove(tmpZip)

	a.applySelfUpdateAndRestart(w, tmpZip, "")
}

func (a *App) handleSelfUpdateRemote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "已有更新或导入操作正在执行，请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	var req struct {
		URL    string `json:"url"`
		Sha256 string `json:"sha256"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)

	dlURL := strings.TrimSpace(req.URL)
	expectedSha := strings.TrimSpace(req.Sha256)
	if dlURL == "" {
		chk, err := CheckSelfUpdate(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		if !chk.HasUpdate || chk.DownloadURL == "" {
			writeJSONError(w, http.StatusBadRequest, "当前未检测到可用的远程更新包")
			return
		}
		dlURL = chk.DownloadURL
		if expectedSha == "" {
			expectedSha = chk.ExpectedSha256
		}
	}

	tmpZip := filepath.Join(a.root, ".legado-box-self-remote.zip")
	_ = os.Remove(tmpZip)
	if err := DownloadSelfUpdateZip(r.Context(), dlURL, tmpZip); err != nil {
		_ = os.Remove(tmpZip)
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer os.Remove(tmpZip)

	a.applySelfUpdateAndRestart(w, tmpZip, expectedSha)
}

func (a *App) applySelfUpdateAndRestart(w http.ResponseWriter, zipPath, expectedSha string) {
	if err := verifyFileSha256(zipPath, expectedSha); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ApplySelfUpdate(a.root, zipPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()

	a.touchActivity()
	writeJSON(w, http.StatusOK, res)
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = restartSelfFn(a.root, mode)
	}()
}

func (a *App) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()
	a.touchActivity()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"mode":    mode,
		"message": "服务即将重启",
	})
	go func() {
		time.Sleep(80 * time.Millisecond)
		_ = restartSelfFn(a.root, mode)
	}()
}

func (a *App) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var req struct {
		AirplaneMode bool `json:"airplaneMode"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
			return
		}
	}
	msg := "服务即将关闭"
	if req.AirplaneMode {
		msg = "服务即将关闭，并正在开启飞行模式"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"airplaneMode": req.AirplaneMode,
		"message":      msg,
	})
	go func(enableAirplane bool) {
		time.Sleep(200 * time.Millisecond)
		if enableAirplane {
			if err := enableAirplaneModeFn(); err != nil {
				log.Printf("enable airplane mode before shutdown failed: %v", err)
			}
			time.Sleep(150 * time.Millisecond)
		}
		a.triggerShutdown()
	}(req.AirplaneMode)
}
