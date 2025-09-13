package bitcask

import (
	"hash/crc32"
	"io"
)

func crc32Of(parts ...[]byte) uint32 {
	h := crc32.NewIEEE()
	for _, p := range parts {
		if len(p) > 0 {
			_, _ = h.Write(p)
		}
	}
	return h.Sum32()
}

func (db *DB) appendRecord(ts uint64, key, value []byte) (valPos int64, vlen uint32, err error) {
	klen := uint32(len(key))
	vlenu32 := uint32(len(value))

	// Prepare header buffers
	hdr := make([]byte, 20)
	// crc placeholder now; fill after we compute it
	putU64(hdr[4:12], ts)
	putU32(hdr[12:16], klen)
	putU32(hdr[16:20], vlenu32)

	// Compute CRC over ts+klen+vlen+key+value
	crc := crc32Of(hdr[4:20], key, value)
	putU32(hdr[0:4], crc)

	// Find EOF
	end, err := db.f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, 0, err
	}

	// Write header + key + value
	if _, err := db.f.Write(hdr); err != nil {
		return 0, 0, err
	}
	if _, err := db.f.Write(key); err != nil {
		return 0, 0, err
	}
	if _, err := db.f.Write(value); err != nil {
		return 0, 0, err
	}
	if err := db.f.Sync(); err != nil {
		return 0, 0, err
	}

	// Value position starts right after header+key
	valPos = end + int64(len(hdr)) + int64(klen)
	return valPos, vlenu32, nil
}
