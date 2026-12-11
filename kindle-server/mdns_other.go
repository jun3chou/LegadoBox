//go:build !unix

package main

import "net"

func openMDNSConn() (*net.UDPConn, *net.UDPAddr, error) {
	mcastIP := net.ParseIP(mdnsMulticastIPv4).To4()
	mcastAddr := &net.UDPAddr{IP: mcastIP, Port: mdnsPort}
	uc, err := net.ListenMulticastUDP("udp4", nil, mcastAddr)
	if err != nil {
		return nil, mcastAddr, err
	}
	return uc, mcastAddr, nil
}
