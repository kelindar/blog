---
title: Finding Clusters Without Choosing How Many
date: 2026-12-28T16:24:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Algorithms, Clustering]
comments: true
draft: true
cover:
  image: img/density.svg
excerpt: "Grouping points by their neighbours rather than asking for a fixed number of clusters."
---

Imagine we have a few hundred samples on a map and want to find places where a lot of them are concentrated. We could group them into three or four clusters using k-means. But how would we know that there are three or four clusters in the first place?

There's a rather nice algorithm called [DBSCAN](https://cdn.aaai.org/KDD/1996/KDD96-037.pdf) which approaches the problem from a different angle. Instead of picking a number of clusters, we define what it means for an area to be dense. Points that are too far away from any dense area can be left out altogether.

## How many neighbours?

DBSCAN uses two parameters: a distance, usually called epsilon, and a minimum number of points within that distance (including the point itself).

Here's a map with eight points. Four are within 1.5 units of one another, another three are close together, and the eighth is quite far away from both groups.

![Eight points on a square grid. Four form group A, three form group B, and one isolated point C is outside the groups.](img/density.svg)

In this example we want at least two points within a radius of 1.5. A point with enough neighbours can start a cluster. The general idea is to expand the cluster through other points with enough neighbours, also collecting the nearby points which aren't dense enough on their own.

Some time ago I forked [sohlich/go-dbscan](https://github.com/sohlich/go-dbscan), with some tweaks to the API. The [Go implementation](https://github.com/kelindar/dbscan) needs to know how to identify a point and measure its distance from another point. For our little map that's just the usual Euclidean distance:

```go
func (p sample) Name() string { return p.id }

func (p sample) DistanceTo(other dbscan.Point) float64 {
    q := other.(sample)
    return math.Hypot(p.x-q.x, p.y-q.y)
}
```

Let's say we've already filled the slice with our eight points. We can then ask for clusters:

```go
groups := dbscan.Cluster(2, 1.5, points...)
```

I used unique IDs for the points, because the implementation uses their names to track visits.

## Changing the density

I ran the same fixture against the old Go fork with three combinations of the two parameters. The first two rows behave as you'd expect, but the third doesn't.

| Minimum points | Radius | Groups returned by fork | Unassigned |
| ---: | ---: | --- | ---: |
| 2 | 1.5 | 4 and 3 points | 1 |
| 2 | 0.75 | None | 8 |
| 3 | 1.5 | 4 points | 4 |

With the smaller radius, no point is close enough to any other point. The last row is more interesting. With three points in the B group, I would expect them to form a cluster, but they disappear.

It turns out that this particular fork checks density again during expansion, searching only the first point's neighbours and excluding the first point itself. That's different from standard DBSCAN: all three points in B should be counted at that radius. The little example uncovered a bug in the old fork, so I wouldn't use it for general-purpose clustering as it stands.

The important bit is that we never told it how many groups to find. The number of groups comes out of the distance and density we chose. An unassigned point also doesn't automatically mean it's a bad reading. Perhaps we simply chose a particularly small radius.

## A couple of caveats

This little fork searches through the points to find neighbours. To see how that scales I counted distance calculations on isolated points.

| Points | Distance calculations |
| ---: | ---: |
| 100 | 9,900 |
| 200 | 39,800 |

Twice as many points made about four times as much work. For a large dataset I'd want some form of spatial index so that we only have to check likely neighbours.


The original [1996 paper](https://cdn.aaai.org/KDD/1996/KDD96-037.pdf) is a good reference if you're implementing this yourself. Pay particular attention to how it expands a cluster from one core point to another, rather than only checking a single circle of neighbours. That's what lets the algorithm discover shapes which aren't necessarily round.

The results above come from a tiny synthetic dataset using the unmodified v0.0.1 fork in Go 1.27.5. I counted calls, not execution time. I've included both the working example and the failing case so it's easy to check the distinction rather than relying on the diagram alone.

[Complete example](example.go) | [Module](go.mod) | [Checksums](go.sum) | [Validation details](validation.txt) | [Fork source](https://github.com/kelindar/dbscan/tree/v0.0.1)
