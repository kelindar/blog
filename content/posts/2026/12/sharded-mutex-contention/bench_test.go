package main

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kelindar/smutex"
)

// Keep neighboring counters apart so sharing the counter cache line does not
// hide differences between the locks.
type counter struct {
	n uint64
	_ [56]byte
}

func BenchmarkMutex(b *testing.B) {
	for _, distribution := range []string{"distinct", "collision"} {
		for _, kind := range []string{"single", "sharded"} {
			b.Run(distribution+"/"+kind, func(b *testing.B) {
				var single sync.RWMutex
				var sharded smutex.SMutex128
				var next atomic.Uint32
				var counters [512]counter
				b.ReportAllocs()
				b.RunParallel(func(pb *testing.PB) {
					worker := uint(next.Add(1) - 1)
					key := worker
					if distribution == "collision" {
						key *= 128
					}
					for pb.Next() {
						if kind == "single" {
							single.Lock()
							counters[worker].n++
							single.Unlock()
						} else {
							sharded.Lock(key)
							counters[worker].n++
							sharded.Unlock(key)
						}
					}
				})
			})
		}
	}
}
