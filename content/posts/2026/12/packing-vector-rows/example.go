package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/kelindar/floats"
)

func separate(docs [][]float32) []floats.Q8 {
	rows := make([]floats.Q8, len(docs))
	for i, doc := range docs {
		rows[i] = floats.NewQ8(doc)
	}
	return rows
}

func packed(docs [][]float32) []floats.Q8 {
	dims := len(docs[0])
	stride := floats.SizeQ8(dims)
	raw := make([]byte, len(docs)*stride)
	rows := make([]floats.Q8, len(docs))
	for i, doc := range docs {
		rows[i] = floats.NewQ8(doc, raw[i*stride:(i+1)*stride])
	}
	return rows
}

func main() {
	const n, dims = 1024, 768
	docs := make([][]float32, n)
	rng := rand.New(rand.NewPCG(17, 29))
	for i := range docs {
		docs[i] = make([]float32, dims)
		for j := range docs[i] {
			docs[i][j] = 2*rng.Float32() - 1
		}
	}
	a, b := separate(docs), packed(docs)
	for i := range a {
		if !bytes.Equal(a[i].Bytes(), b[i].Bytes()) {
			panic("encoded rows differ")
		}
	}
	sa, sb := make([]float32, n), make([]float32, n)
	floats.DotBatch(sa, a, docs[0])
	floats.DotBatch(sb, b, docs[0])
	if !slices.Equal(sa, sb) {
		panic("scores differ")
	}

	fmt.Printf("%d rows, %d dimensions, %d bytes per row\n", n, dims, len(a[0].Bytes()))
	fmt.Printf("both layouts: %d encoded bytes, identical bytes and scores\n", n*len(a[0].Bytes()))
	fmt.Printf("separate allocations: %.0f\n", testing.AllocsPerRun(5, func() { a = separate(docs) }))
	fmt.Printf("packed allocations: %.0f\n", testing.AllocsPerRun(5, func() { b = packed(docs) }))

	// A borrowed row is a view, not a snapshot.
	view := floats.NewQ8(dims, b[0].Bytes())
	b[0].Encode(docs[1])
	if !bytes.Equal(view.Bytes(), a[1].Bytes()) {
		panic("borrowed view did not observe update")
	}
	fmt.Println("borrowed view observed the updated bytes")
}
