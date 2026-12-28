package main

import (
	"fmt"
	"reflect"

	"github.com/kelindar/search"
)

type doc struct{ ID, Group string }

func filter(results []search.Result[doc], group string, k int) []string {
	ids := make([]string, 0, k)
	for _, r := range results {
		if r.Value.Group == group && len(ids) < k {
			ids = append(ids, r.Value.ID)
		}
	}
	return ids
}
func run(excluded int) {
	all := search.NewIndex[doc]()
	target := search.NewIndex[doc]()
	for i := 0; i < excluded; i++ {
		all.Add([]float32{1, 0}, doc{fmt.Sprintf("other-%03d", i), "other"})
	}
	for i, v := range [][]float32{{0.6, 0.8}, {0, 1}} {
		d := doc{fmt.Sprintf("target-%d", i+1), "target"}
		all.Add(append([]float32(nil), v...), d)
		target.Add(v, d)
	}
	fmt.Printf("Rows: total=%d, target=%d\n", all.Len(), target.Len())
	for _, n := range []int{2, excluded, excluded + 1, excluded + 2} {
		got := filter(all.Search([]float32{1, 0}, n), "target", 2)
		want := min(2, max(0, n-excluded))
		if len(got) != want {
			panic(fmt.Sprintf("n=%d want %d results, got %v", n, want, got))
		}
		fmt.Printf("global top %d then filter: %v\n", n, got)
	}
	got := filter(target.Search([]float32{1, 0}, 2), "target", 2)
	if !reflect.DeepEqual(got, []string{"target-1", "target-2"}) {
		panic("incorrect partition results")
	}
	fmt.Printf("target partition top 2: %v\n", got)
}
func main() { run(4); run(100) }
