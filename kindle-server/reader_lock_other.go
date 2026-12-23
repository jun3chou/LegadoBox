//go:build !unix

package main

// Non-Kindle development hosts have no native reading worker.
func lockReaderCommit(root string) (func(), error) { return func() {}, nil }
func lockNativeFiles(root string, maintenanceOnly bool) (func(), error) {
	return lockReaderCommit(root)
}

func lockShelfSnapshot(root string) (func(), error) { return lockReaderCommit(root) }
