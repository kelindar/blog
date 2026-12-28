package main

import "testing"

const benchmarkRows = 1_000_000
const benchmarkMatches = 300_000

func BenchmarkCountByScan(b *testing.B) {
	rows, _ := catalogue(benchmarkRows)
	b.ReportAllocs()
	for b.Loop() {
		count := 0
		for _, p := range rows {
			if p.inStock && (p.wireless || p.solar) && !p.discontinued {
				count++
			}
		}
		if count != benchmarkMatches {
			b.Fatalf("got %d, want %d", count, benchmarkMatches)
		}
	}
}

func BenchmarkCountByBitmap(b *testing.B) {
	_, idx := catalogue(benchmarkRows)
	b.ReportAllocs()
	for b.Loop() {
		matches := idx.wireless.Clone(nil)
		matches.Or(idx.solar)
		matches.And(idx.inStock)
		matches.AndNot(idx.discontinued)
		if count := matches.Count(); count != benchmarkMatches {
			b.Fatalf("got %d, want %d", count, benchmarkMatches)
		}
	}
}
