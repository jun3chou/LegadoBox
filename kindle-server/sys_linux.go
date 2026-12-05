//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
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
			if comm == "kindle-legado" || comm == "kindle-worker" {
				return true
			}
		}
		cmdBytes, err := os.ReadFile(filepath.Join("/proc", name, "cmdline"))
		if err == nil && len(cmdBytes) > 0 {
			cmd := strings.ReplaceAll(string(cmdBytes), "\x00", " ")
			if strings.Contains(cmd, "/kindle-legado/bin/") ||
				strings.Contains(cmd, "kindle-legado/start.sh") ||
				strings.Contains(cmd, "kindle-worker") {
				return true
			}
		}
	}
	return false
}

func platformTelemetry() SystemTelemetry {
	t := SystemTelemetry{
		BatteryLevel:     -1,
		Frontlight:       -1,
		FrontlightWarmth: -1,
		IP:               platformWlanIP(),
	}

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
	t.Hardware = rawModel

	if b, err := os.ReadFile("/etc/prettyversion.txt"); err == nil {
		fw := strings.TrimSpace(string(b))
		fw = strings.ReplaceAll(fw, "(~~otaVersion~~)", "")
		t.Firmware = strings.TrimSpace(fw)
	}

	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		t.Kernel = strings.TrimSpace(string(b))
	}

	if b, err := os.ReadFile("/sys/class/graphics/fb0/virtual_size"); err == nil {
		parts := strings.Split(strings.TrimSpace(string(b)), ",")
		if len(parts) == 2 {
			w, err1 := strconv.Atoi(parts[0])
			h, err2 := strconv.Atoi(parts[1])
			if err1 == nil && err2 == nil && w > 0 && h > 0 {
				if float64(h) > float64(w)*1.8 && h%2 == 0 {
					h = h / 2
				}
				t.Screen = strconv.Itoa(w) + "x" + strconv.Itoa(h)
			}
		}
	}

	serial := readKindleSerial()
	info := ResolveKindleModel(serial, rawModel, t.Screen)
	t.Model = info.Name
	t.ModelFamily = info.Family
	t.ModelCode = info.Code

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

func readWifiTelemetry(t *SystemTelemetry) {
	if out, err := exec.Command("iwgetid", "-r").Output(); err == nil {
		t.WifiSsid = strings.TrimSpace(string(out))
	}
	if t.WifiSsid == "" {
		if out, err := exec.Command("wpa_cli", "status").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if strings.HasPrefix(line, "ssid=") {
					t.WifiSsid = strings.TrimSpace(strings.TrimPrefix(line, "ssid="))
					break
				}
			}
		}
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

func platformWlanIP() string {
	if iface, err := net.InterfaceByName("wlan0"); err == nil {
		if addrs, err := iface.Addrs(); err == nil {
			for _, a := range addrs {
				if ipNet, ok := a.(*net.IPNet); ok {
					if v4 := ipNet.IP.To4(); v4 != nil && !v4.IsLoopback() {
						return v4.String()
					}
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

func platformShowQR(pngPath, urlStr string) {
	w, h := 1072, 1448
	if b, err := os.ReadFile("/sys/class/graphics/fb0/virtual_size"); err == nil {
		parts := strings.Split(strings.TrimSpace(string(b)), ",")
		if len(parts) == 2 {
			pw, e1 := strconv.Atoi(parts[0])
			ph, e2 := strconv.Atoi(parts[1])
			if e1 == nil && e2 == nil && pw > 0 && ph > 0 {
				if float64(ph) > float64(pw)*1.8 && ph%2 == 0 {
					ph = ph / 2
				}
				w, h = pw, ph
			}
		}
	}
	qrX := (w - 420) / 2
	qrY := (h - 520) / 2
	if qrX < 0 {
		qrX = 0
	}
	if qrY < 0 {
		qrY = 0
	}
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
	srcWorker := filepath.Join(root, "kindle-legado", "bin", arch, "kindle-worker")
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

	pendingBefore := len(listBooksInDir(inboxBooksDir, false))

	tmpWorker := "/tmp/legado-box-worker"
	if err := copyFile(srcWorker, tmpWorker, 0o700); err != nil {
		return ImportResult{AutoImported: false, FallbackReason: fallbackMsg, Detail: err.Error()}
	}
	defer os.Remove(tmpWorker)

	reqBytes, _ := json.Marshal(map[string]string{
		"op":    "import_local_books",
		"inbox": inboxDir,
	})
	reqBytes = append(reqBytes, '\n')

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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

	err := cmd.Run()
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
		}
	}
	return res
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
