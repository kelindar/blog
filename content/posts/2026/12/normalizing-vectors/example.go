package main

import (
	"fmt"
	"math"
	"slices"

	"github.com/kelindar/search"
)

func main() {
	query := []float32{5, 0}
	items := []struct {
		name   string
		vector []float32
	}{
		{"large", []float32{30, 40}},
		{"aligned", []float32{1, 0}},
		{"opposite", []float32{-1, 0}},
	}
	index := search.NewIndex[string]()
	for _, item := range items {
		v := item.vector
		dot := float64(query[0])*float64(v[0]) + float64(query[1])*float64(v[1])
		cosine := dot / (math.Hypot(float64(query[0]), float64(query[1])) *
			math.Hypot(float64(v[0]), float64(v[1])))
		fmt.Printf("%s: dot %.0f, cosine %.6f\n", item.name, dot, cosine)
		index.Add(slices.Clone(v), item.name)
	}
	results := index.Search(slices.Clone(query), 3)
	for _, result := range results {
		fmt.Printf("Q8 %s: %.6f\n", result.Value, result.Relevance)
	}
	if results[0].Value != "aligned" || results[1].Value != "large" || results[2].Value != "opposite" {
		panic("unexpected ranking")
	}
	if !slices.Equal(results, index.Search([]float32{500, 0}, 3)) {
		panic("scaling the axis query changed the result")
	}
	fmt.Println("scaled query: identical scores and order")
	v := []float32{3, 4}
	index.Add(v, "diagonal")
	fmt.Println("slice after Add:", v)
}
