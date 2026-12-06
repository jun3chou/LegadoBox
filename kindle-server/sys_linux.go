//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

func platformDiskUsage(path string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	free := st.Bavail * uint64(st.Bsize)
	total := st.Blocks * uint64(st.Bsize)
	return free, total, nil
}

func platformIsLegadoRunning() bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		commBytes, err := os.ReadFile(filepath.Join("/proc", name, "comm"))
		if err == nil {
			comm := strings.TrimSpace(string(commBytes))
			if comm == "kindle-legado" || comm == "kindle-worker" || comm == "kindle-mobi" || comm == "kindle-pages" {
				return true
			}
		}
		cmdBytes, err := os.ReadFile(filepath.Join("/proc", name, "cmdline"))
		if err == nil && len(cmdBytes) > 0 {
			cmd := strings.ReplaceAll(string(cmdBytes), "\x00", " ")
			if strings.Contains(cmd, "/kindle-legado/bin/") ||
				strings.Contains(cmd, "kindle-legado/start.sh") ||
				strings.Contains(cmd, "kindle-worker") ||
				strings.Contains(cmd, "kindle-mobi") ||
				strings.Contains(cmd, "kindle-pages") {
				return true
			}
		}
	}
	return false
}

type staticTelemetryInfo struct {
	Model       string
	ModelFamily string
	ModelCode   string
	Hardware    string
	Firmware    string
	Kernel      string
	Screen      string
}

var (
	staticTelemetryOnce sync.Once
	staticTelemetryVal  staticTelemetryInfo

	wifiSsidMu    sync.Mutex
	wifiSsidValue string
	wifiSsidAt    time.Time
)

func getStaticTelemetry() staticTelemetryInfo {
	staticTelemetryOnce.Do(func() {
		var rawModel string
		if b, err := os.ReadFile("/proc/device-tree/model"); err == nil {
			rawModel = strings.TrimSpace(string(bytes.TrimRight(b, "\x00\r\n ")))
		}
		if rawModel == "" {
			if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
				for _, line := range strings.Split(string(b), "\n") {
					if strings.HasPrefix(line, "Hardware") {
						if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
							rawModel = strings.TrimSpace(parts[1])
							break
						}
					}
				}
			}
		}
		staticTelemetryVal.Hardware = rawModel

		if b, err := os.ReadFile("/etc/prettyversion.txt"); err == nil {
			fw := strings.TrimSpace(string(b))
			fw = strings.ReplaceAll(fw, "(~~otaVersion~~)", "")
			staticTelemetryVal.Firmware = strings.TrimSpace(fw)
		}

		if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
			staticTelemetryVal.Kernel = strings.TrimSpace(string(b))
		}

		if w, h, ok := detectFramebufferScreenSize(); ok {
			staticTelemetryVal.Screen = strconv.Itoa(w) + "x" + strconv.Itoa(h)
		}

		serial := readKindleSerial()
		info := ResolveKindleModel(serial, rawModel, staticTelemetryVal.Screen)
		staticTelemetryVal.Model = info.Name
		staticTelemetryVal.ModelFamily = info.Family
		staticTelemetryVal.ModelCode = info.Code
	})
	return staticTelemetryVal
}

func platformTelemetry() SystemTelemetry {
	st := getStaticTelemetry()
	t := SystemTelemetry{
		Model:            st.Model,
		ModelFamily:      st.ModelFamily,
		ModelCode:        st.ModelCode,
		Hardware:         st.Hardware,
		Firmware:         st.Firmware,
		Kernel:           st.Kernel,
		Screen:           st.Screen,
		BatteryLevel:     -1,
		Frontlight:       -1,
		FrontlightWarmth: -1,
		IP:               platformWlanIP(),
	}

	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
				t.UptimeSec = int64(f)
			}
		}
	}

	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) >= 3 {
			t.LoadAvg = strings.Join(fields[:3], " ")
		}
	}

	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			valKb, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				continue
			}
			switch fields[0] {
			case "MemTotal:":
				t.MemTotalBytes = valKb * 1024
			case "MemAvailable:":
				t.MemAvailBytes = valKb * 1024
			}
		}
	}

	readBatteryTelemetry(&t)
	readWifiTelemetry(&t)
	return t
}

