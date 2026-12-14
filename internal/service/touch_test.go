package service

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// touch sets every file under dir to the given modification time.
func touch(t *testing.T, dir string, when time.Time) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			os.Chtimes(p, when, when)
		}
		return nil
	})
}
