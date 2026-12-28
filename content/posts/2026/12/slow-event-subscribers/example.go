package main

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/kelindar/event"
)

type change int

func (change) Type() uint32 { return 1 }

func wait(ch <-chan struct{}) {
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		panic("timed out")
	}
}

func main() {
	const total = 1001
	bus := event.NewDispatcher()
	defer bus.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	fastDone := make(chan struct{})
	slowDone := make(chan struct{})
	var fast, slow atomic.Int32

	defer event.Subscribe(bus, func(e change) {
		if e == 0 {
			close(entered)
			<-release
		}
		if slow.Add(1) == total {
			close(slowDone)
		}
	})()
	defer event.Subscribe(bus, func(e change) {
		if fast.Add(1) == total {
			close(fastDone)
		}
	})()

	event.Publish(bus, change(0))
	wait(entered)
	for i := 1; i < total; i++ {
		event.Publish(bus, change(i))
	}
	wait(fastDone)
	fmt.Printf("Before release: published=%d fast completed=%d slow completed=%d\n",
		total, fast.Load(), slow.Load())
	if slow.Load() != 0 {
		panic("slow handler completed before release")
	}

	close(release)
	wait(slowDone)
	fmt.Printf("After release:  published=%d fast completed=%d slow completed=%d\n",
		total, fast.Load(), slow.Load())
}
