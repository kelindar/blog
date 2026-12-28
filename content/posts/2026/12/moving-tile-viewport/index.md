---
title: "Moving a Camera Without Reloading the Whole Tile Map"
date: 2026-12-28T14:12:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Games, Data Structures, Tile Maps]
comments: true
draft: true
cover:
  image: img/viewport.svg
excerpt: "When a viewport scrolls over a map, most of its tiles may already be visible. We only need to find the ones entering the view."
---

Let's assume we're building a simple game with a fairly large 2D tile map. The camera sees a small portion of the map, and as the player moves, we have to figure out which tiles to draw.

One fairly obvious way of doing this would be to iterate through the whole viewport every time the camera moves. But if the camera only moves one or two tiles, most of that viewport hasn't changed.

So what if we could keep track of which tiles have entered the view, as well as changes to the tiles we're already looking at?

## Moving the viewport

Imagine we have a view that is 5 tiles wide and 4 tiles high. When we shift the view two tiles to the right, we still have 20 tiles in the view.

![A viewport of five columns moves right by two columns. Eight old tiles leave, twelve stay in view and eight new tiles enter.](img/viewport.svg)

There are 12 tiles that were already in the viewport. If we're keeping a local copy of the tiles, the only new data we need is 8 tiles, rather than all 20.

In [kelindar/tile](https://github.com/kelindar/tile), a `View` describes a rectangular viewport on a grid. We can create one and provide a callback which will see the tiles that enter it.

```go
grid := tile.NewGridOf[string](12, 9)
view := tile.NewView(grid, "camera")

view.Resize(tile.NewRect(1, 1, 6, 5), loadTile)
view.MoveBy(2, 0, loadTile)
```

The coordinates here are inclusive on the top and left, exclusive on the bottom and right. The initial viewport contains x coordinates 1 through 5 and y coordinates 1 through 4.

I counted the callbacks in a [small example](example.go), taking care to check their actual coordinates.

| Operation | Tile callbacks |
| --- | ---: |
| Create the initial view | 20 |
| Move two tiles to the right | 8 |
| Iterate through the resulting view | 20 |

This doesn't mean we only visit eight tiles internally. The grid is organized into 3x3 pages and the view examines pages affected by the change in the rectangle. It then passes the newly visible tiles to our callback. The numbers above count those callbacks, not every tile examined inside the grid.

It's the same idea as working out the difference between two rectangles. For the straight horizontal slide above, the newly visible region is just a vertical strip. If you're moving in multiple directions in one call, I would keep the loading function idempotent by coordinate. This version isn't an exact-once callback API for arbitrary rectangle changes.

## What if a visible tile changes?

A tile can also change without the camera moving. For example, someone might place an object on the tile or change which sprite is shown there.

The view subscribes to changes on the pages that intersect its viewport. Before delivering a notification, the grid checks whether the affected point actually lies in its rectangle.

In our new view, x coordinates 3 through 7 are visible. So (7, 2) is in view and (8, 2) isn't, even though both sit in the same 3x3 page.

```go
grid.WriteAt(7, 2, 11)
grid.WriteAt(8, 2, 22)
grid.WriteAt(11, 2, 33)

update := <-view.Inbox
```

The experiment received one update from those three writes. It was for (7, 2), and contained the old value 0 and the new value 11.

The reason I find the page-based subscription rather useful is that we needn't register one subscription for every individual tile. We can find candidate subscribers at page granularity, then test the precise tile coordinate.

There is a catch with this particular implementation: the view's inbox has room for 32 updates and a write can block if the channel fills up. In a real game I'd consume the inbox in a separate loop. The example only emits three writes and therefore doesn't need that machinery.

Also, once the view is no longer needed, call `Close()` to unsubscribe it. The method removes its subscriptions, but doesn't close the inbox channel.

The camera still needs to know what to remove when tiles leave its view, of course. For a small move, though, we can keep the tiles that overlap, load just the entering strip and update only the visible tiles that change.

[Complete example](example.go) | [Reproduction details](validation.txt) | [View implementation](https://github.com/kelindar/tile/blob/v1.7.0/view.go)
