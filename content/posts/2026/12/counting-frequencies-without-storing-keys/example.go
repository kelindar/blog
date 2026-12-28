package main

import (
	"fmt"

	"github.com/kelindar/approx"
)

func main() {
	// 4 rows, 8 columns. Construct hashes so that the target's
	// positions are distinct and each distractor hits just one.
	sketch, err := approx.NewCountMinWithSize(4, 8)
	check(err)
	target := hash(1, 0)
	if got := sketch.CountHash(target); got != 0 {
		panic("expected empty sketch")
	}
	fmt.Printf("0 other items: %d\n", sketch.CountHash(target))
	for i, lo := range []uint64{0, 7, 6, 5} {
		sketch.UpdateHash(hash(2, lo))
		want := uint(0)
		if i == 3 {
			want = 1
		}
		got := sketch.CountHash(target)
		if got != want {
			panic(fmt.Sprintf("step %d: got %d, want %d", i+1, got, want))
		}
		fmt.Printf("%d other items: %d\n", i+1, got)
	}

	// Ordinary callers can pass strings rather than making hashes.
	ordinary, err := approx.NewCountMin()
	check(err)
	ordinary.UpdateString("/posts")
	fmt.Printf("one /posts request: %d\n", ordinary.CountString("/posts"))
}

func hash(hi, lo uint64) uint64 {
	return (hi << 32) | lo
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
