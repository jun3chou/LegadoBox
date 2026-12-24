//go:build darwin && boxsim

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Per-instance mutations live only as long as this simulated shelf.
type simDiscovery struct {
	lan       bool
	sources   []SourceSummary
	active    string
	deleted   map[string]bool
	downloads map[string]map[string]any
}

func newSimDiscovery() simDiscovery {
	d := simDiscovery{active: "books", deleted: map[string]bool{}, downloads: map[string]map[string]any{}}
	for i, name := range []string{"远山书局", "沿海文库", "长街故事", "自然笔记", "城市漫游", "四季随笔"} {
		id := fmt.Sprintf("https://books-%d.example.invalid", i+1)
		d.sources = append(d.sources, SourceSummary{Index: i, Source: id, Name: name, URL: id, Group: []string{"自然", "文学", "故事"}[i%3], Enabled: i != 5})
	}
	return d
}

func (s *macSim) simShelfChange(add int, volume int, remove []string) error {
	file := shelfStatePath(s.data.root)
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}
	exists := map[string]bool{}
	kept := rows[:0]
	for _, row := range rows {
		var b rawShelfEntry
		if err := json.Unmarshal(row, &b); err != nil {
			return err
		}
		exists[b.ID] = true
		if !slices.Contains(remove, b.ID) {
			kept = append(kept, row)
		}
	}
	if add >= 0 {
		b := simEntry(add)
		if volume > 0 {
			b = simVolume(add, volume)
		}
		if exists[b.ID] {
			return nil
		}
		if err := simBookFiles(s.data.root, b, add, false); err != nil {
			return err
		}
		row, err := json.Marshal(b)
		if err != nil {
			return err
		}
		kept = append(kept, row)
	}
	if err := writeJSONAtomic(file, kept); err != nil {
		return err
	}
	s.data.invalidateStatusCache()
	return nil
}

func (s *macSim) simCloud(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var req struct {
			IDs    []string
			Remove bool
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.IDs) == 0 {
			writeJSONError(w, 400, "请选择原书")
			return
		}
		for _, id := range req.IDs {
			if s.discovery.deleted[id] {
				writeJSONError(w, 409, "原书已变化")
				return
			}
			i := simIndex(id)
			if i < 0 || id != simEntry(i).ID || i == len(simTitles)-1 {
				writeJSONError(w, 400, "无效或只读的原书")
				return
			}
		}
		if req.Remove && s.simShelfChange(-1, 0, req.IDs) != nil {
			writeJSONError(w, 500, "模拟书架保存失败")
			return
		}
		for _, id := range req.IDs {
			s.discovery.deleted[id] = true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "deleted": req.IDs})
		return
	}
	shelf := s.simIDs()
	books := []map[string]any{}
	for i := range simTitles {
		b := simEntry(i)
		if s.discovery.deleted[b.ID] {
			continue
		}
		books = append(books, map[string]any{"id": b.ID, "name": b.Name, "author": b.Author, "file": b.Name + ".txt", "onShelf": shelf[b.ID],
			"coverFile": b.CoverFile, "coverKey": b.ID, "readOnly": i == len(simTitles)-1, "size": 123456 + i*47123, "modified": s.started.Unix() - int64(i*43800)})
	}
	mode, host := "dav", "library.example.invalid"
	if s.discovery.lan {
		mode, host = "lan", "本机 Box"
	}
	writeJSON(w, 200, map[string]any{"ok": true, "library": map[string]any{"mode": mode, "host": host, "directory": "legado/books/", "books": books, "coverSource": "demo"}})
}

func (s *macSim) simIDs() map[string]bool {
	ids := map[string]bool{}
	for _, b := range ReadLegadoShelf(s.data.root) {
		ids[b.ID] = true
	}
	return ids
}

func simIndex(id string) int {
	for i := range simTitles {
		b := simEntry(i)
		if id == b.ID || id == b.BookURL || id == b.CoverFile {
			return i
		}
	}
	return -1
}

