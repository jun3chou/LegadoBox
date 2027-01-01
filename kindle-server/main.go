package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/image/font/sfnt"
)

var AppVersion = "5.3.1"

//go:embed web/*
var webAssetsFS embed.FS

type App struct {
	root         string
	port         int
	discoverPort int
	deviceName   string
	bootID       string

	mu                  sync.Mutex
	mode                string
	idleTimeout         time.Duration
	lastActive          time.Time
	lastUserActive      time.Time
	launchedByLegado    bool
	legadoSeenRunning   bool
	legadoExitedAt      time.Time
	legadoGraceDuration time.Duration
	legadoPollInterval  time.Duration
	opMu                sync.Mutex
	readerMirrorMu      sync.Mutex

	requirePin     bool
	activePin      string
	localToken     string
	sessions       map[string]time.Time
	authFails      map[string][]time.Time
	pairCodes      map[string]time.Time
	handoffTickets map[string]time.Time

	statusCacheMu sync.Mutex
	statusCache   appStatusCache

	sourcesCacheMu      sync.RWMutex
	workerSourcesLoaded bool
	workerSourcesCache  []SourceSummary

	configMu   sync.Mutex
	boxCfg     BoxConfig
	serialTail string

	webdavMu            sync.RWMutex
	webdavRev           int64
	webdavETagCache     map[string]webdavETagEntry
	lan                 lanStore
	webdavMirrorMu      sync.Mutex
	webdavMirrorPending map[string]bool
	webdavMirrorRunning bool

	readingMu          sync.Mutex
	stubMu             sync.Mutex
	legadoCtrlMu       sync.Mutex
	deviceCtrlMu       sync.Mutex
	searchCancelMu     sync.Mutex
	activeSearchCancel context.CancelFunc
	activeSearchGen    uint64

	selfUpdateMu          sync.Mutex
	autoUpdateEnabled     bool
	selfUpdateChecking    bool
	selfUpdateLastAttempt time.Time
	selfUpdateCache       SelfUpdateCache

	legadoRemoteMu      sync.Mutex
	legadoRemoteCacheAt time.Time
	legadoRemoteCache   *LegadoRemoteCheckResult

	receiptAutoMu        sync.Mutex
	receiptRenderMu      sync.Mutex
	receiptFontMu        sync.Mutex
	receiptSerifPath     string
	receiptSerifSig      fileSig
	receiptSerifFont     *sfnt.Font
	receiptSerifUsedAt   time.Time
	receiptFontSet       *receiptFontSet
	receiptTmplKey       string
	receiptBaseKey       string
	receiptWatchSig         string
	receiptPendingRender    bool
	receiptBookPendingID    string
	receiptBookPendingSince time.Time
	receiptExitPending      bool
	receiptExitAt           time.Time
	receiptStateSig         string
	receiptStateBook     ShelfBook
	receiptStateStats    ReadingStatsResponse
	receiptPNGData       []byte
	receiptPNGSig        fileSig

	calendarAutoMu   sync.Mutex
	calendarRenderMu sync.Mutex

	zlibMu         sync.Mutex
	zlibTaskMu     sync.Mutex
	zlibTask       *ZLibDownloadTask
	zlibTaskCancel context.CancelFunc

	kmoeMu         sync.Mutex
	kmoeTaskMu     sync.Mutex
	kmoeTask       *KmoeDownloadTask
	kmoeTaskCancel context.CancelFunc

	webdavBooksMu         sync.Mutex
	webdavBooksTaskMu     sync.Mutex
	webdavBooksTask       *WebDavBooksDownloadTask
	webdavBooksTaskCancel context.CancelFunc

	sysScreensaverMu      sync.Mutex
	sysScreensaverTimerMu sync.Mutex
	sysScreensaverTimer   *time.Timer

	updateJobMu sync.Mutex
	updateJob   *LegadoUpdateJob

	batteryMu        sync.Mutex
	batterySamples   []BatterySample
	batteryLoaded    bool
	batteryDirty     bool
	batteryLastFlush time.Time

	inboxCleanMu       sync.Mutex
	inboxCleanShelfSig fileSig
	inboxCleanDirSig   fileSig

	udpMu      sync.Mutex
	udpConn    net.PacketConn
	udpWaiters map[string]chan discoveredUDPReply

	shutdownOnce  sync.Once
	shutdownCh    chan struct{}
	modeCh        chan struct{}
	receiptWakeCh chan struct{}
	calendarCfgCh chan struct{}
	syncWakeCh    chan struct{}
	batteryWakeCh chan struct{}

	bleTurn  bleReceiver
	sleeping atomic.Bool
	mdnsMu   sync.Mutex
	mdnsSrv  *mdnsResponder

	batchStageMu   sync.Mutex
	batchStageID   string
	batchStagePath string
	batchStageName string
	batchStageSize int64
	batchStageAt   time.Time
}

