package main

import (
	"crypto/sha256"
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
)

var (
	webAssetMetaOnce  sync.Once
	webIndexVersioned []byte
	webAssetHashes    map[string]string
	webAssetTypes     map[string]string
	webUIHash         string
)

func webAssetContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "application/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(name, ".png"):
		return "image/png"
	default:
		return ""
	}
}

func initWebAssets() {
	webAssetMetaOnce.Do(func() {
		entries, err := webAssetsFS.ReadDir("web")
		hashes := make(map[string]string)
		types := make(map[string]string)
		var names []string
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				name := entry.Name()
				if name == "index.html" {
					continue
				}
				ct := webAssetContentType(name)
				if ct == "" {
					continue
				}
				if b, err := webAssetsFS.ReadFile("web/" + name); err == nil {
					sum := sha256.Sum256(b)
					hashes[name] = fmt.Sprintf("%x", sum[:6])
					types[name] = ct
					names = append(names, name)
				}
			}
		}
		webAssetHashes = hashes
		webAssetTypes = types
		if idx, err := webAssetsFS.ReadFile("web/index.html"); err == nil {
			s := string(idx)
			for _, name := range names {
				if h := hashes[name]; h != "" {
					s = strings.ReplaceAll(s, `"/assets/`+name+`"`, `"/assets/`+name+`?v=`+h+`"`)
				}
			}
			// The versioned HTML already contains the content hashes of the assets.
			// Keep the loaded page's identity independent of later status polls.
			sum := sha256.Sum256([]byte(s))
			webUIHash = fmt.Sprintf("%x", sum[:12])
			s = strings.Replace(s, "__UI_HASH__", webUIHash, 1)
			s = strings.Replace(s, "__BOX_VERSION__", html.EscapeString(AppVersion), 1)
			webIndexVersioned = []byte(s)
		}
	})
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	initWebAssets()
	if len(webIndexVersioned) == 0 {
		http.Error(w, "missing web/index.html", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(webIndexVersioned)
}

func (a *App) handleWebAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	initWebAssets()
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	ct := webAssetTypes[name]
	if ct == "" {
		http.NotFound(w, r)
		return
	}
	data, err := webAssetsFS.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(data)
	etag := fmt.Sprintf(`"%s-%x"`, AppVersion, sum[:8])
	w.Header().Set("Content-Type", ct)
	if h := webAssetHashes[name]; h != "" && r.URL.Query().Get("v") == h {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm == etag || inm == "W/"+etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(data)
}

func (a *App) handleManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	_, _ = w.Write([]byte(`{
  "name": "LegadoBox",
  "short_name": "LegadoBox",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#ffffff",
  "theme_color": "#ffffff",
  "icons": [
    {
      "src": "/icon.svg",
      "sizes": "any",
      "type": "image/svg+xml",
      "purpose": "any maskable"
    }
  ]
}`))
}

func (a *App) handleIconSVG(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="28" fill="#111827"/><rect x="34" y="22" width="60" height="84" rx="8" fill="none" stroke="#ffffff" stroke-width="6"/><rect x="44" y="34" width="40" height="52" rx="3" fill="none" stroke="#ffffff" stroke-width="4"/><path d="M64 46v24m-9-11 9 11 9-11" fill="none" stroke="#ffffff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="64" cy="96" r="3" fill="#ffffff"/></svg>`))
}
