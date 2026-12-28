package main

import (
	"fmt"
	"slices"

	"github.com/kelindar/simd"
)

func main() {
	const n = 257
	a, b := make([]int32, n), make([]int32, n)
	x, y := make([]float32, n), make([]float32, n)
	for i := 0; i < n; i++ {
		a[i], b[i] = int32(i)-100, int32(2*i)
		x[i], y[i] = float32(i)*0.5, float32(i%7)*0.25
	}
	intWant, floatWant := make([]int32, n), make([]float32, n)
	for i := range a {
		intWant[i] = a[i] + b[i]
		floatWant[i] = x[i] * y[i]
	}

	intResult := simd.AddInt32s(make([]int32, n), a, b)
	floatResult := simd.MulFloat32s(make([]float32, n), x, y)
	if !slices.Equal(intWant, intResult) || !slices.Equal(floatWant, floatResult) {
		panic("SIMD output differs from scalar loop")
	}
	fmt.Printf("int32 add: %d/%d equal, first=%d last=%d\n",
		n, n, intResult[0], intResult[n-1])
	fmt.Printf("float32 multiply: %d/%d equal, first=%g last=%g\n",
		n, n, floatResult[0], floatResult[n-1])
}
