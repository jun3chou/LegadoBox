package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

var isLegadoRunningFn = platformIsLegadoRunning

type manifestDoc struct {
	Files map[string]struct {
		Bytes  int64  `json:"bytes"`
		Mode   string `json:"mode"`
		Sha256 string `json:"sha256"`
	} `json:"files"`
}

type UpdateResult struct {
	OK           bool     `json:"ok"`
	OldVersion   string   `json:"oldVersion"`
	NewVersion   string   `json:"newVersion"`
	BackupName   string   `json:"backupName"`
	FilesUpdated int      `json:"filesUpdated"`
	Preserved    []string `json:"preserved"`
	Message      string   `json:"message"`
}

type RollbackResult struct {
	OK              bool   `json:"ok"`
	RestoredVersion string `json:"restoredVersion"`
	BackupName      string `json:"backupName"`
	Message         string `json:"message"`
}

func ReadLegadoVersion(root string) string {
	b, err := os.ReadFile(filepath.Join(root, "kindle-legado", "VERSION"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func ListBackups(root string) []string {
	dir := filepath.Join(root, "kindle-legado-backup")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type item struct {
		name string
		mod  time.Time
	}
	var list []item
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		list = append(list, item{name: ent.Name(), mod: info.ModTime()})
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].mod.Equal(list[j].mod) {
			return list[i].mod.After(list[j].mod)
		}
		return list[i].name > list[j].name
	})
	out := make([]string, len(list))
	for i, it := range list {
		out[i] = it.name
	}
	return out
}

