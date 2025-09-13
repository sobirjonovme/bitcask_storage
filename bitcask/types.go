package bitcask

import (
	"os"
	"sync"
)

type indexEntry struct {
	pos  int64  // offset where value bytes begin
	vlen uint32 // length of the value
}

type DB struct {
	mu   sync.RWMutex
	f    *os.File
	idx  map[string]indexEntry
	path string
}
