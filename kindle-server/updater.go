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
	SyncedDirs   []string `json:"syncedDirs,omitempty"`
	NewTopDirs   []string `json:"newTopDirs,omitempty"`
	Message      string   `json:"message"`
}

type LegadoUpdateJob struct {
	ID        string        `json:"id"`
	Status    string        `json:"status"` // "running", "done", "error"
	Stage     string        `json:"stage"`
	Detail    string        `json:"detail,omitempty"`
	Progress  int           `json:"progress"`
	Result    *UpdateResult `json:"result,omitempty"`
	Error     string        `json:"error,omitempty"`
	StartedAt int64         `json:"startedAt"`
	UpdatedAt int64         `json:"updatedAt"`
}

const extraManifestFilename = "extra-files.json"

type backupExtraManifest struct {
	Added        []string `json:"added,omitempty"`
	Overwritten  []string `json:"overwritten,omitempty"`
	ReplacedDirs []string `json:"replacedDirs,omitempty"`
	AddedDirs    []string `json:"addedDirs,omitempty"`
}

func (m *backupExtraManifest) isEmpty() bool {
	return m == nil || (len(m.Added) == 0 && len(m.Overwritten) == 0 && len(m.ReplacedDirs) == 0 && len(m.AddedDirs) == 0)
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
	return ApplyLegadoUpdateWithProgress(root, zipPath, nil)
}

