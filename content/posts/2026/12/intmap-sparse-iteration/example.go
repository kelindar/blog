package main

import (
	"fmt"

	"github.com/kelindar/intmap"
)

const live, history = 512, 65536

func maps() (old, fresh *intmap.Map) {
	old = intmap.New(1)
	for key := uint32(1); key <= history; key++ {
		old.Store(key, key)
	}
	for key := uint32(live + 1); key <= history; key++ {
		old.Delete(key)
	}
	fresh = intmap.New(old.Count())
	old.RangeEach(fresh.Store)
	return
}

func checksum(m *intmap.Map) uint64 {
	var sum uint64
	m.RangeEach(func(key, val uint32) {
		sum += uint64(val)
	})
	return sum
}

func main() {
	old, fresh := maps()
	for _, item := range []struct {
		label string
		m     *intmap.Map
	}{{"old", old}, {"rebuilt", fresh}} {
		sum := checksum(item.m)
		if item.m.Count() != live || sum != live*(live+1)/2 {
			panic("unexpected count or checksum")
		}
		for k := uint32(1); k <= live; k++ {
			v, ok := item.m.Load(k)
			if !ok || v != k {
				panic("key lost")
			}
		}
		fmt.Printf("%s: entries=%d slots=%d array=%d bytes checksum=%d\n",
			item.label, item.m.Count(), item.m.Capacity(), item.m.Capacity()*8, sum)
	}
}
