package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const batchStageTTL = 15 * time.Minute

type batchUpdateRunReq struct {
	Kind           string `json:"kind"` // "box_remote" | "box_local" | "legado_local" | "legado_remote"
	DeviceID       string `json:"deviceId"`
	IP             string `json:"ip"`
	Port           int    `json:"port"`
	URL            string `json:"url"`
	Sha256         string `json:"sha256"`
	StageID        string `json:"stageId"`
	AutoStopLegado bool   `json:"autoStopLegado"`
}

func batchRandomHex(nBytes int) string {
	if nBytes <= 0 {
		nBytes = 8
	}
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

func isZipFileHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [2]byte
	n, err := io.ReadFull(f, hdr[:])
	return err == nil && n == 2 && hdr[0] == 'P' && hdr[1] == 'K'
}

func copyFileLocal(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func (a *App) getBatchStageFile(stageID string) (string, string, bool) {
	id := strings.TrimSpace(stageID)
	if id == "" {
		return "", "", false
	}
	a.batchStageMu.Lock()
	defer a.batchStageMu.Unlock()
	if a.batchStageID == "" || a.batchStageID != id || a.batchStagePath == "" {
		return "", "", false
	}
	if time.Since(a.batchStageAt) > batchStageTTL {
		_ = os.Remove(a.batchStagePath)
		a.batchStageID = ""
		a.batchStagePath = ""
		a.batchStageName = ""
		a.batchStageSize = 0
		return "", "", false
	}
	st, err := os.Stat(a.batchStagePath)
	if err != nil || st.Size() <= 0 {
		return "", "", false
	}
	return a.batchStagePath, a.batchStageName, true
}

func (a *App) clearBatchStage(stageID string) {
	id := strings.TrimSpace(stageID)
	a.batchStageMu.Lock()
	defer a.batchStageMu.Unlock()
	if id != "" && a.batchStageID != "" && a.batchStageID != id {
		return
	}
	if a.batchStagePath != "" {
		_ = os.Remove(a.batchStagePath)
	}
	a.batchStageID = ""
	a.batchStagePath = ""
	a.batchStageName = ""
	a.batchStageSize = 0
	a.batchStageAt = time.Time{}
}

func (a *App) handlePeerLegadoStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	if !isLegadoRunningFn() {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"legadoRunning": false,
			"message":       "开源阅读未在运行",
		})
		return
	}
	a.handleLegadoStop(w, r)
}

func (a *App) handleBatchUpdateStage(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.touchActivity()
		tmpPath := filepath.Join(a.root, ".legado-box-batch-stage.zip")
		_ = os.Remove(tmpPath)
		fn, n, err := streamUploadToFile(r, tmpPath)
		if err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if n <= 0 || !isZipFileHeader(tmpPath) {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, "请上传有效的 .zip 安装包")
			return
		}
		if strings.TrimSpace(fn) == "" {
			fn = "update.zip"
		}
		id := batchRandomHex(8)
		a.batchStageMu.Lock()
		a.batchStageID = id
		a.batchStagePath = tmpPath
		a.batchStageName = fn
		a.batchStageSize = n
		a.batchStageAt = time.Now()
		a.batchStageMu.Unlock()

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"stageId":  id,
			"filename": fn,
			"size":     n,
		})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("stageId"))
		a.clearBatchStage(id)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST 或 DELETE")
	}
}

func (a *App) handleBatchUpdateRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req batchUpdateRunReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	req.Kind = strings.TrimSpace(req.Kind)
	req.DeviceID = strings.TrimSpace(req.DeviceID)
	req.IP = strings.TrimSpace(req.IP)
	req.URL = strings.TrimSpace(req.URL)
	req.Sha256 = strings.TrimSpace(req.Sha256)
	req.StageID = strings.TrimSpace(req.StageID)

	if req.Kind != "box_remote" && req.Kind != "box_local" && req.Kind != "legado_local" && req.Kind != "legado_remote" {
		writeJSONError(w, http.StatusBadRequest, "不支持的更新类型")
		return
	}

	selfID := a.getDeviceID()
	isSelf := req.DeviceID == "self" || (req.DeviceID != "" && selfID != "" && req.DeviceID == selfID)
	if isSelf {
		a.runBatchUpdateSelf(w, r, req)
		return
	}
	a.runBatchUpdatePeer(w, r, req)
}

