package examples

import (
	rand1 "math/rand"
	rand2 "math/rand/v2"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/kelindar/xxrand"
)

var sink atomic.Uint64

// CPU time for the whole process (Linux), including all workers.
func cpuTime() int64 {
	var r syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
		panic(err)
	}
	return r.Utime.Nano() + r.Stime.Nano()
}

// Benchmark all generators with the same unbounded 64-bit operation.
func BenchmarkRandom(b *testing.B) {
	shared := rand1.New(rand1.NewSource(1))
	var mu sync.Mutex
	var workerID atomic.Uint64
	for _, c := range []struct {
		name   string
		worker func() func() uint64
	}{
		{"shared-locked", func() func() uint64 {
			return func() uint64 {
				mu.Lock()
				n := shared.Uint64()
				mu.Unlock()
				return n
			}
		}},
		{"global-v1", func() func() uint64 { return rand1.Uint64 }},
		{"global-v2", func() func() uint64 { return rand2.Uint64 }},
		{"worker-PCG", func() func() uint64 {
			r := rand2.New(rand2.NewPCG(workerID.Add(1), 2))
			return r.Uint64
		}},
		{"historical-xxrand", func() func() uint64 { return xxrand.Uint64 }},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			start := cpuTime()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				next := c.worker()
				var sum uint64
				for pb.Next() {
					sum += next()
				}
				sink.Add(sum)
			})
			b.StopTimer()
			b.ReportMetric(float64(cpuTime()-start)/float64(b.N), "cpu-ns/op")
		})
	}
}
