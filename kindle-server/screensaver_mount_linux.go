//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func platformSupportsSystemScreensaver() bool {
	return true
}

func platformScreensaverScreenSize() (int, int) {
	if w, h, ok := detectFramebufferScreenSize(); ok {
		return normalizePortraitSize(w, h)
	}
	return 1072, 1448
}

func platformIsPathMounted(targetDir string) bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	cleanTarget := filepath.Clean(targetDir)
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && filepath.Clean(fields[1]) == cleanTarget {
			return true
		}
	}
	return false
}

func platformBindMount(srcDir, targetDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "mount", "--bind", srcDir, targetDir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("挂载系统屏保目录失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func platformUnmount(targetDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "umount", targetDir).CombinedOutput()
	if err == nil {
		return nil
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	out2, err2 := exec.CommandContext(ctx2, "umount", "-l", targetDir).CombinedOutput()
	if err2 == nil {
		return nil
	}
	return fmt.Errorf("卸载系统屏保目录失败: %v (%s; %s)", err2, strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
}
