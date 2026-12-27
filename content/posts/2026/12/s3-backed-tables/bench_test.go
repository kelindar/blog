package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/kelindar/table"
)

func fixture(tb testing.TB) (context.Context, *table.Store, *table.Table, *table.Store, *table.Table, string) {
	tb.Helper()
	ctx := context.Background()
	m := mock.New("table-bench", "us-east-1")
	tb.Cleanup(m.Close)
	key := aws.DeriveKey(m.URL(), "example", "example", "us-east-1", "s3")
	bucket := s3.NewBucket(key, "table-bench")
	open := func() *table.Store {
		s, err := table.New("s3://table-bench/data", table.WithBucket(bucket), table.WithRefreshInterval(time.Hour))
		if err != nil {
			tb.Fatal(err)
		}
		tb.Cleanup(func() {
			if err := s.Close(ctx); err != nil {
				tb.Error(err)
			}
		})
		return s
	}
	a := open()
	t, err := a.Open(ctx, "items", table.Schema{"name": "TEXT", "score": "REAL"})
	if err != nil {
		tb.Fatal(err)
	}
	var id string
	for i := range 1000 {
		row, r := t.Insert(ctx, func(row *table.Row) error {
			if err := row.Set("name", fmt.Sprintf("item-%d", i)); err != nil {
				return err
			}
			return row.Set("score", float64(i))
		})
		if row.ID() == "" {
			tb.Fatal(r.Wait())
		}
		id = row.ID()
		if (i+1)%128 == 0 {
			if err := a.Flush(ctx); err != nil {
				tb.Fatal(err)
			}
		}
	}
	if err := a.Flush(ctx); err != nil {
		tb.Fatal(err)
	}
	b := open()
	reader, err := b.Open(ctx, "items", nil)
	if err != nil {
		tb.Fatal(err)
	}
	if err := reader.Refresh(ctx); err != nil {
		tb.Fatal(err)
	}
	return ctx, a, t, b, reader, id
}

func BenchmarkTable(b *testing.B) {
	ctx, _, t, _, reader, id := fixture(b)
	b.Run("Read", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			row, err := t.Read(ctx, id)
			if err != nil || row.ID() != id {
				b.Fatal(err)
			}
		}
	})
	b.Run("Scan1000", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			n := 0
			for _, err := range t.Each(ctx) {
				if err != nil {
					b.Fatal(err)
				}
				n++
			}
			if n != 1000 {
				b.Fatal(n)
			}
		}
	})
	value := float64(1000)
	b.Run("DurableWrite", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			value++
			_, receipt := t.Write(ctx, id, func(row *table.Row) error { return row.Set("score", value) })
			if err := receipt.Wait(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("WriterToReader", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			value++
			_, receipt := t.Write(ctx, id, func(row *table.Row) error { return row.Set("score", value) })
			if err := receipt.Wait(); err != nil {
				b.Fatal(err)
			}
			if err := reader.Refresh(ctx); err != nil {
				b.Fatal(err)
			}
			row, err := reader.Read(ctx, id)
			if err != nil {
				b.Fatal(err)
			}
			got, ok := row.Get[float64]("score")
			if !ok || got != value {
				b.Fatalf("got %v", got)
			}
		}
	})
}

func TestRequestCounts(t *testing.T) {
	ctx, a, rows, b, reader, id := fixture(t)
	start, startB := a.Stats(), b.Stats()
	for range 1000 {
		if _, err := rows.Read(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	after := a.Stats()
	t.Logf("1000 warm local reads: GET=%d LIST=%d PUT=%d", after.Gets-start.Gets, after.Lists-start.Lists, after.Puts-start.Puts)
	_, receipt := rows.Write(ctx, id, func(row *table.Row) error { return row.Set("score", 2000.0) })
	if err := receipt.Wait(); err != nil {
		t.Fatal(err)
	}
	durable := a.Stats()
	t.Logf("one durable update: GET=%d LIST=%d PUT=%d", durable.Gets-after.Gets, durable.Lists-after.Lists, durable.Puts-after.Puts)
	if err := reader.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	endB := b.Stats()
	row, err := reader.Read(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := row.Get[float64]("score")
	if !ok || got != 2000 {
		t.Fatalf("got score %v", got)
	}
	t.Logf("one reader refresh: GET=%d LIST=%d PUT=%d", endB.Gets-startB.Gets, endB.Lists-startB.Lists, endB.Puts-startB.Puts)
}