func readKindleSerial() string {
	if b, err := os.ReadFile("/proc/usid"); err == nil {
		if s := strings.TrimSpace(string(bytes.TrimRight(b, "\x00\r\n "))); s != "" {
			return s
		}
	}
	if b, err := os.ReadFile("/proc/cmdline"); err == nil {
		for _, field := range strings.Fields(string(b)) {
			for _, prefix := range []string{"androidboot.serialno=", "serial="} {
				if strings.HasPrefix(field, prefix) {
					if s := strings.TrimSpace(strings.TrimPrefix(field, prefix)); s != "" {
						return s
					}
				}
			}
		}
	}
	if out, err := exec.Command("idme", "--print", "serial").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	return ""
}

// platformDeviceSerial returns a stable hardware serial (or wlan0 MAC fallback) for multi-Kindle identity.
func platformDeviceSerial() string {
	if s := readKindleSerial(); s != "" {
		return s
	}
	if b, err := os.ReadFile("/sys/class/net/wlan0/address"); err == nil {
		mac := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(string(b)), ":", ""))
		if mac != "" {
			return "MAC" + mac
		}
	}
	return ""
}

func platformNativeDeviceName() string {
	for _, p := range []string{"/var/local/java/prefs/reginfo", "/var/local/java/prefs/reginfo.ini"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if name := parseKindleReginfoDeviceName(b); name != "" {
			return name
		}
	}
	return ""
}

func readFrontlightTelemetry(t *SystemTelemetry) {
	if out, err := exec.Command("lipc-get-prop", "com.lab126.powerd", "flIntensity").Output(); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && v >= 0 {
			t.Frontlight = v
		}
	}
	if out, err := exec.Command("lipc-get-prop", "com.lab126.powerd", "schedAmberLevel").Output(); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && v >= 0 {
			t.FrontlightWarmth = v
		}
	}
}

func readBatteryTelemetry(t *SystemTelemetry) {
	if dirs, err := os.ReadDir("/sys/class/power_supply"); err == nil {
		for _, d := range dirs {
			base := filepath.Join("/sys/class/power_supply", d.Name())
			typ, _ := os.ReadFile(filepath.Join(base, "type"))
			typeStr := strings.TrimSpace(string(typ))
			if typeStr != "" && !strings.EqualFold(typeStr, "Battery") {
				continue
			}
			if capB, err := os.ReadFile(filepath.Join(base, "capacity")); err == nil {
				if v, err := strconv.Atoi(strings.TrimSpace(string(capB))); err == nil {
					t.BatteryLevel = v
				}
			}
			if stB, err := os.ReadFile(filepath.Join(base, "status")); err == nil {
				t.BatteryStatus = strings.TrimSpace(string(stB))
			}
			if tempB, err := os.ReadFile(filepath.Join(base, "temp")); err == nil {
				if v, err := strconv.Atoi(strings.TrimSpace(string(tempB))); err == nil {
					if v > 100 || v < -100 {
						t.BatteryTempC = float64(v) / 10.0
					} else {
						t.BatteryTempC = float64(v)
					}
				}
			}
			if voltB, err := os.ReadFile(filepath.Join(base, "voltage_now")); err == nil {
				if v, err := strconv.Atoi(strings.TrimSpace(string(voltB))); err == nil {
					if v > 100000 {
						t.BatteryVoltageMv = v / 1000
					} else {
						t.BatteryVoltageMv = v
					}
				}
			}
			if t.BatteryLevel >= 0 {
				break
			}
		}
	}
	if t.BatteryLevel < 0 {
		if out, err := exec.Command("lipc-get-prop", "com.lab126.powerd", "battLevel").Output(); err == nil {
			if v, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil {
				t.BatteryLevel = v
			}
		}
	}
	if t.BatteryStatus == "" {
		if out, err := exec.Command("lipc-get-prop", "com.lab126.powerd", "isCharging").Output(); err == nil {
			if strings.TrimSpace(string(out)) == "1" {
				t.BatteryStatus = "Charging"
			} else {
				t.BatteryStatus = "Discharging"
			}
		}
	}
}