var (
	startLegadoFn        = platformStartLegado
	stopLegadoFn         = platformStopLegado
	getDeviceLightFn     = platformGetDeviceLight
	setDeviceLightFn     = platformSetDeviceLight
	refreshScreenFn      = platformRefreshScreen
	lockKindleFn         = platformLockKindle
	turnPageFn           = platformTurnPage
	enableAirplaneModeFn = platformEnableAirplaneMode
	cleanupWorkerCacheFn = platformCleanupWorkerCache
)

type fileSig struct {
	exists      bool
	size        int64
	modUnixNano int64
}

type appStatusCache struct {
	legadoVerReady bool
	legadoVerSig   fileSig
	legadoVersion  string

	sourcesReady bool
	sourcesSig   fileSig
	sourcesCount int

	readingTimeReady bool
	readingTimeSig   fileSig
	readingTimeV2Sig fileSig
	readingPeersSig  fileSig
	readingTimeDate  string
	readingTime      ReadingTime

	shelfAt               time.Time
	shelfFileSig          fileSig
	progressDirSig        fileSig
	recentProgSig         fileSig
	recentAnnSig          fileSig
	shelfCount            int
	finishedCount         int
	totalAnnotationsCount int
	recentBook            *ShelfBook

	peerShelfAt      time.Time
	peerShelfFileSig fileSig
	peerShelfCount   int
	peerRecentBook   *ShelfBook

	inboxAt         time.Time
	inboxDirSig     fileSig
	inboxBooksCount int

	docsAt         time.Time
	docsDirSig     fileSig
	docsBooksCount int

	wpAt            time.Time
	wpDirSig        fileSig
	wallpapersCount int

	fontsAt           time.Time
	sharedFontsDirSig fileSig
	customFontsCount  int
}

func fileStatSig(path string) fileSig {
	info, err := os.Stat(path)
	if err != nil {
		return fileSig{}
	}
	return fileSig{
		exists:      true,
		size:        info.Size(),
		modUnixNano: info.ModTime().UnixNano(),
	}
}

func NewApp(root string, port int, mode, deviceName string, idleTimeout time.Duration) *App {
	app := &App{
		root:         root,
		port:         port,
		discoverPort: 18950,
		mode:         mode,
		deviceName:   deviceName,
		bootID:       fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano()),
		idleTimeout:         idleTimeout,
		lastActive:          time.Now(),
		legadoGraceDuration: 2 * time.Minute,
		legadoPollInterval:  10 * time.Second,
		sessions:       make(map[string]time.Time),
		authFails:      make(map[string][]time.Time),
		pairCodes:      make(map[string]time.Time),
		handoffTickets: make(map[string]time.Time),
		udpWaiters:     make(map[string]chan discoveredUDPReply),
		shutdownCh:    make(chan struct{}),
		modeCh:        make(chan struct{}, 1),
		receiptWakeCh: make(chan struct{}, 1),
		calendarCfgCh: make(chan struct{}, 1),
		syncWakeCh:    make(chan struct{}, 1),
		batteryWakeCh: make(chan struct{}, 1),
	}
	app.initAuth()
	app.initSyncState()
	app.initRunMode()
	app.initSelfUpdateState()
	return app
}

func (a *App) initRunMode() {
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()

	if mode == "daemon" {
		a.mu.Lock()
		a.idleTimeout = 0
		a.mu.Unlock()
		if a.getBoxConfig().RunMode != "daemon" {
			_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
				cfg.RunMode = "daemon"
				return nil
			})
		}
		return
	}

	if a.getBoxConfig().RunMode == "daemon" {
		a.mu.Lock()
		a.mode = "daemon"
		a.idleTimeout = 0
		a.mu.Unlock()
		return
	}

	a.mu.Lock()
	a.mode = "manual"
	a.mu.Unlock()
}

func (a *App) touchActivity() {
	if a.isDeviceSleeping() {
		a.setDeviceSleeping(false)
	}
	a.recordUserActivity()
}

func (a *App) recordUserActivity() {
	now := time.Now()
	a.mu.Lock()
	a.lastActive = now
	a.lastUserActive = now
	a.legadoExitedAt = time.Time{}
	a.mu.Unlock()
}

func (a *App) isDeviceSleeping() bool {
	if a == nil {
		return false
	}
	return a.sleeping.Load()
}

func (a *App) setMDNSResponder(r *mdnsResponder) {
	if a == nil {
		return
	}
	a.mdnsMu.Lock()
	a.mdnsSrv = r
	a.mdnsMu.Unlock()
}