func ApplyLegadoUpdateWithProgress(root, zipPath string, onProgress func(stage, detail string, pct int)) (UpdateResult, error) {
	report := func(stage, detail string, pct int) {
		if onProgress != nil {
			onProgress(stage, detail, pct)
		}
	}
	if isLegadoRunningFn() {
		return UpdateResult{}, errors.New("检测到开源阅读正在运行，请先在 Kindle 顶部「设置」→「退出开源阅读」后再更新")
	}

	staging := filepath.Join(root, ".kindle-legado-staging")
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return UpdateResult{}, fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)

	report("unpacking", "正在解压安装包…", 10)
	filesUpdated, manifest, err := unpackAndVerifyUpdateZipWithProgress(root, zipPath, staging, onProgress)
	if err != nil {
		return UpdateResult{}, err
	}
	report("verifying", "正在校验文件与迁移数据…", 80)

	topDirs, err := validateStagingTopEntries(staging)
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

	// Preserve/migrate fonts before moving any directory out of oldKL.
	var preserved []string
	var syncedDirs []string
	var newTopDirs []string
	syncedSet := make(map[string]bool)

	hadOld := dirExists(oldKL)
	hasOldData := hadOld && dirExists(filepath.Join(oldKL, "data"))
	hasOldInbox := hadOld && dirExists(filepath.Join(oldKL, "inbox"))
	if hadOld && dirExists(filepath.Join(oldKL, "fonts")) {
		if dirExists(filepath.Join(newKL, "fonts")) {
			customFonts, err := preserveCustomFonts(filepath.Join(oldKL, "fonts"), filepath.Join(newKL, "fonts"))
			if err != nil {
				return UpdateResult{}, fmt.Errorf("迁移自定义字体失败: %w", err)
			}
			if len(customFonts) > 0 {
				preserved = append(preserved, "fonts/"+strings.Join(customFonts, ","))
			}
		} else {
			migratedFonts, err := migrateLegacyFontsToShared(filepath.Join(oldKL, "fonts"), filepath.Join(root, "fonts"))
			if err != nil {
				return UpdateResult{}, fmt.Errorf("迁移旧版自定义字体失败: %w", err)
			}
			if len(migratedFonts) > 0 {
				preserved = append(preserved, "fonts/"+strings.Join(migratedFonts, ","))
			}
		}
	}
	if stagingFonts := filepath.Join(staging, "fonts"); dirExists(stagingFonts) {
		mergedFonts, err := mergeDirPreserveExisting(stagingFonts, filepath.Join(root, "fonts"))
		if err != nil {
			return UpdateResult{}, fmt.Errorf("同步内置字体到 /fonts 失败: %w", err)
		}
		syncedDirs = append(syncedDirs, "fonts")
		syncedSet["fonts"] = true
		if len(mergedFonts) > 0 {
			preserved = append(preserved, "shared-fonts:"+strings.Join(mergedFonts, ","))
		}
	} else if dirExists(filepath.Join(root, "fonts")) {
		syncedSet["fonts"] = true
	}

	// Prepare lightweight backup directory (old program-only kindle-legado + extra-files manifest).
	var backupName, backupDir string
	if hadOld || dirExists(filepath.Join(root, "extensions", "kindle-legado")) {
		var err error
		backupName, backupDir, err = uniqueBackupDir(root, oldVersion)
		if err != nil {
			return UpdateResult{}, fmt.Errorf("创建备份目录失败: %w", err)
		}
	}

	if hasOldData {
		if err := prepareRenameTargetDir(filepath.Join(oldKL, "data"), filepath.Join(newKL, "data")); err != nil {
			if backupDir != "" {
				_ = os.RemoveAll(backupDir)
			}
			return UpdateResult{}, fmt.Errorf("准备 data 目录失败: %w", err)
		}
	}
	if hasOldInbox {
		if err := prepareRenameTargetDir(filepath.Join(oldKL, "inbox"), filepath.Join(newKL, "inbox")); err != nil {
			if backupDir != "" {
				_ = os.RemoveAll(backupDir)
			}
			return UpdateResult{}, fmt.Errorf("准备 inbox 目录失败: %w", err)
		}
	}

	extraBackupRoot := backupDir
	if extraBackupRoot == "" {
		extraBackupRoot = filepath.Join(staging, ".rollback-preimage")
	}
	var extraManifest backupExtraManifest

	// Move data/ and inbox/ via same-filesystem os.Rename, then swap oldKL and newKL.
	// Always undo moves before deferred staging cleanup runs on error.
	var movedData, movedInbox, movedOldToBackup, movedNewToOld bool
	var backupKL string
	if backupDir != "" {
		backupKL = filepath.Join(backupDir, "kindle-legado")
	}
	rollbackSwap := func() {
		_ = restoreExtraChanges(root, extraBackupRoot, &extraManifest)
		if movedNewToOld {
			_ = os.Rename(oldKL, newKL)
		}
		if movedOldToBackup && backupKL != "" {
			_ = os.Rename(backupKL, oldKL)
		}
		if movedInbox {
			_ = os.Rename(filepath.Join(newKL, "inbox"), filepath.Join(oldKL, "inbox"))
		}
		if movedData {
			_ = os.Rename(filepath.Join(newKL, "data"), filepath.Join(oldKL, "data"))
		}
		if backupDir != "" {
			_ = os.RemoveAll(backupDir)
		}
	}

	if hasOldData {
		if err := os.Rename(filepath.Join(oldKL, "data"), filepath.Join(newKL, "data")); err != nil {
			rollbackSwap()
			return UpdateResult{}, fmt.Errorf("迁移 data 目录失败: %w", err)
		}
		movedData = true
		preserved = append(preserved, "data/")
	}
	if hasOldInbox {
		if err := os.Rename(filepath.Join(oldKL, "inbox"), filepath.Join(newKL, "inbox")); err != nil {
			rollbackSwap()
			return UpdateResult{}, fmt.Errorf("迁移 inbox 目录失败: %w", err)
		}
		movedInbox = true
		preserved = append(preserved, "inbox/")
	}
	if err := os.MkdirAll(filepath.Join(newKL, "inbox", "books"), 0o755); err != nil {
		rollbackSwap()
		return UpdateResult{}, fmt.Errorf("创建 inbox/books 失败: %w", err)
	}
	_ = os.MkdirAll(filepath.Join(newKL, "inbox", "covers"), 0o755)

	if hadOld {
		report("swapping", "正在备份旧程序并替换新版本…", 88)
		if err := os.Rename(oldKL, backupKL); err != nil {
			rollbackSwap()
			return UpdateResult{}, fmt.Errorf("备份当前程序目录失败: %w", err)
		}
		movedOldToBackup = true
	}
	if err := os.Rename(newKL, oldKL); err != nil {
		rollbackSwap()
		return UpdateResult{}, fmt.Errorf("写入新目录失败: %w", err)
	}
	movedNewToOld = true
	syncedDirs = append(syncedDirs, "kindle-legado")
	syncedSet["kindle-legado"] = true

	// Sync remaining top-level directories (launchers + any newly introduced directories).
	for _, topDir := range topDirs {
		topLower := strings.ToLower(topDir)
		if topLower == "kindle-legado" || topLower == "fonts" {
			continue
		}
		srcTop := filepath.Join(staging, topDir)
		switch topLower {
		case "extensions":
			if !dirExists(filepath.Join(root, "extensions")) {
				continue
			}
			if err := syncSubdirsWithBackup(srcTop, filepath.Join(root, "extensions"), "extensions", extraBackupRoot, &extraManifest); err != nil {
				rollbackSwap()
				return UpdateResult{}, fmt.Errorf("更新 KUAL 入口失败: %w", err)
			}
			syncedDirs = append(syncedDirs, topDir)
			syncedSet["extensions"] = true
		case "apps":
			if !dirExists(filepath.Join(root, "apps")) {
				continue
			}
			if err := syncSubdirsWithBackup(srcTop, filepath.Join(root, "apps"), "apps", extraBackupRoot, &extraManifest); err != nil {
				rollbackSwap()
				return UpdateResult{}, fmt.Errorf("更新商店卡片失败: %w", err)
			}
			syncedDirs = append(syncedDirs, topDir)
			syncedSet["apps"] = true
		case "documents":
			if !dirExists(filepath.Join(root, "documents")) {
				continue
			}
			if err := syncDirMergeWithBackup(srcTop, filepath.Join(root, "documents"), "documents", extraBackupRoot, &extraManifest, true); err != nil {
				rollbackSwap()
				return UpdateResult{}, fmt.Errorf("更新文档入口失败: %w", err)
			}
			syncedDirs = append(syncedDirs, topDir)
			syncedSet["documents"] = true
		default:
			if err := syncDirMergeWithBackup(srcTop, filepath.Join(root, topDir), topDir, extraBackupRoot, &extraManifest, false); err != nil {
				rollbackSwap()
				return UpdateResult{}, fmt.Errorf("同步新增目录 %s 失败: %w", topDir, err)
			}
			syncedDirs = append(syncedDirs, topDir)
			syncedSet[topLower] = true
			newTopDirs = append(newTopDirs, topDir)
		}
	}

	if err := verifyInstalledPayload(root, staging, manifest, syncedSet); err != nil {
		rollbackSwap()
		return UpdateResult{}, err
	}
	report("done", "更新完成", 100)

	if preserveCustomDictionaryAfterUpdate(root, oldKL, backupKL) {
		preserved = append(preserved, "assets/cedict.tsv")
	}
	if readAutoStartEnabledFromDisk(root) {
		_ = syncLegadoAutoStartHook(root, true)
	}

	if backupDir != "" && !extraManifest.isEmpty() {
		if err := saveExtraManifest(backupDir, &extraManifest); err != nil {
			rollbackSwap()
			return UpdateResult{}, fmt.Errorf("记录备份清单失败: %w", err)
		}
	}
	if backupDir != "" {
		pruneOldBackups(root, 2)
	}

	sort.Strings(syncedDirs)
	sort.Strings(newTopDirs)
	msg := fmt.Sprintf("已更新到 %s", newVersion)
	if len(newTopDirs) > 0 {
		msg = fmt.Sprintf("已更新到 %s（已自动合并同步新增目录：%s）", newVersion, strings.Join(newTopDirs, "、"))
	}

	return UpdateResult{
		OK:           true,
		OldVersion:   oldVersion,
		NewVersion:   newVersion,
		BackupName:   backupName,
		FilesUpdated: filesUpdated,
		Preserved:    preserved,
		SyncedDirs:   syncedDirs,
		NewTopDirs:   newTopDirs,
		Message:      msg,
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

	curKL := filepath.Join(root, "kindle-legado")
	hadCur := dirExists(curKL)
	hasCurData := hadCur && dirExists(filepath.Join(curKL, "data"))
	hasCurInbox := hadCur && dirExists(filepath.Join(curKL, "inbox"))

	stagingKL := filepath.Join(root, ".kindle-legado-rollback-staging")
	_ = os.RemoveAll(stagingKL)
	if err := copyDirSkipTop(backupKL, stagingKL, map[string]bool{
		"data":  hasCurData,
		"inbox": hasCurInbox,
	}); err != nil {
		return RollbackResult{}, fmt.Errorf("准备回退目录失败: %w", err)
	}
	defer os.RemoveAll(stagingKL)

	oldTmp := filepath.Join(root, ".kindle-legado-old-tmp")
	_ = os.RemoveAll(oldTmp)

	var movedData, movedInbox, movedCurToTmp bool
	rollbackUndo := func() {
		if movedCurToTmp {
			_ = os.Rename(oldTmp, curKL)
		}
		if movedInbox {
			_ = os.Rename(filepath.Join(stagingKL, "inbox"), filepath.Join(curKL, "inbox"))
		}
		if movedData {
			_ = os.Rename(filepath.Join(stagingKL, "data"), filepath.Join(curKL, "data"))
		}
	}

	// Keep current user data via zero-copy rename, falling back to backup's data if missing.
	if hasCurData {
		if err := prepareRenameTargetDir(filepath.Join(curKL, "data"), filepath.Join(stagingKL, "data")); err != nil {
			return RollbackResult{}, fmt.Errorf("准备回退 data 失败: %w", err)
		}
		if err := os.Rename(filepath.Join(curKL, "data"), filepath.Join(stagingKL, "data")); err != nil {
			rollbackUndo()
			return RollbackResult{}, fmt.Errorf("保留当前 data 失败: %w", err)
		}
		movedData = true
	}
	if hasCurInbox {
		if err := prepareRenameTargetDir(filepath.Join(curKL, "inbox"), filepath.Join(stagingKL, "inbox")); err != nil {
			rollbackUndo()
			return RollbackResult{}, fmt.Errorf("准备回退 inbox 失败: %w", err)
		}
		if err := os.Rename(filepath.Join(curKL, "inbox"), filepath.Join(stagingKL, "inbox")); err != nil {
			rollbackUndo()
			return RollbackResult{}, fmt.Errorf("保留当前 inbox 失败: %w", err)
		}
		movedInbox = true
	}
	if err := os.MkdirAll(filepath.Join(stagingKL, "inbox", "books"), 0o755); err != nil {
		rollbackUndo()
		return RollbackResult{}, fmt.Errorf("创建 inbox/books 失败: %w", err)
	}
	_ = os.MkdirAll(filepath.Join(stagingKL, "inbox", "covers"), 0o755)

	if hadCur {
		if err := os.Rename(curKL, oldTmp); err != nil {
			rollbackUndo()
			return RollbackResult{}, fmt.Errorf("切换当前目录失败: %w", err)
		}
		movedCurToTmp = true
	}
	if err := os.Rename(stagingKL, curKL); err != nil {
		rollbackUndo()
		return RollbackResult{}, fmt.Errorf("恢复备份失败: %w", err)
	}
	_ = os.RemoveAll(oldTmp)

	if em, ok, err := loadExtraManifest(backupDir); err == nil && ok {
		if err := restoreExtraChanges(root, backupDir, em); err != nil {
			return RollbackResult{}, fmt.Errorf("恢复附带目录失败: %w", err)
		}
	} else {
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
	}

	if readAutoStartEnabledFromDisk(root) {
		_ = syncLegadoAutoStartHook(root, true)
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

func unpackAndVerifyUpdateZip(root, zipPath, staging string) (int, *manifestDoc, error) {
	return unpackAndVerifyUpdateZipDepth(root, zipPath, staging, 0, nil)
}

func unpackAndVerifyUpdateZipWithProgress(root, zipPath, staging string, onProgress func(stage, detail string, pct int)) (int, *manifestDoc, error) {
	return unpackAndVerifyUpdateZipDepth(root, zipPath, staging, 0, onProgress)
}

func unpackAndVerifyUpdateZipDepth(root, zipPath, staging string, depth int, onProgress func(stage, detail string, pct int)) (int, *manifestDoc, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, nil, fmt.Errorf("无法打开更新压缩包: %w", err)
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
		n, manifest, err := extractAndVerifyReader(root, &zr.Reader, staging, stripPrefix, onProgress)
		_ = zr.Close()
		return n, manifest, err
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
				return 0, nil, fmt.Errorf("创建临时内层包失败: %w", err)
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
				return 0, nil, fmt.Errorf("清理临时目录失败: %w", err)
			}

			n, manifest, err := unpackAndVerifyUpdateZipDepth(root, innerPath, staging, depth+1, onProgress)
			_ = os.Remove(innerPath)
			if err == nil {
				_ = zr.Close()
				return n, manifest, nil
			}
			if lastErr == nil || !strings.Contains(err.Error(), "缺少 kindle-legado/start.sh") {
				lastErr = err
			}
		}
		_ = zr.Close()
		if lastErr != nil {
			return 0, nil, lastErr
		}
	} else {
		_ = zr.Close()
	}

	return 0, nil, errors.New("压缩包中缺少 kindle-legado/start.sh，请确认选择了正确的 Kindle-Legado 安装包")
}

