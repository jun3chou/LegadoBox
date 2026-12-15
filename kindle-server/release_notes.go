package main

import (
	"context"
	_ "embed"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The release workflow already maintains the Kindle changelog in this file.
//
//go:embed kindle-pkg/INSTALL.md
var boxInstallGuide string

const releaseNotesLimit = 10

type releaseNote struct {
	Version string `json:"version"`
	Date    string `json:"date,omitempty"`
	Body    string `json:"body"`
}

var boxReleaseHeading = regexp.MustCompile(`(?m)^### v([0-9.]+) \(([0-9]{4}-[0-9]{2}-[0-9]{2})\)\s*$`)

func boxReleaseNotes() []releaseNote {
	_, log, _ := strings.Cut(boxInstallGuide, "## 更新日志")
	log, _, _ = strings.Cut(log, "\n## ")
	headings := boxReleaseHeading.FindAllStringSubmatchIndex(log, releaseNotesLimit+1)
	notes := make([]releaseNote, 0, releaseNotesLimit)
	for i, h := range headings {
		if i == releaseNotesLimit {
			break
		}
		end := len(log)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		notes = append(notes, releaseNote{Version: log[h[2]:h[3]], Date: log[h[4]:h[5]], Body: strings.TrimSpace(log[h[1]:end])})
	}
	return notes
}

// Keep the history out of status and update-check responses. Bound how much
// third-party text an older Kindle retains between checks.
func legadoReleaseNotes(releases []cnbReleaseDoc) []releaseNote {
	notes := make([]releaseNote, 0, releaseNotesLimit)
	seen := make(map[string]bool)
	for _, rel := range releases {
		if rel.Draft || rel.Prerelease {
			continue
		}
		version := extractLegadoReleaseVersion(rel.TagName, rel.Name)
		body := strings.TrimSpace(rel.Body)
		if version == "" || seen[version] || body == "" || len(body) > 64<<10 {
			continue
		}
		seen[version] = true
		date, _, _ := strings.Cut(rel.PublishedAt, "T")
		notes = append(notes, releaseNote{Version: version, Date: date, Body: body})
	}
	sort.SliceStable(notes, func(i, j int) bool { return compareSemver(notes[i].Version, notes[j].Version) > 0 })
	if len(notes) > releaseNotesLimit {
		notes = append([]releaseNote(nil), notes[:releaseNotesLimit]...)
	}
	return notes
}

func (a *App) readerNotes(ctx context.Context) ([]releaseNote, error) {
	a.legadoRemoteMu.Lock()
	cached := a.legadoRemoteCache
	fresh := time.Since(a.legadoRemoteCacheAt) < legadoRemoteCheckCacheTTL
	a.legadoRemoteMu.Unlock()
	if cached != nil && fresh && len(cached.history) > 0 {
		return cached.history, nil
	}
	// Only fetch the list, never the package or its checksum.
	releases, err := fetchLegadoReleases(ctx, strings.TrimRight(strings.TrimSpace(legadoRemoteCNBBase), "/"))
	if err != nil {
		if cached != nil && len(cached.history) > 0 {
			return cached.history, nil
		}
		return nil, err
	}
	return legadoReleaseNotes(releases), nil
}

func (a *App) handleReleaseNotes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	var items []releaseNote
	switch r.URL.Query().Get("app") {
	case "box":
		items = boxReleaseNotes()
	case "legado":
		var err error
		items, err = a.readerNotes(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, "暂时无法获取开源阅读更新日志")
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "未知应用")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}
