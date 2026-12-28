package main

import (
	"fmt"
	"time"

	"github.com/kelindar/timeline"
)

func main() {
	scheduler := timeline.New()
	base := time.Unix(0, 0)
	scheduler.Seek(base)
	const requested = 35 * time.Millisecond
	start := base.Add(20 * time.Millisecond)

	var times, elapsedTimes []time.Duration
	scheduler.RunEveryAt(func(now time.Time, elapsed time.Duration) bool {
		times = append(times, now.Sub(base))
		elapsedTimes = append(elapsedTimes, elapsed)
		return len(times) < 3
	}, requested, start)

	// Tick the simulated clock from 0ms through 200ms inclusive.
	for i := 0; i <= 20; i++ {
		scheduler.Tick()
	}
	fmt.Println("Requested interval:", requested)
	fmt.Println("Actual logical times:", times)
	fmt.Println("Reported elapsed:", elapsedTimes)
	fmt.Println("Callbacks after 200ms:", len(times))

	want := []time.Duration{20 * time.Millisecond, 50 * time.Millisecond, 80 * time.Millisecond}
	wantElapsed := []time.Duration{20 * time.Millisecond, 30 * time.Millisecond, 30 * time.Millisecond}
	if len(times) != len(want) {
		panic("unexpected callback count")
	}
	for i := range want {
		if times[i] != want[i] || elapsedTimes[i] != wantElapsed[i] {
			panic("unexpected logical time")
		}
	}
}
