//go:build !linux

package main

func platformCalendarScreenSize() (int, int) {
	return 1072, 1448
}

func platformPollPowerdState() string {
	return ""
}

func platformStartCalendarWakeWatcher(_ <-chan struct{}) <-chan struct{} {
	return nil
}
