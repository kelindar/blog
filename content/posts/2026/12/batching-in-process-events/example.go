package main

import (
	"fmt"
	"sync"

	"github.com/kelindar/event"
)

type StockChanged struct {
	SKU uint64
}

func (StockChanged) Type() uint32 { return 1 }

func main() {
	bus := event.NewDispatcher()
	defer bus.Close()

	var done sync.WaitGroup
	done.Add(2)

	defer event.Subscribe(bus, func(e StockChanged) {
		fmt.Println("invalidate", e.SKU)
		done.Done()
	})()
	defer event.Subscribe(bus, func(e StockChanged) {
		fmt.Println("record", e.SKU)
		done.Done()
	})()
	event.Publish(bus, StockChanged{SKU: 42})

	done.Wait()
}
