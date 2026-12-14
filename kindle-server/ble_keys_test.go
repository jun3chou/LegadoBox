package main

import (
	"testing"
	"time"
)

func TestBLEPageFrames(t *testing.T) {
	var k bleKeys
	now := time.Unix(600, 0)
	for i, step := range []struct {
		key, consumer byte
		want          string
	}{
		{0x4e, 0, "next"}, {0x4e, 0, ""}, {0, 0, ""}, {0x4b, 0, "prev"}, {0, 0, ""},
		{0, 0x6f, ""}, {0, 0x70, ""}, {0x4b, 0x6f, ""}, {4, 0, ""}, {0x4e, 0, "next"},
	} {
		b := []byte{1, 0, 0, step.key, 0, 0, 0, 0, 0, step.consumer, 0}
		if got := k.page(b, now.Add(time.Duration(i)*time.Second)); got != step.want {
			t.Fatalf("step %d: %q", i, got)
		}
	}
}
func TestBLEPageRejectsOtherReports(t *testing.T) {
	var k bleKeys
	for _, f := range [][]byte{nil, {1, 0, 0, 78}, {2, 0, 0, 78, 0, 0, 0, 0, 0, 0, 0}, {1, 1, 0, 78, 0, 0, 0, 0, 0, 0, 0}, {1, 0, 0, 78, 75, 0, 0, 0, 0, 0, 0}} {
		if k.page(f, time.Now()) != "" {
			t.Fatal("unexpected key")
		}
	}
}
func TestBLEPageDebounce(t *testing.T) {
	var k bleKeys
	now := time.Unix(700, 0)
	f := []byte{1, 0, 0, 78, 0, 0, 0, 0, 0, 0, 0}
	for i, want := range []string{"next", "", "", "next"} {
		at := now.Add(time.Duration(i) * 100 * time.Millisecond)
		if got := k.page(f, at); got != want {
			t.Fatalf("%d: got %s", i, got)
		}
		k.page([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, at)
	}
}
