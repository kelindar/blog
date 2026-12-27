package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/kelindar/trend"
)

func main() {
	ctx := context.Background()
	db, err := trend.New(&memoryStore{data: make(map[string][]byte)},
		trend.WithReplica("example"),
		trend.WithCompaction(time.Hour, time.Minute))
	check(err)
	defer db.Close()

	// Two aligned minutes, old enough for compaction.
	start := time.Unix(120, 0).UTC()
	end := start.Add(2*time.Minute - time.Second)
	latency := db.Sketches("latency-ms")
	for range 90 {
		check(latency.Add(ctx, start, 10))
	}
	for range 9 {
		check(latency.Add(ctx, start.Add(time.Minute), 1000))
	}
	check(latency.Add(ctx, start.Add(time.Minute), 1200))

	minutes := query(ctx, latency, start, end, time.Minute)
	if len(minutes) != 2 || minutes[0].Count() != 90 || minutes[1].Count() != 10 {
		panic("unexpected minute buckets")
	}
	if minutes[0].Quantile(.95) != 10 || minutes[1].Quantile(.95) != 1200 {
		panic("unexpected minute quantiles")
	}
	fmt.Printf("minute 1: %d requests, p95 %.2fms\n", minutes[0].Count(), minutes[0].Quantile(.95))
	fmt.Printf("minute 2: %d requests, p95 %.2fms\n", minutes[1].Count(), minutes[1].Quantile(.95))

	raw := query(ctx, latency, start, end, 2*time.Minute)
	if len(raw) != 1 || raw[0].Count() != 100 || raw[0].Quantile(.95) != 1000 {
		panic("unexpected raw quantile")
	}
	fmt.Printf("raw: %d requests, p95 %.2fms\n", raw[0].Count(), raw[0].Quantile(.95))

	check(latency.Compact(ctx))
	compacted := query(ctx, latency, start, end, time.Minute)
	if len(compacted) != 2 || compacted[0].Count() != 90 || compacted[1].Count() != 10 {
		panic("unexpected compacted buckets")
	}
	merged := query(ctx, latency, start, end, 2*time.Minute)
	if len(merged) != 1 || merged[0].Count() != 100 || math.Abs(merged[0].Quantile(.95)-1001.7355108312473) > .001 {
		panic("unexpected merged sketch")
	}
	fmt.Printf("compacted: %d requests, p95 %.2fms\n", merged[0].Count(), merged[0].Quantile(.95))
}

func query(ctx context.Context, latency trend.Sketches, from, to time.Time, span time.Duration) []trend.Sketch {
	values, err := latency.Range(ctx, from, to, span)
	check(err)
	var out []trend.Sketch
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

// A tiny in-memory Store for this single-threaded example.
type memoryStore struct {
	data map[string][]byte
}

func (s *memoryStore) Load(_ context.Context, key string) ([]byte, error) {
	return append([]byte(nil), s.data[key]...), nil
}

func (s *memoryStore) Update(_ context.Context, key string, apply func([]byte) ([]byte, error)) error {
	data, err := apply(append([]byte(nil), s.data[key]...))
	if err != nil {
		return err
	}
	s.data[key] = append([]byte(nil), data...)
	return nil
}

func (s *memoryStore) Delete(_ context.Context, key string) error {
	delete(s.data, key)
	return nil
}

func (s *memoryStore) Close() error { return nil }
