package main

import (
	"github.com/kelindar/bitmap"
	"github.com/kelindar/roaring"
	"math/rand"
	"testing"
)

type fixture struct {
	a, b   bitmap.Bitmap
	ar, br *roaring.Bitmap
	want   []uint32
}

func makeFixture(step uint32) fixture {
	f := fixture{ar: roaring.New(), br: roaring.New()}
	rng := rand.New(rand.NewSource(42))
	for i := uint32(0); i < 1<<16; i++ {
		id := i * step
		mask := rng.Uint32() & 3
		if mask&1 != 0 {
			f.a.Set(id)
			f.ar.Set(id)
		}
		if mask&2 != 0 {
			f.b.Set(id)
			f.br.Set(id)
		}
		if mask == 3 {
			f.want = append(f.want, id)
		}
	}
	return f
}

func BenchmarkIntersection(b *testing.B) {
	for _, shape := range []struct {
		name string
		step uint32
	}{{"compact", 1}, {"spread", 256}} {
		f := makeFixture(shape.step)
		d := append(bitmap.Bitmap(nil), f.a...)
		d.And(f.b)
		r := f.ar.Clone(nil)
		r.And(f.br)
		if d.Count() != len(f.want) || r.Count() != len(f.want) {
			b.Fatal("count mismatch")
		}
		for _, id := range f.want {
			if !d.Contains(id) || !r.Contains(id) {
				b.Fatalf("missing %d", id)
			}
		}
		b.Logf("%s: A=%d B=%d intersection=%d, dense A logical words=%d bytes", shape.name, f.a.Count(), f.b.Count(), len(f.want), len(f.a)*8)
		b.Run(shape.name+"/bitmap", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				d := append(bitmap.Bitmap(nil), f.a...)
				d.And(f.b)
			}
		})
		b.Run(shape.name+"/roaring", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r := f.ar.Clone(nil)
				r.And(f.br)
			}
		})
	}
}
