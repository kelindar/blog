package main

import (
	"fmt"
	"log"
	"slices"

	"github.com/kelindar/tile"
)

const (
	planted tile.Value = 1 << iota
	watered
)

func main() {
	garden := tile.NewGridOf[string](9, 9)
	garden.WriteAt(2, 2, planted)
	garden.WriteAt(3, 3, planted)
	garden.WriteAt(4, 4, planted)
	garden.WriteAt(7, 7, planted)
	garden.MaskAt(3, 3, watered, watered)

	plot, ok := garden.At(3, 3)
	if !ok {
		log.Fatal("missing plot")
	}
	plot.Add("basil-2")
	plot.Add("label-2")

	var objects []string
	if err := plot.Range(func(id string) error {
		objects = append(objects, id)
		return nil
	}); err != nil {
		log.Fatal(err)
	}
	slices.Sort(objects)
	if plot.Value() != planted|watered || !slices.Equal(objects, []string{"basil-2", "label-2"}) {
		log.Fatalf("plot=%v objects=%v", plot.Value(), objects)
	}

	var count, plants, wateredCount int
	garden.Within(tile.At(2, 2), tile.At(6, 5), func(_ tile.Point, t tile.Tile[string]) {
		count++
		if t.Value()&planted != 0 {
			plants++
		}
		if t.Value()&watered != 0 {
			wateredCount++
		}
	})
	if count != 12 || plants != 3 || wateredCount != 1 {
		log.Fatalf("range count=%d planted=%d watered=%d", count, plants, wateredCount)
	}

	var total int
	garden.Each(func(tile.Point, tile.Tile[string]) { total++ })
	if total != 81 {
		log.Fatalf("grid count=%d", total)
	}

	fmt.Printf("Grid: %d tiles, %d bytes of uint32 values alone\n", total, total*4)
	fmt.Printf("Plot (3,3): value=%02b, objects=%v\n", plot.Value(), objects)
	fmt.Printf("Selected area: %d tiles, %d planted, %d watered\n", count, plants, wateredCount)
}
