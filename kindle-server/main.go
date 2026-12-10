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
	"syscall"
	"time"

	"golang.org/x/image/font/sfnt"
)

var AppVersion = "3.0.0"

//go:embed web/*
var webAssetsFS embed.FS

type App struct {
	root         string
	port         int
	discoverPort int
	deviceName   string
	bootID       string

	mu          sync.Mutex
	mode        string
	idleTimeout time.Duration
	lastActive  time.Time
	opMu        sync.Mutex

	requirePin bool
	activePin  string
	sessions   map[string]time.Time
	authFails  map[string][]time.Time

	usageMu    sync.Mutex
	usageBytes uint64
	usageAt    time.Time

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
	activeProxyHubMu    sync.Mutex
	activeProxyHubURL   string
	activeProxyHubUntil time.Time
	webdavMirrorMu      sync.Mutex
	webdavMirrorPending map[string]bool
	webdavMirrorRunning bool

	readingMu          sync.Mutex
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
	receiptWatchSig      string
	receiptPendingRender bool
	receiptStateSig      string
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

	sysScreensaverMu sync.Mutex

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
}

var (
	startLegadoFn        = platformStartLegado
	stopLegadoFn         = platformStopLegado
	getDeviceLightFn     = platformGetDeviceLight
	setDeviceLightFn     = platformSetDeviceLight
	refreshScreenFn      = platformRefreshScreen
	lockKindleFn         = platformLockKindle
	enableAirplaneModeFn = platformEnableAirplaneMode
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
	readingTimeDate  string
	readingTime      ReadingTime

	shelfAt        time.Time
	shelfFileSig   fileSig
	progressDirSig fileSig
	recentProgSig  fileSig
	recentAnnSig   fileSig
	shelfCount            int
	finishedCount         int
	totalAnnotationsCount int
	recentBook            *ShelfBook

	backupsAt     time.Time
	backupsDirSig fileSig
	backups       []string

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
		idleTimeout:  idleTimeout,
		lastActive:   time.Now(),
		sessions:     make(map[string]time.Time),
		authFails:    make(map[string][]time.Time),
		udpWaiters:    make(map[string]chan discoveredUDPReply),
		shutdownCh:    make(chan struct{}),
		modeCh:        make(chan struct{}, 1),
		receiptWakeCh: make(chan struct{}, 1),
		calendarCfgCh: make(chan struct{}, 1),
		syncWakeCh:    make(chan struct{}, 1),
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
	a.mu.Lock()
	a.lastActive = time.Now()
	a.mu.Unlock()
}

func (a *App) setMode(mode string) {
	a.mu.Lock()
	a.mode = mode
	if mode == "daemon" {
		a.idleTimeout = 0
	} else {
		a.idleTimeout = 15 * time.Minute
	}
	a.lastActive = time.Now()
	a.mu.Unlock()
	_, _ = a.updateBoxConfig(func(cfg *BoxConfig) error {
		cfg.RunMode = mode
		return nil
	})
	a.notifyModeChange()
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
	})
}

func (a *App) invalidateUsageCache() {
	a.usageMu.Lock()
	a.usageAt = time.Time{}
	a.usageMu.Unlock()
}

func (a *App) invalidateStatusCache() {
	a.invalidateUsageCache()
	a.statusCacheMu.Lock()
	a.statusCache = appStatusCache{}
	a.statusCacheMu.Unlock()
}

func (a *App) cachedLegadoUsageBytes() uint64 {
	a.usageMu.Lock()
	if !a.usageAt.IsZero() && time.Since(a.usageAt) < 30*time.Second {
		val := a.usageBytes
		a.usageMu.Unlock()
		return val
	}
	a.usageMu.Unlock()

	var total uint64
	klDir := filepath.Join(a.root, "kindle-legado")
	if dirExists(klDir) {
		_ = filepath.Walk(klDir, func(_ string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			if sz := info.Size(); sz > 0 {
				total += uint64(sz)
			}
			return nil
		})
	}

	a.usageMu.Lock()
	a.usageBytes = total
	a.usageAt = time.Now()
	a.usageMu.Unlock()
	return total
}