func (a *App) setDeviceSleeping(sleeping bool) {
	if a == nil {
		return
	}
	prev := a.sleeping.Swap(sleeping)
	if prev == sleeping {
		return
	}
	a.syncBLETurn()
	a.mdnsMu.Lock()
	mdnsSrv := a.mdnsSrv
	a.mdnsMu.Unlock()

	if sleeping {
		a.stopLANTransfers()
		if mdnsSrv != nil {
			mdnsSrv.Suspend()
		}
		cleanupWorkerCacheFn()
		go a.evictReceiptCachesOnSleep()
		a.notifySyncLifecycle()
		notifyChan(a.batteryWakeCh)
	} else {
		if mdnsSrv != nil {
			go mdnsSrv.Resume()
		}
		a.notifySyncLifecycle()
		a.notifyReceiptWatch()
		notifyChan(a.batteryWakeCh)
	}
}

func (a *App) watchPowerEvents() {
	evCh := startPowerEventWatcherFn(a.shutdownCh)
	if evCh == nil {
		return
	}
	for {
		select {
		case <-a.shutdownCh:
			return
		case ev, ok := <-evCh:
			if !ok {
				return
			}
			switch ev {
			case powerEventSleep:
				a.setDeviceSleeping(true)
			case powerEventWake:
				a.setDeviceSleeping(false)
			}
		}
	}
}

func (a *App) setModeInMemory(mode string) {
	a.mu.Lock()
	a.mode = mode
	if mode == "daemon" {
		a.idleTimeout = 0
	} else {
		a.idleTimeout = 15 * time.Minute
	}
	a.lastActive = time.Now()
	a.legadoExitedAt = time.Time{}
	a.mu.Unlock()
	a.notifyModeChange()
}

func (a *App) setMode(mode string) {
	a.setModeInMemory(mode)
	if a.getBoxConfig().RunMode != mode {
		_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
			cfg.RunMode = mode
			return nil
		})
	}
}

