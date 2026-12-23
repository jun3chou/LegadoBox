package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
)

var errLANConflict = errors.New("两端均有独立修改，已保留双方内容")

const lanMergeLimit = 2 << 20

// Only merge recognizable, individually versioned records. In particular,
// never infer a revision from chapter number, byte offset, file mtime, or
// the ordering of hashes. The worker owns unknown schemas and binary data.
func mergeLANJSON(path string, left, right []byte) ([]byte, error) {
	if len(left) > lanMergeLimit || len(right) > lanMergeLimit || !strings.HasSuffix(strings.ToLower(path), ".json") {
		return nil, errLANConflict
	}
	if path == editsPath {
		return mergeShelfChanges(left, right)
	}
	if path == phoneStatsPath {
		return mergeLANStats(left, right)
	}
	decode := func(b []byte) (map[string]any, error) {
		var v map[string]any
		if !json.Valid(b) {
			return nil, errLANConflict
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if d.Decode(&v) != nil || v == nil {
			return nil, errLANConflict
		}
		return v, nil
	}
	l, e := decode(left)
	if e != nil {
		return nil, e
	}
	r, e := decode(right)
	if e != nil {
		return nil, e
	}
	field := ""
	if lanProgressFile(path, l, r) {
		field = "progress"
	}
	annotations := path == lanAnnotationsPath && l["version"] == json.Number("1") && r["version"] == json.Number("1")
	v, e := mergeLANValue(field, l, r, 0, annotations)
	if e != nil {
		return nil, e
	}
	if reflect.DeepEqual(l, r) && bytes.Compare(left, right) > 0 {
		return right, nil
	}
	if reflect.DeepEqual(v, l) {
		return left, nil
	}
	if reflect.DeepEqual(v, r) {
		return right, nil
	}
	return marshalLANMerge(v)
}
func marshalLANMerge(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if len(b) > lanMergeLimit {
		return nil, errLANConflict
	}
	return b, e
}
func mergeLANValue(field string, left, right any, depth int, annotations bool) (any, error) {
	if depth > 12 {
		return nil, errLANConflict
	}
	if reflect.DeepEqual(left, right) {
		return left, nil
	}
	if field == "books" {
		x, xok := left.([]any)
		y, yok := right.([]any)
		if xok && yok {
			out := make([]any, 0, len(x))
			seen := map[string]int{}
			for _, set := range [][]any{x, y} {
				local := map[string]bool{}
				for _, raw := range set {
					rec, _ := raw.(map[string]any)
					id, _ := rec["id"].(string)
					if id == "" || local[id] {
						return nil, errLANConflict
					}
					local[id] = true
					if i, ok := seen[id]; ok {
						v, e := mergeLANValue("book", out[i], raw, depth+1, annotations)
						if e != nil {
							return nil, e
						}
						out[i] = v
					} else {
						seen[id] = len(out)
						out = append(out, raw)
					}
				}
			}
			return out, nil
		}
	}
	x, xok := left.(map[string]any)
	y, yok := right.(map[string]any)
	if !xok || !yok {
		return nil, errLANConflict
	}
	if annotations && field == "marks" && depth == 3 {
		return mergeLANMarks(x, y)
	}
	for _, key := range []string{"id", "bookId", "bookUrl", "version"} {
		if !reflect.DeepEqual(x[key], y[key]) {
			return nil, errLANConflict
		}
	}
	// A revision/value register includes false/null (unpin and removal).
	// Reading position records can move backwards intentionally.
	_, reg := x["value"]
	_, reg2 := y["value"]
	_, chapter := x["chapter"]
	_, chapter2 := y["chapter"]
	_, pos := x["position"]
	_, pos2 := y["position"]
	if (reg && reg2) || (chapter && chapter2) || (pos && pos2) || field == "progress" {
		keys := []string{"updatedAt", "durChapterTime", "timestamp", "revision"}
		if reg && reg2 {
			keys = []string{"revision"}
		}
		for _, k := range keys {
			if x[k] == nil && y[k] == nil {
				continue
			}
			l, _ := x[k].(json.Number)
			r, _ := y[k].(json.Number)
			a, e1 := strconv.ParseInt(l.String(), 10, 64)
			b, e2 := strconv.ParseInt(r.String(), 10, 64)
			if e1 != nil || e2 != nil || a <= 0 || b <= 0 || a == b {
				return nil, errLANConflict
			}
			if a > b {
				return left, nil
			}
			return right, nil
		}
	}
	out := map[string]any{}
	collection := field == "books" || field == "groups" || field == "members" || field == "pins" || field == "member" || field == "positions"
	for k, v := range x {
		w, ok := y[k]
		if !ok {
			if !collection {
				return nil, errLANConflict
			}
			out[k] = v
			continue
		}
		child := k
		if collection {
			child = "record"
			if field == "members" {
				child = "member"
			}
		}
		merged, e := mergeLANValue(child, v, w, depth+1, annotations)
		if e != nil {
			return nil, e
		}
		out[k] = merged
	}
	for k, v := range y {
		if _, ok := x[k]; !ok {
			if !collection {
				return nil, errLANConflict
			}
			out[k] = v
		}
	}
	if field == "positions" && len(out) > 8 {
		return nil, errLANConflict
	}
	return out, nil
}

// The worker normally uses If-Match. For an unconditional PUT of a known
// position format, force a re-read if the body would regress any record.
// Do not rewrite the worker's response body, reserved fields or ETag.
func (a *App) checkPositionPut(it WebDavManifestItem, stage, sum string, n int64) error {
	if it.Deleted || it.SHA256 == "" || it.SHA256 == sum || it.Size > lanMergeLimit || n > lanMergeLimit || !strings.HasSuffix(strings.ToLower(it.RelPath), ".json") {
		return nil
	}
	before, e := readLANRecord(a.lanPath(it.RelPath), it.SHA256)
	if e != nil {
		return e
	}
	incoming, e := readLANRecord(stage, sum)
	if e != nil {
		return e
	}
	merged, e := mergeLANJSON(it.RelPath, before, incoming)
	if e != nil {
		return nil
	} // opaque documents remain under native WebDAV control
	if !bytes.Equal(merged, incoming) {
		var previous, proposed any
		if json.Unmarshal(merged, &previous) != nil || json.Unmarshal(incoming, &proposed) != nil || !reflect.DeepEqual(previous, proposed) {
			return errLANChanged
		}
	}
	return nil
}

// Independent native libraries may already have different display text
// and thumbnails before the first pairing. Reconcile only the fields for
// which this same transaction carries explicit Box edits. Positions still
// pass through the native merge and incompatible bindings still fail.
func reconcileShelfCache(path string, left, right []byte, edits shelfChanges) ([]byte, error) {
	if path == editsDir+"shelf_covers_v1.json" {
		var x, y map[string]string
		if json.Unmarshal(left, &x) != nil || json.Unmarshal(right, &y) != nil || x == nil || y == nil {
			return nil, errLANConflict
		}
		for _, m := range []map[string]string{x, y} {
			for k, v := range m {
				if !validSum(k) || !validSum(v) {
					return nil, errLANConflict
				}
			}
		}
		for k, v := range y {
			if old := x[k]; old != "" && old != v {
				b := rawShelfEntry{BookURL: "local://" + k}
				if edits[editKey(b)].Cover.Revision == 0 {
					return nil, errLANConflict
				}
				// Both immutable thumbnails survive. Keep a stable fallback for
				// older readers; Box applies the selected image from the edit index.
				v = min(v, old)
			}
			x[k] = v
		}
		return marshalLANMerge(x)
	}
	if path != editsDir+"library_v1.json" || len(edits) == 0 {
		return nil, errLANConflict
	}
	parse := func(raw []byte) map[string]any {
		var doc map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if !json.Valid(raw) || dec.Decode(&doc) != nil || doc["version"] != json.Number("1") {
			return nil
		}
		return doc
	}
	x, y := parse(left), parse(right)
	a, _ := x["books"].(map[string]any)
	b, _ := y["books"].(map[string]any)
	if a == nil || b == nil {
		return nil, errLANConflict
	}
	for id, v := range a {
		l, _ := v.(map[string]any)
		r, _ := b[id].(map[string]any)
		binding, _ := l["binding"].(map[string]any)
		src, _ := binding["source"].(string)
		url, _ := binding["bookUrl"].(string)
		if src == "" || url == "" || !reflect.DeepEqual(binding, r["binding"]) {
			continue
		}
		edit := edits[editKey(rawShelfEntry{Source: src, BookURL: url})]
		for field, value := range map[string]shelfValue{"name": edit.Name, "author": edit.Author} {
			if value.Revision != 0 && !reflect.DeepEqual(l[field], r[field]) {
				l[field], r[field] = value.Value, value.Value
			}
		}
	}
	v, e := mergeLANValue("", x, y, 0, false)
	if e != nil {
		return nil, e
	}
	return marshalLANMerge(v)
}
