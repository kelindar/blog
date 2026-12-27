package main

import (
	"fmt"

	"github.com/kelindar/noise"
)

func enabled(seed uint32, userID uint64, percentage int) bool {
	return noise.IntN(seed, 100, userID) < percentage
}

func main() {
	const users = 10000

	var initial, expanded, reseeded, kept, keptReseeded int
	for id := uint64(0); id < users; id++ {
		old := enabled(42, id, 10)
		new := enabled(42, id, 20)
		other := enabled(43, id, 20)
		if old {
			initial++
		}
		if new {
			expanded++
		}
		if other {
			reseeded++
		}
		if old && new {
			kept++
		}
		if old && other {
			keptReseeded++
		}
		if noise.IntN(43, 100, id) != noise.IntN(42, 100, id^1) {
			panic("seed pairs no longer match")
		}
	}

	got := [5]int{initial, expanded, reseeded, kept, keptReseeded}
	want := [5]int{1022, 1996, 1996, 1022, 215}
	if got != want {
		panic(fmt.Sprintf("got %v, expected %v", got, want))
	}

	fmt.Printf("10%%, seed 42: %d\n", initial)
	fmt.Printf("20%%, seed 42: %d total, %d kept\n", expanded, kept)
	fmt.Printf("20%%, seed 43: %d total, %d kept\n", reseeded, keptReseeded)
	for id := uint64(0); id < 4; id++ {
		fmt.Println(id, noise.IntN(42, 100, id), noise.IntN(43, 100, id))
	}
}
