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
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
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
	Firmware       string `json:"firmware,omitempty"`
	SerialTail     string `json:"serialTail,omitempty"`
	MdnsHost       string `json:"mdnsHost,omitempty"`
	RequirePin     bool   `json:"requirePin,omitempty"`
	LANProtocol    int    `json:"lanProtocol,omitempty"`
	WebDavRev      int64  `json:"webdavRev,omitempty"`
	ReadingRev     int64  `json:"readingRev,omitempty"`
	ShelfCount     int    `json:"shelfCount,omitempty"`
	TodaySec        int64  `json:"todaySec,omitempty"`
	TotalSec        int64  `json:"totalSec,omitempty"`
	RecentBookName  string `json:"recentBookName,omitempty"`
	BatteryLevel    int    `json:"batteryLevel"`
	BatteryCharging bool   `json:"batteryCharging,omitempty"`
}

type DiscoveredPeer struct {
	DeviceID       string `json:"deviceId"`
	DeviceAlias    string `json:"deviceAlias,omitempty"`
	DeviceName     string `json:"deviceName"`
	Model          string `json:"model,omitempty"`
	ModelCode      string `json:"modelCode,omitempty"`
	ModelFamily    string `json:"modelFamily,omitempty"`
	Firmware       string `json:"firmware,omitempty"`
	SerialTail     string `json:"serialTail,omitempty"`
	MdnsHost       string `json:"mdnsHost,omitempty"`
	IP             string `json:"ip"`
	Port           int    `json:"port"`
	Version        string `json:"version,omitempty"`
	LegadoVersion  string `json:"legadoVersion,omitempty"`
	LegadoRunning  bool   `json:"legadoRunning"`
	RequirePin     bool   `json:"requirePin,omitempty"`
	LANProtocol    int    `json:"lanProtocol,omitempty"`
	WebDavRev      int64  `json:"webdavRev,omitempty"`
	ReadingRev     int64  `json:"readingRev,omitempty"`
	ShelfCount     int    `json:"shelfCount,omitempty"`
	TodaySec        int64  `json:"todaySec,omitempty"`
	TotalSec        int64  `json:"totalSec,omitempty"`
	RecentBookName  string `json:"recentBookName,omitempty"`
	BatteryLevel    int    `json:"batteryLevel"`
	BatteryCharging bool   `json:"batteryCharging,omitempty"`
}

var (
	discoverLANPeersFn    = DiscoverLANPeers
	subnetScanTargetsFn   = collectSubnetScanTargets
	discoverSubnetPeersFn = DiscoverSubnetPeersTCP
	discoverAppUDPPeersFn = func(a *App, discoverPort int, timeout time.Duration) ([]DiscoveredPeer, error) {
		if a != nil && a.getDiscoveryConn() != nil {
			return a.discoverUDPViaListener(discoverPort, timeout)
		}
		selfID := ""
		if a != nil {
			selfID = a.getDeviceID()
		}
		return discoverLANPeersFn(discoverPort, selfID, timeout)
	}
)

type discoveredUDPReply struct {
	resp DiscoveryResponse
	ip   string
}

func (a *App) getDiscoverPort() int {
	if a != nil && a.discoverPort > 0 {
		return a.discoverPort
	}
	return 18950
}

func (a *App) setDiscoveryConn(pc net.PacketConn) {
	if a == nil {
		return
	}
	a.udpMu.Lock()
	a.udpConn = pc
	a.udpMu.Unlock()
}

func (a *App) clearDiscoveryConn(pc net.PacketConn) {
	if a == nil {
		return
	}
	a.udpMu.Lock()
	if a.udpConn == pc {
		a.udpConn = nil
	}
	a.udpMu.Unlock()
}

func (a *App) getDiscoveryConn() net.PacketConn {
	if a == nil {
		return nil
	}
	a.udpMu.Lock()
	pc := a.udpConn
	a.udpMu.Unlock()
	return pc
}

func (a *App) registerUDPWaiter(nonce string) chan discoveredUDPReply {
	ch := make(chan discoveredUDPReply, 32)
	a.udpMu.Lock()
	if a.udpWaiters == nil {
		a.udpWaiters = make(map[string]chan discoveredUDPReply)
	}
	a.udpWaiters[nonce] = ch
	a.udpMu.Unlock()
	return ch
}

func (a *App) unregisterUDPWaiter(nonce string) {
	a.udpMu.Lock()
	delete(a.udpWaiters, nonce)
	a.udpMu.Unlock()
}

