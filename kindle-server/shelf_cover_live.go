package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const nativeCoverLimit = 8 << 20

func customCoverDir(root string) string {
	return filepath.Join(filepath.Dir(shelfStatePath(root)), "covers")
}
func nativeCoverPath(root, name string) string {
	id, ok := strings.CutSuffix(name, ".img")
	if !ok || !isValidLegadoBookID(id) {
		return ""
	}
	path := filepath.Join(customCoverDir(root), name)
	if fi, e := os.Lstat(path); e == nil && fi.Mode().IsRegular() && fi.Size() > 0 && fi.Size() <= nativeCoverLimit {
		return path
	}
	return ""
}

// Keep the original cover in kindle-shelf.json. The reader overlays its
// custom image and records cover_edits_v1 itself, including resets.
func setNativeCover(ctx context.Context, root, id string, data []byte) error {
	inbox := filepath.Join(root, "kindle-legado", "inbox")
	edit := map[string]any{"action": "reset"}
	want := "reset"
	if data != nil {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (format != "jpeg" && format != "png") || len(data) > nativeCoverLimit || cfg.Height < 2 || cfg.Width < 2 || cfg.Width > nativeCoverLimit/cfg.Height {
			return &workerOpError{Status: 400, Msg: "请使用 8 MiB 以内的 JPG 或 PNG 图片，且不超过 8388608 像素"}
		}
		dir := filepath.Join(inbox, "covers")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		if info, e := os.Lstat(dir); e != nil || !info.IsDir() {
			return liveBlocked("封面目录异常")
		}
		f, err := os.CreateTemp(dir, "box-edit-*."+format)
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		edit = map[string]any{"action": "choose", "name": filepath.Base(f.Name())}
		want = "saved"
	}
	refs, err := resolveWorkerBookRefs(ctx, root, []string{id})
	if err != nil {
		return err
	}
	raw, err := runAndDecodeWorkerOp(ctx, root, map[string]any{"op": "set_shelf_cover", "id": id, "binding": refs[0]["binding"], "inbox": inbox, "edit": edit}, 20*time.Second)
	if err != nil {
		return err
	}
	if ReadLegadoVersion(root) != "0.7.1" {
		return nil
	}
	var result struct{ Status, CoverFile string }
	if json.Unmarshal(raw, &result) != nil {
		return liveBlocked("无法确认封面状态，请刷新书架")
	}
	if result.Status == "invalid_image" {
		return &workerOpError{Status: 400, Msg: "原生阅读无法识别此图片"}
	}
	hasCustom := nativeCoverPath(root, id+".img") != ""
	if result.Status != want || hasCustom != (data != nil) || data != nil && result.CoverFile != id+".img" {
		return liveBlocked("封面未更新，请刷新书架后重试")
	}
	return nil
}

// Status, automatic receipt generation and statistics also read the shelf.
// Only interactive shelf responses need the extra cover directory lookup.
func overlayCustomCover(root string, b *ShelfBook) {
	if name := b.ID + ".img"; nativeCoverPath(root, name) != "" {
		b.CoverFile, b.HasCover = name, true
	}
}

func shelfForDisplay(root string) ([]ShelfBook, []ShelfGroup) {
	books, groups := ReadLegadoShelfWithMeta(root)
	entries, _ := os.ReadDir(customCoverDir(root))
	if len(entries) > 0 {
		custom := map[string]bool{}
		for _, e := range entries {
			custom[e.Name()] = e.Type().IsRegular()
		}
		for i := range books {
			if custom[books[i].ID+".img"] {
				overlayCustomCover(root, &books[i])
			}
		}
	}
	return books, groups
}