func cachedWifiSsid() string {
	wifiSsidMu.Lock()
	if !wifiSsidAt.IsZero() && time.Since(wifiSsidAt) < 30*time.Second {
		val := wifiSsidValue
		wifiSsidMu.Unlock()
		return val
	}
	wifiSsidMu.Unlock()

	var ssid string
	if out, err := exec.Command("iwgetid", "-r").Output(); err == nil {
		ssid = strings.TrimSpace(string(out))
	}
	if ssid == "" {
		if out, err := exec.Command("wpa_cli", "status").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if strings.HasPrefix(line, "ssid=") {
					ssid = strings.TrimSpace(strings.TrimPrefix(line, "ssid="))
					break
				}
			}
		}
	}

	wifiSsidMu.Lock()
	wifiSsidValue = ssid
	wifiSsidAt = time.Now()
	wifiSsidMu.Unlock()
	return ssid
}

func readWifiTelemetry(t *SystemTelemetry) {
	t.WifiSsid = cachedWifiSsid()
	if b, err := os.ReadFile("/proc/net/wireless"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, "wlan0") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 4 {
				linkStr := strings.TrimSuffix(fields[2], ".")
				levelStr := strings.TrimSuffix(fields[3], ".")
				if q, err := strconv.Atoi(linkStr); err == nil {
					t.WifiQuality = q
				}
				if dbm, err := strconv.Atoi(levelStr); err == nil {
					if dbm > 0 && dbm <= 255 {
						dbm = dbm - 256
					}
					t.WifiSignalDbm = dbm
				}
			}
		}
	}
}

func platformWlanIP() string {
	if iface, err := net.InterfaceByName("wlan0"); err == nil {
		if addrs, err := iface.Addrs(); err == nil {
			var wlanAddrs []string
			for _, a := range addrs {
				if ipNet, ok := a.(*net.IPNet); ok {
					if v4 := ipNet.IP.To4(); v4 != nil && !v4.IsLoopback() {
						wlanAddrs = append(wlanAddrs, v4.String())
					}
				}
			}
			if len(wlanAddrs) == 1 {
				return wlanAddrs[0]
			}
			if len(wlanAddrs) > 1 {
				var runIP string
				for _, p := range []string{"/var/run/wlan0", "/tmp/wlan0"} {
					if b, err := os.ReadFile(p); err == nil {
						if parsed := parseWlanRunIP(b); parsed != "" {
							runIP = parsed
							break
						}
					}
				}
				if runIP != "" {
					for _, a := range wlanAddrs {
						if a == runIP {
							return runIP
						}
					}
				}
				addrOut, _ := exec.Command("ip", "-4", "addr", "show", "dev", "wlan0").Output()
				routeOut, _ := exec.Command("ip", "-4", "route", "show", "dev", "wlan0").Output()
				if best := pickPreferredWlanIP(wlanAddrs, runIP, string(addrOut), string(routeOut)); best != "" {
					return best
				}
			}
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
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
	return ""
}

func detectFramebufferScreenSize() (int, int, bool) {
	if f, err := os.Open("/dev/fb0"); err == nil {
		var vinfo fbVarScreeninfo
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(fbioGetVScreenInfo), uintptr(unsafe.Pointer(&vinfo)))
		_ = f.Close()
		if errno == 0 {
			w, h := int(vinfo.Xres), int(vinfo.Yres)
			if validScreenDims(w, h) {
				return w, h, true
			}
		}
	}
	if out, err := exec.Command("eips", "-i").Output(); err == nil {
		if w, h, ok := parseEipsInfoResolution(string(out)); ok {
			return w, h, true
		}
	}
	if b, err := os.ReadFile("/sys/class/graphics/fb0/modes"); err == nil {
		if w, h, ok := parseFbModesResolution(string(b)); ok {
			return w, h, true
		}
	}
	if b, err := os.ReadFile("/sys/class/graphics/fb0/virtual_size"); err == nil {
		if w, h, ok := parseVirtualSizeFallback(string(b)); ok {
			return w, h, true
		}
	}
	return 0, 0, false
}

func platformShowQR(pngPath, urlStr string) {
	w, h, ok := detectFramebufferScreenSize()
	if !ok {
		w, h = 1072, 1448
	}
	cardW, cardH := 420, 520
	if f, err := os.Open(pngPath); err == nil {
		if cfg, err := png.DecodeConfig(f); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			cardW, cardH = cfg.Width, cfg.Height
		}
		_ = f.Close()
	}
	qrX, qrY := computeCenteredQRPosition(w, h, cardW, cardH)
	_ = exec.Command("eips", "-g", pngPath, "-x", strconv.Itoa(qrX), "-y", strconv.Itoa(qrY)).Run()
}

