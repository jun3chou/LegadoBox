package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

func shelfGroupsPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf-groups.json")
}

func shelfRemovedPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf-removed.json")
}

const (
	shelfOrderRecent = "recent"
	shelfOrderTitle  = "title"
	shelfOrderManual = "manual"
)

func shelfManualOrderPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-manual-order.json")
}

func shelfOrderPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "shelf-order")
}

func readShelfOrderModeDisk(root string) string {
	b, err := os.ReadFile(shelfOrderPath(root))
	if err != nil {
		return shelfOrderRecent
	}
	switch strings.TrimSpace(string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))) {
	case shelfOrderManual:
		return shelfOrderManual
	case shelfOrderTitle:
		return shelfOrderTitle
	default:
		return shelfOrderRecent
	}
}

func catalogUpdatesPath(root string) string {
	return filepath.Join(root, "kindle-legado", "data", "source-state", "catalog-updates")
}

func parseGroupEntry(raw any, fallbackID string) (ShelfGroup, bool) {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return ShelfGroup{}, false
	}
	if del, hasDel := m["deleted"].(bool); hasDel && del {
		return ShelfGroup{}, false
	}
	if pres, hasPres := m["present"].(bool); hasPres && !pres {
		return ShelfGroup{}, false
	}
	id := strings.TrimSpace(firstNonEmptyStr(m, "id", "groupId", "key"))
	if id == "" {
		id = strings.TrimSpace(fallbackID)
	}
	name := ""
	if val, hasVal := m["value"]; hasVal {
		if val == nil {
			return ShelfGroup{}, false
		}
		switch v := val.(type) {
		case string:
			name = strings.TrimSpace(v)
			if name == "" {
				return ShelfGroup{}, false
			}
		case map[string]any:
			return parseGroupEntry(v, id)
		default:
			return ShelfGroup{}, false
		}
	} else {
		name = strings.TrimSpace(firstNonEmptyStr(m, "name", "groupName", "title"))
	}
	if id == "" && name == "" {
		return ShelfGroup{}, false
	}
	if id == "" {
		id = name
	}
	if name == "" {
		name = id
	}
	pinned, _ := m["pinned"].(bool)
	g := ShelfGroup{ID: id, Name: name, Pinned: pinned}
	if v, ok := m["manualRank"].(float64); ok && int(v) > 0 {
		r := int(v)
		g.ManualRank = &r
	}
	return g, true
}

func extractMembershipKeys(raw any) []string {
	isMapActive := func(flag map[string]any) bool {
		if flag == nil {
			return false
		}
		if pres, hasPres := flag["present"].(bool); hasPres && !pres {
			return false
		}
		if del, hasDel := flag["deleted"].(bool); hasDel && del {
			return false
		}
		if pin, hasPin := flag["pinned"].(bool); hasPin && !pin {
			return false
		}
		if v, hasVal := flag["value"]; hasVal {
			if v == nil {
				return false
			}
			switch b := v.(type) {
			case bool:
				return b
			case string:
				return strings.TrimSpace(b) != ""
			}
		}
		return true
	}
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, el := range v {
			switch item := el.(type) {
			case string:
				if s := strings.TrimSpace(item); s != "" {
					out = append(out, s)
				}
			case map[string]any:
				if !isMapActive(item) {
					continue
				}
				if s := strings.TrimSpace(firstNonEmptyStr(item, "id", "bookId", "groupId", "group")); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k, val := range v {
			id := strings.TrimSpace(k)
			if id == "" {
				continue
			}
			active := true
			switch flag := val.(type) {
			case nil:
				active = false
			case bool:
				active = flag
			case map[string]any:
				active = isMapActive(flag)
			}
			if active {
				keys = append(keys, id)
			}
		}
		sort.Strings(keys)
		return keys
	}
	return nil
}

func firstNonEmptyStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			if t := strings.TrimSpace(s); t != "" {
				return t
			}
		}
	}
	return ""
}

func readIntField(m map[string]any, keys ...string) int {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return int(v)
		case int:
			return v
		case int64:
			return int(v)
		case []any:
			return len(v)
		}
	}
	return 0
}

func appendUniqueStr(slice []string, val string) []string {
	for _, s := range slice {
		if s == val {
			return slice
		}
	}
	return append(slice, val)
}

func readShelfGroupsDisk(root string, knownBookIDs map[string]bool) ([]ShelfGroup, map[string][]string, map[string]bool) {
	groups := make([]ShelfGroup, 0)
	bookGroups := make(map[string][]string)
	pinned := make(map[string]bool)

	b, err := os.ReadFile(shelfGroupsPath(root))
	if err != nil {
		return groups, bookGroups, pinned
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return groups, bookGroups, pinned
	}
	var doc map[string]any
	if err := json.Unmarshal(trimmed, &doc); err != nil || doc == nil {
		return groups, bookGroups, pinned
	}

	knownGroupIDs := make(map[string]bool)
	switch rawGroups := doc["groups"].(type) {
	case []any:
		for _, el := range rawGroups {
			if g, ok := parseGroupEntry(el, ""); ok && !knownGroupIDs[g.ID] {
				knownGroupIDs[g.ID] = true
				groups = append(groups, g)
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(rawGroups))
		for k := range rawGroups {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if g, ok := parseGroupEntry(rawGroups[k], k); ok && !knownGroupIDs[g.ID] {
				knownGroupIDs[g.ID] = true
				groups = append(groups, g)
			}
		}
		sort.SliceStable(groups, func(i, j int) bool {
			if groups[i].Name != groups[j].Name {
				return groups[i].Name < groups[j].Name
			}
			return groups[i].ID < groups[j].ID
		})
	}

	if members, ok := doc["members"].(map[string]any); ok && members != nil {
		for k, val := range members {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			refs := extractMembershipKeys(val)
			if len(refs) == 0 {
				continue
			}
			if knownGroupIDs[key] {
				for _, bookID := range refs {
					bookGroups[bookID] = appendUniqueStr(bookGroups[bookID], key)
				}
			} else if knownBookIDs == nil || knownBookIDs[key] {
				// A delete preflight has no shelf index. Still count reverse
				// book-to-group references so a new member cannot look absent.
				for _, groupID := range refs {
					if knownGroupIDs[groupID] {
						bookGroups[key] = appendUniqueStr(bookGroups[key], groupID)
					}
				}
			}
		}
	}

	rawPins := doc["pins"]
	if rawPins == nil {
		rawPins = doc["pinned"]
	}
	for _, id := range extractMembershipKeys(rawPins) {
		if knownGroupIDs[id] {
			for i := range groups {
				if groups[i].ID == id {
					groups[i].Pinned = true
				}
			}
		} else {
			pinned[id] = true
		}
	}
	for _, pinKey := range []string{"groupPins", "pinnedGroups"} {
		if gp := doc[pinKey]; gp != nil {
			for _, gid := range extractMembershipKeys(gp) {
				for i := range groups {
					if groups[i].ID == gid {
						groups[i].Pinned = true
					}
				}
			}
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].Pinned && !groups[j].Pinned
	})

	return groups, bookGroups, pinned
}

