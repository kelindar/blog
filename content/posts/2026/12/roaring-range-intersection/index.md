---
title: Intersecting Integer Ranges Without Expanding Them
date: 2026-12-28T01:01:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Roaring, Bitmap Indexing, Data Structures]
comments: true
draft: true
cover:
  image: img/range-intersection.svg
excerpt: "Two sets can contain thousands of integers, yet their intersection may only need a handful of range comparisons."
---

Sometimes a set of integers looks quite different from what its cardinality suggests. If we're indexing event IDs and a batch of 10,000 consecutive events matches a predicate, we could store those 10,000 IDs individually. Or we could store just the first and the last ID.

The same idea is useful when we're combining sets. I'd like to look at how Roaring actually performs an intersection when the underlying data is arranged differently.

## A few ranges instead of thousands of values

Roaring divides integer IDs into containers of up to 65,536 possible values. If our matching IDs are clustered, a container can store a few pairs of 16-bit integers. Each pair is an inclusive range of values. This is called a run container.

Let's say our first predicate matches IDs from 0 through 9,999 and from 20,000 through 29,999. Our second predicate matches 5,000 through 14,999 and 25,000 through 34,999. Both contain 20,000 IDs.

![Two sets each contain two intervals. The overlap consists of ranges 5,000 through 9,999 and 25,000 through 29,999, for 10,000 matching IDs.](img/range-intersection.svg)

If we want the intersection, there's no need to expand any of these intervals into individual IDs.

For one pair of ranges, the start of the intersection is the larger of the two starts and the end is the smaller of the two ends. If the start is greater than the end, there's no overlap. Whichever range ends first is the one we can move past, since its remaining values can't match any later range on the other side.

This is essentially what the [run-and-run implementation](https://github.com/kelindar/roaring/blob/27f3cfd6612a22f37017efd2c119df73e520c60f/math_and.go) does. It walks the two sorted lists of intervals, producing intervals as results. In this particular example it examines three pairs to compute an intersection of 10,000 IDs.

With the sets already built, the API looks the same as it does for any other intersection:

```go
a.Optimize()
b.Optimize()
matches := a.Clone(nil)
matches.And(b)
fmt.Println(matches.Count()) // 10000
```

The [complete example](example.go) constructs the two sets and checks every matching ID.

## Same number of values, different shapes

What if we change the positions of the bits without changing the number of matching values?

In the second example, our first predicate matches every even number from 0 through 39,998. The second matches every even number from 20,000 through 59,998. Again, each set contains 20,000 values and their intersection contains 10,000 values. But now every interval of adjacent values contains just one integer.

![The same number of values can appear in long runs or as alternating bits. Alternating bits have many single-value runs, whereas each contiguous interval needs only two endpoints.](img/patterns.svg)

In my implementation, [kelindar/roaring](https://github.com/kelindar/roaring), these two patterns use different representations. The contiguous sets use run containers. The alternating values use dense bitmaps inside their containers. Both bitmaps fit in the same 16-bit container key, as in the first example.

Here is the serialized size of one set and the result of its intersection, using the library's own binary format:

| Shape of the data | First set (20,000 IDs) | Intersection (10,000 IDs) |
| --- | ---: | ---: |
| Two contiguous runs | 19 bytes | 19 bytes |
| Alternating values | 8,203 bytes | 8,203 bytes |

Each run takes four bytes for its endpoints. A full bitmap container takes 8,192 bytes, with one bit for each possible value. Both examples have an additional 11 bytes of framing. These are serialized sizes, not the total memory used by either Go object. The [reproduction details](reproduce.txt) include checks for the container types and sizes.

The dense bitmap still makes a lot more sense for the alternating case than storing 20,000 intervals. When both sides are bitmap containers, intersection performs a word-by-word AND and counts the remaining bits. For two run containers, it works directly with their endpoints.

The two datasets have the same cardinality, yet the work we do during intersection is quite different. The numbers here tell us about representation and the amount of data involved, not how much faster one query runs on a particular processor.

## A few practical considerations

It can be tempting to pick a particular representation simply by looking at how many bits are set. But whether the bits appear together is just as interesting.

For example, a predicate might match all the rows in one day's worth of sequential IDs, and another might match equally many rows spread throughout that same interval. Those two predicates could behave quite differently, even if they give the same count.

Roaring chooses different representations based on the contents of each container. It isn't guaranteed to find the representation with the absolute smallest possible payload for every set: the library uses heuristics and can switch formats as values are added and removed.

Also, a 65,536-value boundary splits a range between containers. We shouldn't expect an entire run of arbitrary 32-bit IDs to have a single pair of endpoints. But when the IDs are contiguous within each container, we can often get a surprisingly compact result.
