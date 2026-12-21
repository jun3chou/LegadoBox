//go:build unix

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

func lockReaderCommit(root string) (func(), error) {
	path := filepath.Join(root, "kindle-legado", "data", "source-state", "kindle-reading.lock")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
