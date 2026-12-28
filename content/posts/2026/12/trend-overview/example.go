package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/kelindar/trend"
)

// A byte-store for this single-threaded experiment.
type memory map[string][]byte

func (m memory) Load(_ context.Context, key string) ([]byte, error) { return m[key], nil }
func (m memory) Update(_ context.Context, key string, fn func([]byte) ([]byte, error)) error {
	next, err := fn(m[key])
	if err == nil {
		m[key] = next
	}
	return err
}
func (m memory) Delete(_ context.Context, key string) error { delete(m, key); return nil }
func (m memory) Close() error                               { return nil }

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	ctx := context.Background()
	store := make(memory)
	db, err := trend.New(store, trend.WithCompaction(time.Hour, time.Minute), trend.WithReplica("example"))
	check(err)
	defer func() { check(db.Close()) }()
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(59 * time.Second)
	cpu := db.Samples("cpu")
	check(cpu.Set(ctx, start, 0.4))
	check(cpu.Set(ctx, start, 0.6))
	requests := db.Counters("requests")
	check(requests.Add(ctx, start, 3))
	check(requests.Add(ctx, start, 5))
	latency := db.Sketches("latency")
	for i := 1; i <= 1000; i++ {
		check(latency.Add(ctx, start.Add(time.Duration((i-1)%60)*time.Second), float64(i)))
	}
	samples, err := cpu.Values(ctx, start, end)
	check(err)
	for _, v := range samples {
		if v != 0.6 {
			panic("sample")
		}
		fmt.Printf("CPU at same second: %.1f\n", v)
	}
	counts, err := requests.Values(ctx, start, end)
	check(err)
	for _, v := range counts {
		if v != 8 {
			panic("count")
		}
		fmt.Printf("request deltas at same second: %.0f\n", v)
	}
	report := func(label string, exact bool) {
		values, err := latency.Values(ctx, start, end)
		check(err)
		points := 0
		for range values {
			points++
		}
		windows, err := latency.Range(ctx, start, end, time.Minute)
		check(err)
		for _, s := range windows {
			if s.Count() != 1000 || s.Min() != 1 || s.Max() != 1000 || s.Sum() != 500500 {
				panic("statistics")
			}
			if exact && (points != 60 || s.Quantile(.95) != 950) {
				panic("raw")
			}
			if !exact && (points != 1 || math.Abs(s.Quantile(.95)-950) > 10) {
				panic("compacted")
			}
			fmt.Printf("%s: %d time points, %d observations, min %.0f, max %.0f, p95 %.2f, %d encoded bytes\n", label, points, s.Count(), s.Min(), s.Max(), s.Quantile(.95), len(store["h:latency"]))
		}
	}
	report("raw", true)
	check(latency.Compact(ctx))
	report("compacted", false)
}
