package main

import (
	"fmt"
	"log"
	"os"

	"bitcask_storage/bitcask"
	// bitcask "bitcask_storage/bitcask_v2" 
)

func fileSize(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return -1
	}
	return st.Size()
}

func main() {
	_ = os.RemoveAll("kvdata")
	db, err := bitcask.Open("kvdata")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Write multiple versions to bloat the file
	for i := 0; i < 1000; i++ {
		if err := db.Put([]byte("name"), []byte(fmt.Sprintf("Asadbek-%d", i))); err != nil {
			log.Fatal(err)
		}
	}
	// Also delete a few keys to generate tombstones
	_ = db.Put([]byte("temp"), []byte("x"))
	_ = db.Delete([]byte("temp"))

	before := fileSize("kvdata/data.cask")
	fmt.Println("Before compaction size:", before)

	if err := db.Compact(); err != nil {
		log.Fatal(err)
	}
	after := fileSize("kvdata/data.cask")
	fmt.Println("After compaction size:", after)

	val, ok, _ := db.Get([]byte("name"))
	fmt.Println("GET name after compaction:", ok, string(val))
}


// func main() {
// 	_ = os.RemoveAll("kvdata")
// 	db, err := bitcask.Open("kvdata")
// 	if err != nil {
// 		log.Fatal(err)
// 	}
// 	defer db.Close()

// 	// (optional) make rotation easy to see
// 	db.MaxSegmentSize = 1024 // 1 KiB

// 	// write a bunch
// 	for i := 0; i < 100; i++ {
// 		if err := db.Put([]byte("name"), []byte(fmt.Sprintf("Asadbek-%d", i))); err != nil {
// 			log.Fatal(err)
// 		}
// 	}

// 	val, ok, _ := db.Get([]byte("name"))
// 	fmt.Println("GET name:", ok, string(val))

// 	// try delete
// 	if err := db.Delete([]byte("temp")); err != nil {
// 		log.Fatal(err)
// 	}

// 	// compact
// 	if err := db.Compact(); err != nil {
// 		log.Fatal(err)
// 	}
// 	fmt.Println("Compaction done.")
// 	fmt.Println("Current file: ", db)	
// }