func readShelfManualOrderDisk(root string) map[string]int {
	ranks := make(map[string]int)
	b, err := os.ReadFile(shelfManualOrderPath(root))
	if err != nil {
		return ranks
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ranks
	}
	parseArr := func(arr []any) {
		for idx, el := range arr {
			switch item := el.(type) {
			case string:
				if id := strings.TrimSpace(item); id != "" {
					if _, exists := ranks[id]; !exists {
						ranks[id] = idx + 1
					}
				}
			case map[string]any:
				if id := firstNonEmptyStr(item, "id", "bookId", "key"); id != "" {
					rank := idx + 1
					if v, ok := item["manualRank"].(float64); ok {
						rank = int(v)
					} else if v, ok := item["rank"].(float64); ok {
						rank = int(v)
					}
					if rank > 0 {
						ranks[id] = rank
					}
				}
			}
		}
	}
	if trimmed[0] == '[' {
		var arr []any
		if json.Unmarshal(trimmed, &arr) == nil {
			parseArr(arr)
		}
		return ranks
	}
	var doc map[string]any
	if json.Unmarshal(trimmed, &doc) != nil || doc == nil {
		return ranks
	}
	for _, listKey := range []string{"order", "books", "entries", "items"} {
		if arr, ok := doc[listKey].([]any); ok {
			parseArr(arr)
			return ranks
		}
	}
	for k, v := range doc {
		id := strings.TrimSpace(k)
		if id == "" {
			continue
		}
		if num, ok := v.(float64); ok && int(num) > 0 {
			ranks[id] = int(num)
		}
	}
	return ranks
}

func readCatalogUpdatesDisk(root string) map[string]int {
	unread := make(map[string]int)
	p := catalogUpdatesPath(root)
	info, err := os.Stat(p)
	if err != nil {
		return unread
	}
	parseOne := func(fallbackID string, b []byte) {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) == 0 {
			return
		}
		if trimmed[0] == '[' {
			var arr []map[string]any
			if json.Unmarshal(trimmed, &arr) == nil {
				for _, item := range arr {
					if item == nil {
						continue
					}
					id := firstNonEmptyStr(item, "id", "bookId")
					if id == "" {
						continue
					}
					if n := readIntField(item, "unreadChapters", "unread", "unreadCount"); n > 0 {
						unread[id] = n
					}
				}
			}
			return
		}
		var obj map[string]any
		if json.Unmarshal(trimmed, &obj) != nil || obj == nil {
			return
		}
		if fallbackID != "" {
			id := firstNonEmptyStr(obj, "id", "bookId")
			if id == "" {
				id = fallbackID
			}
			if n := readIntField(obj, "unreadChapters", "unread", "unreadCount"); n > 0 {
				unread[id] = n
			}
			return
		}
		for k, v := range obj {
			id := strings.TrimSpace(k)
			if id == "" {
				continue
			}
			switch val := v.(type) {
			case float64:
				if int(val) > 0 {
					unread[id] = int(val)
				}
			case map[string]any:
				if n := readIntField(val, "unreadChapters", "unread", "unreadCount"); n > 0 {
					unread[id] = n
				}
			}
		}
	}

	if !info.IsDir() {
		if b, err := os.ReadFile(p); err == nil {
			parseOne("", b)
		}
		return unread
	}

	entries, err := os.ReadDir(p)
	if err != nil {
		return unread
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
			continue
		}
		stem := strings.TrimSuffix(ent.Name(), filepath.Ext(ent.Name()))
		if b, err := os.ReadFile(filepath.Join(p, ent.Name())); err == nil {
			parseOne(stem, b)
		}
	}
	return unread
}

func appendShelfRemovedTombstones(root string, removedEntries []map[string]any) error {
	if len(removedEntries) == 0 {
		return nil
	}
	p := shelfRemovedPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	nowMs := time.Now().UnixMilli()
	var list []map[string]any
	if b, err := os.ReadFile(p); err == nil {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) > 0 && trimmed[0] == '[' {
			_ = json.Unmarshal(trimmed, &list)
		} else if len(trimmed) > 0 && trimmed[0] == '{' {
			// Preserve object-shaped file safely if already written by worker in another layout.
			var obj map[string]any
			if json.Unmarshal(trimmed, &obj) == nil && obj != nil {
				if arr, ok := obj["items"].([]any); ok {
					for _, el := range arr {
						if m, ok := el.(map[string]any); ok && m != nil {
							list = append(list, m)
						}
					}
					list = mergeRemovedRecords(list, removedEntries, nowMs)
					obj["items"] = list
					return writeJSONAtomic(p, obj)
				}
			}
		}
	}
	list = mergeRemovedRecords(list, removedEntries, nowMs)
	return writeJSONAtomic(p, list)
}

func mergeRemovedRecords(existing, removedEntries []map[string]any, nowMs int64) []map[string]any {
	byID := make(map[string]int, len(existing))
	out := make([]map[string]any, 0, len(existing)+len(removedEntries))
	for _, item := range existing {
		if item == nil {
			continue
		}
		id, _ := item["id"].(string)
		id = strings.TrimSpace(id)
		if id != "" {
			byID[id] = len(out)
		}
		out = append(out, item)
	}
	for _, entry := range removedEntries {
		if entry == nil {
			continue
		}
		id, _ := entry["id"].(string)
		id = strings.TrimSpace(id)
		rec := map[string]any{
			"id":        id,
			"source":    firstNonEmptyStr(entry, "source"),
			"bookUrl":   firstNonEmptyStr(entry, "bookUrl"),
			"name":      firstNonEmptyStr(entry, "name"),
			"author":    firstNonEmptyStr(entry, "author"),
			"removedAt": nowMs,
		}
		if toc := firstNonEmptyStr(entry, "tocUrl"); toc != "" {
			rec["tocUrl"] = toc
		}
		if id != "" {
			if idx, ok := byID[id]; ok {
				out[idx] = rec
				continue
			}
			byID[id] = len(out)
		}
		out = append(out, rec)
	}
	return out
}

func pruneRemovedFromShelfGroupsDisk(root string, removedIDs map[string]bool) error {
	if len(removedIDs) == 0 {
		return nil
	}
	p := shelfGroupsPath(root)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil
	}
	var doc map[string]any
	if err := json.Unmarshal(trimmed, &doc); err != nil || doc == nil {
		return nil
	}

	changed := false
	pruneSlice := func(arr []any) ([]any, bool) {
		kept := make([]any, 0, len(arr))
		did := false
		for _, el := range arr {
			if s, ok := el.(string); ok && removedIDs[strings.TrimSpace(s)] {
				did = true
				continue
			}
			if m, ok := el.(map[string]any); ok && m != nil {
				if id := firstNonEmptyStr(m, "id", "bookId"); id != "" && removedIDs[id] {
					did = true
					continue
				}
			}
			kept = append(kept, el)
		}
		return kept, did
	}
	pruneMap := func(m map[string]any) bool {
		did := false
		for k := range removedIDs {
			if _, ok := m[k]; ok {
				delete(m, k)
				did = true
			}
		}
		return did
	}

	if members, ok := doc["members"].(map[string]any); ok && members != nil {
		for k, val := range members {
			if removedIDs[strings.TrimSpace(k)] {
				delete(members, k)
				changed = true
				continue
			}
			switch v := val.(type) {
			case []any:
				if next, did := pruneSlice(v); did {
					members[k] = next
					changed = true
				}
			case map[string]any:
				if pruneMap(v) {
					changed = true
				}
			}
		}
	}

	for _, pinKey := range []string{"pins", "pinned"} {
		switch pv := doc[pinKey].(type) {
		case []any:
			if next, did := pruneSlice(pv); did {
				doc[pinKey] = next
				changed = true
			}
		case map[string]any:
			if pruneMap(pv) {
				changed = true
			}
		}
	}

	if !changed {
		return nil
	}
	return writeJSONAtomic(p, doc)
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type workerShelfBookItem struct {
	shelfIntroFields
	ID               string          `json:"id"`
	Binding          string          `json:"binding"`
	BindingID        string          `json:"bindingId"`
	Pinned           bool            `json:"pinned"`
	GroupMask        uint64          `json:"groupMask"`
	Groups           []string        `json:"groups"`
	GroupIDs         []string        `json:"groupIds"`
	Unread           int             `json:"unread"`
	UnreadChap       int             `json:"unreadChapters"`
	SkipShelfRefresh bool            `json:"skipShelfRefresh"`
	CloudOnly        bool            `json:"cloudOnly"`
	RemoteFile       shelfRemoteFile `json:"remoteFile"`
	ManualRank       *int            `json:"manualRank"`
}