func extractAndVerifyReader(root string, r *zip.Reader, staging, stripPrefix string, onProgress func(stage, detail string, pct int)) (int, *manifestDoc, error) {
	var manifest *manifestDoc
	extracted := 0
	hasStart := false
	totalEntries := len(r.File)
	processed := 0
	buf := make([]byte, 256*1024)
	extractedHashes := make(map[string]string, len(r.File))
	extractedSizes := make(map[string]int64, len(r.File))
	skippedFonts := make(map[string]bool)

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
			return 0, nil, fmt.Errorf("压缩包包含非法路径: %s", rel)
		}
		dstPath := filepath.Join(staging, cleanRel)

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return 0, nil, err
			}
			continue
		}

		// Skip extracting shared /fonts/* files that already exist on the device.
		if root != "" && strings.HasPrefix(strings.ToLower(rel), "fonts/") && !isJunkSyncPath(rel) {
			if fileExists(filepath.Join(root, cleanRel)) {
				skippedFonts[rel] = true
				continue
			}
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return 0, nil, err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		written, hash, err := extractZipEntryWithHash(f, dstPath, mode, buf)
		if err != nil {
			return 0, nil, err
		}
		extractedSizes[rel] = written
		extractedHashes[rel] = hash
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
		processed++
		if onProgress != nil && totalEntries > 0 && (processed%4 == 0 || processed == totalEntries) {
			pct := 10 + (processed*65)/totalEntries
			if pct > 75 {
				pct = 75
			}
			onProgress("unpacking", fmt.Sprintf("正在解压校验 %d/%d…", processed, totalEntries), pct)
		}
	}

	if !hasStart {
		return 0, nil, errors.New("压缩包中缺少 kindle-legado/start.sh，请确认选择了正确的 Kindle-Legado 安装包")
	}

	if manifest != nil {
		for rel, spec := range manifest.Files {
			normRel := strings.TrimLeft(strings.TrimPrefix(filepath.ToSlash(rel), "./"), "/")
			cleanRel := filepath.Clean(filepath.FromSlash(normRel))
			if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
				continue
			}
			if skippedFonts[normRel] {
				if !fileExists(filepath.Join(root, cleanRel)) {
					return 0, nil, fmt.Errorf("安装包校验失败，缺少文件: %s", rel)
				}
				continue
			}
			p := filepath.Join(staging, cleanRel)
			if actualHash, ok := extractedHashes[normRel]; ok {
				actualSize := extractedSizes[normRel]
				if spec.Bytes >= 0 && actualSize != spec.Bytes {
					return 0, nil, fmt.Errorf("文件大小校验失败 %s: 期望 %d 实际 %d", rel, spec.Bytes, actualSize)
				}
				if spec.Sha256 != "" && !strings.EqualFold(actualHash, spec.Sha256) {
					return 0, nil, fmt.Errorf("文件 SHA-256 校验失败: %s", rel)
				}
				if spec.Mode != "" {
					if parsed, err := strconv.ParseUint(spec.Mode, 8, 32); err == nil {
						_ = os.Chmod(p, os.FileMode(parsed))
					}
				}
				continue
			}

			info, err := os.Stat(p)
			if err != nil {
				return 0, nil, fmt.Errorf("安装包校验失败，缺少文件: %s", rel)
			}
			if info.IsDir() {
				continue
			}
			if spec.Bytes >= 0 && info.Size() != spec.Bytes {
				return 0, nil, fmt.Errorf("文件大小校验失败 %s: 期望 %d 实际 %d", rel, spec.Bytes, info.Size())
			}
			if spec.Sha256 != "" {
				actualHash, err := fileSha256(p)
				if err != nil {
					return 0, nil, err
				}
				if !strings.EqualFold(actualHash, spec.Sha256) {
					return 0, nil, fmt.Errorf("文件 SHA-256 校验失败: %s", rel)
				}
			}
			if spec.Mode != "" {
				if parsed, err := strconv.ParseUint(spec.Mode, 8, 32); err == nil {
					_ = os.Chmod(p, os.FileMode(parsed))
				}
			}
		}
	}

	return extracted, manifest, nil
}

