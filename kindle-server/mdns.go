package main

import (
	"encoding/binary"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	mdnsMulticastIPv4 = "224.0.0.251"
	mdnsPort          = 5353
	mdnsServiceType   = "_legadobox._tcp.local"
	mdnsMetaService   = "_services._dns-sd._udp.local"

	dnsTypeA   uint16 = 1
	dnsTypePTR uint16 = 12
	dnsTypeTXT uint16 = 16
	dnsTypeSRV uint16 = 33
	dnsTypeANY uint16 = 255

	dnsClassIN         uint16 = 1
	dnsClassCacheFlush uint16 = 0x8001
	mdnsDefaultTTL     uint32 = 120
)

func cleanLowerAlnum(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// formatMdnsHost returns a stable lowercase .local hostname for the Kindle device.
func formatMdnsHost(serialTail, deviceID string) string {
	tail := cleanLowerAlnum(serialTail)
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	if tail == "" {
		id := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(deviceID)), "kl-")
		idClean := cleanLowerAlnum(id)
		if len(idClean) > 4 {
			tail = idClean[len(idClean)-4:]
		} else {
			tail = idClean
		}
	}
	if tail == "" {
		return "legadobox.local"
	}
	return "legado-" + tail + ".local"
}

func (a *App) mdnsHostName() string {
	if a == nil {
		return "legadobox.local"
	}
	return formatMdnsHost(a.getSerialTail(), a.getDeviceID())
}

func (a *App) mdnsInstanceFQDN() string {
	host := a.mdnsHostName()
	label := strings.TrimSuffix(host, ".local")
	if label == "" {
		label = "legadobox"
	}
	return label + "." + mdnsServiceType
}

type mdnsQuestion struct {
	Name        string
	Type        uint16
	Class       uint16
	UnicastResp bool
}

type mdnsRecord struct {
	Name       string
	Type       uint16
	Class      uint16
	TTL        uint32
	RData      []byte
	Additional bool
}

type mdnsServiceInfo struct {
	HostFQDN     string
	InstanceFQDN string
	IPv4         net.IP
	Port         int
	DeviceID     string
	ModelCode    string
	Version      string
	RequirePin   bool
}

func (a *App) currentMDNSInfo() mdnsServiceInfo {
	ipStr := strings.TrimSpace(platformWlanIP())
	ip := net.ParseIP(ipStr).To4()
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		ip = firstPrivateLocalIPv4()
	}
	port := 9527
	if a != nil && a.port > 0 {
		port = a.port
	}
	return mdnsServiceInfo{
		HostFQDN:     a.mdnsHostName(),
		InstanceFQDN: a.mdnsInstanceFQDN(),
		IPv4:         ip,
		Port:         port,
		DeviceID:     a.getDeviceID(),
		ModelCode:    platformStaticModelCode(),
		Version:      AppVersion,
		RequirePin:   a.isPinRequired(),
	}
}

func firstPrivateLocalIPv4() net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var fallback net.IP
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
			if v4 == nil || v4.IsLoopback() || v4.IsUnspecified() || v4.IsLinkLocalUnicast() {
				continue
			}
			if isPrivateIPv4(v4) {
				if iface.Name == "wlan0" || iface.Name == "en0" {
					return v4
				}
				if fallback == nil {
					fallback = v4
				}
			} else if fallback == nil {
				fallback = v4
			}
		}
	}
	return fallback
}

func decodeDNSName(msg []byte, offset int) (string, int, bool) {
	if offset < 0 || offset >= len(msg) {
		return "", offset, false
	}
	var labels []string
	cur := offset
	nextOffset := -1
	jumped := false
	jumps := 0

	for {
		if cur >= len(msg) {
			return "", offset, false
		}
		l := int(msg[cur])
		if l == 0 {
			if !jumped {
				nextOffset = cur + 1
			}
			break
		}
		if l&0xC0 == 0xC0 {
			if cur+1 >= len(msg) {
				return "", offset, false
			}
			ptr := int(binary.BigEndian.Uint16(msg[cur:cur+2]) & 0x3FFF)
			if ptr >= len(msg) {
				return "", offset, false
			}
			if !jumped {
				nextOffset = cur + 2
				jumped = true
			}
			jumps++
			if jumps > 16 {
				return "", offset, false
			}
			cur = ptr
			continue
		}
		if l&0xC0 != 0 || l > 63 {
			return "", offset, false
		}
		cur++
		if cur+l > len(msg) {
			return "", offset, false
		}
		labels = append(labels, strings.ToLower(string(msg[cur:cur+l])))
		cur += l
	}
	if nextOffset < 0 {
		nextOffset = cur + 1
	}
	return strings.Join(labels, "."), nextOffset, true
}