func fetchWorkerShelfView(ctx context.Context, root string) ([]ShelfGroup, map[string]workerShelfBookItem, error) {
	raw, err := runAndDecodeWorkerOp(ctx, root, map[string]any{"op": "shelf_view"}, 15*time.Second)
	if err != nil {
		return nil, nil, err
	}
	var res struct {
		Groups []any                 `json:"groups"`
		Books  []workerShelfBookItem `json:"books"`
		Items  []workerShelfBookItem `json:"items"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, nil, fmt.Errorf("解析书架视图失败: %w", err)
	}
	if len(res.Books) == 0 && len(res.Items) > 0 {
		res.Books = res.Items
	}

	groups := make([]ShelfGroup, 0, len(res.Groups))
	groupMasks := make([]uint64, 0, len(res.Groups))
	for idx, rawG := range res.Groups {
		g, ok := parseGroupEntry(rawG, "")
		if !ok {
			continue
		}
		var mask uint64
		if m, ok := rawG.(map[string]any); ok && m != nil {
			if bm, ok := m["mask"].(float64); ok && bm > 0 {
				mask = uint64(bm)
			} else if bit, ok := m["bit"].(float64); ok && bit >= 0 && bit < 64 {
				mask = uint64(1) << uint(bit)
			} else if gi, ok := m["index"].(float64); ok && gi >= 0 && gi < 64 {
				mask = uint64(1) << uint(gi)
			}
		}
		if mask == 0 && idx < 64 {
			mask = uint64(1) << uint(idx)
		}
		groups = append(groups, g)
		groupMasks = append(groupMasks, mask)
	}

	bookMap := make(map[string]workerShelfBookItem, len(res.Books))
	groupCounts := make(map[string]int, len(groups))
	for _, wb := range res.Books {
		id := strings.TrimSpace(wb.ID)
		if id == "" {
			continue
		}
		if wb.Binding == "" {
			wb.Binding = wb.BindingID
		}
		if wb.Unread == 0 && wb.UnreadChap > 0 {
			wb.Unread = wb.UnreadChap
		}
		gids := make([]string, 0, len(wb.GroupIDs)+len(wb.Groups))
		for _, g := range wb.GroupIDs {
			gids = appendUniqueStr(gids, g)
		}
		for _, g := range wb.Groups {
			gids = appendUniqueStr(gids, g)
		}
		if wb.GroupMask != 0 {
			for idx, g := range groups {
				if groupMasks[idx] != 0 && (wb.GroupMask&groupMasks[idx]) != 0 {
					gids = appendUniqueStr(gids, g.ID)
				}
			}
		}
		wb.GroupIDs = gids
		for _, gid := range gids {
			groupCounts[gid]++
		}
		bookMap[id] = wb
	}
	for i := range groups {
		groups[i].Count = groupCounts[groups[i].ID]
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].Pinned && !groups[j].Pinned
	})
	return groups, bookMap, nil
}

func ReadLegadoShelfLive(ctx context.Context, root string) ([]ShelfBook, []ShelfGroup) {
	books, groups := shelfForDisplay(root)
	if isLegadoRunningFn() {
		return books, groups
	}
	wGroups, wBooks, err := fetchWorkerShelfView(ctx, root)
	if err != nil {
		return books, groups
	}
	groups = wGroups
	for i := range books {
		if wb, ok := wBooks[books[i].ID]; ok {
			if books[i].Intro == "" {
				books[i].Intro = wb.shortIntro()
			}
			if wb.Binding != "" {
				books[i].Binding = wb.Binding
			}
			books[i].Pinned = wb.Pinned
			if wb.GroupIDs != nil {
				books[i].GroupIDs = wb.GroupIDs
			}
			if wb.Unread > 0 {
				books[i].UnreadChapters = wb.Unread
			}
			books[i].SkipShelfRefresh = wb.SkipShelfRefresh
			if wb.CloudOnly {
				books[i].CloudOnly = true
			}
			if rf := strings.TrimSpace(string(wb.RemoteFile)); rf != "" {
				books[i].RemoteFile = rf
			}
			if wb.ManualRank != nil && *wb.ManualRank > 0 {
				r := *wb.ManualRank
				books[i].ManualRank = &r
			} else {
				books[i].ManualRank = nil
			}
		}
	}
	sortShelfBooks(books, readShelfOrderModeDisk(root))
	return books, groups
}

func shouldFallbackWorkerToLocal(err error) bool {
	if err == nil {
		return false
	}
	var wErr *workerOpError
	if errors.As(err, &wErr) {
		switch wErr.Code {
		case "missing_worker", "preview_unsupported", "unsupported_worker_op", "worker_exec_failed":
			return true
		}
	}
	return false
}

func snapshotRawShelfEntries(root string) ([]map[string]any, error) {
	shelfPath := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-shelf.json")
	rawBytes, err := os.ReadFile(shelfPath)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF}))
	var entries []map[string]any
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// removeShelfBooks removes books via 0.4.0 kindle-worker when available (writing native tombstones and groups, preserving data),
// falling back cleanly to DeleteShelfBooksBatchWithOptions on older versions/non-Kindle environments.
func removeShelfBooks(ctx context.Context, root string, ids []string, purge bool) (int, error) {
	return removeShelfBooksWithOptions(ctx, root, ids, purge, false)
}

func removeShelfBooksWithOptions(ctx context.Context, root string, ids []string, purge, deleteLocal bool) (int, error) {
	want := make(map[string]bool, len(ids))
	cleanIDs := make([]string, 0, len(ids))
	for _, raw := range ids {
		if id := strings.TrimSpace(raw); id != "" && !want[id] {
			want[id] = true
			cleanIDs = append(cleanIDs, id)
		}
	}
	if len(cleanIDs) == 0 {
		return 0, fmt.Errorf("%w: 缺少书籍 ID", ErrShelfBadInput)
	}
	if isLegadoRunningFn() {
		return 0, fmt.Errorf("%w: 检测到开源阅读正在运行，为防止书架数据被覆盖，请先退出开源阅读后再删除", ErrShelfConflict)
	}

	preEntries, err := snapshotRawShelfEntries(root)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, fmt.Errorf("%w: 尚未找到书架数据", ErrShelfNotFound)
		}
		return 0, fmt.Errorf("读取书架数据失败: %w", err)
	}
	removedSnapshot := make([]map[string]any, 0, len(cleanIDs))
	for _, entry := range preEntries {
		if entry == nil {
			continue
		}
		if id, _ := entry["id"].(string); want[strings.TrimSpace(id)] {
			removedSnapshot = append(removedSnapshot, entry)
		}
	}
	if len(removedSnapshot) == 0 {
		return 0, fmt.Errorf("%w: 未找到对应的书架书籍", ErrShelfNotFound)
	}

	if deleteLocal {
		for _, rem := range removedSnapshot {
			src, _ := rem["source"].(string)
			bookURL, _ := rem["bookUrl"].(string)
			if b, ok := rem["binding"].(map[string]any); ok {
				if src == "" {
					src, _ = b["source"].(string)
				}
				if bookURL == "" {
					bookURL, _ = b["bookUrl"].(string)
				}
			}
			if src != "local-book" && !strings.HasPrefix(bookURL, "local://") {
				return 0, fmt.Errorf("%w: 仅本地书籍支持仅删除本地副本", ErrShelfBadInput)
			}
		}
	}

	_, bookMap, viewErr := fetchWorkerShelfView(ctx, root)
	if viewErr == nil {
		bookRefs := make([]map[string]string, 0, len(cleanIDs))
		allResolved := true
		for _, id := range cleanIDs {
			wb, ok := bookMap[id]
			if !ok || wb.Binding == "" {
				allResolved = false
				break
			}
			bookRefs = append(bookRefs, map[string]string{
				"id":      id,
				"binding": wb.Binding,
			})
		}
		if allResolved {
			var opErr error
			if deleteLocal {
				deletedCount := 0
				for _, ref := range bookRefs {
					_, opErr = runAndDecodeWorkerOp(ctx, root, map[string]any{
						"op":           "remove_book",
						"id":           ref["id"],
						"binding":      ref["binding"],
						"delete_local": true,
					}, 20*time.Second)
					if opErr != nil {
						if deletedCount > 0 || !shouldFallbackWorkerToLocal(opErr) {
							return deletedCount, opErr
						}
						break
					}
					deletedCount++
				}
				if opErr == nil {
					return deletedCount, nil
				}
			} else {
				editReq := map[string]any{
					"op": "shelf_edit",
					"edit": map[string]any{
						"action": "remove",
						"books":  bookRefs,
					},
				}
				_, opErr = runAndDecodeWorkerOp(ctx, root, editReq, 20*time.Second)
				if opErr != nil && len(bookRefs) == 1 && shouldFallbackWorkerToLocal(opErr) {
					_, opErr = runAndDecodeWorkerOp(ctx, root, map[string]any{
						"op":      "remove_book",
						"id":      bookRefs[0]["id"],
						"binding": bookRefs[0]["binding"],
					}, 20*time.Second)
				}
				if opErr == nil {
					if purge {
						remaining, _ := snapshotRawShelfEntries(root)
						for _, rem := range removedSnapshot {
							cleanupRemovedShelfEntry(root, rem, remaining)
						}
					}
					return len(removedSnapshot), nil
				}
				if !shouldFallbackWorkerToLocal(opErr) {
					return 0, opErr
				}
			}
		}
	} else if !shouldFallbackWorkerToLocal(viewErr) {
		return 0, viewErr
	}

	n, delErr := DeleteShelfBooksBatchWithOptions(root, cleanIDs, purge)
	if delErr == nil && deleteLocal && !purge {
		remaining, _ := snapshotRawShelfEntries(root)
		for _, rem := range removedSnapshot {
			cleanupLocalBookFileOnly(root, rem, remaining)
		}
	}
	return n, delErr
}

func resolveWorkerBookRefs(ctx context.Context, root string, ids []string) ([]map[string]string, error) {
	_, bookMap, err := fetchWorkerShelfView(ctx, root)
	if err != nil {
		return nil, err
	}
	refs := make([]map[string]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		wb, ok := bookMap[id]
		if !ok || wb.Binding == "" {
			return nil, &workerOpError{
				Status: http.StatusNotFound,
				Code:   "book_binding_missing",
				Msg:    "未找到对应书籍的书架绑定信息，请刷新书架后重试",
			}
		}
		refs = append(refs, map[string]string{
			"id":      id,
			"binding": wb.Binding,
		})
	}
	return refs, nil
}

// Only this handler may grant live worker access. Other operations also use
// shelf_edit (including book removal) and must stay locked while reading.
type liveShelfEditKey struct{}

func liveGroupAction(action string) bool {
	switch action {
	case "create", "rename", "delete", "set_membership", "set_pinned", "set_group_pinned", "move_before":
		return true
	}
	return false
}

// The 0.7.1 worker exclusively locks kindle-shelf.lock before reloading
// groups. Its own lock and binding validation are authoritative, not this
// preflight. Never take that lock across a worker call.
func checkLiveShelfWorker(ctx context.Context, root string, req any) error {
	action, _ := ctx.Value(liveShelfEditKey{}).(string)
	payload, _ := req.(map[string]any)
	if request, ok := ctx.Value(shelfRequestKey{}).(shelfRequest); ok {
		return request.authorize(root, payload)
	}
	edit, _ := payload["edit"].(map[string]any)
	view := payload["op"] == "shelf_view" && (action == "set_membership" || action == "set_pinned")
	if !liveGroupAction(action) || (!view && (payload["op"] != "shelf_edit" || edit["action"] != action)) ||
		ReadLegadoVersion(root) != "0.7.1" {
		return &workerOpError{Status: http.StatusConflict, Code: "legado_running", Msg: "请先退出开源阅读后再使用该功能"}
	}
	return liveReady(root, minLiveImportMemAvailBytes)
}

// Compare the confirmation against the current group, including replacements
// with the same count. A missing snapshot is not an empty group.
func groupDeleteMatches(expectedName string, expectedMembers []string, name string, members []string) bool {
	if name == "" || name != expectedName || expectedMembers == nil || len(members) != len(expectedMembers) {
		return false
	}
	remaining := make(map[string]bool, len(members))
	for _, id := range members {
		remaining[id] = true
	}
	for _, id := range expectedMembers {
		if !remaining[id] {
			return false
		}
		delete(remaining, id)
	}
	return true
}

func currentGroupMatches(root, id, name string, expected []string) bool {
	groups, membership, _ := readShelfGroupsDisk(root, nil)
	for _, g := range groups {
		if g.ID == id {
			var members []string
			for book, ids := range membership {
				if slices.Contains(ids, id) {
					members = append(members, book)
				}
			}
			return groupDeleteMatches(name, expected, g.Name, members)
		}
	}
	return false
}

func groupChanged(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": "group_changed", "error": "分组已变化，请重新确认"})
}

func (a *App) handleShelfEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		Action          string           `json:"action"`
		ExpectedName    string           `json:"expectedName"`
		ExpectedOrder   []shelfOrderItem `json:"expectedOrder"`
		ExpectedMembers []string         `json:"expectedMembers"`
		DeferRefresh    bool             `json:"deferRefresh"`
		Name            string           `json:"name"`
		Group           string           `json:"group"`
		Present         bool             `json:"present"`
		Pinned          bool             `json:"pinned"`
		ID              string           `json:"id"`
		Before          string           `json:"before"`
		IDs             []string         `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少操作类型 action")
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	ctx := r.Context()
	if isLegadoRunningFn() {
		if !liveGroupAction(action) || ReadLegadoVersion(a.root) != "0.7.1" {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": "legado_running", "error": "请先退出开源阅读后再进行此操作"})
			return
		}
		// A second editor may have changed the name since the input opened.
		// Do not silently apply a stale rename to the newly named group.
		if action == "rename" {
			groups, _, _ := readShelfGroupsDisk(a.root, nil)
			current := ""
			for _, group := range groups {
				if group.ID == strings.TrimSpace(req.Group) {
					current = group.Name
					break
				}
			}
			if current == "" || current != req.ExpectedName {
				writeJSONError(w, http.StatusConflict, "分组已变化，请刷新书架后重试")
				return
			}
		}
		ctx = context.WithValue(ctx, liveShelfEditKey{}, action)
	}

	editPayload := map[string]any{"action": action}
	switch action {
	case "create":
		name := cleanShelfText(req.Name)
		if name == "" {
			writeJSONError(w, http.StatusBadRequest, "分组名称不能为空")
			return
		}
		editPayload["name"] = name
	case "rename":
		group := strings.TrimSpace(req.Group)
		name := cleanShelfText(req.Name)
		if group == "" || name == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少分组 ID 或新名称")
			return
		}
		editPayload["group"] = group
		editPayload["name"] = name
	case "delete":
		group := strings.TrimSpace(req.Group)
		if group == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少分组 ID")
			return
		}
		// Hold the Box operation lock across validation and the worker call.
		// The reader uses its own lock and has no conditional delete API.
		if !currentGroupMatches(a.root, group, req.ExpectedName, req.ExpectedMembers) {
			groupChanged(w)
			return
		}
		editPayload["group"] = group
	case "set_membership":
		group := strings.TrimSpace(req.Group)
		if group == "" || len(req.IDs) == 0 {
			writeJSONError(w, http.StatusBadRequest, "缺少分组或书籍列表")
			return
		}
		refs, err := resolveWorkerBookRefs(ctx, a.root, req.IDs)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		editPayload["group"] = group
		editPayload["present"] = req.Present
		editPayload["books"] = refs
	case "set_pinned":
		if len(req.IDs) == 0 {
			writeJSONError(w, http.StatusBadRequest, "请选择要置顶或取消置顶的书籍")
			return
		}
		refs, err := resolveWorkerBookRefs(ctx, a.root, req.IDs)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		editPayload["pinned"] = req.Pinned
		editPayload["books"] = refs
	case "set_group_pinned":
		group := strings.TrimSpace(req.Group)
		if group == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少分组 ID")
			return
		}
		editPayload["group"] = group
		editPayload["pinned"] = req.Pinned
	case "move_to_group":
		if len(req.IDs) == 0 {
			writeJSONError(w, http.StatusBadRequest, "缺少书籍列表")
			return
		}
		refs, err := resolveWorkerBookRefs(ctx, a.root, req.IDs)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		group := strings.TrimSpace(req.Group)
		if group == "" {
			editPayload["group"] = nil
		} else {
			editPayload["group"] = group
		}
		editPayload["books"] = refs
	case "move_before":
		id := strings.TrimSpace(req.ID)
		if id == "" && len(req.IDs) > 0 {
			id = strings.TrimSpace(req.IDs[0])
		}
		before := strings.TrimSpace(req.Before)
		if id == "" || before == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID 或目标位置")
			return
		}
		editPayload["id"] = id
		editPayload["before"] = before
		if ctx.Value(liveShelfEditKey{}) != nil && (a.isDeviceSleeping() || !liveOrderTargets(a.root, id, before, req.Group, req.ExpectedOrder)) {
			writeJSONError(w, 409, "书架已变化，请刷新后重新排序")
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的书架编辑操作: "+action)
		return
	}

	if _, err := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
		"op":   "shelf_edit",
		"edit": editPayload,
	}, 20*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}

	if action == "delete" {
		_ = forgetShelfColor(a.root, strings.TrimSpace(req.Group))
	}
	if action == "move_before" && readShelfOrderModeDisk(a.root) != shelfOrderManual {
		_ = writeBytesAtomic(shelfOrderPath(a.root), []byte(shelfOrderManual+"\n"), 0o644)
	}
	a.invalidateStatusCache()
	// Intermediate group edits only need an acknowledgement. Avoid rebuilding
	// the entire shelf (and launching shelf_view) for every selected group.
	if req.DeferRefresh && (action == "delete" || action == "set_group_pinned") {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"items":      items,
		"groups":     groups,
		"shelfOrder": readShelfOrderModeDisk(a.root),
	})
}

