---
title: "Counting Things Without Remembering Everything"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "An introduction to approximate counting in Go and choosing between a small counter, count-min sketch and top-k tracker."
tags: ["go", "data-structures", "algorithms", "performance"]
categories: ["Go"]
cover:
  image: img/choose-structure.svg
  alt: Choosing an approximate structure based on the question
---

Suppose we have a stream of HTTP requests and want to show a little dashboard. We'd like to know roughly how many requests came in, how often people visit a certain path and which paths are most popular.

One option is to keep a map from every path to a count. It works quite well until the number of distinct paths increases. If every request has a different identifier in it, the map just keeps growing.

Do we really need all that information? Maybe not. The interesting thing here is that we can ask a few specific questions about the stream without remembering everything we've seen.

[kelindar/approx](https://github.com/kelindar/approx) is a small Go library for doing this sort of approximate counting. It has three families of data structures, and it's worth understanding the differences before deciding which one to use.

## What are we counting?

![Three questions about a stream, matched to the appropriate structure: a total counter, count-min sketch or top-k tracker.](img/choose-structure.svg)

The first is a Morris counter. It stores a small number and only occasionally increments it, with the probability of an increment decreasing as the value grows. We can decode it into an estimate that is much larger than the stored number. There are 8-bit and 16-bit implementations.

If we need an estimate for one particular value, say the number of requests to `/search`, we can use a Count-Min Sketch instead. It hashes the value into a fixed table of counters. Multiple paths may share a counter, so some information is lost, but the table size doesn't grow every time a new path appears.

A sketch can't tell us the names of the most popular paths from its counters alone. For that we have TopK, which keeps a sketch and a limited set of candidate values. If a new value looks more frequent than the least frequent candidate, it can take its place. The library also keeps a cardinality-estimation structure internally.

## A small example

We can update all three structures from the same stream. Assuming we've initialized the sketch and top-k tracker:

```go
var total approx.Count16
for _, path := range requests {
    total.Increment()
    counts.UpdateString(path)
    top.Update(path)
}
```

Then `total.Estimate()` estimates the total number of requests, `counts.CountString("/search")` estimates the number for that path, and `top.Values()` returns its retained candidates from lowest to highest estimated frequency.

In the [example](example.go), I generated 10,000 distinct item paths, 5,000 requests to search and 1,500 requests to checkout. I also kept an exact map to compare the results.

Here are the estimates over five runs of the same input.

| Question | Exact answer | Observed estimates |
|---|---:|---:|
| Total requests | 16,500 | 16,187 to 16,616 |
| Search requests | 5,000 | 4,980 to 5,064 |
| Checkout requests | 1,500 | 1,492 to 1,530 |

In all five runs, the top-two tracker retained search and checkout, in that order of popularity. All of the 10,000 item paths occur just once, so the hot paths are quite distinct in this particular fixture.

These are observed ranges, not guarantees on the maximum error. The estimates change slightly each time we run the program.

## What about the memory?

The `Count16` variable itself takes two bytes. That's useful if we're keeping many independent counters. For a single counter an ordinary integer is probably fine.

A default count-min sketch in the [current implementation](https://github.com/kelindar/approx/blob/v0.3.0/cms.go) has four rows with 1,024 logical 16-bit counters in each row, so the counter payload is 8 KiB. That number doesn't include the object and slice headers or the shared lookup tables. The amount of counter storage is determined when we create the sketch, rather than by the number of paths.

The exact map in this example has 10,002 keys. Even just one 64-bit count for each would take about 80 KB, before allowing for the keys and the map itself.

For TopK we need additional space for the retained candidate names (at most K), the heap and the cardinality estimator. A long string costs more to retain than a short one, but we no longer need a copy of every unique name.

## When would I use this?

I'd use approximate structures when an answer close enough to the real one is useful, like deciding which pages to investigate or keeping track of rough activity across many resources. I wouldn't use them to calculate a customer's invoice.

Approximation also has a few ways to go wrong. Large counts can saturate the small counters. Hash collisions and the stochastic counters both affect sketch estimates. In particular, these aren't ordinary exact counters under the hood, so estimates can also fall below the true value. And two similarly frequent items may swap places in a top-k list.

If the answer will be used to make some decision, I'd first measure its error on representative data. It's much easier to reason about an approximate algorithm when we have a small exact reference.

There are some interesting details in each of these structures, but the starting point is quite simple: decide what question you need to answer and how exact that answer has to be before choosing what to store.

The library is at [github.com/kelindar/approx](https://github.com/kelindar/approx). The [raw outputs and reproduction instructions](example-results.txt) use v0.3.0.
