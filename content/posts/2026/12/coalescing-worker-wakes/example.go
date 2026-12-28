package main

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/kelindar/async"
)

func main() {
	var version atomic.Int32
	var runs atomic.Int32
	started := make(chan int32, 4)
	release := make(chan struct{})

	worker := async.Pulse(context.Background(), 0, func(ctx context.Context) {
		n := runs.Add(1)
		started <- version.Load()
		if n == 1 {
			<-release
		}
	})

	version.Store(1)
	worker.Pulse()
	first := <-started

	// Change the desired state another 100 times during the first run.
	for v := int32(2); v <= 101; v++ {
		version.Store(v)
		worker.Pulse()
	}

	if runs.Load() != 1 {
		panic("unexpected concurrent invocation")
	}
	close(release)
	second := <-started
	worker.Cancel()
	_ = worker.Wait()

	if first != 1 || second != 101 || runs.Load() != 2 {
		panic("unexpected observations")
	}
	fmt.Printf("wake requests=101 runs=%d observed versions=%d,%d\n",
		runs.Load(), first, second)
}