func (a *App) dispatchUDPReply(resp DiscoveryResponse, ip string) {
	if a == nil {
		return
	}
	a.udpMu.Lock()
	defer a.udpMu.Unlock()
	msg := discoveredUDPReply{resp: resp, ip: ip}
	if resp.Nonce != "" {
		if ch, ok := a.udpWaiters[resp.Nonce]; ok {
			select {
			case ch <- msg:
			default:
			}
		}
		return
	}
	for _, ch := range a.udpWaiters {
		select {
		case ch <- msg:
		default:
		}
	}
}

func extractRemoteIP(remoteAddr net.Addr) string {
	if remoteAddr == nil {
		return ""
	}
	if udpAddr, ok := remoteAddr.(*net.UDPAddr); ok && udpAddr.IP != nil {
		return udpAddr.IP.String()
	}
	if host, _, err := net.SplitHostPort(remoteAddr.String()); err == nil {
		return host
	}
	return ""
}

func startDiscoveryListener(addr string, app *App) (net.PacketConn, error) {
	pc, err := net.ListenPacket("udp4", addr)
	if err != nil {
		return nil, err
	}
	return serveDiscoveryListener(pc, app), nil
}

func serveDiscoveryListener(pc net.PacketConn, app *App) net.PacketConn {
	app.setDiscoveryConn(pc)
	go func() {
		defer app.clearDiscoveryConn(pc)
		buf := make([]byte, 4096)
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
			if ok {
				resp := app.buildDiscoveryResponse(nonce)
				data, err := json.Marshal(resp)
				if err != nil {
					continue
				}
				if _, err := pc.WriteTo(data, remoteAddr); err != nil {
					log.Printf("discovery reply error to %v: %v", remoteAddr, err)
				}
				continue
			}
			if bytes.HasPrefix(payload, []byte("{")) {
				var resp DiscoveryResponse
				if err := json.Unmarshal(payload, &resp); err == nil && resp.Magic == DiscoverMagicResp {
					app.dispatchUDPReply(resp, extractRemoteIP(remoteAddr))
				}
			}
		}
	}()
	return pc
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
	st := a.snapshotPeerSummary(true)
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
		Firmware:       st.Firmware,
		SerialTail:     a.getSerialTail(),
		MdnsHost:       a.mdnsHostName(),
		RequirePin:     a.isPinRequired(),
		LANProtocol:    a.lanProtocol(),
		WebDavRev:      a.getWebDavRev(),
		ReadingRev:     a.getReadingRev(),
		ShelfCount:     st.ShelfCount,
		TodaySec:        st.ReadingTime.TodaySec,
		TotalSec:        st.ReadingTime.TotalSec,
		RecentBookName:  recentBookName,
		BatteryLevel:    st.BatteryLevel,
		BatteryCharging: strings.EqualFold(strings.TrimSpace(st.BatteryStatus), "charging"),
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

func addDiscoveryReplyPeer(peersByKey map[string]DiscoveredPeer, resp DiscoveryResponse, ipStr, nonce, selfDeviceID string, localIPs map[string]bool) {
	if resp.Magic != DiscoverMagicResp {
		return
	}
	if resp.Nonce != "" && resp.Nonce != nonce {
		return
	}
	if selfDeviceID != "" && resp.DeviceID == selfDeviceID {
		return
	}
	if ipStr == "" {
		return
	}
	if resp.DeviceID == "" && localIPs[ipStr] {
		return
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
		Firmware:       resp.Firmware,
		SerialTail:     resp.SerialTail,
		MdnsHost:       resp.MdnsHost,
		IP:             ipStr,
		Port:           port,
		Version:        resp.Version,
		LegadoVersion:  resp.LegadoVersion,
		LegadoRunning:  resp.LegadoRunning,
		RequirePin:     resp.RequirePin,
		LANProtocol:    resp.LANProtocol,
		WebDavRev:      resp.WebDavRev,
		ReadingRev:     resp.ReadingRev,
		ShelfCount:     resp.ShelfCount,
		TodaySec:        resp.TodaySec,
		TotalSec:        resp.TotalSec,
		RecentBookName:  resp.RecentBookName,
		BatteryLevel:    resp.BatteryLevel,
		BatteryCharging: resp.BatteryCharging,
	}
}

func sortedDiscoveredPeers(peersByKey map[string]DiscoveredPeer) []DiscoveredPeer {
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
	return out
}

