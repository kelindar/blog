package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"

	"github.com/kelindar/async"
)

func must(ok bool, message string) {
	if !ok {
		panic(message)
	}
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func countWaiters(n int, bridge bool) {
	tasks := make([]async.Task[int], n)
	channels := make([]<-chan struct{}, n)
	for i := range tasks {
		tasks[i] = async.NewTask(func(context.Context) (int, error) {
			panic("experiment tasks must remain unstarted")
		})
	}
	ready := make(chan struct{}, n)
	var wg sync.WaitGroup
	before := runtime.NumGoroutine()
	reused := 0
	for i, task := range tasks {
		if bridge {
			ch := make(chan struct{})
			channels[i] = ch
			wg.Add(1)
			go func() {
				defer wg.Done()
				ready <- struct{}{}
				_ = task.Wait()
				close(ch)
			}()
		} else {
			channels[i] = async.Done(task)
			if async.Done(task) == channels[i] {
				reused++
			}
		}
	}
	if bridge {
		for range n {
			<-ready
		}
	}
	parked := runtime.NumGoroutine() - before
	for _, ch := range channels {
		must(!isClosed(ch), "task signalled before completion")
	}
	for _, task := range tasks {
		task.Cancel()
	}
	for _, ch := range channels {
		<-ch
	}
	wg.Wait()

	if bridge {
		fmt.Printf("Wait adapter: extra goroutines=%d, tasks=%d\n", parked, n)
		must(parked == n, "unexpected goroutine count")
	} else {
		fmt.Printf("async.Done: extra goroutines=%d, reused channels=%d/%d\n", parked, reused, n)
		must(parked == 0 && reused == n, "unexpected completion count")
	}
}

func runningCancel() {
	started, release := make(chan struct{}), make(chan struct{})
	ctx := context.Background()
	task := async.Invoke(ctx, func(context.Context) (int, error) {
		close(started)
		<-release
		return 42, nil
	})
	<-started

	done := async.Done(task)
	task.Cancel()
	cancelled := task.State() == async.IsCancelled
	open := !isClosed(done)
	fmt.Printf("Cancel while running: state cancelled=%t, Done still open=%t, context cancelled=%t\n", cancelled, open, ctx.Err() != nil)
	must(cancelled && open && ctx.Err() == nil, "unexpected cancellation state")

	close(release)
	<-done
	value, err := task.Outcome()
	must(value == 0 && err != nil, "unexpected cancelled result")
	fmt.Printf("After body returns: Done closed=%t, result=%d, err=%v\n", isClosed(done), value, err)
}

func main() {
	fmt.Printf("Go %s, %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	switch {
	case len(os.Args) != 2:
		panic("use bridge, native or cancel")
	case os.Args[1] == "bridge":
		countWaiters(1000, true)
	case os.Args[1] == "native":
		countWaiters(1000, false)
	case os.Args[1] == "cancel":
		runningCancel()
	default:
		panic("unknown experiment")
	}
}
