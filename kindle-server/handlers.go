package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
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

var (
	webAssetMetaOnce  sync.Once
	webIndexVersioned []byte
	webAssetHashes    map[string]string
	webUIHash         string
)

func initWebAssets() {
	webAssetMetaOnce.Do(func() {
		names := []string{"styles.css", "app.js", "notes-hub.js", "reading-report.js", "reading-import.js", "receipt-wallpaper.js", "wallpaper-showcase.js", "receipt-typewriter.woff2", "legado-logo.png", "files.js", "book-search.js", "zlib.js", "kmoe.js", "webdav-books.js", "cloud-library.js", "legado040.js", "dictionary.js", "bookcase.js", "release-notes.js", "bt-mapper.js"}
		hashes := make(map[string]string, len(names))
		for _, name := range names {
			if b, err := webAssetsFS.ReadFile("web/" + name); err == nil {
				sum := sha256.Sum256(b)
				hashes[name] = fmt.Sprintf("%x", sum[:6])
			}
		}
		webAssetHashes = hashes
		if idx, err := webAssetsFS.ReadFile("web/index.html"); err == nil {
			s := string(idx)
			for _, name := range names {
				if h := hashes[name]; h != "" {
					s = strings.ReplaceAll(s, `"/assets/`+name+`"`, `"/assets/`+name+`?v=`+h+`"`)
				}
			}
			// The versioned HTML already contains the content hashes of the assets.
			// Keep the loaded page's identity independent of later status polls.
			sum := sha256.Sum256([]byte(s))
			webUIHash = fmt.Sprintf("%x", sum[:12])
			s = strings.Replace(s, "__UI_HASH__", webUIHash, 1)
			s = strings.Replace(s, "__BOX_VERSION__", html.EscapeString(AppVersion), 1)
			webIndexVersioned = []byte(s)
		}
	})
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	initWebAssets()
	if len(webIndexVersioned) == 0 {
		http.Error(w, "missing web/index.html", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(webIndexVersioned)
}

func (a *App) handleWebAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	initWebAssets()
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	var ct string
	switch name {
	case "styles.css", "reading-medals.css":
		ct = "text/css; charset=utf-8"
	case "app.js", "reading-medals.js", "notes-hub.js", "reading-report.js", "reading-import.js", "receipt-wallpaper.js", "wallpaper-showcase.js", "files.js", "book-search.js", "zlib.js", "kmoe.js", "webdav-books.js", "cloud-library.js", "legado040.js", "dictionary.js", "bookcase.js", "release-notes.js", "bt-mapper.js":
		ct = "application/javascript; charset=utf-8"
	case "receipt-typewriter.woff2":
		ct = "font/woff2"
	case "legado-logo.png":
		ct = "image/png"
	default:
		http.NotFound(w, r)
		return
	}
	data, err := webAssetsFS.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(data)
	etag := fmt.Sprintf(`"%s-%x"`, AppVersion, sum[:8])
	w.Header().Set("Content-Type", ct)
	if h := webAssetHashes[name]; h != "" && r.URL.Query().Get("v") == h {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm == etag || inm == "W/"+etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(data)
}

func (a *App) handleManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	_, _ = w.Write([]byte(`{
  "name": "LegadoBox",
  "short_name": "LegadoBox",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#ffffff",
  "theme_color": "#ffffff",
  "icons": [
    {
      "src": "/icon.svg",
      "sizes": "any",
      "type": "image/svg+xml",
      "purpose": "any maskable"
    }
  ]
}`))
}

func (a *App) handleIconSVG(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="28" fill="#111827"/><rect x="34" y="22" width="60" height="84" rx="8" fill="none" stroke="#ffffff" stroke-width="6"/><rect x="44" y="34" width="40" height="52" rx="3" fill="none" stroke="#ffffff" stroke-width="4"/><path d="M64 46v24m-9-11 9 11 9-11" fill="none" stroke="#ffffff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="64" cy="96" r="3" fill="#ffffff"/></svg>`))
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
	stats, devices, pendingFlush := a.getMergedReadingStats(time.Now())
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

func (a *App) booksDirForTarget(target string) (string, error) {
	switch target {
	case "", "legado":
		return filepath.Join(a.root, "kindle-legado", "inbox", "books"), nil
	case "documents":
		return filepath.Join(a.root, "documents"), nil
	default:
		return "", errors.New("无效的 target 参数，仅支持 legado 或 documents")
	}
}

func (a *App) handleBooks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		dir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if target == "legado" {
			a.maybeCleanupImportedInboxBooks()
		}
		items := listBooksInDir(dir, target == "documents")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"target": target,
			"items":  items,
		})
	case http.MethodPost:
		a.touchActivity()
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		destDir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建目标目录失败: %v", err))
			return
		}
		if target == "legado" {
			declaredName := sanitizeUploadFilename(r.Header.Get("X-Filename"))
			if declaredName == "" {
				declaredName = sanitizeUploadFilename(r.URL.Query().Get("filename"))
			}
			var declaredSize int64
			if rawSz := strings.TrimSpace(r.Header.Get("X-File-Size")); rawSz != "" {
				if v, pErr := strconv.ParseInt(rawSz, 10, 64); pErr == nil && v > 0 {
					declaredSize = v
				}
			} else if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/") && r.ContentLength > 0 {
				declaredSize = r.ContentLength
			}
			if declaredName != "" && declaredSize > 0 {
				if status, msg := validateBookUploadBudget(a.root, declaredName, declaredSize); status != 0 {
					writeJSONError(w, status, msg)
					return
				}
			}
		}
		tmpPath := filepath.Join(destDir, fmt.Sprintf(".upload-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmpPath)
		if err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safeName := sanitizeUploadFilename(origName)
		if safeName == "" {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusBadRequest, "无法识别上传的文件名")
			return
		}
		if target == "legado" {
			if status, msg := validateBookUploadBudget(a.root, safeName, written); status != 0 {
				_ = os.Remove(tmpPath)
				writeJSONError(w, status, msg)
				return
			}
		}
		dstPath := filepath.Join(destDir, safeName)
		if err := os.Rename(tmpPath, dstPath); err != nil {
			_ = os.Remove(tmpPath)
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存文件失败: %v", err))
			return
		}
		resp := map[string]any{
			"ok":       true,
			"target":   target,
			"fileName": safeName,
			"size":     written,
			"path":     filepath.ToSlash(dstPath),
		}
		if target == "legado" && r.URL.Query().Get("autoImport") != "0" {
			imp := a.runAutoImport()
			resp["autoImported"] = imp.AutoImported
			resp["importedCount"] = imp.ImportedCount
			resp["unchangedCount"] = imp.UnchangedCount
			resp["failedCount"] = imp.FailedCount
			if imp.FallbackCode != "" {
				resp["fallbackCode"] = imp.FallbackCode
			}
			if imp.FallbackReason != "" {
				resp["fallbackReason"] = imp.FallbackReason
			}
			if imp.Detail != "" {
				resp["importDetail"] = imp.Detail
			}
			if len(imp.Items) > 0 {
				resp["importItems"] = imp.Items
			}
		}
		a.invalidateStatusCache()
		a.notifySyncLifecycle()
		writeJSON(w, http.StatusOK, resp)
	case http.MethodDelete:
		a.touchActivity()
		target := r.URL.Query().Get("target")
		if target == "" {
			target = "legado"
		}
		dir, err := a.booksDirForTarget(target)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		if name == "" || (target == "documents" && strings.HasSuffix(strings.ToLower(name), ".sh")) {
			writeJSONError(w, http.StatusBadRequest, "无效或受保护的文件名")
			return
		}
		p := filepath.Join(dir, name)
		if !fileExists(p) {
			writeJSONError(w, http.StatusNotFound, "文件不存在")
			return
		}
		if err := os.Remove(p); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("删除失败: %v", err))
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleBookDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	target := r.URL.Query().Get("target")
	if target == "" {
		target = "legado"
	}
	dir, err := a.booksDirForTarget(target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "无效的文件名")
		return
	}
	p := filepath.Join(dir, name)
	if !fileExists(p) {
		writeJSONError(w, http.StatusNotFound, "文件不存在")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeFile(w, r, p)
}

func (a *App) handleBooksImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	imp := a.runAutoImport()
	a.invalidateStatusCache()
	inboxCount := len(listBooksInDir(filepath.Join(a.root, "kindle-legado", "inbox", "books"), false))
	shelfCount := len(ReadLegadoShelf(a.root))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"autoImported":    imp.AutoImported,
		"importedCount":   imp.ImportedCount,
		"unchangedCount":  imp.UnchangedCount,
		"failedCount":     imp.FailedCount,
		"fallbackCode":    imp.FallbackCode,
		"fallbackReason":  imp.FallbackReason,
		"detail":          imp.Detail,
		"items":           imp.Items,
		"shelfCount":      shelfCount,
		"inboxBooksCount": inboxCount,
	})
}

