//go:build !linux

package main

func platformSupportsSystemScreensaver() bool {
	return false
}

func platformScreensaverScreenSize() (int, int) {
	return 1072, 1448
}

func platformIsPathMounted(_ string) bool {
	return false
}

func platformBindMount(_, _ string) error {
	return nil
}

func platformUnmount(_ string) error {
	return nil
}
