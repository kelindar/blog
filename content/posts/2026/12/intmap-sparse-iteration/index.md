---
title: "Why Iterating a Sparse Hash Table Takes Longer"
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Data Structures, Hash Tables, Performance]
comments: true
draft: true
cover:
  image: img/sparse-table.svg
  alt: "Both maps have 512 entries, but the rebuilt map uses only 8 KiB rather than 1 MiB for its array."
excerpt: "Deleting entries from a hash table can leave most of its slots empty. Here's what that means for iteration, and how to reclaim the space."
---

Say we're caching the positions of objects in a game. A busy map might hold 65,536 objects, but after moving to a quieter region, we're left with only 512.

We delete the objects that are no longer there. Now we have the same number of entries as a map that only ever contained 512 objects. Shouldn't iterating the two maps take roughly the same amount of time?

For a simple hash table like [kelindar/intmap](https://github.com/kelindar/intmap), there's a bit more to it.

## The empty slots remain

The map stores 32-bit keys and values next to each other in a single array. Each slot occupies 8 bytes. An empty slot has a zero key. Key zero itself gets a special field outside the array.

When the map gets sufficiently full, it allocates a new array with twice as many slots and reinserts the entries. Deleting keys, however, doesn't make that array smaller.

Here's what happens if we grow an initially small map to 65,536 entries, delete all but 512, then copy what's left into a new map.

![The original array remains at 131,072 slots, while the rebuilt map contains the same 512 key-value pairs in 1,024 slots.](img/sparse-table.svg)

| Map | Entries | Slots | Array size |
| --- | ---: | ---: | ---: |
| After deleting | 512 | 131,072 | 1 MiB |
| Rebuilt | 512 | 1,024 | 8 KiB |

The rebuilt array is 128 times smaller. These numbers refer to the backing arrays, not the total memory used by the application.

## Iterating over the array

The implementation of `RangeEach` is quite simple. It handles key zero separately, then walks the backing array. Here's the interesting part:

```go
for i := 0; i < len(m.data); i += 2 {
    if k := m.data[i]; k != 0 {
        fn(k, m.data[i+1])
    }
}
```

The callback is called 512 times in both cases. But the loop checks 131,072 slots in one map and only 1,024 in the other. Most of the slots it looks at in the original map are empty.

I ran a small benchmark where we sum all the values using `RangeEach`. I also checked that both maps contain exactly the same keys and values.

| Map | Median time per full iteration |
| --- | ---: |
| After deleting | 309 µs |
| Rebuilt | 3.0 µs |

This was on an AMD EPYC 7763 with Go 1.27.5, using one Go processor. The smaller map took about a hundredth of the time in these runs. There was quite a bit of variation between runs (206 to 472 µs for the old map, 2.7 to 5.5 µs for the rebuilt one), so I would rely more on the slot counts than on the exact timing ratio. Neither iteration allocated any memory.

The [complete example](example.go) and [benchmark](bench_test.go) are available along with the [raw results](reproduce.txt). Both arrays are created outside the measured loop. These aren't insertion or lookup timings, and the benchmark doesn't include the cost of rebuilding the map.

## When would I rebuild it?

If the map becomes large and is likely to grow back soon, I'd probably leave it as is. We can reuse the space and avoid allocating progressively larger arrays again.

But if the map will remain small for a while, it can be worth rebuilding it:

```go
fresh := intmap.New(old.Count())
old.RangeEach(fresh.Store)
old = fresh
```

That's an example for a non-empty map. If there are no entries left, we can simply initialize a new one with a small positive capacity.

Of course, the copy needs to visit the old array at least once, and the garbage collector can't reclaim that array while someone still holds a reference to it. If other goroutines use the map, coordinate the replacement with them.

I wouldn't do this every time I delete something. It's most interesting when the number of remaining entries is small and we iterate over them quite often. In this case `Count()` tells us how much useful data we have, while `Capacity()` gives us another number that's worth keeping an eye on.