func (a *App) handleShelf(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.maybeCleanupImportedInboxBooks()
		var items []ShelfBook
		var groups []ShelfGroup
		if r.URL.Query().Get("live") == "1" {
			items, groups = ReadLegadoShelfLive(r.Context(), a.root)
		} else {
			items, groups = shelfForDisplay(a.root)
		}
		if r.URL.Query().Get("reader") == "1" {
			for i := range items {
				b := &items[i]
				if b.IsLocal && b.HasLocalFile && !b.PageMode {
					dir, path, _ := readerFile(a.root, b.BookURL)
					b.ReaderVersion = readerVersion(dir, path)
					if b.ReaderVersion != "" {
						progress := readReaderProgressState(a.root, b.ID, b.BookURL)
						b.ReaderProgress = &progress
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"total":       len(items),
			"items":       items,
			"bagDevice":   a.getDeviceID(),
			"bagColors":   visibleShelfColors(a.root, groups),
			"groups":      groups,
			"shelfOrder":  readShelfOrderModeDisk(a.root),
			"supports040": isLegadoAtLeast(a.root, 0, 4, 0) || len(groups) > 0,
			"supports060": isLegadoAtLeast(a.root, 0, 6, 0),
			"supports070": isLegadoAtLeast(a.root, 0, 7, 0),
		})
	case http.MethodPatch:
		if !a.beginShelfAction(w) {
			return
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		var req struct {
			Expected *rawShelfEntry `json:"expected"`
			ID       string         `json:"id"`
			Name     string         `json:"name"`
			Author   *string        `json:"author"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		var fields editFields
		updated, err := updateShelfMeta(a.root, req.ID, req.Name, req.Author, &fields, req.Expected, a)
		if err != nil {
			var we *workerOpError
			if errors.As(err, &we) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"book":        updated,
			"syncWarning": a.noteShelfEdit(updated.ID, fields),
		})
	case http.MethodDelete:
		a.touchActivity()
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		id := strings.TrimSpace(r.URL.Query().Get("id"))
		purgeParam := strings.TrimSpace(r.URL.Query().Get("purge"))
		purge := purgeParam == "1" || strings.EqualFold(purgeParam, "true")
		delLocalParam := strings.TrimSpace(r.URL.Query().Get("deleteLocal"))
		deleteLocal := delLocalParam == "1" || strings.EqualFold(delLocalParam, "true")
		if _, err := removeShelfBooksWithOptions(r.Context(), a.root, []string{id}, purge, deleteLocal); err != nil {
			var wErr *workerOpError
			if errors.As(err, &wErr) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"id":           id,
			"purged":       purge,
			"deletedLocal": deleteLocal,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET、PATCH 或 DELETE")
	}
}

func (a *App) handleShelfCover(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		name := sanitizeUploadFilename(r.URL.Query().Get("file"))
		if name == "" {
			http.NotFound(w, r)
			return
		}
		if path := nativeCoverPath(a.root, name); path != "" {
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, path)
			return
		}
		if hash, ok := parseEpubCoverFilename(name); ok {
			if data, ct, etag, found := readEpubOriginalCoverBytes(a.root, hash); found {
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Content-Type", ct)
				w.Header().Set("ETag", etag)
				w.Header().Set("Cache-Control", "public, max-age=86400")
				if etagMatches(r.Header.Get("If-None-Match"), etag) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				_, _ = w.Write(data)
				return
			}
			if fb := epubFallbackCachedCoverPath(a.root, hash); fb != "" {
				w.Header().Set("Cache-Control", "public, max-age=3600")
				http.ServeFile(w, r, fb)
				return
			}
			http.NotFound(w, r)
			return
		}
		p := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reader", "cache", "covers", name)
		if !fileExists(p) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeFile(w, r, p)
	case http.MethodPost:
		if !a.beginShelfAction(w) {
			return
		}
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		id := strings.TrimSpace(r.URL.Query().Get("id"))
		ctx, err := a.shelfContext(r.Context(), "set_shelf_cover", id)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		native := ReadLegadoVersion(a.root) == "0.7.1" && isValidLegadoBookID(id)
		if !native && isLegadoRunningFn() {
			writeJSONError(w, 409, "无法校验封面目标")
			return
		}
		limit := int64(10 << 20)
		if native {
			limit = nativeCoverLimit
		}
		origName, imgData, err := readUploadBytesWithName(r, limit)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		var updated ShelfBook
		if native {
			if len(imgData) == 0 {
				writeJSONError(w, 400, "请选择封面图片")
				return
			}
			if err = setNativeCover(ctx, a.root, id, imgData); err != nil {
				writeWorkerOpError(w, err)
				return
			}
			for _, book := range ReadLegadoShelf(a.root) {
				if book.ID == id {
					updated = book
					overlayCustomCover(a.root, &updated)
					break
				}
			}
			if updated.ID == "" {
				writeJSONError(w, 409, "书架已变化，请刷新后重试")
				return
			}
		} else {
			updated, err = UpdateShelfBookCover(a.root, id, origName, imgData)
		}
		if err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"book":        updated,
			"syncWarning": a.noteShelfEdit(updated.ID, editFields{cover: true}),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleShelfDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	p, dlName, ok := findShelfBookDownload(a.root, id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "未找到该书的本地文件")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": dlName}))
	http.ServeFile(w, r, p)
}

func (a *App) handleShelfAnnotations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	res, err := ReadBookAnnotations(a.root, id)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusBadRequest
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err.Error())
		return
	}

	safeTitle := sanitizeUploadFilename(res.Book.Name)
	if safeTitle == "" {
		safeTitle = sanitizeUploadFilename(res.Book.ID)
	}
	if safeTitle == "" {
		safeTitle = "book"
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "md", "markdown":
		md := FormatAnnotationsMarkdown(res)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeTitle + "-标注笔记.md"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, md)
	case "json":
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeTitle + "-标注笔记.json"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, res)
	}
}

func (a *App) handleAllAnnotations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("format")) != "" {
		a.touchActivity()
	}

	var bookIDs []string
	if rawIDs := strings.TrimSpace(r.URL.Query().Get("ids")); rawIDs != "" {
		for _, part := range strings.Split(rawIDs, ",") {
			if t := strings.TrimSpace(part); t != "" {
				bookIDs = append(bookIDs, t)
			}
		}
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	style := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("style")))
	switch format {
	case "md", "markdown":
		md, count := FormatAllShelfAnnotationsMarkdown(a.root, bookIDs)
		if count == 0 {
			writeJSONError(w, http.StatusNotFound, "暂无可导出的标注或笔记")
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "全书架阅读笔记.md"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, md)
	case "zip":
		obsidian := style == "obsidian"
		var buf bytes.Buffer
		count, err := WriteAnnotationsZip(&buf, a.root, bookIDs, obsidian)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if count == 0 {
			writeJSONError(w, http.StatusNotFound, "暂无可导出的标注或笔记")
			return
		}
		zipName := "全书架阅读笔记.zip"
		if obsidian {
			zipName = "Obsidian-阅读笔记.zip"
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": zipName}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	default:
		res := ReadAllShelfAnnotations(a.root)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, res)
	}
}

func (a *App) handleShelfBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
		Style  string   `json:"style"`
		Purge  bool     `json:"purge"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	cleanIDs := make([]string, 0, len(req.IDs))
	seen := make(map[string]bool, len(req.IDs))
	for _, raw := range req.IDs {
		id := strings.TrimSpace(raw)
		if id != "" && !seen[id] {
			seen[id] = true
			cleanIDs = append(cleanIDs, id)
		}
	}
	if len(cleanIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请先选择至少一本书籍")
		return
	}
	if len(cleanIDs) > 200 {
		writeJSONError(w, http.StatusBadRequest, "单次最多操作 200 本书籍")
		return
	}

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "sync-info":
		if !a.opMu.TryLock() {
			writeJSONError(w, 409, "后台正忙，请稍后重试")
			return
		}
		defer a.opMu.Unlock()
		ctx, guardErr := a.shelfContext(r.Context(), "sync-info", "")
		if guardErr != nil {
			writeWorkerOpError(w, guardErr)
			return
		}
		n, err := a.recordEdits(ctx, cleanIDs, editFields{name: true, author: true, cover: true}, true)
		if err != nil {
			var we *workerOpError
			if errors.As(err, &we) {
				writeWorkerOpError(w, err)
				return
			}
			if errors.Is(err, ErrShelfConflict) {
				writeJSONError(w, 409, err.Error())
				return
			}
			writeJSONError(w, 400, "未能补同步，请检查书籍和封面后重试："+err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "queued": n})
	case "delete-local":
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		deleted, err := removeShelfBooksWithOptions(r.Context(), a.root, cleanIDs, false, true)
		if deleted > 0 {
			a.invalidateStatusCache()
		}
		if err != nil {
			var wErr *workerOpError
			if errors.As(err, &wErr) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"deleted":      deleted,
			"deletedLocal": true,
		})
	case "delete":
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		deleted, err := removeShelfBooks(r.Context(), a.root, cleanIDs, req.Purge)
		if err != nil {
			var wErr *workerOpError
			if errors.As(err, &wErr) {
				writeWorkerOpError(w, err)
				return
			}
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			case errors.Is(err, ErrShelfNotFound):
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"deleted": deleted,
			"purged":  req.Purge,
		})
	case "exportannotations":
		obsidian := strings.EqualFold(strings.TrimSpace(req.Style), "obsidian")
		var buf bytes.Buffer
		count, err := WriteAnnotationsZip(&buf, a.root, cleanIDs, obsidian)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if count == 0 {
			writeJSONError(w, http.StatusNotFound, "所选书籍暂无书签、划线或笔记")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "书架笔记批量导出.zip"}))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	case "exportbooks":
		type bookFileItem struct {
			path string
			name string
		}
		var files []bookFileItem
		for _, id := range cleanIDs {
			p, dlName, ok := findShelfBookDownload(a.root, id)
			if ok {
				files = append(files, bookFileItem{path: p, name: dlName})
			}
		}
		if len(files) == 0 {
			writeJSONError(w, http.StatusBadRequest, "所选书籍中没有可导出的本地图书文件")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "书架书籍批量导出.zip"}))
		w.Header().Set("Cache-Control", "no-store")

		zw := zip.NewWriter(w)
		usedNames := make(map[string]int, len(files))
		for _, item := range files {
			entryName := item.name
			lower := strings.ToLower(entryName)
			if n := usedNames[lower]; n > 0 {
				ext := filepath.Ext(entryName)
				stem := strings.TrimSuffix(entryName, ext)
				entryName = fmt.Sprintf("%s-%d%s", stem, n+1, ext)
			}
			usedNames[lower]++
			f, err := os.Open(item.path)
			if err != nil {
				continue
			}
			fw, err := zw.Create(entryName)
			if err != nil {
				_ = f.Close()
				break
			}
			_, _ = io.Copy(fw, f)
			_ = f.Close()
		}
		_ = zw.Close()
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的批量操作")
	}
}

