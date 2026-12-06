package main

import (
	"context"
	_ "embed"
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
)

var AppVersion = "2.1.1"

//go:embed web/index.html
var webIndexHTML []byte

type App struct {
	root       string
	port       int
	deviceName string

	mu          sync.Mutex
	mode        string
	idleTimeout time.Duration
	lastActive  time.Time
	opMu        sync.Mutex

	usageMu    sync.Mutex
	usageBytes uint64
	usageAt    time.Time

	shutdownOnce sync.Once
	shutdownCh   chan struct{}
}

func NewApp(root string, port int, mode, deviceName string, idleTimeout time.Duration) *App {
	return &App{
		root:        root,
		port:        port,
		mode:        mode,
		deviceName:  deviceName,
		idleTimeout: idleTimeout,
		lastActive:  time.Now(),
		shutdownCh:  make(chan struct{}),
	}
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
}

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
	wallpapers := listFilesWithExt(filepath.Join(a.root, "kindle-legado", "inbox", "wallpapers"), map[string]bool{".png": true, ".jpg": true, ".jpeg": true}, nil)
	inboxBooks := len(listBooksInDir(filepath.Join(a.root, "kindle-legado", "inbox", "books"), false))
	shelf := ReadLegadoShelf(a.root)
	finishedCount := 0
	for _, b := range shelf {
		if b.Finished {
			finishedCount++
		}
	}
	var recent *ShelfBook
	if len(shelf) > 0 {
		b := shelf[0]
		recent = &b
	}

	return StatusResponse{
		OK:                  true,
		Version:             AppVersion,
		DeviceName:          a.deviceName,
		Port:                a.port,
		LegadoVersion:       ReadLegadoVersion(a.root),
		LegadoRunning:       isLegadoRunningFn(),
		FreeBytes:           freeBytes,
		TotalBytes:          totalBytes,
		LegadoUsageBytes:    a.cachedLegadoUsageBytes(),
		Mode:                mode,
		IdleTimeoutSec:      idleTimeoutSec,
		IdleRemainingSec:    idleRemainingSec,
		Backups:             ListBackups(a.root),
		SourcesCount:        countSourcesFile(a.root),
		ShelfCount:          len(shelf),
		FinishedCount:       finishedCount,
		RecentBook:          recent,
		ReadingTime:         ReadLegadoReadingTime(a.root, time.Now()),
		InboxBooksCount:     inboxBooks,
		LegadoBooksCount:    inboxBooks,
		DocumentsBooksCount: len(listBooksInDir(filepath.Join(a.root, "documents"), true)),
		WallpapersCount:     len(wallpapers),
		CustomFontsCount:    countCustomFonts(a.root),
		SystemTelemetry:     tel,
	}
}

func main() {
	root := flag.String("root", "/mnt/us", "Kindle user storage root")
	port := flag.Int("port", 18951, "HTTP listen port")
	discoverPort := flag.Int("discover-port", 18950, "UDP discovery listen port")
	idleTimeout := flag.Duration("idle-timeout", 15*time.Minute, "Idle auto-shutdown duration (0 disables)")
	mode := flag.String("mode", "manual", "Run mode: manual or daemon")
	deviceName := flag.String("device-name", "Kindle", "Advertised device name")
	renderQR := flag.String("render-qr", "", "Render QR card PNG to path and exit")
	qrURL := flag.String("qr-url", "", "URL to encode when --render-qr is set")
	flag.Parse()

	if *renderQR != "" {
		u := *qrURL
		if u == "" {
			ip := platformWlanIP()
			if ip == "" {
				ip = "127.0.0.1"
			}
			u = fmt.Sprintf("http://%s:%d", ip, *port)
		}
		pngBytes, err := RenderQRCardPNG(u, "")
		if err != nil {
			log.Fatalf("render qr failed: %v", err)
		}
		if err := os.WriteFile(*renderQR, pngBytes, 0o644); err != nil {
			log.Fatalf("write qr failed: %v", err)
		}
		return
	}

	app := NewApp(*root, *port, *mode, *deviceName, *idleTimeout)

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

	go func() {
		log.Printf("LegadoBox %s listening on http=:%d udp=:%d root=%s mode=%s idle=%v",
			AppVersion, actualPort, *discoverPort, *root, *mode, *idleTimeout)
		if err := srv.Serve(httpLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http serve error: %v", err)
			app.triggerShutdown()
		}
	}()

	go app.watchIdle()

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("received signal %v, shutting down", sig)
	case <-app.shutdownCh:
		log.Printf("shutting down cleanly")
	}

	_ = udpConn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func (a *App) watchIdle() {
	interval := 10 * time.Second
	a.mu.Lock()
	if a.idleTimeout > 0 && a.idleTimeout < interval {
		interval = a.idleTimeout / 2
		if interval < 20*time.Millisecond {
			interval = 20 * time.Millisecond
		}
	}
	a.mu.Unlock()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-a.shutdownCh:
			return
		case <-ticker.C:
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
