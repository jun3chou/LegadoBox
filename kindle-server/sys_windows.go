//go:build windows

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"log"
	"net"
	"net/http"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func platformDiskUsage(path string) (uint64, uint64, error) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var freeBytesAvail, totalBytes, totalFreeBytes uint64
	r1, _, callErr := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeBytesAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if r1 == 0 {
		return 0, 0, callErr
	}
	return freeBytesAvail, totalBytes, nil
}

func platformIsLegadoRunning() bool {
	return false
}

func platformMemAvailableBytes() (uint64, bool) {
	return 512 << 20, true
}

func platformIsLegadoImportBusy(_ string) (bool, string) {
	return false, ""
}

func platformDeviceSerial() string {
	return ""
}

func platformNativeDeviceName() string {
	return ""
}

func platformDeferSuspend(_ int) {}

func platformStaticModelCode() string { return "PW5" }

func platformStaticTelemetry() SystemTelemetry {
	return SystemTelemetry{
		Model:       "Kindle Paperwhite 5 (本地预览)",
		ModelFamily: "paperwhite",
		ModelCode:   "PW5",
		Hardware:    "Local Preview",
		Firmware:    "Kindle 5.20.2",
		Kernel:      runtime.GOOS + "/" + runtime.GOARCH,
		Screen:      "1072x1448",
	}
}

func platformBatteryTelemetry() SystemTelemetry {
	return SystemTelemetry{
		BatteryLevel:     82,
		BatteryStatus:    "Discharging",
		BatteryTempC:     28.5,
		BatteryVoltageMv: 3980,
	}
}

func platformPeerTelemetry() SystemTelemetry {
	return platformTelemetry()
}

func platformTelemetry() SystemTelemetry {
	return SystemTelemetry{
		Model:            "Kindle Paperwhite 5 (本地预览)",
		ModelFamily:      "paperwhite",
		ModelCode:        "PW5",
		Hardware:         "Local Preview",
		Firmware:         "Kindle 5.20.2",
		Kernel:           runtime.GOOS + "/" + runtime.GOARCH,
		Screen:           "1072x1448",
		UptimeSec:        3600,
		LoadAvg:          "0.12 0.15 0.18",
		MemTotalBytes:    1017118720,
		MemAvailBytes:    542113792,
		BatteryLevel:     82,
		BatteryStatus:    "Discharging",
		BatteryTempC:     28.5,
		BatteryVoltageMv: 3980,
		Frontlight:       12,
		FrontlightWarmth: 6,
		WifiSsid:         "LocalWiFi",
		WifiSignalDbm:    -52,
		WifiQuality:      58,
		IP:               platformWlanIP(),
	}
}

func platformWlanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if v4 := ipNet.IP.To4(); v4 != nil && !v4.IsLoopback() {
					return v4.String()
				}
			}
		}
	}
	return "127.0.0.1"
}

func platformShowQR(_, _, _ string) {}

func platformShowQRGuarded(_, _, _ string, _, _ time.Duration) {}

func platformLogWlanDiagnostics(_ string) {}

func platformImportLocalBooks(_ string) ImportResult {
	return ImportResult{
		AutoImported:   false,
		FallbackReason: "Windows 本地预览不支持调用 Kindle 原生解析器，文件已放入待导入书箱",
	}
}

func platformImportBookSourcesDir(_, _ string) SourceImportResult {
	return SourceImportResult{
		AutoImported:   false,
		FallbackReason: "Windows 本地预览不支持调用 Kindle 原生解析器，书源已保存到 inbox/sources.json",
	}
}

func platformRunWorkerOp(_ context.Context, _ string, _ any, _ time.Duration) ([]byte, []byte, error) {
	return nil, nil, &workerOpError{
		Status: http.StatusNotImplemented,
		Code:   "preview_unsupported",
		Msg:    "本地预览不支持调用 Kindle 原生搜书引擎，请在 Kindle 设备上使用",
	}
}

func platformCleanupWorkerCache() {}

func platformRestartSelf(_, mode string) error {
	log.Printf("Windows preview: skipping self-restart (mode=%s)", mode)
	return nil
}

func platformStartLegado(_ string) (string, error) {
	return "", &legadoControlError{
		Status: http.StatusNotImplemented,
		Msg:    "本地预览不支持直接控制 Kindle 开源阅读进程",
	}
}

func platformStopLegado(_ string) (string, error) {
	return "", &legadoControlError{
		Status: http.StatusNotImplemented,
		Msg:    "本地预览不支持直接控制 Kindle 开源阅读进程",
	}
}

var (
	previewLightMu    sync.Mutex
	previewLightState = DeviceLightState{
		HasFrontlight: true,
		Frontlight:    12,
		MaxFrontlight: 24,
		HasWarmth:     true,
		Warmth:        6,
		MaxWarmth:     24,
	}
)

func platformGetDeviceLight() (DeviceLightState, error) {
	previewLightMu.Lock()
	defer previewLightMu.Unlock()
	return previewLightState, nil
}

func platformSetDeviceLight(frontlight, warmth *int) (DeviceLightState, error) {
	previewLightMu.Lock()
	defer previewLightMu.Unlock()
	if frontlight != nil {
		v := *frontlight
		if v < 0 {
			v = 0
		} else if v > previewLightState.MaxFrontlight {
			v = previewLightState.MaxFrontlight
		}
		previewLightState.Frontlight = v
	}
	if warmth != nil {
		v := *warmth
		if v < 0 {
			v = 0
		} else if v > previewLightState.MaxWarmth {
			v = previewLightState.MaxWarmth
		}
		previewLightState.Warmth = v
	}
	return previewLightState, nil
}

func platformRefreshScreen() error {
	log.Printf("Windows preview: skipping full screen refresh")
	return nil
}

func platformLockKindle() (string, error) {
	log.Printf("Windows preview: skipping Kindle lock")
	return "本地预览：已模拟发送锁屏休眠指令", nil
}

func platformTurnPage(direction string, xRatio, yRatio float64) error {
	log.Printf("Windows preview: skipping turn-page direction=%s x=%.2f y=%.2f", direction, xRatio, yRatio)
	return nil
}

func platformEnableAirplaneMode() error {
	log.Printf("Windows preview: skipping airplane mode")
	return nil
}

func platformCaptureScreenshot() ([]byte, error) {
	const w, h = 420, 560
	img := image.NewGray(image.Rect(0, 0, w, h))
	white := color.Gray{Y: 250}
	black := color.Gray{Y: 24}
	muted := color.Gray{Y: 130}
	lineCol := color.Gray{Y: 205}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, white)
		}
	}
	for i := 0; i < 2; i++ {
		for x := i; x < w-i; x++ {
			img.SetGray(x, i, black)
			img.SetGray(x, h-1-i, black)
		}
		for y := i; y < h-i; y++ {
			img.SetGray(i, y, black)
			img.SetGray(w-1-i, y, black)
		}
	}
	drawCenteredText(img, 28, "KINDLE SCREENSHOT", 2, black)
	for row := 0; row < 12; row++ {
		ly := 96 + row*30
		endX := w - 44
		if row%4 == 3 {
			endX = w - 130
		}
		for y := ly; y < ly+6; y++ {
			for x := 44; x < endX; x++ {
				img.SetGray(x, y, lineCol)
			}
		}
	}
	drawCenteredText(img, h-46, "LOCAL PREVIEW", 2, muted)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
