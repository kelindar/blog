---
title: "A Small 2D Grid for Tile-Based Games in Go"
date: 2026-12-28T14:30:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Games, Data Structures, Tile Maps]
comments: true
draft: true
cover:
  image: img/garden-grid.svg
excerpt: "A tile grid with room for both compact terrain values and objects, plus useful operations for game logic."
---

When building a tile-based game, I often want to answer two rather different questions about a map. What sort of terrain is at this position? And which objects are sitting on that tile?

We could use a big array of structs with quite a lot of information per cell. But most of the cells in a large map might be rather boring, such as plain ground or water, with no objects on them.

[kelindar/tile](https://github.com/kelindar/tile) is a small 2D grid engine in Go that makes a distinction between those two sorts of information. The grid itself is dense, but the collections of objects attached to tiles don't need to be created until they're used.

## A little map

Let's build a very small garden. Somewhere on our map there are a few planted plots, and we'd like to keep track of which of them have been watered.

```go
const (
    planted tile.Value = 1 << iota
    watered
)
garden := tile.NewGridOf[string](9, 9)
garden.WriteAt(3, 3, planted)
```

A `tile.Value` is a 32-bit unsigned integer. It's up to us what we store there. It could be a sprite number, flags describing the terrain, or some combination of the two.

We can set another bit on that plot without overwriting the first one.

```go
garden.MaskAt(3, 3, watered, watered)
```

The value is now binary `11`, representing both planted and watered. The grid implements the value updates atomically. It also offers `MergeAt` for updating a value from its previous state using compare and swap.

![A garden grid with three planted tiles inside the selected region, including one watered tile. A fourth planted tile is outside the query.](img/garden-grid.svg)

There are 81 tiles in a 9 by 9 map, so the raw 32-bit values account for just 324 bytes. This is not the total size of the grid, which has locks, metadata and space for object maps as well. Internally it organizes tiles into 3 by 3 pages, so the current constructor expects dimensions divisible by three.

## Putting objects on a tile

The garden was created as a `Grid[string]`. This lets us attach strings to tiles in addition to the packed numerical value. In a game this type could be the ID of an entity in another system.

```go
if plot, ok := garden.At(3, 3); ok {
    plot.Add("basil-2")
    plot.Add("label-2")
}
```

An object ID is a key in a set associated with the page. I'd use a unique ID here rather than the same string "basil" for every plant. We can enumerate the objects on the tile with `Range`, or remove one with `Del`. The value representing whether the ground has been watered remains separate from these objects.

## Asking spatial questions

Once we have a map, quite a few operations are naturally expressed as rectangles. Suppose we want to look at the rectangular garden bed and see how many of its plots still need water.

```go
garden.Within(tile.At(2, 2), tile.At(6, 5),
    func(_ tile.Point, t tile.Tile[string]) {
        if t.Value()&planted != 0 {
            // Check whether this plot needs water.
        }
    })
```

The rectangle includes its top and left edges but excludes the bottom and right. In a [small verified example](example.go) I planted four tiles, with three inside this rectangle and one outside, and watered one of the inside tiles.

| Query | Result |
| --- | ---: |
| Tiles across the whole grid | 81 |
| Tiles in the rectangle | 12 |
| Planted tiles in the rectangle | 3 |
| Watered tiles in the rectangle | 1 |
| Objects on the watered tile | 2 |

These are callback counts and values from the actual grid, rather than performance measurements.

There are a few other operations that are quite handy for game logic. `Neighbors` finds the directly adjacent tiles, and `Path` can use the terrain values to assign movement costs. A view can subscribe to changes in a rectangle on the map. Its inbox needs to be consumed, and the view needs to be closed when it's no longer used.

I'd use the library for a bounded, dense tile map in which we make quite a few spatial reads and updates. If the world were effectively infinite and almost all coordinates were unused, I would probably start with a sparse structure instead. The atomic updates are useful, but they aren't a transaction covering the state of a whole game.

[Complete example](example.go) | [Reproduction details and output](validation.txt) | [Library source](https://github.com/kelindar/tile/tree/v1.7.0)