func (a *App) handleShelfFinished(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		ID       string   `json:"id"`
		IDs      []string `json:"ids"`
		Finished bool     `json:"finished"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	rawIDs := req.IDs
	if len(rawIDs) == 0 && strings.TrimSpace(req.ID) != "" {
		rawIDs = []string{req.ID}
	}
	cleanIDs := make([]string, 0, len(rawIDs))
	seen := make(map[string]bool, len(rawIDs))
	for _, raw := range rawIDs {
		id := strings.TrimSpace(raw)
		if id != "" && !seen[id] {
			seen[id] = true
			cleanIDs = append(cleanIDs, id)
		}
	}
	if len(cleanIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请先选择至少一本书籍")
		return
	}
	if len(cleanIDs) > 200 {
		writeJSONError(w, http.StatusBadRequest, "单次最多操作 200 本书籍")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再修改已读完状态",
		})
		return
	}
	if !a.opMu.TryLock() {
		writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
		return
	}
	defer a.opMu.Unlock()

	updated, err := SetShelfBooksFinished(a.root, cleanIDs, req.Finished)
	if err != nil {
		status := http.StatusInternalServerError
		code := ""
		switch {
		case errors.Is(err, ErrShelfConflict):
			status = http.StatusConflict
			if isLegadoRunningFn() {
				code = "legado_running"
			}
		case errors.Is(err, ErrShelfBadInput):
			status = http.StatusBadRequest
		case errors.Is(err, ErrShelfNotFound):
			status = http.StatusNotFound
		}
		if code != "" {
			writeJSON(w, status, map[string]any{
				"ok":    false,
				"code":  code,
				"error": publicShelfMessage(err.Error()),
			})
			return
		}
		writeJSONError(w, status, err.Error())
		return
	}

	a.invalidateStatusCache()
	a.receiptAutoMu.Lock()
	a.receiptStateSig = ""
	a.receiptAutoMu.Unlock()
	a.notifyReceiptWatch()

	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"updated":  updated,
		"finished": req.Finished,
		"items":    items,
		"groups":   groups,
	})
}

func (a *App) handleWebDavConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg := ReadLegadoWebDavFullConfig(a.root, a.port)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"config":     cfg,
			"readerDual": 1,
		})
	case http.MethodPost:
		a.touchActivity()
		if !a.opMu.TryLock() {
			writeJSONError(w, http.StatusConflict, "后台正忙（正在更新或导入），请稍后再试")
			return
		}
		defer a.opMu.Unlock()

		var req SaveLegadoWebDavRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		previous := ReadRawExternalWebDav(a.root, a.port)
		wasEnabled := previous != nil && ReadLegadoWebDavSyncContent(a.root).Library
		if err := SaveLegadoWebDavFullConfig(a.root, req); err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrShelfConflict):
				status = http.StatusConflict
			case errors.Is(err, ErrShelfBadInput):
				status = http.StatusBadRequest
			}
			writeJSONError(w, status, err.Error())
			return
		}
		a.invalidateStatusCache()
		cfg := ReadLegadoWebDavFullConfig(a.root, a.port)
		if !cfg.MatchesBox && a.isLanSyncEnabled() {
			_, _ = a.updateBoxConfig(func(cfgBox *BoxConfig) error {
				cfgBox.LanSyncEnabled = false
				return nil
			})
		}
		response := map[string]any{"ok": true, "config": cfg}
		if !req.OnlyAndroidProgress && cfg.Configured && !cfg.MatchesBox && cfg.SyncContent.Library {
			current := ReadRawExternalWebDav(a.root, a.port)
			if current != nil && (!wasEnabled || previous.URL != current.URL || previous.Username != current.Username || previous.Password != current.Password) {
				if err := a.backfillPhoneHistory(r.Context(), current); err != nil {
					response["historyPending"] = true
				}
			}
		}
		writeJSON(w, http.StatusOK, response)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleSources(w http.ResponseWriter, r *http.Request) {
	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("download") == "1" {
			if !fileExists(sourcesPath) {
				writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
				return
			}
			w.Header().Set("Content-Disposition", `attachment; filename="sources.json"`)
			http.ServeFile(w, r, sourcesPath)
			return
		}

		hasInboxFile := fileExists(sourcesPath)
		var fileSize int64
		if info, err := os.Stat(sourcesPath); err == nil {
			fileSize = info.Size()
		}
		sizeWarn := sourceSizeWarning(fileSize)

		if guard := checkLiveSearchGuard(a.root); guard.Blocked {
			items, hasCached := a.getCachedWorkerSources()
			backing := "cache"
			if !hasCached {
				items = listSourceSummaries(sourcesPath)
				backing = "inbox"
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"backing":      backing,
				"locked":       false,
				"guardCode":    guard.Code,
				"guardNotice":  guard.Reason,
				"total":        len(items),
				"enabledCount": countEnabledSummaries(items),
				"items":        items,
				"hasInboxFile": hasInboxFile,
				"size":         fileSize,
				"sizeWarning":  sizeWarn,
			})
			return
		}

		if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
			writeWorkerOpError(w, err)
			return
		}
		rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{"op": "sources"}, 15*time.Second)
		a.opMu.Unlock()

		if err == nil {
			workerItems, parseErr := parseWorkerSourcesList(rawRes)
			if parseErr != nil {
				writeJSONError(w, http.StatusBadGateway, parseErr.Error())
				return
			}
			items := enrichWorkerSourcesWithInbox(workerItems, sourcesPath)
			a.setCachedWorkerSources(items)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"backing":      "worker",
				"locked":       false,
				"total":        len(items),
				"enabledCount": countEnabledSummaries(items),
				"items":        items,
				"hasInboxFile": hasInboxFile,
				"size":         fileSize,
				"sizeWarning":  sizeWarn,
			})
			return
		}

		if !isWorkerSourceFallbackErr(err) {
			writeWorkerOpError(w, err)
			return
		}

		items := listSourceSummaries(sourcesPath)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"backing":      "inbox",
			"locked":       false,
			"total":        len(items),
			"enabledCount": countEnabledSummaries(items),
			"items":        items,
			"hasInboxFile": hasInboxFile,
			"size":         fileSize,
			"sizeWarning":  sizeWarn,
		})
	case http.MethodPost:
		a.touchActivity()
		mode := r.URL.Query().Get("mode")
		var rawData []byte
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.HasPrefix(ct, "application/json") {
			var req struct {
				RawJSON   string `json:"rawJson"`
				URL       string `json:"url"`
				Mode      string `json:"mode"`
				Subscribe bool   `json:"subscribe"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
				return
			}
			if strings.TrimSpace(req.Mode) != "" {
				mode = strings.TrimSpace(req.Mode)
			}
			if strings.TrimSpace(req.RawJSON) != "" {
				rawData = []byte(req.RawJSON)
			} else if strings.TrimSpace(req.URL) != "" {
				if req.Subscribe && isLegadoAtLeast(a.root, 0, 7, 0) {
					if isLegadoRunningFn() {
						writeJSONError(w, http.StatusConflict, "开源阅读运行中，请先退出后再订阅书源链接")
						return
					}
					if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
						writeWorkerOpError(w, err)
						return
					}
					rawRes, wErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
						"op":        "import_sources_url",
						"url":       strings.TrimSpace(req.URL),
						"subscribe": true,
					}, 60*time.Second)
					a.opMu.Unlock()
					if wErr != nil {
						writeWorkerOpError(w, wErr)
						return
					}
					var parsed map[string]any
					_ = json.Unmarshal(rawRes, &parsed)
					a.clearCachedWorkerSources()
					a.invalidateStatusCache()
					writeJSON(w, http.StatusOK, map[string]any{
						"ok":           true,
						"subscribed":   true,
						"autoImported": true,
						"added":        readStatInt(parsed, "added", "imported"),
						"updated":      readStatInt(parsed, "updated"),
						"skipped":      readStatInt(parsed, "skipped"),
						"protected":    readStatInt(parsed, "protected"),
						"total":        readStatInt(parsed, "total", "count"),
						"result":       parsed,
					})
					return
				}
				fetched, fetchErr := fetchBookSourcesURL(r.Context(), req.URL)
				if fetchErr != nil {
					writeJSONError(w, http.StatusBadGateway, fetchErr.Error())
					return
				}
				rawData = fetched
			} else {
				writeJSONError(w, http.StatusBadRequest, "请提供书源 JSON 内容或链接")
				return
			}
		} else {
			var err error
			rawData, err = readUploadBytes(r, 32<<20)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		if mode == "" {
			mode = "merge"
		}
		if mode != "merge" && mode != "replace" {
			writeJSONError(w, http.StatusBadRequest, "无效的 mode 参数，仅支持 merge 或 replace")
			return
		}
		incoming, skipped, err := parseBookSourcesJSONWithStats(rawData)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inboxDir := filepath.Dir(sourcesPath)
		if err := os.MkdirAll(inboxDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建 inbox 目录失败: %v", err))
			return
		}
		var finalList []map[string]any
		added, updated := 0, 0
		if mode == "replace" {
			finalList = incoming
			added = len(incoming)
		} else {
			var existing []map[string]any
			if b, err := os.ReadFile(sourcesPath); err == nil && len(bytes.TrimSpace(b)) > 0 {
				if parsed, err := parseBookSourcesJSON(b); err == nil {
					existing = pruneDeletedInboxSources(a.root, parsed)
				}
			}
			finalList, added, updated = mergeBookSources(existing, incoming)
		}
		if err := writeSourcesAtomic(sourcesPath, finalList); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.clearCachedWorkerSources()
		a.invalidateStatusCache()
		imp := a.runAutoImportSourcesList(incoming)
		info, _ := os.Stat(sourcesPath)
		sz := int64(0)
		if info != nil {
			sz = info.Size()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"mode":           mode,
			"added":          added,
			"updated":        updated,
			"skipped":        skipped,
			"total":          len(finalList),
			"size":           sz,
			"sizeWarning":    sourceSizeWarning(sz),
			"autoImported":   imp.AutoImported,
			"workerImport":   imp,
			"fallbackReason": imp.FallbackReason,
		})
	case http.MethodPatch:
		a.touchActivity()
		if guard := checkLiveSearchGuard(a.root); guard.Blocked {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":    false,
				"code":  guard.Code,
				"error": guard.Reason,
			})
			return
		}

		var req struct {
			Source  string `json:"source"`
			Index   *int   `json:"index"`
			URL     string `json:"url"`
			Enabled bool   `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}

		targetSource := strings.TrimSpace(req.Source)
		targetURL := strings.TrimSpace(req.URL)
		if targetSource == "" {
			targetSource = targetURL
		}
		if targetSource == "" && req.Index != nil {
			if cached, ok := a.getCachedWorkerSources(); ok && *req.Index >= 0 && *req.Index < len(cached) {
				targetSource = strings.TrimSpace(cached[*req.Index].Source)
				if targetURL == "" {
					targetURL = strings.TrimSpace(cached[*req.Index].URL)
				}
			}
		}

		if targetSource != "" {
			if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
				writeWorkerOpError(w, err)
				return
			}
			_, wErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
				"op":      "set_source",
				"source":  targetSource,
				"enabled": req.Enabled,
			}, 15*time.Second)
			a.opMu.Unlock()

			if wErr == nil {
				updates := map[string]bool{targetSource: req.Enabled}
				if targetURL != "" {
					updates[targetURL] = req.Enabled
				}
				a.updateCachedWorkerSourcesEnabled(updates)
				syncInboxSourceEnabled(sourcesPath, updates)
				a.invalidateStatusCache()
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":           true,
					"backing":      "worker",
					"source":       targetSource,
					"url":          targetURL,
					"enabled":      req.Enabled,
					"autoImported": true,
				})
				return
			}
			if !isWorkerSourceFallbackErr(wErr) {
				writeWorkerOpError(w, wErr)
				return
			}
		}

		b, err := os.ReadFile(sourcesPath)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
			return
		}
		list, err := parseBookSourcesJSON(b)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		pos := -1
		if targetURL != "" {
			for i, item := range list {
				u, _ := item["bookSourceUrl"].(string)
				if strings.TrimSpace(u) == targetURL {
					pos = i
					break
				}
			}
		}
		if pos < 0 && req.Index != nil && *req.Index >= 0 && *req.Index < len(list) {
			pos = *req.Index
		}
		if pos < 0 {
			writeJSONError(w, http.StatusNotFound, "未找到对应的书源条目")
			return
		}
		list[pos]["enabled"] = req.Enabled
		if err := writeSourcesAtomic(sourcesPath, list); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateStatusCache()
		imp := a.runAutoImportSources()
		u, _ := list[pos]["bookSourceUrl"].(string)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"backing":        "inbox",
			"index":          pos,
			"url":            strings.TrimSpace(u),
			"enabled":        req.Enabled,
			"autoImported":   imp.AutoImported,
			"fallbackReason": imp.FallbackReason,
		})
	case http.MethodDelete:
		writeJSONError(w, http.StatusMethodNotAllowed, "开源阅读暂不支持删除已入库书源，请使用启用/禁用开关")
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleSourcesBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		Action  string   `json:"action"`
		Sources []string `json:"sources"`
		Indices []int    `json:"indices"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if req.Action != "enable" && req.Action != "disable" && req.Action != "delete" {
		writeJSONError(w, http.StatusBadRequest, "无效的批量操作类型")
		return
	}
	if req.Action == "delete" {
		a.handleSourcesBatchDelete(w, r, req.Sources, req.Indices)
		return
	}
	if guard := checkLiveSearchGuard(a.root); guard.Blocked {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  guard.Code,
			"error": guard.Reason,
		})
		return
	}

	targetSources := make([]string, 0, len(req.Sources))
	seenSrc := make(map[string]bool, len(req.Sources))
	for _, s := range req.Sources {
		s = strings.TrimSpace(s)
		if s == "" || seenSrc[s] {
			continue
		}
		seenSrc[s] = true
		targetSources = append(targetSources, s)
	}
	if len(targetSources) == 0 && len(req.Indices) == 0 {
		writeJSONError(w, http.StatusBadRequest, "未指定要操作的书源")
		return
	}

	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	enableVal := req.Action == "enable"

	if len(targetSources) > 0 {
		if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
			writeWorkerOpError(w, err)
			return
		}
		batchCtx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		affected := 0
		failed := 0
		fallback := false
		var firstErr error
		updates := make(map[string]bool, len(targetSources))

		for i, src := range targetSources {
			if i > 0 {
				if guard := checkLiveSearchGuard(a.root); guard.Blocked {
					firstErr = &workerOpError{
						Status: http.StatusConflict,
						Code:   guard.Code,
						Msg:    guard.Reason,
					}
					failed += len(targetSources) - i
					break
				}
			}
			_, wErr := runAndDecodeWorkerOp(batchCtx, a.root, map[string]any{
				"op":      "set_source",
				"source":  src,
				"enabled": enableVal,
			}, 15*time.Second)
			if wErr != nil {
				if i == 0 && isWorkerSourceFallbackErr(wErr) {
					fallback = true
					firstErr = wErr
					break
				}
				failed++
				if firstErr == nil {
					firstErr = wErr
				}
				continue
			}
			affected++
			updates[src] = enableVal
		}
		cancel()
		a.opMu.Unlock()

		if !fallback {
			if len(updates) > 0 {
				a.updateCachedWorkerSourcesEnabled(updates)
				syncInboxSourceEnabled(sourcesPath, updates)
				a.invalidateStatusCache()
			}
			if affected == 0 && firstErr != nil {
				writeWorkerOpError(w, firstErr)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"backing":      "worker",
				"action":       req.Action,
				"affected":     affected,
				"failed":       failed,
				"autoImported": true,
			})
			return
		}
		if len(req.Indices) == 0 {
			writeWorkerOpError(w, firstErr)
			return
		}
	}

	b, err := os.ReadFile(sourcesPath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
		return
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	idxSet := make(map[int]bool, len(req.Indices))
	for _, idx := range req.Indices {
		if idx >= 0 && idx < len(list) {
			idxSet[idx] = true
		}
	}

	affected := 0
	for i, item := range list {
		if idxSet[i] {
			item["enabled"] = enableVal
			affected++
		}
	}

	if err := writeSourcesAtomic(sourcesPath, list); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.invalidateStatusCache()
	imp := a.runAutoImportSources()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"backing":        "inbox",
		"action":         req.Action,
		"affected":       affected,
		"total":          len(list),
		"autoImported":   imp.AutoImported,
		"fallbackReason": imp.FallbackReason,
	})
}

