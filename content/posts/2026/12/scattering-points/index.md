---
title: Scattering Points Without All the Clumps
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Procedural Generation, Sampling]
comments: true
draft: true
cover:
  image: img/point-distributions.svg
excerpt: "Random coordinates aren't always what we want. A tiny bitmap can help us scatter objects without placing them too close to each other."
---

Let's say we want to place some rocks or trees on a map. We could pick two random numbers for every tree, one for its X coordinate and one for its Y coordinate, and be done with it.

However, this tends to place some trees right next to each other and leave other parts of the map rather empty. That's perfectly fine if we want some clustering, but it's not particularly useful if we want some space between each tree.

I'd like to show a little technique I use in [kelindar/noise](https://github.com/kelindar/noise) to avoid this.

## The problem with random coordinates

Suppose we have a rectangle that's 192 by 128 pixels and we want to scatter some points with at least 8 pixels between them. Here's what happens when we draw 117 pairs of random coordinates, compared with a method that rejects nearby points.

![Actual plotted positions of 117 points with random coordinates, and 117 points from Sparse2. Orange lines show pairs less than 8 pixels apart.](img/point-distributions.svg)

Both plots contain exactly the same number of points. It's rather easy to see the problem on the left. Let's put some numbers on it:

| | Random coordinates | Sparse points |
| --- | ---: | ---: |
| Points | 117 | 117 |
| Closest pair | 1.4 pixels | 9 pixels |
| Pairs less than 8 pixels apart | 49 | 0 |

One way to avoid those 49 close pairs would be to check each new point against every point we've already placed and discard it if it's too close. That's not too bad when we only have a few points.

But checking 1,000 accepted points against each other would involve 499,500 pair comparisons, and that doesn't even include any of the candidates we rejected. We can do something a little smarter knowing that distant points can't possibly be too close to our new point.

## A small grid

Imagine overlaying a grid on top of the map. Once we've placed a tree, we mark its cell as occupied. Then when we try to place another tree, we only have to look at nearby cells.

The implementation in noise works in units where the requested minimum distance is 1, rather than 8 pixels. It uses cells of size 0.5 units and rejects a candidate if any cell within two indices of it is already occupied. The check involves at most 25 cells.

![An occupied cell blocks a square neighborhood of 25 grid cells, including some diagonal candidates farther than one unit.](img/occupancy-grid.svg)

What's interesting is that we don't even need to store the original coordinates in the grid. We only need one bit per cell to remember if it's occupied. I use my [bitmap package](https://github.com/kelindar/bitmap) for that.

This is deliberately a little conservative. A candidate can be far enough from the actual point, but still fall within the 5 by 5 block of cells. For example, the two points shown in the diagram are about 1.41 units apart, but the second one would still be rejected.

If we wanted to pack in as many points as possible, we could store coordinates in each occupied cell and calculate the exact distance to candidates in neighboring cells. The bitmap check is simpler and gives up some density in exchange.

## How do we choose the points?

The grid helps us reject candidates quickly, but we still need to choose where to try to place one. Noise iterates through a lattice of cells, starting near the center and then moving outwards in square rings. It adds a little deterministic random offset to each candidate, with up to two attempts per lattice position in two dimensions.

Every time we accept a point, we update the bitmap and yield the coordinates. By scaling the coordinates and clipping them to the requested rectangle, we can get integer pixel positions.

```go
var points [][2]int
for p := range noise.Sparse2(42, 192, 128, 8) {
    points = append(points, p)
}
```

The first number is the seed, then the width, the height and the minimum gap we want. The number of emitted points depends on where the candidates land. In this case we get 117, and the points in both plots are based on the same seed. The random plot just draws as many points as the sparse iterator emitted.

You also don't have to keep the points in a slice, as in the example above. You could draw each tree on the map as the iterator yields it, or stop when you've got enough points.

Here's the [Go example](example.go), the [reference calculation](reference.js) used for the figures, and the [details for reproducing the experiment](results.txt).

## How much does it cost?

For this 192 by 128 pixel rectangle with a gap of 8, the occupancy bitmap needs to cover 58 by 42 cells. That's 2,436 bits, or 312 bytes if we round up to whole 64-bit words. That's just the raw bitmap storage, not the full size of the generator or the output.

The [published noise benchmark](https://github.com/kelindar/noise/blob/57f5af2ebf9e794cd6239e6ef8e07a6bb7f73240/README.md#performance) takes about 26 microseconds to iterate through a 100 by 100 rectangle with a gap of 5 on an i7-13700K. That's for generating all emitted points, not per point, and doesn't include drawing them.

I wouldn't make the grid arbitrarily large. The amount of bitmap memory depends on the area we're covering and the required spacing, regardless of how many points we actually place. For a large world we might want to work in regions instead. But keep in mind that running a separate iterator for two neighboring regions doesn't guarantee spacing across their shared edge.

This is also not a Poisson-disk sampler. It rejects more points than an exact distance check would and doesn't promise a particular distribution or a fixed number of samples. If all I need is a reasonably spread-out collection of objects rather than a statistically precise sampling method, I find the grid approach quite handy.
