package main

import (
	"fmt"
	"log"

	"github.com/kelindar/tile"
)

const (
	road tile.Value = iota
	mud
	wall
)

func cost(v tile.Value) uint16 {
	switch v {
	case wall:
		return 0
	case mud:
		return 4
	default:
		return 1
	}
}
func main() {
	g := tile.NewGrid(6, 6)
	from, to := tile.At(0, 2), tile.At(5, 2)
	for x := 1; x <= 4; x++ {
		g.WriteAt(int16(x), 2, mud)
	}
	// Block the lower detour so the upper route is unambiguous in shape.
	for x := 0; x < 6; x++ {
		g.WriteAt(int16(x), 3, wall)
	}
	for _, rule := range []struct {
		name                string
		fn                  func(tile.Value) uint16
		wantSteps, wantCost int
	}{
		{"uniform", func(v tile.Value) uint16 {
			if v == wall {
				return 0
			}
			return 1
		}, 5, 5},
		{"weighted", cost, 7, 7},
	} {
		path, n, ok := g.Path(from, to, rule.fn)
		if !ok || len(path)-1 != rule.wantSteps || n != rule.wantCost || path[0] != from || path[len(path)-1] != to {
			log.Fatalf("%s got %v %d %t", rule.name, path, n, ok)
		}
		actual := 0
		for i, p := range path[1:] {
			t, ok := g.At(p.X, p.Y)
			if !ok || rule.fn(t.Value()) == 0 || p.DistanceTo(path[i]) != 1 {
				log.Fatalf("invalid path %v", path)
			}
			actual += int(rule.fn(t.Value()))
		}
		if actual != n {
			log.Fatal("cost mismatch")
		}
		fmt.Printf("%s: steps=%d cost=%d path=%v\n", rule.name, len(path)-1, n, path)
	}
	fmt.Println("direct route under weighted rule: 4*4+1 = 17")
	for y := 0; y < 6; y++ {
		g.WriteAt(3, int16(y), wall)
	}
	_, _, ok := g.Path(from, to, cost)
	if ok {
		log.Fatal("wall should disconnect destination")
	}
	fmt.Println("full barrier: no path")
}
