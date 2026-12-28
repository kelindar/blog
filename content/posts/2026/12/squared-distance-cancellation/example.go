package main

import (
	"fmt"

	"github.com/kelindar/floats"
)

func main() {
	x := make([]float32, 32)
	y := make([]float32, len(x))
	for i := range x {
		x[i] = 1024
	}
	row := floats.NewFP16(x)
	for _, delta := range []float32{1.0 / 1024, 1.0 / 128, 0.25, 1, 2} {
		var normY float64
		for i := range y {
			y[i] = x[i] + delta
			normY += float64(y[i]) * float64(y[i])
		}
		xx := row.Dot(row)
		yy := float32(normY)
		xy := row.Dot(y)
		// Keep the three terms in float32, as in a stored-score pipeline.
		viaDot := float32(xx+yy) - float32(2*xy)
		direct := row.Quadrance(y)
		want := float32(len(x)) * delta * delta
		if direct != want {
			panic(fmt.Sprintf("delta=%g got %g expected %g", delta, direct, want))
		}
		fmt.Printf("delta=%-12g identity=%-12g direct=%-12g\n", delta, viaDot, direct)
	}
}