func (s *macSim) simFind(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key, Source, BookURL, Text, Query, ID, Ext string
		Page                                       int
	}
	if r.Method == "POST" && json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSONError(w, 400, "无效的找书请求")
		return
	}
	path := r.URL.Path
	if path == "/api/search/toc" {
		chapters := []SearchTocChapter{}
		for _, name := range simChapters {
			chapters = append(chapters, SearchTocChapter{Title: name})
		}
		writeJSON(w, 200, map[string]any{"ok": true, "total": len(chapters), "chapters": chapters})
		return
	}
	query := strings.TrimSpace(req.Key + req.Query + r.URL.Query().Get("q"))
	shelf := s.simIDs()
	sources := []SourceSummary{}
	for _, src := range s.discovery.sources {
		if src.Enabled && (req.Source == "" || req.Source == src.Source) {
			sources = append(sources, src)
		}
	}
	results := []any{}
	for i, title := range simTitles {
		b := simEntry(i)
		match := strings.Contains(title.name+title.author, query)
		switch path {
		case "/api/search", "/api/search/detail", "/api/search/preview-link":
			if len(sources) == 0 {
				continue
			}
			if path == "/api/search" && (!match || req.Page > 1) {
				continue
			}
			if path == "/api/search/detail" && b.BookURL != req.BookURL {
				continue
			}
			if path == "/api/search/preview-link" && !strings.Contains(req.Text, b.ID) {
				continue
			}
			src := sources[i%len(sources)]
			item := SearchBookItem{Name: b.Name, Author: b.Author, BookURL: b.BookURL, TocURL: b.BookURL, Source: src.Source, SourceName: src.Name, CoverFile: b.CoverFile, HasCover: true, Intro: title.line, Kind: src.Group, LastChapter: "第 16 章 · 尾声", WordCount: fmt.Sprintf("%d 万字", 8+i), OnShelf: shelf[b.ID]}
			if item.OnShelf {
				item.ShelfID = b.ID
			}
			if path != "/api/search" {
				writeJSON(w, 200, map[string]any{"ok": true, "book": item})
				return
			}
			results = append(results, item)
		case "/api/zlib/search", "/api/zlib/downloaded", "/api/zlib/detail":
			if path == "/api/zlib/detail" && req.ID != b.ID || path == "/api/zlib/downloaded" && (!shelf[b.ID] || len(results) >= 8) || !match {
				continue
			}
			ext := req.Ext
			if ext == "" || ext == "all" {
				ext = "epub"
			}
			book := ZLibBookDetail{ID: b.ID, Hash: b.ID, Title: b.Name, Author: b.Author, Cover: b.CoverFile, Publisher: "海岸出版社", Year: "2025", Language: "中文", Description: title.line, Extension: ext, Filesize: fmt.Sprintf("%d.%d MB", 1+i%4, i%10), OnShelf: shelf[b.ID]}
			if path == "/api/zlib/detail" {
				writeJSON(w, 200, map[string]any{"ok": true, "book": book})
				return
			}
			results = append(results, book)
		case "/api/kmoe/search", "/api/kmoe/followed", "/api/kmoe/comic":
			if path == "/api/kmoe/comic" {
				if r.URL.Query().Get("key") != b.ID {
					continue
				}
				comic := KmoeComicDetail{Key: b.ID, BookID: b.ID, Title: b.Name, Author: b.Author, Cover: b.CoverFile, Language: "中文", Description: title.line, Status: "完结"}
				for n := 1; n <= 8; n++ {
					v := simVolume(i, n)
					mobi := fileExists(filepath.Join(s.data.root, "documents", "Kmoe", v.Name+".txt"))
					comic.Volumes = append(comic.Volumes, KmoeVolume{OnShelfEpub: shelf[v.ID], OnShelfMobi: mobi, SiteDownloaded: shelf[v.ID] || mobi, ID: fmt.Sprint(n), Name: fmt.Sprintf("第 %d 卷 · %s", n, simChapters[n-1]), Type: "volume", Order: n, Pages: 178 + n, EpubMB: 26 + float64(n), MobiMB: 50 + float64(n)})
				}
				writeJSON(w, 200, map[string]any{"ok": true, "comic": comic})
				return
			}
			if !match || path == "/api/kmoe/followed" && i >= 6 {
				continue
			}
			results = append(results, KmoeSearchBook{Key: b.ID, Title: b.Name, Author: b.Author, Cover: b.CoverFile, Language: "中文", Latest: "第 8 卷", Marks: []string{"完结"}})
		}
	}
	if strings.HasSuffix(path, "/detail") || strings.HasSuffix(path, "/comic") || strings.HasSuffix(path, "/preview-link") {
		writeJSONError(w, 404, "请使用模拟书目，例如 demo-025")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "books": results, "page": 1, "totalPages": 1, "stats": SearchBatchStats{Total: len(sources), Successful: len(sources)}})
}