func (a *App) handleSourcesImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	if !fileExists(sourcesPath) {
		writeJSONError(w, http.StatusNotFound, "尚未导入 sources.json")
		return
	}
	a.clearCachedWorkerSources()
	imp := a.runAutoImportSources()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"autoImported":   imp.AutoImported,
		"workerImport":   imp,
		"fallbackReason": imp.FallbackReason,
		"detail":         imp.Detail,
	})
}

func fetchBookSourcesURL(ctx context.Context, rawURL string) ([]byte, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("仅支持有效的 http/https 书源订阅链接")
	}
	normURL := parsed.String()
	candidates := []string{normURL}
	host := strings.ToLower(parsed.Hostname())
	if host == "github.com" || host == "raw.githubusercontent.com" || host == "gist.githubusercontent.com" {
		for _, p := range selfUpdateProxyPrefixes {
			if p != "" {
				candidates = append(candidates, strings.TrimRight(p, "/")+"/"+normURL)
			}
		}
	}

	client := newOutboundHTTPClient(20*time.Second, 15*time.Second, nil)
	var lastErr error
	for _, u := range candidates {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
		if reqErr != nil {
			cancel()
			lastErr = reqErr
			continue
		}
		req.Header.Set("User-Agent", "LegadoBox/"+AppVersion)
		resp, doErr := client.Do(req)
		if doErr != nil {
			cancel()
			lastErr = doErr
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if int64(len(data)) > 32<<20 {
			return nil, errors.New("远程书源超过 32MB 限制")
		}
		return data, nil
	}
	return nil, fmt.Errorf("拉取远程书源失败: %v", lastErr)
}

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

type legadoControlError struct {
	Status int
	Msg    string
}

func (e *legadoControlError) Error() string {
	return e.Msg
}

func writeLegadoControlError(w http.ResponseWriter, err error) {
	var ctrlErr *legadoControlError
	if errors.As(err, &ctrlErr) && ctrlErr.Status > 0 {
		writeJSONError(w, ctrlErr.Status, ctrlErr.Msg)
		return
	}
	writeJSONError(w, http.StatusInternalServerError, err.Error())
}

func (a *App) handleLegadoStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.legadoCtrlMu.Lock()
	defer a.legadoCtrlMu.Unlock()

	msg, err := startLegadoFn(a.root)
	if err != nil {
		writeLegadoControlError(w, err)
		return
	}
	a.invalidateStatusCache()
	a.notifySyncLifecycle()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"legadoRunning": true,
		"message":       msg,
	})
}

func (a *App) handleLegadoStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.legadoCtrlMu.Lock()
	defer a.legadoCtrlMu.Unlock()

	msg, err := stopLegadoFn(a.root)
	if err != nil {
		writeLegadoControlError(w, err)
		return
	}
	_ = a.IngestLocalReadingTime()
	_, _ = a.FlushPendingReadingTime()
	a.invalidateStatusCache()
	a.notifySyncLifecycle()
	a.notifyReceiptWatch()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"legadoRunning": false,
		"message":       msg,
	})
}

type DeviceLightState struct {
	HasFrontlight bool `json:"hasFrontlight"`
	Frontlight    int  `json:"frontlight"`
	MaxFrontlight int  `json:"maxFrontlight"`
	HasWarmth     bool `json:"hasWarmth"`
	Warmth        int  `json:"warmth"`
	MaxWarmth     int  `json:"maxWarmth"`
}