func (a *App) discoverUDPViaTargets(targets []net.IP, localIPs map[string]bool, discoverPort int, timeout time.Duration) ([]DiscoveredPeer, error) {
	if discoverPort <= 0 {
		discoverPort = a.getDiscoverPort()
	}
	if timeout <= 0 {
		timeout = 1200 * time.Millisecond
	}
	pc := a.getDiscoveryConn()
	if pc == nil {
		selfID := ""
		if a != nil {
			selfID = a.getDeviceID()
		}
		return DiscoverLANPeers(discoverPort, selfID, timeout)
	}

	var nonceBuf [6]byte
	_, _ = rand.Read(nonceBuf[:])
	nonce := hex.EncodeToString(nonceBuf[:])
	probe := []byte(DiscoverMagicReq + " " + nonce)

	waiterCh := a.registerUDPWaiter(nonce)
	defer a.unregisterUDPWaiter(nonce)

	sendRound := func() {
		for _, ip := range targets {
			_, _ = pc.WriteTo(probe, &net.UDPAddr{IP: ip, Port: discoverPort})
		}
	}
	sendRound()

	secondTimer := time.NewTimer(350 * time.Millisecond)
	defer secondTimer.Stop()
	deadlineTimer := time.NewTimer(timeout)
	defer deadlineTimer.Stop()

	selfID := a.getDeviceID()
	shutCh := a.shutdownCh
	peersByKey := make(map[string]DiscoveredPeer)

	for {
		select {
		case msg := <-waiterCh:
			addDiscoveryReplyPeer(peersByKey, msg.resp, msg.ip, nonce, selfID, localIPs)
		case <-secondTimer.C:
			sendRound()
		case <-shutCh:
			return sortedDiscoveredPeers(peersByKey), nil
		case <-deadlineTimer.C:
			return sortedDiscoveredPeers(peersByKey), nil
		}
	}
}

func (a *App) discoverUDPViaListener(discoverPort int, timeout time.Duration) ([]DiscoveredPeer, error) {
	targets, localIPs := collectBroadcastIPs()
	return a.discoverUDPViaTargets(targets, localIPs, discoverPort, timeout)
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
		addDiscoveryReplyPeer(peersByKey, resp, extractRemoteIP(remoteAddr), nonce, selfDeviceID, localIPs)
	}

	return sortedDiscoveredPeers(peersByKey), nil
}

func isPrivateIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsLinkLocalMulticast() || v4.IsMulticast() || v4.IsUnspecified() {
		return false
	}
	return v4[0] == 10 ||
		(v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31) ||
		(v4[0] == 192 && v4[1] == 168)
}

func expandSubnetHosts(ipNet *net.IPNet, localIPs map[string]bool) []string {
	if ipNet == nil {
		return nil
	}
	v4 := ipNet.IP.To4()
	if v4 == nil {
		return nil
	}
	ones, bits := ipNet.Mask.Size()
	if bits != 32 || ones <= 0 || ones > 30 {
		return nil
	}
	base := uint32(v4[0])<<24 | uint32(v4[1])<<16 | uint32(v4[2])<<8 | uint32(v4[3])
	var netAddr, bcastAddr uint32
	if ones < 24 {
		netAddr = base & 0xFFFFFF00
		bcastAddr = netAddr | 0xFF
	} else {
		maskVal := uint32(ipNet.Mask[0])<<24 | uint32(ipNet.Mask[1])<<16 | uint32(ipNet.Mask[2])<<8 | uint32(ipNet.Mask[3])
		netAddr = base & maskVal
		bcastAddr = netAddr | ^maskVal
	}
	var out []string
	for addr := netAddr + 1; addr < bcastAddr; addr++ {
		ipStr := net.IPv4(byte(addr>>24), byte(addr>>16), byte(addr>>8), byte(addr)).String()
		if localIPs[ipStr] {
			continue
		}
		out = append(out, ipStr)
	}
	return out
}

func parseARPNeighbors(raw []byte, localIPs map[string]bool, preferIface string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || strings.EqualFold(fields[0], "IP") {
			continue
		}
		if preferIface != "" && fields[5] != preferIface {
			continue
		}
		flags := strings.ToLower(fields[2])
		if flags == "0x0" || flags == "0" {
			continue
		}
		mac := strings.ToLower(fields[3])
		if mac == "" || mac == "00:00:00:00:00:00" {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil || !isPrivateIPv4(ip) {
			continue
		}
		ipStr := ip.To4().String()
		if localIPs[ipStr] || seen[ipStr] {
			continue
		}
		seen[ipStr] = true
		out = append(out, ipStr)
	}
	return out
}

