package main

import (
	"reflect"
	"testing"

	"github.com/kelindar/bitmap"
)

var sink []uint32

func BenchmarkPackedOrder(b *testing.B) {
	var live bitmap.Bitmap
	for id := uint32(0); id < 65536; id += 8 {
		live.Set(id)
	}

	byRank := make([]uint32, live.Count())
	byScan := make([]uint32, live.Count())

	fillRank := func() {
		live.Range(func(id uint32) { byRank[live.CountTo(id)] = id })
	}
	fillScan := func() {
		i := 0
		live.Range(func(id uint32) {
			byScan[i] = id
			i++
		})
	}

	fillRank()
	fillScan()
	if !reflect.DeepEqual(byRank, byScan) {
		b.Fatal("different packed orders")
	}

	b.Run("CountTo", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			fillRank()
		}
		sink = byRank
	})

	b.Run("Scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			fillScan()
		}
		sink = byScan
	})
}