var simDavSources = []WebDavBookSourcePublic{
	{ID: "books", Name: "家庭书库", Revision: "1", URL: "https://library.example.invalid/", HostHint: "library.example.invalid", Username: "demo", HasPassword: true},
	{ID: "notes", Name: "旅行收藏", Revision: "1", URL: "https://travel.example.invalid/", HostHint: "travel.example.invalid", Username: "demo", HasPassword: true},
}

func (s *macSim) simDav(w http.ResponseWriter, r *http.Request) {
	d := &s.discovery
	switch r.URL.Path {
	case "/api/webdav-books/active":
		var req struct{ ID string }
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.ID != "books" && req.ID != "notes" {
			writeJSONError(w, 400, "未知书库")
			return
		}
		d.active = req.ID
	case "/api/webdav-books/list":
		id, dir := r.URL.Query().Get("id"), r.URL.Query().Get("path")
		items := []WebDavBookEntry{}
		if dir == "/" {
			items = append(items, WebDavBookEntry{Name: "选集", Path: "/选集", Type: "dir"})
		}
		shelf := s.simIDs()
		for i, t := range simTitles {
			if (dir == "/") != (i < 16 || i >= 24) || id == "notes" && i%2 == 1 || id == "books" && d.deleted[simEntry(i).ID] {
				continue
			}
			name := t.name + ".txt"
			items = append(items, WebDavBookEntry{Type: "file", Name: name, Path: strings.TrimSuffix(dir, "/") + "/" + name, Ext: "txt", Size: 123456 + int64(i*47123), Imported: shelf[simEntry(i).ID]})
		}
		writeJSON(w, 200, map[string]any{"ok": true, "sourceId": id, "revision": "1", "path": dir, "items": items})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "configured": true, "activeId": d.active, "sources": simDavSources})
}

func simVolume(i, n int) rawShelfEntry {
	b := simEntry(i)
	b.ID += fmt.Sprintf("-v%d", n)
	b.BookURL = "local://" + b.ID
	b.Name += fmt.Sprintf(" · 第 %d 卷", n)
	return b
}

func (s *macSim) simComicDownload(w http.ResponseWriter, r *http.Request) {
	var req struct{ Items []KmoeDownloadItemInput }
	if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Items) < 1 || len(req.Items) > 8 {
		writeJSONError(w, 400, "请选择模拟分卷")
		return
	}
	i := simIndex(req.Items[0].BookID)
	volumes := []int{}
	for _, it := range req.Items {
		n, err := strconv.Atoi(it.VolID)
		if i < 0 || err != nil || n < 1 || n > 8 || it.BookID != simEntry(i).ID || it.Format != "epub" && it.Format != "mobi" {
			writeJSONError(w, 400, "未知模拟分卷")
			return
		}
		volumes = append(volumes, n)
	}
	items := []map[string]any{}
	for j, n := range volumes {
		it := req.Items[j]
		var err error
		if it.Format == "epub" {
			err = s.simShelfChange(i, n, nil)
		} else {
			err = simWrite(s.data.root, "documents/Kmoe/"+simVolume(i, n).Name+".txt", simPassage(i, n))
		}
		if err != nil {
			writeJSONError(w, 500, "写入模拟分卷失败")
			return
		}
		items = append(items, map[string]any{"bookId": it.BookID, "volId": it.VolID, "volName": simChapters[n-1], "format": it.Format, "state": "done", "percent": 100})
	}
	task := map[string]any{"state": "running", "items": items, "total": len(items), "message": "模拟分卷已保存"}
	s.discovery.downloads[r.URL.Path+"/status"] = task
	writeJSON(w, 200, map[string]any{"ok": true, "task": task})
}

func (s *macSim) simDownload(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, BookURL, Name, Path string }
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSONError(w, 400, "参数错误")
		return
	}
	i := simIndex(req.ID)
	switch r.URL.Path {
	case "/api/search/add":
		i = simIndex(req.BookURL)
	case "/api/webdav-books/download":
		i = slices.IndexFunc(simTitles, func(b simTitle) bool { return b.name+".txt" == req.Name })
	}
	if i < 0 {
		writeJSONError(w, 404, "未找到模拟书籍")
		return
	}
	if err := s.simShelfChange(i, 0, nil); err != nil {
		writeJSONError(w, 500, "写入模拟书架失败")
		return
	}
	b := simEntry(i)
	if r.URL.Path == "/api/search/add" {
		writeJSON(w, 200, map[string]any{"ok": true, "added": true, "id": b.ID})
		return
	}
	task := map[string]any{"taskId": b.ID, "bookId": b.ID, "state": "importing", "sourceId": req.ID, "path": req.Path, "revision": "1", "message": "已加入模拟书架"}
	s.discovery.downloads[r.URL.Path+"/status"] = task
	writeJSON(w, 200, map[string]any{"ok": true, "task": task})
}

