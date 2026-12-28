package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/kelindar/search"
)

const dims = 128
const queries = 16
const k = 10

func unit(rng *rand.Rand) []float32 {
	v := make([]float32, dims)
	var norm float64
	for i := range v {
		v[i] = float32(rng.NormFloat64())
		norm += float64(v[i]) * float64(v[i])
	}
	for i := range v {
		v[i] /= float32(math.Sqrt(norm))
	}
	return v
}

type hit struct {
	id    int
	score float64
}

func exact(rows [][]float32, q []float32) []hit {
	hits := make([]hit, len(rows))
	for i, v := range rows {
		var score float64
		for j, x := range v {
			score += float64(x) * float64(q[j])
		}
		hits[i] = hit{i, score}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	return hits[:k]
}
func run(n int) {
	rng := rand.New(rand.NewSource(7))
	idx := search.NewIndex[int]()
	rows := make([][]float32, n)
	for i := range rows {
		rows[i] = unit(rng)
		idx.Add(append([]float32(nil), rows[i]...), i)
	}
	matched := 0
	var elapsed time.Duration
	for i := 0; i < queries; i++ {
		q := unit(rng)
		want := exact(rows, q)
		start := time.Now()
		got := idx.Search(q, k)
		elapsed += time.Since(start)
		if len(got) != k {
			panic("wrong result count")
		}
		for _, g := range got {
			for _, w := range want {
				if g.Value == w.id {
					matched++
					break
				}
			}
		}
	}
	fmt.Printf("%d rows: float32=%d bytes Q8=%d bytes, overlap=%d/%d, mean search=%s\n", n, n*dims*4, n*(dims/32)*34, matched, k*queries, elapsed/queries)
	if matched < 145 {
		panic("unexpected overlap")
	}
}
func main() {
	index := search.NewIndex[string]()
	index.Add([]float32{1, 0}, "cat")
	index.Add([]float32{0, 1}, "dog")
	results := index.Search([]float32{1, 0}, 1)
	fmt.Println("Best:", results[0].Value)
	if results[0].Value != "cat" {
		panic("wrong best match")
	}
	run(1024)
	run(4096)
}