func ApplyLegadoUpdate(root, zipPath string) (UpdateResult, error) {
	if isLegadoRunningFn() {
		return UpdateResult{}, errors.New("检测到开源阅读正在运行，请先在 Kindle 顶部「设置」→「退出开源阅读」后再更新")
	}

	staging := filepath.Join(root, ".kindle-legado-staging")
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return UpdateResult{}, fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)

	filesUpdated, err := unpackAndVerifyUpdateZip(zipPath, staging)
	if err != nil {
		return UpdateResult{}, err
	}

	newKL := filepath.Join(staging, "kindle-legado")
	newVersionBytes, err := os.ReadFile(filepath.Join(newKL, "VERSION"))
	newVersion := strings.TrimSpace(string(newVersionBytes))
	if err != nil || newVersion == "" {
		newVersion = "unknown"
	}

	oldKL := filepath.Join(root, "kindle-legado")
	oldVersion := ReadLegadoVersion(root)
	if oldVersion == "" {
		oldVersion = "none"
	}

	// Preserve existing user data into staging before swapping.
	var preserved []string
	if dirExists(oldKL) {
		if dirExists(filepath.Join(oldKL, "data")) {
			if err := copyDir(filepath.Join(oldKL, "data"), filepath.Join(newKL, "data")); err != nil {
				return UpdateResult{}, fmt.Errorf("迁移 data 目录失败: %w", err)
			}
			preserved = append(preserved, "data/")
		}
		if dirExists(filepath.Join(oldKL, "inbox")) {
			if err := copyDir(filepath.Join(oldKL, "inbox"), filepath.Join(newKL, "inbox")); err != nil {
				return UpdateResult{}, fmt.Errorf("迁移 inbox 目录失败: %w", err)
			}
			preserved = append(preserved, "inbox/")
		}
		if dirExists(filepath.Join(oldKL, "fonts")) {
			customFonts, err := preserveCustomFonts(filepath.Join(oldKL, "fonts"), filepath.Join(newKL, "fonts"))
			if err != nil {
				return UpdateResult{}, fmt.Errorf("迁移自定义字体失败: %w", err)
			}
			if len(customFonts) > 0 {
				preserved = append(preserved, "fonts/"+strings.Join(customFonts, ","))
			}
		}
	}
	if err := os.MkdirAll(filepath.Join(newKL, "inbox", "books"), 0o755); err != nil {
		return UpdateResult{}, fmt.Errorf("创建 inbox/books 失败: %w", err)
	}

	// Back up existing installation before replacing.
	var backupName string
	if dirExists(oldKL) || dirExists(filepath.Join(root, "extensions", "kindle-legado")) {
		backupRoot := filepath.Join(root, "kindle-legado-backup")
		if err := os.MkdirAll(backupRoot, 0o755); err != nil {
			return UpdateResult{}, fmt.Errorf("创建备份目录失败: %w", err)
		}
		backupName = fmt.Sprintf("%s-%s", sanitizeName(oldVersion), time.Now().Format("20060102-150405"))
		backupDir := filepath.Join(backupRoot, backupName)
		if err := backupCurrentLegado(root, backupDir); err != nil {
			return UpdateResult{}, fmt.Errorf("备份当前版本失败: %w", err)
		}
		pruneOldBackups(root, 2)
	}

	// Swap kindle-legado atomically via temp backup path on same filesystem.
	oldTmp := filepath.Join(root, ".kindle-legado-old-tmp")
	_ = os.RemoveAll(oldTmp)
	hadOld := dirExists(oldKL)
	if hadOld {
		if err := os.Rename(oldKL, oldTmp); err != nil {
			return UpdateResult{}, fmt.Errorf("切换旧目录失败: %w", err)
		}
	}
	if err := os.Rename(newKL, oldKL); err != nil {
		if hadOld {
			_ = os.Rename(oldTmp, oldKL)
		}
		return UpdateResult{}, fmt.Errorf("写入新目录失败: %w", err)
	}
	_ = os.RemoveAll(oldTmp)

	// Sync launchers.
	if dirExists(filepath.Join(root, "extensions")) && dirExists(filepath.Join(staging, "extensions", "kindle-legado")) {
		dstExt := filepath.Join(root, "extensions", "kindle-legado")
		_ = os.RemoveAll(dstExt)
		if err := copyDir(filepath.Join(staging, "extensions", "kindle-legado"), dstExt); err != nil {
			return UpdateResult{}, fmt.Errorf("更新 KUAL 入口失败: %w", err)
		}
	}
	if dirExists(filepath.Join(root, "documents")) && dirExists(filepath.Join(staging, "documents")) {
		for _, name := range []string{"开源阅读.sh", "开源阅读恢复.sh"} {
			srcDoc := filepath.Join(staging, "documents", name)
			if fileExists(srcDoc) {
				if err := copyFile(srcDoc, filepath.Join(root, "documents", name), 0o755); err != nil {
					return UpdateResult{}, fmt.Errorf("更新文档入口 %s 失败: %w", name, err)
				}
			}
		}
	}
	if dirExists(filepath.Join(root, "apps")) && dirExists(filepath.Join(staging, "apps", "tech.isword.legado")) {
		dstApp := filepath.Join(root, "apps", "tech.isword.legado")
		_ = os.RemoveAll(dstApp)
		if err := copyDir(filepath.Join(staging, "apps", "tech.isword.legado"), dstApp); err != nil {
			return UpdateResult{}, fmt.Errorf("更新商店卡片失败: %w", err)
		}
	}

	return UpdateResult{
		OK:           true,
		OldVersion:   oldVersion,
		NewVersion:   newVersion,
		BackupName:   backupName,
		FilesUpdated: filesUpdated,
		Preserved:    preserved,
		Message:      fmt.Sprintf("已更新到 %s", newVersion),
	}, nil
}

