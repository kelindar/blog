package main

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
)

func main() {
	ctx := context.Background()
	const name = "example-bucket"
	server := mock.New(name, "us-east-1")
	defer server.Close()
	key := aws.DeriveKey(server.URL(), "local-access", "local-secret", "us-east-1", "s3")
	bucket := s3.NewBucket(key, name)

	// Both workers read before either writes.
	_, err := bucket.Write(ctx, "counter", []byte("10"))
	check(err)
	a, _ := read(ctx, bucket, "counter")
	b, _ := read(ctx, bucket, "counter")
	_, err = bucket.Write(ctx, "counter", encode(a+1))
	check(err)
	_, err = bucket.Write(ctx, "counter", encode(b+1))
	check(err)
	value, _ := read(ctx, bucket, "counter")
	expect(value == 11, "unconditional final value")
	fmt.Println("unconditional: 2 applied writes, value", value)

	// Reset, and repeat with conditions.
	_, err = bucket.Write(ctx, "counter", []byte("10"))
	check(err)
	a, tagA := read(ctx, bucket, "counter")
	b, tagB := read(ctx, bucket, "counter")
	expect(tagA != "" && tagA == tagB, "same initial ETag")
	_, applied, err := bucket.WriteIf(ctx, "counter", encode(a+1), s3.IfMatch(tagA))
	check(err)
	expect(applied, "first update")
	_, applied, err = bucket.WriteIf(ctx, "counter", encode(b+1), s3.IfMatch(tagB))
	check(err)
	expect(!applied, "stale update rejected")
	fmt.Println("stale update applied:", applied)

	b, tagB = read(ctx, bucket, "counter")
	_, applied, err = bucket.WriteIf(ctx, "counter", encode(b+1), s3.IfMatch(tagB))
	check(err)
	expect(applied, "fresh update")
	value, _ = read(ctx, bucket, "counter")
	expect(value == 12, "conditional final value")
	fmt.Println("conditional: 3 attempts, 2 applied writes, value", value)

	// The same server also supports create-only PUTs.
	_, created, err := bucket.WriteIf(ctx, "manifest", []byte("1"), s3.IfNoneMatch("*"))
	check(err)
	expect(created, "initial creation")
	fmt.Println("first create:", created)
	_, created, err = bucket.WriteIf(ctx, "manifest", []byte("2"), s3.IfNoneMatch("*"))
	check(err)
	expect(!created, "duplicate rejected")
	value, _ = read(ctx, bucket, "manifest")
	expect(value == 1, "original manifest remains")
	fmt.Println("second create:", created, "original value:", value)
}

func read(ctx context.Context, bucket *s3.Bucket, key string) (int, string) {
	f, err := bucket.OpenContext(ctx, key)
	check(err)
	defer f.Close()
	file, ok := f.(*s3.File)
	expect(ok, "object, not prefix")
	data, err := io.ReadAll(file)
	check(err)
	value, err := strconv.Atoi(string(data))
	check(err)
	expect(file.ETag != "", "ETag present")
	return value, file.ETag
}

func encode(value int) []byte { return []byte(strconv.Itoa(value)) }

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
