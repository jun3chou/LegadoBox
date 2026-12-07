package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		zw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return zw
	},
}

func shouldSkipGzipPath(r *http.Request) bool {
	if r.Method == http.MethodHead {
		return true
	}
	if r.Header.Get("Upgrade") != "" {
		return true
	}
	if !strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") {
		return true
	}
	p := r.URL.Path
	switch {
	case p == "/webdav" || strings.HasPrefix(p, "/webdav/"):
		return true
	case p == "/api/backup-data" || p == "/api/shelf/download" || p == "/api/books/download":
		return true
	case p == "/api/shelf/cover" || p == "/api/wallpapers/file" || p == "/api/fonts/file" || p == "/api/files/download":
		return true
	case p == "/api/qr.png" || p == "/api/screenshot" || p == "/api/sync/peer/webdav-file":
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "zip") {
		return true
	}
	return false
}

func isCompressibleContentType(ct string) bool {
	base := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	if base == "" {
		return false
	}
	if strings.HasPrefix(base, "text/") {
		return true
	}
	switch base {
	case "application/javascript",
		"application/json",
		"application/manifest+json",
		"application/xml",
		"image/svg+xml":
		return true
	}
	return strings.HasSuffix(base, "+json") || strings.HasSuffix(base, "+xml")
}

type gzipResponseWriter struct {
	http.ResponseWriter
	decided bool
	useGzip bool
	zw      *gzip.Writer
}

func (g *gzipResponseWriter) decide(code int, sniff []byte) {
	if g.decided {
		return
	}
	g.decided = true

	if code == http.StatusNoContent || code == http.StatusNotModified || g.Header().Get("Content-Encoding") != "" {
		g.ResponseWriter.WriteHeader(code)
		return
	}

	ct := g.Header().Get("Content-Type")
	if ct == "" && len(sniff) > 0 {
		ct = http.DetectContentType(sniff)
		g.Header().Set("Content-Type", ct)
	}
	if !isCompressibleContentType(ct) {
		g.ResponseWriter.WriteHeader(code)
		return
	}

	g.useGzip = true
	g.Header().Del("Content-Length")
	g.Header().Set("Content-Encoding", "gzip")
	if vary := g.Header().Get("Vary"); vary == "" {
		g.Header().Set("Vary", "Accept-Encoding")
	} else if !strings.Contains(strings.ToLower(vary), "accept-encoding") {
		g.Header().Set("Vary", vary+", Accept-Encoding")
	}

	zw, _ := gzipWriterPool.Get().(*gzip.Writer)
	if zw == nil {
		zw, _ = gzip.NewWriterLevel(g.ResponseWriter, gzip.BestSpeed)
	} else {
		zw.Reset(g.ResponseWriter)
	}
	g.zw = zw
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.decided {
		return
	}
	g.decide(code, nil)
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.decided {
		g.decide(http.StatusOK, p)
	}
	if g.useGzip && g.zw != nil {
		return g.zw.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	if g.useGzip && g.zw != nil {
		_ = g.zw.Flush()
	}
	if fl, ok := g.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (g *gzipResponseWriter) Close() {
	if g.zw != nil {
		_ = g.zw.Close()
		g.zw.Reset(io.Discard)
		gzipWriterPool.Put(g.zw)
		g.zw = nil
	}
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldSkipGzipPath(r) {
			next.ServeHTTP(w, r)
			return
		}
		grw := &gzipResponseWriter{ResponseWriter: w}
		defer grw.Close()
		next.ServeHTTP(grw, r)
	})
}
