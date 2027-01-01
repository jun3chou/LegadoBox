package main

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type StatusResponse struct {
	OK                    bool              `json:"ok"`
	Version               string            `json:"version"`
	UIHash                string            `json:"uiHash,omitempty"`
	BootID                string            `json:"bootId,omitempty"`
	DeviceName            string            `json:"deviceName"`
	Port                  int               `json:"port"`
	LegadoVersion         string            `json:"legadoVersion"`
	LegadoRunning         bool              `json:"legadoRunning"`
	FreeBytes             uint64            `json:"freeBytes"`
	TotalBytes            uint64            `json:"totalBytes"`
	Mode                  string            `json:"mode"`
	IdleTimeoutSec        int64             `json:"idleTimeoutSec"`
	IdleRemainingSec      int64             `json:"idleRemainingSec"`
	RequirePin            bool              `json:"requirePin"`
	SourcesCount          int               `json:"sourcesCount"`
	ShelfCount            int               `json:"shelfCount"`
	FinishedCount         int               `json:"finishedCount"`
	TotalAnnotationsCount int               `json:"totalAnnotationsCount"`
	RecentBook            *ShelfBook        `json:"recentBook,omitempty"`
	ReadingTime           ReadingTime       `json:"readingTime"`
	InboxBooksCount       int               `json:"inboxBooksCount"`
	LegadoBooksCount      int               `json:"legadoBooksCount"`
	DocumentsBooksCount   int               `json:"documentsBooksCount"`
	WallpapersCount       int               `json:"wallpapersCount"`
	CustomFontsCount      int               `json:"customFontsCount"`
	DeviceID              string            `json:"deviceId,omitempty"`
	DeviceAlias           string            `json:"deviceAlias,omitempty"`
	SerialTail            string            `json:"serialTail,omitempty"`
	KnownPeersCount       int               `json:"knownPeersCount,omitempty"`
	LanSyncEnabled        bool              `json:"lanSyncEnabled,omitempty"`
	PendingReadingFlush   bool              `json:"pendingReadingFlush,omitempty"`
	SelfUpdate            *SelfUpdateStatus `json:"selfUpdate,omitempty"`
	Medals                *MedalState       `json:"medals,omitempty"`
	SystemTelemetry
}

type FileEntry struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Size        int64  `json:"size"`
	ModTime     int64  `json:"modTime"`
	Builtin     bool   `json:"builtin,omitempty"`
	Active      bool   `json:"active,omitempty"`
	Scope       string `json:"scope,omitempty"`
	RoleHint    string `json:"roleHint,omitempty"`
	Protected   bool   `json:"protected,omitempty"`
}

