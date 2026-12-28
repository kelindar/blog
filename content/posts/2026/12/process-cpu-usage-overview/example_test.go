//go:build linux

package process_test

import (
	"fmt"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/kelindar/process"
)

func sample(t *testing.T, phase string) float64 {
	t.Helper()
	var cpu float64
	var rss, vss int64
	if err := process.ProcUsage(&cpu, &rss, &vss); err != nil {
		t.Fatal(err)
	}
	if math.IsNaN(cpu) || math.IsInf(cpu, 0) || cpu < 0 || rss <= 0 || vss <= 0 {
		t.Fatalf("invalid counters: CPU=%v RSS=%v VSS=%v", cpu, rss, vss)
	}
	fmt.Printf("%s CPU=%.1f%%\n", phase, cpu)
	return cpu
}

func TestBlogProcessOverview(t *testing.T) {
	time.Sleep(2200 * time.Millisecond)
	idle := sample(t, "idle")
	deadline := time.Now().Add(3300 * time.Millisecond)
	var sum uint64
	for time.Now().Before(deadline) {
		for i := uint64(0); i < 10000; i++ {
			sum ^= i + sum*3
		}
	}
	runtime.KeepAlive(sum)
	busy := sample(t, "busy")
	time.Sleep(2200 * time.Millisecond)
	rest := sample(t, "idle again")
	if busy <= idle || busy <= rest {
		t.Fatalf("busy sample not above idle: %.1f, %.1f, %.1f", idle, busy, rest)
	}
}