func encodeDNSName(name string) []byte {
	trimmed := strings.Trim(strings.TrimSpace(name), ".")
	if trimmed == "" {
		return []byte{0}
	}
	parts := strings.Split(trimmed, ".")
	out := make([]byte, 0, len(trimmed)+2)
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		if len(p) > 63 {
			p = p[:63]
		}
		out = append(out, byte(len(p)))
		out = append(out, p...)
	}
	out = append(out, 0)
	return out
}

func parseMDNSQuery(pkt []byte) (uint16, []mdnsQuestion, bool) {
	if len(pkt) < 12 {
		return 0, nil, false
	}
	id := binary.BigEndian.Uint16(pkt[0:2])
	flags := binary.BigEndian.Uint16(pkt[2:4])
	if flags&0x8000 != 0 {
		// Response packet, ignore.
		return 0, nil, false
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	if qdCount <= 0 || qdCount > 32 {
		return 0, nil, false
	}
	offset := 12
	questions := make([]mdnsQuestion, 0, qdCount)
	for i := 0; i < qdCount; i++ {
		name, next, ok := decodeDNSName(pkt, offset)
		if !ok || next+4 > len(pkt) {
			return 0, nil, false
		}
		qtype := binary.BigEndian.Uint16(pkt[next : next+2])
		qclassRaw := binary.BigEndian.Uint16(pkt[next+2 : next+4])
		offset = next + 4
		questions = append(questions, mdnsQuestion{
			Name:        strings.ToLower(strings.TrimSuffix(name, ".")),
			Type:        qtype,
			Class:       qclassRaw & 0x7FFF,
			UnicastResp: (qclassRaw & 0x8000) != 0,
		})
	}
	return id, questions, len(questions) > 0
}

func encodeTXTRData(kvPairs []string) []byte {
	var out []byte
	for _, s := range kvPairs {
		if len(s) > 255 {
			s = s[:255]
		}
		out = append(out, byte(len(s)))
		out = append(out, s...)
	}
	if len(out) == 0 {
		return []byte{0}
	}
	return out
}

func encodeSRVRData(port int, target string) []byte {
	nameBytes := encodeDNSName(target)
	out := make([]byte, 6+len(nameBytes))
	binary.BigEndian.PutUint16(out[0:2], 0)
	binary.BigEndian.PutUint16(out[2:4], 0)
	binary.BigEndian.PutUint16(out[4:6], uint16(port))
	copy(out[6:], nameBytes)
	return out
}

func questionsMatchMDNS(questions []mdnsQuestion, hostFQDN, instanceFQDN string) bool {
	hostLower := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostFQDN), "."))
	instLower := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(instanceFQDN), "."))
	for _, q := range questions {
		if q.Class != dnsClassIN && q.Class != dnsTypeANY {
			continue
		}
		switch q.Name {
		case hostLower:
			if hostLower != "" && (q.Type == dnsTypeA || q.Type == dnsTypeANY) {
				return true
			}
		case mdnsMetaService:
			if q.Type == dnsTypePTR || q.Type == dnsTypeANY {
				return true
			}
		case mdnsServiceType:
			if q.Type == dnsTypePTR || q.Type == dnsTypeANY {
				return true
			}
		case instLower:
			if instLower != "" && (q.Type == dnsTypeSRV || q.Type == dnsTypeTXT || q.Type == dnsTypeANY) {
				return true
			}
		}
	}
	return false
}