func (a *App) handleShelfCoverReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" && r.Body != nil {
		var req struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req) == nil {
			id = strings.TrimSpace(req.ID)
		}
	}
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	ctx, err := a.shelfContext(r.Context(), "set_shelf_cover", id)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if err := a.acquireOpLock(ctx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	if isLegadoRunningFn() && !isValidLegadoBookID(id) {
		writeJSONError(w, 409, "无效的书籍 ID")
		return
	}
	if err := setNativeCover(ctx, a.root, id, nil); err != nil {
		writeWorkerOpError(w, err)
		return
	}

	a.invalidateStatusCache()
	items, _ := ReadLegadoShelfLive(r.Context(), a.root)
	var updated *ShelfBook
	for i := range items {
		if items[i].ID == id {
			updated = &items[i]
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"book":        updated,
		"syncWarning": a.noteShelfEdit(id, editFields{reset: true}),
	})
}

func (a *App) handleShelfRefreshCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		ID        string   `json:"id"`
		IDs       []string `json:"ids"`
		AllOnline bool     `json:"allOnline"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	if isLegadoRunningFn() && (req.AllOnline || len(req.IDs) > 0 || strings.TrimSpace(req.ID) == "") {
		writeJSONError(w, 409, "开源阅读运行中只支持单本刷新")
		return
	}
	ctx, err := a.shelfContext(r.Context(), "refresh_shelf_catalog", strings.TrimSpace(req.ID))
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if err := a.acquireOpLock(ctx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	shelf := ReadLegadoShelf(a.root)
	shelfMap := make(map[string]ShelfBook, len(shelf))
	for _, b := range shelf {
		shelfMap[b.ID] = b
	}

	var targets []ShelfBook
	if strings.TrimSpace(req.ID) != "" {
		if b, ok := shelfMap[strings.TrimSpace(req.ID)]; ok && !b.IsLocal {
			targets = append(targets, b)
		}
	} else if len(req.IDs) > 0 {
		seen := make(map[string]bool)
		for _, raw := range req.IDs {
			id := strings.TrimSpace(raw)
			if b, ok := shelfMap[id]; ok && !b.IsLocal && !seen[id] {
				seen[id] = true
				targets = append(targets, b)
			}
		}
	} else if req.AllOnline {
		for _, b := range shelf {
			if !b.IsLocal {
				targets = append(targets, b)
			}
		}
	}

	if len(targets) == 0 {
		writeJSONError(w, http.StatusBadRequest, "没有可刷新目录的在线书籍")
		return
	}
	if len(targets) > 30 {
		targets = targets[:30]
	}

	_, bookMap, err := fetchWorkerShelfView(ctx, a.root)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	type catalogResult struct {
		ID                string `json:"id"`
		Name              string `json:"name"`
		Status            string `json:"status"`
		UnreadChapters    int    `json:"unreadChapters"`
		LimitedSource     bool   `json:"limitedSource,omitempty"`
		RetryAfterSeconds int    `json:"retryAfterSeconds,omitempty"`
		NextCheckAt       string `json:"nextCheckAt,omitempty"`
		Error             string `json:"error,omitempty"`
	}
	isBatch := req.AllOnline
	results := make([]catalogResult, 0, len(targets))
	checked, updated, failed, skipped, limited := 0, 0, 0, 0, 0

	for _, b := range targets {
		if ctx.Err() != nil {
			break
		}
		wb, ok := bookMap[b.ID]
		if !ok || wb.Binding == "" {
			if ctx.Value(shelfRequestKey{}) != nil {
				writeWorkerOpError(w, liveBlocked("书架已变化，请刷新后重试"))
				return
			}
			failed++
			results = append(results, catalogResult{ID: b.ID, Name: b.Name, Status: "failed", Error: "缺少绑定信息"})
			continue
		}
		if isBatch && (b.SkipShelfRefresh || wb.SkipShelfRefresh) {
			skipped++
			results = append(results, catalogResult{ID: b.ID, Name: b.Name, Status: "skipped"})
			continue
		}
		rawRes, opErr := runAndDecodeWorkerOp(ctx, a.root, map[string]any{
			"op":      "refresh_shelf_catalog",
			"id":      b.ID,
			"binding": wb.Binding,
			"batch":   isBatch,
		}, 30*time.Second)
		if opErr != nil {
			if ctx.Value(shelfRequestKey{}) != nil || shouldFallbackWorkerToLocal(opErr) {
				writeWorkerOpError(w, opErr)
				return
			}
			failed++
			results = append(results, catalogResult{ID: b.ID, Name: b.Name, Status: "failed", Error: opErr.Error()})
			continue
		}
		checked++
		var parsed map[string]any
		_ = json.Unmarshal(rawRes, &parsed)
		unread := readIntField(parsed, "unreadChapters", "unread", "added")
		status := firstNonEmptyStr(parsed, "status")
		limitedSource, _ := parsed["limitedSource"].(bool)
		retryAfter := readIntField(parsed, "retryAfterSeconds")
		nextCheckAt := firstNonEmptyStr(parsed, "nextCheckAt")
		if status == "limited" || status == "rate_limited" {
			limitedSource = true
		}
		if ctx.Value(shelfRequestKey{}) != nil && status != "refreshed" && !limitedSource {
			writeWorkerOpError(w, liveBlocked("书籍已变化或目录未刷新，请刷新书架后重试"))
			return
		}
		if limitedSource {
			status = "limited"
			limited++
		} else if unread > 0 || status == "updated" || status == "refreshed" {
			if unread > 0 {
				updated++
			}
		}
		if status == "" {
			status = "ok"
		}
		results = append(results, catalogResult{
			ID:                b.ID,
			Name:              b.Name,
			Status:            status,
			UnreadChapters:    unread,
			LimitedSource:     limitedSource,
			RetryAfterSeconds: retryAfter,
			NextCheckAt:       nextCheckAt,
		})
	}

	a.invalidateStatusCache()
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"checked": checked,
		"updated": updated,
		"failed":  failed,
		"skipped": skipped,
		"limited": limited,
		"results": results,
		"items":   items,
		"groups":  groups,
	})
}

func (a *App) handleShelfSwitchSources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !a.beginShelfAction(w) {
		return
	}

	var req struct {
		ID           string `json:"id"`
		SourceOffset int    `json:"sourceOffset"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}
	ctx, err := a.shelfContext(r.Context(), "switch_sources", id)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	if err := a.acquireOpLock(ctx, 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	workerReq := map[string]any{
		"op": "switch_sources",
		"id": id,
	}
	if req.SourceOffset > 0 {
		workerReq["sourceOffset"] = req.SourceOffset
	}
	timeout := 30 * time.Second
	if ctx.Value(shelfRequestKey{}) != nil {
		// One explicit page, with native concurrency limited to four sources.
		timeout = 28 * time.Second
	}
	rawRes, err := runAndDecodeWorkerOp(ctx, a.root, workerReq, timeout)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed struct {
		Books              []json.RawMessage `json:"books"`
		Choices            []json.RawMessage `json:"choices"`
		Items              []json.RawMessage `json:"items"`
		Sources            []json.RawMessage `json:"sources"`
		Total              int               `json:"total"`
		Successful         int               `json:"successful"`
		Failed             int               `json:"failed"`
		Unfinished         int               `json:"unfinished"`
		Truncated          bool              `json:"truncated"`
		WebViewRequired    int               `json:"webViewRequired"`
		JSTimedOut         int               `json:"jsTimedOut"`
		LoginRequired      int               `json:"loginRequired"`
		OversizedResponses int               `json:"oversizedResponses"`
		RateLimited        int               `json:"rateLimited"`
		NextSourceOffset   int               `json:"nextSourceOffset"`
	}
	if err := json.Unmarshal(rawRes, &parsed); err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("解析换源列表失败: %v", err))
		return
	}
	rawList := parsed.Books
	if len(rawList) == 0 {
		rawList = parsed.Choices
	}
	if len(rawList) == 0 {
		rawList = parsed.Items
	}
	if len(rawList) == 0 {
		rawList = parsed.Sources
	}

	type switchSourceChoice struct {
		Source      string `json:"source"`
		SourceName  string `json:"sourceName"`
		BookURL     string `json:"bookUrl"`
		TocURL      string `json:"tocUrl,omitempty"`
		Name        string `json:"name,omitempty"`
		Author      string `json:"author,omitempty"`
		LastChapter string `json:"lastChapter,omitempty"`
		WordCount   string `json:"wordCount,omitempty"`
	}
	choices := make([]switchSourceChoice, 0, len(rawList))
	for _, rc := range rawList {
		var m map[string]any
		if json.Unmarshal(rc, &m) != nil || m == nil {
			continue
		}
		src := firstNonEmptyStr(m, "source", "bookSourceUrl", "url")
		if src == "" {
			continue
		}
		srcName := firstNonEmptyStr(m, "sourceName", "bookSourceName")
		if srcName == "" {
			srcName = src
		}
		choices = append(choices, switchSourceChoice{
			Source:      src,
			SourceName:  srcName,
			BookURL:     firstNonEmptyStr(m, "bookUrl", "url"),
			TocURL:      firstNonEmptyStr(m, "tocUrl"),
			Name:        firstNonEmptyStr(m, "name"),
			Author:      firstNonEmptyStr(m, "author"),
			LastChapter: firstNonEmptyStr(m, "lastChapter", "latestChapter"),
			WordCount:   firstNonEmptyStr(m, "wordCount"),
		})
	}

	stats := SearchBatchStats{
		Total:              parsed.Total,
		Successful:         parsed.Successful,
		Failed:             parsed.Failed,
		Unfinished:         parsed.Unfinished,
		Truncated:          parsed.Truncated,
		WebViewRequired:    parsed.WebViewRequired,
		JSTimedOut:         parsed.JSTimedOut,
		LoginRequired:      parsed.LoginRequired,
		OversizedResponses: parsed.OversizedResponses,
		RateLimited:        parsed.RateLimited,
	}

	hasMore := parsed.NextSourceOffset > 0 && parsed.NextSourceOffset > req.SourceOffset
	nextOffset := 0
	if hasMore {
		nextOffset = parsed.NextSourceOffset
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"items":            choices,
		"total":            parsed.Total,
		"stats":            stats,
		"nextSourceOffset": nextOffset,
		"hasMore":          hasMore,
	})
}

