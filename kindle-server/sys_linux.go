//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

const legadoMissCacheTTL = 1500 * time.Millisecond

var (
	legadoPIDMu     sync.Mutex
	legadoCachedPID int
	legadoMissAt    time.Time
	legadoScanMu    sync.Mutex
)

func invalidateLegadoRunningCache() {
	legadoPIDMu.Lock()
	legadoMissAt = time.Time{}
	legadoPIDMu.Unlock()
}

func checkProcPIDIsLegado(pidStr string) bool {
	var comm string
	if commBytes, err := os.ReadFile(filepath.Join("/proc", pidStr, "comm")); err == nil {
		comm = strings.TrimSpace(string(commBytes))
	}
	var cmd string
	if cmdBytes, err := os.ReadFile(filepath.Join("/proc", pidStr, "cmdline")); err == nil && len(cmdBytes) > 0 {
		cmd = strings.ReplaceAll(string(cmdBytes), "\x00", " ")
	}
	if !isLegadoProcess(comm, cmd, "") {
		return false
	}
	exe, _ := os.Readlink(filepath.Join("/proc", pidStr, "exe"))
	return isLegadoProcess(comm, cmd, exe)
}

func maybeLegadoComm(comm string) bool {
	switch comm {
	case "kindle-legado", "kindle-worker", "kindle-mobi", "kindle-pages", "sh", "ash", "dash", "busybox":
		return true
	default:
		return false
	}
}

func scanProcForLegadoPID() int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		var comm string
		if commBytes, err := os.ReadFile(filepath.Join("/proc", name, "comm")); err == nil {
			comm = strings.TrimSpace(string(commBytes))
		}
		if comm != "" && !maybeLegadoComm(comm) {
			continue
		}
		var cmd string
		if cmdBytes, err := os.ReadFile(filepath.Join("/proc", name, "cmdline")); err == nil && len(cmdBytes) > 0 {
			cmd = strings.ReplaceAll(string(cmdBytes), "\x00", " ")
		}
		if !isLegadoProcess(comm, cmd, "") {
			continue
		}
		exe, _ := os.Readlink(filepath.Join("/proc", name, "exe"))
		if isLegadoProcess(comm, cmd, exe) {
			if pid, convErr := strconv.Atoi(name); convErr == nil && pid > 0 {
				return pid
			}
		}
	}
	return 0
}

func platformIsLegadoRunning() bool {
	legadoPIDMu.Lock()
	cached := legadoCachedPID
	missAt := legadoMissAt
	legadoPIDMu.Unlock()
	if cached > 0 && checkProcPIDIsLegado(strconv.Itoa(cached)) {
		return true
	}
	if cached == 0 && !missAt.IsZero() && time.Since(missAt) < legadoMissCacheTTL {
		return false
	}

	legadoScanMu.Lock()
	defer legadoScanMu.Unlock()

	legadoPIDMu.Lock()
	cached = legadoCachedPID
	missAt = legadoMissAt
	legadoPIDMu.Unlock()
	if cached > 0 && checkProcPIDIsLegado(strconv.Itoa(cached)) {
		return true
	}
	if cached == 0 && !missAt.IsZero() && time.Since(missAt) < legadoMissCacheTTL {
		return false
	}

	pid := scanProcForLegadoPID()
	legadoPIDMu.Lock()
	if pid > 0 {
		legadoCachedPID = pid
		legadoMissAt = time.Time{}
		legadoPIDMu.Unlock()
		return true
	}
	legadoCachedPID = 0
	legadoMissAt = time.Now()
	legadoPIDMu.Unlock()
	return false
}

func platformMemAvailableBytes() (uint64, bool) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	_, avail, ok := parseProcMeminfo(b)
	return avail, ok
}