func platformImportLocalBooks(root string) ImportResult {
	const fallbackMsg = "自动解析未成功（可能因开源阅读版本更新导致接口变化），文件已保留在待导入书箱，请手动在开源阅读点击「导入 → USB 导入」"
	if isLegadoRunningFn() {
		return ImportResult{
			AutoImported:   false,
			FallbackReason: "开源阅读正在运行，已放入待导入书箱，请在开源阅读点击「导入 → USB 导入」",
		}
	}

	arch := "kindlepw2"
	if fileExists("/lib/ld-linux-armhf.so.3") {
		arch = "kindlehf"
	}
	binDir := filepath.Join(root, "kindle-legado", "bin", arch)
	srcWorker := filepath.Join(binDir, "kindle-worker")
	if !fileExists(srcWorker) {
		return ImportResult{
			AutoImported:   false,
			FallbackReason: "未找到 kindle-worker 解析程序，已放入待导入书箱，请手动在开源阅读点击「导入 → USB 导入」",
			Detail:         "missing " + srcWorker,
		}
	}

	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	inboxBooksDir := filepath.Join(inboxDir, "books")
	for _, d := range []string{stateDir, booksDir, progressDir, inboxBooksDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return ImportResult{AutoImported: false, FallbackReason: fallbackMsg, Detail: err.Error()}
		}
	}

	pendingItems := listBooksInDir(inboxBooksDir, false)
	pendingBefore := len(pendingItems)
	var pendingTotalBytes int64
	for _, it := range pendingItems {
		pendingTotalBytes += it.Size
	}

	binNames := []string{"kindle-worker"}
	for _, helper := range []string{"kindle-mobi", "kindle-pages"} {
		if fileExists(filepath.Join(binDir, helper)) {
			binNames = append(binNames, helper)
		}
	}
	var totalBinBytes uint64
	for _, bn := range binNames {
		if info, err := os.Stat(filepath.Join(binDir, bn)); err == nil && info.Size() > 0 {
			totalBinBytes += uint64(info.Size())
		}
	}

	tmpBinDir, err := stageWorkerBinaries(binDir, binNames, totalBinBytes)
	if err != nil {
		return ImportResult{AutoImported: false, FallbackReason: fallbackMsg, Detail: err.Error()}
	}
	defer os.RemoveAll(tmpBinDir)

	tmpWorker := filepath.Join(tmpBinDir, "kindle-worker")

	reqBytes, _ := json.Marshal(map[string]string{
		"op":    "import_local_books",
		"inbox": inboxDir,
	})
	reqBytes = append(reqBytes, '\n')

	timeout := 120 * time.Second
	if pendingTotalBytes > 32<<20 {
		timeout = 300 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, tmpWorker, stateDir)
	cmd.Env = append(os.Environ(),
		"KL_LOCAL_BOOKS="+booksDir,
		"KL_PROGRESS="+progressDir,
		"KL_INBOX="+inboxDir,
	)
	cmd.Stdin = bytes.NewReader(reqBytes)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	log.Printf("kindle-worker import_local_books err=%v stdout=%q stderr=%q", err, truncateStr(stdout.String(), 300), truncateStr(stderr.String(), 300))
	if err != nil {
		detail := err.Error()
		if s := truncateStr(stderr.String(), 120); s != "" {
			detail += ": " + s
		}
		return ImportResult{AutoImported: false, FallbackReason: fallbackMsg, Detail: detail}
	}

	res, parseErr := parseWorkerImportResponse(stdout.Bytes(), pendingBefore)
	if parseErr != nil {
		reason := fallbackMsg
		if res.FailedCount > 0 || strings.Contains(parseErr.Error(), "开源阅读") {
			reason = parseErr.Error()
		}
		detail := res.Detail
		if detail == "" {
			detail = parseErr.Error()
		}
		return ImportResult{
			AutoImported:   false,
			ImportedCount:  res.ImportedCount,
			UnchangedCount: res.UnchangedCount,
			FailedCount:    res.FailedCount,
			FallbackReason: reason,
			Detail:         detail,
			Items:          res.Items,
		}
	}
	return res
}

