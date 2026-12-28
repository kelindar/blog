package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
)

func main() {
	const name = "example-bucket"
	const size, blocks, index = 4096, 256, 42
	const start = index * size
	server := mock.New(name, "us-east-1")
	defer server.Close()
	key := aws.DeriveKey(server.URL(), "local-access", "local-secret", "us-east-1", "s3")
	bucket := s3.NewBucket(key, name)

	data := make([]byte, blocks*size)
	for i := range blocks {
		for j := range size {
			data[i*size+j] = byte(i)
		}
	}
	etag := server.PutObject("blocks.bin", data)

	full, err := fs.ReadFile(bucket, "blocks.bin")
	check(err)
	expect(bytes.Equal(full, data), "full object")
	fmt.Printf("full: %d bytes\n", len(full))
	before := server.RequestCount()
	expect(before == 1, "one full GET")

	reader, err := bucket.OpenRange("blocks.bin", etag, start, size)
	check(err)
	block, err := io.ReadAll(reader)
	check(err)
	check(reader.Close())
	expect(bytes.Equal(block, data[start:start+size]), "correct range")
	fmt.Printf("range: %d bytes\n", len(block))
	logs := server.GetRequestLog()
	expect(len(logs) == before+1, "one range GET")
	expect(logs[0].Method == "GET" && logs[0].Headers["Range"] == "", "full GET")
	expect(logs[1].Method == "GET" && logs[1].Headers["Range"] == "bytes=172032-176127", "correct Range header")
	expect(logs[1].Headers["If-Match"] == etag, "ETag check")
	fmt.Println("GET requests: full 1, range 1")
	fmt.Println("Range:", logs[1].Headers["Range"])

	// Simulate replacement between reads. The old ETag is now stale.
	replacement := bytes.Clone(data)
	replacement[start] ^= 1
	server.PutObject("blocks.bin", replacement)
	stale, err := bucket.OpenRange("blocks.bin", etag, start, size)
	if stale != nil {
		check(stale.Close())
	}
	expect(errors.Is(err, s3.ErrETagChanged), "stale range must fail")
	fmt.Println("stale ETag rejected: true")
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func expect(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