func (a *App) handleShelfBatchSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		IDs    []string `json:"ids"`
		Source string   `json:"source"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" || len(req.IDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "请选择目标书源与待换源书籍")
		return
	}
	if len(req.IDs) > 30 {
		writeJSONError(w, http.StatusBadRequest, "单次批量换源最多支持 30 本书籍")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再批量换源",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	shelf := ReadLegadoShelf(a.root)
	shelfMap := make(map[string]ShelfBook, len(shelf))
	for _, b := range shelf {
		shelfMap[b.ID] = b
	}
	_, bookMap, err := fetchWorkerShelfView(r.Context(), a.root)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	_ = os.MkdirAll(progressDir, 0o755)
	type switchResult struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	results := make([]switchResult, 0, len(req.IDs))
	switched, skipped, failed := 0, 0, 0

	for _, rawID := range req.IDs {
		id := strings.TrimSpace(rawID)
		b, ok := shelfMap[id]
		if !ok {
			failed++
			results = append(results, switchResult{ID: id, Status: "failed", Error: "未找到书籍"})
			continue
		}
		if b.IsLocal {
			skipped++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "skipped", Error: "本地书籍不支持换源"})
			continue
		}
		wb, ok := bookMap[id]
		if !ok || wb.Binding == "" {
			failed++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: "缺少绑定信息"})
			continue
		}
		rawRes, opErr := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
			"op":       "batch_switch_book",
			"id":       id,
			"binding":  wb.Binding,
			"source":   source,
			"progress": progressDir,
		}, 35*time.Second)
		if opErr != nil {
			if shouldFallbackWorkerToLocal(opErr) {
				writeWorkerOpError(w, opErr)
				return
			}
			failed++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: opErr.Error()})
			continue
		}
		var parsed map[string]any
		_ = json.Unmarshal(rawRes, &parsed)
		st := strings.ToLower(firstNonEmptyStr(parsed, "status"))
		if sw, hasSw := parsed["switched"].(bool); hasSw && !sw && st == "" {
			st = "skipped"
		}
		switch st {
		case "", "switched", "unread":
			switched++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "switched"})
		case "same":
			skipped++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "skipped", Error: "已在目标书源"})
		case "local":
			skipped++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "skipped", Error: "本地书籍不支持换源"})
		case "skipped", "unchanged":
			skipped++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: st, Error: firstNonEmptyStr(parsed, "message", "error")})
		case "unmatched":
			failed++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: "目标书源未找到匹配书籍"})
		case "multiple":
			failed++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: "目标书源存在多个候选，需在 Kindle 端手动选择"})
		case "position":
			failed++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: "无法自动对齐当前章节，需在 Kindle 端手动选择"})
		case "changed":
			failed++
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: "书架条目已变化，请刷新后重试"})
		default:
			failed++
			errMsg := firstNonEmptyStr(parsed, "message", "error")
			if errMsg == "" {
				errMsg = "换源失败 (" + st + ")"
			}
			results = append(results, switchResult{ID: id, Name: b.Name, Status: "failed", Error: errMsg})
		}
	}

	a.invalidateStatusCache()
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"switched": switched,
		"skipped":  skipped,
		"failed":   failed,
		"results":  results,
		"items":    items,
		"groups":   groups,
	})
}

type switchTarget struct {
	Source  string `json:"source"`
	BookURL string `json:"bookUrl"`
	TocURL  string `json:"tocUrl,omitempty"`
}

type switchChapterItem struct {
	Index int    `json:"index"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

