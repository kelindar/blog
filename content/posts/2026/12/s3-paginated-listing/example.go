// See evidence.txt for the tested dependency and commands.
package main

import (
	"context"
	"fmt"
	"net/url"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
)

func main() {
	server := mock.New("demo-bucket", "us-east-1")
	defer server.Close()
	for i := range 2500 {
		server.PutObject(fmt.Sprintf("reports/%04d.json", i), []byte("{}"))
	}
	key := aws.DeriveKey("", "fake-key", "fake-secret", "us-east-1", "s3")
	key.BaseURI = server.URL()
	bucket := s3.NewBucket(key, "demo-bucket")
	ctx := context.Background()

	before := server.RequestCount()
	count := 0
	for entry, err := range bucket.List(ctx, "reports") {
		check(err)
		if entry.IsDir() {
			panic("unexpected directory")
		}
		count++
		if count == 10 {
			break
		}
	}
	assertRequests(server, before, count, 10, 1)

	before = server.RequestCount()
	count = 0
	for _, err := range bucket.List(ctx, "reports") {
		check(err)
		count++
	}
	assertRequests(server, before, count, 2500, 3)

	before = server.RequestCount()
	entries, err := bucket.ReadDir("reports")
	check(err)
	assertRequests(server, before, len(entries), 2500, 3)
}

func assertRequests(server *mock.Server, before, count, wantCount, wantRequests int) {
	requests := server.GetRequestLog()[before:]
	if count != wantCount || len(requests) != wantRequests {
		panic("unexpected counts")
	}
	fmt.Printf("entries=%d HTTP requests=%d\n", count, len(requests))
	for i, req := range requests {
		q, err := url.ParseQuery(req.Query)
		check(err)
		hasToken := q.Get("continuation-token") != ""
		if req.Method != "GET" || q.Get("list-type") != "2" || q.Get("prefix") != "reports/" || hasToken != (i > 0) {
			panic("unexpected listing request")
		}
		fmt.Printf("  LIST page=%d continuation=%t\n", i+1, hasToken)
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
