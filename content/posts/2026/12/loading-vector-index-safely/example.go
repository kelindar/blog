package main

import (
	"bytes"
	"fmt"

	"github.com/kelindar/search"
)

func snapshot(index *search.Index[string]) []byte {
	var buf bytes.Buffer
	n, err := index.WriteTo(&buf)
	if err != nil || n != int64(buf.Len()) {
		panic(fmt.Sprintf("write: %d %v", n, err))
	}
	return buf.Bytes()
}

func main() {
	current := search.NewIndex[string]()
	current.Add([]float32{1, 0}, "original")
	original := snapshot(current)

	replacement := search.NewIndex[string]()
	replacement.Add([]float32{1, 0, 0}, "first")
	replacement.Add([]float32{0, 1, 0}, "second")
	data := snapshot(replacement)

	for cutoff := range data {
		_, err := current.ReadFrom(bytes.NewReader(data[:cutoff]))
		if err == nil || !bytes.Equal(snapshot(current), original) {
			panic(fmt.Sprintf("old index not preserved at cutoff %d", cutoff))
		}
		results := current.Search([]float32{1, 0}, 1)
		if len(results) != 1 || results[0].Value != "original" {
			panic("old query failed")
		}
	}
	fmt.Printf("snapshot: %d bytes, version %d\n", len(data), data[0])
	fmt.Printf("%d truncated prefixes rejected; original index preserved\n", len(data))

	// This tests the version gate, not migration of an actual v1 file.
	unknown := bytes.Clone(data)
	unknown[0] = 1
	_, err := current.ReadFrom(bytes.NewReader(unknown))
	if err == nil || !bytes.Equal(snapshot(current), original) {
		panic("unsupported version changed original")
	}
	fmt.Println("version gate:", err)

	n, err := current.ReadFrom(bytes.NewReader(data))
	if err != nil || n != int64(len(data)) || !bytes.Equal(snapshot(current), data) {
		panic(fmt.Sprintf("retry: %d %v", n, err))
	}
	results := current.Search([]float32{0, 1, 0}, 1)
	if len(results) != 1 || results[0].Value != "second" || current.Len() != 2 {
		panic("replacement query failed")
	}
	fmt.Printf("complete retry: %d bytes, %d rows, best match %s\n", n, current.Len(), results[0].Value)
}
