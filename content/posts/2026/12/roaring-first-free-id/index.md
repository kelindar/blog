---
title: "Finding the First Free ID in a Bitmap"
date: 2026-12-28T16:25:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Roaring, Data Structures]
description: "How a roaring bitmap finds an unused integer without probing every allocated one."
comments: true
draft: true
cover:
  image: img/first-free.svg
---

Suppose we've got a collection of objects in a game and want to keep their IDs fairly compact. We could always assign the next integer, but if an object is removed, why not reuse its ID?

A bitmap is quite a convenient way of keeping track of this. A set bit represents an ID in use and a zero bit represents one we can allocate. To reuse the lowest available integer, we need to find the first zero bit.

## Looking for a gap

The fairly obvious implementation is to start at zero and check each ID until we find one that's free.

```go
id := uint32(0)
for used.Contains(id) {
    id++
}
```

Now let's say IDs 0 through 65,535 are in use, along with ID 131,072. The first free ID is 65,536. The loop needs 65,537 calls to `Contains` to find it.

In [kelindar/roaring](https://github.com/kelindar/roaring), the integer space is split into chunks of 65,536 possible values. Each container has a 16-bit key and stores the low 16 bits of the IDs in that chunk. We can take advantage of the fact that an empty chunk doesn't need a container at all.

![Container zero contains IDs 0 through 65,535 and is full. Container one is absent, so its first ID, 65,536, is free. Container two stores ID 131,072.](img/first-free.svg)

The `MinZero()` method checks the existing containers in order. If the first one has a gap, we can return that ID. If it's full and the next container key isn't consecutive, we already know the next chunk is completely empty. There's no need to look at its individual bits.

Within a container, the representation matters too. If we have an array of values, we look for a missing number between adjacent entries. With runs, we look at the ends of the ranges. With a dense bitmap, we look for the first unset bit among its words.

## Trying it out

I filled the first container, added one ID in container two and optimized the bitmap. Then I removed ID 17 and put it back.

| Contents or change | First free ID | Membership probes |
| --- | ---: | ---: |
| Completely empty | 0 | 1 |
| First container full, container two present | 65,536 | 65,537 |
| Remove 17 | 17 | 18 |
| Add 17 back | 65,536 | 65,537 |
| Add 65,536 | 65,537 | 65,538 |

The last column counts checks performed by the simple loop, not operations performed internally by `MinZero()`. The latter returns the same answer in each case without repeatedly searching for the container of every individual ID.

We can use it like this:

```go
id, ok := used.MinZero()
if ok {
    used.Set(id)
}
```

The boolean indicates whether the bitmap can find a free bit. The loop shown earlier is just to illustrate the cost of probing; a real loop over a uint32 needs to handle exhausting the range rather than wrapping around to zero.

I also measured both ways of finding ID 65,536 with the bitmap already built. On an AMD EPYC 7763, the membership loop took between 1.6 and 2.5 milliseconds per lookup. `MinZero()` took between 34 and 476 nanoseconds. Neither method allocated memory in the benchmark.

These are three short runs on a shared machine, and the timings varied quite a bit. If we tend to allocate the next free ID after thousands of occupied ones, though, the difference in the amount of work is clear.

The [complete example and benchmark](example_test.go) check these cases, a small sparse array and a dense container with a missing value. See the [reproduction details](results.txt) for the exact code revision and test output.

## One other consideration

The bitmap helps us find a free number, but finding and reserving it are two separate operations. With concurrent allocators, I'd protect both operations using the same lock, otherwise two goroutines could pick the same ID.

Reusing IDs also comes with an issue that has nothing to do with bitmaps. Some part of the application may still have a reference to the old object. If we're going to recycle IDs, we need a way to distinguish those references, for example with a generation number.

For compact row positions or slots in an array where we can manage the lifetime of references, this is quite a nice alternative to keeping another data structure just to track which IDs are free.
