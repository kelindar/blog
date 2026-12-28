package main

import (
	"fmt"
	"math"

	"github.com/kelindar/floats"
)

func show[V floats.Vector](name string, v V, original, query []float32) {
	var sum float64
	for i, x := range original {
		d := float64(v.At(i) - x)
		sum += d * d
	}
	fmt.Printf("%-5s %3d bytes  dot=%8.5f  RMSE=%.6f\n", name, len(v.Bytes()), floats.Dot(v, query), math.Sqrt(sum/float64(len(original))))
}
func main() {
	short := floats.NewFP16([]float32{3, 4, 0})
	fmt.Println("FP16 example:", len(short.Bytes()), short.Dot([]float32{1, 0, 0}))
	if len(short.Bytes()) != 6 || short.Dot([]float32{1, 0, 0}) != 3 {
		panic("unexpected FP16 example")
	}
	values := make([]float32, 32)
	query := make([]float32, 32)
	var dot float32
	for i := range values {
		values[i] = float32(i-16) / float32(15)
		query[i] = float32((i%7)-3) / 3
		dot += values[i] * query[i]
	}
	fmt.Printf("FP32  %3d bytes  dot=%8.5f\n", 4*len(values), dot)
	show("FP16", floats.NewFP16(values), values, query)
	show("FP8", floats.NewFP8(values), values, query)
	show("FP4", floats.NewFP4(values), values, query)
	show("Q8", floats.NewQ8(values), values, query)
	show("Q4", floats.NewQ4(values), values, query)
	v := floats.NewQ8(values)
	if len(v.Bytes()) != 34 || v.Len() != len(values) || math.Abs(float64(v.Dot(query)-dot)) > 0.05 {
		panic("unexpected Q8 result")
	}
}
