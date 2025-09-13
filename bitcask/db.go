package bitcask

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)


/*
| crc32: u32 | ts: u64 | klen: u32 | vlen: u32 | key | value |
*/


// Compact rewrites only the latest live keys into a new file, dropping old versions & tombstones.
func (db *DB) Compact() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	// 1) Open a temp file in the same dir.
	dir := filepath.Dir(db.path)
	tmpPath := filepath.Join(dir, "data.cask.compacting")
	tmp, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open temp: %w", err)
	}

	// We'll write to 'tmp' using the same record format as appendRecord.
	// To avoid copying code, we'll write a tiny local function that mirrors appendRecord but targets 'tmp'.
	writeRecord := func(ts uint64, key, value []byte) (int64, error) {
		klen := uint32(len(key))
		vlen := uint32(len(value))

		hdr := make([]byte, 20)
		putU64(hdr[4:12], ts)
		putU32(hdr[12:16], klen)
		putU32(hdr[16:20], vlen)
		crc := crc32Of(hdr[4:20], key, value)
		putU32(hdr[0:4], crc)

		end, err := tmp.Seek(0, io.SeekEnd)
		if err != nil {
			return 0, err
		}
		if _, err := tmp.Write(hdr); err != nil {
			return 0, err
		}
		if _, err := tmp.Write(key); err != nil {
			return 0, err
		}
		if vlen > 0 {
			if _, err := tmp.Write(value); err != nil {
				return 0, err
			}
		}
		return end + 20 + int64(klen), nil // return value position
	}

	// 2) Iterate over current index and copy live entries.
	//    (Map iteration order is arbitrary; that's fine.)
	newIdx := make(map[string]indexEntry, len(db.idx))
	for k, ent := range db.idx {
		if ent.vlen == 0 {
			continue // skip tombstoned keys (shouldn't be present anyway)
		}
		// Read value from old file
		val := make([]byte, ent.vlen)
		if _, err := db.f.ReadAt(val, ent.pos); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return fmt.Errorf("read old value: %w", err)
		}
		// Write fresh record (new timestamp)
		ts := uint64(time.Now().UnixNano())
		valPos, err := writeRecord(ts, []byte(k), val)
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return fmt.Errorf("write compacted: %w", err)
		}
		newIdx[k] = indexEntry{pos: valPos, vlen: ent.vlen}
	}

	// 3) fsync temp to ensure data is on disk.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp: %w", err)
	}

	// 4) Atomically replace old file with new one.
	oldPath := db.path
	if err := atomicReplace(tmpPath, oldPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("atomic replace: %w", err)
	}

	// 5) Reopen the replaced file handle and swap the in-memory index.
	newF, err := os.OpenFile(oldPath, os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("reopen data: %w", err)
	}
	// Close the old file *after* new one is opened successfully
	_ = db.f.Close()
	db.f = newF
	db.idx = newIdx

	return nil
}

// Open opens (or creates) a Bitcask store in dir. Data file = dir/data.cask
func Open(dir string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir: %w", err)
	}
	dataPath := filepath.Join(dir, "data.cask")
	f, err := os.OpenFile(dataPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open data: %w", err)
	}
	db := &DB{
		f:    f,
		idx:  make(map[string]indexEntry),
		path: dataPath,
	}
	if err := db.rebuildIndex(); err != nil {
		_ = f.Close()
		return nil, err
	}
	return db, nil
}

// Put appends a record and updates the in-memory index.
func (db *DB) Put(key, value []byte) error {
	if len(key) == 0 {
		return errors.New("empty key")
	}
	db.mu.Lock()
	defer db.mu.Unlock()

	ts := uint64(time.Now().UnixNano())
	valPos, vlen, err := db.appendRecord(ts, key, value)
	if err != nil {
		return err
	}
	db.idx[string(key)] = indexEntry{pos: valPos, vlen: vlen}
	return nil
}

// Get returns the latest value for key (if present and not deleted).
func (db *DB) Get(key []byte) ([]byte, bool, error) {
	db.mu.RLock()
	ent, ok := db.idx[string(key)]
	db.mu.RUnlock()
	if !ok || ent.vlen == 0 {
		return nil, false, nil
	}
	buf := make([]byte, ent.vlen)
	_, err := db.f.ReadAt(buf, ent.pos)
	if err != nil {
		return nil, false, err
	}
	return buf, true, nil
}

// Delete writes a tombstone (vlen = 0) and removes from index.
func (db *DB) Delete(key []byte) error {
	if len(key) == 0 {
		return errors.New("empty key")
	}
	db.mu.Lock()
	defer db.mu.Unlock()

	ts := uint64(time.Now().UnixNano())
	if _, _, err := db.appendRecord(ts, key, nil); err != nil {
		return err
	}
	delete(db.idx, string(key))
	return nil
}

// Close closes the data file.
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.f.Close()
}
