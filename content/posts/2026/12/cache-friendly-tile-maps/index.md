---
title: Why Store a Game Map in 3x3 Pages?
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Games, Data Structures, Performance]
comments: true
draft: true
cover:
  image: img/page-layout.svg
excerpt: "How grouping neighboring tiles into small pages changes the way we access a large 2D grid, and what that costs in memory."
---

Let's say we're making a tile-based game with a map of 3,000 by 3,000 tiles. Each tile needs to tell us what kind of terrain is there, whether we can walk on it, and perhaps which sprite to use.

If all this information can fit into a 32-bit integer, we can store the entire map in a single slice of `uint32`. That's a perfectly reasonable way of doing it. We just need to calculate the index of a tile from its coordinates.

However, a lot of the operations we'll be performing on this map involve tiles that are close to one another in two dimensions. A path search, for example, will repeatedly look at the four neighboring tiles. In a simple row-by-row layout, the tile directly below us is 3,000 integers away in memory, or 12 KB.

I wanted to explore a slightly different layout when building [kelindar/tile](https://github.com/kelindar/tile).

## Putting neighboring tiles together

Instead of storing the map a row at a time, we can divide it into small blocks of 3 by 3 tiles. In the library I call these pages (nothing to do with operating system memory pages).

A page holds nine tile values in an array, a mutex and a few other fields. On a 64-bit Go build, the whole structure occupies 64 bytes.

![The map is divided into 3-by-3 pages. A page has nine 4-byte tile values and 28 bytes of other fields and padding.](img/page-layout.svg)

To find the tile at position (7, 4), we divide both coordinates by 3. It's in page (2, 1). Within that page, it's in column 1 and row 1, so its index in the array of nine values is 4. There's no need to follow a pointer for each individual tile.

An interesting detail here is that we're fitting more than just the nine integers into 64 bytes. There's a map of objects present on the page, for example. Water or an empty patch of land may never contain any objects, so the actual map is only allocated when we add something to that page.

## Looking around a tile

Many processors have cache lines of 64 bytes. A cache line is essentially a block of bytes brought into the CPU's cache together. So if I'm reading the value of a tile in the middle of one of our pages, there's a good chance the values of all four neighbors are nearby in memory as well.

Here's what happens at three different positions:

![At an interior tile of a page, four neighbors are in the same page. At a page edge, one neighbor is in another page. At a page corner, two neighbors are in two other pages.](img/neighbors.svg)

If we're in the center of a page, we only read from one page to get our four neighbors. At a page edge we touch two, and at a corner we touch three. The library's `Neighbors` method selects the pages based on the coordinates and returns the direct neighbors (no diagonals).

That doesn't mean we always fetch exactly one, two or three cache lines. The Go type occupies 64 bytes but isn't explicitly aligned to a 64-byte boundary. Also, some of the data might already be in the cache. What we're counting here is the number of logical pages, rather than measuring cache misses.

## Looking at a rectangle

The nice thing about organizing the data in pages is that we also have an idea of which pages to look at when querying a rectangle. Let's say we want to see what terrain is within a 100 by 100 area:

```go
grid := tile.NewGridOf[uint32](300, 300)
grid.WriteAt(101, 101, 1)

var count int
grid.Within(tile.At(100, 100), tile.At(200, 200),
    func(_ tile.Point, t tile.Tile[uint32]) {
        if t.Value() == 1 {
            count++
        }
    })
```

This counts the tiles with value 1 in the area. The [complete example](example.go) also checks the number of tiles returned and the page size.

The rectangle in this example intersects 34 by 34 pages, or 1,156 pages in total. Each of the nine positions in those pages is checked against the rectangle. That's 10,404 positions checked, of which exactly 10,000 are within the bounds.

For comparison, scanning the whole 300 by 300 map would mean looking at 90,000 tiles. We can obviously also implement a rectangle query using a simple row-major slice without scanning the whole map. The point of the pages here is to group nearby data together, not to make rectangle queries possible in the first place.

The [benchmark in the repository](https://github.com/kelindar/tile/blob/c3a5eaf85efd7cba577946b838ac60f802a6e33f/grid_test.go) has the following recorded results on an Intel i7-13700K, using a 768 by 768 grid:

| Operation | Time | Allocations |
| --- | ---: | ---: |
| Visit all 589,824 tiles | 830 µs | 0 |
| Visit a 100 by 100 rectangle | 24.5 µs | 0 |
| Visit four direct neighbors | 9.9 ns | 0 |

These are the existing traversal benchmark results. The benchmark callback saves the last point and tile cursor, rather than reading the terrain or doing anything particularly interesting with it. The grid was allocated before timing started. This isn't a comparison against another layout, but it does show that we can visit small parts of a large map without allocating anything on the heap in this particular workload. The [reproduction notes](reproduce.txt) include the exact benchmark and assumptions.

## What does this cost?

There's a memory trade-off in this design. Let's go back to our map with nine million tiles and calculate the size of the tile storage:

| Layout | Memory |
| --- | ---: |
| Flat slice of 32-bit values | 36 MB |
| 1,000,000 pages of 64 bytes | 64 MB |

That's an additional 28 MB. The page metadata and padding amount to roughly 3 extra bytes per tile. This is just the underlying storage, not the size of the entire application. Any object maps that get allocated, views, and the rest of the game state will take up memory too.

There's also a constraint on the dimensions of the map: both must be multiples of 3. Otherwise the constructor rounds them down to full pages. And while individual tile values use atomic operations, querying multiple tiles doesn't give us an atomic snapshot of the map.

If we just wanted to store some integers and occasionally scan a whole map, I'd probably start with the flat slice. It's smaller and easy to iterate through. The paged approach is interesting when the grid is dense, we frequently work on nearby tiles, and we want somewhere to keep additional state associated with small areas of the map.

The code is available at [github.com/kelindar/tile](https://github.com/kelindar/tile).