func (s *macSim) simDiscover(w http.ResponseWriter, r *http.Request) bool {
	d := &s.discovery
	switch r.Method + " " + r.URL.Path {
	case "GET /api/sources", "GET /api/search/sources", "PATCH /api/sources":
		if r.Method == "PATCH" {
			var req struct {
				Source  string
				Enabled bool
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				writeJSONError(w, 400, "参数错误")
				return true
			}
			for i, src := range d.sources {
				if src.Source == req.Source {
					d.sources[i].Enabled = req.Enabled
				}
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "items": d.sources, "backing": "legado"})
	case "POST /api/sources/test":
		writeJSON(w, 200, map[string]any{"ok": true, "passed": true})
	case "GET /api/zlib/status", "GET /api/kmoe/status":
		writeJSON(w, 200, map[string]any{"ok": true, "configured": true, "loggedIn": true, "showCover": true, "domains": []string{"https://books.example.invalid"}, "accountLabel": "模拟读者", "freeDiskBytes": int64(s.cfg.Free) << 30,
			"quota": map[string]any{"known": true, "remaining": 7, "limit": 10, "updatedAt": time.Now().Unix()}, "account": map[string]any{"freeQuota": map[string]any{"known": true, "remainingMb": 900, "limitMb": 1024}}})
	case "GET /api/zlib/cover", "GET /api/kmoe/cover":
		i := simIndex(r.URL.Query().Get("url"))
		if i < 0 {
			http.NotFound(w, r)
			return true
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, simCover(i))
	case "POST /api/zlib/comments":
		writeJSON(w, 200, map[string]any{"ok": true, "comments": []map[string]string{{"id": "1", "name": "山雀", "date": "2026-06-11", "text": "插图和文字很搭，喜欢最后一章。"}, {"id": "2", "name": "听雨", "date": "2026-06-12", "text": "这一版的目录很清楚。"}}})
	case "POST /api/search", "POST /api/search/detail", "POST /api/search/toc", "POST /api/search/preview-link", "POST /api/zlib/search", "POST /api/zlib/detail", "GET /api/zlib/downloaded", "GET /api/kmoe/search", "GET /api/kmoe/comic", "GET /api/kmoe/followed":
		s.simFind(w, r)
	case "GET /api/webdav-books/status", "GET /api/webdav-books/list", "POST /api/webdav-books/active":
		s.simDav(w, r)
	case "GET /api/sync/cloud-library", "POST /api/sync/cloud-library":
		s.simCloud(w, r)
	case "POST /api/books/import":
		imported := 0
		for _, i := range simInbox {
			path := filepath.Join(s.data.root, "kindle-legado/inbox/books", simTitles[i].name+".txt")
			if !fileExists(path) {
				continue
			}
			if s.simShelfChange(i, 0, nil) != nil || os.Remove(path) != nil {
				writeJSONError(w, 500, "导入模拟图书失败")
				return true
			}
			imported++
		}
		s.data.invalidateStatusCache()
		writeJSON(w, 200, map[string]any{"ok": true, "autoImported": true, "importedCount": imported})
	case "GET /api/webdav-config":
		url := simDavSources[0].URL
		if d.lan {
			url = fmt.Sprintf("http://127.0.0.1:%d/webdav", s.port)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "config": map[string]any{"configured": true, "url": url, "username": "demo", "hasPassword": true}})
	case "POST /api/kmoe/download":
		s.simComicDownload(w, r)
	case "POST /api/search/add", "POST /api/webdav-books/download", "POST /api/zlib/download":
		s.simDownload(w, r)
	case "GET /api/zlib/download/status", "GET /api/kmoe/download/status", "GET /api/webdav-books/download/status":
		task := d.downloads[r.URL.Path]
		if task != nil {
			task["state"] = "done"
			if total, ok := task["total"]; ok {
				task["done"] = total
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "task": task})
	default:
		return false
	}
	return true
}