func buildMDNSAnswers(questions []mdnsQuestion, info mdnsServiceInfo, ttl uint32) ([]mdnsRecord, bool) {
	hostLower := strings.ToLower(strings.TrimSuffix(info.HostFQDN, "."))
	instLower := strings.ToLower(strings.TrimSuffix(info.InstanceFQDN, "."))
	if hostLower == "" || info.IPv4 == nil {
		return nil, false
	}

	txtPairs := []string{"ver=" + info.Version}
	if info.DeviceID != "" {
		txtPairs = append(txtPairs, "id="+info.DeviceID)
	}
	if info.ModelCode != "" {
		txtPairs = append(txtPairs, "model="+info.ModelCode)
	}
	if info.RequirePin {
		txtPairs = append(txtPairs, "pin=1")
	} else {
		txtPairs = append(txtPairs, "pin=0")
	}

	makeA := func(additional bool) mdnsRecord {
		v4 := info.IPv4.To4()
		return mdnsRecord{
			Name:       hostLower,
			Type:       dnsTypeA,
			Class:      dnsClassCacheFlush,
			TTL:        ttl,
			RData:      append([]byte(nil), v4...),
			Additional: additional,
		}
	}
	makeSRV := func(additional bool) mdnsRecord {
		return mdnsRecord{
			Name:       instLower,
			Type:       dnsTypeSRV,
			Class:      dnsClassCacheFlush,
			TTL:        ttl,
			RData:      encodeSRVRData(info.Port, hostLower),
			Additional: additional,
		}
	}
	makeTXT := func(additional bool) mdnsRecord {
		return mdnsRecord{
			Name:       instLower,
			Type:       dnsTypeTXT,
			Class:      dnsClassCacheFlush,
			TTL:        ttl,
			RData:      encodeTXTRData(txtPairs),
			Additional: additional,
		}
	}
	makePTR := func(owner, target string) mdnsRecord {
		return mdnsRecord{
			Name:  owner,
			Type:  dnsTypePTR,
			Class: dnsClassIN,
			TTL:   ttl,
			RData: encodeDNSName(target),
		}
	}

	var recs []mdnsRecord
	seen := make(map[string]int)
	addRec := func(r mdnsRecord) {
		key := string(rune(r.Type)) + "|" + r.Name + "|" + string(r.RData)
		if idx, ok := seen[key]; ok {
			if !r.Additional && recs[idx].Additional {
				recs[idx].Additional = false
			}
			return
		}
		seen[key] = len(recs)
		recs = append(recs, r)
	}

	wantUnicast := false
	for _, q := range questions {
		if q.Class != dnsClassIN && q.Class != dnsTypeANY {
			continue
		}
		switch q.Name {
		case hostLower:
			if q.Type == dnsTypeA || q.Type == dnsTypeANY {
				addRec(makeA(false))
				if q.UnicastResp {
					wantUnicast = true
				}
			}
		case mdnsMetaService:
			if q.Type == dnsTypePTR || q.Type == dnsTypeANY {
				addRec(makePTR(mdnsMetaService, mdnsServiceType))
				if q.UnicastResp {
					wantUnicast = true
				}
			}
		case mdnsServiceType:
			if q.Type == dnsTypePTR || q.Type == dnsTypeANY {
				addRec(makePTR(mdnsServiceType, instLower))
				addRec(makeSRV(true))
				addRec(makeTXT(true))
				addRec(makeA(true))
				if q.UnicastResp {
					wantUnicast = true
				}
			}
		case instLower:
			matched := false
			if q.Type == dnsTypeSRV || q.Type == dnsTypeANY {
				addRec(makeSRV(false))
				addRec(makeA(true))
				matched = true
			}
			if q.Type == dnsTypeTXT || q.Type == dnsTypeANY {
				addRec(makeTXT(false))
				matched = true
			}
			if matched && q.UnicastResp {
				wantUnicast = true
			}
		}
	}

	return recs, wantUnicast
}

func encodeMDNSResponse(txID uint16, recs []mdnsRecord) []byte {
	var answers, additionals []mdnsRecord
	for _, r := range recs {
		if r.Additional {
			additionals = append(additionals, r)
		} else {
			answers = append(answers, r)
		}
	}
	buf := make([]byte, 12, 512)
	binary.BigEndian.PutUint16(buf[0:2], txID)
	binary.BigEndian.PutUint16(buf[2:4], 0x8400) // QR=1, AA=1
	binary.BigEndian.PutUint16(buf[4:6], 0)
	binary.BigEndian.PutUint16(buf[6:8], uint16(len(answers)))
	binary.BigEndian.PutUint16(buf[8:10], 0)
	binary.BigEndian.PutUint16(buf[10:12], uint16(len(additionals)))

	appendRR := func(r mdnsRecord) {
		buf = append(buf, encodeDNSName(r.Name)...)
		var meta [10]byte
		binary.BigEndian.PutUint16(meta[0:2], r.Type)
		binary.BigEndian.PutUint16(meta[2:4], r.Class)
		binary.BigEndian.PutUint32(meta[4:8], r.TTL)
		binary.BigEndian.PutUint16(meta[8:10], uint16(len(r.RData)))
		buf = append(buf, meta[:]...)
		buf = append(buf, r.RData...)
	}
	for _, r := range answers {
		appendRR(r)
	}
	for _, r := range additionals {
		appendRR(r)
	}
	return buf
}

func buildMDNSAnnouncementPacket(info mdnsServiceInfo, ttl uint32) []byte {
	recs, _ := buildMDNSAnswers([]mdnsQuestion{
		{Name: mdnsServiceType, Type: dnsTypePTR, Class: dnsClassIN},
		{Name: strings.ToLower(strings.TrimSuffix(info.HostFQDN, ".")), Type: dnsTypeA, Class: dnsClassIN},
	}, info, ttl)
	if len(recs) == 0 {
		return nil
	}
	// Put all announcement records into Answer section so listeners cache them together.
	for i := range recs {
		recs[i].Additional = false
	}
	return encodeMDNSResponse(0, recs)
}