func (a *App) handleShelfSwitchPrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		ID        string `json:"id"`
		Source    string `json:"source"`
		BookURL   string `json:"bookUrl"`
		AutoApply *bool  `json:"autoApply"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	id := strings.TrimSpace(req.ID)
	source := strings.TrimSpace(req.Source)
	bookURL := strings.TrimSpace(req.BookURL)
	if id == "" || source == "" || bookURL == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID、目标书源或书籍地址")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再换源",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	_ = os.MkdirAll(progressDir, 0o755)

	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":       "prepare_switch",
		"id":       id,
		"source":   source,
		"url":      bookURL,
		"progress": progressDir,
	}, 35*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var parsed struct {
		Target struct {
			Source  string `json:"source"`
			BookURL string `json:"bookUrl"`
			TocURL  string `json:"tocUrl"`
		} `json:"target"`
		Chapters []struct {
			Title string `json:"title"`
			Name  string `json:"name"`
			URL   string `json:"url"`
			Href  string `json:"href"`
		} `json:"chapters"`
		Suggested *int `json:"suggested"`
	}
	if err := json.Unmarshal(rawRes, &parsed); err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("解析目标书源目录失败: %v", err))
		return
	}

	target := switchTarget{
		Source:  strings.TrimSpace(parsed.Target.Source),
		BookURL: strings.TrimSpace(parsed.Target.BookURL),
		TocURL:  strings.TrimSpace(parsed.Target.TocURL),
	}
	if target.Source == "" {
		target.Source = source
	}
	if target.BookURL == "" {
		target.BookURL = bookURL
	}

	chapters := make([]switchChapterItem, 0, len(parsed.Chapters))
	for _, rc := range parsed.Chapters {
		u := strings.TrimSpace(rc.URL)
		if u == "" {
			u = strings.TrimSpace(rc.Href)
		}
		if u == "" {
			continue
		}
		title := strings.TrimSpace(rc.Title)
		if title == "" {
			title = strings.TrimSpace(rc.Name)
		}
		if title == "" {
			title = fmt.Sprintf("第 %d 章", len(chapters)+1)
		}
		chapters = append(chapters, switchChapterItem{
			Index: len(chapters),
			Title: title,
			URL:   u,
		})
	}
	if len(chapters) == 0 {
		writeJSONError(w, http.StatusBadGateway, "目标书源目录为空（书源可能已失效或被反爬）")
		return
	}

	autoApply := true
	if req.AutoApply != nil {
		autoApply = *req.AutoApply
	}
	hasSuggested := parsed.Suggested != nil && *parsed.Suggested >= 0 && *parsed.Suggested < len(chapters)
	if autoApply && hasSuggested {
		_, bookMap, err := fetchWorkerShelfView(r.Context(), a.root)
		if err != nil {
			writeWorkerOpError(w, err)
			return
		}
		wb, ok := bookMap[id]
		if !ok || wb.Binding == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少绑定信息")
			return
		}
		idx := *parsed.Suggested
		if _, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
			"op":      "read_switch",
			"id":      id,
			"binding": wb.Binding,
			"target": map[string]any{
				"source":  target.Source,
				"bookUrl": target.BookURL,
				"tocUrl":  target.TocURL,
			},
			"chapter":  chapters[idx].URL,
			"progress": progressDir,
			"manual":   false,
		}, 35*time.Second); err != nil {
			writeWorkerOpError(w, err)
			return
		}
		a.invalidateStatusCache()
		items, groups := ReadLegadoShelfLive(r.Context(), a.root)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"switched":     true,
			"chapterIndex": idx,
			"chapterTitle": chapters[idx].Title,
			"items":        items,
			"groups":       groups,
		})
		return
	}

	suggestedIdx := -1
	if hasSuggested {
		suggestedIdx = *parsed.Suggested
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"switched":     false,
		"needsChapter": true,
		"target":       target,
		"chapters":     chapters,
		"suggested":    suggestedIdx,
	})
}

func (a *App) handleShelfSwitchApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		ID           string       `json:"id"`
		Target       switchTarget `json:"target"`
		Chapter      string       `json:"chapter"`
		ChapterTitle string       `json:"chapterTitle"`
		Manual       *bool        `json:"manual"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	id := strings.TrimSpace(req.ID)
	req.Target.Source = strings.TrimSpace(req.Target.Source)
	req.Target.BookURL = strings.TrimSpace(req.Target.BookURL)
	req.Target.TocURL = strings.TrimSpace(req.Target.TocURL)
	chapter := strings.TrimSpace(req.Chapter)
	if id == "" || req.Target.Source == "" || req.Target.BookURL == "" || chapter == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID、目标书源或章节信息")
		return
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再换源",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	_, bookMap, err := fetchWorkerShelfView(r.Context(), a.root)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}
	wb, ok := bookMap[id]
	if !ok || wb.Binding == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少绑定信息")
		return
	}

	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	_ = os.MkdirAll(progressDir, 0o755)

	manual := true
	if req.Manual != nil {
		manual = *req.Manual
	}
	if _, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":      "read_switch",
		"id":      id,
		"binding": wb.Binding,
		"target": map[string]any{
			"source":  req.Target.Source,
			"bookUrl": req.Target.BookURL,
			"tocUrl":  req.Target.TocURL,
		},
		"chapter":  chapter,
		"progress": progressDir,
		"manual":   manual,
	}, 35*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}

	a.invalidateStatusCache()
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"switched":     true,
		"chapterTitle": strings.TrimSpace(req.ChapterTitle),
		"items":        items,
		"groups":       groups,
	})
}

