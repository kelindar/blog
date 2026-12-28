// Reproduction commands and the exact source revision are in evidence.txt.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"sort"
	"strconv"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
)

const mib = 1 << 20

type summary struct {
	put, start, complete, abort int
	parts                       []int
}

func requests(logs []mock.RequestLog) summary {
	var out summary
	type part struct{ num, size int }
	var parts []part
	for _, r := range logs {
		q, err := url.ParseQuery(r.Query)
		if err != nil {
			log.Fatal(err)
		}
		switch {
		case r.Method == "PUT" && q.Has("partNumber"):
			n, err := strconv.Atoi(q.Get("partNumber"))
			if err != nil {
				log.Fatal(err)
			}
			parts = append(parts, part{n, len(r.Body)})
		case r.Method == "PUT":
			out.put++
		case r.Method == "POST" && q.Has("uploads"):
			out.start++
		case r.Method == "POST" && q.Has("uploadId"):
			out.complete++
		case r.Method == "DELETE" && q.Has("uploadId"):
			out.abort++
		default:
			log.Fatalf("unexpected request: %s %s", r.Method, r.Query)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].num < parts[j].num })
	for i, p := range parts {
		if p.num != i+1 {
			log.Fatal("unexpected part order")
		}
		out.parts = append(out.parts, p.size)
	}
	return out
}

func run(name string, data []byte, declared int64, wantErr bool, want summary) {
	server := mock.New("example-bucket", "us-east-1")
	defer server.Close()

	key := aws.DeriveKey("", "fake-key", "fake-secret", "us-east-1", "s3")
	key.BaseURI = server.URL()
	bucket := s3.NewBucket(key, "example-bucket")
	err := bucket.WriteFrom(context.Background(), name, bytes.NewReader(data), declared)
	got, exists := server.ObjectContent(name)
	if wantErr {
		if !errors.Is(err, io.ErrUnexpectedEOF) || exists {
			log.Fatalf("expected short reader error without an object; got %v, %t", err, exists)
		}
	} else if err != nil || !exists || !bytes.Equal(got, data) {
		log.Fatalf("object not uploaded intact: %v", err)
	}
	if len(server.ListMultipartUploads()) != 0 {
		log.Fatal("unfinished upload")
	}

	logs := server.GetRequestLog()
	result := requests(logs)
	if result.put != want.put || result.start != want.start ||
		result.complete != want.complete || result.abort != want.abort ||
		len(result.parts) != len(want.parts) {
		log.Fatalf("unexpected request summary: %+v", result)
	}
	for i, size := range result.parts {
		if size != want.parts[i] {
			log.Fatal("incorrect part size")
		}
	}
	fmt.Printf("%s: source=%d declared=%d error=%v object=%t active_uploads=0\n", name, len(data), declared, err, exists)
	fmt.Printf("  requests=%d put=%d start=%d parts=%v complete=%d abort=%d\n",
		len(logs), result.put, result.start, result.parts, result.complete, result.abort)
}

func main() {
	small := bytes.Repeat([]byte{'A'}, 4*mib)
	large := bytes.Repeat([]byte{'A'}, 5*mib)
	large = append(large, bytes.Repeat([]byte{'B'}, 5*mib)...)
	large = append(large, bytes.Repeat([]byte{'C'}, mib)...)

	run("small", small, int64(len(small)), false, summary{put: 1})
	run("large", large, int64(len(large)), false,
		summary{start: 1, parts: []int{5 * mib, 5 * mib, mib}, complete: 1})
	run("short", large[:10*mib], int64(len(large)), true,
		summary{start: 1, parts: []int{5 * mib, 5 * mib}, abort: 1})
}
