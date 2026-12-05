//go:build windows

package main

import (
	"log"
	"net"
	"runtime"
	"syscall"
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

func platformShowQR(_, _ string) {}

func platformImportLocalBooks(_ string) ImportResult {
	return ImportResult{
		AutoImported:   false,
		FallbackReason: "Windows 本地预览不支持调用 Kindle 原生解析器，文件已放入待导入书箱",
	}
}

func platformRestartSelf(_, mode string) error {
	log.Printf("Windows preview: skipping self-restart (mode=%s)", mode)
	return nil
}