func (a *App) handleShelfExchangePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	tmp := filepath.Join(inboxDir, fmt.Sprintf(".exchange-%d.tmp", time.Now().UnixNano()))
	origName, _, err := streamUploadToFile(r, tmp)
	if err != nil {
		_ = os.Remove(tmp)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(r.FormValue("mode")))
	}
	action := "preview"
	if mode == "history" {
		action = "preview_history"
	} else {
		mode = "shelf"
	}
	safeName := sanitizeUploadFilename(origName)
	ext := strings.ToLower(filepath.Ext(safeName))
	if safeName == "" || (ext != ".json" && ext != ".zip") {
		_ = os.Remove(tmp)
		writeJSONError(w, http.StatusBadRequest, "仅支持 Android 导出的 .json（books.json）或 .zip（legado-backup.zip）")
		return
	}
	dst := filepath.Join(inboxDir, safeName)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "文件已上传到 inbox/" + safeName + "，请先退出开源阅读后再解析预览",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":       "shelf_exchange",
		"inbox":    inboxDir,
		"progress": progressDir,
		"exchange": map[string]any{
			"action": action,
			"file":   safeName,
		},
	}, 45*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var preview map[string]any
	if err := json.Unmarshal(rawRes, &preview); err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("解析互通预览结果失败: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"mode":    mode,
		"file":    safeName,
		"preview": preview,
	})
}