func (a *App) runBatchUpdateSelf(w http.ResponseWriter, r *http.Request, req batchUpdateRunReq) {
	switch req.Kind {
	case "box_remote":
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "已有更新或导入操作正在执行，请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		dlURL := req.URL
		expectedSha := req.Sha256
		if dlURL == "" {
			chk, err := checkSelfUpdateFn(r.Context())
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

	case "box_local":
		stagePath, _, ok := a.getBatchStageFile(req.StageID)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "暂存安装包不存在或已过期，请重新选择")
			return
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "已有更新或导入操作正在执行，请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		tmpZip := filepath.Join(a.root, ".legado-box-self-batch.zip")
		_ = os.Remove(tmpZip)
		if err := copyFileLocal(stagePath, tmpZip); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer os.Remove(tmpZip)
		a.clearBatchStage(req.StageID)
		a.applySelfUpdateAndRestart(w, tmpZip, "")

	case "legado_local":
		stagePath, _, ok := a.getBatchStageFile(req.StageID)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "暂存安装包不存在或已过期，请重新选择")
			return
		}
		if req.AutoStopLegado && isLegadoRunningFn() {
			a.legadoCtrlMu.Lock()
			_, stopErr := stopLegadoFn(a.root)
			a.legadoCtrlMu.Unlock()
			if stopErr != nil {
				writeLegadoControlError(w, stopErr)
				return
			}
			_ = a.IngestLocalReadingTime()
			_, _ = a.FlushPendingReadingTime()
			a.invalidateStatusCache()
			a.notifySyncLifecycle()
			a.notifyReceiptWatch()
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "已有更新或回退操作正在执行，请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		res, err := ApplyLegadoUpdate(a.root, stagePath)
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

	case "legado_remote":
		if req.AutoStopLegado && isLegadoRunningFn() {
			a.legadoCtrlMu.Lock()
			_, stopErr := stopLegadoFn(a.root)
			a.legadoCtrlMu.Unlock()
			if stopErr != nil {
				writeLegadoControlError(w, stopErr)
				return
			}
			_ = a.IngestLocalReadingTime()
			_, _ = a.FlushPendingReadingTime()
			a.invalidateStatusCache()
			a.notifySyncLifecycle()
			a.notifyReceiptWatch()
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "已有更新或回退操作正在执行，请稍后再试")
			return
		}
		if isLegadoRunningFn() {
			a.opMu.Unlock()
			writeJSONError(w, http.StatusConflict, "检测到开源阅读正在运行，请先退出后再更新")
			return
		}
		keepAliveStop := make(chan struct{})
		startSuspendKeepAlive(keepAliveStop)
		cleanup := func() {
			close(keepAliveStop)
			a.opMu.Unlock()
		}
		defer cleanup()

		dlURL := req.URL
		expectedSha := req.Sha256
		var assetSize int64
		if dlURL == "" {
			chk, err := checkLegadoRemoteFn(r.Context(), ReadLegadoVersion(a.root))
			if err != nil {
				writeJSONError(w, http.StatusBadGateway, "无法连接 CNB 下载源，请改用本地安装包更新: "+err.Error())
				return
			}
			if chk.DownloadURL == "" {
				writeJSONError(w, http.StatusBadRequest, "CNB 仓库暂无可用的远程安装包")
				return
			}
			dlURL = chk.DownloadURL
			if expectedSha == "" {
				expectedSha = chk.ExpectedSha256
			}
			assetSize = chk.AssetSize
		}
		if !isAllowedLegadoRemoteURL(dlURL) {
			writeJSONError(w, http.StatusBadRequest, "不支持的开源阅读下载地址（仅支持 CNB 下载源）")
			return
		}
		if err := checkDiskSpaceForLegadoRemote(a.root, assetSize); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		tmpZip := filepath.Join(a.root, ".kindle-legado-batch-remote.zip")
		_ = os.Remove(tmpZip)
		if err := downloadLegadoRemoteFn(r.Context(), dlURL, tmpZip, nil); err != nil {
			_ = os.Remove(tmpZip)
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		defer os.Remove(tmpZip)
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
	}
}

func (a *App) resolveBatchPeerTarget(deviceID, reqIP string, reqPort int) (ip string, port int, peerToken string) {
	ip = strings.TrimSpace(reqIP)
	port = reqPort
	for _, kp := range a.listKnownPeers() {
		if (deviceID != "" && kp.DeviceID == deviceID) || (deviceID == "" && ip != "" && kp.IP == ip) {
			if ip == "" {
				ip = strings.TrimSpace(kp.IP)
			}
			if port <= 0 {
				port = kp.Port
			}
			peerToken = strings.TrimSpace(kp.PeerToken)
			break
		}
	}
	if port <= 0 {
		port = 9527
	}
	return ip, port, peerToken
}

func (a *App) handlePeerRelayResponse(w http.ResponseWriter, deviceID string, resp *http.Response) (map[string]any, bool) {
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var parsed map[string]any
	_ = json.Unmarshal(bodyBytes, &parsed)

	if resp.StatusCode == http.StatusUnauthorized {
		if deviceID != "" {
			a.clearPeerToken(deviceID)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":       false,
			"needsPin": true,
			"error":    "需要重新验证目标 Kindle 的 4 位验证码",
		})
		return nil, false
	}
	if resp.StatusCode == http.StatusNotFound {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":          false,
			"unsupported": true,
			"error":       "该设备当前 LegadoBox 版本暂不支持中继批量更新，请先单独升级一次",
		})
		return nil, false
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := ""
		if parsed != nil {
			if e, ok := parsed["error"].(string); ok {
				msg = strings.TrimSpace(e)
			}
		}
		if msg == "" {
			msg = fmt.Sprintf("目标设备返回错误 (HTTP %d)", resp.StatusCode)
		}
		writeJSONError(w, resp.StatusCode, msg)
		return nil, false
	}
	return parsed, true
}

