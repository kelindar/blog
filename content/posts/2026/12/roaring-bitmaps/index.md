---
title: When Should You Use a Roaring Bitmap?
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Bitmaps, Indexing]
comments: true
draft: true
cover:
  image: img/bitmap-layout.svg
excerpt: "A bitmap stores one bit per possible value. Roaring changes the representation depending on how those values are distributed. Let's see how much that actually matters."
---

In my [post about columnar storage](/posts/2021/06/building-column/), I showed how we can use bitmaps to index a dataset. A bit represents a row, and we can combine multiple bitmaps to implement a query with simple bitwise operations.

But what if the number we're indexing isn't a row offset? What if it's a user ID, which can be rather large even if we only have a handful of users?

This is one of the more interesting differences between [kelindar/bitmap](https://github.com/kelindar/bitmap) and [kelindar/roaring](https://github.com/kelindar/roaring). Both represent sets of numbers, but what determines the size of that set in memory is quite different.

## A bit for every possible value

A bitmap is quite simple. In Go, we can represent it as a slice of `uint64`. Each element stores 64 bits, so we can find the bit corresponding to an integer using two operations:

```go
word := x >> 6
bit := x & 63
```

To set the bit, we OR that word with `1 << bit`. No hashing, no comparisons with other values. And no need to store the actual number.

Now let's say I have a million rows and want to index whether an item is in stock. That takes 125,000 bytes, or roughly 122 KiB, for the bits themselves. If 90% of the items are in stock or only 10%, the size of a bitmap spanning all those rows is the same.

This is especially nice when the data is already in memory. To find items both on sale and in stock, we AND the two bitmaps together, 64 rows at a time. SIMD instructions can process several of those words at once.

Now suppose we only have three items, with IDs 1, 65,537 and 1,000,000,000. If we use the IDs directly as bit positions, we end up needing 125,000,008 bytes just for the words. That's about 119 MiB for three numbers! There can also be some unused capacity in the underlying slice.

The problem isn't really the number of items, it's the space between them.

![A dense bitmap must cover every bit from zero up to the highest ID. A roaring bitmap stores only three populated chunks.](img/bitmap-layout.svg)

## Splitting up the numbers

A roaring bitmap splits a 32-bit number into two 16-bit integers. The high 16 bits identify a container, and the low 16 bits identify the value within it.

For example, the number 65,537 is actually `(1 << 16) + 1`. We can store it as the value 1 in container 1. We simply don't need to allocate containers for the chunks of ID space where nothing exists.

The other nice part is that we can represent the contents of each container differently depending on the data within it.

* For a handful of values, we can store a sorted array of 16-bit integers.
* If we have plenty of values scattered around the container, we can use a regular bitmap.
* If we have long sequences of consecutive numbers, we can store ranges instead.

A bitmap container needs 65,536 bits, or 8,192 bytes. An array of 4,096 16-bit integers also needs 8,192 bytes of payload. Beyond that point, the bitmap can use fewer bytes than the array. That's the payload break-even point, not a law of nature. My current implementation starts looking at changing the representation when an array exceeds 2,048 values. A run container may be a better fit. There are operation costs to consider as well as bytes.

![Inside a chunk of 65,536 positions, a sparse array of four values needs only eight payload bytes; a dense bitmap uses 8,192 bytes; a run can represent many consecutive values by its boundaries.](img/container-types.svg)

In my implementation, a dense container uses the same SIMD bitmap implementation from kelindar/bitmap. So the two libraries aren't exactly competing implementations. One of them actually uses the other.

## What does the API look like?

Let's say we have a set of items on sale and another set of items in stock. Here's the same intersection implemented using both libraries.

```go
package main

import (
    "fmt"

    "github.com/kelindar/bitmap"
    "github.com/kelindar/roaring"
)

func main() {
    var sale, stock bitmap.Bitmap
    saleR, stockR := roaring.New(), roaring.New()

    for _, id := range []uint32{3, 9, 130, 65538} {
        sale.Set(id)
        saleR.Set(id)
    }
    for _, id := range []uint32{9, 130, 65544} {
        stock.Set(id)
        stockR.Set(id)
    }

    sale.And(stock)
    saleR.And(stockR)

    fmt.Println(sale.Count(), saleR.Count()) // 2 2
    saleR.Range(func(id uint32) bool {
        fmt.Println(id) // 9, then 130
        return true
    })
}
```

If you'd like to run the example, save it as `main.go` and use Go 1.27 or later.

```sh
go mod init example
go get github.com/kelindar/bitmap@v1.7.0 github.com/kelindar/roaring@v0.1.4
go run .
```

Both AND operations mutate the first set, so keep a separate copy if you need the original index afterwards.

The result is identical, of course, but the operations are somewhat different behind the scenes. For two dense bitmaps, we work through the words they have in common. In roaring, we first find matching containers. Two sparse arrays can be intersected by merging their sorted values, and two bitmap containers can use a bitwise AND. We don't even have to touch the ID ranges that aren't present in either set.

There's some extra bookkeeping involved, so I wouldn't automatically use roaring if all I need is a bitmap for a relatively small, compact range of row indices.

## Measuring the difference

It's worth measuring this on the same set of values rather than comparing two unrelated library benchmarks. I used 65,536 candidate IDs and a seeded random mask to select values independently for two sets. Both layouts end up with exactly the same cardinalities (32,617 and 32,855), and the same 16,420 hits in the intersection. In the compact case the candidate ID is just its offset. In the spread case I multiply the offset by 256, so IDs span almost 16.8 million positions.

Both libraries modify their input when calling `And`, so I timed **cloning the first input and then intersecting it** in both cases. The benchmark verifies that the result contains exactly the expected values before timing. Versions: bitmap v1.7.0, roaring v0.1.4, Go 1.27.5, one logical CPU on a shared AMD EPYC 7763 host (Linux amd64). These are medians of three 500ms runs.

| Layout | Bitmap time | Roaring time |
| --- | ---: | ---: |
| Compact | 4.13 µs | 3.63 µs |
| Spread | 796 µs | 1,005 µs |

| Layout | Bitmap bytes/op | Roaring bytes/op |
| --- | ---: | ---: |
| Compact | 8,192 | 8,226 |
| Spread | 2,097,152 | 108,288 |

The second table shows bytes allocated per clone-and-intersect operation, not the resident size of a stored bitmap. The dense bitmap's logical payload alone grew from 8,192 to 2,097,128 bytes when spreading out the exact same values. Roaring allocated about 19 times less memory per spread intersection, but it wasn't faster in this particular run.

The time measurements are fairly noisy (for example, compact Roaring ranged from 3.5µs to 9.6µs). With those ranges, I wouldn't pick a winner based on the compact timings. Array merging and container lookups cost something too. The more useful result here is how the same two sets produce such different allocation costs simply by changing the spacing of the IDs.

Here's the [benchmark code](bench_test.go) and [raw results](benchmark-results.txt). Save the benchmark as `bench_test.go` in a fresh directory and run:

```sh
go mod init example/bitmap-bench
go get github.com/kelindar/bitmap@v1.7.0 \
  github.com/kelindar/roaring@v0.1.4
GOMAXPROCS=1 go test -run '^

For indexing a slice or a columnar table, I tend to think in terms of row offsets. They normally cover a fairly tight range, and intersecting those indexes is just a sequence of bitwise operations on contiguous memory.

For storing IDs across a large address space, roaring is quite handy. And it isn't restricted to sparse sets. What matters is how the numbers are distributed inside each container. A cluster of consecutive IDs looks very different from thousands of numbers distributed at random.

The interesting thing is that the cardinality alone isn't really enough to choose a data structure. A set of 10,000 numbers might be dense, sparse or mostly consecutive, depending on the numbers themselves. I'd look at the shape of the IDs before reaching for a benchmark.

If you need a mature implementation that's interoperable with other roaring libraries, I'd start with the [original Go roaring implementation](https://github.com/RoaringBitmap/roaring). For the internals discussed here, have a look at the [dense bitmap source](https://github.com/kelindar/bitmap/blob/39648b77f1e0edf4bd5a5ae8c9da392df2f8c650/bitmap.go) and the [roaring containers](https://github.com/kelindar/roaring/blob/27f3cfd6612a22f37017efd2c119df73e520c60f/container.go).
 \
  -bench '^BenchmarkIntersection

For indexing a slice or a columnar table, I tend to think in terms of row offsets. They normally cover a fairly tight range, and intersecting those indexes is just a sequence of bitwise operations on contiguous memory.

For storing IDs across a large address space, roaring is quite handy. And it isn't restricted to sparse sets. What matters is how the numbers are distributed inside each container. A cluster of consecutive IDs looks very different from thousands of numbers distributed at random.

The interesting thing is that the cardinality alone isn't really enough to choose a data structure. A set of 10,000 numbers might be dense, sparse or mostly consecutive, depending on the numbers themselves. I'd look at the shape of the IDs before reaching for a benchmark.

If you need a mature implementation that's interoperable with other roaring libraries, I'd start with the [original Go roaring implementation](https://github.com/RoaringBitmap/roaring). For the internals discussed here, have a look at the [dense bitmap source](https://github.com/kelindar/bitmap/blob/39648b77f1e0edf4bd5a5ae8c9da392df2f8c650/bitmap.go) and the [roaring containers](https://github.com/kelindar/roaring/blob/27f3cfd6612a22f37017efd2c119df73e520c60f/container.go).
 -benchmem \
  -benchtime=500ms -count=3 -v
```

## Which one would I use?

For indexing a slice or a columnar table, I tend to think in terms of row offsets. They normally cover a fairly tight range, and intersecting those indexes is just a sequence of bitwise operations on contiguous memory.

For storing IDs across a large address space, roaring is quite handy. And it isn't restricted to sparse sets. What matters is how the numbers are distributed inside each container. A cluster of consecutive IDs looks very different from thousands of numbers distributed at random.

The interesting thing is that the cardinality alone isn't really enough to choose a data structure. A set of 10,000 numbers might be dense, sparse or mostly consecutive, depending on the numbers themselves. I'd look at the shape of the IDs before reaching for a benchmark.

If you need a mature implementation that's interoperable with other roaring libraries, I'd start with the [original Go roaring implementation](https://github.com/RoaringBitmap/roaring). For the internals discussed here, have a look at the [dense bitmap source](https://github.com/kelindar/bitmap/blob/39648b77f1e0edf4bd5a5ae8c9da392df2f8c650/bitmap.go) and the [roaring containers](https://github.com/kelindar/roaring/blob/27f3cfd6612a22f37017efd2c119df73e520c60f/container.go).