func extractZipEntryToFile(f *zip.File, dst string) error {
	return extractZipEntryWithMode(f, dst, 0o644)
}

func extractZipEntryWithMode(f *zip.File, dst string, mode os.FileMode) error {
	_, _, err := extractZipEntryWithHash(f, dst, mode, nil)
	return err
}

func extractZipEntryWithHash(f *zip.File, dst string, mode os.FileMode, buf []byte) (int64, string, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, "", err
	}
	defer rc.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	mw := io.MultiWriter(out, h)
	var n int64
	if len(buf) > 0 {
		n, err = io.CopyBuffer(mw, rc, buf)
	} else {
		n, err = io.Copy(mw, rc)
	}
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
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

// mergeDirPreserveExisting recursively copies files from srcDir to dstDir, preserving any existing destination file.
func mergeDirPreserveExisting(srcDir, dstDir string) ([]string, error) {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, err
	}
	var added []string
	err := filepath.Walk(srcDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		base := info.Name()
		if base == ".DS_Store" || strings.HasPrefix(base, "._") {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		dst := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if fileExists(dst) {
			return nil
		}
		if err := copyFile(path, dst, 0o644); err != nil {
			return err
		}
		added = append(added, filepath.ToSlash(rel))
		return nil
	})
	return added, err
}

