---
title: "The Shortest Path Isn't Always the Cheapest"
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Pathfinding, Games]
comments: true
draft: true
cover:
  image: img/path-cost.svg
excerpt: "A few movement costs can change the route through a tile map without changing the map itself."
---

Let's say we're building a little game in which a character needs to walk across a muddy field. If the ground is all the same, finding the shortest path between two points makes sense. But walking through mud takes longer than walking along a dry path.

A nice way to deal with this is to give each type of terrain a cost, rather than simply declaring each tile blocked or not blocked.

## Giving tiles a cost

In [kelindar/tile](https://github.com/kelindar/tile), the `Path` function takes a callback which returns the cost of entering a tile. A cost of zero means that the tile is blocked.

For our map, let's use three terrain types:

```go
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
```

Here, a step into mud costs four units, versus one on dry ground. These are arbitrary units, but they could represent time or energy. The cost function doesn't change the contents of the grid.

## Going around the mud

I made a small 6×6 grid with four muddy tiles between two points. There's a dry path one row above.

![The direct path takes five moves through four muddy tiles, while the dry detour takes seven moves with a lower weighted cost.](img/path-cost.svg)

We can run a search like this:

```go
path, cost, found := grid.Path(from, to, terrainCost)
```

The returned path includes the starting and ending points. Its cost is the sum of the costs of entering each tile after the start, rather than the number of points in the slice.

I ran the search twice on the same grid, first making all walkable tiles cost one, and then making mud cost four.

| Rule | Moves | Cost under that rule |
| --- | ---: | ---: |
| All walkable tiles cost 1 | 5 | 5 |
| Mud costs 4, dry ground costs 1 | 7 | 7 |

With the second rule, going straight through the field would cost 17 units (four muddy steps at four units each, then one dry step). The detour takes two extra steps but costs only seven units. If we use these units as time, the longer route would take less than half as long.

I also turned a whole column into a wall, separating the two points. The function returned `found == false`.

## A different cost for a different character

The interesting part is that the choice of route belongs to the character, not to the terrain data.

We could have one character which moves equally well on both surfaces, while another is much slower in mud. Both can use the exact same tile grid, with different cost functions. We don't need to build a separate copy of the map.

The search in Tile explores the four cardinal neighbours of each position, using accumulated movement cost plus Manhattan distance to the destination as its priority. It keeps track of the cost and direction used to get to each tile, so it can reconstruct the path at the end.

One detail specific to this version is that the frontier uses 64 priority buckets and masks the priority to six bits. That works for this small example, where the relevant priorities don't wrap; I wouldn't assume that it always gives the globally optimal weighted route on a large map or with very large costs. If exact optimality is important, I'd test against a conventional priority-queue implementation.

This is one of those cases where a small extra bit of information in a grid turns out to be quite useful. A map can tell us not just where a character can go, but also where it makes sense to go.

[Complete example](example.go) | [Validation details](validation.txt) | [Library source](https://github.com/kelindar/tile/tree/v1.7.0)