type mdnsResponder struct {
	app       *App
	mu        sync.Mutex
	conn      *net.UDPConn
	mcastAddr *net.UDPAddr
	stopCh    chan struct{}
	gen       uint64
	suspended bool
	closed    bool
}

func startMDNSResponder(app *App) *mdnsResponder {
	conn, mcastAddr, err := openMDNSConn()
	if err != nil {
		log.Printf("mdns responder disabled: %v", err)
		return nil
	}
	r := &mdnsResponder{
		app:       app,
		conn:      conn,
		mcastAddr: mcastAddr,
		stopCh:    make(chan struct{}),
		gen:       1,
	}
	go r.serve(conn, r.gen)
	go r.announceStartup(conn, r.gen)
	log.Printf("mdns responder started for %s (%s)", app.mdnsHostName(), mdnsServiceType)
	return r
}

func (r *mdnsResponder) isGenActive(gen uint64) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	active := !r.closed && !r.suspended && r.gen == gen && r.conn != nil
	r.mu.Unlock()
	return active
}

func (r *mdnsResponder) announceStartup(conn *net.UDPConn, gen uint64) {
	if r == nil || r.app == nil || conn == nil {
		return
	}
	for i := 0; i < 2; i++ {
		if i > 0 {
			select {
			case <-r.stopCh:
				return
			case <-time.After(1 * time.Second):
			}
		}
		if !r.isGenActive(gen) || r.app.isDeviceSleeping() {
			return
		}
		if strings.TrimSpace(platformWlanIP()) == "" {
			return
		}
		if pkt := buildMDNSAnnouncementPacket(r.app.currentMDNSInfo(), mdnsDefaultTTL); len(pkt) > 0 {
			_, _ = conn.WriteToUDP(pkt, r.mcastAddr)
		}
	}
}

func (r *mdnsResponder) serve(conn *net.UDPConn, gen uint64) {
	buf := make([]byte, 4096)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if !r.isGenActive(gen) || (r.app != nil && r.app.isDeviceSleeping()) {
			continue
		}
		txID, questions, ok := parseMDNSQuery(buf[:n])
		if !ok {
			continue
		}
		if !questionsMatchMDNS(questions, r.app.mdnsHostName(), r.app.mdnsInstanceFQDN()) {
			continue
		}
		info := r.app.currentMDNSInfo()
		recs, wantUnicast := buildMDNSAnswers(questions, info, mdnsDefaultTTL)
		if len(recs) == 0 {
			continue
		}
		if wantUnicast && remoteAddr != nil {
			pkt := encodeMDNSResponse(txID, recs)
			_, _ = conn.WriteToUDP(pkt, remoteAddr)
		} else {
			pkt := encodeMDNSResponse(0, recs)
			_, _ = conn.WriteToUDP(pkt, r.mcastAddr)
		}
	}
}

// Suspend drops the multicast socket while Kindle sleeps so LAN mDNS traffic does not wake the radio/CPU.
func (r *mdnsResponder) Suspend() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed || r.suspended {
		r.mu.Unlock()
		return
	}
	r.suspended = true
	r.gen++
	conn := r.conn
	r.conn = nil
	r.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// Resume re-joins the mDNS multicast group when Kindle wakes up.
func (r *mdnsResponder) Resume() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed || !r.suspended {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()

	conn, mcastAddr, err := openMDNSConn()
	if err != nil {
		return
	}

	r.mu.Lock()
	if r.closed || !r.suspended {
		r.mu.Unlock()
		_ = conn.Close()
		return
	}
	r.suspended = false
	r.conn = conn
	if mcastAddr != nil {
		r.mcastAddr = mcastAddr
	}
	r.gen++
	gen := r.gen
	r.mu.Unlock()

	go r.serve(conn, gen)
	go r.announceStartup(conn, gen)
}

func (r *mdnsResponder) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	wasSuspended := r.suspended
	conn := r.conn
	r.conn = nil
	mcastAddr := r.mcastAddr
	close(r.stopCh)
	r.mu.Unlock()

	if !wasSuspended && r.app != nil && conn != nil && strings.TrimSpace(platformWlanIP()) != "" {
		if pkt := buildMDNSAnnouncementPacket(r.app.currentMDNSInfo(), 0); len(pkt) > 0 {
			_, _ = conn.WriteToUDP(pkt, mcastAddr)
		}
	}
	if conn != nil {
		_ = conn.Close()
	}
}
