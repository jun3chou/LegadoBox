//go:build unix

package main

import (
	"context"
	"net"
	"syscall"
)

func openMDNSConn() (*net.UDPConn, *net.UDPAddr, error) {
	mcastIP := net.ParseIP(mdnsMulticastIPv4).To4()
	mcastAddr := &net.UDPAddr{IP: mcastIP, Port: mdnsPort}

	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var setErr error
			if err := c.Control(func(fd uintptr) {
				setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			}); err != nil {
				return err
			}
			return setErr
		},
	}

	pc, err := lc.ListenPacket(context.Background(), "udp4", ":5353")
	if err != nil {
		// Fall back to stdlib multicast helper if binding :5353 directly failed.
		uc, mErr := net.ListenMulticastUDP("udp4", nil, mcastAddr)
		if mErr != nil {
			return nil, mcastAddr, err
		}
		return uc, mcastAddr, nil
	}

	uc, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return nil, mcastAddr, net.InvalidAddrError("unexpected packet conn type")
	}

	raw, err := uc.SyscallConn()
	if err != nil {
		_ = uc.Close()
		return nil, mcastAddr, err
	}

	joined := 0
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagMulticast == 0 {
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
			mreq := &syscall.IPMreq{
				Multiaddr: [4]byte{mcastIP[0], mcastIP[1], mcastIP[2], mcastIP[3]},
				Interface: [4]byte{v4[0], v4[1], v4[2], v4[3]},
			}
			var joinErr error
			if ctrlErr := raw.Control(func(fd uintptr) {
				joinErr = syscall.SetsockoptIPMreq(int(fd), syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, mreq)
			}); ctrlErr == nil && joinErr == nil {
				joined++
			}
		}
	}
	if joined == 0 {
		mreq := &syscall.IPMreq{
			Multiaddr: [4]byte{mcastIP[0], mcastIP[1], mcastIP[2], mcastIP[3]},
		}
		var joinErr error
		if ctrlErr := raw.Control(func(fd uintptr) {
			joinErr = syscall.SetsockoptIPMreq(int(fd), syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, mreq)
		}); ctrlErr != nil || joinErr != nil {
			_ = uc.Close()
			if ctrlErr != nil {
				return nil, mcastAddr, ctrlErr
			}
			return nil, mcastAddr, joinErr
		}
	}

	return uc, mcastAddr, nil
}
