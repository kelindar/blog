// See evidence.txt for commands and the tested dependency.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"testing/fstest"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
)

func loadTheme(src fs.FS) (string, error) {
	body, err := fs.ReadFile(src, "settings.json")
	if err != nil {
		return "", err
	}
	var settings struct{ Theme string }
	err = json.Unmarshal(body, &settings)
	return settings.Theme, err
}

func main() {
	ctx := context.Background()
	server := mock.New("demo-bucket", "us-east-1")
	defer server.Close()
	key := aws.DeriveKey("", "fake-key", "fake-secret", "us-east-1", "s3")
	key.BaseURI = server.URL()
	bucket := s3.NewBucket(key, "demo-bucket")

	initial := []byte(`{"theme":"light"}`)
	local := fstest.MapFS{"settings.json": {Data: initial}}
	theme, err := loadTheme(local)
	check(err)
	if theme != "light" || server.RequestCount() != 0 {
		panic("unexpected local result")
	}
	fmt.Printf("local theme=%s, HTTP requests=%d\n", theme, server.RequestCount())

	for _, expected := range []string{"light", "dark"} {
		body, err := json.Marshal(map[string]string{"theme": expected})
		check(err)
		etag, err := bucket.Write(ctx, "settings.json", body)
		check(err)
		if etag == "" {
			panic("missing ETag")
		}
		theme, err := loadTheme(bucket)
		check(err)
		if theme != expected {
			panic("unexpected S3 result")
		}
		fmt.Printf("S3 theme=%s, written bytes=%d, ETag present=%t\n", theme, len(body), etag != "")
	}
	requests := server.GetRequestLog()
	expected := []string{"PUT", "GET", "PUT", "GET"}
	if len(requests) != len(expected) {
		panic("unexpected request count")
	}
	for i, request := range requests {
		if request.Method != expected[i] {
			panic("unexpected method")
		}
		fmt.Printf("%s %s\n", request.Method, request.Path)
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
