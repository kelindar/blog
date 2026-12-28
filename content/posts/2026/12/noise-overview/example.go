package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"math"
	"os"

	"github.com/kelindar/noise"
)

const (
	seed = uint32(12345)
	n    = 64
)

func main() {
	s := noise.NewSimplex(seed)
	another := noise.NewSimplex(seed)
	otherSeed := noise.NewSimplex(seed + 1)
	w := csv.NewWriter(os.Stdout)
	check(w.Write([]string{"x", "simplex", "white"}))

	var sumSimplex, sumWhite float64
	var previousSimplex, previousWhite float32
	var identical, changed int
	for i := 0; i < n; i++ {
		x := float32(i) / 8
		smooth, white := s.Eval(x), noise.White(seed, x)
		if smooth == another.Eval(x) && white == noise.White(seed, x) {
			identical++
		}
		if smooth != otherSeed.Eval(x) {
			changed++
		}
		if i > 0 {
			sumSimplex += math.Abs(float64(smooth) - float64(previousSimplex))
			sumWhite += math.Abs(float64(white) - float64(previousWhite))
		}
		previousSimplex, previousWhite = smooth, white
		check(w.Write([]string{
			fmt.Sprintf("%.3f", x),
			fmt.Sprintf("%.9g", smooth),
			fmt.Sprintf("%.9g", white),
		}))
	}
	w.Flush()
	check(w.Error())
	if identical != n || changed == 0 || sumSimplex >= sumWhite {
		log.Fatalf("unexpected comparison: identical=%d changed=%d sums=%f/%f", identical, changed, sumSimplex, sumWhite)
	}
	fmt.Fprintf(os.Stderr, "samples=%d; adjacent pairs=%d; same seed exact matches=%d; changed-seed simplex differences=%d\n", n, n-1, identical, changed)
	fmt.Fprintf(os.Stderr, "mean absolute adjacent change: simplex=%.6f, white=%.6f\n", sumSimplex/float64(n-1), sumWhite/float64(n-1))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
