package diskcache

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSetGetAndMiss(t *testing.T) {
	s, err := Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := s.Get("nope"); ok {
		t.Fatal("unexpected hit")
	}
	if err := s.Set("k", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	data, stored, ok := s.Get("k")
	if !ok || !bytes.Equal(data, []byte("hello")) || time.Since(stored) > time.Minute {
		t.Fatalf("got %q %v %v", data, stored, ok)
	}
}

func TestOpenFailsOnUnwritableDir(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o644)
	if _, err := Open(filepath.Join(f, "sub"), 0); err == nil {
		t.Fatal("a path below a regular file must fail")
	}
}

func TestTrimDeletesOldestFirst(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 1000)
	for i := 0; i < 5; i++ {
		s.Set(fmt.Sprint("k", i), make([]byte, 300))
		p := s.path(fmt.Sprint("k", i))
		old := time.Now().Add(time.Duration(i-10) * time.Hour) // k0 is the oldest
		os.Chtimes(p, old, old)
	}
	s.trim()
	if _, _, ok := s.Get("k0"); ok {
		t.Error("the oldest entry should have been removed")
	}
	if _, _, ok := s.Get("k4"); !ok {
		t.Error("the newest entry should remain")
	}
}