func (a *App) handleDeviceLight(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		light, err := getDeviceLightFn()
		if err != nil {
			writeLegadoControlError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"light": light,
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			Frontlight *int `json:"frontlight"`
			Warmth     *int `json:"warmth"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
			return
		}
		if req.Frontlight == nil && req.Warmth == nil {
			writeJSONError(w, http.StatusBadRequest, "请提供前光亮度或色温参数")
			return
		}
		if req.Frontlight != nil && (*req.Frontlight < 0 || *req.Frontlight > 24) {
			writeJSONError(w, http.StatusBadRequest, "前光亮度须在 0~24 之间")
			return
		}
		if req.Warmth != nil && (*req.Warmth < 0 || *req.Warmth > 24) {
			writeJSONError(w, http.StatusBadRequest, "色温等级须在 0~24 之间")
			return
		}
		a.deviceCtrlMu.Lock()
		light, err := setDeviceLightFn(req.Frontlight, req.Warmth)
		a.deviceCtrlMu.Unlock()
		if err != nil {
			writeLegadoControlError(w, err)
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"light": light,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 或 POST")
	}
}

func (a *App) handleDeviceRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()

	if isLegadoRunningFn() {
		writeJSONError(w, http.StatusConflict, "开源阅读运行中，请在阅读器内刷新画面或退出后再全刷")
		return
	}
	if err := refreshScreenFn(); err != nil {
		writeLegadoControlError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "已触发屏幕全刷",
	})
}

func (a *App) handleDeviceLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()
	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()

	msg, err := lockKindleFn()
	if err != nil {
		writeLegadoControlError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": msg,
	})
}

func (a *App) handleDeviceTurnPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var req TurnPageRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数格式无效")
		return
	}
	dir, xRatio, yRatio, err := normalizeTurnPageRatios(req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if a.isDeviceSleeping() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":       false,
			"sleeping": true,
			"error":    "Kindle 当前处于休眠状态，已忽略翻页",
		})
		return
	}

	a.touchActivity()
	a.deviceCtrlMu.Lock()
	defer a.deviceCtrlMu.Unlock()

	if err := a.remotePage(dir, xRatio, yRatio, req.SwapXY); err != nil {
		writeLegadoControlError(w, err)
		return
	}
	msg := "已翻至下一页"
	if dir == "prev" {
		msg = "已翻至上一页"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"direction": dir,
		"xRatio":    xRatio,
		"yRatio":    yRatio,
		"message":   msg,
	})
}

type WallpaperSettings struct {
	Mode   int    `json:"mode"`
	Rotate bool   `json:"rotate"`
	Name   string `json:"name"`
}

func (a *App) handleWallpapers(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	wpExts := map[string]bool{".png": true, ".jpg": true, ".jpeg": true}
	switch r.Method {
	case http.MethodGet:
		items := listUserWallpapers(a.root)
		cfg := readWallpaperSettings(a.root)
		activeName := ""
		if cfg.Mode == 2 {
			activeName = cfg.Name
		}
		if activeName != "" {
			for i := range items {
				if strings.EqualFold(items[i].Name, activeName) {
					items[i].Active = true
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                true,
			"activeName":        activeName,
			"settings":          cfg,
			"receiptAuto":       a.getReceiptAutoStatus(),
			"calendarAuto":      a.getCalendarAutoStatus(),
			"systemScreensaver": a.getSystemScreensaverStatus(),
			"items":             items,
		})
	case http.MethodPost:
		a.touchActivity()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		tmp := filepath.Join(dir, fmt.Sprintf(".wp-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmp)
		if err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safe := sanitizeUploadFilename(origName)
		ext := strings.ToLower(filepath.Ext(safe))
		if safe == "" || (ext != ".png" && ext != ".jpg" && ext != ".jpeg") {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, "自定义壁纸仅支持 PNG / JPG / JPEG 格式")
			return
		}
		if err := os.Rename(tmp, filepath.Join(dir, safe)); err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateWallpaperStatusCache()
		if r.URL.Query().Get("batch") != "1" {
			a.scheduleSystemScreensaverSync(1500 * time.Millisecond)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fileName": safe, "size": written})
	case http.MethodPatch:
		a.touchActivity()
		var req struct {
			Mode        *int    `json:"mode"`
			Rotate      *bool   `json:"rotate"`
			Name        *string `json:"name"`
			DisableAuto bool    `json:"disableAuto"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		if req.Mode != nil && (*req.Mode < 0 || *req.Mode > 2) {
			writeJSONError(w, http.StatusBadRequest, "无效的壁纸模式（仅支持 0=系统、1=封面、2=自定义）")
			return
		}
		if req.DisableAuto {
			prevCfg := a.getBoxConfig()
			prevRunMode := ""
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevRunMode == "manual" {
				prevRunMode = "manual"
			} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevRunMode == "manual" {
				prevRunMode = "manual"
			}
			_ = os.Remove(receiptWallpaperPath(a.root))
			a.clearCachedReceiptPNG()
			a.cleanupReceiptRawCache()
			_ = os.Remove(calendarWallpaperPath(a.root))
			_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
				if c.ReceiptAuto != nil {
					c.ReceiptAuto.Enabled = false
					c.ReceiptAuto.PrevRunMode = ""
					c.ReceiptAuto.PrevWallpaper = nil
					c.ReceiptAuto.LastError = ""
				}
				if c.CalendarAuto != nil {
					c.CalendarAuto.Enabled = false
					c.CalendarAuto.PrevRunMode = ""
					c.CalendarAuto.PrevWallpaper = nil
					c.CalendarAuto.LastError = ""
				}
				return nil
			})
			if prevRunMode == "manual" {
				a.setMode("manual")
			}
		}
		cfg := readWallpaperSettings(a.root)
		if req.Mode != nil {
			cfg.Mode = *req.Mode
		}
		if req.Rotate != nil {
			cfg.Rotate = *req.Rotate
		}
		if req.Name != nil {
			rawName := strings.TrimSpace(*req.Name)
			if rawName == "" {
				cfg.Name = ""
			} else {
				safe := sanitizeUploadFilename(rawName)
				ext := strings.ToLower(filepath.Ext(safe))
				if safe == "" || !wpExts[ext] || !fileExists(filepath.Join(dir, safe)) {
					writeJSONError(w, http.StatusNotFound, "指定的壁纸文件不存在")
					return
				}
				cfg.Name = safe
			}
		}
		if cfg.Mode == 2 && cfg.Rotate {
			// Ensure hidden dynamic artifacts never participate in rotation scans.
			_ = os.Remove(receiptWallpaperPath(a.root))
			a.clearCachedReceiptPNG()
			_ = os.Remove(calendarWallpaperPath(a.root))
		}
		if cfg.Mode == 2 && !cfg.Rotate {
			if cfg.Name == "" || !fileExists(filepath.Join(dir, cfg.Name)) {
				items := listUserWallpapers(a.root)
				if len(items) > 0 {
					cfg.Name = items[0].Name
				} else {
					cfg.Name = ""
				}
			}
		}
		if err := writeWallpaperSettings(a.root, cfg); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("写入壁纸配置失败: %v", err))
			return
		}
		a.invalidateWallpaperStatusCache()
		a.syncSystemScreensaverBestEffort()
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()
		activeName := ""
		if cfg.Mode == 2 {
			activeName = cfg.Name
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"settings":     cfg,
			"activeName":   activeName,
			"receiptAuto":  a.getReceiptAutoStatus(),
			"calendarAuto": a.getCalendarAutoStatus(),
			"status":       a.snapshotStatus(),
		})
	case http.MethodDelete:
		a.touchActivity()
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		p := filepath.Join(dir, name)
		if name == "" || !fileExists(p) {
			writeJSONError(w, http.StatusNotFound, "壁纸文件不存在")
			return
		}
		if err := os.Remove(p); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if strings.EqualFold(name, receiptWallpaperFileName) {
			a.clearCachedReceiptPNG()
		}
		if fileExists(wallpaperSettingsPath(a.root)) {
			cfg := readWallpaperSettings(a.root)
			if cfg.Name != "" && strings.EqualFold(cfg.Name, name) {
				items := listUserWallpapers(a.root)
				if len(items) > 0 {
					cfg.Name = items[0].Name
				} else {
					cfg.Name = ""
				}
				_ = writeWallpaperSettings(a.root, cfg)
			}
		}
		a.invalidateWallpaperStatusCache()
		a.syncSystemScreensaverBestEffort()
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"name":         name,
			"receiptAuto":  a.getReceiptAutoStatus(),
			"calendarAuto": a.getCalendarAutoStatus(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleWallpaperFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	dir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	p := filepath.Join(dir, name)
	if name == "" {
		http.NotFound(w, r)
		return
	}
	sig := fileStatSig(p)
	if !sig.exists {
		if strings.EqualFold(name, receiptWallpaperFileName) {
			a.clearCachedReceiptPNG()
		}
		http.NotFound(w, r)
		return
	}
	if strings.EqualFold(name, receiptWallpaperFileName) {
		w.Header().Set("Cache-Control", "no-store")
		if pngBytes := a.getCachedReceiptPNG(sig); len(pngBytes) > 0 {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", strconv.Itoa(len(pngBytes)))
			_, _ = w.Write(pngBytes)
			return
		}
	} else if strings.EqualFold(name, calendarWallpaperFileName) {
		w.Header().Set("Cache-Control", "no-store")
	} else if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "private, max-age=86400")
	}
	http.ServeFile(w, r, p)
}

