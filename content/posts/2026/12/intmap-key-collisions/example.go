package main

import (
	"fmt"
	"reflect"

	"github.com/kelindar/intmap"
)

func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}

// The public API gives us Capacity and Load. The reflection here only
// inspects the internal backing slice in order to verify the diagrams.
func slots(m *intmap.Map) []uint32 {
	data := reflect.ValueOf(m).Elem().FieldByName("data")
	keys := make([]uint32, data.Len()/2)
	for i := range keys {
		keys[i] = uint32(data.Index(2*i).Uint())
	}
	return keys
}

// Same slot calculation as the pinned version, converted from uint32
// element offsets to key/value slot indices.
func bucket(key uint32, capacity int) int {
	h := key*0x01000193 ^ 0x811c9dc5
	return int(h & uint32(capacity-1))
}

// Count the slot inspections prescribed by the actual lookup loop,
// for nonzero keys, without trying to time it.
func inspections(keys []uint32, key uint32) int {
	mask := len(keys) - 1
	p := bucket(key, len(keys))
	for distance := 0; ; distance++ {
		k := keys[p]
		if k == key || k == 0 {
			return distance + 1
		}
		occupantDistance := (p - bucket(k, len(keys))) & mask
		if occupantDistance < distance {
			return distance + 1
		}
		p = (p + 1) & mask
	}
}

func main() {
	m := intmap.New(3)
	m.Store(2, 20)
	m.Store(3, 30)
	m.Store(10, 100)
	keys := slots(m)
	require(reflect.DeepEqual(keys, []uint32{0, 0, 0, 2, 10, 3, 0, 0}), "unexpected insertion")
	_, found := m.Load(18)
	require(!found && inspections(keys, 18) == 3, "unexpected miss")
	fmt.Printf("before deletion: %v, missing key checks=%d\n", keys, inspections(keys, 18))

	m.Delete(2)
	v, ok := m.Load(10)
	require(ok && v == 100, "entry lost in deletion")
	require(reflect.DeepEqual(slots(m), []uint32{0, 0, 0, 10, 3, 0, 0, 0}), "unexpected deletion")
	fmt.Printf("after deletion: %v\n", slots(m))

	for _, step := range []uint32{1, 1024} {
		m := intmap.New(512)
		for i := uint32(1); i <= 512; i++ {
			m.Store(i*step, i)
		}
		keys := slots(m)
		require(m.Capacity() == 1024 && len(keys) == 1024, "unexpected capacity")
		total := 0
		for i := uint32(1); i <= 512; i++ {
			v, ok := m.Load(i * step)
			require(ok && v == i, "missing stored value")
			total += inspections(keys, i*step)
		}
		_, found := m.Load(513 * step)
		require(!found, "unexpected lookup hit")
		avg := float64(total) / 512
		miss := inspections(keys, 513*step)
		if step == 1 {
			require(avg == 1 && miss == 1, "unexpected sequential counts")
		} else {
			require(avg == 256.5 && miss == 513, "unexpected strided counts")
		}
		fmt.Printf("step=%d: capacity=%d, average hit=%.1f, miss=%d\n", step, m.Capacity(), avg, miss)
	}
	large := intmap.New(1000000)
	require(large.Capacity() == 2097152, "unexpected million-entry capacity")
	fmt.Printf("million-entry capacity=%d, backing bytes=%d\n", large.Capacity(), 8*large.Capacity())
}
