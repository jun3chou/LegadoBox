package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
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
}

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
	return DiscoveryResponse{
		Magic:            DiscoverMagicResp,
		Version:          AppVersion,
		DeviceName:       st.DeviceName,
		Port:             st.Port,
		LegadoVersion:    st.LegadoVersion,
		LegadoRunning:    st.LegadoRunning,
		FreeBytes:        st.FreeBytes,
		TotalBytes:       st.TotalBytes,
		Mode:             st.Mode,
		IdleTimeoutSec:   st.IdleTimeoutSec,
		IdleRemainingSec: st.IdleRemainingSec,
		Nonce:            nonce,
	}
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
