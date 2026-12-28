// See evidence.txt for the dependency version and reproduction commands.
package main

import (
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
)

func names(src fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(src, dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}
		out = append(out, name)
	}
	return out, nil
}

func main() {
	files := fstest.MapFS{
		"reports/2026-11/events.csv":   {Data: []byte("id\n1\n")},
		"reports/2026-11/summary.json": {Data: []byte("{}")},
		"reports/2026-12/summary.json": {Data: []byte("{}")},
		"reports/index.json":           {Data: []byte("[]")},
		"reports-old/archive.json":     {Data: []byte("{}")},
	}

	server := mock.New("demo-bucket", "us-east-1")
	defer server.Close()
	for name, file := range files {
		server.PutObject(name, file.Data)
	}
	key := aws.DeriveKey("", "fake-key", "fake-secret", "us-east-1", "s3")
	key.BaseURI = server.URL()
	bucket := s3.NewBucket(key, "demo-bucket")

	local, err := names(files, "reports")
	if err != nil {
		log.Fatal(err)
	}
	cloud, err := names(bucket, "reports")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("local: %v\nS3:    %v\n", local, cloud)
	printRequests(server.GetRequestLog())

	before := server.RequestCount()
	var paths []string
	err = fs.WalkDir(bucket, "reports", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	sort.Strings(paths)
	fmt.Printf("walked files: %v\n", paths)
	printRequests(server.GetRequestLog()[before:])

	before = server.RequestCount()
	body, err := fs.ReadFile(bucket, "reports/index.json")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("read: %s\n", body)
	printRequests(server.GetRequestLog()[before:])
}

func printRequests(requests []mock.RequestLog) {
	fmt.Printf("HTTP requests: %d\n", len(requests))
	for _, request := range requests {
		query, err := url.ParseQuery(request.Query)
		if err != nil {
			log.Fatal(err)
		}
		if query.Get("list-type") == "2" {
			fmt.Printf("  LIST prefix=%q delimiter=%q max-keys=%q\n",
				query.Get("prefix"), query.Get("delimiter"), query.Get("max-keys"))
		} else {
			fmt.Printf("  %s %s\n", request.Method, strings.TrimPrefix(request.Path, "/"))
		}
	}
}
