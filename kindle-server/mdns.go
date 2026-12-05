package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"log"
	"net"
	"strings"
)

const mdnsMulticastAddr = "224.0.0.251:5353"

var getMdnsIPv4Fn = func() net.IP {
	s := platformWlanIP()
	if s == "" {
		return nil
	}
	return net.ParseIP(s).To4()
}

func startMDNSResponder(hostNames ...string) (io.Closer, error) {
	gaddr, err := net.ResolveUDPAddr("udp4", mdnsMulticastAddr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, gaddr)
	if err != nil {
		return nil, err
	}
	targets := make([]string, 0, len(hostNames))
	for _, h := range hostNames {
		clean := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
		if clean == "" {
			continue
		}
		if !strings.HasSuffix(clean, ".local") {
			clean += ".local"
		}
		targets = append(targets, clean)
	}

	go func() {
		buf := make([]byte, 4096)
		for {
			n, remoteAddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			ip4 := getMdnsIPv4Fn()
			if ip4 == nil {
				continue
			}
			resp, ok := buildMDNSResponseIfMatched(buf[:n], targets, ip4)
			if !ok {
				continue
			}
			if _, err := conn.WriteToUDP(resp, gaddr); err != nil {
				if remoteAddr != nil {
					_, _ = conn.WriteToUDP(resp, remoteAddr)
				} else {
					log.Printf("mdns reply error: %v", err)
				}
			}
		}
	}()
	return conn, nil
}

func buildMDNSResponseIfMatched(pkt []byte, targetHosts []string, ip4 net.IP) ([]byte, bool) {
	if len(pkt) < 12 || ip4 == nil || len(ip4.To4()) != 4 || len(targetHosts) == 0 {
		return nil, false
	}
	flags := binary.BigEndian.Uint16(pkt[2:4])
	if flags&0x8000 != 0 {
		return nil, false
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	if qdCount == 0 {
		return nil, false
	}

	off := 12
	matchedHost := ""
	for i := 0; i < qdCount; i++ {
		qname, nextOff, ok := readDNSName(pkt, off)
		if !ok || nextOff+4 > len(pkt) {
			return nil, false
		}
		qtype := binary.BigEndian.Uint16(pkt[nextOff : nextOff+2])
		qclass := binary.BigEndian.Uint16(pkt[nextOff+2 : nextOff+4]) & 0x7FFF
		off = nextOff + 4

		clean := strings.TrimSuffix(strings.ToLower(qname), ".")
		if (qtype == 1 || qtype == 255) && (qclass == 1 || qclass == 255) {
			for _, t := range targetHosts {
				if clean == t {
					matchedHost = t
					break
				}
			}
			if matchedHost != "" {
				break
			}
		}
	}
	if matchedHost == "" {
		return nil, false
	}

	var out bytes.Buffer
	var hdr [12]byte
	binary.BigEndian.PutUint16(hdr[2:4], 0x8400)
	binary.BigEndian.PutUint16(hdr[6:8], 1)
	out.Write(hdr[:])

	writeDNSName(&out, matchedHost)
	var rr [10]byte
	binary.BigEndian.PutUint16(rr[0:2], 1)     // TYPE A
	binary.BigEndian.PutUint16(rr[2:4], 0x8001) // CLASS IN + cache-flush
	binary.BigEndian.PutUint32(rr[4:8], 120)    // TTL 120s
	binary.BigEndian.PutUint16(rr[8:10], 4)     // RDLENGTH 4
	out.Write(rr[:])
	out.Write(ip4.To4())
	return out.Bytes(), true
}

func readDNSName(pkt []byte, offset int) (string, int, bool) {
	var labels []string
	cur := offset
	jumped := false
	nextAfter := offset

	for steps := 0; steps < 64; steps++ {
		if cur >= len(pkt) {
			return "", 0, false
		}
		l := int(pkt[cur])
		if l == 0 {
			if !jumped {
				nextAfter = cur + 1
			}
			return strings.Join(labels, "."), nextAfter, true
		}
		if l&0xC0 == 0xC0 {
			if cur+1 >= len(pkt) {
				return "", 0, false
			}
			ptr := int(binary.BigEndian.Uint16(pkt[cur:cur+2]) & 0x3FFF)
			if !jumped {
				nextAfter = cur + 2
				jumped = true
			}
			cur = ptr
			continue
		}
		if l > 63 || cur+1+l > len(pkt) {
			return "", 0, false
		}
		labels = append(labels, string(pkt[cur+1:cur+1+l]))
		cur += 1 + l
	}
	return "", 0, false
}

func writeDNSName(buf *bytes.Buffer, host string) {
	for _, lbl := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if lbl == "" || len(lbl) > 63 {
			continue
		}
		buf.WriteByte(byte(len(lbl)))
		buf.WriteString(lbl)
	}
	buf.WriteByte(0)
}
