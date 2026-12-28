package roaring_test

import (
	"testing"

	"github.com/kelindar/roaring"
)

func firstFreeByProbe(used *roaring.Bitmap) (uint32, int) {
	for id := uint32(0); ; id++ {
		if !used.Contains(id) {
			return id, int(id) + 1
		}
	}
}

func usedIDs() *roaring.Bitmap {
	used := roaring.New()
	for id := uint32(0); id < 65536; id++ {
		used.Set(id)
	}
	used.Set(2 << 16)
	used.Optimize()
	return used
}

func TestBlogFirstFreeID(t *testing.T) {
	check := func(label string, used *roaring.Bitmap, want uint32) {
		t.Helper()
		id, ok := used.MinZero()
		probe, calls := firstFreeByProbe(used)
		if !ok || id != want || probe != want {
			t.Fatalf("%s: MinZero=%d (%t), probe=%d, want=%d", label, id, ok, probe, want)
		}
		t.Logf("%s: first free=%d, individual membership probes=%d", label, id, calls)
	}
	used := roaring.New()
	check("empty", used, 0)
	used.Set(7)
	check("sparse", used, 0)
	used.Set(0)
	used.Set(1)
	check("small gap", used, 2)

	used = usedIDs()
	check("entire container and one distant ID", used, 65536)
	used.Remove(17)
	check("reclaimed ID", used, 17)
	used.Set(17)
	check("reused ID", used, 65536)
	used.Set(65536)
	check("partial second container", used, 65537)

	// Non-contiguous values inside a dense container.
	mixed := roaring.New()
	for id := uint32(0); id < 20000; id++ {
		mixed.Set(id)
	}
	for id := uint32(20002); id < 65536; id += 2 {
		mixed.Set(id)
	}
	mixed.Optimize()
	check("dense with a gap", mixed, 20000)
}

var idResult uint32

func BenchmarkBlogFirstFreeID(b *testing.B) {
	used := usedIDs()
	b.Run("MinZero", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			idResult, _ = used.MinZero()
		}
	})
	b.Run("Contains loop", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			idResult, _ = firstFreeByProbe(used)
		}
	})
}
