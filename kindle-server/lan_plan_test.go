package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLANPlanCapacity(t *testing.T) {
	const reserve = 1 << 20
	if lanSpaceError("本机", 0, 0) != nil || lanSpaceError("本机", 9<<30, (9<<30)+reserve) != nil || !errors.Is(lanSpaceError("对端", 9<<30, (9<<30)+reserve-1), errLANSpace) {
		t.Fatal("batch capacity or reserve")
	}
	a := testLANApp(t, "A")
	data := "finished"
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	part := a.partFile("book", sum)
	if err := os.MkdirAll(filepath.Dir(part), 0700); err != nil {
		t.Fatal(err)
	}
	store := func(s string) {
		if err := os.WriteFile(part, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	store("corrupt!")
	size := int64(len(data))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.partOffset(ctx, part, sum, size); !errors.Is(err, context.Canceled) || fileLen(part) != size {
		t.Fatal(err)
	}
	if n, err := a.partOffset(context.Background(), part, sum, size); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	store(data[:3])
	p := lanPeer{a: a, ctx: context.Background()}
	batch := []lanBody{{item: WebDavManifestItem{RelPath: "book", Size: size, lanVersion: lanVersion{SHA256: sum}}}}
	if n, err := p.preflight(batch); err != nil || n != size-3 {
		t.Fatal(n, err)
	}
	store(data)
	if n, err := p.preflight(batch); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	r := httptest.NewRequest(http.MethodHead, "/?size=8&space=1", nil)
	w := httptest.NewRecorder()
	a.partHead(w, r, part, sum)
	if w.Code != 200 || w.Header().Get("X-Box-Offset") != "8" || w.Header().Get(lanFreeHeader) == "" {
		t.Fatal(w.Code, w.Header())
	}
}
func TestLANBoundedDiagnostics(t *testing.T) {
	a := testLANApp(t, "A")
	l := lanFailureLog{phase: "预检"}
	for i := 0; i < 80; i++ {
		l.add("books/"+strings.Repeat("a", 512), fmt.Errorf("secret-url: %w", errLANConflict))
	}
	path := filepath.Join(a.lanDir(), "last-failure.log")
	l.save(a, context.Canceled)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	l.save(a, errLANConflict)
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 8192 || strings.Contains(string(data), "secret-url") || strings.Count(string(data), errLANConflict.Error()) != 12 {
		t.Fatal(err, len(data))
	}
	a.sleeping.Store(true)
	l = lanFailureLog{phase: "休眠"}
	l.save(a, errLANSpace)
	if b, _ := os.ReadFile(path); string(b) != string(data) {
		t.Fatal("wrote during sleep")
	}
}
