//go:build amd64 && avx2 && !noasm

package simd

import (
	"testing"
	"unsafe"
)

func mulAVX2(a, b, dst []byte) {
	if len(a) != len(b) || len(dst) != len(a) || uint64(len(a)) > 1<<31-1 {
		panic("invalid input lengths")
	}
	uint8_simd_mul_avx2(unsafe.SliceData(a), unsafe.SliceData(b), unsafe.SliceData(dst), uint64(len(a)))
}

func TestAVX2(t *testing.T) {
	testMultiply(t, mulAVX2)
}

func BenchmarkAVX2(b *testing.B) {
	benchmarkMultiply(b, mulAVX2)
}
