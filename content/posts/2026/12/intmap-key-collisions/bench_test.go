package main

import (
	"testing"

	"github.com/kelindar/intmap"
)

var lookupValueSink uint64
var lookupHitSink int

func BenchmarkLookupPatterns(b *testing.B) {
	for _, tc := range []struct {
		name string
		step uint32
	}{
		{"sequential", 1},
		{"strided", 1024},
	} {
		// Setup is outside the sub-benchmarks and their timers.
		m := intmap.New(512)
		var hits, misses [512]uint32
		for i := range hits {
			hits[i] = (uint32(i) + 1) * tc.step
			misses[i] = 513 * tc.step
			m.Store(hits[i], uint32(i)+1)
		}
		if m.Count() != 512 || m.Capacity() != 1024 {
			b.Fatal("unexpected table size")
		}
		for i, key := range hits {
			if v, ok := m.Load(key); !ok || v != uint32(i)+1 {
				b.Fatal("unexpected hit setup", key)
			}
		}
		if _, ok := m.Load(misses[0]); ok {
			b.Fatal("unexpected miss setup")
		}

		b.Run(tc.name+"/hit", func(b *testing.B) {
			benchmarkLookups(b, m, &hits, true)
		})
		b.Run(tc.name+"/miss", func(b *testing.B) {
			benchmarkLookups(b, m, &misses, false)
		})
	}
}

func benchmarkLookups(b *testing.B, m *intmap.Map, queries *[512]uint32, hit bool) {
	var sum uint64
	var found int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, ok := m.Load(queries[i&511])
		sum += uint64(v)
		if ok {
			found++
		}
	}
	b.StopTimer()
	lookupValueSink = sum
	lookupHitSink = found

	var wantSum uint64
	var wantHits int
	if hit {
		rounds, tail := uint64(b.N/512), uint64(b.N%512)
		wantSum = rounds*(512*513/2) + tail*(tail+1)/2
		wantHits = b.N
	}
	if sum != wantSum || found != wantHits {
		b.Fatalf("lookup results: sum=%d, hits=%d; want sum=%d, hits=%d",
			sum, found, wantSum, wantHits)
	}
}