func RollbackLegado(root, backupName string) (RollbackResult, error) {
	if isLegadoRunningFn() {
		return RollbackResult{}, errors.New("检测到开源阅读正在运行，请先退出后再回退")
	}
	backups := ListBackups(root)
	if len(backups) == 0 {
		return RollbackResult{}, errors.New("没有可用的历史备份")
	}
	if backupName == "" {
		backupName = backups[0]
	} else {
		found := false
		for _, b := range backups {
			if b == backupName {
				found = true
				break
			}
		}
		if !found {
			return RollbackResult{}, fmt.Errorf("找不到备份: %s", backupName)
		}
	}

	backupDir := filepath.Join(root, "kindle-legado-backup", backupName)
	backupKL := filepath.Join(backupDir, "kindle-legado")
	if !dirExists(backupKL) {
		return RollbackResult{}, errors.New("备份目录缺少 kindle-legado 主程序")
	}

	stagingKL := filepath.Join(root, ".kindle-legado-rollback-staging")
	_ = os.RemoveAll(stagingKL)
	if err := copyDir(backupKL, stagingKL); err != nil {
		return RollbackResult{}, fmt.Errorf("准备回退目录失败: %w", err)
	}
	defer os.RemoveAll(stagingKL)

	// Keep current user data if present, falling back to backup's data if missing.
	curKL := filepath.Join(root, "kindle-legado")
	if dirExists(filepath.Join(curKL, "data")) {
		_ = os.RemoveAll(filepath.Join(stagingKL, "data"))
		if err := copyDir(filepath.Join(curKL, "data"), filepath.Join(stagingKL, "data")); err != nil {
			return RollbackResult{}, fmt.Errorf("保留当前 data 失败: %w", err)
		}
	}
	if dirExists(filepath.Join(curKL, "inbox")) {
		_ = os.RemoveAll(filepath.Join(stagingKL, "inbox"))
		if err := copyDir(filepath.Join(curKL, "inbox"), filepath.Join(stagingKL, "inbox")); err != nil {
			return RollbackResult{}, fmt.Errorf("保留当前 inbox 失败: %w", err)
		}
	}

	oldTmp := filepath.Join(root, ".kindle-legado-old-tmp")
	_ = os.RemoveAll(oldTmp)
	hadCur := dirExists(curKL)
	if hadCur {
		if err := os.Rename(curKL, oldTmp); err != nil {
			return RollbackResult{}, fmt.Errorf("切换当前目录失败: %w", err)
		}
	}
	if err := os.Rename(stagingKL, curKL); err != nil {
		if hadCur {
			_ = os.Rename(oldTmp, curKL)
		}
		return RollbackResult{}, fmt.Errorf("恢复备份失败: %w", err)
	}
	_ = os.RemoveAll(oldTmp)

	if dirExists(filepath.Join(root, "extensions")) && dirExists(filepath.Join(backupDir, "extensions", "kindle-legado")) {
		dstExt := filepath.Join(root, "extensions", "kindle-legado")
		_ = os.RemoveAll(dstExt)
		_ = copyDir(filepath.Join(backupDir, "extensions", "kindle-legado"), dstExt)
	}
	if dirExists(filepath.Join(root, "documents")) && dirExists(filepath.Join(backupDir, "documents")) {
		for _, name := range []string{"开源阅读.sh", "开源阅读恢复.sh"} {
			srcDoc := filepath.Join(backupDir, "documents", name)
			if fileExists(srcDoc) {
				_ = copyFile(srcDoc, filepath.Join(root, "documents", name), 0o755)
			}
		}
	}
	if dirExists(filepath.Join(root, "apps")) && dirExists(filepath.Join(backupDir, "apps", "tech.isword.legado")) {
		dstApp := filepath.Join(root, "apps", "tech.isword.legado")
		_ = os.RemoveAll(dstApp)
		_ = copyDir(filepath.Join(backupDir, "apps", "tech.isword.legado"), dstApp)
	}

	ver := ReadLegadoVersion(root)
	return RollbackResult{
		OK:              true,
		RestoredVersion: ver,
		BackupName:      backupName,
		Message:         fmt.Sprintf("已回退到备份 %s (版本 %s)", backupName, ver),
	}, nil
}

const maxUpdateZipDepth = 4

func isAppleDoubleOrMeta(rel string) bool {
	if strings.HasPrefix(rel, "__MACOSX/") {
		return true
	}
	base := rel
	if idx := strings.LastIndexByte(rel, '/'); idx >= 0 {
		base = rel[idx+1:]
	}
	return strings.HasPrefix(base, "._")
}

func cleanDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(dir, 0o755)
		}
		return err
	}
	for _, ent := range entries {
		if err := os.RemoveAll(filepath.Join(dir, ent.Name())); err != nil {
			return err
		}
	}
	return nil
}

