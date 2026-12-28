package main

import (
	"testing"

	"github.com/kelindar/intmap"
)

var sink uint64

func BenchmarkRangeEach(b *testing.B) {
	old, fresh := maps()
	for _, item := range []struct {
		label string
		m     *intmap.Map
	}{{"old", old}, {"rebuilt", fresh}} {
		b.Run(item.label, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				sink = checksum(item.m)
			}
		})
	}
}