// migrateLegacyFontsToShared copies custom font files (.ttf/.otf/.ttc) from legacy kindle-legado/fonts into shared /fonts without overwriting existing files.
func migrateLegacyFontsToShared(oldFontsDir, sharedFontsDir string) ([]string, error) {
	if err := os.MkdirAll(sharedFontsDir, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(oldFontsDir)
	if err != nil {
		return nil, err
	}
	var migrated []string
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if name == ".DS_Store" || strings.HasPrefix(name, "._") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
			continue
		}
		dst := filepath.Join(sharedFontsDir, name)
		if fileExists(dst) {
			continue
		}
		if err := copyFile(filepath.Join(oldFontsDir, name), dst, 0o644); err != nil {
			return nil, err
		}
		migrated = append(migrated, name)
	}
	return migrated, nil
}

func uniqueBackupDir(root, oldVersion string) (string, string, error) {
	backupRoot := filepath.Join(root, "kindle-legado-backup")
	if err := os.MkdirAll(backupRoot, 0o755); err != nil {
		return "", "", err
	}
	base := fmt.Sprintf("%s-%s", sanitizeName(oldVersion), time.Now().Format("20060102-150405"))
	name := base
	dir := filepath.Join(backupRoot, name)
	if _, err := os.Lstat(dir); err == nil {
		found := false
		for i := 1; i <= 99; i++ {
			candName := fmt.Sprintf("%s-%d", base, i)
			candDir := filepath.Join(backupRoot, candName)
			if _, lerr := os.Lstat(candDir); os.IsNotExist(lerr) {
				name = candName
				dir = candDir
				found = true
				break
			}
		}
		if !found {
			return "", "", errors.New("无法生成唯一备份目录")
		}
	} else if !os.IsNotExist(err) {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	return name, dir, nil
}

func prepareRenameTargetDir(srcDir, dstDir string) error {
	if dirExists(dstDir) {
		if _, err := mergeDirPreserveExisting(dstDir, srcDir); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(dstDir); err == nil {
		return os.RemoveAll(dstDir)
	}
	return nil
}

func backupLegadoLaunchers(root, backupDir string) error {
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return err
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

func backupCurrentLegado(root, backupDir string) error {
	if err := backupLegadoLaunchers(root, backupDir); err != nil {
		return err
	}
	kl := filepath.Join(root, "kindle-legado")
	if dirExists(kl) {
		if err := copyDir(kl, filepath.Join(backupDir, "kindle-legado")); err != nil {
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
	return copyDirSkipTop(src, dst, nil)
}

func copyDirSkipTop(src, dst string, skip map[string]bool) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel != "." && len(skip) > 0 {
			top := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			if skip[top] {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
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

var blockedTopDirs = map[string]bool{
	"system":               true,
	"koreader":             true,
	"legado-box":           true,
	"kindle-legado-backup": true,
	"usbnet":               true,
	"linkss":               true,
	"linkfonts":            true,
	"python3":              true,
	"mrpackages":           true,
	"dk_documents":         true,
	"dk_system":            true,
	"audible":              true,
	"voice":                true,
}

var blockedExtensionDirs = map[string]bool{
	"legado-box":  true,
	"koreader":    true,
	"mrinstaller": true,
	"kual":        true,
}

var blockedAppDirs = map[string]bool{
	"legado-box": true,
	"koreader":   true,
}

var protectedPublicDirs = map[string]bool{
	"extensions":    true,
	"apps":          true,
	"documents":     true,
	"fonts":         true,
	"kindle-legado": true,
}

func isJunkSyncName(base string) bool {
	if base == "" {
		return false
	}
	return base == ".DS_Store" || strings.HasPrefix(base, "._") || strings.EqualFold(base, "Thumbs.db") || base == "__MACOSX"
}

func isJunkSyncPath(relSlash string) bool {
	for _, seg := range strings.Split(relSlash, "/") {
		if isJunkSyncName(seg) {
			return true
		}
	}
	return false
}

func validateStagingTopEntries(staging string) ([]string, error) {
	entries, err := os.ReadDir(staging)
	if err != nil {
		return nil, fmt.Errorf("检查安装包目录失败: %w", err)
	}
	var topDirs []string
	for _, ent := range entries {
		name := ent.Name()
		if !ent.IsDir() || strings.HasPrefix(name, ".") || isJunkSyncName(name) {
			continue
		}
		low := strings.ToLower(name)
		if blockedTopDirs[low] {
			return nil, fmt.Errorf("安装包包含受保护的系统或第三方目录 %s/，已中止更新", name)
		}
		if low == "extensions" {
			subs, err := os.ReadDir(filepath.Join(staging, name))
			if err != nil {
				return nil, fmt.Errorf("检查 extensions 目录失败: %w", err)
			}
			for _, sub := range subs {
				subName := sub.Name()
				if !sub.IsDir() || strings.HasPrefix(subName, ".") || isJunkSyncName(subName) {
					continue
				}
				if blockedExtensionDirs[strings.ToLower(subName)] {
					return nil, fmt.Errorf("安装包包含受保护的扩展目录 extensions/%s/，已中止更新", subName)
				}
			}
		}
		if low == "apps" {
			subs, err := os.ReadDir(filepath.Join(staging, name))
			if err != nil {
				return nil, fmt.Errorf("检查 apps 目录失败: %w", err)
			}
			for _, sub := range subs {
				subName := sub.Name()
				if !sub.IsDir() || strings.HasPrefix(subName, ".") || isJunkSyncName(subName) {
					continue
				}
				if blockedAppDirs[strings.ToLower(subName)] {
					return nil, fmt.Errorf("安装包包含受保护的应用目录 apps/%s/，已中止更新", subName)
				}
			}
		}
		topDirs = append(topDirs, name)
	}
	sort.Strings(topDirs)
	return topDirs, nil
}

func saveExtraManifest(backupDir string, em *backupExtraManifest) error {
	data, err := json.MarshalIndent(em, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(backupDir, extraManifestFilename), data, 0o644)
}

func loadExtraManifest(backupDir string) (*backupExtraManifest, bool, error) {
	p := filepath.Join(backupDir, extraManifestFilename)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var em backupExtraManifest
	if err := json.Unmarshal(data, &em); err != nil {
		return nil, false, err
	}
	return &em, true, nil
}

func copyDirFiltered(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		base := info.Name()
		if isJunkSyncName(base) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		mode := info.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if strings.HasSuffix(strings.ToLower(base), ".sh") {
			mode |= 0o755
		}
		return copyFile(path, target, mode)
	})
}

func syncFilteredFileWithBackup(src, dst, relSlash, preBackupRoot string, em *backupExtraManifest, mode os.FileMode) error {
	if dirExists(dst) {
		return fmt.Errorf("目标路径已是目录，无法写入文件: %s", relSlash)
	}
	if fileExists(dst) {
		if preBackupRoot != "" {
			origMode := os.FileMode(0o644)
			if st, err := os.Stat(dst); err == nil && st.Mode().Perm() != 0 {
				origMode = st.Mode().Perm()
			}
			if err := copyFile(dst, filepath.Join(preBackupRoot, filepath.FromSlash(relSlash)), origMode); err != nil {
				return err
			}
		}
		em.Overwritten = append(em.Overwritten, relSlash)
	} else {
		em.Added = append(em.Added, relSlash)
	}
	return copyFile(src, dst, mode)
}

func syncDirMergeWithBackup(srcDir, dstDir, relPrefix, preBackupRoot string, em *backupExtraManifest, forceShellExec bool) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		base := info.Name()
		if isJunkSyncName(base) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		dst := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		mode := info.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if (forceShellExec || strings.HasSuffix(strings.ToLower(base), ".sh")) && strings.HasSuffix(strings.ToLower(base), ".sh") {
			mode = 0o755
		}
		relSlash := filepath.ToSlash(filepath.Join(relPrefix, rel))
		return syncFilteredFileWithBackup(path, dst, relSlash, preBackupRoot, em, mode)
	})
}

func syncSubdirsWithBackup(srcParent, dstParent, relParent, preBackupRoot string, em *backupExtraManifest) error {
	entries, err := os.ReadDir(srcParent)
	if err != nil {
		return err
	}
	for _, ent := range entries {
		subName := ent.Name()
		if !ent.IsDir() || strings.HasPrefix(subName, ".") || isJunkSyncName(subName) {
			continue
		}
		subSrc := filepath.Join(srcParent, subName)
		subDst := filepath.Join(dstParent, subName)
		relSub := relParent + "/" + subName
		if dirExists(subDst) {
			if preBackupRoot != "" {
				if err := copyDir(subDst, filepath.Join(preBackupRoot, filepath.FromSlash(relSub))); err != nil {
					return err
				}
			}
			em.ReplacedDirs = append(em.ReplacedDirs, relSub)
			if err := os.RemoveAll(subDst); err != nil {
				return err
			}
		} else {
			em.AddedDirs = append(em.AddedDirs, relSub)
		}
		if err := copyDirFiltered(subSrc, subDst); err != nil {
			return err
		}
	}
	return nil
}

func removeEmptyParentDirs(root, dir string) {
	cleanRoot := filepath.Clean(root)
	cur := filepath.Clean(dir)
	for cur != cleanRoot && strings.HasPrefix(cur, cleanRoot+string(filepath.Separator)) {
		rel, err := filepath.Rel(cleanRoot, cur)
		if err != nil || rel == "." {
			break
		}
		if protectedPublicDirs[strings.ToLower(filepath.ToSlash(rel))] {
			break
		}
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		if err := os.Remove(cur); err != nil {
			break
		}
		cur = filepath.Dir(cur)
	}
}

func restoreExtraChanges(root, backupRoot string, em *backupExtraManifest) error {
	if em.isEmpty() {
		return nil
	}
	for _, relSlash := range em.Added {
		dst := filepath.Join(root, filepath.FromSlash(relSlash))
		_ = os.Remove(dst)
		removeEmptyParentDirs(root, filepath.Dir(dst))
	}
	for _, relSlash := range em.AddedDirs {
		dst := filepath.Join(root, filepath.FromSlash(relSlash))
		_ = os.RemoveAll(dst)
		removeEmptyParentDirs(root, filepath.Dir(dst))
	}
	for _, relSlash := range em.Overwritten {
		if backupRoot == "" {
			continue
		}
		bak := filepath.Join(backupRoot, filepath.FromSlash(relSlash))
		if !fileExists(bak) {
			continue
		}
		mode := os.FileMode(0o644)
		if st, err := os.Stat(bak); err == nil && st.Mode().Perm() != 0 {
			mode = st.Mode().Perm()
		}
		if err := copyFile(bak, filepath.Join(root, filepath.FromSlash(relSlash)), mode); err != nil {
			return err
		}
	}
	for _, relSlash := range em.ReplacedDirs {
		if backupRoot == "" {
			continue
		}
		bak := filepath.Join(backupRoot, filepath.FromSlash(relSlash))
		if !dirExists(bak) {
			continue
		}
		dst := filepath.Join(root, filepath.FromSlash(relSlash))
		_ = os.RemoveAll(dst)
		if err := copyDir(bak, dst); err != nil {
			return err
		}
	}
	return nil
}

func verifyInstalledPayload(root, staging string, manifest *manifestDoc, syncedSet map[string]bool) error {
	topEntries, err := os.ReadDir(staging)
	if err != nil {
		return fmt.Errorf("更新后落地校验读取临时目录失败: %w", err)
	}
	sort.Slice(topEntries, func(i, j int) bool {
		return topEntries[i].Name() < topEntries[j].Name()
	})
	for _, ent := range topEntries {
		topName := ent.Name()
		if !ent.IsDir() || strings.HasPrefix(topName, ".") || isJunkSyncName(topName) {
			continue
		}
		topLower := strings.ToLower(topName)
		if !syncedSet[topLower] {
			continue
		}
		srcTop := filepath.Join(staging, topName)
		err := filepath.Walk(srcTop, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(srcTop, path)
			if err != nil {
				return err
			}
			if rel == "." {
				return nil
			}
			base := info.Name()
			if isJunkSyncName(base) {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if topLower == "extensions" || topLower == "apps" {
				if info.IsDir() && !strings.Contains(relSlash, "/") && strings.HasPrefix(base, ".") {
					return filepath.SkipDir
				}
				if !info.IsDir() && !strings.Contains(relSlash, "/") {
					return nil
				}
			}
			if info.IsDir() {
				return nil
			}
			fullRel := topName + "/" + relSlash
			if !fileExists(filepath.Join(root, filepath.FromSlash(fullRel))) {
				return fmt.Errorf("更新后落地校验失败，缺少文件: %s", fullRel)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}

	if manifest != nil {
		keys := make([]string, 0, len(manifest.Files))
		for rel := range manifest.Files {
			keys = append(keys, rel)
		}
		sort.Strings(keys)
		for _, rawRel := range keys {
			relSlash := filepath.ToSlash(strings.TrimLeft(strings.TrimPrefix(rawRel, "./"), "/"))
			cleanRel := filepath.Clean(filepath.FromSlash(relSlash))
			if relSlash == "" || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
				continue
			}
			parts := strings.SplitN(relSlash, "/", 2)
			if len(parts) < 2 {
				continue
			}
			topLower := strings.ToLower(parts[0])
			if !syncedSet[topLower] || isJunkSyncPath(relSlash) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, cleanRel)); err != nil {
				return fmt.Errorf("更新后落地校验失败，缺少文件: %s", relSlash)
			}
		}
	}
	return nil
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
