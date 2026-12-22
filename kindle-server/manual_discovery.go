package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

var manualSubnetTargets = collectSubnetTargetsWithNeighbors

const (
	manualProbeTimeout = 3 * time.Second
	manualRetryLimit   = 16
)

// Returned only to the authenticated caller. Do not persist addresses, response
// bodies or transport errors (which can contain URLs) in diagnostic logs.
type manualScanReport struct {
	Targets    int                          `json:"targets"`
	Neighbors  int                          `json:"neighbors"`
	UDPError   bool                         `json:"udpError,omitempty"`
	UDPReplies int                          `json:"udpReplies"`
	Attempts   int                          `json:"attempts"`
	Retries    int                          `json:"retries"`
	ElapsedMS  int64                        `json:"elapsedMs"`
	Failures   map[string]probeFailureStats `json:"failures,omitempty"`
}

type probeFailureStats struct {
	Count int   `json:"count"`
	MaxMS int64 `json:"maxMs"`
}

type scanEndpoint struct {
	ip   string
	port int
}

type manualTarget struct {
	scanEndpoint
	knownID  string
	neighbor bool
}

func manualTargets(port int, known []KnownPeer, hosts []string, neighbors int) []manualTarget {
	if port <= 0 {
		port = 9527
	}
	seen := make(map[scanEndpoint]int)
	var targets []manualTarget
	add := func(ep scanEndpoint, id string, neighbor bool) {
		if idx, ok := seen[ep]; ok {
			targets[idx].neighbor = targets[idx].neighbor || neighbor
			return
		}
		seen[ep] = len(targets)
		targets = append(targets, manualTarget{ep, id, neighbor})
	}
	for _, kp := range known {
		add(scanEndpoint{kp.IP, kp.Port}, kp.DeviceID, false)
	}
	for i, ip := range hosts {
		add(scanEndpoint{ip, port}, "", i < neighbors)
	}
	return targets
}

func probeFailure(err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		if op.Timeout() {
			return "connect_timeout"
		}
		return "connect_error"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "info_timeout"
	}
	return "info_error"
}

type manualResult struct {
	peer    DiscoveredPeer
	failure string
	ms      int64
}

// One HTTP connection per target, including the TCP handshake. A separate
// connect-and-close would force a slow Kindle to accept a second connection.
func manualProbeRound(ctx context.Context, client *http.Client, targets []manualTarget) []manualResult {
	results := make([]manualResult, len(targets))
	jobs := make(chan int, len(targets))
	for i := range targets {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for i := 0; i < min(48, len(targets)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				t := targets[idx]
				start := time.Now()
				peer, err := probePeerInfoWithClient(ctx, client, t.ip, t.port)
				r := manualResult{peer: peer, ms: time.Since(start).Milliseconds()}
				if err != nil {
					r.failure = probeFailure(err)
					if ctx.Err() != nil {
						r.failure = "round_stopped"
					}
				}
				results[idx] = r
			}
		}()
	}
	wg.Wait()
	return results
}

func manualProbeClient() *http.Client {
	tr := &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 800 * time.Millisecond}).DialContext,
		DisableKeepAlives: true,
	}

	return &http.Client{
		Timeout:       manualProbeTimeout,
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (a *App) discoverManualPeers(ctx context.Context, selfID string, known []KnownPeer, s *manualScanReport) map[string]DiscoveredPeer {
	start := time.Now()
	udp := make(chan []DiscoveredPeer, 1)
	go func() {
		peers, err := discoverAppUDPPeersFn(a, a.getDiscoverPort(), time.Second)
		s.UDPError = err != nil
		udp <- peers
	}()
	hosts, neighbors := manualSubnetTargets()
	targets := manualTargets(a.port, known, hosts, neighbors)
	s.Targets, s.Neighbors = len(targets), neighbors
	s.Failures = make(map[string]probeFailureStats)
	client := manualProbeClient()
	defer client.CloseIdleConnections()

	online := make(map[string]DiscoveredPeer)
	found := make(map[scanEndpoint]bool)
	add := func(p DiscoveredPeer) {
		if p.DeviceID != "" && p.DeviceID != selfID {
			online[p.DeviceID] = p
			found[scanEndpoint{p.IP, p.Port}] = true
		}
	}
	// Leave a separate budget for one targeted retry. Never repeat a subnet
	// sweep, even when broadcasts are unavailable and all hosts time out.
	for round, budget := range []time.Duration{5 * time.Second, manualProbeTimeout} {
		roundCtx, cancel := context.WithTimeout(ctx, budget)
		results := manualProbeRound(roundCtx, client, targets)
		cancel()
		if round == 0 {
			replies := <-udp
			s.UDPReplies = len(replies)
			for _, p := range replies {
				add(p)
			}
		}
		for _, r := range results {
			if r.peer.DeviceID != "" {
				add(r.peer)
			} else if r.failure == "" {
				continue // budget exhausted before starting this target
			} else {
				stat := s.Failures[r.failure]
				stat.Count++
				stat.MaxMS = max(stat.MaxMS, r.ms)
				s.Failures[r.failure] = stat
			}
			s.Attempts++
			if round == 1 {
				s.Retries++
			}
		}
		if round == 1 || ctx.Err() != nil {
			break
		}
		var retry []manualTarget
		for i, t := range targets {
			failure := results[i].failure
			if failure == "" || found[t.scanEndpoint] || online[t.knownID].DeviceID != "" {
				continue
			}
			if t.knownID != "" || t.neighbor || failure == "info_timeout" {
				retry = append(retry, t)
				if len(retry) == manualRetryLimit {
					break
				}
			}
		}
		if len(retry) == 0 {
			break
		}
		targets = retry
	}
	s.ElapsedMS = time.Since(start).Milliseconds()
	return online
}