func stageWorkerBinaries(binDir string, binNames []string, totalBinBytes uint64) (string, error) {
	candidates := []string{
		"/tmp/legado-box-worker-bin",
		"/dev/shm/legado-box-worker-bin",
	}
	var lastErr error
	for _, dstDir := range candidates {
		parent := filepath.Dir(dstDir)
		if free, _, err := platformDiskUsage(parent); err == nil && totalBinBytes > 0 && free < totalBinBytes+(4<<20) {
			lastErr = fmt.Errorf("insufficient space in %s: free=%d need=%d", parent, free, totalBinBytes+(4<<20))
			continue
		}
		_ = os.RemoveAll(dstDir)
		if err := os.MkdirAll(dstDir, 0o700); err != nil {
			lastErr = err
			continue
		}
		copyOK := true
		for _, bn := range binNames {
			if err := copyFile(filepath.Join(binDir, bn), filepath.Join(dstDir, bn), 0o700); err != nil {
				lastErr = err
				copyOK = false
				break
			}
		}
		if copyOK {
			return dstDir, nil
		}
		_ = os.RemoveAll(dstDir)
	}
	if lastErr == nil {
		lastErr = errors.New("failed to stage worker binaries")
	}
	return "", lastErr
}

func platformRestartSelf(root, mode string) error {
	if mode != "daemon" {
		mode = "manual"
	}
	startSh := filepath.Join(root, "legado-box", "start.sh")
	cmd := exec.Command("/bin/sh", startSh, "restart", mode)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602
)

type fbBitfield struct {
	Offset   uint32
	Length   uint32
	MsbRight uint32
}

type fbVarScreeninfo struct {
	Xres         uint32
	Yres         uint32
	XresVirtual  uint32
	YresVirtual  uint32
	Xoffset      uint32
	Yoffset      uint32
	BitsPerPixel uint32
	Grayscale    uint32
	Red          fbBitfield
	Green        fbBitfield
	Blue         fbBitfield
	Transp       fbBitfield
	Nonstd       uint32
	Activate     uint32
	Height       uint32
	Width        uint32
	AccelFlags   uint32
	Pixclock     uint32
	LeftMargin   uint32
	RightMargin  uint32
	UpperMargin  uint32
	LowerMargin  uint32
	HsyncLen     uint32
	VsyncLen     uint32
	Sync         uint32
	Vmode        uint32
	Rotate       uint32
	Colorspace   uint32
	Reserved     [4]uint32
}

type fbFixScreeninfo struct {
	ID           [16]byte
	SmemStart    uintptr
	SmemLen      uint32
	Type         uint32
	TypeAux      uint32
	Visual       uint32
	Xpanstep     uint16
	Ypanstep     uint16
	Ywrapstep    uint16
	LineLength   uint32
	MmioStart    uintptr
	MmioLen      uint32
	Accel        uint32
	Capabilities uint16
	Reserved     [2]uint16
}

func extractBitfield(val uint32, bf fbBitfield, defOff, defLen uint32) uint8 {
	off := bf.Offset
	length := bf.Length
	if length == 0 {
		off = defOff
		length = defLen
	}
	if length == 0 || length > 8 {
		if length > 8 {
			length = 8
		} else {
			return 0
		}
	}
	mask := uint32((1 << length) - 1)
	raw := (val >> off) & mask
	if mask == 255 {
		return uint8(raw)
	}
	return uint8((raw * 255) / mask)
}

