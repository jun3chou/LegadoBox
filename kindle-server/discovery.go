package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	DiscoverMagicReq  = "KINDLE_DROP_DISCOVER"
	DiscoverMagicResp = "KINDLE_DROP_HERE"
)

type discoverRequest struct {
	Magic string `json:"magic"`
	Nonce string `json:"nonce,omitempty"`
}

type DiscoveryResponse struct {
	Magic            string `json:"magic"`
	Version          string `json:"version"`
	DeviceName       string `json:"deviceName"`
	Port             int    `json:"port"`
	LegadoVersion    string `json:"legadoVersion"`
	LegadoRunning    bool   `json:"legadoRunning"`
	FreeBytes        uint64 `json:"freeBytes"`
	TotalBytes       uint64 `json:"totalBytes"`
	Mode             string `json:"mode"`
	IdleTimeoutSec   int64  `json:"idleTimeoutSec"`
	IdleRemainingSec int64  `json:"idleRemainingSec"`
	Nonce            string `json:"nonce,omitempty"`

	DeviceID       string `json:"deviceId,omitempty"`
	DeviceAlias    string `json:"deviceAlias,omitempty"`
	Model          string `json:"model,omitempty"`
	ModelCode      string `json:"modelCode,omitempty"`
	ModelFamily    string `json:"modelFamily,omitempty"`
	SerialTail     string `json:"serialTail,omitempty"`
	RequirePin     bool   `json:"requirePin,omitempty"`
	WebDavRev      int64  `json:"webdavRev,omitempty"`
	ReadingRev     int64  `json:"readingRev,omitempty"`
	ShelfCount     int    `json:"shelfCount,omitempty"`
	TodaySec       int64  `json:"todaySec,omitempty"`
	TotalSec       int64  `json:"totalSec,omitempty"`
	RecentBookName string `json:"recentBookName,omitempty"`
}

type DiscoveredPeer struct {
	DeviceID       string `json:"deviceId"`
	DeviceAlias    string `json:"deviceAlias,omitempty"`
	DeviceName     string `json:"deviceName"`
	Model          string `json:"model,omitempty"`
	ModelCode      string `json:"modelCode,omitempty"`
	ModelFamily    string `json:"modelFamily,omitempty"`
	SerialTail     string `json:"serialTail,omitempty"`
	IP             string `json:"ip"`
	Port           int    `json:"port"`
	Version        string `json:"version,omitempty"`
	LegadoVersion  string `json:"legadoVersion,omitempty"`
	LegadoRunning  bool   `json:"legadoRunning"`
	RequirePin     bool   `json:"requirePin,omitempty"`
	WebDavRev      int64  `json:"webdavRev,omitempty"`
	ReadingRev     int64  `json:"readingRev,omitempty"`
	ShelfCount     int    `json:"shelfCount,omitempty"`
	TodaySec       int64  `json:"todaySec,omitempty"`
	TotalSec       int64  `json:"totalSec,omitempty"`
	RecentBookName string `json:"recentBookName,omitempty"`
}

var discoverLANPeersFn = DiscoverLANPeers

func startDiscoveryListener(addr string, app *App) (net.PacketConn, error) {
	pc, err := net.ListenPacket("udp4", addr)
	if err != nil {
		return nil, err
	}
	go func() {
		buf := make([]byte, 2048)
		for {
			n, remoteAddr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			payload := bytes.TrimSpace(buf[:n])
			if len(payload) == 0 {
				continue
			}
			nonce, ok := parseDiscoverProbe(payload)
			if !ok {
				continue
			}
			resp := app.buildDiscoveryResponse(nonce)
			data, err := json.Marshal(resp)
			if err != nil {
				continue
			}
			if _, err := pc.WriteTo(data, remoteAddr); err != nil {
				log.Printf("discovery reply error to %v: %v", remoteAddr, err)
			}
		}
	}()
	return pc, nil
}

