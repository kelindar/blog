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
	s := timeline.New()
	start := time.Unix(0, 0)
	s.Seek(start)
	generation := 0
	callbacks, saves, skipped := 0, 0, 0
	var savedAt int64

	// Called on the same logical thread as Tick.
	restart := func() {
		generation++
		mine := generation
		s.RunAfter(func(now time.Time, _ time.Duration) bool {
			callbacks++
			if mine != generation {
				skipped++
				return false
			}
			saves++
			savedAt = now.UnixMilli()
			return false
		}, 40*time.Millisecond)
	}

	// Three edits at logical time 0, 20 and 40 ms; wait 40 ms after the last.
	for i := 0; i <= 10; i++ {
		switch i {
		case 0, 2, 4:
			restart()
		}
		s.Tick()
		if i < 8 {
			check(saves == 0)
		}
	}
	check(callbacks == 3 && skipped == 2 && saves == 1 && savedAt == 80)
	fmt.Printf("edits: 3, callbacks: %d, stale: %d, saves: %d, saved at %d ms\n", callbacks, skipped, saves, savedAt)
	// Invalidate the pending callback without enqueuing a replacement.
	restart()
	generation++
	for i := 11; i <= 15; i++ {
		s.Tick()
	}
	check(callbacks == 4 && skipped == 3 && saves == 1)
	fmt.Printf("after cancellation: callbacks: %d, stale: %d, saves: %d\n", callbacks, skipped, saves)
}
