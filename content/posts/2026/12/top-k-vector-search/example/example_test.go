package topk

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/kelindar/search"
)

func Example() {
	index := search.NewIndex[string]()
	index.Add([]float32{0, 1}, "orthogonal")
	index.Add([]float32{-1, 0}, "opposite")
	index.Add([]float32{3, 4}, "diagonal")
	index.Add([]float32{1, 0}, "aligned")

	for _, result := range index.Search([]float32{1, 0}, 2) {
		fmt.Println(result.Value)
	}

	// Output:
	// aligned
	// diagonal
}

func fixture(n, dims int) (*search.Index[int], []float32) {
	rng := rand.New(rand.NewPCG(42, 9))
	vector := make([]float32, dims)
	index := search.NewIndex[int]()
	for item := 0; item < n; item++ {
		for i := range vector {
			vector[i] = 2*rng.Float32() - 1
		}
		index.Add(vector, item)
	}
	for i := range vector {
		vector[i] = 2*rng.Float32() - 1
	}
	return index, vector
}

func TestTopK(t *testing.T) {
	index, query := fixture(1024, 384)
	// Search normalizes the input in place, so use independent copies.
	top := index.Search(append([]float32(nil), query...), 5)
	all := index.Search(append([]float32(nil), query...), index.Len())
	if len(top) != 5 || len(all) != 1024 {
		t.Fatal("unexpected result counts")
	}
	for i, result := range top {
		// Ties need not choose the same documents, but scores must match.
		if result.Relevance != all[i].Relevance {
			t.Fatalf("rank %d: top %v, full %v", i, result, all[i])
		}
	}
}

var sink []search.Result[int]

func BenchmarkTopK(b *testing.B) {
	index, query := fixture(10000, 384)
	work := make([]float32, len(query))
	for _, k := range []int{5, 10000} {
		b.Run(fmt.Sprintf("k=%d", k), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copy(work, query)
				sink = index.Search(work, k)
			}
			b.StopTimer()
			if len(sink) != k {
				b.Fatal("unexpected result count")
			}
		})
	}
}
