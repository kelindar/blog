package main

import (
    "fmt"
    "reflect"

    "github.com/kelindar/tile"
)

func main() {
    grid := tile.NewGridOf[uint32](300, 300)
    grid.WriteAt(101, 101, 1)

    var visits, count int
    grid.Within(tile.At(100, 100), tile.At(200, 200),
        func(_ tile.Point, t tile.Tile[uint32]) {
            visits++
            if t.Value() == 1 {
                count++
            }
        })
    if visits != 10000 || count != 1 {
        panic(fmt.Sprintf("unexpected rectangle: visits=%d, matches=%d", visits, count))
    }
    fmt.Printf("rectangle: %d visits, %d matches\n", visits, count)

    // Inspect the actual page type without allocating a large map.
    pages, ok := reflect.TypeOf(grid).Elem().FieldByName("pages")
    if !ok {
        panic("missing page storage")
    }
    size := pages.Type.Elem().Size()
    if size != 64 {
        panic(fmt.Sprintf("unexpected page size on this build: %d", size))
    }
    fmt.Printf("page size: %d bytes\n", size)
    fmt.Printf("3000x3000: %d bytes paged, %d bytes flat\n",
        1000*1000*size, 3000*3000*4)

    // The middle page of a 9x9 map is away from the world boundary.
    small := tile.NewGridOf[uint32](9, 9)
    var histogram [4]int
    for y := int16(3); y < 6; y++ {
        for x := int16(3); x < 6; x++ {
            touched := make(map[tile.Point]struct{})
            small.Neighbors(x, y, func(p tile.Point, _ tile.Tile[uint32]) {
                touched[tile.At(p.X/3, p.Y/3)] = struct{}{}
            })
            histogram[len(touched)]++
        }
    }
    if histogram != [4]int{0, 1, 4, 4} {
        panic(fmt.Sprintf("unexpected neighbor pages: %v", histogram))
    }
    fmt.Printf("positions by page count: one=%d, two=%d, three=%d\n",
        histogram[1], histogram[2], histogram[3])
}
