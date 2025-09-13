package bitcask

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

// On startup, scan the file and rebuild the in-memory index.
// If a partial record is found at the tail, we truncate it (simple recovery).
func (db *DB) rebuildIndex() error {
	if _, err := db.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	r := bufio.NewReader(db.f)
	var offset int64 = 0

	for {
		// Read fixed header
		hdr := make([]byte, 20)
		if _, err := io.ReadFull(r, hdr); err != nil {
			// Clean tail on EOF/partial
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return db.f.Truncate(offset)
			}
			return err
		}

		storedCRC := binary.BigEndian.Uint32(hdr[0:4])
		ts := binary.BigEndian.Uint64(hdr[4:12]) // currently unused but parsed
		_ = ts
		klen := binary.BigEndian.Uint32(hdr[12:16])
		vlen := binary.BigEndian.Uint32(hdr[16:20])

		// Read key (and validate partial)
		key := make([]byte, klen)
		if _, err := io.ReadFull(r, key); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return db.f.Truncate(offset)
			}
			return err
		}

		// Read value (may be zero length)
		value := make([]byte, vlen)
		if vlen > 0 {
			if _, err := io.ReadFull(r, value); err != nil {
				if errors.Is(err, io.ErrUnexpectedEOF) {
					return db.f.Truncate(offset)
				}
				return err
			}
		}

		// Verify CRC
		calced := crc32Of(hdr[4:20], key, value)
		if calced != storedCRC {
			// Corruption/torn write at tail → truncate to last good offset
			return db.f.Truncate(offset)
		}

		// Update index
		valPos := offset + 20 + int64(klen)
		if vlen > 0 {
			db.idx[string(key)] = indexEntry{pos: valPos, vlen: vlen}
		} else {
			delete(db.idx, string(key))
		}

		// Move offset by full record size
		offset += 20 + int64(klen) + int64(vlen)
	}
}