func unpackAndVerifyUpdateZip(zipPath, staging string) (int, error) {
	return unpackAndVerifyUpdateZipDepth(zipPath, staging, 0)
}

func unpackAndVerifyUpdateZipDepth(zipPath, staging string, depth int) (int, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, fmt.Errorf("无法打开更新压缩包: %w", err)
	}

	var stripPrefix string
	foundStart := false
	var nestedZips []*zip.File

	for _, f := range zr.File {
		name := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		name = strings.TrimLeft(name, "/")
		if name == "" || isAppleDoubleOrMeta(name) || f.FileInfo().IsDir() {
			continue
		}
		if name == "kindle-legado/start.sh" {
			foundStart = true
			stripPrefix = ""
			break
		}
		if strings.HasSuffix(name, "/kindle-legado/start.sh") {
			foundStart = true
			stripPrefix = strings.TrimSuffix(name, "kindle-legado/start.sh")
			break
		}
		if depth < maxUpdateZipDepth && strings.HasSuffix(strings.ToLower(name), ".zip") {
			nestedZips = append(nestedZips, f)
		}
	}

	if foundStart {
		n, err := extractAndVerifyReader(&zr.Reader, staging, stripPrefix)
		_ = zr.Close()
		return n, err
	}

	if len(nestedZips) > 0 {
		sort.SliceStable(nestedZips, func(i, j int) bool {
			li := strings.ToLower(nestedZips[i].Name)
			lj := strings.ToLower(nestedZips[j].Name)
			bi := strings.HasSuffix(li, "-install.zip")
			bj := strings.HasSuffix(lj, "-install.zip")
			if bi != bj {
				return bi
			}
			return nestedZips[i].UncompressedSize64 > nestedZips[j].UncompressedSize64
		})

		var lastErr error
		for _, cand := range nestedZips {
			tmpFile, err := os.CreateTemp(filepath.Dir(staging), ".legado-inner-*.zip")
			if err != nil {
				_ = zr.Close()
				return 0, fmt.Errorf("创建临时内层包失败: %w", err)
			}
			innerPath := tmpFile.Name()
			_ = tmpFile.Close()

			if err := extractZipEntryToFile(cand, innerPath); err != nil {
				_ = os.Remove(innerPath)
				lastErr = fmt.Errorf("解压内层安装包失败: %w", err)
				continue
			}

			if err := cleanDir(staging); err != nil {
				_ = os.Remove(innerPath)
				_ = zr.Close()
				return 0, fmt.Errorf("清理临时目录失败: %w", err)
			}

			n, err := unpackAndVerifyUpdateZipDepth(innerPath, staging, depth+1)
			_ = os.Remove(innerPath)
			if err == nil {
				_ = zr.Close()
				return n, nil
			}
			if lastErr == nil || !strings.Contains(err.Error(), "缺少 kindle-legado/start.sh") {
				lastErr = err
			}
		}
		_ = zr.Close()
		if lastErr != nil {
			return 0, lastErr
		}
	} else {
		_ = zr.Close()
	}

	return 0, errors.New("压缩包中缺少 kindle-legado/start.sh，请确认选择了正确的 Kindle-Legado 安装包")
}

