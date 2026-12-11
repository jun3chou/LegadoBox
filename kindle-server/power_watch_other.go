//go:build !linux

package main

func platformStartPowerEventWatcher(_ <-chan struct{}) <-chan powerEventKind {
	return nil
}
