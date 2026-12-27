package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/kelindar/table"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const name = "example-bucket"
	server := mock.New(name, "us-east-1")
	defer server.Close()
	server.SetRequestLogging(false)
	key := aws.DeriveKey(server.URL(), "local-access", "local-secret", "us-east-1", "s3")
	bucket := s3.NewBucket(key, name)
	open := func() (*table.Store, *table.Table) {
		store, err := table.New("s3://"+name+"/evaluations", table.WithBucket(bucket), table.WithRefreshInterval(time.Hour))
		check(err)
		messages, err := store.Open(ctx, "messages", table.Schema{"spam": "BOOLEAN"})
		check(err)
		return store, messages
	}

	store, messages := open()
	for i := range 10 {
		add(ctx, messages, i < 9)
	}
	v, err := messages.Pin(ctx)
	check(err)
	expect(v == 1, "first pin is version 1")
	for range 2 {
		add(ctx, messages, false)
	}
	check(store.Close(ctx))

	store, messages = open()
	defer func() { check(store.Close(ctx)) }()

	baseline, err := messages.Version(ctx, v)
	check(err)
	score(ctx, baseline, "version 1", 9, 10)
	score(ctx, messages, "live", 9, 12)
	expect(errors.Is(baseline.Refresh(ctx), table.ErrReadOnly), "pinned view is read-only")
	fmt.Println("pinned view rejects refresh: true")

	check(messages.Unpin(ctx, v))
	_, err = messages.Version(ctx, v)
	expect(errors.Is(err, table.ErrNotFound), "released pin cannot be reopened")
	fmt.Println("released pin cannot be reopened: true")
	score(ctx, baseline, "already open version 1", 9, 10)
}

func add(ctx context.Context, messages *table.Table, spam bool) {
	_, r := messages.Insert(ctx, func(row *table.Row) error {
		return row.Set("spam", spam)
	})
	check(r.Wait())
}

func score(ctx context.Context, messages *table.Table, name string, wantCorrect, wantTotal int) {
	correct, total := 0, 0
	// The classifier always predicts spam.
	for row, err := range messages.Each(ctx) {
		check(err)
		spam, ok := row.Get[bool]("spam")
		expect(ok, "label present")
		if spam {
			correct++
		}
		total++
	}
	expect(correct == wantCorrect && total == wantTotal, name)
	fmt.Printf("%s: %d/%d = %.0f%%\n", name, correct, total, 100*float64(correct)/float64(total))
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
