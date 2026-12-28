package main

import (
	"fmt"
	"log"

	"github.com/kelindar/roaring"
)

func check(ok bool, msg string) {
	if !ok {
		log.Fatal(msg)
	}
}

// This is a diagnostic using the pinned library's own stream layout:
// a 4-byte container count, then a 2-byte key and 1-byte container type.
// Application code should normally use the public API rather than parse it.
func checkWire(b *roaring.Bitmap, size int, kind byte) {
	data := b.ToBytes()
	check(len(data) == size, fmt.Sprintf("wire size = %d, want %d", len(data), size))
	check(data[0] == 1 && data[1] == 0 && data[2] == 0 && data[3] == 0, "not exactly one container")
	check(data[4] == 0 && data[5] == 0 && data[6] == kind, "unexpected container key or type")
}

func addRange(b *roaring.Bitmap, first, end, stride uint32) {
	for i := first; i < end; i += stride {
		b.Set(i)
	}
}

func runCase(name string, a, b *roaring.Bitmap, size int, kind byte,
	expected func(uint32) bool) {
	a.Optimize()
	b.Optimize()
	check(a.Count() == 20_000 && b.Count() == 20_000, "unexpected input cardinality")
	checkWire(a, size, kind)
	checkWire(b, size, kind)

	matches := a.Clone(nil)
	matches.And(b)
	check(matches.Count() == 10_000, "unexpected intersection count")
	checkWire(matches, size, kind)
	for i := uint32(0); i < 65_536; i++ {
		check(matches.Contains(i) == expected(i), "intersection value mismatch")
	}
	check(!matches.Contains(65_536), "unexpected second container")
	check(a.Count() == 20_000 && b.Count() == 20_000, "inputs changed")
	fmt.Printf("%s: input=%d intersection=%d IDs, size=%d/%d bytes\n",
		name, a.Count(), matches.Count(), len(a.ToBytes()), len(matches.ToBytes()))
}

func main() {
	a, b := roaring.New(), roaring.New()
	addRange(a, 0, 10_000, 1)
	addRange(a, 20_000, 30_000, 1)
	addRange(b, 5_000, 15_000, 1)
	addRange(b, 25_000, 35_000, 1)
	runCase("runs", a, b, 19, 2, func(i uint32) bool {
		return i >= 5_000 && i < 10_000 || i >= 25_000 && i < 30_000
	})

	a, b = roaring.New(), roaring.New()
	addRange(a, 0, 40_000, 2)
	addRange(b, 20_000, 60_000, 2)
	runCase("alternating", a, b, 8_203, 1, func(i uint32) bool {
		return i >= 20_000 && i < 40_000 && i%2 == 0
	})
}