type SourceSummary struct {
	Index        int      `json:"index"`
	Source       string   `json:"source,omitempty"`
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	Group        string   `json:"group"`
	Comment      string   `json:"comment,omitempty"`
	Enabled      bool     `json:"enabled"`
	HasReview    bool     `json:"hasReview,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleIndex)
	mux.HandleFunc("/assets/", a.handleWebAsset)
	mux.HandleFunc("/manifest.json", a.handleManifest)
	mux.HandleFunc("/icon.svg", a.handleIconSVG)
	mux.HandleFunc("/api/auth/status", a.handleAuthStatus)
	mux.HandleFunc("/api/auth/verify", a.handleAuthVerify)
	mux.HandleFunc("/api/auth/pair", a.handleAuthPair)
	mux.HandleFunc("/api/auth/pair-code", a.requireAuth(a.handleAuthPairCode))
	mux.HandleFunc("/api/auth/ticket", a.handleAuthTicket)
	mux.HandleFunc("/api/auth/logout", a.handleAuthLogout)
	mux.HandleFunc("/api/health", a.handleHealth)
	mux.HandleFunc("/api/settings/security", a.requireAuth(a.handleSecuritySettings))
	mux.HandleFunc("/api/settings/security/clients", a.requireAuth(a.handleSecurityClients))
	mux.HandleFunc("/api/status", a.requireAuth(a.handleStatus))
	mux.HandleFunc("/api/reading-stats", a.requireAuth(a.handleReadingStats))
	mux.HandleFunc("/api/reading-stats/book/delete", a.requireAuth(a.handleDeleteReadingBook))
	mux.HandleFunc("/api/reading-stubs", a.requireAuth(a.handleReadingStubs))
	mux.HandleFunc("/api/medals/state", a.requireAuth(a.handleMedalState))
	mux.HandleFunc("/api/reading-import/status", a.requireAuth(a.handleReadingImportStatus))
	mux.HandleFunc("/api/reading-import/preview", a.requireAuth(a.handleReadingImportPreview))
	mux.HandleFunc("/api/reading-import/apply", a.requireAuth(a.handleReadingImportApply))
	mux.HandleFunc("/api/reading-import/rematch", a.requireAuth(a.handleReadingImportRematch))
	mux.HandleFunc("/api/reading-import/remove", a.requireAuth(a.handleReadingImportRemove))
	mux.HandleFunc("/api/reading-import/rollback", a.requireAuth(a.handleReadingImportRollback))
	mux.HandleFunc("/api/reading-import/delete-backup", a.requireAuth(a.handleReadingImportDeleteBackup))
	mux.HandleFunc("/api/reading-import/koreader/local", a.requireAuth(a.handleReadingImportKOReaderLocal))
	mux.HandleFunc("/api/reading-import/koreader/preview", a.requireAuth(a.handleReadingImportKOReaderPreview))
	mux.HandleFunc("/api/reading-import/kindle/preview", a.requireAuth(a.handleReadingImportKindlePreview))
	mux.HandleFunc("/api/reading-import/export", a.requireAuth(a.handleReadingImportExport))
	mux.HandleFunc("/api/qr.png", a.requireAuth(a.handleQRPng))
	mux.HandleFunc("/api/show-qr", a.requireAuth(a.handleShowQR))
	mux.HandleFunc("/api/screenshot", a.requireAuth(a.handleScreenshot))
	mux.HandleFunc("/api/mode", a.requireAuth(a.handleMode))
	mux.HandleFunc("/api/books", a.requireAuth(a.handleBooks))
	mux.HandleFunc("/api/books/import", a.requireAuth(a.handleBooksImport))
	mux.HandleFunc("/api/books/download", a.requireAuth(a.handleBookDownload))
	mux.HandleFunc("/api/shelf", a.requireAuth(a.handleShelf))
	mux.HandleFunc("/api/shelf/bookcase", a.requireAuth(a.handleBookcase))
	mux.HandleFunc("/api/shelf/batch", a.requireAuth(a.handleShelfBatch))
	mux.HandleFunc("/api/shelf/colors", a.requireAuth(a.handleShelfColors))
	mux.HandleFunc("/api/shelf/edit", a.requireAuth(a.handleShelfEdit))
	mux.HandleFunc("/api/shelf/finished", a.requireAuth(a.handleShelfFinished))
	mux.HandleFunc("/api/shelf/cover", a.requireAuth(a.handleShelfCover))
	mux.HandleFunc("/api/shelf/cover/reset", a.requireAuth(a.handleShelfCoverReset))
	mux.HandleFunc("/api/shelf/download", a.requireAuth(a.handleShelfDownload))
	mux.HandleFunc("/api/shelf/annotations", a.requireAuth(a.handleShelfAnnotations))
	mux.HandleFunc("/api/reader/repair", a.requireAuth(a.handleNativeRepair))
	mux.HandleFunc("/api/reader/outlines", a.requireAuth(a.handleReaderOutlines))
	mux.HandleFunc("/api/reader/bundle", a.requireAuth(a.handleReaderBundle))
	mux.HandleFunc("/api/reader/file", a.requireAuth(a.handleReaderFile))
	mux.HandleFunc("/api/reader/sync", a.requireAuth(a.handleReaderSync))
	mux.HandleFunc("/api/shelf/refresh-catalog", a.requireAuth(a.handleShelfRefreshCatalog))
	mux.HandleFunc("/api/shelf/refresh-skip", a.requireAuth(a.handleShelfSetRefreshSkip))
	mux.HandleFunc("/api/shelf/export-cached", a.requireAuth(a.handleShelfExportCached))
	mux.HandleFunc("/api/shelf/export-cached/download", a.requireAuth(a.handleShelfExportCachedDownload))
	mux.HandleFunc("/api/shelf/cloud-download", a.requireAuth(a.handleShelfCloudDownload))
	mux.HandleFunc("/api/shelf/switch-sources", a.requireAuth(a.handleShelfSwitchSources))
	mux.HandleFunc("/api/shelf/switch-prepare", a.requireAuth(a.handleShelfSwitchPrepare))
	mux.HandleFunc("/api/shelf/switch-apply", a.requireAuth(a.handleShelfSwitchApply))
	mux.HandleFunc("/api/shelf/batch-switch", a.requireAuth(a.handleShelfBatchSwitch))
	mux.HandleFunc("/api/annotations", a.requireAuth(a.handleAllAnnotations))
	mux.HandleFunc("/api/android-books", a.requireAuth(a.handleAndroidBooksList))
	mux.HandleFunc("/api/android-books/import", a.requireAuth(a.handleAndroidBooksImport))
	mux.HandleFunc("/api/android-books/upload", a.requireAuth(a.handleAndroidBooksUpload))
	mux.HandleFunc("/api/android-books/download-all", a.requireAuth(a.handleAndroidBooksDownloadAll))
	mux.HandleFunc("/api/exchange/preview", a.requireAuth(a.handleShelfExchangePreview))
	mux.HandleFunc("/api/exchange/apply", a.requireAuth(a.handleShelfExchangeApply))
	mux.HandleFunc("/api/exchange/export", a.requireAuth(a.handleShelfExchangeExport))
	mux.HandleFunc("/api/exchange/download", a.requireAuth(a.handleShelfExchangeDownload))
	mux.HandleFunc("/api/webdav-config", a.requireAuth(a.handleWebDavConfig))
	mux.HandleFunc("/api/webdav/sync", a.requireAuth(a.handleWebDavManualSync))
	mux.HandleFunc("/api/sources", a.requireAuth(a.handleSources))
	mux.HandleFunc("/api/sources/batch", a.requireAuth(a.handleSourcesBatch))
	mux.HandleFunc("/api/sources/test", a.requireAuth(a.handleSourceTest))
	mux.HandleFunc("/api/sources/import", a.requireAuth(a.handleSourcesImport))
	mux.HandleFunc("/api/search/sources", a.requireAuth(a.handleSearchSources))
	mux.HandleFunc("/api/search", a.requireAuth(a.handleBookSearch))
	mux.HandleFunc("/api/search/preview-link", a.requireAuth(a.handleBookSearchPreviewLink))
	mux.HandleFunc("/api/search/detail", a.requireAuth(a.handleBookSearchDetail))
	mux.HandleFunc("/api/search/toc", a.requireAuth(a.handleBookSearchToc))
	mux.HandleFunc("/api/search/add", a.requireAuth(a.handleBookSearchAdd))
	mux.HandleFunc("/api/zlib/status", a.requireAuth(a.handleZLibStatus))
	mux.HandleFunc("/api/zlib/probe", a.requireAuth(a.handleZLibProbe))
	mux.HandleFunc("/api/zlib/login", a.requireAuth(a.handleZLibLogin))
	mux.HandleFunc("/api/zlib/config", a.requireAuth(a.handleZLibConfig))
	mux.HandleFunc("/api/zlib/logout", a.requireAuth(a.handleZLibLogout))
	mux.HandleFunc("/api/zlib/search", a.requireAuth(a.handleZLibSearch))
	mux.HandleFunc("/api/zlib/detail", a.requireAuth(a.handleZLibDetail))
	mux.HandleFunc("/api/zlib/comments", a.requireAuth(a.handleZLibComments))
	mux.HandleFunc("/api/zlib/downloaded", a.requireAuth(a.handleZLibDownloaded))
	mux.HandleFunc("/api/zlib/download", a.requireAuth(a.handleZLibDownload))
	mux.HandleFunc("/api/zlib/download/status", a.requireAuth(a.handleZLibDownloadStatus))
	mux.HandleFunc("/api/zlib/download/cancel", a.requireAuth(a.handleZLibDownloadCancel))
	mux.HandleFunc("/api/zlib/cover", a.requireAuth(a.handleZLibCover))
	mux.HandleFunc("/api/kmoe/status", a.requireAuth(a.handleKmoeStatus))
	mux.HandleFunc("/api/kmoe/probe", a.requireAuth(a.handleKmoeProbe))
	mux.HandleFunc("/api/kmoe/login", a.requireAuth(a.handleKmoeLogin))
	mux.HandleFunc("/api/kmoe/config", a.requireAuth(a.handleKmoeConfig))
	mux.HandleFunc("/api/kmoe/logout", a.requireAuth(a.handleKmoeLogout))
	mux.HandleFunc("/api/kmoe/search", a.requireAuth(a.handleKmoeSearch))
	mux.HandleFunc("/api/kmoe/followed", a.requireAuth(a.handleKmoeFollowed))
	mux.HandleFunc("/api/kmoe/comic", a.requireAuth(a.handleKmoeComic))
	mux.HandleFunc("/api/kmoe/download", a.requireAuth(a.handleKmoeDownload))
	mux.HandleFunc("/api/kmoe/download/status", a.requireAuth(a.handleKmoeDownloadStatus))
	mux.HandleFunc("/api/kmoe/download/cancel", a.requireAuth(a.handleKmoeDownloadCancel))
	mux.HandleFunc("/api/kmoe/cover", a.requireAuth(a.handleKmoeCover))
	mux.HandleFunc("/api/webdav-books/status", a.requireAuth(a.handleWebDavBooksStatus))
	mux.HandleFunc("/api/webdav-books/source/test", a.requireAuth(a.handleWebDavBooksSourceTest))
	mux.HandleFunc("/api/webdav-books/source/save", a.requireAuth(a.handleWebDavBooksSourceSave))
	mux.HandleFunc("/api/webdav-books/source/delete", a.requireAuth(a.handleWebDavBooksSourceDelete))
	mux.HandleFunc("/api/webdav-books/source/reorder", a.requireAuth(a.handleWebDavBooksSourceReorder))
	mux.HandleFunc("/api/webdav-books/active", a.requireAuth(a.handleWebDavBooksActive))
	mux.HandleFunc("/api/webdav-books/list", a.requireAuth(a.handleWebDavBooksList))
	mux.HandleFunc("/api/webdav-books/download", a.requireAuth(a.handleWebDavBooksDownload))
	mux.HandleFunc("/api/webdav-books/download/status", a.requireAuth(a.handleWebDavBooksDownloadStatus))
	mux.HandleFunc("/api/webdav-books/download/cancel", a.requireAuth(a.handleWebDavBooksDownloadCancel))
	mux.HandleFunc("/api/update", a.requireAuth(a.handleUpdate))
	mux.HandleFunc("/api/update/status", a.requireAuth(a.handleUpdateStatus))
	mux.HandleFunc("/api/legado/remote-check", a.requireAuth(a.handleLegadoRemoteCheck))
	mux.HandleFunc("/api/legado/remote-update", a.requireAuth(a.handleLegadoRemoteUpdate))
	mux.HandleFunc("/api/legado/start", a.requireAuth(a.handleLegadoStart))
	mux.HandleFunc("/api/legado/stop", a.requireAuth(a.handleLegadoStop))
	mux.HandleFunc("/api/legado/autostart", a.requireAuth(a.handleLegadoAutoStart))
	mux.HandleFunc("/api/legado/storage", a.requireAuth(a.handleLegadoStorage))
	mux.HandleFunc("/api/legado/exports/download", a.requireAuth(a.handleLegadoExportsDownload))
	mux.HandleFunc("/api/device/light", a.requireAuth(a.handleDeviceLight))
	mux.HandleFunc("/api/device/refresh", a.requireAuth(a.handleDeviceRefresh))
	mux.HandleFunc("/api/device/lock", a.requireAuth(a.handleDeviceLock))
	mux.HandleFunc("/api/device/ble-turn", a.requireAuth(a.handleBLETurn))
	mux.HandleFunc("/api/device/turn-page", a.requireAuth(a.handleDeviceTurnPage))
	mux.HandleFunc("/api/device/button-mapper", a.requireAuth(a.handleDeviceButtonMapper))
	mux.HandleFunc("/api/local/legado-turn-page", a.handleLocalLegadoTurnPage)
	mux.HandleFunc("/api/battery/history", a.requireAuth(a.handleBatteryHistory))
	mux.HandleFunc("/api/wallpapers", a.requireAuth(a.handleWallpapers))
	mux.HandleFunc("/api/wallpapers/file", a.requireAuth(a.handleWallpaperFile))
	mux.HandleFunc("/api/wallpapers/receipt-auto", a.requireAuth(a.handleWallpaperReceiptAuto))
	mux.HandleFunc("/api/wallpapers/calendar-auto", a.requireAuth(a.handleWallpaperCalendarAuto))
	mux.HandleFunc("/api/wallpapers/system-screensaver", a.requireAuth(a.handleWallpaperSystemScreensaver))
	mux.HandleFunc("/api/fonts", a.requireAuth(a.handleFonts))
	mux.HandleFunc("/api/fonts/file", a.requireAuth(a.handleFontFile))
	mux.HandleFunc("/api/dictionary/native", a.requireAuth(a.handleDictionaryNative))
	mux.HandleFunc("/api/dictionary/native/upload", a.requireAuth(a.handleDictionaryNativeUpload))
	mux.HandleFunc("/api/dictionary/native/action", a.requireAuth(a.handleDictionaryNativeAction))
	mux.HandleFunc("/api/dictionary/native/inbox", a.requireAuth(a.handleDictionaryNativeInbox))
	mux.HandleFunc("/api/vocabulary", a.requireAuth(a.handleVocabulary))
	mux.HandleFunc("/api/files", a.requireAuth(a.handleFilesList))
	mux.HandleFunc("/api/files/mkdir", a.requireAuth(a.handleFilesMkdir))
	mux.HandleFunc("/api/files/upload", a.requireAuth(a.handleFilesUpload))
	mux.HandleFunc("/api/files/download", a.requireAuth(a.handleFilesDownload))
	mux.HandleFunc("/api/files/preview", a.requireAuth(a.handleFilesPreview))
	mux.HandleFunc("/api/files/rename", a.requireAuth(a.handleFilesRename))
	mux.HandleFunc("/api/files/move", a.requireAuth(a.handleFilesMove))
	mux.HandleFunc("/api/files/delete", a.requireAuth(a.handleFilesDelete))
	mux.HandleFunc("/api/release-notes", a.requireAuth(a.handleReleaseNotes))
	mux.HandleFunc("/api/self-update/check", a.requireAuth(a.handleSelfUpdateCheck))
	mux.HandleFunc("/api/self-update", a.requireAuth(a.handleSelfUpdateUpload))
	mux.HandleFunc("/api/self-update/remote", a.requireAuth(a.handleSelfUpdateRemote))
	mux.HandleFunc("/api/restart", a.requireAuth(a.handleRestart))
	mux.HandleFunc("/api/shutdown", a.requireAuth(a.handleShutdown))

	mux.HandleFunc("/webdav", a.handleWebDav)
	mux.HandleFunc("/webdav/", a.handleWebDav)
	mux.HandleFunc("/api/sync/info", a.handleSyncInfo)
	mux.HandleFunc("/api/sync/peer/pair", a.handlePeerPair)
	mux.HandleFunc("/api/sync/peer/trust", a.requireSyncPeerAuth(a.handlePeerTrust))
	mux.HandleFunc("/api/sync/peer/handoff", a.requireSyncPeerAuth(a.handlePeerHandoff))
	mux.HandleFunc("/api/sync/peer/reading-merge", a.requireSyncPeerAuth(a.handlePeerReadingMerge))
	mux.HandleFunc("/api/sync/peer/webdav-manifest", a.requireSyncPeerAuth(a.handlePeerWebDavManifest))
	mux.HandleFunc("/api/sync/peer/webdav-file", a.requireSyncPeerAuth(a.handlePeerWebDavFile))
	mux.HandleFunc("/api/sync/peer/legado/stop", a.requireSyncPeerAuth(a.handlePeerLegadoStop))
	mux.HandleFunc("/api/sync/peer/self-update", a.requireSyncPeerAuth(a.handleSelfUpdateUpload))
	mux.HandleFunc("/api/sync/peer/self-update/remote", a.requireSyncPeerAuth(a.handleSelfUpdateRemote))
	mux.HandleFunc("/api/sync/peer/legado/update", a.requireSyncPeerAuth(a.handleUpdate))
	mux.HandleFunc("/api/sync/peer/legado/remote-update", a.requireSyncPeerAuth(a.handleLegadoRemoteUpdate))
	mux.HandleFunc("/api/batch-update/stage", a.requireAuth(a.handleBatchUpdateStage))
	mux.HandleFunc("/api/batch-update/run", a.requireAuth(a.handleBatchUpdateRun))
	mux.HandleFunc("/api/sync/config", a.requireAuth(a.handleSyncConfig))
	mux.HandleFunc("/api/sync/apply-legado-webdav", a.requireAuth(a.handleApplyLegadoWebDav))
	mux.HandleFunc("/api/sync/peers", a.requireAuth(a.handleSyncPeers))
	mux.HandleFunc("/api/sync/peers/pair", a.requireAuth(a.handleSyncPairPeer))
	mux.HandleFunc("/api/sync/peers/handoff", a.requireAuth(a.handleSyncPeerHandoff))
	mux.HandleFunc("/api/sync/library-check", a.requireAuth(a.handleLibraryCheck))
	mux.HandleFunc("/api/sync/cloud-library", a.requireAuth(a.handleCloudLibrary))
	mux.HandleFunc("/api/sync/cloud-library/cover", a.requireAuth(a.handleCloudCover))
	mux.HandleFunc("/api/sync/run", a.requireAuth(a.handleSyncRun))
	return gzipMiddleware(mux)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"bootId":   a.bootID,
		"deviceId": a.getDeviceID(),
		"version":  AppVersion,
		"mode":     mode,
	})
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.maybeTriggerAutoSelfUpdate()
	initWebAssets()
	status := a.snapshotStatus()
	status.readChargingCurrent()
	status.UIHash = webUIHash
	writeJSON(w, http.StatusOK, status)
}

func (a *App) handleReadingStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shelf, _ := shelfForDisplay(a.root)
	stats, devices, pendingFlush := a.getMergedReadingStatsWithShelf(time.Now(), shelf)
	writeJSON(w, http.StatusOK, struct {
		ReadingStatsResponse
		Devices      []DeviceReadingSummary `json:"devices,omitempty"`
		PendingFlush bool                   `json:"pendingFlush,omitempty"`
	}{
		ReadingStatsResponse: stats,
		Devices:              devices,
		PendingFlush:         pendingFlush,
	})
}

func (a *App) handleMedalState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"medals": a.getMedalState(),
		})
	case http.MethodPost:
		var req MedalState
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		updated, err := a.mergeMedalState(req)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"medals": updated,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET/POST")
	}
}

func (a *App) resolveAccessIP(r *http.Request) string {
	ip := strings.TrimSpace(platformWlanIP())
	if ip != "" {
		return ip
	}
	if r != nil && strings.TrimSpace(r.Host) != "" {
		if host, _, err := net.SplitHostPort(r.Host); err == nil && host != "" {
			return host
		}
		return strings.TrimSpace(r.Host)
	}
	return "0.0.0.0"
}

func (a *App) buildQRCard(r *http.Request, forceNewPair bool) (urlStr, altURL, pin string, pngBytes []byte, err error) {
	ip := a.resolveAccessIP(r)
	urlStr = fmt.Sprintf("http://%s:%d", ip, a.port)
	altURL = fmt.Sprintf("%s:%d", a.mdnsHostName(), a.port)
	pin = a.currentPin()
	qrData := urlStr
	if pin != "" && !isUnresolvedQRURL(urlStr) {
		if code, _ := a.getOrIssueActivePairCode(defaultPairCodeTTL, forceNewPair); code != "" {
			qrData = urlStr + "/?pair=" + code
		}
	}
	pngBytes, err = RenderQRCardPNGWithOptions(qrData, urlStr, altURL, pin)
	return
}

func (a *App) handleQRPng(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	forceNew := r.URL.Query().Get("refresh") == "1"
	_, _, _, pngBytes, err := a.buildQRCard(r, forceNew)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pngBytes)
}

func (a *App) handleShowQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	urlStr, altURL, pin, pngBytes, err := a.buildQRCard(r, false)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	qrPath := "/tmp/legado-box-qr.png"
	if err := os.WriteFile(qrPath, pngBytes, 0o644); err == nil {
		platformShowQR(qrPath, urlStr, pin)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"url":     urlStr,
		"mdnsUrl": "http://" + altURL,
	})
}

var captureScreenshotFn = platformCaptureScreenshot

func (a *App) handleScreenshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	pngBytes, err := captureScreenshotFn()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("截取 Kindle 屏幕失败: %v", err))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("download") == "1" {
		fname := fmt.Sprintf("kindle-screenshot-%s.png", time.Now().Format("20060102-150405"))
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fname}))
	}
	_, _ = w.Write(pngBytes)
}

func (a *App) handleMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	mode := r.URL.Query().Get("mode")
	if mode != "manual" && mode != "daemon" {
		writeJSONError(w, http.StatusBadRequest, "无效的 mode 参数")
		return
	}
	a.setMode(mode)
	writeJSON(w, http.StatusOK, a.snapshotStatus())
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// Keep the internal error category for errors.Is and logs, but send only
// the actionable detail to clients. Only strip a leading category followed by its separator.
func publicShelfMessage(msg string) string {
	for _, kind := range []struct {
		err      error
		fallback string
	}{
		{ErrShelfBadInput, "请检查输入内容"},
		{ErrShelfConflict, "书架数据已变化，请刷新后重试"},
		{ErrShelfNotFound, "未找到对应的书架书籍"},
	} {
		if msg == kind.err.Error() {
			return kind.fallback
		}
		if detail, ok := strings.CutPrefix(msg, kind.err.Error()+": "); ok {
			return detail
		}
	}
	return msg
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": publicShelfMessage(msg),
	})
}