func (a *App) relayFileToPeer(
	w http.ResponseWriter,
	r *http.Request,
	targetURL, stagePath, filename, peerToken, deviceID string,
	timeout time.Duration,
) (map[string]any, bool) {
	f, err := os.Open(stagePath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}

	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, f)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	httpReq.ContentLength = st.Size()
	httpReq.Header.Set("Content-Type", "application/octet-stream")
	if strings.TrimSpace(filename) != "" {
		httpReq.Header.Set("X-Filename", filename)
	}
	a.setPeerAuthHeaders(httpReq, peerToken)

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("连接目标 Kindle 失败: %v", err))
		return nil, false
	}
	defer resp.Body.Close()
	return a.handlePeerRelayResponse(w, deviceID, resp)
}

func (a *App) runBatchUpdatePeer(w http.ResponseWriter, r *http.Request, req batchUpdateRunReq) {
	ip, port, peerToken := a.resolveBatchPeerTarget(req.DeviceID, req.IP, req.Port)
	if ip == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少目标设备 IP")
		return
	}
	baseURL := fmt.Sprintf("http://%s", net.JoinHostPort(ip, strconv.Itoa(port)))

	switch req.Kind {
	case "box_remote":
		payload, _ := json.Marshal(map[string]string{
			"url":    req.URL,
			"sha256": req.Sha256,
		})
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/api/sync/peer/self-update/remote", bytes.NewReader(payload))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")
		a.setPeerAuthHeaders(httpReq, peerToken)
		client := &http.Client{Timeout: 180 * time.Second}
		resp, err := client.Do(httpReq)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("连接目标 Kindle 失败: %v", err))
			return
		}
		defer resp.Body.Close()
		parsed, ok := a.handlePeerRelayResponse(w, req.DeviceID, resp)
		if !ok {
			return
		}
		if parsed == nil {
			parsed = map[string]any{"ok": true}
		}
		writeJSON(w, http.StatusOK, parsed)

	case "box_local":
		stagePath, stageName, ok := a.getBatchStageFile(req.StageID)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "暂存安装包不存在或已过期，请重新选择")
			return
		}
		parsed, ok := a.relayFileToPeer(w, r, baseURL+"/api/sync/peer/self-update", stagePath, stageName, peerToken, req.DeviceID, 180*time.Second)
		if !ok {
			return
		}
		if parsed == nil {
			parsed = map[string]any{"ok": true}
		}
		writeJSON(w, http.StatusOK, parsed)

	case "legado_local":
		stagePath, stageName, ok := a.getBatchStageFile(req.StageID)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "暂存安装包不存在或已过期，请重新选择")
			return
		}
		if req.AutoStopLegado {
			stopReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/api/sync/peer/legado/stop", nil)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			a.setPeerAuthHeaders(stopReq, peerToken)
			stopClient := &http.Client{Timeout: 20 * time.Second}
			stopResp, err := stopClient.Do(stopReq)
			if err != nil {
				writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("停止目标阅读器失败: %v", err))
				return
			}
			_, stopOK := a.handlePeerRelayResponse(w, req.DeviceID, stopResp)
			_ = stopResp.Body.Close()
			if !stopOK {
				return
			}
		}
		parsed, ok := a.relayFileToPeer(w, r, baseURL+"/api/sync/peer/legado/update", stagePath, stageName, peerToken, req.DeviceID, 240*time.Second)
		if !ok {
			return
		}
		if parsed == nil {
			parsed = map[string]any{"ok": true}
		}
		writeJSON(w, http.StatusOK, parsed)

	case "legado_remote":
		if req.AutoStopLegado {
			stopReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/api/sync/peer/legado/stop", nil)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			a.setPeerAuthHeaders(stopReq, peerToken)
			stopClient := &http.Client{Timeout: 20 * time.Second}
			stopResp, err := stopClient.Do(stopReq)
			if err != nil {
				writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("停止目标阅读器失败: %v", err))
				return
			}
			_, stopOK := a.handlePeerRelayResponse(w, req.DeviceID, stopResp)
			_ = stopResp.Body.Close()
			if !stopOK {
				return
			}
		}
		payload, _ := json.Marshal(map[string]string{
			"url":    req.URL,
			"sha256": req.Sha256,
		})
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/api/sync/peer/legado/remote-update", bytes.NewReader(payload))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")
		a.setPeerAuthHeaders(httpReq, peerToken)
		client := &http.Client{Timeout: 300 * time.Second}
		resp, err := client.Do(httpReq)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("连接目标 Kindle 失败: %v", err))
			return
		}
		defer resp.Body.Close()
		parsed, ok := a.handlePeerRelayResponse(w, req.DeviceID, resp)
		if !ok {
			return
		}
		if parsed == nil {
			parsed = map[string]any{"ok": true}
		}
		writeJSON(w, http.StatusOK, parsed)
	}
}