func notifyChan(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (a *App) notifyModeChange()    { notifyChan(a.modeCh) }
func (a *App) notifyReceiptWatch()  { notifyChan(a.receiptWakeCh) }
func (a *App) notifyCalendarWatch() { notifyChan(a.calendarCfgCh) }
func (a *App) notifySyncLifecycle() { notifyChan(a.syncWakeCh) }

func (a *App) triggerShutdown() {
	a.shutdownOnce.Do(func() {
		close(a.shutdownCh)
		a.stopLANTransfers()
		a.syncBLETurn()
		a.sysScreensaverTimerMu.Lock()
		if a.sysScreensaverTimer != nil {
			a.sysScreensaverTimer.Stop()
			a.sysScreensaverTimer = nil
		}
		a.sysScreensaverTimerMu.Unlock()
	})
}

func (a *App) invalidateStatusCache() {
	a.statusCacheMu.Lock()
	a.statusCache = appStatusCache{}
	a.statusCacheMu.Unlock()
}

func (a *App) invalidateWallpaperStatusCache() {
	a.statusCacheMu.Lock()
	a.statusCache.wpAt = time.Time{}
	a.statusCache.wpDirSig = fileSig{}
	a.statusCacheMu.Unlock()
}

func (a *App) snapshotRunModeStatus() map[string]any {
	a.mu.Lock()
	mode := a.mode
	idleTimeout := a.idleTimeout
	lastActive := a.lastActive
	legadoExitedAt := a.legadoExitedAt
	a.mu.Unlock()

	var idleRemainingSec int64
	if mode == "manual" && idleTimeout > 0 {
		anchor := lastActive
		if !legadoExitedAt.IsZero() && legadoExitedAt.After(anchor) {
			anchor = legadoExitedAt
		}
		if rem := idleTimeout - time.Since(anchor); rem > 0 {
			idleRemainingSec = int64(rem.Seconds())
		}
	}
	return map[string]any{
		"mode":             mode,
		"idleTimeoutSec":   int64(idleTimeout.Seconds()),
		"idleRemainingSec": idleRemainingSec,
		"wallpapersCount":  len(listUserWallpapers(a.root)),
	}
}

type peerSummary struct {
	Port             int
	Mode             string
	IdleTimeoutSec   int64
	IdleRemainingSec int64
	FreeBytes        uint64
	TotalBytes       uint64
	LegadoVersion    string
	LegadoRunning    bool
	ShelfCount       int
	RecentBook       *ShelfBook
	ReadingTime      ReadingTime
	Model            string
	ModelCode        string
	ModelFamily      string
	Firmware         string
	IP               string
	BatteryLevel     int
	BatteryStatus    string
}

func (a *App) snapshotPeerSummary(includeDisk bool) peerSummary {
	a.mu.Lock()
	last := a.lastActive
	mode := a.mode
	idleTimeout := a.idleTimeout
	exitedAt := a.legadoExitedAt
	grace := a.legadoGraceDuration
	a.mu.Unlock()

	var idleTimeoutSec int64
	var idleRemainingSec int64
	if idleTimeout > 0 {
		if !exitedAt.IsZero() && grace > 0 {
			idleTimeoutSec = int64(grace.Seconds())
			rem := grace - time.Since(exitedAt)
			if rem > 0 {
				idleRemainingSec = int64(rem.Seconds())
			}
		} else {
			idleTimeoutSec = int64(idleTimeout.Seconds())
			rem := idleTimeout - time.Since(last)
			if rem > 0 {
				idleRemainingSec = int64(rem.Seconds())
			}
		}
	}

	var freeBytes, totalBytes uint64
	if includeDisk {
		freeBytes, totalBytes, _ = platformDiskUsage(a.root)
	}
	tel := platformPeerTelemetry()
	now := time.Now()
	todayStr := now.Format("20060102")

	legadoVerSig := fileStatSig(filepath.Join(a.root, "kindle-legado", "VERSION"))
	rtSig := fileStatSig(filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time"))
	rtV2Sig := fileStatSig(filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-v2"))
	peersSig := fileStatSig(filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-peers-v1"))
	shelfSig := fileStatSig(filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json"))

	const peerShelfTTL = 60 * time.Second

	a.statusCacheMu.Lock()
	c := &a.statusCache
	needReadingTime := !c.readingTimeReady || c.readingTimeSig != rtSig || c.readingTimeV2Sig != rtV2Sig || c.readingPeersSig != peersSig || c.readingTimeDate != todayStr
	readingTime := c.readingTime
	needLegadoVer := !c.legadoVerReady || c.legadoVerSig != legadoVerSig
	legadoVersion := c.legadoVersion

	needPeerShelf := c.peerShelfAt.IsZero() || now.Sub(c.peerShelfAt) >= peerShelfTTL || c.peerShelfFileSig != shelfSig
	shelfCount := c.peerShelfCount
	var recent *ShelfBook
	if c.peerRecentBook != nil {
		b := *c.peerRecentBook
		recent = &b
	}
	a.statusCacheMu.Unlock()

	if needLegadoVer {
		ver := ReadLegadoVersion(a.root)
		a.statusCacheMu.Lock()
		c = &a.statusCache
		c.legadoVersion = ver
		c.legadoVerSig = legadoVerSig
		c.legadoVerReady = true
		legadoVersion = ver
		a.statusCacheMu.Unlock()
	}

	if needReadingTime {
		rt := a.getMergedReadingTime(now)
		a.statusCacheMu.Lock()
		c = &a.statusCache
		c.readingTime = rt
		c.readingTimeSig = rtSig
		c.readingTimeV2Sig = rtV2Sig
		c.readingPeersSig = peersSig
		c.readingTimeDate = todayStr
		c.readingTimeReady = true
		readingTime = rt
		a.statusCacheMu.Unlock()
	}

	if needPeerShelf {
		peerCount, recentCopy := ReadLegadoShelfSummary(a.root)
		a.statusCacheMu.Lock()
		c = &a.statusCache
		c.peerShelfCount = peerCount
		c.peerRecentBook = recentCopy
		c.peerShelfFileSig = shelfSig
		c.peerShelfAt = now
		shelfCount = c.peerShelfCount
		if c.peerRecentBook != nil {
			b := *c.peerRecentBook
			recent = &b
		} else {
			recent = nil
		}
		a.statusCacheMu.Unlock()
	}

	return peerSummary{
		Port:             a.port,
		Mode:             mode,
		IdleTimeoutSec:   idleTimeoutSec,
		IdleRemainingSec: idleRemainingSec,
		FreeBytes:        freeBytes,
		TotalBytes:       totalBytes,
		LegadoVersion:    legadoVersion,
		LegadoRunning:    isLegadoRunningFn(),
		ShelfCount:       shelfCount,
		RecentBook:       recent,
		ReadingTime:      readingTime,
		Model:            tel.Model,
		ModelCode:        tel.ModelCode,
		ModelFamily:      tel.ModelFamily,
		Firmware:         tel.Firmware,
		IP:               tel.IP,
		BatteryLevel:     tel.BatteryLevel,
		BatteryStatus:    tel.BatteryStatus,
	}
}

func (a *App) snapshotStatus() StatusResponse {
	a.mu.Lock()
	last := a.lastActive
	mode := a.mode
	idleTimeout := a.idleTimeout
	exitedAt := a.legadoExitedAt
	grace := a.legadoGraceDuration
	a.mu.Unlock()

	var idleTimeoutSec int64
	var idleRemainingSec int64
	if idleTimeout > 0 {
		if !exitedAt.IsZero() && grace > 0 {
			idleTimeoutSec = int64(grace.Seconds())
			rem := grace - time.Since(exitedAt)
			if rem > 0 {
				idleRemainingSec = int64(rem.Seconds())
			}
		} else {
			idleTimeoutSec = int64(idleTimeout.Seconds())
			rem := idleTimeout - time.Since(last)
			if rem > 0 {
				idleRemainingSec = int64(rem.Seconds())
			}
		}
	}

	freeBytes, totalBytes, _ := platformDiskUsage(a.root)
	tel := platformTelemetry()
	tel.MdnsHost = a.mdnsHostName()
	now := time.Now()
	todayStr := now.Format("20060102")

	legadoVerPath := filepath.Join(a.root, "kindle-legado", "VERSION")
	legadoVerSig := fileStatSig(legadoVerPath)
	sourcesPath := filepath.Join(a.root, "kindle-legado", "inbox", "sources.json")
	sourcesSig := fileStatSig(sourcesPath)
	rtPath := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time")
	rtSig := fileStatSig(rtPath)
	rtV2Path := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-v2")
	rtV2Sig := fileStatSig(rtV2Path)
	peersSig := fileStatSig(filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-peers-v1"))
	shelfPath := filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	shelfSig := fileStatSig(shelfPath)
	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	progressDirSig := fileStatSig(progressDir)
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	inboxDirSig := fileStatSig(inboxDir)
	docsDir := filepath.Join(a.root, "documents")
	docsDirSig := fileStatSig(docsDir)
	wpDir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	wpDirSig := fileStatSig(wpDir)
	sharedFontsDir := filepath.Join(a.root, "fonts")
	sharedFontsDirSig := fileStatSig(sharedFontsDir)

	const dirTTL = 60 * time.Second

	cachedWorkerSources, hasWorkerSources := a.getCachedWorkerSources()

	a.statusCacheMu.Lock()
	c := &a.statusCache
	needReadingTime := !c.readingTimeReady || c.readingTimeSig != rtSig || c.readingTimeV2Sig != rtV2Sig || c.readingPeersSig != peersSig || c.readingTimeDate != todayStr
	readingTime := c.readingTime
	a.statusCacheMu.Unlock()

	if needReadingTime {
		rt := a.getMergedReadingTime(now)
		a.statusCacheMu.Lock()
		c = &a.statusCache
		c.readingTime = rt
		c.readingTimeSig = rtSig
		c.readingTimeV2Sig = rtV2Sig
		c.readingPeersSig = peersSig
		c.readingTimeDate = todayStr
		c.readingTimeReady = true
		readingTime = rt
		a.statusCacheMu.Unlock()
	}

	a.statusCacheMu.Lock()
	c = &a.statusCache

	needLegadoVer := !c.legadoVerReady || c.legadoVerSig != legadoVerSig
	legadoVersion := c.legadoVersion

	needSources := !c.sourcesReady || c.sourcesSig != sourcesSig
	sourcesCount := c.sourcesCount

	var recentProgSig fileSig
	var recentAnnSig fileSig
	if c.recentBook != nil && c.recentBook.ID != "" {
		if safeID := c.recentBook.progressID(); safeID != "" {
			recentProgSig = fileStatSig(filepath.Join(progressDir, safeID+".json"))
			recentAnnSig = annotationFileStatSig(a.root, safeID)
		}
	}
	needShelf := c.shelfAt.IsZero() || now.Sub(c.shelfAt) >= dirTTL || c.shelfFileSig != shelfSig || c.progressDirSig != progressDirSig || c.recentProgSig != recentProgSig || c.recentAnnSig != recentAnnSig
	shelfCount := c.shelfCount
	finishedCount := c.finishedCount
	totalAnnotationsCount := c.totalAnnotationsCount
	var recent *ShelfBook
	if c.recentBook != nil {
		b := *c.recentBook
		recent = &b
	}

	needInbox := c.inboxAt.IsZero() || now.Sub(c.inboxAt) >= dirTTL || c.inboxDirSig != inboxDirSig
	inboxBooks := c.inboxBooksCount

	needDocs := c.docsAt.IsZero() || now.Sub(c.docsAt) >= dirTTL || c.docsDirSig != docsDirSig
	docsBooks := c.docsBooksCount

	needWp := c.wpAt.IsZero() || now.Sub(c.wpAt) >= dirTTL || c.wpDirSig != wpDirSig
	wallpapersCount := c.wallpapersCount

	needFonts := c.fontsAt.IsZero() || now.Sub(c.fontsAt) >= dirTTL || c.sharedFontsDirSig != sharedFontsDirSig
	customFontsCount := c.customFontsCount

	a.statusCacheMu.Unlock()

	var (
		newLegadoVer     string
		newSourcesCount  int
		newShelfCount    int
		newFinishedCount int
		newTotalAnnCount int
		newRecentCopy    *ShelfBook
		nextProgSig      fileSig
		nextAnnSig       fileSig
		newInboxCount    int
		newDocsCount     int
		newWpCount       int
		newFontsCount    int
	)
	if needLegadoVer {
		newLegadoVer = ReadLegadoVersion(a.root)
		legadoVersion = newLegadoVer
	}
	if needSources {
		newSourcesCount = countSourcesFile(a.root)
		sourcesCount = newSourcesCount
	}
	if needShelf {
		shelf := ReadLegadoShelf(a.root)
		newShelfCount = len(shelf)
		for _, b := range shelf {
			if b.Finished {
				newFinishedCount++
			}
			if safeID := b.progressID(); safeID != "" {
				newTotalAnnCount += countBookNotesAndHighlights(a.root, safeID)
			}
		}
		newRecentCopy = pickRecentShelfBook(shelf)
		if newRecentCopy != nil {
			overlayCustomCover(a.root, newRecentCopy)
			if safeID := newRecentCopy.progressID(); safeID != "" {
				nextProgSig = fileStatSig(filepath.Join(progressDir, safeID+".json"))
				nextAnnSig = annotationFileStatSig(a.root, safeID)
			}
		}
		shelfCount = newShelfCount
		finishedCount = newFinishedCount
		totalAnnotationsCount = newTotalAnnCount
		if newRecentCopy != nil {
			b := *newRecentCopy
			recent = &b
		} else {
			recent = nil
		}
	}
	if needInbox {
		newInboxCount = len(listBooksInDir(inboxDir, false))
		inboxBooks = newInboxCount
	}
	if needDocs {
		newDocsCount = len(listBooksInDir(docsDir, true))
		docsBooks = newDocsCount
	}
	if needWp {
		newWpCount = len(listUserWallpapers(a.root))
		wallpapersCount = newWpCount
	}
	if needFonts {
		newFontsCount = countCustomFonts(a.root)
		customFontsCount = newFontsCount
	}

	if needLegadoVer || needSources || needShelf || needInbox || needDocs || needWp || needFonts {
		a.statusCacheMu.Lock()
		c = &a.statusCache
		if needLegadoVer {
			c.legadoVersion = newLegadoVer
			c.legadoVerSig = legadoVerSig
			c.legadoVerReady = true
		}
		if needSources {
			c.sourcesCount = newSourcesCount
			c.sourcesSig = sourcesSig
			c.sourcesReady = true
		}
		if needShelf {
			c.shelfCount = newShelfCount
			c.finishedCount = newFinishedCount
			c.totalAnnotationsCount = newTotalAnnCount
			c.recentBook = newRecentCopy
			c.shelfFileSig = shelfSig
			c.progressDirSig = progressDirSig
			c.recentProgSig = nextProgSig
			c.recentAnnSig = nextAnnSig
			c.shelfAt = now
		}
		if needInbox {
			c.inboxBooksCount = newInboxCount
			c.inboxDirSig = inboxDirSig
			c.inboxAt = now
		}
		if needDocs {
			c.docsBooksCount = newDocsCount
			c.docsDirSig = docsDirSig
			c.docsAt = now
		}
		if needWp {
			c.wallpapersCount = newWpCount
			c.wpDirSig = wpDirSig
			c.wpAt = now
		}
		if needFonts {
			c.customFontsCount = newFontsCount
			c.sharedFontsDirSig = sharedFontsDirSig
			c.fontsAt = now
		}
		a.statusCacheMu.Unlock()
	}

	if hasWorkerSources {
		sourcesCount = len(cachedWorkerSources)
	}

	selfID := a.getDeviceID()
	knownPeersCount := 0
	for _, kp := range a.listKnownPeers() {
		if kp.DeviceID != "" && kp.DeviceID != selfID {
			knownPeersCount++
		}
	}

	legadoRunning := isLegadoRunningFn()
	a.recordBatterySampleAt(tel, legadoRunning, now)

	return StatusResponse{
		OK:                  true,
		Version:             AppVersion,
		BootID:              a.bootID,
		DeviceName:          a.deviceName,
		Port:                a.port,
		LegadoVersion:       legadoVersion,
		LegadoRunning:       legadoRunning,
		FreeBytes:           freeBytes,
		TotalBytes:          totalBytes,
		Mode:                mode,
		IdleTimeoutSec:      idleTimeoutSec,
		IdleRemainingSec:    idleRemainingSec,
		RequirePin:          a.isPinRequired(),
		SourcesCount:        sourcesCount,
		ShelfCount:            shelfCount,
		FinishedCount:         finishedCount,
		TotalAnnotationsCount: totalAnnotationsCount,
		RecentBook:            recent,
		ReadingTime:         readingTime,
		InboxBooksCount:     inboxBooks,
		LegadoBooksCount:    inboxBooks,
		DocumentsBooksCount: docsBooks,
		WallpapersCount:     wallpapersCount,
		CustomFontsCount:    customFontsCount,
		DeviceID:            selfID,
		DeviceAlias:         a.getDeviceAlias(),
		SerialTail:          a.getSerialTail(),
		KnownPeersCount:     knownPeersCount,
		LanSyncEnabled:      a.isLanSyncEnabled(),
		PendingReadingFlush: a.isPendingReadingFlush(),
		SelfUpdate:          a.getSelfUpdateSnapshot(),
		Medals:              a.getMedalState(),
		SystemTelemetry:     tel,
	}
}

func main() {
	root := flag.String("root", "/mnt/us", "Kindle user storage root")
	port := flag.Int("port", 9527, "HTTP listen port")
	discoverPort := flag.Int("discover-port", 18950, "UDP discovery listen port")
	idleTimeout := flag.Duration("idle-timeout", 15*time.Minute, "Idle auto-shutdown duration (0 disables)")
	mode := flag.String("mode", "manual", "Run mode: manual or daemon")
	deviceName := flag.String("device-name", "Kindle", "Advertised device name")
	renderQR := flag.String("render-qr", "", "Render QR card PNG to path and exit")
	qrURL := flag.String("qr-url", "", "URL to encode when --render-qr is set")
	qrPin := flag.String("pin", "", "Optional 4-digit PIN to display on QR card")
	showQR := flag.Bool("show-qr", false, "Display rendered QR PNG on Kindle screen via eips")
	qrGuard := flag.Duration("qr-guard", 0, "Guard displayed QR card against partial refreshes for this duration")
	qrWaitStable := flag.Duration("qr-wait-stable", 0, "Wait for framebuffer stability before displaying QR card")
	launchedByLegado := flag.Bool("launched-by-legado", false, "Started automatically alongside Kindle-Legado")
	flag.Parse()

	if *renderQR != "" {
		u := *qrURL
		if isUnresolvedQRURL(u) {
			ip := platformWlanIP()
			for retry := 0; ip == "" && retry < 6; retry++ {
				time.Sleep(500 * time.Millisecond)
				ip = platformWlanIP()
			}
			if ip == "" {
				platformLogWlanDiagnostics(*root)
				ip = "0.0.0.0"
			}
			u = fmt.Sprintf("http://%s:%d", ip, *port)
		}
		pin := *qrPin
		if pin == "" {
			pin = readActivePinForQR(*root)
		}
		cfg, tail, _ := ensureBoxIdentity(*root)
		mdnsHost := formatMdnsHost(tail, cfg.DeviceID)
		altURL := fmt.Sprintf("%s:%d", mdnsHost, *port)
		qrData := u
		if pin != "" && !isUnresolvedQRURL(u) {
			if pairCode := ensureActivePairForQR(*root); pairCode != "" {
				qrData = u + "/?pair=" + pairCode
			}
		}
		pngBytes, err := RenderQRCardPNGWithOptions(qrData, u, altURL, pin)
		if err != nil {
			log.Fatalf("render qr failed: %v", err)
		}
		if err := os.WriteFile(*renderQR, pngBytes, 0o644); err != nil {
			log.Fatalf("write qr failed: %v", err)
		}
		if *showQR {
			if *qrGuard > 0 || *qrWaitStable > 0 {
				platformShowQRGuarded(*renderQR, u, pin, *qrWaitStable, *qrGuard)
			} else {
				platformShowQR(*renderQR, u, pin)
			}
		}
		return
	}

	httpLn, err := net.Listen("tcp4", fmt.Sprintf(":%d", *port))
	if err != nil {
		log.Fatalf("listen http :%d failed: %v", *port, err)
	}
	actualPort := httpLn.Addr().(*net.TCPAddr).Port

	udpPC, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", *discoverPort))
	if err != nil {
		_ = httpLn.Close()
		log.Fatalf("listen udp :%d failed: %v", *discoverPort, err)
	}

	app := NewApp(*root, actualPort, *mode, *deviceName, *idleTimeout)
	app.discoverPort = *discoverPort
	app.launchedByLegado = *launchedByLegado
	app.reconcileLegadoAutoStartHook()
	reconcileDocumentLauncher(app.root)
	defer app.cleanupAuthFiles()
	defer platformCleanupWorkerCache()
	defer app.cleanupReceiptRawCache()

	udpConn := serveDiscoveryListener(udpPC, app)
	mdnsSrv := startMDNSResponder(app)
	app.setMDNSResponder(mdnsSrv)
	go app.watchPowerEvents()
	app.syncBLETurn()

	srv := &http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	app.mu.Lock()
	effectiveMode := app.mode
	effectiveIdle := app.idleTimeout
	app.mu.Unlock()

	go func() {
		log.Printf("LegadoBox %s listening on http=:%d udp=:%d root=%s mode=%s idle=%v",
			AppVersion, actualPort, *discoverPort, *root, effectiveMode, effectiveIdle)
		if err := srv.Serve(httpLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http serve error: %v", err)
			app.triggerShutdown()
		}
	}()

	go app.watchIdle()
	go app.watchSyncLifecycle()
	go app.watchReceiptAuto()
	go app.watchCalendarAuto()
	go app.syncSystemScreensaverBestEffort()
	go app.watchInboxAutoCleanup()
	go app.watchBatteryHistory()
	app.startAutoSelfUpdate()

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("received signal %v, shutting down", sig)
		app.triggerShutdown()
	case <-app.shutdownCh:
		log.Printf("shutting down cleanly")
	}

	app.flushBatteryHistory()
	mdnsSrv.Close()
	_ = udpConn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func (a *App) watchIdle() {
	var ticker *time.Ticker
	var tickerCh <-chan time.Time
	stopTicker := func() {
		if ticker != nil {
			ticker.Stop()
			ticker = nil
		}
		tickerCh = nil
	}
	defer stopTicker()

	syncTicker := func() {
		a.mu.Lock()
		timeout := a.idleTimeout
		launchedByLegado := a.launchedByLegado
		grace := a.legadoGraceDuration
		poll := a.legadoPollInterval
		a.mu.Unlock()
		if timeout <= 0 {
			stopTicker()
			return
		}
		interval := 10 * time.Second
		if timeout < interval {
			interval = timeout / 2
		}
		if launchedByLegado {
			if poll > 0 && poll < interval {
				interval = poll
			}
			if grace > 0 && grace/2 < interval {
				interval = grace / 2
			}
		}
		if interval < 20*time.Millisecond {
			interval = 20 * time.Millisecond
		}
		stopTicker()
		ticker = time.NewTicker(interval)
		tickerCh = ticker.C
	}
	syncTicker()

	var lastLegadoCheck time.Time
	for {
		select {
		case <-a.shutdownCh:
			return
		case <-a.modeCh:
			syncTicker()
		case <-tickerCh:
			sleeping := a.isDeviceSleeping()
			a.mu.Lock()
			timeout := a.idleTimeout
			lastActive := a.lastActive
			idle := time.Since(lastActive)
			if sleeping {
				if wall := time.Now().Round(0).Sub(lastActive.Round(0)); wall > idle {
					idle = wall
				}
			}
			launchedByLegado := a.launchedByLegado
			seenRunning := a.legadoSeenRunning
			exitedAt := a.legadoExitedAt
			grace := a.legadoGraceDuration
			lastUserActive := a.lastUserActive
			pollInterval := a.legadoPollInterval
			a.mu.Unlock()

			if timeout <= 0 {
				continue
			}

			if launchedByLegado && !sleeping {
				effectivePoll := pollInterval
				if effectivePoll <= 0 {
					effectivePoll = 10 * time.Second
				}
				if timeout < effectivePoll {
					effectivePoll = timeout / 2
				}
				if lastLegadoCheck.IsZero() || time.Since(lastLegadoCheck) >= effectivePoll {
					now := time.Now()
					lastLegadoCheck = now
					if isLegadoRunningFn() {
						a.mu.Lock()
						a.legadoSeenRunning = true
						a.legadoExitedAt = time.Time{}
						a.lastActive = now
						a.mu.Unlock()
						continue
					}
					if seenRunning && exitedAt.IsZero() {
						if !lastUserActive.IsZero() && grace > 0 && now.Sub(lastUserActive) < grace {
							a.mu.Lock()
							a.legadoSeenRunning = false
							a.mu.Unlock()
						} else {
							a.mu.Lock()
							a.legadoExitedAt = now
							a.mu.Unlock()
							exitedAt = now
						}
					}
				}
				if !exitedAt.IsZero() && grace > 0 && time.Since(exitedAt) >= grace {
					log.Printf("legado exited grace (%v) reached, auto shutting down", grace)
					a.triggerShutdown()
					return
				}
			} else if launchedByLegado && !exitedAt.IsZero() && grace > 0 {
				graceElapsed := time.Since(exitedAt)
				if sleeping {
					if wall := time.Now().Round(0).Sub(exitedAt.Round(0)); wall > graceElapsed {
						graceElapsed = wall
					}
				}
				if graceElapsed >= grace {
					log.Printf("legado exited grace (%v) reached while sleeping, auto shutting down", grace)
					a.triggerShutdown()
					return
				}
			}

			if idle >= timeout {
				if !sleeping && a.getBoxConfig().AutoStartWithLegado && isLegadoRunningFn() {
					a.mu.Lock()
					a.lastActive = time.Now()
					a.mu.Unlock()
					continue
				}
				log.Printf("idle timeout (%v) reached, auto shutting down", timeout)
				a.triggerShutdown()
				return
			}
		}
	}
}
