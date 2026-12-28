---
title: "A Set of Integers in a Bitmap"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, bitmap, data-structures, performance]
description: "Representing sets of small integer IDs with one bit per possible value, and what that means for memory and set operations."
comments: true
draft: true
cover:
  image: img/sets.svg
---

Suppose we're building a cinema booking system and need to know which seats are unavailable. Each seat has an integer ID. We could use a map of integers, but if we already know how many seats there are, there's a much simpler way of representing this.

For each seat we store one bit. If the bit is set to 1, the seat is unavailable. Otherwise it's available. This is essentially what a bitmap (or bitset) is.

## Packing a set into words

In [kelindar/bitmap](https://github.com/kelindar/bitmap), the underlying representation is a slice of 64-bit integers. The first word stores IDs 0 to 63, the next stores IDs 64 to 127, and so on.

To look up an ID, we divide it by 64 to find the word and take the remainder to find its bit. The library handles this for us, including growing the slice when needed.

Now let's use two separate bitmaps: one to represent seats that are booked, and another to represent seats that are blocked for maintenance.

![Eight seats, showing how booked and blocked sets are combined into one unavailable set.](img/sets.svg)

If we want to know which seats are unavailable for either reason, we simply combine the two with OR. Several other operations work in much the same way: AND finds the common elements, AND NOT removes a set of elements, and XOR finds elements which occur in one but not both sets.

## A little example

Starting with an empty bitmap, we can set bits for the seats we know about.

```go
var booked, blocked bitmap.Bitmap
booked.Set(2)
booked.Set(5)
blocked.Set(5)
blocked.Set(7)

unavailable := booked.Clone(nil)
unavailable.Or(blocked)
```

This gives us seats 2, 5 and 7. Seat 5 appears in both sets but is counted only once. We can use `Contains(5)` to look it up, `Count()` to get the total and `Range()` to iterate over the set bits.

One thing to keep in mind is that `Or` modifies the bitmap on which it's called. I cloned the booked set to keep the original intact. That matters when someone cancels a booking: calling `booked.Remove(5)` should not make seat 5 available, as it's still blocked for maintenance.

Besides doing operations on individual bits, working on a slice of 64-bit words means we can combine 64 possible values with a single scalar OR. There are SIMD implementations in the library for certain operations too, depending on the hardware. The cost of combining two sets has more to do with the number of words we have to touch than the number of bits set in them.

## How much memory do we need?

The surprisingly useful part is that we can calculate this. Let's say our IDs run from 0 to 9,999. We need 157 words of 64 bits each to represent all possible IDs.

| Possible IDs | Bytes in words |
|---|---:|
| 128 (0 to 127) | 16 |
| 10,000 (0 to 9,999) | 1,256 |
| 1,000,000 (0 to 999,999) | 125,000 |

The last two figures are also verified in the [complete example](example.go), although the million-ID set only contains one element. That's an important detail: a bitmap doesn't become smaller just because it has fewer bits set. These figures count the words in use, not the slice header or any extra capacity Go has reserved.

If we're building a bitmap over a relatively small, known universe of IDs, it's usually a nice representation. We don't need to store the ID itself, only its bit. The same idea applies to feature flags, occupancy maps, pools of slots and indexes over rows in a table.

However, I wouldn't use this representation directly for random 32-bit customer IDs. One large ID could cause the whole slice up to that value to be allocated. Mapping external IDs to compact internal IDs can make sense, or we can use a compressed bitmap or a map instead.

There is no associated data in the bitmap either. We need to keep things like the customer's name somewhere else. And with mutable bitmaps shared between goroutines, we need to handle synchronization ourselves.

That's the bit I like about this data structure: once we have a reasonably small integer address space, a set of integers is really just an array of bits. We get membership, counting and quite a few useful set operations out of the same representation.

The [full example](example.go) and [results](evidence.txt) are here if you'd like to try it.
