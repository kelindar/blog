---
title: "Counting Frequencies Without Storing the Keys"
date: 2026-12-28 00:30:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Data Structures, Algorithms]
comments: true
draft: true
cover:
  image: img/collisions.svg
excerpt: "A count-min sketch estimates the frequency of an item without keeping a map of the items. It does this by deliberately allowing collisions."
---

Suppose we're writing some code to collect statistics on which URLs are being requested by a service. The obvious way to do it is to increment a counter in a map every time we serve a request. This works quite nicely until the number of different URLs we're seeing gets large.

For some applications we don't really need to know the exact count for a URL. I'd be quite happy to know it's been seen around 12,000 times, for example, if the alternative is keeping a huge map in memory.

There's a rather nice data structure for doing this called a count-min sketch.

## When hashes collide

Imagine that instead of keeping a map, we create an array of counters. We hash each item to decide which counter to increment. To estimate how many times we've seen the item, we hash it again and look at the counter.

Of course, if two items hash to the same position, both of them increment the same counter. We won't be able to separate their counts.

What if we keep multiple arrays of counters, using a different hash to select the position in each one? On every observation we increment a counter in each row. To estimate the frequency of an item, we take the minimum of the corresponding counters.

The intuition here is that although the counter in the first row may have been incremented by some unrelated item, we might get lucky with the second or third row and find a counter with fewer collisions. A small counter in even one row is useful information.

![An example with four rows and eight counters per row. The target's blue cells show the same positions in both panels. In the first, one unrelated hash has hit the first blue cell. In the second, four unrelated hashes have hit all four blue cells.](img/collisions.svg)

Let's make this a little more concrete. I've arranged a few hashes to cause particular collisions in a sketch with four rows of eight counters. The blue cells in the figure show the positions where our target item would be counted. We never actually insert the target.

| Other items inserted | Target's four counters | Estimated target count |
| ---: | --- | ---: |
| 0 | 0, 0, 0, 0 | 0 |
| 1 | 1, 0, 0, 0 | 0 |
| 2 | 1, 1, 0, 0 | 0 |
| 3 | 1, 1, 1, 0 | 0 |
| 4 | 1, 1, 1, 1 | 1 |

The first collision is harmless. So is the second, and even the third. Once we've had at least one collision with the target in every row, though, we get a false count of one for an item we've never seen. Here's the [example](example.go) with the actual hash values.

With exact counters, a count-min sketch can overestimate a frequency because of these collisions, but cannot underestimate it (assuming positive increments and no overflow).

## How many counters?

The choice of rows and columns determines how much space we allocate. Increasing the width gives each item more possible positions in each row. Increasing the depth gives us more estimates to choose from, at the cost of more work per update and lookup.

In [kelindar/approx](https://github.com/kelindar/approx), the default count-min sketch has four rows of 1,024 counters each. The counters themselves are 16-bit approximate counters, packed four into a 64-bit word. So the actual counter array takes 8,192 bytes, or 8KiB.

| Width | Depth | Counter storage |
| ---: | ---: | ---: |
| 1,024 | 4 | 8KiB |
| 4,096 | 4 | 32KiB |
| 1,024 | 8 | 16KiB |

We're counting the space for the counter matrix here, not the total process memory. There are also slice and object headers and shared lookup tables for the probabilistic counters. The rather interesting bit is that, once the matrix is allocated, we don't need to grow it as the stream brings in more distinct items.

There is a catch with the implementation. The individual counters are themselves probabilistic (using Morris counting). So unlike the version with exact counters, the reported frequency can also be too low, and the counters eventually saturate. The theoretical one-sided error guarantee of a count-min sketch with ordinary exact counters doesn't apply directly. We'd want to measure the accuracy on the kind of stream we actually expect to see.

## Using it

The library takes care of hashing the string, and incrementing the corresponding counters:

```go
sketch, err := approx.NewCountMin()
check(err)
sketch.UpdateString("/posts")
sketch.UpdateString("/archive")
fmt.Println(sketch.CountString("/posts"))
```

Note that we haven't stored any of the strings in the sketch itself. If at the end of the stream we ask which URLs we've seen, the sketch won't be able to tell us. We have to know which items we want to look up.

I would use this sort of structure to quickly estimate whether some item is popular enough to justify doing something more expensive, such as admitting it into a cache. I wouldn't use it to bill someone for an exact number of requests. For that we need an exact counter.

The [code](https://github.com/kelindar/approx) is on GitHub, along with the [reproduction details](reproduction.txt) for the numbers above.
