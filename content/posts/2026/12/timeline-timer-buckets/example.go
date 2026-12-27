package main

import (
	"fmt"
	"time"

	"github.com/kelindar/timeline"
)

func check(ok bool) {
	if !ok {
		panic("unexpected scheduler result")
	}
}

func main() {
	start := time.Unix(0, 0)
	s := timeline.New()
	s.Seek(start)
	var ran []int64
	for _, ms := range []int64{55, 1050, 2050} {
		s.RunAt(func(now time.Time, _ time.Duration) bool {
			ran = append(ran, now.UnixMilli())
			return false
		}, time.UnixMilli(ms))
	}
	for i := 0; i <= 205; i++ {
		s.Tick()
		switch {
		case i < 5:
			check(len(ran) == 0)
		case i < 105:
			check(len(ran) == 1 && ran[0] == 50)
		case i < 205:
			check(len(ran) == 2 && ran[1] == 1050)
		default:
			check(len(ran) == 3 && ran[2] == 2050)
		}
	}
	fmt.Println("same bucket, actual times (ms):", ran)

	s = timeline.New()
	s.Seek(start)
	counts := make([]int, 100)
	for i := 0; i < 100; i++ {
		at := start.Add(time.Duration(i*10) * time.Millisecond)
		for j := 0; j < 100; j++ {
			s.RunAt(func(now time.Time, _ time.Duration) bool {
				check(now.Equal(at))
				counts[int(now.UnixMilli()/10)]++
				return false
			}, at)
		}
	}
	total := 0
	for i := 0; i < 100; i++ {
		s.Tick()
		check(counts[i] == 100)
		total += counts[i]
	}
	fmt.Printf("evenly distributed: %d ticks, %d tasks each, %d total\n", len(counts), counts[0], total)
}
