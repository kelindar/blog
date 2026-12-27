---
title: "Finding the Most Frequent Items in a Stream"
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Data Structures, Algorithms]
comments: true
draft: true
cover:
  image: img/topk.svg
excerpt: "How to find the busiest URLs in a stream without keeping a counter and a copy of every URL we've ever seen."
---

Imagine we're collecting HTTP access logs and want to display the two most frequently requested URLs. The obvious solution is a map of strings to counters. Increment the counter every time we receive a request, then sort the entries when we want to display them.

This works quite nicely until we have a lot of distinct URLs. Think of requests for individual items, documents or images, most of which are only accessed once. We're keeping a string and a counter for every one of these, just to display two of them.

Can we get away with remembering only the most interesting strings?

## Counting without keeping every string

A count-min sketch estimates the number of times an item has been seen by hashing it into several arrays of counters. We don't have to remember the original item in order to update these counters.

The catch is that if all we have is the sketch, how do we know *which* strings to query? We could ask it about `/home`, but it won't tell us that `/home` is one of the busiest URLs unless we know to ask.

This is where a small heap comes in. Whenever an item arrives, we estimate its frequency using the sketch. If it beats the least frequent item in our heap, we can replace that item.

![A stream of URLs updates a count-min sketch. The estimate for /search is above the smallest estimate in the two-entry heap, so /pricing is replaced. The other tracked URL remains.](img/topk.svg)

The heap keeps the least frequent tracked item at its root. This makes it fairly easy to compare an incoming item with the worst candidate. If a string was previously evicted, its counters in the sketch aren't reset. It can enter the heap again if it becomes popular.

## Trying it on a small stream

I've implemented this in [kelindar/approx](https://github.com/kelindar/approx). The API is fairly small:

```go
top, err := approx.NewTopK(2)
check(err)
for _, path := range requests {
    top.Update(path)
}
for _, item := range top.Values() {
    fmt.Println(item.Value, item.Count)
}
```

Let's send 100 unique document URLs through it along with a handful of requests to two popular pages.

| URL | Actual requests |
| --- | ---: |
| /home | 40 |
| /search | 20 |
| Each of 100 document URLs | 1 |

In total, that's 160 requests spread across 102 distinct keys. The exact map would retain 102 keys. With a top-two tracker, only two candidate strings are kept. In this example, those are `/home` and `/search`.

The sketch uses four arrays of 1,024 16-bit approximate counters. That's 8,192 bytes of counter storage, independent of the number of distinct URLs. There is also memory for a cardinality sketch, the heap, the retained strings, and other bookkeeping, so 8 KB isn't the total memory consumption.

For 102 URLs an ordinary map might well be preferable. Where this starts to get interesting is when the number of distinct URLs grows to millions, and we only want to keep a small number of candidates.

The [complete example](example.go) prints exact counts alongside estimates. In one run, it estimated 20 requests for /search and 39 for /home, compared to the actual 20 and 40. The estimates can vary slightly between runs: this implementation uses probabilistic counters as well as hashing, and there's no guarantee that the actual top two will always be returned. Collisions and approximate counts can make the ranking wrong, especially when several frequencies are close together.

## What about the last hour?

If we keep adding requests to the same tracker forever, we're measuring popularity since the process started. A URL that was popular yesterday could remain at the top long after everybody stopped visiting it.

For an hourly report, we can reset the tracker after retrieving the results. `Reset(2)` returns the previous candidates and approximate distinct count, then starts a fresh two-entry tracker. It doesn't provide a sliding window; the two time windows meet at a fixed boundary.

I would use this to get a sense of the traffic distribution, rather than to calculate something like how much a customer should be billed. If I need exact counts for a handful of known URLs, I can just keep counters for those URLs in the first place.

The interesting part is finding candidates we didn't know about beforehand, without storing all the other strings along the way. The code is in [kelindar/approx](https://github.com/kelindar/approx), and the top-k implementation was inspired by Tyler Treat's [BoomFilters](https://github.com/tylertreat/BoomFilters).