func extractAndVerifyReader(r *zip.Reader, staging, stripPrefix string) (int, error) {
	var manifest *manifestDoc
	extracted := 0
	hasStart := false

	for _, f := range r.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		rel = strings.TrimLeft(rel, "/")
		if rel == "" || isAppleDoubleOrMeta(rel) {
			continue
		}
		if stripPrefix != "" {
			if !strings.HasPrefix(rel, stripPrefix) {
				continue
			}
			rel = strings.TrimPrefix(rel, stripPrefix)
			if rel == "" {
				continue
			}
		}
		cleanRel := filepath.Clean(filepath.FromSlash(rel))
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			return 0, fmt.Errorf("压缩包包含非法路径: %s", rel)
		}
		dstPath := filepath.Join(staging, cleanRel)

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return 0, err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return 0, err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if err := extractZipEntryWithMode(f, dstPath, mode); err != nil {
			return 0, err
		}
		if rel == "kindle-legado/start.sh" {
			hasStart = true
		}
		if rel == "MANIFEST.json" {
			data, err := os.ReadFile(dstPath)
			if err == nil {
				var m manifestDoc
				if json.Unmarshal(data, &m) == nil && len(m.Files) > 0 {
					manifest = &m
				}
			}
		}
		extracted++
	}

	if !hasStart {
		return 0, errors.New("压缩包中缺少 kindle-legado/start.sh，请确认选择了正确的 Kindle-Legado 安装包")
	}

	if manifest != nil {
		for rel, spec := range manifest.Files {
			cleanRel := filepath.Clean(filepath.FromSlash(rel))
			if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
				continue
			}
			p := filepath.Join(staging, cleanRel)
			info, err := os.Stat(p)
			if err != nil {
				return 0, fmt.Errorf("安装包校验失败，缺少文件: %s", rel)
			}
			if info.IsDir() {
				continue
			}
			if spec.Bytes >= 0 && info.Size() != spec.Bytes {
				return 0, fmt.Errorf("文件大小校验失败 %s: 期望 %d 实际 %d", rel, spec.Bytes, info.Size())
			}
			if spec.Sha256 != "" {
				actualHash, err := fileSha256(p)
				if err != nil {
					return 0, err
				}
				if !strings.EqualFold(actualHash, spec.Sha256) {
					return 0, fmt.Errorf("文件 SHA-256 校验失败: %s", rel)
				}
			}
			if spec.Mode != "" {
				if parsed, err := strconv.ParseUint(spec.Mode, 8, 32); err == nil {
					_ = os.Chmod(p, os.FileMode(parsed))
				}
			}
		}
	}

	return extracted, nil
}

func extractZipEntryToFile(f *zip.File, dst string) error {
	return extractZipEntryWithMode(f, dst, 0o644)
}

func extractZipEntryWithMode(f *zip.File, dst string, mode os.FileMode) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func fileSha256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func preserveCustomFonts(oldFontsDir, newFontsDir string) ([]string, error) {
	if err := os.MkdirAll(newFontsDir, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(oldFontsDir)
	if err != nil {
		return nil, err
	}
	var kept []string
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		dst := filepath.Join(newFontsDir, ent.Name())
		if fileExists(dst) {
			continue
		}
		if err := copyFile(filepath.Join(oldFontsDir, ent.Name()), dst, 0o644); err != nil {
			return nil, err
		}
		kept = append(kept, ent.Name())
	}
	return kept, nil
}

func backupCurrentLegado(root, backupDir string) error {
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return err
	}
	kl := filepath.Join(root, "kindle-legado")
	if dirExists(kl) {
		if err := copyDir(kl, filepath.Join(backupDir, "kindle-legado")); err != nil {
			return err
		}
	}
	extKL := filepath.Join(root, "extensions", "kindle-legado")
	if dirExists(extKL) {
		if err := copyDir(extKL, filepath.Join(backupDir, "extensions", "kindle-legado")); err != nil {
			return err
		}
	}
	for _, name := range []string{"开源阅读.sh", "开源阅读恢复.sh"} {
		src := filepath.Join(root, "documents", name)
		if fileExists(src) {
			if err := os.MkdirAll(filepath.Join(backupDir, "documents"), 0o755); err != nil {
				return err
			}
			if err := copyFile(src, filepath.Join(backupDir, "documents", name), 0o755); err != nil {
				return err
			}
		}
	}
	appKL := filepath.Join(root, "apps", "tech.isword.legado")
	if dirExists(appKL) {
		if err := copyDir(appKL, filepath.Join(backupDir, "apps", "tech.isword.legado")); err != nil {
			return err
		}
	}
	return nil
}

func pruneOldBackups(root string, keep int) {
	backups := ListBackups(root)
	if len(backups) <= keep {
		return
	}
	for _, old := range backups[keep:] {
		_ = os.RemoveAll(filepath.Join(root, "kindle-legado-backup", old))
	}
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}
