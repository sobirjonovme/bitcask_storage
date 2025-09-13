package bitcask

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// encode u32/u64 big endian helpers (optional but neat)
func putU32(b []byte, v uint32) { binary.BigEndian.PutUint32(b, v) }
func putU64(b []byte, v uint64) { binary.BigEndian.PutUint64(b, v) }

// fsync the directory so the rename is durable on crash.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	// Not all OSes support this, but on Linux this is what we want.
	if err := d.Sync(); err != nil {
		// Some filesystems may return EINVAL; we'll ignore that to stay simple for learning.
		if !errors.Is(err, syscall.EINVAL) {
			return err
		}
	}
	return nil
}

// atomically replace 'dst' with 'src' and fsync the directory.
// Both files must be on the same filesystem.
func atomicReplace(src, dst string) error {
	// On POSIX, os.Rename is atomic.
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	return syncDir(filepath.Dir(dst))
}