func (a *App) snapshotStatus() StatusResponse {
	a.mu.Lock()
	last := a.lastActive
	mode := a.mode
	idleTimeout := a.idleTimeout
	a.mu.Unlock()

	var idleTimeoutSec int64
	var idleRemainingSec int64
	if idleTimeout > 0 {
		idleTimeoutSec = int64(idleTimeout.Seconds())
		rem := idleTimeout - time.Since(last)
		if rem > 0 {
			idleRemainingSec = int64(rem.Seconds())
		}
	}

	freeBytes, totalBytes, _ := platformDiskUsage(a.root)
	tel := platformTelemetry()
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
	shelfPath := filepath.Join(a.root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	shelfSig := fileStatSig(shelfPath)
	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	progressDirSig := fileStatSig(progressDir)
	backupsDir := filepath.Join(a.root, "kindle-legado-backup")
	backupsDirSig := fileStatSig(backupsDir)
	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox", "books")
	inboxDirSig := fileStatSig(inboxDir)
	docsDir := filepath.Join(a.root, "documents")
	docsDirSig := fileStatSig(docsDir)
	wpDir := filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers")
	wpDirSig := fileStatSig(wpDir)
	sharedFontsDir := filepath.Join(a.root, "fonts")
	sharedFontsDirSig := fileStatSig(sharedFontsDir)

	const dirTTL = 15 * time.Second

	cachedWorkerSources, hasWorkerSources := a.getCachedWorkerSources()

	a.statusCacheMu.Lock()
	c := &a.statusCache
	needReadingTime := !c.readingTimeReady || c.readingTimeSig != rtSig || c.readingTimeV2Sig != rtV2Sig || c.readingTimeDate != todayStr
	readingTime := c.readingTime
	a.statusCacheMu.Unlock()

	if needReadingTime {
		rt := a.getMergedReadingTime(now)
		a.statusCacheMu.Lock()
		c = &a.statusCache
		c.readingTime = rt
		c.readingTimeSig = rtSig
		c.readingTimeV2Sig = rtV2Sig
		c.readingTimeDate = todayStr
		c.readingTimeReady = true
		readingTime = rt
		a.statusCacheMu.Unlock()
	}

	a.statusCacheMu.Lock()
	c = &a.statusCache

	if !c.legadoVerReady || c.legadoVerSig != legadoVerSig {
		c.legadoVersion = ReadLegadoVersion(a.root)
		c.legadoVerSig = legadoVerSig
		c.legadoVerReady = true
	}
	legadoVersion := c.legadoVersion

	if !c.sourcesReady || c.sourcesSig != sourcesSig {
		c.sourcesCount = countSourcesFile(a.root)
		c.sourcesSig = sourcesSig
		c.sourcesReady = true
	}
	sourcesCount := c.sourcesCount
	if hasWorkerSources {
		sourcesCount = len(cachedWorkerSources)
	}

	var recentProgSig fileSig
	var recentAnnSig fileSig
	if c.recentBook != nil && c.recentBook.ID != "" {
		if safeID := sanitizeUploadFilename(c.recentBook.ID); safeID != "" {
			recentProgSig = fileStatSig(filepath.Join(progressDir, safeID+".json"))
			recentAnnSig = annotationFileStatSig(a.root, safeID)
		}
	}
	if c.shelfAt.IsZero() || now.Sub(c.shelfAt) >= dirTTL || c.shelfFileSig != shelfSig || c.progressDirSig != progressDirSig || c.recentProgSig != recentProgSig || c.recentAnnSig != recentAnnSig {
		shelf := ReadLegadoShelf(a.root)
		finishedCount := 0
		totalAnnotationsCount := 0
		for _, b := range shelf {
			if b.Finished {
				finishedCount++
			}
			if safeID := sanitizeUploadFilename(b.ID); safeID != "" {
				totalAnnotationsCount += countBookNotesAndHighlights(a.root, safeID)
			}
		}
		var recentCopy *ShelfBook
		var nextProgSig fileSig
		var nextAnnSig fileSig
		if len(shelf) > 0 {
			b := shelf[0]
			recentCopy = &b
			if safeID := sanitizeUploadFilename(b.ID); safeID != "" {
				nextProgSig = fileStatSig(filepath.Join(progressDir, safeID+".json"))
				nextAnnSig = annotationFileStatSig(a.root, safeID)
			}
		}
		c.shelfCount = len(shelf)
		c.finishedCount = finishedCount
		c.totalAnnotationsCount = totalAnnotationsCount
		c.recentBook = recentCopy
		c.shelfFileSig = shelfSig
		c.progressDirSig = progressDirSig
		c.recentProgSig = nextProgSig
		c.recentAnnSig = nextAnnSig
		c.shelfAt = now
	}
	shelfCount := c.shelfCount
	finishedCount := c.finishedCount
	totalAnnotationsCount := c.totalAnnotationsCount
	var recent *ShelfBook
	if c.recentBook != nil {
		b := *c.recentBook
		recent = &b
	}

	if c.backupsAt.IsZero() || now.Sub(c.backupsAt) >= dirTTL || c.backupsDirSig != backupsDirSig {
		c.backups = ListBackups(a.root)
		c.backupsDirSig = backupsDirSig
		c.backupsAt = now
	}
	backups := append([]string(nil), c.backups...)

	if c.inboxAt.IsZero() || now.Sub(c.inboxAt) >= dirTTL || c.inboxDirSig != inboxDirSig {
		c.inboxBooksCount = len(listBooksInDir(inboxDir, false))
		c.inboxDirSig = inboxDirSig
		c.inboxAt = now
	}
	inboxBooks := c.inboxBooksCount

	if c.docsAt.IsZero() || now.Sub(c.docsAt) >= dirTTL || c.docsDirSig != docsDirSig {
		c.docsBooksCount = len(listBooksInDir(docsDir, true))
		c.docsDirSig = docsDirSig
		c.docsAt = now
	}
	docsBooks := c.docsBooksCount

	if c.wpAt.IsZero() || now.Sub(c.wpAt) >= dirTTL || c.wpDirSig != wpDirSig {
		wallpapers := listUserWallpapers(a.root)
		c.wallpapersCount = len(wallpapers)
		c.wpDirSig = wpDirSig
		c.wpAt = now
	}
	wallpapersCount := c.wallpapersCount

	if c.fontsAt.IsZero() || now.Sub(c.fontsAt) >= dirTTL || c.sharedFontsDirSig != sharedFontsDirSig {
		c.customFontsCount = countCustomFonts(a.root)
		c.sharedFontsDirSig = sharedFontsDirSig
		c.fontsAt = now
	}
	customFontsCount := c.customFontsCount

	a.statusCacheMu.Unlock()

	return StatusResponse{
		OK:                  true,
		Version:             AppVersion,
		BootID:              a.bootID,
		DeviceName:          a.deviceName,
		Port:                a.port,
		LegadoVersion:       legadoVersion,
		LegadoRunning:       isLegadoRunningFn(),
		FreeBytes:           freeBytes,
		TotalBytes:          totalBytes,
		LegadoUsageBytes:    a.cachedLegadoUsageBytes(),
		Mode:                mode,
		IdleTimeoutSec:      idleTimeoutSec,
		IdleRemainingSec:    idleRemainingSec,
		RequirePin:          a.isPinRequired(),
		Backups:             backups,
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
		DeviceID:            a.getDeviceID(),
		DeviceAlias:         a.getDeviceAlias(),
		SerialTail:          a.getSerialTail(),
		PendingReadingFlush: a.isPendingReadingFlush(),
		SelfUpdate:          a.getSelfUpdateSnapshot(),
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
		pngBytes, err := RenderQRCardPNGWithPin(u, "", pin)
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

	app := NewApp(*root, *port, *mode, *deviceName, *idleTimeout)
	app.discoverPort = *discoverPort
	defer app.cleanupAuthFiles()
	defer platformCleanupWorkerCache()

	httpLn, err := net.Listen("tcp4", fmt.Sprintf(":%d", *port))
	if err != nil {
		log.Fatalf("listen http :%d failed: %v", *port, err)
	}
	actualPort := httpLn.Addr().(*net.TCPAddr).Port
	app.port = actualPort

	udpConn, err := startDiscoveryListener(fmt.Sprintf(":%d", *discoverPort), app)
	if err != nil {
		_ = httpLn.Close()
		log.Fatalf("listen udp :%d failed: %v", *discoverPort, err)
	}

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
		a.mu.Unlock()
		if timeout <= 0 {
			stopTicker()
			return
		}
		interval := 10 * time.Second
		if timeout < interval {
			interval = timeout / 2
			if interval < 20*time.Millisecond {
				interval = 20 * time.Millisecond
			}
		}
		stopTicker()
		ticker = time.NewTicker(interval)
		tickerCh = ticker.C
	}
	syncTicker()

	for {
		select {
		case <-a.shutdownCh:
			return
		case <-a.modeCh:
			syncTicker()
		case <-tickerCh:
			a.mu.Lock()
			timeout := a.idleTimeout
			idle := time.Since(a.lastActive)
			a.mu.Unlock()
			if timeout > 0 && idle >= timeout {
				log.Printf("idle timeout (%v) reached, auto shutting down", timeout)
				a.triggerShutdown()
				return
			}
		}
	}
}
