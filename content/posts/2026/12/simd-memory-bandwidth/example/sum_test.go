package example

import (
	"fmt"
	"testing"

	"github.com/kelindar/simd"
)

func scalar(values []uint64) (total uint64) {
	for _, v := range values {
		total += v
	}
	return
}

func TestSum(t *testing.T) {
	for _, n := range []int{1, 8, 33, 2048, 1 << 24} {
		values := make([]uint64, n)
		for i := range values {
			values[i] = uint64(i%127 + 1)
		}
		if got, want := simd.SumUint64s(values), scalar(values); got != want {
			t.Fatalf("len %d: got %d, want %d", n, got, want)
		}
	}
}

func Example() {
	fmt.Println(simd.SumUint64s([]uint64{1, 2, 3, 4, 5, 6, 7, 8}))
	// Output: 36
}

var result uint64

func BenchmarkSum(b *testing.B) {
	for _, n := range []int{2048, 1 << 24} {
		values := make([]uint64, n)
		for i := range values {
			values[i] = uint64(i%127 + 1)
		}
		for _, method := range []struct{
			name string
			sum func([]uint64) uint64
		}{
			{"scalar", scalar},
			{"simd", simd.SumUint64s},
		} {
			b.Run(fmt.Sprintf("%s/%d", method.name, n), func(b *testing.B) {
				b.SetBytes(int64(len(values))*8)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					result = method.sum(values)
				}
			})
		}
	}
}
