//go:build !linux

package main

type receiptFSWatcher struct{}

func startReceiptFSWatcher(_ string) *receiptFSWatcher { return nil }
func (w *receiptFSWatcher) chanEvents() <-chan struct{} { return nil }
func (w *receiptFSWatcher) hasRunWatch() bool           { return false }
func (w *receiptFSWatcher) hasFullWatch() bool          { return false }
func (w *receiptFSWatcher) ensureWatches()              {}
func (w *receiptFSWatcher) watchedSummary() string      { return "inotify=false dirs=[]" }
func (w *receiptFSWatcher) close()                      {}
