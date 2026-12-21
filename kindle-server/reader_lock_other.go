//go:build !unix

package main

// Non-Kindle development hosts have no native reading worker.
func lockReaderCommit(root string) (func(), error) { return func() {}, nil }