func collectSubnetScanTargets() []string {
	targets, _ := collectSubnetTargetsWithNeighbors()
	return targets
}

// The first n entries are current ARP neighbors, ahead of unconfirmed hosts.
func collectSubnetTargetsWithNeighbors() ([]string, int) {
	const maxSubnetScanTargets = 512

	localIPs := make(map[string]bool)
	var wlanNets []*net.IPNet
	var allNets []*net.IPNet

	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagPointToPoint != 0 {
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
				if !isPrivateIPv4(v4) {
					continue
				}
				cp := &net.IPNet{IP: append(net.IP(nil), v4...), Mask: append(net.IPMask(nil), ipNet.Mask...)}
				if iface.Name == "wlan0" {
					wlanNets = append(wlanNets, cp)
				}
				allNets = append(allNets, cp)
			}
		}
	}

	targetNets := allNets
	preferIface := ""
	if len(wlanNets) > 0 {
		targetNets = wlanNets
		preferIface = "wlan0"
	}

	seen := make(map[string]bool)
	var targets []string
	appendUnique := func(ips []string) {
		for _, ip := range ips {
			if len(targets) >= maxSubnetScanTargets {
				return
			}
			if !seen[ip] {
				seen[ip] = true
				targets = append(targets, ip)
			}
		}
	}

	if rawARP, err := os.ReadFile("/proc/net/arp"); err == nil {
		appendUnique(parseARPNeighbors(rawARP, localIPs, preferIface))
	}
	neighbors := len(targets)
	for _, ipNet := range targetNets {
		appendUnique(expandSubnetHosts(ipNet, localIPs))
		if len(targets) >= maxSubnetScanTargets {
			break
		}
	}
	return targets, neighbors
}

// DiscoverSubnetPeersTCP scans ARP neighbors and local /24 subnet hosts over unicast TCP
// when routers block or drop UDP broadcast packets.
func DiscoverSubnetPeersTCP(ctx context.Context, port int, selfDeviceID string) ([]DiscoveredPeer, error) {
	if port <= 0 {
		port = 9527
	}
	targets := subnetScanTargetsFn()
	if len(targets) == 0 {
		return nil, nil
	}

	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 300 * time.Millisecond,
		}).DialContext,
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()

	// Within an active sync, a new IP has no saved hint for the slow-peer
	// retry. Allow its info response the manual probe budget in this pass.
	timeout := time.Second
	if movesFor(ctx) != nil {
		timeout = manualProbeTimeout
	}
	httpClient := &http.Client{
		Timeout: timeout, Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	tcpDialer := &net.Dialer{
		Timeout: 280 * time.Millisecond,
	}

	workers := 48
	if len(targets) < workers {
		workers = len(targets)
	}

	jobs := make(chan string, len(targets))
	for _, ip := range targets {
		jobs <- ip
	}
	close(jobs)

	var (
		mu        sync.Mutex
		peersByID = make(map[string]DiscoveredPeer)
		wg        sync.WaitGroup
	)
	portStr := strconv.Itoa(port)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				if ctx.Err() != nil {
					return
				}
				conn, err := tcpDialer.DialContext(ctx, "tcp4", net.JoinHostPort(ip, portStr))
				if err != nil {
					continue
				}
				_ = conn.Close()
				probed, err := probePeerInfoWithClient(ctx, httpClient, ip, port)
				if err != nil || probed.DeviceID == "" || (selfDeviceID != "" && probed.DeviceID == selfDeviceID) {
					continue
				}
				mu.Lock()
				peersByID[probed.DeviceID] = probed
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	return sortedDiscoveredPeers(peersByID), nil
}

func probePeerInfoWithClient(ctx context.Context, client *http.Client, ip string, port int) (DiscoveredPeer, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return DiscoveredPeer{}, fmt.Errorf("缺少设备 IP")
	}
	if port <= 0 {
		port = 9527
	}
	if client == nil {
		client = &http.Client{Timeout: 1500 * time.Millisecond}
	}
	u := fmt.Sprintf("http://%s/api/sync/info", net.JoinHostPort(ip, strconv.Itoa(port)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return DiscoveredPeer{}, err
	}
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

// probePeerInfo fetches lightweight node metadata over HTTP for routers blocking UDP broadcast.
func probePeerInfo(ctx context.Context, ip string, port int) (DiscoveredPeer, error) {
	client := &http.Client{Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return probePeerInfoWithClient(ctx, client, ip, port)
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