func isFlockModeBlocked(lockPath string, probeMode int) bool {
	f, err := os.OpenFile(lockPath, os.O_RDONLY, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), probeMode|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

func isFlockHeld(lockPath string) bool {
	return isFlockModeBlocked(lockPath, syscall.LOCK_EX)
}

func isExclusiveFlockHeld(lockPath string) bool {
	return isFlockModeBlocked(lockPath, syscall.LOCK_SH)
}

func platformIsLegadoImportBusy(root string) (bool, string) {
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if isFlockHeld(filepath.Join(stateDir, "wifi-upload.lock")) {
		return true, "开源阅读正在进行内置 Wi-Fi 传书"
	}
	if isFlockHeld(filepath.Join(stateDir, "local-books.lock")) {
		return true, "开源阅读正在导入本地书籍"
	}
	if isExclusiveFlockHeld(filepath.Join(root, "kindle-legado", ".kindle-maintenance.lock")) {
		return true, "开源阅读正在执行存储备份或清理"
	}
	if isFlockHeld(filepath.Join(stateDir, "dictionaries.lock")) {
		return true, "开源阅读正在构建离线词典索引"
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false, ""
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		var comm, cmd string
		if commB, err := os.ReadFile(filepath.Join("/proc", name, "comm")); err == nil {
			comm = strings.TrimSpace(string(commB))
		}
		if cmdB, err := os.ReadFile(filepath.Join("/proc", name, "cmdline")); err == nil && len(cmdB) > 0 {
			cmd = strings.ReplaceAll(string(cmdB), "\x00", " ")
		}
		exe, _ := os.Readlink(filepath.Join("/proc", name, "exe"))
		if strings.Contains(cmd, "legado-box-worker-bin") || strings.Contains(exe, "legado-box-worker-bin") {
			continue
		}
		if comm == "kindle-mobi" || comm == "kindle-pages" ||
			strings.Contains(cmd, "kindle-mobi") || strings.Contains(cmd, "kindle-pages") {
			return true, "开源阅读正在解析本地书籍"
		}
	}
	return false, ""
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

func platformStaticModelCode() string {
	return strings.TrimSpace(getStaticTelemetry().ModelCode)
}

func platformStaticTelemetry() SystemTelemetry {
	st := getStaticTelemetry()
	return SystemTelemetry{
		Model:       st.Model,
		ModelFamily: st.ModelFamily,
		ModelCode:   st.ModelCode,
		Hardware:    st.Hardware,
		Firmware:    st.Firmware,
		Kernel:      st.Kernel,
		Screen:      st.Screen,
	}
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
		t.MemTotalBytes, t.MemAvailBytes, _ = parseProcMeminfo(b)
	}

	readBatteryTelemetry(&t)
	readWifiTelemetry(&t)
	return t
}

// platformPeerTelemetry returns lightweight device telemetry for discovery/sync probes
// without spawning external Wi-Fi commands (iwgetid/wpa_cli) or reading extra /proc files.
func platformPeerTelemetry() SystemTelemetry {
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
	readBatteryTelemetry(&t)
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
	if out, err := execOutputTimeout(2*time.Second, "idme", "--print", "serial"); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	return ""
}

func execOutputTimeout(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

// platformDeviceSerial returns a stable hardware serial (or wlan0 MAC fallback) for multi-Kindle identity.
func platformDeviceSerial() string {
	if s := readKindleSerial(); s != "" {
		return s
	}
	if b, err := os.ReadFile("/sys/class/net/wlan0/address"); err == nil {
		mac := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(string(b)), ":", ""))
		if mac != "" && mac != "000000000000" {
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
	if v, ok := readLipcInt("com.lab126.powerd", "flIntensity"); ok {
		t.Frontlight = v
	}
	if v, ok := readLipcInt("com.lab126.powerd", "schedAmberLevel"); ok {
		t.FrontlightWarmth = v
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
			// Never combine voltage, status or current from different supplies.
			if t.BatteryLevel > 100 {
				t.BatteryLevel = -1
			}
			if t.BatteryLevel < 0 && !strings.EqualFold(typeStr, "Battery") {
				continue
			}
			t.BatteryStatus, t.BatteryVoltageMv = "", 0
			t.BatteryTempC, t.BatteryTempValid = 0, false
			t.batterySupplyDir = base
			if stB, err := os.ReadFile(filepath.Join(base, "status")); err == nil {
				t.BatteryStatus = strings.TrimSpace(string(stB))
			}
			if tempB, err := os.ReadFile(filepath.Join(base, "temp")); err == nil {
				if v, err := strconv.Atoi(strings.TrimSpace(string(tempB))); err == nil {
					t.BatteryTempC = parseBatteryTempC(d.Name(), v)
					t.BatteryTempValid = true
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
		if v, ok := readLipcInt("com.lab126.powerd", "battLevel"); ok {
			t.BatteryLevel = v
		}
	}
	if t.BatteryStatus == "" {
		if s, err := readLipcProp("com.lab126.powerd", "isCharging"); err == nil {
			if s == "1" {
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
	if out, err := execOutputTimeout(2*time.Second, "iwgetid", "-r"); err == nil {
		ssid = strings.TrimSpace(string(out))
	}
	if ssid == "" {
		if out, err := execOutputTimeout(2*time.Second, "wpa_cli", "status"); err == nil {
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

func platformBatteryTelemetry() SystemTelemetry {
	t := SystemTelemetry{BatteryLevel: -1}
	readBatteryTelemetry(&t)
	return t
}

func readWifiTelemetry(t *SystemTelemetry) {
	if strings.TrimSpace(t.IP) != "" {
		t.WifiSsid = cachedWifiSsid()
	}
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

func ioctlWlanIPv4(ifname string) string {
	if ifname == "" || len(ifname) >= 16 {
		return ""
	}
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return ""
	}
	defer syscall.Close(fd)

	const siocgifaddr = 0x8915
	var ifr [40]byte
	copy(ifr[:15], ifname)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(siocgifaddr), uintptr(unsafe.Pointer(&ifr[0])))
	if errno != 0 {
		return ""
	}
	ip := net.IPv4(ifr[20], ifr[21], ifr[22], ifr[23])
	if s, ok := isUsableLANIPv4(ip.String()); ok {
		return s
	}
	return ""
}

func platformWlanIP() string {
	if iface, err := net.InterfaceByName("wlan0"); err == nil {
		if addrs, err := iface.Addrs(); err == nil {
			var wlanAddrs []string
			for _, a := range addrs {
				if ipNet, ok := a.(*net.IPNet); ok {
					if v4 := ipNet.IP.To4(); v4 != nil {
						if s, ok := isUsableLANIPv4(v4.String()); ok {
							wlanAddrs = append(wlanAddrs, s)
						}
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
				addrOut, _ := execOutputTimeout(2*time.Second, "ip", "-4", "addr", "show", "dev", "wlan0")
				if len(bytes.TrimSpace(addrOut)) == 0 {
					addrOut, _ = execOutputTimeout(2*time.Second, "ip", "addr", "show", "dev", "wlan0")
				}
				routeOut, _ := execOutputTimeout(2*time.Second, "ip", "-4", "route", "show", "dev", "wlan0")
				if len(bytes.TrimSpace(routeOut)) == 0 {
					routeOut, _ = execOutputTimeout(2*time.Second, "ip", "route", "show", "dev", "wlan0")
				}
				if best := pickPreferredWlanIP(wlanAddrs, runIP, string(addrOut), string(routeOut)); best != "" {
					return best
				}
			}
		}
	}
	ifaces, ifacesErr := net.Interfaces()
	if ifacesErr == nil {
		var cands []string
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
					if v4 := ipNet.IP.To4(); v4 != nil {
						if s, ok := isUsableLANIPv4(v4.String()); ok {
							cands = append(cands, s)
						}
					}
				}
			}
		}
		if best := preferNonLinkLocalIPv4(cands); best != "" {
			return best
		}
	}

	// Pure-syscall ioctl fallback (zero subprocesses).
	if ip := ioctlWlanIPv4("wlan0"); ip != "" {
		return ip
	}
	// Only fork legacy BusyBox/shell tools when netlink net.Interfaces() itself failed (e.g. KPW1 Linux 2.6.31).
	if ifacesErr == nil {
		return ""
	}
	for _, args := range [][]string{{"wlan0"}, {}} {
		if out, err := execOutputTimeout(2*time.Second, "ifconfig", args...); err == nil {
			if ip := parseIfconfigIPv4(string(out)); ip != "" {
				return ip
			}
		}
	}
	for _, args := range [][]string{{"addr", "show", "dev", "wlan0"}, {"addr", "show"}} {
		if out, err := execOutputTimeout(2*time.Second, "ip", args...); err == nil {
			if ip := parseIPAddrIPv4(string(out)); ip != "" {
				return ip
			}
		}
	}
	if out, err := execOutputTimeout(2*time.Second, "wpa_cli", "status"); err == nil {
		if ip := parseWpaCliIPv4(string(out)); ip != "" {
			return ip
		}
	}
	for _, p := range []string{"/var/run/wlan0", "/tmp/wlan0"} {
		if b, err := os.ReadFile(p); err == nil {
			if ip := parseWlanRunIP(b); ip != "" {
				return ip
			}
		}
	}
	return ""
}

func platformLogWlanDiagnostics(root string) {
	var parts []string
	if ifaces, err := net.Interfaces(); err != nil {
		parts = append(parts, fmt.Sprintf("net.Interfaces err=%v", err))
	} else {
		var ifDesc []string
		for _, iface := range ifaces {
			addrs, aErr := iface.Addrs()
			var addrStrs []string
			for _, a := range addrs {
				addrStrs = append(addrStrs, a.String())
			}
			if aErr != nil {
				ifDesc = append(ifDesc, fmt.Sprintf("%s(%v,err=%v)", iface.Name, iface.Flags, aErr))
			} else {
				ifDesc = append(ifDesc, fmt.Sprintf("%s(%v)=%v", iface.Name, iface.Flags, addrStrs))
			}
		}
		parts = append(parts, "ifaces="+strings.Join(ifDesc, "; "))
	}
	if out, err := exec.Command("ifconfig").CombinedOutput(); err == nil || len(out) > 0 {
		parts = append(parts, "ifconfig="+truncateStr(string(out), 600))
	}
	if out, err := exec.Command("ip", "addr", "show").CombinedOutput(); err == nil || len(out) > 0 {
		parts = append(parts, "ip_addr="+truncateStr(string(out), 400))
	}
	if out, err := exec.Command("lipc-get-prop", "com.lab126.wifid", "cmState").CombinedOutput(); err == nil || len(out) > 0 {
		parts = append(parts, "wifid_cmState="+strings.TrimSpace(string(out)))
	}
	summary := strings.Join(parts, "\n")
	log.Printf("wlan ip unresolved:\n%s", summary)
	if strings.TrimSpace(root) != "" {
		dir := filepath.Join(root, "legado-box")
		if os.MkdirAll(dir, 0o755) == nil {
			_ = os.WriteFile(filepath.Join(dir, "last-error.log"), []byte("wlan ip unresolved\n"+summary+"\n"), 0o644)
		}
	}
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
	if out, err := execOutputTimeout(2*time.Second, "eips", "-i"); err == nil {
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

const (
	qrGuardTokenFile = "/tmp/legado-box-qr-guard.tok"
	servicePIDFile   = "/tmp/legado-box.pid"
)

func claimQRGuardToken() string {
	tok := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	tmp := fmt.Sprintf("%s.%d", qrGuardTokenFile, os.Getpid())
	if err := os.WriteFile(tmp, []byte(tok), 0o644); err == nil {
		if err := os.Rename(tmp, qrGuardTokenFile); err == nil {
			return tok
		}
		_ = os.Remove(tmp)
	}
	_ = os.WriteFile(qrGuardTokenFile, []byte(tok), 0o644)
	return tok
}

func resolveQRCardPlacement(pngPath string) (qrX, qrY, cardW, cardH int) {
	w, h, ok := detectFramebufferScreenSize()
	if !ok {
		w, h = 1072, 1448
	}
	cardW, cardH = 420, 520
	if f, err := os.Open(pngPath); err == nil {
		if cfg, err := png.DecodeConfig(f); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			cardW, cardH = cfg.Width, cfg.Height
		}
		_ = f.Close()
	}
	qrX, qrY = computeCenteredQRPosition(w, h, cardW, cardH)
	return qrX, qrY, cardW, cardH
}

func drawQROnce(pngPath, urlStr, pin string) (qrX, qrY, cardW, cardH int) {
	qrX, qrY, cardW, cardH = resolveQRCardPlacement(pngPath)
	out, err := exec.Command("eips", "-g", pngPath, "-x", strconv.Itoa(qrX), "-y", strconv.Itoa(qrY)).CombinedOutput()
	if err != nil {
		log.Printf("eips -g failed (x=%d y=%d): %v output=%q", qrX, qrY, err, strings.TrimSpace(string(out)))
		out2, err2 := exec.Command("eips", "-g", pngPath).CombinedOutput()
		if err2 != nil {
			log.Printf("eips -g fallback failed: %v output=%q", err2, strings.TrimSpace(string(out2)))
			_ = exec.Command("eips", "2", "2", " LegadoBox ON ").Run()
			_ = exec.Command("eips", "2", "4", " "+urlStr+" ").Run()
			if strings.TrimSpace(pin) != "" {
				_ = exec.Command("eips", "2", "6", " PIN: "+strings.TrimSpace(pin)+" ").Run()
			}
		}
	}
	return qrX, qrY, cardW, cardH
}

func platformShowQR(pngPath, urlStr, pin string) {
	_ = claimQRGuardToken()
	drawQROnce(pngPath, urlStr, pin)
}

func fbHashRegion(rx, ry, rw, rh, rowStep int, fullScreen bool) (uint64, bool) {
	f, err := os.Open("/dev/fb0")
	if err != nil {
		return 0, false
	}
	defer f.Close()

	var vinfo fbVarScreeninfo
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(fbioGetVScreenInfo), uintptr(unsafe.Pointer(&vinfo))); errno != 0 {
		return 0, false
	}
	var finfo fbFixScreeninfo
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(fbioGetFScreenInfo), uintptr(unsafe.Pointer(&finfo))); errno != 0 {
		return 0, false
	}

	w := int(vinfo.Xres)
	h := int(vinfo.Yres)
	bpp := int(vinfo.BitsPerPixel)
	if !validScreenDims(w, h) || (bpp != 4 && bpp != 8 && bpp != 16 && bpp != 24 && bpp != 32) {
		return 0, false
	}
	stride := int(finfo.LineLength)
	if stride <= 0 {
		xVirt := int(vinfo.XresVirtual)
		if xVirt < w {
			xVirt = w
		}
		stride = (xVirt*bpp + 7) / 8
	}

	if fullScreen {
		rx, ry, rw, rh = 0, 0, w, h
		if rowStep <= 0 {
			rowStep = h / 32
		}
	}
	if rowStep <= 0 {
		rowStep = 1
	}

	x0, y0 := rx, ry
	x1, y1 := rx+rw, ry+rh
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	if x1 <= x0 || y1 <= y0 {
		return 0, false
	}

	xByteStart := ((int(vinfo.Xoffset) + x0) * bpp) / 8
	xByteEnd := ((int(vinfo.Xoffset)+x1)*bpp + 7) / 8
	rowBytes := xByteEnd - xByteStart
	if xByteStart < 0 || rowBytes <= 0 || xByteEnd > stride {
		return 0, false
	}

	rowBuf := make([]byte, rowBytes)
	hasher := fnv.New64a()
	yBase := int64(vinfo.Yoffset)
	for y := y0; y < y1; y += rowStep {
		off := (yBase+int64(y))*int64(stride) + int64(xByteStart)
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return 0, false
		}
		if _, err := io.ReadFull(f, rowBuf); err != nil {
			return 0, false
		}
		_, _ = hasher.Write(rowBuf)
	}
	return hasher.Sum64(), true
}

type linuxTouchWatcher struct {
	fds []int
}

func openLinuxTouchWatcher() *linuxTouchWatcher {
	tw := &linuxTouchWatcher{}
	entries, err := os.ReadDir("/sys/class/input")
	if err != nil {
		return tw
	}
	for _, ent := range entries {
		name := ent.Name()
		if !strings.HasPrefix(name, "event") {
			continue
		}
		base := filepath.Join("/sys/class/input", name, "device", "capabilities")
		evBytes, err1 := os.ReadFile(filepath.Join(base, "ev"))
		absBytes, err2 := os.ReadFile(filepath.Join(base, "abs"))
		if err1 != nil || err2 != nil {
			continue
		}
		if !isTouchCapabilities(string(evBytes), string(absBytes)) {
			continue
		}
		devPath := filepath.Join("/dev/input", name)
		fd, err := syscall.Open(devPath, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err != nil {
			fd, err = syscall.Open(devPath, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
		}
		if err == nil && fd >= 0 {
			tw.fds = append(tw.fds, fd)
		}
	}
	return tw
}

func (tw *linuxTouchWatcher) close() {
	if tw == nil {
		return
	}
	for _, fd := range tw.fds {
		_ = syscall.Close(fd)
	}
	tw.fds = nil
}

func (tw *linuxTouchWatcher) drain() {
	if tw == nil || len(tw.fds) == 0 {
		return
	}
	buf := make([]byte, 512)
	for _, fd := range tw.fds {
		for {
			n, err := syscall.Read(fd, buf)
			if n <= 0 {
				if err == syscall.EINTR {
					continue
				}
				break
			}
		}
	}
}

func (tw *linuxTouchWatcher) hasTouch() bool {
	if tw == nil || len(tw.fds) == 0 {
		return false
	}
	ptrSize := int(unsafe.Sizeof(uintptr(0)))
	typeOff := ptrSize * 2
	recSize := typeOff + 8
	buf := make([]byte, recSize*32)

	for _, fd := range tw.fds {
		for {
			n, err := syscall.Read(fd, buf)
			if n <= 0 {
				if err == syscall.EINTR {
					continue
				}
				break
			}
			for off := 0; off+recSize <= n; off += recSize {
				evType := binary.LittleEndian.Uint16(buf[off+typeOff : off+typeOff+2])
				evCode := binary.LittleEndian.Uint16(buf[off+typeOff+2 : off+typeOff+4])
				if evType == linuxEvAbsType || (evType == linuxEvKeyType && evCode == linuxBtnTouchCode) {
					return true
				}
			}
		}
	}
	return false
}

func readPIDFile(path string) (int, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

func platformShowQRGuarded(pngPath, urlStr, pin string, waitStable, guardDur time.Duration) {
	tok := claimQRGuardToken()
	svcPID, hadSvcPID := readPIDFile(servicePIDFile)
	tw := openLinuxTouchWatcher()
	defer tw.close()

	qrX, qrY, cardW, cardH := resolveQRCardPlacement(pngPath)
	opts := defaultQRGuardOpts(waitStable, guardDur)
	stats := runQRGuard(opts, qrGuardDeps{
		HashFull: func() (uint64, bool) {
			return fbHashRegion(0, 0, 0, 0, 0, true)
		},
		HashRect: func() (uint64, bool) {
			return fbHashRegion(qrX, qrY, cardW, cardH, 4, false)
		},
		Draw: func() {
			qrX, qrY, cardW, cardH = drawQROnce(pngPath, urlStr, pin)
		},
		DrainTouch: tw.drain,
		HasTouch:   tw.hasTouch,
		StillActive: func() bool {
			b, err := os.ReadFile(qrGuardTokenFile)
			if err != nil || strings.TrimSpace(string(b)) != tok {
				return false
			}
			if _, err := os.Stat(pngPath); err != nil {
				return false
			}
			if hadSvcPID {
				curPID, ok := readPIDFile(servicePIDFile)
				if !ok || curPID != svcPID || syscall.Kill(svcPID, 0) != nil {
					return false
				}
			}
			return true
		},
	})
	if stats.Heals > 0 {
		log.Printf("qr guard: restored QR %d time(s) (fallback=%v touch=%v)", stats.Heals, stats.UsedFallback, stats.AbortedByTouch)
	}
}

func platformImportLocalBooks(root string) ImportResult {
	const fallbackMsg = "自动解析未成功（可能因开源阅读版本更新导致接口变化），文件已保留在待导入书箱，请手动在开源阅读点击「导入 → USB 导入」"
	if guard := checkLiveBookImportGuard(root); guard.Blocked {
		return ImportResult{
			AutoImported:   false,
			FallbackCode:   guard.Code,
			FallbackReason: guard.Reason,
		}
	}

	binDir, srcWorker, hasWorker := resolveKindleWorkerBinDir(root)
	if !hasWorker {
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

	timeout := 120 * time.Second
	if pendingTotalBytes > 128<<20 {
		timeout = 600 * time.Second
	} else if pendingTotalBytes > 32<<20 {
		timeout = 300 * time.Second
	}
	stdoutBytes, stderrBytes, err := execKindleWorker(binDir, binNames, stateDir, booksDir, progressDir, inboxDir, map[string]string{
		"op":    "import_local_books",
		"inbox": inboxDir,
	}, timeout)
	log.Printf("kindle-worker import_local_books err=%v stdout=%q stderr=%q", err, truncateStr(string(stdoutBytes), 300), truncateStr(string(stderrBytes), 300))
	if err != nil {
		detail := err.Error()
		if s := truncateStr(string(stderrBytes), 120); s != "" {
			detail += ": " + s
		}
		return ImportResult{
			AutoImported:   false,
			FallbackReason: formatImportFailureReason(fallbackMsg, detail, nil),
			Detail:         detail,
		}
	}

	res, parseErr := parseWorkerImportResponse(stdoutBytes, pendingBefore)
	if parseErr != nil {
		detail := res.Detail
		if detail == "" {
			detail = parseErr.Error()
		}
		reasonInput := detail
		if len(res.Items) == 0 && extractImportErrorText(reasonInput) == "" {
			if stderrStr := truncateStr(string(stderrBytes), 200); stderrStr != "" {
				reasonInput = stderrStr
				if detail == "" {
					detail = stderrStr
				} else {
					detail += " | " + stderrStr
				}
			} else if !strings.HasPrefix(strings.TrimSpace(parseErr.Error()), "自动解析") {
				reasonInput = parseErr.Error()
			}
		}
		reason := formatImportFailureReason(fallbackMsg, reasonInput, res.Items)
		if reason == fallbackMsg && (res.FailedCount > 0 || strings.Contains(parseErr.Error(), "开源阅读")) {
			reason = parseErr.Error()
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

func resolveKindleWorkerBinDir(root string) (string, string, bool) {
	arch := "kindlepw2"
	if fileExists("/lib/ld-linux-armhf.so.3") {
		arch = "kindlehf"
	}
	binDir := filepath.Join(root, "kindle-legado", "bin", arch)
	srcWorker := filepath.Join(binDir, "kindle-worker")
	return binDir, srcWorker, fileExists(srcWorker)
}

func execKindleWorker(binDir string, binNames []string, stateDir, booksDir, progressDir, inboxDir string, req map[string]string, timeout time.Duration) ([]byte, []byte, error) {
	return execKindleWorkerContext(context.Background(), binDir, binNames, stateDir, booksDir, progressDir, inboxDir, req, timeout, false)
}

type stagedBinSig struct {
	srcPath     string
	size        int64
	modUnixNano int64
}

var (
	stagedWorkerMu     sync.Mutex
	stagedWorkerDir    string
	stagedWorkerRtDir  string
	stagedWorkerSigs   map[string]stagedBinSig
	stagedWorkerGen    uint64
	stagedWorkerActive int
	stagedWorkerTimer  *time.Timer
)

const stagedWorkerIdleTTL = 5 * time.Minute

func ensureWorkerRuntimeDirLocked() (string, error) {
	if stagedWorkerRtDir != "" && dirExists(stagedWorkerRtDir) {
		for _, sub := range []string{"source-cookies", "script-cache"} {
			if err := os.MkdirAll(filepath.Join(stagedWorkerRtDir, sub), 0o700); err != nil {
				return "", err
			}
		}
		return stagedWorkerRtDir, nil
	}
	candidates := []string{
		"/tmp/legado-box-worker-rt",
		"/dev/shm/legado-box-worker-rt",
	}
	var lastErr error
	for _, rtDir := range candidates {
		ok := true
		for _, sub := range []string{"source-cookies", "script-cache"} {
			if err := os.MkdirAll(filepath.Join(rtDir, sub), 0o700); err != nil {
				lastErr = err
				ok = false
				break
			}
		}
		if ok {
			return rtDir, nil
		}
		_ = os.RemoveAll(rtDir)
	}
	if lastErr == nil {
		lastErr = errors.New("failed to create worker runtime dir")
	}
	return "", lastErr
}

func cleanupStagedWorkerBinariesLocked() {
	stagedWorkerGen++
	if stagedWorkerTimer != nil {
		stagedWorkerTimer.Stop()
		stagedWorkerTimer = nil
	}
	for _, dir := range []string{
		stagedWorkerDir,
		"/tmp/legado-box-worker-bin",
		"/dev/shm/legado-box-worker-bin",
		stagedWorkerRtDir,
		"/tmp/legado-box-worker-rt",
		"/dev/shm/legado-box-worker-rt",
	} {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
	stagedWorkerDir = ""
	stagedWorkerRtDir = ""
	stagedWorkerSigs = nil
}

func platformCleanupWorkerCache() {
	stagedWorkerMu.Lock()
	defer stagedWorkerMu.Unlock()
	if stagedWorkerActive > 0 {
		return
	}
	cleanupStagedWorkerBinariesLocked()
}

func ensureStagedWorkerBinaries(binDir string, binNames []string) (string, string, error) {
	stagedWorkerMu.Lock()
	defer stagedWorkerMu.Unlock()

	if stagedWorkerTimer != nil {
		stagedWorkerTimer.Stop()
		stagedWorkerTimer = nil
	}

	var totalBinBytes uint64
	wantSigs := make(map[string]stagedBinSig, len(binNames))
	allMatched := stagedWorkerDir != "" && dirExists(stagedWorkerDir) && len(stagedWorkerSigs) == len(binNames)

	for _, bn := range binNames {
		srcPath := filepath.Join(binDir, bn)
		info, err := os.Stat(srcPath)
		if err != nil {
			return "", "", err
		}
		if info.Size() > 0 {
			totalBinBytes += uint64(info.Size())
		}
		sig := stagedBinSig{
			srcPath:     srcPath,
			size:        info.Size(),
			modUnixNano: info.ModTime().UnixNano(),
		}
		wantSigs[bn] = sig
		if allMatched {
			prev, ok := stagedWorkerSigs[bn]
			if !ok || prev != sig {
				allMatched = false
				continue
			}
			dstInfo, dstErr := os.Stat(filepath.Join(stagedWorkerDir, bn))
			if dstErr != nil || dstInfo.Size() != sig.size {
				allMatched = false
			}
		}
	}

	if allMatched {
		rtDir, err := ensureWorkerRuntimeDirLocked()
		if err == nil {
			stagedWorkerRtDir = rtDir
			stagedWorkerActive++
			return stagedWorkerDir, stagedWorkerRtDir, nil
		}
	}

	cleanupStagedWorkerBinariesLocked()
	tmpBinDir, err := stageWorkerBinaries(binDir, binNames, totalBinBytes)
	if err != nil {
		return "", "", err
	}
	rtDir, err := ensureWorkerRuntimeDirLocked()
	if err != nil {
		_ = os.RemoveAll(tmpBinDir)
		return "", "", err
	}
	stagedWorkerDir = tmpBinDir
	stagedWorkerRtDir = rtDir
	stagedWorkerSigs = wantSigs
	stagedWorkerActive++
	return tmpBinDir, rtDir, nil
}

func releaseStagedWorkerBinaries(keepStaged bool) {
	stagedWorkerMu.Lock()
	defer stagedWorkerMu.Unlock()
	if stagedWorkerActive > 0 {
		stagedWorkerActive--
	}
	if !keepStaged {
		if stagedWorkerActive == 0 {
			cleanupStagedWorkerBinariesLocked()
		}
		return
	}
	if stagedWorkerActive == 0 {
		gen := stagedWorkerGen
		if stagedWorkerTimer != nil {
			stagedWorkerTimer.Stop()
		}
		stagedWorkerTimer = time.AfterFunc(stagedWorkerIdleTTL, func() {
			stagedWorkerMu.Lock()
			defer stagedWorkerMu.Unlock()
			if stagedWorkerActive == 0 && stagedWorkerGen == gen {
				cleanupStagedWorkerBinariesLocked()
			}
		})
	}
}

func execKindleWorkerContext(ctx context.Context, binDir string, binNames []string, stateDir, booksDir, progressDir, inboxDir string, req any, timeout time.Duration, keepStaged bool) ([]byte, []byte, error) {
	tmpBinDir, rtDir, err := ensureStagedWorkerBinaries(binDir, binNames)
	if err != nil {
		return nil, nil, err
	}
	defer releaseStagedWorkerBinaries(keepStaged)

	tmpWorker := filepath.Join(tmpBinDir, "kindle-worker")
	reqBytes, err := json.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	reqBytes = append(reqBytes, '\n')

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, tmpWorker, stateDir)
	cmd.Dir = tmpBinDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	baseEnv := os.Environ()
	env := make([]string, 0, len(baseEnv)+7)
	pathVal := tmpBinDir
	for _, entry := range baseEnv {
		if len(entry) >= 5 && entry[:5] == "PATH=" {
			if rest := entry[5:]; rest != "" {
				pathVal = tmpBinDir + string(os.PathListSeparator) + rest
			}
			continue
		}
		env = append(env, entry)
	}
	cmd.Env = append(env,
		"PATH="+pathVal,
		"KL_LOCAL_BOOKS="+booksDir,
		"KL_PROGRESS="+progressDir,
		"KL_INBOX="+inboxDir,
		"KL_SOURCE_SESSION="+filepath.Join(rtDir, "source-cookies"),
		"KL_SOURCE_CACHE="+filepath.Join(rtDir, "script-cache"),
		"KL_SOURCE_MEMORY="+filepath.Join(rtDir, "script-cache"),
	)
	cmd.Stdin = bytes.NewReader(reqBytes)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), runErr
}

func platformRunWorkerOp(ctx context.Context, root string, req any, timeout time.Duration) ([]byte, []byte, error) {
	if isLiveAllowedWorkerOp(workerReqOp(req)) {
		if guard := checkLiveSearchGuard(root); guard.Blocked {
			return nil, nil, &workerOpError{
				Status: http.StatusConflict,
				Code:   guard.Code,
				Msg:    guard.Reason,
			}
		}
	} else if isLegadoRunningFn() {
		if err := checkLiveShelfWorker(ctx, root, req); err != nil {
			return nil, nil, err
		}
		stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
		if isFlockHeld(filepath.Join(stateDir, "kindle-shelf.lock")) || isFlockHeld(filepath.Join(stateDir, "reader-init.lock")) {
			return nil, nil, &workerOpError{Status: http.StatusConflict, Code: "busy", Msg: "开源阅读正在更新书架，请稍后再试"}
		}
	}

	binDir, srcWorker, hasWorker := resolveKindleWorkerBinDir(root)
	if !hasWorker {
		return nil, nil, &workerOpError{
			Status: http.StatusNotFound,
			Code:   "missing_worker",
			Msg:    "未找到开源阅读搜书引擎（kindle-worker），请确认已安装 kindle-legado 0.3.0+",
			Detail: "missing " + srcWorker,
		}
	}

	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	inboxDir := filepath.Join(root, "kindle-legado", "inbox")
	for _, d := range []string{stateDir, booksDir, progressDir, inboxDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, nil, &workerOpError{
				Status: http.StatusInternalServerError,
				Code:   "prepare_dir_failed",
				Msg:    "准备开源阅读数据目录失败",
				Detail: err.Error(),
			}
		}
	}

	return execKindleWorkerContext(ctx, binDir, []string{"kindle-worker"}, stateDir, booksDir, progressDir, inboxDir, req, timeout, true)
}

func platformImportBookSourcesDir(root, importInboxDir string) SourceImportResult {
	const fallbackMsg = "自动入库未成功，书源已保存到 inbox/sources.json，请在开源阅读「搜书 → 书源管理 → 导入书源」手动导入"
	if guard := checkLiveSourceImportGuard(root); guard.Blocked {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: guard.Reason,
		}
	}

	binDir, srcWorker, hasWorker := resolveKindleWorkerBinDir(root)
	if !hasWorker {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "未找到 kindle-worker 解析程序，书源已保存到 inbox/sources.json，请在开源阅读手动导入",
			Detail:         "missing " + srcWorker,
		}
	}

	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	booksDir := filepath.Join(root, "kindle-legado", "data", "books")
	progressDir := filepath.Join(root, "kindle-legado", "data", "progress")
	inboxDir := strings.TrimSpace(importInboxDir)
	if inboxDir == "" {
		inboxDir = filepath.Join(root, "kindle-legado", "inbox")
	}
	if absDir, err := filepath.Abs(inboxDir); err == nil {
		inboxDir = absDir
	}
	for _, d := range []string{stateDir, booksDir, progressDir, inboxDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return SourceImportResult{AutoImported: false, FallbackReason: fallbackMsg, Detail: err.Error()}
		}
	}

	sourcesPath := filepath.Join(inboxDir, "sources.json")
	info, err := os.Stat(sourcesPath)
	if err != nil {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "未找到 inbox/sources.json，请先保存或上传书源后再试",
			Detail:         err.Error(),
		}
	}
	if info.Size() > 16<<20 {
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: "书源超过 16 MiB 上限，自动入库失败，书源已保存到 inbox/sources.json",
			Detail:         fmt.Sprintf("sources.json size %d exceeds 16 MiB", info.Size()),
		}
	}

	timeout := 60 * time.Second
	if info.Size() > 4<<20 {
		timeout = 120 * time.Second
	}
	stdoutBytes, stderrBytes, err := execKindleWorker(binDir, []string{"kindle-worker"}, stateDir, booksDir, progressDir, inboxDir, map[string]string{
		"op":    "import_sources_file",
		"inbox": inboxDir,
	}, timeout)
	log.Printf("kindle-worker import_sources_file err=%v stdout=%q stderr=%q", err, truncateStr(string(stdoutBytes), 300), truncateStr(string(stderrBytes), 300))
	if err != nil {
		detail := err.Error()
		if s := truncateStr(string(stderrBytes), 160); s != "" {
			detail += ": " + s
		}
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: formatSourceImportFailureReason(fallbackMsg, detail),
			Detail:         detail,
		}
	}

	res, parseErr := parseWorkerSourcesImportResponse(stdoutBytes)
	if parseErr != nil {
		detail := res.Detail
		if detail == "" {
			detail = parseErr.Error()
		}
		if stderrStr := truncateStr(string(stderrBytes), 160); stderrStr != "" {
			detail += " | " + stderrStr
		}
		return SourceImportResult{
			AutoImported:   false,
			FallbackReason: formatSourceImportFailureReason(fallbackMsg, detail),
			Detail:         detail,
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
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

const (
	qrGuardPIDFile      = "/tmp/legado-box-qr-guard.pid"
	legadoActiveSession = "/var/local/kindle-legado/runs/active/session"
	legadoActiveDir     = "/var/local/kindle-legado/runs/active"
	legadoOwnPending    = "/var/run/kindle-legado-session/pending"
	legadoSharedPending = "/var/run/weread-session/pending"
	legadoLaunchLogFile = "/var/local/kindle-legado/launch.log"
)

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func stopQRGuardProcess() {
	_ = os.Remove(qrGuardTokenFile)
	if pid, ok := readPIDFile(qrGuardPIDFile); ok && pid > 0 && pid != os.Getpid() {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	_ = os.Remove(qrGuardPIDFile)
}

func detectConflictingReader() string {
	if pathExists("/mnt/us/weread/runs/active") || pathExists("/mnt/us/wrdev/runs/active") {
		return "微信读书正在运行，请先退出微信读书再打开开源阅读"
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return ""
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		var comm, cmd string
		if commBytes, err := os.ReadFile(filepath.Join("/proc", name, "comm")); err == nil {
			comm = strings.TrimSpace(string(commBytes))
		}
		if cmdBytes, err := os.ReadFile(filepath.Join("/proc", name, "cmdline")); err == nil && len(cmdBytes) > 0 {
			cmd = strings.ReplaceAll(string(cmdBytes), "\x00", " ")
		}
		if comm == "weread_ui" {
			return "微信读书正在运行，请先退出微信读书再打开开源阅读"
		}
		if comm == "reader.lua" || strings.Contains(cmd, "/mnt/us/koreader/koreader.sh") || strings.Contains(cmd, "/var/tmp/koreader.sh") {
			return "KOReader 正在运行，请先退出 KOReader 再打开开源阅读"
		}
	}
	return ""
}

func checkKindlePowerActive() error {
	if _, err := exec.LookPath("lipc-get-prop"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lipc-get-prop", "com.lab126.powerd", "state").Output()
	if err != nil {
		return nil
	}
	state := strings.TrimSpace(string(out))
	if state != "" && !strings.EqualFold(state, "Active") {
		return &legadoControlError{
			Status: http.StatusConflict,
			Msg:    "Kindle 当前处于锁屏/屏保状态，请先唤醒屏幕后再打开",
		}
	}
	return nil
}

func isLegadoSessionPending() bool {
	if dirExists(legadoActiveDir) {
		return true
	}
	if pathExists(legadoOwnPending) {
		return true
	}
	b, err := os.ReadFile(legadoSharedPending)
	if err != nil {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(string(b)), "/var/local/kindle-legado/")
}

func isLegadoMainProcess(comm, cmd, exe string) bool {
	if strings.Contains(cmd, "legado-box-worker-bin") || strings.Contains(exe, "legado-box-worker-bin") {
		return false
	}
	if comm == "kindle-legado" {
		return true
	}
	return strings.HasSuffix(strings.TrimSpace(exe), "/kindle-legado")
}

func findLegadoMainPIDs() []int {
	seen := make(map[int]bool)
	var pids []int
	addIfMain := func(pid int) {
		if pid <= 1 || seen[pid] {
			return
		}
		pDir := filepath.Join("/proc", strconv.Itoa(pid))
		commB, err := os.ReadFile(filepath.Join(pDir, "comm"))
		if err != nil {
			return
		}
		comm := strings.TrimSpace(string(commB))
		var cmd string
		if cmdB, err := os.ReadFile(filepath.Join(pDir, "cmdline")); err == nil && len(cmdB) > 0 {
			cmd = strings.ReplaceAll(string(cmdB), "\x00", " ")
		}
		exe, _ := os.Readlink(filepath.Join(pDir, "exe"))
		if isLegadoMainProcess(comm, cmd, exe) {
			seen[pid] = true
			pids = append(pids, pid)
		}
	}

	if sessB, err := os.ReadFile(legadoActiveSession); err == nil {
		sessDir := strings.TrimSpace(string(sessB))
		if sessDir != "" {
			if pid, ok := readPIDFile(filepath.Join(sessDir, "app.pid")); ok {
				addIfMain(pid)
			}
		}
	}

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return pids
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid <= 1 {
			continue
		}
		addIfMain(pid)
	}
	return pids
}

func tailNonEmptyLine(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}

func localizeLegadoFailureLine(line string) string {
	low := strings.ToLower(line)
	switch {
	case strings.Contains(low, "another kindle-legado session is active"):
		return "开源阅读会话正在启动或恢复中，请稍后再试"
	case strings.Contains(low, "another reading application is active"):
		return "检测到其他阅读应用正在运行，请先退出后再打开开源阅读"
	case strings.Contains(low, "another reading session requires recovery"):
		return "检测到其他阅读应用有未恢复会话，请先恢复原厂界面后再打开开源阅读"
	case strings.Contains(low, "cannot read kindle hardware profile"):
		return "无法读取 Kindle 硬件信息，请重启设备或检查开源阅读安装包"
	case strings.Contains(low, "usb") && (strings.Contains(low, "export") || strings.Contains(low, "storage") || strings.Contains(low, "cable")):
		return "Kindle 当前处于 USB 连接存储状态，请断开电脑数据线或安全弹出后再打开"
	case strings.Contains(low, "missing reading font"):
		return "缺少阅读字体文件，请先检查开源阅读或 /fonts 字体目录"
	case strings.Contains(low, "previous session has not recovered"):
		return "上次开源阅读会话尚未完成恢复，请先恢复原厂界面后再试"
	default:
		return truncateStr(strings.TrimPrefix(line, "Kindle-Legado: "), 140)
	}
}

func readLegadoLaunchFailureHint(stderrText string) string {
	if line := tailNonEmptyLine(stderrText); line != "" {
		return localizeLegadoFailureLine(line)
	}
	if f, err := os.Open(legadoLaunchLogFile); err == nil {
		defer f.Close()
		if info, err := f.Stat(); err == nil && info.Size() > 0 {
			const tailMax = 4096
			if info.Size() > tailMax {
				_, _ = f.Seek(-tailMax, io.SeekEnd)
			}
			if b, err := io.ReadAll(f); err == nil {
				if line := tailNonEmptyLine(string(b)); line != "" {
					return localizeLegadoFailureLine(line)
				}
			}
		}
	}
	return ""
}

func buildStartEnvWithoutDocLaunch() []string {
	raw := os.Environ()
	env := make([]string, 0, len(raw))
	for _, kv := range raw {
		if strings.HasPrefix(kv, "KL_DOCUMENT_LAUNCH=") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

func platformStartLegado(root string) (string, error) {
	startSh := filepath.Join(root, "kindle-legado", "start.sh")
	if !fileExists(startSh) {
		return "", &legadoControlError{Status: http.StatusNotFound, Msg: "未找到开源阅读启动脚本，请确认已安装开源阅读"}
	}
	invalidateLegadoRunningCache()
	if isLegadoRunningFn() {
		return "开源阅读已在运行", nil
	}
	if conflict := detectConflictingReader(); conflict != "" {
		return "", &legadoControlError{Status: http.StatusConflict, Msg: conflict}
	}
	if err := checkKindlePowerActive(); err != nil {
		return "", err
	}

	stopQRGuardProcess()
	platformCleanupWorkerCache()

	var outBuf bytes.Buffer
	cmd := exec.Command("/bin/sh", startSh)
	cmd.Dir = filepath.Dir(startSh)
	cmd.Env = buildStartEnvWithoutDocLaunch()
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return "", &legadoControlError{Status: http.StatusInternalServerError, Msg: fmt.Sprintf("拉起开源阅读失败: %v", err)}
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	deadline := time.Now().Add(10 * time.Second)
	var waitDone bool
	for time.Now().Before(deadline) {
		invalidateLegadoRunningCache()
		if isLegadoRunningFn() {
			return "开源阅读已打开", nil
		}
		if !waitDone {
			select {
			case werr := <-waitCh:
				waitDone = true
				invalidateLegadoRunningCache()
				if werr != nil && !isLegadoRunningFn() {
					hint := readLegadoLaunchFailureHint(outBuf.String())
					if hint == "" {
						hint = fmt.Sprintf("启动脚本退出: %v", werr)
					}
					return "", &legadoControlError{Status: http.StatusInternalServerError, Msg: "打开开源阅读失败: " + hint}
				}
			default:
			}
		}
		time.Sleep(250 * time.Millisecond)
	}

	if isLegadoRunningFn() {
		return "开源阅读已打开", nil
	}
	hint := readLegadoLaunchFailureHint(outBuf.String())
	if hint != "" {
		return "", &legadoControlError{Status: http.StatusGatewayTimeout, Msg: "打开开源阅读超时: " + hint}
	}
	return "", &legadoControlError{Status: http.StatusGatewayTimeout, Msg: "打开开源阅读超时，请查看 Kindle 屏幕或稍后重试"}
}

func platformStopLegado(_ string) (string, error) {
	invalidateLegadoRunningCache()
	if !isLegadoRunningFn() && !isLegadoSessionPending() {
		return "开源阅读未在运行", nil
	}

	signaled := make(map[int]bool)
	sendSignals := func() {
		for _, pid := range findLegadoMainPIDs() {
			if signaled[pid] {
				continue
			}
			_ = syscall.Kill(pid, syscall.SIGTERM)
			signaled[pid] = true
		}
	}

	sendSignals()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if !isLegadoRunningFn() && !isLegadoSessionPending() {
			return "开源阅读已安全退出", nil
		}
		sendSignals()
		time.Sleep(250 * time.Millisecond)
	}

	if !isLegadoRunningFn() && !isLegadoSessionPending() {
		return "开源阅读已安全退出", nil
	}
	return "", &legadoControlError{
		Status: http.StatusGatewayTimeout,
		Msg:    "已发送安全退出指令，但开源阅读尚未完全返回原厂界面，请稍候或在 Kindle 上确认",
	}
}

const maxKindleLightLevel = 24

func modelSupportsWarmth(code string) bool {
	switch code {
	case "KOA3", "PW5", "PW5SE", "PW6", "KS", "KS2", "KS3", "KSCS", "KCS":
		return true
	case "":
		return true
	default:
		return false
	}
}

func readLipcProp(source, prop string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lipc-get-prop", source, prop).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func readLipcInt(source, prop string) (int, bool) {
	s, err := readLipcProp(source, prop)
	if err != nil {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func setLipcInt(source, prop string, val int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lipc-set-prop", source, prop, strconv.Itoa(val)).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("%v: %s", err, detail)
		}
		return err
	}
	return nil
}

func resolveWarmthProp() (string, int, bool) {
	if !modelSupportsWarmth(getStaticTelemetry().ModelCode) {
		return "", -1, false
	}
	for _, prop := range []string{"currentAmberLevel", "amberLevel", "schedAmberLevel"} {
		if v, ok := readLipcInt("com.lab126.powerd", prop); ok {
			return prop, v, true
		}
	}
	return "", -1, false
}

func platformGetDeviceLight() (DeviceLightState, error) {
	st := DeviceLightState{
		Frontlight:    -1,
		MaxFrontlight: maxKindleLightLevel,
		Warmth:        -1,
		MaxWarmth:     maxKindleLightLevel,
	}
	if maxVal, ok := readLipcInt("com.lab126.powerd", "flMaxIntensity"); ok && maxVal > 0 && maxVal <= 48 {
		st.MaxFrontlight = maxVal
	}
	if v, ok := readLipcInt("com.lab126.powerd", "flIntensity"); ok {
		st.HasFrontlight = true
		st.Frontlight = v
	}
	if _, w, ok := resolveWarmthProp(); ok {
		st.HasWarmth = true
		st.Warmth = w
	}
	return st, nil
}

func clampLightLevel(v, max int) int {
	if max <= 0 {
		max = maxKindleLightLevel
	}
	if v < 0 {
		return 0
	}
	if v > max {
		return max
	}
	return v
}

func platformSetDeviceLight(frontlight, warmth *int) (DeviceLightState, error) {
	cur, _ := platformGetDeviceLight()
	if frontlight != nil {
		if !cur.HasFrontlight {
			return cur, &legadoControlError{Status: http.StatusBadRequest, Msg: "当前设备不支持或未检测到前光控制"}
		}
		target := clampLightLevel(*frontlight, cur.MaxFrontlight)
		if err := setLipcInt("com.lab126.powerd", "flIntensity", target); err != nil {
			return cur, &legadoControlError{Status: http.StatusInternalServerError, Msg: fmt.Sprintf("设置前光亮度失败: %v", err)}
		}
	}
	if warmth != nil {
		prop, _, ok := resolveWarmthProp()
		if !ok {
			return cur, &legadoControlError{Status: http.StatusBadRequest, Msg: "当前设备不支持暖光色温调节"}
		}
		target := clampLightLevel(*warmth, cur.MaxWarmth)
		if err := setLipcInt("com.lab126.powerd", prop, target); err != nil {
			return cur, &legadoControlError{Status: http.StatusInternalServerError, Msg: fmt.Sprintf("设置暖光色温失败: %v", err)}
		}
	}
	return platformGetDeviceLight()
}

func platformRefreshScreen() error {
	ran := false
	var lastErr error
	if _, err := exec.LookPath("eips"); err == nil {
		ran = true
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, "eips", "-f", "").CombinedOutput()
		cancel()
		if err != nil {
			ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
			out2, err2 := exec.CommandContext(ctx2, "eips", "-f").CombinedOutput()
			cancel2()
			if err2 != nil {
				lastErr = fmt.Errorf("eips 全刷失败: %v (%s / %s)", err2, strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
			}
		}
	}
	if _, err := exec.LookPath("xrefresh"); err == nil {
		ran = true
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = exec.CommandContext(ctx, "xrefresh").Run()
		cancel()
	}
	if !ran {
		return &legadoControlError{Status: http.StatusNotImplemented, Msg: "当前设备缺少 eips/xrefresh 刷新命令"}
	}
	if lastErr != nil {
		return &legadoControlError{Status: http.StatusInternalServerError, Msg: lastErr.Error()}
	}
	return nil
}

func platformLockKindle() (string, error) {
	if _, err := exec.LookPath("lipc-set-prop"); err != nil {
		return "", &legadoControlError{Status: http.StatusNotImplemented, Msg: "当前设备缺少 lipc-set-prop 命令"}
	}
	if state, err := readLipcProp("com.lab126.powerd", "state"); err == nil && state != "" && !strings.EqualFold(state, "Active") {
		return "Kindle 当前已处于锁屏/休眠状态", nil
	}
	if !isLegadoRunningFn() && detectConflictingReader() == "" {
		if prevSS, ok := readLipcInt("com.lab126.powerd", "preventScreenSaver"); ok && prevSS == 1 {
			_ = setLipcInt("com.lab126.powerd", "preventScreenSaver", 0)
		}
	}
	if err := setLipcInt("com.lab126.powerd", "powerButton", 1); err != nil {
		if err2 := setLipcInt("com.lab126.powerd", "wakeUp", 0); err2 != nil {
			return "", &legadoControlError{Status: http.StatusInternalServerError, Msg: fmt.Sprintf("触发锁屏失败: %v", err2)}
		}
	}
	return "已发送锁屏休眠指令", nil
}

func platformEnableAirplaneMode() error {
	if _, err := exec.LookPath("lipc-set-prop"); err != nil {
		return errors.New("missing lipc-set-prop")
	}
	return setLipcInt("com.lab126.cmd", "wirelessEnable", 0)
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

func platformDeferSuspend(ms int) {
	if ms <= 0 {
		return
	}
	if _, err := exec.LookPath("lipc-set-prop"); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "lipc-set-prop", "com.lab126.powerd", "deferSuspend", strconv.Itoa(ms)).Run()
}

type linuxInputAbsInfo struct {
	Value      int32
	Minimum    int32
	Maximum    int32
	Fuzz       int32
	Flat       int32
	Resolution int32
}

type linuxTouchDeviceInfo struct {
	DevPath          string
	Proto            TouchProtocol
	HasMTSlot        bool
	HasSingleXY      bool
	HasBtnToolFinger bool
	Range            TouchCoordRange
}

var (
	touchInjectorMu  sync.Mutex
	cachedTouchDev   *linuxTouchDeviceInfo
	touchTrackingSeq atomic.Int32
)

func queryLinuxInputBits(fd int, evType uint16, buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	const eviocgbitBase = uintptr(0x80004520)
	req := eviocgbitBase | (uintptr(len(buf)) << 16) | uintptr(evType)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(&buf[0])))
	return errno == 0
}

func queryLinuxInputAbsInfo(fd int, absCode uint16) (linuxInputAbsInfo, bool) {
	var info linuxInputAbsInfo
	const eviocgabsBase = uintptr(0x80184540)
	req := eviocgabsBase + uintptr(absCode)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(&info)))
	if errno != 0 {
		return linuxInputAbsInfo{}, false
	}
	return info, true
}

func discoverLinuxTouchDevice() (*linuxTouchDeviceInfo, error) {
	var fallback *linuxTouchDeviceInfo
	for i := 0; i < 32; i++ {
		devPath := fmt.Sprintf("/dev/input/event%d", i)
		fd, openErr := syscall.Open(devPath, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
		if openErr != nil {
			fd, openErr = syscall.Open(devPath, syscall.O_WRONLY|syscall.O_CLOEXEC, 0)
		}
		if openErr != nil {
			continue
		}

		var absBits [8]byte
		var keyBits [96]byte
		okAbs := queryLinuxInputBits(fd, linuxEvAbsType, absBits[:])
		okKey := queryLinuxInputBits(fd, linuxEvKeyType, keyBits[:])
		if !okAbs || !okKey {
			_ = syscall.Close(fd)
			continue
		}

		proto, hasSlot, hasSingleXY, hasBtnToolFinger, ok := classifyTouchDevice(absBits[:], keyBits[:])
		if !ok {
			_ = syscall.Close(fd)
			continue
		}

		var coordRange TouchCoordRange
		var gotX, gotY bool
		if proto == touchProtoMTB || proto == touchProtoMTATracking || proto == touchProtoMTA {
			if xi, ok := queryLinuxInputAbsInfo(fd, linuxAbsMTPositionXCode); ok && xi.Maximum > xi.Minimum {
				coordRange.MinX, coordRange.MaxX = xi.Minimum, xi.Maximum
				gotX = true
			}
			if yi, ok := queryLinuxInputAbsInfo(fd, linuxAbsMTPositionYCode); ok && yi.Maximum > yi.Minimum {
				coordRange.MinY, coordRange.MaxY = yi.Minimum, yi.Maximum
				gotY = true
			}
		}
		if !gotX {
			if xi, ok := queryLinuxInputAbsInfo(fd, linuxAbsXCode); ok && xi.Maximum > xi.Minimum {
				coordRange.MinX, coordRange.MaxX = xi.Minimum, xi.Maximum
				gotX = true
			}
		}
		if !gotY {
			if yi, ok := queryLinuxInputAbsInfo(fd, linuxAbsYCode); ok && yi.Maximum > yi.Minimum {
				coordRange.MinY, coordRange.MaxY = yi.Minimum, yi.Maximum
				gotY = true
			}
		}
		_ = syscall.Close(fd)

		if gotX && gotY {
			info := &linuxTouchDeviceInfo{
				DevPath:          devPath,
				Proto:            proto,
				HasMTSlot:        hasSlot,
				HasSingleXY:      hasSingleXY,
				HasBtnToolFinger: hasBtnToolFinger,
				Range:            coordRange,
			}
			log.Printf("turn-page: discovered touch device %s (proto=%s, range=%d..%d,%d..%d, slot=%v, single=%v, finger=%v)",
				info.DevPath, info.Proto, info.Range.MinX, info.Range.MaxX, info.Range.MinY, info.Range.MaxY,
				info.HasMTSlot, info.HasSingleXY, info.HasBtnToolFinger)
			return info, nil
		}

		if fallback == nil {
			if w, h, ok := detectFramebufferScreenSize(); ok && w > 0 && h > 0 {
				if !gotX {
					coordRange.MinX, coordRange.MaxX = 0, int32(w-1)
				}
				if !gotY {
					coordRange.MinY, coordRange.MaxY = 0, int32(h-1)
				}
			} else {
				if !gotX {
					coordRange.MinX, coordRange.MaxX = 0, 1071
				}
				if !gotY {
					coordRange.MinY, coordRange.MaxY = 0, 1447
				}
			}
			fallback = &linuxTouchDeviceInfo{
				DevPath:          devPath,
				Proto:            proto,
				HasMTSlot:        hasSlot,
				HasSingleXY:      hasSingleXY,
				HasBtnToolFinger: hasBtnToolFinger,
				Range:            coordRange,
			}
		}
	}
	if fallback != nil {
		log.Printf("turn-page: discovered fallback touch device %s (proto=%s, range=%d..%d,%d..%d, slot=%v, single=%v, finger=%v)",
			fallback.DevPath, fallback.Proto, fallback.Range.MinX, fallback.Range.MaxX, fallback.Range.MinY, fallback.Range.MaxY,
			fallback.HasMTSlot, fallback.HasSingleXY, fallback.HasBtnToolFinger)
		return fallback, nil
	}
	return nil, &legadoControlError{Status: http.StatusNotImplemented, Msg: "未找到可用的 Kindle 触控输入设备"}
}

func writeAllBytesFD(fd int, data []byte) error {
	for off := 0; off < len(data); {
		n, err := syscall.Write(fd, data[off:])
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		off += n
	}
	return nil
}

func injectTouchTapOnce(dev *linuxTouchDeviceInfo, xRatio, yRatio float64) error {
	fd, err := syscall.Open(dev.DevPath, syscall.O_WRONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	absX, absY := computeTouchAbsCoord(xRatio, yRatio, dev.Range)
	seq := touchTrackingSeq.Add(1)
	if seq <= 0 || seq > 65000 {
		touchTrackingSeq.Store(1)
		seq = 1
	}
	absX = jitterTouchAbsX(absX, dev.Range, seq)

	downEvents, upEvents := buildTouchTapFrames(dev.Proto, dev.HasMTSlot, dev.HasSingleXY, dev.HasBtnToolFinger, absX, absY, seq)
	ptrSize := int(unsafe.Sizeof(uintptr(0)))

	nowDown := time.Now()
	downBuf := encodeLinuxInputEvents(downEvents, ptrSize, nowDown.Unix(), int64(nowDown.Nanosecond()/1000))
	if err := writeAllBytesFD(fd, downBuf); err != nil {
		return err
	}

	time.Sleep(35 * time.Millisecond)

	nowUp := time.Now()
	upBuf := encodeLinuxInputEvents(upEvents, ptrSize, nowUp.Unix(), int64(nowUp.Nanosecond()/1000))
	return writeAllBytesFD(fd, upBuf)
}

func platformTurnPage(_ string, xRatio, yRatio float64) error {
	touchInjectorMu.Lock()
	dev := cachedTouchDev
	touchInjectorMu.Unlock()

	if dev == nil {
		found, err := discoverLinuxTouchDevice()
		if err != nil {
			return err
		}
		touchInjectorMu.Lock()
		cachedTouchDev = found
		dev = found
		touchInjectorMu.Unlock()
	}

	if err := injectTouchTapOnce(dev, xRatio, yRatio); err != nil {
		found, discErr := discoverLinuxTouchDevice()
		if discErr != nil {
			return &legadoControlError{Status: http.StatusInternalServerError, Msg: fmt.Sprintf("触控事件写入失败: %v", err)}
		}
		touchInjectorMu.Lock()
		cachedTouchDev = found
		dev = found
		touchInjectorMu.Unlock()
		if retryErr := injectTouchTapOnce(dev, xRatio, yRatio); retryErr != nil {
			return &legadoControlError{Status: http.StatusInternalServerError, Msg: fmt.Sprintf("触控事件写入失败: %v", retryErr)}
		}
	}
	return nil
}
