//go:build amd64 && !noasm

package simd

import (
	"bytes"
	"fmt"
	"testing"
	"unsafe"
)

func mulGo(a, b, dst []byte) {
	for i := range a {
		dst[i] = a[i] * b[i]
	}
}

func mulSSE(a, b, dst []byte) {
	if len(a) != len(b) || len(dst) != len(a) || uint64(len(a)) > 1<<31-1 {
		panic("invalid input lengths")
	}
	uint8_simd_mul_sse(unsafe.SliceData(a), unsafe.SliceData(b), unsafe.SliceData(dst), uint64(len(a)))
}

func Example() {
	a := []byte{2, 3, 200}
	b := []byte{3, 4, 2}
	dst := make([]byte, len(a))
	mulSSE(a, b, dst)
	fmt.Println(dst)
	// Output: [6 12 144]
}

func fixture(n int) (a, b, dst []byte) {
	a, b, dst = make([]byte, n), make([]byte, n), make([]byte, n)
	for i := range a {
		a[i] = byte(17*i + 3)
		b[i] = byte(13*i + 7)
	}
	return
}

func testMultiply(t *testing.T, fn func(a, b, dst []byte)) {
	t.Helper()
	for _, n := range []int{0, 1, 15, 16, 17, 31, 32, 33, 127, 128, 129, 1024, 10000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			a, b, dst := fixture(n)
			want := make([]byte, n)
			mulGo(a, b, want)
			fn(a, b, dst)
			if !bytes.Equal(dst, want) {
				t.Fatal("result differs from Go")
			}
		})
	}
}

func TestSSE(t *testing.T) {
	testMultiply(t, mulSSE)
}

func benchmarkMultiply(b *testing.B, fn func(a, b, dst []byte)) {
	for _, n := range []int{100, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a, inputB, dst := fixture(n)
			want := make([]byte, n)
			mulGo(a, inputB, want)
			b.SetBytes(int64(n)) // logical output bytes, not total memory traffic
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				fn(a, inputB, dst)
			}
			b.StopTimer()
			if !bytes.Equal(dst, want) {
				b.Fatal("result differs from Go")
			}
		})
	}
}

func BenchmarkGo(b *testing.B) {
	benchmarkMultiply(b, mulGo)
}

func BenchmarkSSE(b *testing.B) {
	benchmarkMultiply(b, mulSSE)
}