func parseDiscoverProbe(payload []byte) (string, bool) {
	s := strings.TrimSpace(string(payload))
	if strings.HasPrefix(s, DiscoverMagicReq) {
		rest := strings.TrimSpace(strings.TrimPrefix(s, DiscoverMagicReq))
		return rest, true
	}
	if strings.HasPrefix(s, "{") {
		var req discoverRequest
		if err := json.Unmarshal(payload, &req); err == nil && req.Magic == DiscoverMagicReq {
			return req.Nonce, true
		}
	}
	return "", false
}

func (a *App) buildDiscoveryResponse(nonce string) DiscoveryResponse {
	st := a.snapshotStatus()
	var recentBookName string
	if st.RecentBook != nil {
		recentBookName = st.RecentBook.Name
	}
	return DiscoveryResponse{
		Magic:            DiscoverMagicResp,
		Version:          AppVersion,
		DeviceName:       a.displayDeviceName(),
		Port:             st.Port,
		LegadoVersion:    st.LegadoVersion,
		LegadoRunning:    st.LegadoRunning,
		FreeBytes:        st.FreeBytes,
		TotalBytes:       st.TotalBytes,
		Mode:             st.Mode,
		IdleTimeoutSec:   st.IdleTimeoutSec,
		IdleRemainingSec: st.IdleRemainingSec,
		Nonce:            nonce,

		DeviceID:       a.getDeviceID(),
		DeviceAlias:    a.getDeviceAlias(),
		Model:          st.Model,
		ModelCode:      st.ModelCode,
		ModelFamily:    st.ModelFamily,
		SerialTail:     a.getSerialTail(),
		RequirePin:     a.isPinRequired(),
		WebDavRev:      a.getWebDavRev(),
		ReadingRev:     a.getReadingRev(),
		ShelfCount:     st.ShelfCount,
		TodaySec:       st.ReadingTime.TodaySec,
		TotalSec:       st.ReadingTime.TotalSec,
		RecentBookName: recentBookName,
	}
}

func collectBroadcastIPs() ([]net.IP, map[string]bool) {
	localIPs := make(map[string]bool)
	seen := make(map[string]bool)
	var targets []net.IP

	addTarget := func(ip net.IP) {
		if ip == nil {
			return
		}
		v4 := ip.To4()
		if v4 == nil {
			return
		}
		s := v4.String()
		if !seen[s] {
			seen[s] = true
			targets = append(targets, v4)
		}
	}

	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				ipNet, ok := addr.(*net.IPNet)
				if !ok {
					continue
				}
				v4 := ipNet.IP.To4()
				if v4 == nil || v4.IsLoopback() {
					continue
				}
				localIPs[v4.String()] = true
				mask := ipNet.Mask
				if len(mask) == net.IPv4len {
					bcast := make(net.IP, net.IPv4len)
					for i := 0; i < net.IPv4len; i++ {
						bcast[i] = v4[i] | ^mask[i]
					}
					addTarget(bcast)
				}
			}
		}
	}
	addTarget(net.IPv4bcast)
	return targets, localIPs
}