func (a *App) handleWallpaperReceiptAuto(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
			ReceiptAutoStatus
		}{
			OK:                true,
			ReceiptAutoStatus: a.getReceiptAutoStatus(),
		})
	case http.MethodPost:
		a.touchActivity()
		req, err := readReceiptAutoRequest(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !req.HasEnabled {
			prevCfg := a.getBoxConfig()
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && (req.Refresh || req.CycleNote || req.hasOptionPatch()) {
				req.Enabled = true
				req.HasEnabled = true
			} else {
				writeJSONError(w, http.StatusBadRequest, "缺少 enabled 参数")
				return
			}
		}

		if !req.Enabled {
			var restoredMode string
			cfg := a.getBoxConfig()
			prevMode := ""
			var prevWP *WallpaperSettings
			if cfg.ReceiptAuto != nil {
				prevMode = cfg.ReceiptAuto.PrevRunMode
				if cfg.ReceiptAuto.PrevWallpaper != nil {
					cp := *cfg.ReceiptAuto.PrevWallpaper
					prevWP = &cp
				}
			}
			wasReceiptActive := isReceiptWallpaperActive(a.root)
			_ = os.Remove(receiptWallpaperPath(a.root))
			a.clearCachedReceiptPNG()
			a.cleanupReceiptRawCache()
			if wasReceiptActive {
				restoredWP := resolveRestoredWallpaperSettings(a.root, prevWP)
				if wErr := writeWallpaperSettings(a.root, restoredWP); wErr != nil {
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("恢复壁纸配置失败: %v", wErr))
					return
				}
			}
			_, err := a.updateBoxConfig(func(c *BoxConfig) error {
				if c.ReceiptAuto == nil {
					c.ReceiptAuto = &ReceiptAutoConfig{}
				}
				c.ReceiptAuto.Enabled = false
				c.ReceiptAuto.PrevRunMode = ""
				c.ReceiptAuto.PrevWallpaper = nil
				c.ReceiptAuto.LastError = ""
				applyReceiptAutoReqOptions(c.ReceiptAuto, req)
				return nil
			})
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
				return
			}
			if prevMode == "manual" {
				a.setMode("manual")
				restoredMode = "manual"
			} else {
				a.mu.Lock()
				restoredMode = a.mode
				a.mu.Unlock()
			}
			a.invalidateStatusCache()
			a.syncSystemScreensaverBestEffort()
			a.notifyReceiptWatch()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"restoredMode": restoredMode,
				"settings":     readWallpaperSettings(a.root),
				"receiptAuto":  a.getReceiptAutoStatus(),
				"calendarAuto": a.getCalendarAutoStatus(),
				"status":       a.snapshotStatus(),
			})
			return
		}

		// Enabling or updating automatic receipt wallpaper updates.
		prevCfg := cloneBoxConfig(a.getBoxConfig())
		targetStyle := receiptStyleCurrentBook
		if prevCfg.ReceiptAuto != nil {
			targetStyle = normalizeReceiptStyle(prevCfg.ReceiptAuto.Style)
		}
		if req.Style != nil {
			targetStyle = normalizeReceiptStyle(*req.Style)
		}

		tmplW, tmplH := 0, 0
		if len(req.TemplateData) > 0 {
			w0, h0, err := validateAndSaveReceiptTemplate(a.root, req.TemplateData)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			tmplW, tmplH = w0, h0
		} else if targetStyle == receiptStyleCurrentBook {
			tmplPath := receiptTemplatePath(a.root)
			if !fileExists(tmplPath) {
				writeJSONError(w, http.StatusBadRequest, "请先生成并上传小票模板")
				return
			}
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.TemplateWidth > 0 && prevCfg.ReceiptAuto.TemplateHeight > 0 {
				tmplW = prevCfg.ReceiptAuto.TemplateWidth
				tmplH = prevCfg.ReceiptAuto.TemplateHeight
			} else if w0, h0, decErr := readImageFileDimensions(tmplPath); decErr == nil {
				tmplW, tmplH = w0, h0
			}
		} else {
			if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.TemplateWidth > 0 && prevCfg.ReceiptAuto.TemplateHeight > 0 {
				tmplW = prevCfg.ReceiptAuto.TemplateWidth
				tmplH = prevCfg.ReceiptAuto.TemplateHeight
			} else if w0, h0, decErr := readImageFileDimensions(receiptTemplatePath(a.root)); decErr == nil {
				tmplW, tmplH = w0, h0
			} else {
				tmplW, tmplH = normalizePortraitSize(detectCalendarScreenSizeFn())
			}
		}

		a.mu.Lock()
		curRunMode := a.mode
		a.mu.Unlock()
		prevRunMode := curRunMode
		if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.ReceiptAuto.PrevRunMode
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.CalendarAuto.PrevRunMode
		}

		curWP := readWallpaperSettings(a.root)
		isDynamicNamed := curWP.Mode == 2 && !curWP.Rotate &&
			(strings.EqualFold(curWP.Name, receiptWallpaperFileName) || strings.EqualFold(curWP.Name, calendarWallpaperFileName))
		var prevWP *WallpaperSettings
		if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		} else if !isDynamicNamed {
			cp := curWP
			prevWP = &cp
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		}

		// Invalidate cached template and base image only when uploading a fresh template.
		a.receiptAutoMu.Lock()
		if len(req.TemplateData) > 0 {
			a.receiptTmplKey = ""
			a.receiptBaseKey = ""
		}
		a.receiptWatchSig = ""
		a.receiptPendingRender = false
		a.receiptAutoMu.Unlock()

		var candidateCfg ReceiptAutoConfig
		if prevCfg.ReceiptAuto != nil {
			candidateCfg = *prevCfg.ReceiptAuto
		}
		if candidateCfg.ShowNote == nil {
			candidateCfg.ShowNote = boolPtr(true)
		}
		candidateCfg.Enabled = true
		candidateCfg.CooldownSec = receiptDefaultCooldown
		candidateCfg.PrevRunMode = prevRunMode
		candidateCfg.PrevWallpaper = prevWP
		if tmplW > 0 && tmplH > 0 {
			candidateCfg.TemplateWidth = tmplW
			candidateCfg.TemplateHeight = tmplH
		}
		applyReceiptAutoReqOptions(&candidateCfg, req)
		candidateCfg.LastSignature = ""
		candidateCfg.LastError = ""

		forceRender := req.CycleNote || req.Refresh || len(req.TemplateData) > 0
		if err := a.renderReceiptWallpaperWithConfig(time.Now(), forceRender, "manual", &candidateCfg, "daemon"); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		calPath := calendarWallpaperPath(a.root)
		if fileExists(calPath) {
			_ = os.Remove(calPath)
		}
		wpCfg := WallpaperSettings{
			Mode:   2,
			Rotate: false,
			Name:   receiptWallpaperFileName,
		}
		if curWP != wpCfg {
			if err := writeWallpaperSettings(a.root, wpCfg); err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("应用壁纸配置失败: %v", err))
				return
			}
			a.invalidateWallpaperStatusCache()
			a.scheduleSystemScreensaverSync(400 * time.Millisecond)
			watchSig := a.receiptInputWatchSig(time.Now())
			a.receiptAutoMu.Lock()
			a.receiptWatchSig = watchSig
			a.receiptAutoMu.Unlock()
		}

		if curRunMode != "daemon" {
			a.setModeInMemory("daemon")
		}
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()

		resp := map[string]any{
			"ok":           true,
			"receiptAuto":  a.getReceiptAutoStatus(),
			"calendarAuto": a.getCalendarAutoStatus(),
			"settings":     wpCfg,
			"status":       a.snapshotRunModeStatus(),
		}
		if r.URL.Query().Get("inlinePreview") == "1" || r.Header.Get("X-Include-Preview") == "1" {
			if pngBytes := a.getCachedReceiptPNG(fileStatSig(receiptWallpaperPath(a.root))); len(pngBytes) > 0 {
				resp["previewDataUrl"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
			}
		}
		writeJSON(w, http.StatusOK, resp)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleWallpaperCalendarAuto(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
			CalendarAutoStatus
		}{
			OK:                 true,
			CalendarAutoStatus: a.getCalendarAutoStatus(),
		})
	case http.MethodPost:
		a.touchActivity()
		var req struct {
			Enabled *bool `json:"enabled"`
			Refresh bool  `json:"refresh"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
			return
		}
		if req.Enabled == nil {
			if req.Refresh {
				if err := a.renderCalendarWallpaperNow(time.Now(), true, "manual"); err != nil {
					writeJSONError(w, http.StatusInternalServerError, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":           true,
					"calendarAuto": a.getCalendarAutoStatus(),
					"receiptAuto":  a.getReceiptAutoStatus(),
					"settings":     readWallpaperSettings(a.root),
					"status":       a.snapshotStatus(),
				})
				return
			}
			writeJSONError(w, http.StatusBadRequest, "缺少 enabled 参数")
			return
		}

		if !*req.Enabled {
			var restoredMode string
			cfg := a.getBoxConfig()
			prevMode := ""
			var prevWP *WallpaperSettings
			if cfg.CalendarAuto != nil {
				prevMode = cfg.CalendarAuto.PrevRunMode
				if cfg.CalendarAuto.PrevWallpaper != nil {
					cp := *cfg.CalendarAuto.PrevWallpaper
					prevWP = &cp
				}
			}
			wasActive := isCalendarWallpaperActive(a.root)
			_ = os.Remove(calendarWallpaperPath(a.root))
			if wasActive {
				restoredWP := resolveRestoredWallpaperSettings(a.root, prevWP)
				if wErr := writeWallpaperSettings(a.root, restoredWP); wErr != nil {
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("恢复壁纸配置失败: %v", wErr))
					return
				}
			}
			_, err := a.updateBoxConfig(func(c *BoxConfig) error {
				if c.CalendarAuto == nil {
					c.CalendarAuto = &CalendarAutoConfig{}
				}
				c.CalendarAuto.Enabled = false
				c.CalendarAuto.PrevRunMode = ""
				c.CalendarAuto.PrevWallpaper = nil
				c.CalendarAuto.LastError = ""
				return nil
			})
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
				return
			}
			if prevMode == "manual" {
				a.setMode("manual")
				restoredMode = "manual"
			} else {
				a.mu.Lock()
				restoredMode = a.mode
				a.mu.Unlock()
			}
			a.invalidateStatusCache()
			a.syncSystemScreensaverBestEffort()
			a.notifyCalendarWatch()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"restoredMode": restoredMode,
				"settings":     readWallpaperSettings(a.root),
				"calendarAuto": a.getCalendarAutoStatus(),
				"receiptAuto":  a.getReceiptAutoStatus(),
				"status":       a.snapshotStatus(),
			})
			return
		}

		// Enabling daily OWSPACE-style calendar updates.
		prevCfg := a.getBoxConfig()
		a.mu.Lock()
		curRunMode := a.mode
		a.mu.Unlock()
		prevRunMode := curRunMode
		if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.CalendarAuto.PrevRunMode
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevRunMode != "" {
			prevRunMode = prevCfg.ReceiptAuto.PrevRunMode
		}

		curWP := readWallpaperSettings(a.root)
		isDynamicNamed := curWP.Mode == 2 && !curWP.Rotate &&
			(strings.EqualFold(curWP.Name, receiptWallpaperFileName) || strings.EqualFold(curWP.Name, calendarWallpaperFileName))
		var prevWP *WallpaperSettings
		if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.Enabled && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.Enabled && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		} else if !isDynamicNamed {
			cp := curWP
			prevWP = &cp
		} else if prevCfg.CalendarAuto != nil && prevCfg.CalendarAuto.PrevWallpaper != nil {
			cp := *prevCfg.CalendarAuto.PrevWallpaper
			prevWP = &cp
		} else if prevCfg.ReceiptAuto != nil && prevCfg.ReceiptAuto.PrevWallpaper != nil {
			cp := *prevCfg.ReceiptAuto.PrevWallpaper
			prevWP = &cp
		}

		_, err := a.updateBoxConfig(func(c *BoxConfig) error {
			var existing CalendarAutoConfig
			if c.CalendarAuto != nil {
				existing = *c.CalendarAuto
			}
			existing.Enabled = true
			existing.PrevRunMode = prevRunMode
			existing.PrevWallpaper = prevWP
			existing.LastError = ""
			c.CalendarAuto = &existing
			if c.ReceiptAuto != nil {
				c.ReceiptAuto.Enabled = false
				c.ReceiptAuto.PrevRunMode = ""
				c.ReceiptAuto.PrevWallpaper = nil
				c.ReceiptAuto.LastError = ""
			}
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
			return
		}

		if err := a.renderCalendarWallpaperNow(time.Now(), true, "manual"); err != nil {
			_, _ = a.updateBoxConfig(func(c *BoxConfig) error {
				if prevCfg.CalendarAuto != nil {
					cp := *prevCfg.CalendarAuto
					if prevCfg.CalendarAuto.PrevWallpaper != nil {
						wp := *prevCfg.CalendarAuto.PrevWallpaper
						cp.PrevWallpaper = &wp
					}
					c.CalendarAuto = &cp
				} else {
					c.CalendarAuto = nil
				}
				if prevCfg.ReceiptAuto != nil {
					cp := *prevCfg.ReceiptAuto
					if prevCfg.ReceiptAuto.ShowNote != nil {
						v := *prevCfg.ReceiptAuto.ShowNote
						cp.ShowNote = &v
					}
					if prevCfg.ReceiptAuto.PrevWallpaper != nil {
						wp := *prevCfg.ReceiptAuto.PrevWallpaper
						cp.PrevWallpaper = &wp
					}
					c.ReceiptAuto = &cp
				} else {
					c.ReceiptAuto = nil
				}
				return nil
			})
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		_ = os.Remove(receiptWallpaperPath(a.root))
		a.clearCachedReceiptPNG()
		a.cleanupReceiptRawCache()
		wpCfg := WallpaperSettings{
			Mode:   2,
			Rotate: false,
			Name:   calendarWallpaperFileName,
		}
		if err := writeWallpaperSettings(a.root, wpCfg); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("应用壁纸配置失败: %v", err))
			return
		}

		a.setMode("daemon")
		a.invalidateStatusCache()
		a.syncSystemScreensaverBestEffort()
		a.notifyReceiptWatch()
		a.notifyCalendarWatch()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"calendarAuto": a.getCalendarAutoStatus(),
			"receiptAuto":  a.getReceiptAutoStatus(),
			"settings":     readWallpaperSettings(a.root),
			"status":       a.snapshotStatus(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

var supportedFontExts = map[string]bool{
	".ttf": true,
	".otf": true,
	".ttc": true,
}

func isVersionAtLeast(rawVer string, wantMajor, wantMinor, wantPatch int) bool {
	ver := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(rawVer), "v"))
	if ver == "" {
		return false
	}
	if idx := strings.IndexAny(ver, "-+ "); idx >= 0 {
		ver = ver[:idx]
	}
	parts := strings.Split(ver, ".")
	if len(parts) < 2 {
		return false
	}
	parsePart := func(i int) (int, bool) {
		if i >= len(parts) {
			return 0, true
		}
		n, err := strconv.Atoi(parts[i])
		return n, err == nil
	}
	maj, ok0 := parsePart(0)
	min, ok1 := parsePart(1)
	pat, ok2 := parsePart(2)
	if !ok0 || !ok1 || !ok2 {
		return false
	}
	if maj != wantMajor {
		return maj > wantMajor
	}
	if min != wantMinor {
		return min > wantMinor
	}
	return pat >= wantPatch
}

func isLegadoAtLeast(root string, wantMajor, wantMinor, wantPatch int) bool {
	return isVersionAtLeast(ReadLegadoVersion(root), wantMajor, wantMinor, wantPatch)
}

func fontRoleHint(name string) string {
	switch name {
	case "AlibabaPuHuiTi-3-55-Regular.ttf":
		return "菜单优先字体"
	case "LXGWWenKai-Regular.ttf":
		return "正文优先字体"
	default:
		return ""
	}
}

func listAllFonts(root string) []FileEntry {
	sharedDir := filepath.Join(root, "fonts")

	items := listFilesWithExt(sharedDir, supportedFontExts, nil)
	for i := range items {
		items[i].Scope = "shared"
		items[i].Builtin = false
		items[i].RoleHint = fontRoleHint(items[i].Name)
		items[i].Protected = items[i].Name == "LXGWWenKai-Regular.ttf"
		items[i].DisplayName = ReadFontDisplayName(filepath.Join(sharedDir, items[i].Name), items[i].Name, items[i].Size, items[i].ModTime)
	}
	return items
}

func (a *App) handleFonts(w http.ResponseWriter, r *http.Request) {
	sharedDir := filepath.Join(a.root, "fonts")
	switch r.Method {
	case http.MethodGet:
		items := listAllFonts(a.root)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"items":     items,
			"sharedDir": "/mnt/us/fonts",
		})
	case http.MethodPost:
		a.touchActivity()
		if err := os.MkdirAll(sharedDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		tmp := filepath.Join(sharedDir, fmt.Sprintf(".font-%d.tmp", time.Now().UnixNano()))
		origName, written, err := streamUploadToFile(r, tmp)
		if err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		safe := sanitizeUploadFilename(origName)
		ext := strings.ToLower(filepath.Ext(safe))
		if safe == "" || !supportedFontExts[ext] {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusBadRequest, "字体仅支持 TTF / OTF / TTC 格式")
			return
		}
		if err := os.Rename(tmp, filepath.Join(sharedDir, safe)); err != nil {
			_ = os.Remove(tmp)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"fileName": safe,
			"size":     written,
			"scope":    "shared",
		})
	case http.MethodDelete:
		a.touchActivity()
		name := sanitizeUploadFilename(r.URL.Query().Get("name"))
		if name == "" {
			writeJSONError(w, http.StatusNotFound, "字体文件不存在")
			return
		}
		targetPath := filepath.Join(sharedDir, name)
		if !fileExists(targetPath) {
			writeJSONError(w, http.StatusNotFound, "字体文件不存在")
			return
		}
		force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
		if name == "LXGWWenKai-Regular.ttf" && isLegadoAtLeast(a.root, 0, 4, 0) && !force {
			writeJSONError(w, http.StatusConflict, "LXGWWenKai-Regular.ttf 是开源阅读 0.4.0 启动必需的默认正文字体，删除将导致无法启动；如确认删除请勾选强制删除")
			return
		}
		if err := os.Remove(targetPath); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.invalidateStatusCache()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "scope": "shared"})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (a *App) handleFontFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	name := sanitizeUploadFilename(r.URL.Query().Get("name"))
	ext := strings.ToLower(filepath.Ext(name))
	if name == "" || !supportedFontExts[ext] {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(a.root, "fonts", name)
	if !fileExists(p) {
		http.NotFound(w, r)
		return
	}
	switch ext {
	case ".otf":
		w.Header().Set("Content-Type", "font/otf")
	case ".ttc":
		w.Header().Set("Content-Type", "font/collection")
	default:
		w.Header().Set("Content-Type", "font/ttf")
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, p)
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

var storeZipExts = map[string]bool{
	".epub": true, ".zip": true, ".jpg": true, ".jpeg": true, ".png": true,
	".webp": true, ".gif": true, ".gz": true, ".xz": true, ".7z": true,
	".pdf": true, ".azw3": true, ".mobi": true,
	".cbz": true, ".fbz": true, ".docx": true,
}

func legadoBookLimits(filename string) (maxBytes int64, spaceMultiplier int64, known bool) {
	return legadoBookLimitsForVersion(false, filename)
}

func legadoBookLimitsForRoot(root, filename string) (maxBytes int64, spaceMultiplier int64, known bool) {
	return legadoBookLimitsForVersion(isLegadoAtLeast(root, 0, 7, 0), filename)
}

func legadoBookLimitsForVersion(is070Plus bool, filename string) (maxBytes int64, spaceMultiplier int64, known bool) {
	lower := strings.ToLower(strings.TrimSpace(filename))
	if strings.HasSuffix(lower, ".fb2.zip") {
		return 16 << 20, 3, true
	}
	switch filepath.Ext(lower) {
	case ".epub", ".pdf", ".cbz":
		return (4 << 30) - 1, 2, true
	case ".mobi", ".azw3":
		if is070Plus {
			return 512 << 20, 3, true
		}
		return 32 << 20, 3, true
	case ".txt":
		if is070Plus {
			return 256 << 20, 3, true
		}
		return 16 << 20, 3, true
	case ".fb2", ".fbz", ".html", ".htm", ".docx", ".rtf":
		return 16 << 20, 3, true
	default:
		return 0, 0, false
	}
}

func validateBookUploadBudget(root, filename string, size int64) (int, string) {
	is070 := isLegadoAtLeast(root, 0, 7, 0)
	maxBytes, spaceMult, known := legadoBookLimitsForVersion(is070, filename)
	if !known {
		return http.StatusBadRequest, fmt.Sprintf("「%s」格式暂不被开源阅读支持", filename)
	}
	if size > maxBytes {
		verTag := "0.3.0+"
		if is070 {
			verTag = "0.7.0+"
		}
		return http.StatusBadRequest, fmt.Sprintf("「%s」超过开源阅读 %s 单文件上限（当前 %s，上限 %s）", filename, verTag, formatBytes(uint64(size)), formatBytes(uint64(maxBytes)))
	}
	if free, _, err := platformDiskUsage(root); err == nil && free > 0 {
		required := uint64(size)*uint64(spaceMult) + (16 << 20)
		if free < required {
			return http.StatusInsufficientStorage, fmt.Sprintf("Kindle 剩余空间不足（导入「%s」至少需 %s，当前可用 %s）", filename, formatBytes(required), formatBytes(free))
		}
	}
	return 0, ""
}

func listBooksInDir(dir string, filterDocuments bool) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FileEntry{}
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		lower := strings.ToLower(name)
		if filterDocuments && (strings.HasSuffix(lower, ".sh") || strings.HasSuffix(lower, ".tgz") || strings.HasSuffix(lower, ".sdr")) {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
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

func listFilesWithExt(dir string, allowedExt map[string]bool, builtins map[string]bool) []FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FileEntry{}
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if len(allowedExt) > 0 && !allowedExt[ext] {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
			Builtin: builtins != nil && builtins[name],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return !out[i].Builtin
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func countCustomFonts(root string) int {
	return len(listFilesWithExt(filepath.Join(root, "fonts"), supportedFontExts, nil))
}

func sourceSizeWarning(sz int64) string {
	if sz > 16<<20 {
		return fmt.Sprintf("当前 sources.json 大小为 %s，已超出开源阅读 0.3.0+ 的 16 MiB 上限，导入可能被截断或失败", formatBytes(uint64(sz)))
	}
	if sz > 12<<20 {
		return fmt.Sprintf("当前 sources.json 大小为 %s，接近开源阅读 0.3.0+ 的 16 MiB 上限", formatBytes(uint64(sz)))
	}
	return ""
}

func hasSourceReviewRule(item map[string]any) bool {
	for _, k := range []string{"reviewUrl", "chapterReviewUrl", "paragraphReviewUrl", "reviewDetailUrl", "reviewSummaryUrl"} {
		if u, _ := item[k].(string); strings.TrimSpace(u) != "" {
			return true
		}
	}
	if rr, ok := item["ruleReview"]; ok && rr != nil {
		switch v := rr.(type) {
		case string:
			if strings.TrimSpace(v) != "" && strings.TrimSpace(v) != "{}" {
				return true
			}
		case map[string]any:
			if len(v) > 0 {
				return true
			}
		}
	}
	return false
}

func listSourceSummaries(sourcesPath string) []SourceSummary {
	b, err := os.ReadFile(sourcesPath)
	if err != nil {
		return []SourceSummary{}
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return []SourceSummary{}
	}
	out := make([]SourceSummary, 0, len(list))
	for i, item := range list {
		name, _ := item["bookSourceName"].(string)
		u, _ := item["bookSourceUrl"].(string)
		grp, _ := item["bookSourceGroup"].(string)
		cmt, _ := item["bookSourceComment"].(string)
		en := true
		if v, ok := item["enabled"].(bool); ok {
			en = v
		}
		out = append(out, SourceSummary{
			Index:     i,
			Name:      strings.TrimSpace(name),
			URL:       strings.TrimSpace(u),
			Group:     strings.TrimSpace(grp),
			Comment:   strings.TrimSpace(cmt),
			Enabled:   en,
			HasReview: hasSourceReviewRule(item),
		})
	}
	return out
}

func (a *App) getCachedWorkerSources() ([]SourceSummary, bool) {
	a.sourcesCacheMu.RLock()
	defer a.sourcesCacheMu.RUnlock()
	if !a.workerSourcesLoaded {
		return nil, false
	}
	out := make([]SourceSummary, len(a.workerSourcesCache))
	copy(out, a.workerSourcesCache)
	return out, true
}

func (a *App) setCachedWorkerSources(items []SourceSummary) {
	cp := make([]SourceSummary, len(items))
	copy(cp, items)
	a.sourcesCacheMu.Lock()
	a.workerSourcesCache = cp
	a.workerSourcesLoaded = true
	a.sourcesCacheMu.Unlock()
}

func (a *App) clearCachedWorkerSources() {
	a.sourcesCacheMu.Lock()
	a.workerSourcesCache = nil
	a.workerSourcesLoaded = false
	a.sourcesCacheMu.Unlock()
}

func (a *App) updateCachedWorkerSourcesEnabled(updates map[string]bool) {
	if len(updates) == 0 {
		return
	}
	a.sourcesCacheMu.Lock()
	defer a.sourcesCacheMu.Unlock()
	if !a.workerSourcesLoaded {
		return
	}
	for i := range a.workerSourcesCache {
		src := strings.TrimSpace(a.workerSourcesCache[i].Source)
		u := strings.TrimSpace(a.workerSourcesCache[i].URL)
		if val, ok := updates[src]; ok {
			a.workerSourcesCache[i].Enabled = val
		} else if val, ok := updates[u]; ok {
			a.workerSourcesCache[i].Enabled = val
		}
	}
}

func countEnabledSummaries(items []SourceSummary) int {
	n := 0
	for _, it := range items {
		if it.Enabled {
			n++
		}
	}
	return n
}

func isWorkerSourceFallbackErr(err error) bool {
	var wErr *workerOpError
	if !errors.As(err, &wErr) {
		return false
	}
	switch wErr.Code {
	case "preview_unsupported", "missing_worker", "unsupported_worker_op":
		return true
	default:
		return false
	}
}

func enrichWorkerSourcesWithInbox(workerItems []WorkerSourceItem, sourcesPath string) []SourceSummary {
	inbox := listSourceSummaries(sourcesPath)
	byURL := make(map[string]SourceSummary, len(inbox))
	byHash12 := make(map[string]SourceSummary, len(inbox))
	byName := make(map[string]SourceSummary, len(inbox))
	for _, meta := range inbox {
		if u := strings.TrimSpace(meta.URL); u != "" {
			if _, exists := byURL[u]; !exists {
				byURL[u] = meta
			}
			if h := legadoSourceURLHash12(u); h != "" {
				if _, exists := byHash12[h]; !exists {
					byHash12[h] = meta
				}
			}
		}
		if n := strings.TrimSpace(meta.Name); n != "" {
			if _, exists := byName[n]; !exists {
				byName[n] = meta
			}
		}
	}

	out := make([]SourceSummary, 0, len(workerItems))
	for i, wi := range workerItems {
		src := strings.TrimSpace(wi.Source)
		u := strings.TrimSpace(wi.URL)
		if u == "" && (strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://")) {
			u = src
		}
		name := strings.TrimSpace(wi.Name)
		meta, hasMeta := byURL[u]
		if !hasMeta && src != "" && src != u {
			meta, hasMeta = byURL[src]
		}
		if !hasMeta {
			if h, ok := legadoSourceFileHash12(src); ok {
				meta, hasMeta = byHash12[h]
			}
		}
		if !hasMeta && name != "" {
			meta, hasMeta = byName[name]
		}

		group := ""
		comment := ""
		hasReview := false
		if hasMeta {
			group = meta.Group
			comment = meta.Comment
			hasReview = meta.HasReview
			if u == "" {
				u = meta.URL
			}
		}

		out = append(out, SourceSummary{
			Index:        i,
			Source:       src,
			Name:         name,
			URL:          u,
			Group:        group,
			Comment:      comment,
			Enabled:      wi.Enabled,
			HasReview:    hasReview,
			Capabilities: wi.Capabilities,
		})
	}
	return out
}

func syncInboxSourceEnabled(sourcesPath string, updates map[string]bool) {
	if len(updates) == 0 {
		return
	}
	b, err := os.ReadFile(sourcesPath)
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return
	}
	hashUpdates := make(map[string]bool)
	for k, v := range updates {
		if h, ok := legadoSourceFileHash12(k); ok {
			hashUpdates[h] = v
		}
	}
	changed := false
	for _, item := range list {
		u, _ := item["bookSourceUrl"].(string)
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		val, ok := updates[u]
		if !ok {
			if h := legadoSourceURLHash12(u); h != "" {
				val, ok = hashUpdates[h]
			}
		}
		if ok {
			cur, hasCur := item["enabled"].(bool)
			if !hasCur || cur != val {
				item["enabled"] = val
				changed = true
			}
		}
	}
	if changed {
		_ = writeSourcesAtomic(sourcesPath, list)
	}
}

func writeSourcesAtomic(sourcesPath string, list []map[string]any) error {
	outBytes, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化书源失败: %w", err)
	}
	tmpPath := sourcesPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("写入书源失败: %w", err)
	}
	if err := os.Rename(tmpPath, sourcesPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("替换 sources.json 失败: %w", err)
	}
	return nil
}

func streamUploadToFile(r *http.Request, dstPath string) (string, int64, error) {
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", 0, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", 0, fmt.Errorf("读取上传表单失败: %w", err)
			}
			fn := part.FileName()
			if fn == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			if fn == "" {
				fn = r.Header.Get("X-Filename")
			}
			n, copyErr := copyStreamToFile(part, dstPath)
			_ = part.Close()
			if copyErr != nil {
				return "", 0, copyErr
			}
			return fn, n, nil
		}
		return "", 0, errors.New("未找到上传的文件字段")
	}

	fn := r.Header.Get("X-Filename")
	if fn == "" {
		fn = r.URL.Query().Get("filename")
	}
	n, copyErr := copyStreamToFile(r.Body, dstPath)
	if copyErr != nil {
		return "", 0, copyErr
	}
	return fn, n, nil
}

func copyStreamToFile(src io.Reader, dstPath string) (int64, error) {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败: %w", err)
	}
	buf := make([]byte, 256*1024)
	n, err := io.CopyBuffer(out, src, buf)
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("写入文件失败: %w", err)
	}
	if n == 0 {
		return 0, errors.New("上传的文件为空")
	}
	return n, nil
}

func wallpaperSettingsPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "sleep-wallpaper")
}

func readWallpaperSettings(root string) WallpaperSettings {
	b, err := os.ReadFile(wallpaperSettingsPath(root))
	if err != nil {
		return WallpaperSettings{}
	}
	raw := strings.ReplaceAll(string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})), "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	start := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) != "" {
			start = i
			break
		}
	}
	if start < 0 {
		return WallpaperSettings{}
	}
	line0 := strings.TrimSpace(lines[start])
	line1 := ""
	if start+1 < len(lines) {
		line1 = sanitizeUploadFilename(lines[start+1])
	}
	low0 := strings.ToLower(line0)

	if strings.HasPrefix(low0, "v2 ") {
		fields := strings.Fields(line0)
		cfg := WallpaperSettings{Name: line1}
		if len(fields) >= 2 {
			if m, err := strconv.Atoi(fields[1]); err == nil && m >= 0 && m <= 2 {
				cfg.Mode = m
			}
		}
		if len(fields) >= 3 {
			if r, err := strconv.Atoi(fields[2]); err == nil && r != 0 {
				cfg.Rotate = true
			}
		}
		return cfg
	}
	if strings.HasPrefix(low0, "v1 ") {
		fields := strings.Fields(line0)
		cfg := WallpaperSettings{Name: line1}
		if len(fields) >= 2 {
			if m, err := strconv.Atoi(fields[1]); err == nil && m >= 0 && m <= 2 {
				cfg.Mode = m
			}
		}
		if len(fields) >= 4 && (fields[2] != "0" || fields[3] != "0") {
			cfg.Rotate = true
		}
		return cfg
	}
	if line0 == "2" {
		return WallpaperSettings{Mode: 2, Rotate: false, Name: line1}
	}
	if low0 == "cover" {
		return WallpaperSettings{Mode: 1, Rotate: false, Name: line1}
	}
	if strings.HasPrefix(low0, "system") || low0 == "default" || low0 == "none" {
		return WallpaperSettings{Mode: 0, Rotate: false, Name: line1}
	}
	val := line0
	if strings.HasPrefix(low0, "custom:") {
		val = strings.TrimSpace(val[len("custom:"):])
		return WallpaperSettings{Mode: 2, Rotate: false, Name: sanitizeUploadFilename(val)}
	}
	safe := sanitizeUploadFilename(val)
	ext := strings.ToLower(filepath.Ext(safe))
	if safe != "" && (ext == ".png" || ext == ".jpg" || ext == ".jpeg") {
		return WallpaperSettings{Mode: 2, Rotate: false, Name: safe}
	}
	return WallpaperSettings{}
}

func writeWallpaperSettings(root string, cfg WallpaperSettings) error {
	p := wallpaperSettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if cfg.Mode < 0 || cfg.Mode > 2 {
		cfg.Mode = 0
	}
	rot := 0
	if cfg.Rotate {
		rot = 1
	}
	name := sanitizeUploadFilename(cfg.Name)
	content := fmt.Sprintf("v2 %d %d\n%s\n", cfg.Mode, rot, name)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func readActiveWallpaperName(root string) string {
	cfg := readWallpaperSettings(root)
	if cfg.Mode == 2 {
		return cfg.Name
	}
	return ""
}

func readUploadBytes(r *http.Request, maxBytes int64) ([]byte, error) {
	_, data, err := readUploadBytesWithName(r, maxBytes)
	return data, err
}

func readUploadBytesWithName(r *http.Request, maxBytes int64) (string, []byte, error) {
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", nil, errors.New("multipart 请求缺少 boundary")
		}
		mr := multipart.NewReader(r.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", nil, fmt.Errorf("读取表单失败: %w", err)
			}
			if part.FileName() == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			fn := part.FileName()
			if fn == "" {
				fn = r.Header.Get("X-Filename")
			}
			data, readErr := io.ReadAll(io.LimitReader(part, maxBytes+1))
			_ = part.Close()
			if readErr != nil {
				return "", nil, readErr
			}
			if int64(len(data)) > maxBytes {
				return "", nil, errors.New("上传内容过大")
			}
			return fn, data, nil
		}
		return "", nil, errors.New("未找到上传的文件")
	}

	fn := r.Header.Get("X-Filename")
	if fn == "" {
		fn = r.URL.Query().Get("filename")
	}
	data, readErr := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if readErr != nil {
		return "", nil, readErr
	}
	if int64(len(data)) > maxBytes {
		return "", nil, errors.New("上传内容过大")
	}
	return fn, data, nil
}

func parseBookSourcesJSON(raw []byte) ([]map[string]any, error) {
	valid, _, err := parseBookSourcesJSONWithStats(raw)
	return valid, err
}

func parseBookSourcesJSONWithStats(raw []byte) ([]map[string]any, int, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, 0, errors.New("书源文件内容为空")
	}

	var valid []map[string]any
	skipped := 0

	if trimmed[0] == '[' {
		var rawElems []json.RawMessage
		if err := json.Unmarshal(trimmed, &rawElems); err != nil {
			return nil, 0, fmt.Errorf("无效的书源 JSON 数组: %w", err)
		}
		valid = make([]map[string]any, 0, len(rawElems))
		for _, elem := range rawElems {
			var item map[string]any
			if err := json.Unmarshal(elem, &item); err != nil || item == nil {
				skipped++
				continue
			}
			u, _ := item["bookSourceUrl"].(string)
			n, _ := item["bookSourceName"].(string)
			if strings.TrimSpace(u) == "" && strings.TrimSpace(n) == "" {
				skipped++
				continue
			}
			valid = append(valid, item)
		}
	} else if trimmed[0] == '{' {
		var single map[string]any
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return nil, 0, fmt.Errorf("无效的书源 JSON 对象: %w", err)
		}
		if single != nil {
			u, _ := single["bookSourceUrl"].(string)
			n, _ := single["bookSourceName"].(string)
			if strings.TrimSpace(u) == "" && strings.TrimSpace(n) == "" {
				skipped++
			} else {
				valid = append(valid, single)
			}
		} else {
			skipped++
		}
	} else {
		return nil, 0, errors.New("书源必须是有效的 Legado 3.0 JSON 对象或数组")
	}

	if len(valid) == 0 {
		return nil, skipped, errors.New("JSON 中未包含有效的 bookSourceUrl 或 bookSourceName 书源条目")
	}
	return valid, skipped, nil
}

func mergeBookSources(existing, incoming []map[string]any) ([]map[string]any, int, int) {
	result := make([]map[string]any, 0, len(existing)+len(incoming))
	idxByKey := make(map[string]int, len(existing))
	sourceKey := func(item map[string]any) string {
		if u, ok := item["bookSourceUrl"].(string); ok && strings.TrimSpace(u) != "" {
			return "url:" + strings.TrimSpace(u)
		}
		if n, ok := item["bookSourceName"].(string); ok && strings.TrimSpace(n) != "" {
			return "name:" + strings.TrimSpace(n)
		}
		return ""
	}
	for _, item := range existing {
		pos := len(result)
		result = append(result, item)
		if k := sourceKey(item); k != "" {
			idxByKey[k] = pos
		}
	}
	added, updated := 0, 0
	for _, item := range incoming {
		k := sourceKey(item)
		if k != "" {
			if pos, ok := idxByKey[k]; ok {
				result[pos] = item
				updated++
				continue
			}
			idxByKey[k] = len(result)
		}
		result = append(result, item)
		added++
	}
	return result, added, updated
}

func countSourcesFile(root string) int {
	p := filepath.Join(root, "kindle-legado", "inbox", "sources.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	list, err := parseBookSourcesJSON(b)
	if err != nil {
		return 0
	}
	return len(list)
}

func sanitizeUploadFilename(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || base == "/" {
		return ""
	}
	clean := strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == 0 {
			return -1
		}
		return r
	}, base)
	return strings.TrimSpace(clean)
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
