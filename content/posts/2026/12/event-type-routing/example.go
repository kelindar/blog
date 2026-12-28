package main

import (
	"fmt"
	"time"

	"github.com/kelindar/event"
)

type Change struct {
	Topic uint32
	Price int
}

func (c Change) Type() uint32 { return c.Topic }

type Other struct{}

func (Other) Type() uint32 { return 10 }

func check(ok bool) {
	if !ok {
		panic("unexpected route")
	}
}
func collect(ch <-chan int, want ...int) {
	deadline := time.After(3 * time.Second)
	for _, value := range want {
		select {
		case got := <-ch:
			check(got == value)
		case <-deadline:
			panic("missing event")
		}
	}
}

func conflict(bus *event.Dispatcher) (panicked bool) {
	defer func() { panicked = recover() != nil }()
	event.Subscribe(bus, func(Other) {})()
	return false
}
func main() {
	bus := event.NewDispatcher()
	defer bus.Close()

	// No registered group yet; there is no replay for new subscribers.
	event.Publish(bus, Change{10, 1})
	a, b := make(chan int, 8), make(chan int, 8)
	cancelA := event.SubscribeTo(bus, 10, func(c Change) { a <- c.Price })
	cancelB := event.SubscribeTo(bus, 20, func(c Change) { b <- c.Price })
	defer cancelB()
	event.Publish(bus, Change{10, 11})
	event.Publish(bus, Change{20, 21})
	event.Publish(bus, Change{10, 12})
	event.Publish(bus, Change{20, 22})
	collect(a, 11, 12)
	collect(b, 21, 22)
	fmt.Println("topic 10:", 11, 12)
	fmt.Println("topic 20:", 21, 22)
	cancelA()
	// Existing group retains its concrete Go type after unsubscribe.
	check(conflict(bus))
	fmt.Println("different Go type, same topic 10: panic")
	next := make(chan int, 8)
	cancelNext := event.SubscribeTo(bus, 10, func(c Change) { next <- c.Price })
	defer cancelNext()
	event.Publish(bus, Change{10, 13})
	collect(next, 13)
	select {
	case <-a:
		panic("removed subscriber received another event")
	default:
	}
	fmt.Println("new topic 10 subscriber:", 13)
}
