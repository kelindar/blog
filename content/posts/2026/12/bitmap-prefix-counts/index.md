---
title: "Finding a Row's Position with a Bitmap"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, bitmap, data-structures, performance]
description: "How a population count over a prefix translates sparse row IDs into compact array positions."
comments: true
draft: true
cover:
  image: img/rank.svg
---

Most of the time I use a bitmap to answer a fairly simple question: is this row part of my result? But given the same bitmap, we can also figure out where that row belongs in a compact array. I find this particularly useful when we want to separate row IDs from the actual values stored in memory.

## Counting what comes before

Imagine that our dataset has row IDs 2, 4, 63, 64, 67 and 130. Instead of allocating a slot for every possible ID, we could store the six values next to one another, along with a bitmap of the IDs that exist.

How do we know which of the six values belongs to row 64? There are three set bits before it (2, 4 and 63), so its offset in the array must be 3.

![A bitmap maps six set row IDs to offsets zero through five. Row 65 is absent. Counting the three set bits before row 64 gives offset 3.](img/rank.svg)

This operation is usually called **rank**. In [kelindar/bitmap](https://github.com/kelindar/bitmap), we can use the `CountTo` method. It counts the set bits *before* the specified index, not including the bit itself.

```go
if live.Contains(id) {
    offset := live.CountTo(id)
    fmt.Println(values[offset])
}
```

It's important that we check membership before using the offset. For example, both IDs 65 and 67 give us the same count (4), but only row 67 actually exists.

## Counting a range

This also gives us a way to count the rows in an arbitrary interval without creating a new bitmap. All we have to do is subtract two prefix counts.

```go
count := live.CountTo(128) - live.CountTo(64)
```

There are two live rows in the interval [64, 128): IDs 64 and 67.

One detail to watch out for here is that the library treats `CountTo(math.MaxUint32)` as the total count. If you're working at that exact upper limit, it is a special case rather than a normal exclusive bound.

## How much work does counting do?

Underneath, a dense bitmap is simply a slice of 64-bit integers. The count for row 67 takes one complete word (bits 0 through 63) and adds the number of set bits in the first three bits of the next word. The rest of that word doesn't matter.

The library can use SIMD operations to count the bits in a sequence of full words, and uses a masked population count for the remaining bits. However, we're still visiting the prefix on each call. There is no precomputed rank index.

Let's take a slightly bigger example. I created a bitmap covering 65,536 possible IDs, with every eighth bit set. That's 8,192 live rows stored in 8 KiB of bitmap data. Now, if we want to build an array containing the IDs of all those rows, we can simply walk the set bits in order and assign consecutive offsets.

```go
ids := make([]uint32, live.Count())
i := 0
live.Range(func(id uint32) {
    ids[i] = id
    i++
})
```

We could instead call `CountTo(id)` for every ID in the loop, which produces the same result. The two methods do very different amounts of counting, though. In this fixture the calls to `CountTo` collectively visit more than 4 million complete words in their prefixes, while the scan visits the 1,024 bitmap words once.

On the same fixture, I measured both approaches using preallocated output arrays. The median of three runs was about 4 ms for the repeated prefix counts and 81 µs for the single scan. Neither allocated anything in the measured loop. The timings varied on the shared machine, but the amount of duplicated prefix counting is fairly clear.

The [complete example](example.go), [benchmark](bench_test.go) and [reproduction details](evidence.txt) are available if you'd like to run them.

## Keeping the array in sync

The mapping only works as long as the values are stored in the same order as the set bits. If row 4 gets removed, the offsets of every live row after it change. So if we use rank to index into an array of values, we'd have to remove the corresponding value from the array too.

For an immutable snapshot, that's quite a nice representation. For frequent inserts and deletes in the middle, it may be better to keep the values directly indexed by ID or use a different structure.

I would use prefix counts for occasional lookups and interval counts. If we're already scanning the whole bitmap, just count as we go.
