//go:build linux

package main

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func platformCalendarScreenSize() (int, int) {
	if w, h, ok := detectFramebufferScreenSize(); ok {
		return normalizePortraitSize(w, h)
	}
	return 1072, 1448
}

func platformPollPowerdState() string {
	state, err := readLipcProp("com.lab126.powerd", "state")
	if err != nil {
		return ""
	}
	return state
}

func platformStartCalendarWakeWatcher(shutdownCh <-chan struct{}) <-chan struct{} {
	if _, err := exec.LookPath("lipc-wait-event"); err != nil {
		return nil
	}
	ch := make(chan struct{}, 1)
	go func() {
		backoff := 2 * time.Second
		for {
			select {
			case <-shutdownCh:
				return
			default:
			}

			ctx, cancel := context.WithCancel(context.Background())
			doneWatch := make(chan struct{})
			go func() {
				select {
				case <-shutdownCh:
					cancel()
				case <-doneWatch:
				}
			}()

			startedAt := time.Now()
			cmd := exec.CommandContext(ctx, "lipc-wait-event", "-m", "com.lab126.powerd", "outOfScreenSaver")
			cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
			stdout, err := cmd.StdoutPipe()
			emitted := false
			if err == nil {
				if startErr := cmd.Start(); startErr == nil {
					scanner := bufio.NewScanner(stdout)
					for scanner.Scan() {
						line := strings.TrimSpace(scanner.Text())
						if line == "" {
							continue
						}
						emitted = true
						backoff = 2 * time.Second
						select {
						case ch <- struct{}{}:
						default:
						}
					}
					_ = cmd.Wait()
				}
			}
			close(doneWatch)
			cancel()

			select {
			case <-shutdownCh:
				return
			default:
			}

			if !emitted && time.Since(startedAt) < 2*time.Second {
				timer := time.NewTimer(backoff)
				select {
				case <-shutdownCh:
					timer.Stop()
					return
				case <-timer.C:
				}
				if backoff < 30*time.Second {
					backoff *= 2
					if backoff > 30*time.Second {
						backoff = 30 * time.Second
					}
				}
			} else {
				backoff = 2 * time.Second
				time.Sleep(300 * time.Millisecond)
			}
		}
	}()
	return ch
}