func (a *App) handleShelfExchangeApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		File  string `json:"file"`
		Token string `json:"token"`
		Mode  string `json:"mode"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}
	safeFile := sanitizeUploadFilename(req.File)
	token := strings.TrimSpace(req.Token)
	if safeFile == "" || token == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 file 或预览确认 token")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	action := "apply"
	if mode == "history" {
		action = "apply_history"
	} else {
		mode = "shelf"
	}
	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再导入书架备份",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox")
	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":       "shelf_exchange",
		"inbox":    inboxDir,
		"progress": progressDir,
		"exchange": map[string]any{
			"action": action,
			"file":   safeFile,
			"token":  token,
		},
	}, 60*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var applyRes map[string]any
	_ = json.Unmarshal(rawRes, &applyRes)
	a.invalidateStatusCache()
	items, groups := ReadLegadoShelfLive(r.Context(), a.root)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": applyRes,
		"items":  items,
		"groups": groups,
	})
}

func (a *App) handleShelfExchangeExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	if isLegadoRunningFn() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "legado_running",
			"error": "开源阅读运行中，请先退出后再导出互通文件",
		})
		return
	}
	if err := a.acquireOpLock(r.Context(), 2*time.Second); err != nil {
		writeWorkerOpError(w, err)
		return
	}
	defer a.opMu.Unlock()

	var req struct {
		AnnotationsOnly bool   `json:"annotationsOnly"`
		Mode            string `json:"mode"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
	}
	action := "export"
	switch strings.ToLower(strings.TrimSpace(req.Mode)) {
	case "history":
		action = "export_history"
	case "annotations":
		action = "export_annotations"
	default:
		if req.AnnotationsOnly {
			action = "export_annotations"
		}
	}

	inboxDir := filepath.Join(a.root, "kindle-legado", "inbox")
	progressDir := filepath.Join(a.root, "kindle-legado", "data", "progress")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rawRes, err := runAndDecodeWorkerOp(r.Context(), a.root, map[string]any{
		"op":       "shelf_exchange",
		"inbox":    inboxDir,
		"progress": progressDir,
		"exchange": map[string]any{
			"action": action,
		},
	}, 45*time.Second)
	if err != nil {
		writeWorkerOpError(w, err)
		return
	}

	var exportRes map[string]any
	_ = json.Unmarshal(rawRes, &exportRes)

	type exportedFile struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	var candidates []string
	switch action {
	case "export_history":
		candidates = []string{"kindle-reading-history.zip"}
	case "export_annotations":
		candidates = []string{"kindle-legado-annotations.zip", "kindle-legado-annotations-pending.json"}
	default:
		candidates = []string{"kindle-legado-backup.zip", "kindle-books.json"}
	}
	var files []exportedFile
	for _, fname := range candidates {
		if info, statErr := os.Stat(filepath.Join(inboxDir, fname)); statErr == nil && !info.IsDir() {
			files = append(files, exportedFile{Name: fname, Size: info.Size()})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"files":  files,
		"result": exportRes,
	})
}

func (a *App) handleShelfExchangeDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	name := sanitizeUploadFilename(r.URL.Query().Get("file"))
	switch name {
	case "kindle-legado-backup.zip", "kindle-books.json", "kindle-legado-annotations.zip", "kindle-legado-annotations-pending.json", "kindle-reading-history.zip":
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持下载该文件")
		return
	}
	p := filepath.Join(a.root, "kindle-legado", "inbox", name)
	if !fileExists(p) {
		writeJSONError(w, http.StatusNotFound, "导出文件不存在，请先点击导出")
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}
