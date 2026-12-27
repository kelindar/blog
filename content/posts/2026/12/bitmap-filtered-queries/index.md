---
title: Filtering a Million Rows with a Few Bitmaps
date: 2026-12-28T00:45:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Bitmap Indexing, Databases, Data Structures]
comments: true
draft: true
cover:
  image: img/predicates.svg
excerpt: "Combining bitmap indexes lets us count matching rows without reading the rows themselves."
---

A few years ago, I wrote about using bitmap indexes in my [columnar storage engine](/posts/2021/06/building-column/). I think they are particularly handy when you have a fairly small number of predicates that keep appearing in queries.

Let's say we're building a product catalogue. We want to find products that are in stock, have a wireless or solar tag, and haven't been discontinued. Assuming each row has a stable integer position, we can build our filters out of bitmaps.

## One bit per product

For each attribute, we make a bitmap with one bit per product. Bit 5 is set in the wireless bitmap if product number 5 has the wireless tag. Similarly, bit 5 in the in-stock bitmap indicates whether that product is in stock.

Now, instead of looking at the attributes of all our products, we can combine these four bitmaps. Here is a small catalogue of 20 products to illustrate this.

![Combine a wireless bitmap and a solar bitmap, intersect with the in-stock bitmap, then remove discontinued products. Six of the 20 example rows qualify.](img/predicates.svg)

Notice something interesting about the first step. Four products are both wireless and solar. If we simply added their counts, we'd count some of them twice. OR-ing the bitmaps naturally counts those products only once.

Here's how I would express the query using [kelindar/bitmap](https://github.com/kelindar/bitmap):

```go
matches := wireless.Clone(nil)
matches.Or(solar)
matches.And(inStock)
matches.AndNot(discontinued)
fmt.Println(matches.Count()) // 6
```

The `Clone` is important here. Operations like `And` and `Or` modify the receiving bitmap. The original bitmaps are indexes we will probably want for another query, so we should do these operations on a separate bitmap.

If we need the products themselves, `Range` iterates over the matching positions. Otherwise, a count is enough to show how many results a particular search would have.

## What about a million products?

To make the example a little bigger, I repeated the same pattern of 20 attributes 50,000 times. This gives us exactly one million rows. It is an artificial dataset so that we can calculate the results and verify them with a regular loop:

| Filter | Matching products |
| --- | ---: |
| Wireless | 400,000 |
| Solar | 300,000 |
| Wireless or solar | 500,000 |
| Also in stock | 350,000 |
| Also not discontinued | 300,000 |

Of the million products, 500,000 have at least one of the two tags, and 300,000 match all our criteria. The [complete Go example](example.go) builds both the 20-row and million-row catalogues and compares the results with a normal row-by-row filter.

How much data do we actually need for this query? The bitmap uses a slice of 64-bit integers. Each integer represents the state of 64 products, so a million products take 15,625 integers in each bitmap.

![A single uint64 contains 64 product flags. A million flags use 15,625 words, or 125,000 bytes in one dense index; four indexes plus query scratch use 625,000 bytes of word storage.](img/bitmap-size.svg)

Each of the four indexes takes 125,000 bytes. That's 500 KB for the four indexes, or 625 KB including our temporary query bitmap. These are the bytes of the preallocated words in this example, not the total memory used by a catalogue or a Go process.

The benefit is that an AND of two words combines 64 predicates in one operation. We need to combine 15,625 pairs of words per logical operation, rather than looking up a million separate Boolean values. The library has implementations of common operations that use SIMD where supported by the CPU.

I ran a small benchmark counting the matching products on an AMD EPYC 7763 with Go 1.27.5, using one Go scheduler thread. Both methods return the same count of 300,000.

| Method | Median time per count |
| --- | ---: |
| Scan the rows | 1.85 ms |
| Clone and combine the bitmaps, then count | 44 µs |

That's about 42 times faster for this particular synthetic dataset on this machine. The bitmap query allocates 128 KiB of scratch space per count, a little more than the 125,000 bytes of logical bitmap data. The scan allocates nothing.

These are medians of three runs over repeatedly accessed, prebuilt data. They don't include building or updating the indexes, or retrieving the matching products. Here's the [benchmark code](benchmark_test.go) and the [raw results](reproduce.txt).

## When would I use this?

I find these indexes useful if the same filters are used over and over, especially if we need to count the results or combine several attributes. They are also a nice fit for search facets: given an existing set of matching rows, we can intersect it with another attribute and count the rows that would also match that attribute.

There are a few things to be mindful of. We need to keep the bitmaps in sync when a product changes, and remove that product's bits if we delete it. If the catalogue uses large or sparse IDs, I'd map them to compact row positions. A dense bitmap is sized according to its largest position, rather than the number of bits that happen to be set.

Also, building a bitmap for every possible price or timestamp might be expensive. In that case I'd use a few reusable predicates to narrow down the candidates, then inspect the fields of just those rows to apply the remaining condition.

The point isn't that every query should be a bitmap query, but that we can often do a lot of the filtering before touching the actual data.
