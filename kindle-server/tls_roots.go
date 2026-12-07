package main

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed certs/roots.pem.gz
var embeddedRootCAsGZ []byte

var (
	mergedRootCAsOnce sync.Once
	mergedRootCAsPool *x509.CertPool
)

func init() {
	if pemBytes := loadEmbeddedRootCAsPEM(); len(pemBytes) > 0 {
		pool := x509.NewCertPool()
		if pool.AppendCertsFromPEM(pemBytes) {
			x509.SetFallbackRoots(pool)
		}
	}
}

// loadEmbeddedRootCAsPEM decompresses the bundled CA certificates PEM.
func loadEmbeddedRootCAsPEM() []byte {
	if len(embeddedRootCAsGZ) == 0 {
		return nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(embeddedRootCAsGZ))
	if err != nil {
		return nil
	}
	defer zr.Close()
	pemBytes, err := io.ReadAll(io.LimitReader(zr, 4<<20))
	if err != nil {
		return nil
	}
	return pemBytes
}

// mergedRootCAs returns a CertPool combining system CAs (if available) with
// the embedded root bundle so legacy Kindle firmware trusts modern HTTPS hosts.
func mergedRootCAs() *x509.CertPool {
	mergedRootCAsOnce.Do(func() {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if pemBytes := loadEmbeddedRootCAsPEM(); len(pemBytes) > 0 {
			pool.AppendCertsFromPEM(pemBytes)
		}
		mergedRootCAsPool = pool
	})
	return mergedRootCAsPool
}

// newOutboundHTTPClient constructs an HTTP client configured with mergedRootCAs
// and bounded dial/TLS/header timeouts for outbound update and subscription fetches.
func newOutboundHTTPClient(timeout, responseHeaderTimeout time.Duration, checkRedirect func(*http.Request, []*http.Request) error) *http.Client {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			RootCAs:    mergedRootCAs(),
			MinVersion: tls.VersionTLS12,
		},
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     tr,
		CheckRedirect: checkRedirect,
	}
}
