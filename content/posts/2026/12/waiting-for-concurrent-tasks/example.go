package main

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/kelindar/async"
)

var (
	errPrice = errors.New("price unavailable")
	errStock = errors.New("stock unavailable")
)

func runBatch(limit int) {
	const total = 6
	entered := make(chan struct{}, total)
	release := make(chan struct{})
	var active, peak atomic.Int32
	tasks := make([]async.Task[int], total)

	for i := range tasks {
		tasks[i] = async.NewTask(func(context.Context) (int, error) {
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			entered <- struct{}{}
			<-release
			switch i {
			case 1:
				return 0, errPrice
			case 4:
				return 0, errStock
			default:
				return i, nil
			}
		})
	}

	batch := async.InvokeAll(context.Background(), limit, tasks)
	want := limit
	if limit == 0 {
		want = total
	}
	for range want {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			panic("batch did not start")
		}
	}
	select {
	case <-async.Done(batch):
		panic("batch finished before releasing tasks")
	default:
	}
	close(release)

	batchErr := batch.Wait()
	// All tasks have run since the parent context was never cancelled.
	failed := async.WaitAll(tasks...)
	if int(peak.Load()) != want ||
		!errors.Is(failed, errPrice) || !errors.Is(failed, errStock) {
		panic("unexpected peak or task errors")
	}
	if limit == 0 {
		if !errors.Is(batchErr, errPrice) || !errors.Is(batchErr, errStock) {
			panic("fork/join must report both errors")
		}
	} else if batchErr != nil {
		panic("bounded worker completion should be nil")
	}
	success := 0
	for _, task := range tasks {
		if _, err := task.Outcome(); err == nil {
			success++
		}
	}
	fmt.Printf("limit=%d peak=%d succeeded=%d failed=%d batchReportsError=%t joinedPrice=%t joinedStock=%t\n",
		limit, peak.Load(), success, total-success, batchErr != nil,
		errors.Is(failed, errPrice), errors.Is(failed, errStock))
}

func main() {
	runBatch(2)
	runBatch(0)
}
