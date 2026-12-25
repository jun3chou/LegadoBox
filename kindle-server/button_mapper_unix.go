//go:build !windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func platformFindButtonMapperProc(procRoot string) ([]int, string) {
	if procRoot == "" {
		procRoot = "/proc"
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, ""
	}
	var pids []int
	var configPath string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(procRoot, entry.Name(), "cmdline"))
		if err != nil || len(raw) == 0 {
			continue
		}
		parts := bytes.Split(bytes.TrimRight(raw, "\x00"), []byte{0})
		if len(parts) == 0 || len(parts[0]) == 0 {
			continue
		}
		exe := filepath.Base(string(parts[0]))
		if exe != "kindle-button-mapper" && exe != "kindle-button-mapper-rs" {
			continue
		}
		isHelper := false
		var cfg string
		for i := 1; i < len(parts); i++ {
			arg := string(parts[i])
			if arg == "" {
				continue
			}
			if arg == "--waf-helper" {
				isHelper = true
				break
			}
			if strings.HasPrefix(arg, "-") {
				continue
			}
			if cfg == "" {
				cfg = arg
			}
		}
		if isHelper {
			continue
		}
		pids = append(pids, pid)
		if configPath == "" && cfg != "" {
			if !filepath.IsAbs(cfg) {
				if cwd, err := os.Readlink(filepath.Join(procRoot, entry.Name(), "cwd")); err == nil && cwd != "" {
					cfg = filepath.Join(cwd, cfg)
				}
			}
			configPath = filepath.Clean(cfg)
		}
	}
	return pids, configPath
}

func platformSignalButtonMapper(pid int) error {
	return syscall.Kill(pid, syscall.SIGHUP)
}
