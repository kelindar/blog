//go:build linux

package main

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/kelindar/process"
)

const size = 32 << 20

type sample struct {
	rss int64
	vss int64
}

func read() sample {
	var cpu float64
	var s sample
	check(process.ProcUsage(&cpu, &s.rss, &s.vss))
	if s.rss < 0 || s.vss < 0 {
		log.Fatalf("invalid memory sample: %+v", s)
	}
	return s
}

func main() {
	if os.Getpagesize() != 4096 {
		log.Fatal("this process release assumes 4 KiB pages")
	}
	debug.SetGCPercent(-1)
	runtime.GOMAXPROCS(1)
	_ = read() // Warm up the sampler.
	before := read()

	buf, err := syscall.Mmap(-1, 0, size, syscall.PROT_READ|syscall.PROT_WRITE,
		syscall.MAP_PRIVATE|syscall.MAP_ANON)
	check(err)
	reserved := read()

	for i := 0; i < len(buf); i += os.Getpagesize() {
		buf[i] = 1
	}
	touched := read()

	check(syscall.Munmap(buf))
	released := read()

	if reserved.vss-before.vss < size || touched.rss-reserved.rss < size/2 {
		log.Fatalf("unexpected memory behavior: before=%+v reserved=%+v touched=%+v", before, reserved, touched)
	}
	for _, s := range []struct {
		name string
		v    sample
	}{
		{"before", before}, {"mapped", reserved}, {"touched", touched}, {"unmapped", released},
	} {
		fmt.Printf("%-9s RSS=%+8.3f MiB  VSS=%+8.3f MiB [delta RSS=%+8.3f MiB, VSS=%+8.3f MiB]\n",
			s.name, mib(s.v.rss), mib(s.v.vss), mib(s.v.rss-before.rss), mib(s.v.vss-before.vss))
	}
}

func mib(n int64) float64 { return float64(n) / (1 << 20) }

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