func platformCaptureScreenshot() ([]byte, error) {
	f, err := os.Open("/dev/fb0")
	if err != nil {
		return nil, fmt.Errorf("打开 /dev/fb0 失败: %w", err)
	}
	defer f.Close()

	var vinfo fbVarScreeninfo
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(fbioGetVScreenInfo), uintptr(unsafe.Pointer(&vinfo))); errno != 0 {
		return nil, fmt.Errorf("读取屏幕参数失败: %v", errno)
	}

	var finfo fbFixScreeninfo
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(fbioGetFScreenInfo), uintptr(unsafe.Pointer(&finfo))); errno != 0 {
		return nil, fmt.Errorf("读取帧缓冲布局失败: %v", errno)
	}

	w := int(vinfo.Xres)
	h := int(vinfo.Yres)
	bpp := int(vinfo.BitsPerPixel)
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, fmt.Errorf("无效的屏幕分辨率: %dx%d", w, h)
	}
	if bpp != 4 && bpp != 8 && bpp != 16 && bpp != 24 && bpp != 32 {
		return nil, fmt.Errorf("不支持的帧缓冲色深: %d bpp", bpp)
	}

	stride := int(finfo.LineLength)
	if stride <= 0 {
		xVirt := int(vinfo.XresVirtual)
		if xVirt < w {
			xVirt = w
		}
		stride = (xVirt*bpp + 7) / 8
	}

	startOffset := int64(vinfo.Yoffset) * int64(stride)
	if _, err := f.Seek(startOffset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("定位帧缓冲偏移失败: %w", err)
	}

	raw := make([]byte, h*stride)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, fmt.Errorf("读取帧缓冲数据失败: %w", err)
	}

	inverted := vinfo.Grayscale == 2
	var img image.Image

	switch bpp {
	case 8:
		gray := image.NewGray(image.Rect(0, 0, w, h))
		xOff := int(vinfo.Xoffset)
		for y := 0; y < h; y++ {
			rowOff := y * stride
			dstOff := y * gray.Stride
			for x := 0; x < w; x++ {
				idx := rowOff + xOff + x
				if idx >= len(raw) {
					break
				}
				v := raw[idx]
				if inverted {
					v = 255 - v
				}
				gray.Pix[dstOff+x] = v
			}
		}
		img = gray
	case 4:
		gray := image.NewGray(image.Rect(0, 0, w, h))
		xOff := int(vinfo.Xoffset)
		for y := 0; y < h; y++ {
			rowOff := y * stride
			dstOff := y * gray.Stride
			for x := 0; x < w; x++ {
				px := xOff + x
				idx := rowOff + px/2
				if idx >= len(raw) {
					break
				}
				b := raw[idx]
				var nib uint8
				if px%2 == 0 {
					nib = (b >> 4) & 0x0F
				} else {
					nib = b & 0x0F
				}
				v := nib * 17
				if inverted {
					v = 255 - v
				}
				gray.Pix[dstOff+x] = v
			}
		}
		img = gray
	case 16:
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		xOff := int(vinfo.Xoffset) * 2
		for y := 0; y < h; y++ {
			rowOff := y * stride
			for x := 0; x < w; x++ {
				idx := rowOff + xOff + x*2
				if idx+1 >= len(raw) {
					break
				}
				val := uint32(binary.LittleEndian.Uint16(raw[idx : idx+2]))
				r := extractBitfield(val, vinfo.Red, 11, 5)
				g := extractBitfield(val, vinfo.Green, 5, 6)
				b := extractBitfield(val, vinfo.Blue, 0, 5)
				rgba.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		img = rgba
	case 24:
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		xOff := int(vinfo.Xoffset) * 3
		for y := 0; y < h; y++ {
			rowOff := y * stride
			for x := 0; x < w; x++ {
				idx := rowOff + xOff + x*3
				if idx+2 >= len(raw) {
					break
				}
				val := uint32(raw[idx]) | (uint32(raw[idx+1]) << 8) | (uint32(raw[idx+2]) << 16)
				r := extractBitfield(val, vinfo.Red, 16, 8)
				g := extractBitfield(val, vinfo.Green, 8, 8)
				b := extractBitfield(val, vinfo.Blue, 0, 8)
				rgba.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		img = rgba
	case 32:
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		xOff := int(vinfo.Xoffset) * 4
		for y := 0; y < h; y++ {
			rowOff := y * stride
			for x := 0; x < w; x++ {
				idx := rowOff + xOff + x*4
				if idx+3 >= len(raw) {
					break
				}
				val := binary.LittleEndian.Uint32(raw[idx : idx+4])
				r := extractBitfield(val, vinfo.Red, 16, 8)
				g := extractBitfield(val, vinfo.Green, 8, 8)
				b := extractBitfield(val, vinfo.Blue, 0, 8)
				rgba.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		img = rgba
	default:
		return nil, errors.New("不支持的像素格式")
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("编码截图 PNG 失败: %w", err)
	}
	return buf.Bytes(), nil
}
