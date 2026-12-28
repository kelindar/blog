package main

import (
	"fmt"
	"log"

	"github.com/kelindar/tile"
)

func main() {
	grid := tile.NewGridOf[string](12, 9)
	view := tile.NewView(grid, "map")
	entry := map[tile.Point]int{}

	count := func(p tile.Point, _ tile.Tile[string]) { entry[p]++ }
	view.Resize(tile.NewRect(1, 1, 6, 5), count)
	initial, n := len(entry), total(entry)
	if initial != 20 || n != 20 {
		log.Fatalf("initial view: %d distinct, %d callbacks", initial, n)
	}
	fmt.Printf("Initial view: %d distinct tiles, %d callbacks\n", initial, n)

	clear(entry)
	view.MoveBy(2, 0, count)
	if len(entry) != 8 || total(entry) != 8 {
		log.Fatalf("entered: %+v", entry)
	}
	for x := int16(6); x < 8; x++ {
		for y := int16(1); y < 5; y++ {
			if entry[tile.At(x, y)] != 1 {
				log.Fatalf("missing entered tile %d,%d", x, y)
			}
		}
	}
	fmt.Printf("Slide two tiles right: %d new tile callbacks\n", total(entry))

	visible := 0
	view.Each(func(tile.Point, tile.Tile[string]) { visible++ })
	if visible != 20 {
		log.Fatalf("new viewport: %d visible tiles", visible)
	}
	fmt.Printf("Full view scan: %d tiles\n", visible)

	grid.WriteAt(7, 2, 11)  // Inside new viewport.
	grid.WriteAt(8, 2, 22)  // Outside, but within the same grid page.
	grid.WriteAt(11, 2, 33) // Farther outside.
	if len(view.Inbox) != 1 {
		log.Fatalf("expected one observed write, got %d", len(view.Inbox))
	}
	update := <-view.Inbox
	if update.New.Point != tile.At(7, 2) || update.New.Value != 11 {
		log.Fatalf("wrong event: %+v", update)
	}
	fmt.Printf("Three writes: one update, (%d,%d) %d -> %d\n",
		update.New.X, update.New.Y, update.Old.Value, update.New.Value)

	if err := view.Close(); err != nil {
		log.Fatal(err)
	}
	grid.WriteAt(7, 2, 12)
	if len(view.Inbox) != 0 {
		log.Fatal("unexpected update after close")
	}
	fmt.Println("After Close: zero new updates")
}

func total(points map[tile.Point]int) int {
	sum := 0
	for _, n := range points {
		sum += n
	}
	return sum
}
