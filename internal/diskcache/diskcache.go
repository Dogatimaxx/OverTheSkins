// Package diskcache is a small persistent key/value store for lookup results.
// One file per key (named by the key's hash), written atomically, trimmed to a
// total size budget by deleting the oldest files first.
package diskcache

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Store struct {
	dir      string
	maxBytes int64
	mu       sync.Mutex
	written  int64 // bytes written since the last trim
}

// Open creates dir if needed. maxBytes <= 0 means unlimited. Returns nil, err when
// the directory is unusable; callers then run without a disk cache.
func Open(dir string, maxBytes int64) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	probe := filepath.Join(dir, ".probe")
	if err := os.WriteFile(probe, nil, 0o644); err != nil {
		return nil, err
	}
	os.Remove(probe)
	s := &Store{dir: dir, maxBytes: maxBytes}
	go s.trim()
	return s, nil
}

func (s *Store) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	h := hex.EncodeToString(sum[:])
	return filepath.Join(s.dir, h[:2], h[2:])
}

// Get returns the stored bytes and when they were written.
func (s *Store) Get(key string) (data []byte, stored time.Time, ok bool) {
	p := s.path(key)
	f, err := os.Open(p)
	if err != nil {
		return nil, time.Time{}, false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, time.Time{}, false
	}
	data, err = io.ReadAll(f)
	if err != nil {
		return nil, time.Time{}, false
	}
	return data, fi.ModTime(), true
}

// Set writes data atomically. Errors are returned for logging; callers may ignore them.
func (s *Store) Set(key string, data []byte) error {
	p := s.path(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	s.mu.Lock()
	s.written += int64(len(data))
	trim := s.maxBytes > 0 && s.written > s.maxBytes/10
	if trim {
		s.written = 0
	}
	s.mu.Unlock()
	if trim {
		go s.trim()
	}
	return nil
}

// trim deletes the oldest files until the total is under 90% of the budget.
func (s *Store) trim() {
	if s.maxBytes <= 0 {
		return
	}
	type f struct {
		path string
		size int64
		mod  time.Time
	}
	var files []f
	var total int64
	filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			files = append(files, f{p, fi.Size(), fi.ModTime()})
			total += fi.Size()
		}
		return nil
	})
	if total <= s.maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	target := s.maxBytes / 10 * 9
	for _, x := range files {
		if total <= target {
			break
		}
		if os.Remove(x.path) == nil {
			total -= x.size
		}
	}
}
