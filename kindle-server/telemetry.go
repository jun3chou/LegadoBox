package main

import (
	"net"
	"net/url"
	"strings"
)

type SystemTelemetry struct {
	Model            string  `json:"model"`
	ModelFamily      string  `json:"modelFamily"`
	ModelCode        string  `json:"modelCode,omitempty"`
	Hardware         string  `json:"hardware,omitempty"`
	Firmware         string  `json:"firmware"`
	Kernel           string  `json:"kernel"`
	Screen           string  `json:"screen"`
	UptimeSec        int64   `json:"uptimeSec"`
	LoadAvg          string  `json:"loadAvg"`
	MemTotalBytes    uint64  `json:"memTotalBytes"`
	MemAvailBytes    uint64  `json:"memAvailBytes"`
	BatteryLevel     int     `json:"batteryLevel"`
	BatteryStatus    string  `json:"batteryStatus"`
	BatteryTempC     float64 `json:"batteryTempC"`
	BatteryVoltageMv int     `json:"batteryVoltageMv"`
	Frontlight       int     `json:"frontlight"`
	FrontlightWarmth int     `json:"frontlightWarmth"`
	WifiSsid         string  `json:"wifiSsid"`
	WifiSignalDbm    int     `json:"wifiSignalDbm"`
	WifiQuality      int     `json:"wifiQuality"`
	IP               string  `json:"ip"`
	MdnsHost         string  `json:"mdnsHost,omitempty"`
}

func parseWlanRunIP(raw []byte) string {
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "ip=") {
			continue
		}
		cand := strings.TrimSpace(strings.TrimPrefix(trimmed, "ip="))
		if v4 := net.ParseIP(cand).To4(); v4 != nil && !v4.IsLoopback() {
			return v4.String()
		}
	}
	return ""
}

func pickPreferredWlanIP(wlanAddrs []string, runFileIP, ipAddrOut, routeOut string) string {
	addrs := make([]string, 0, len(wlanAddrs))
	bound := make(map[string]bool, len(wlanAddrs))
	for _, raw := range wlanAddrs {
		if v4 := net.ParseIP(strings.TrimSpace(raw)).To4(); v4 != nil && !v4.IsLoopback() {
			s := v4.String()
			if !bound[s] {
				bound[s] = true
				addrs = append(addrs, s)
			}
		}
	}
	if len(addrs) == 0 {
		return ""
	}
	if len(addrs) == 1 {
		return addrs[0]
	}

	if v4 := net.ParseIP(strings.TrimSpace(runFileIP)).To4(); v4 != nil && bound[v4.String()] {
		return v4.String()
	}

	type addrMeta struct {
		ip        string
		label     string
		isDynamic bool
	}
	var parsed []addrMeta
	for _, line := range strings.Split(ipAddrOut, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "inet" {
			continue
		}
		ipStr := fields[1]
		if idx := strings.IndexByte(ipStr, '/'); idx >= 0 {
			ipStr = ipStr[:idx]
		}
		v4 := net.ParseIP(ipStr).To4()
		if v4 == nil || !bound[v4.String()] {
			continue
		}
		isDyn := false
		for _, f := range fields[2:] {
			if f == "dynamic" {
				isDyn = true
				break
			}
		}
		parsed = append(parsed, addrMeta{
			ip:        v4.String(),
			label:     fields[len(fields)-1],
			isDynamic: isDyn,
		})
	}

	var routeSrc string
	for _, line := range strings.Split(routeOut, "\n") {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "src" {
				if v4 := net.ParseIP(fields[i+1]).To4(); v4 != nil && bound[v4.String()] {
					routeSrc = v4.String()
					break
				}
			}
		}
		if routeSrc != "" {
			break
		}
	}

	for _, e := range parsed {
		if e.isDynamic {
			return e.ip
		}
	}
	if routeSrc != "" {
		for _, e := range parsed {
			if e.ip == routeSrc && e.label == "wlan0" {
				return e.ip
			}
		}
	}
	for _, e := range parsed {
		if e.label == "wlan0" {
			return e.ip
		}
	}
	if routeSrc != "" && bound[routeSrc] {
		return routeSrc
	}
	return addrs[0]
}

func isUsableLANIPv4(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	ip := net.ParseIP(s).To4()
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return "", false
	}
	return ip.String(), true
}

func isUnresolvedQRURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0.0.0.0" {
		return true
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	return host == "" || host == "0.0.0.0" || host == "127.0.0.1" || host == "localhost"
}

func preferNonLinkLocalIPv4(cands []string) string {
	var linkLocal string
	for _, cand := range cands {
		s, ok := isUsableLANIPv4(cand)
		if !ok {
			continue
		}
		if ip := net.ParseIP(s).To4(); ip != nil && !ip.IsLinkLocalUnicast() {
			return s
		}
		if linkLocal == "" {
			linkLocal = s
		}
	}
	return linkLocal
}

func parseIfconfigIPv4(out string) string {
	var cands []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if !strings.EqualFold(fields[i], "inet") {
				continue
			}
			tok := fields[i+1]
			if len(tok) >= 5 && strings.EqualFold(tok[:5], "addr:") {
				tok = tok[5:]
			}
			if idx := strings.IndexByte(tok, '/'); idx >= 0 {
				tok = tok[:idx]
			}
			tok = strings.TrimRight(tok, ",;")
			if s, ok := isUsableLANIPv4(tok); ok {
				cands = append(cands, s)
			}
		}
	}
	return preferNonLinkLocalIPv4(cands)
}

func parseIPAddrIPv4(out string) string {
	var cands []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "inet" {
			continue
		}
		tok := fields[1]
		if idx := strings.IndexByte(tok, '/'); idx >= 0 {
			tok = tok[:idx]
		}
		if s, ok := isUsableLANIPv4(tok); ok {
			cands = append(cands, s)
		}
	}
	return preferNonLinkLocalIPv4(cands)
}

func parseWpaCliIPv4(out string) string {
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "ip_address=") {
			continue
		}
		if s, ok := isUsableLANIPv4(strings.TrimPrefix(trimmed, "ip_address=")); ok {
			return s
		}
	}
	return ""
}