// DiscoverLANPeers broadcasts UDP discovery probes across local IPv4 subnets to locate other LegadoBox devices.
func DiscoverLANPeers(discoverPort int, selfDeviceID string, timeout time.Duration) ([]DiscoveredPeer, error) {
	if discoverPort <= 0 {
		discoverPort = 18950
	}
	if timeout <= 0 {
		timeout = 1200 * time.Millisecond
	}

	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, err
	}
	defer pc.Close()

	var nonceBuf [6]byte
	_, _ = rand.Read(nonceBuf[:])
	nonce := hex.EncodeToString(nonceBuf[:])
	probe := []byte(DiscoverMagicReq + " " + nonce)

	bcastIPs, localIPs := collectBroadcastIPs()
	sendRound := func() {
		for _, ip := range bcastIPs {
			_, _ = pc.WriteTo(probe, &net.UDPAddr{IP: ip, Port: discoverPort})
		}
	}
	sendRound()

	deadline := time.Now().Add(timeout)
	secondSent := false
	secondAt := time.Now().Add(350 * time.Millisecond)

	peersByKey := make(map[string]DiscoveredPeer)
	buf := make([]byte, 8192)

	for {
		now := time.Now()
		if !secondSent && !now.Before(secondAt) {
			sendRound()
			secondSent = true
		}
		if !now.Before(deadline) {
			break
		}
		stepDeadline := deadline
		if !secondSent && secondAt.Before(stepDeadline) {
			stepDeadline = secondAt
		}
		_ = pc.SetReadDeadline(stepDeadline)

		n, remoteAddr, err := pc.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			break
		}

		var resp DiscoveryResponse
		if err := json.Unmarshal(bytes.TrimSpace(buf[:n]), &resp); err != nil {
			continue
		}
		if resp.Magic != DiscoverMagicResp {
			continue
		}
		if resp.Nonce != "" && resp.Nonce != nonce {
			continue
		}
		if selfDeviceID != "" && resp.DeviceID == selfDeviceID {
			continue
		}

		ipStr := ""
		if udpAddr, ok := remoteAddr.(*net.UDPAddr); ok && udpAddr.IP != nil {
			ipStr = udpAddr.IP.String()
		} else {
			host, _, splitErr := net.SplitHostPort(remoteAddr.String())
			if splitErr == nil {
				ipStr = host
			}
		}
		if ipStr == "" {
			continue
		}
		if resp.DeviceID == "" && localIPs[ipStr] {
			continue
		}

		port := resp.Port
		if port <= 0 {
			port = 9527
		}
		key := resp.DeviceID
		if key == "" {
			key = fmt.Sprintf("%s:%d", ipStr, port)
		}
		peersByKey[key] = DiscoveredPeer{
			DeviceID:       key,
			DeviceAlias:    resp.DeviceAlias,
			DeviceName:     resp.DeviceName,
			Model:          resp.Model,
			ModelCode:      resp.ModelCode,
			ModelFamily:    resp.ModelFamily,
			SerialTail:     resp.SerialTail,
			IP:             ipStr,
			Port:           port,
			Version:        resp.Version,
			LegadoVersion:  resp.LegadoVersion,
			LegadoRunning:  resp.LegadoRunning,
			RequirePin:     resp.RequirePin,
			WebDavRev:      resp.WebDavRev,
			ReadingRev:     resp.ReadingRev,
			ShelfCount:     resp.ShelfCount,
			TodaySec:       resp.TodaySec,
			TotalSec:       resp.TotalSec,
			RecentBookName: resp.RecentBookName,
		}
	}

	out := make([]DiscoveredPeer, 0, len(peersByKey))
	for _, p := range peersByKey {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeviceName != out[j].DeviceName {
			return out[i].DeviceName < out[j].DeviceName
		}
		return out[i].IP < out[j].IP
	})
	return out, nil
}

// probePeerInfo fetches lightweight node metadata over HTTP for routers blocking UDP broadcast.
func probePeerInfo(ctx context.Context, ip string, port int) (DiscoveredPeer, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return DiscoveredPeer{}, fmt.Errorf("缺少设备 IP")
	}
	if port <= 0 {
		port = 9527
	}
	u := fmt.Sprintf("http://%s/api/sync/info", net.JoinHostPort(ip, fmt.Sprintf("%d", port)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return DiscoveredPeer{}, err
	}
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return DiscoveredPeer{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return DiscoveredPeer{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return DiscoveredPeer{}, err
	}
	var info DiscoveredPeer
	if err := json.Unmarshal(body, &info); err != nil {
		return DiscoveredPeer{}, err
	}
	if info.DeviceID == "" {
		return DiscoveredPeer{}, fmt.Errorf("无效的节点响应")
	}
	info.IP = ip
	info.Port = port
	return info, nil
}

func formatBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
