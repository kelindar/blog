---
title: "Why You Can't Average Percentiles"
date: 2026-12-28 00:20:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Time Series, Algorithms]
comments: true
draft: true
cover:
  image: img/latency.svg
excerpt: "The p95 of an hour isn't the average of the p95s of its minutes. Here's what we can keep instead when compacting latency measurements."
---

Suppose we're collecting the time it takes to serve each HTTP request. We can compute the average latency every minute, perhaps the p95 as well, and save those two numbers instead of all the measurements.

That works reasonably well for drawing a graph for the last hour. But what if we want to draw the same graph for the last week, with one point per hour? How do we combine all those smaller intervals without having the original measurements?

The average is pretty easy. The percentile is where it gets interesting.

## The 95th request

Let's say we have two consecutive minutes of traffic. During the first minute we served 90 requests, all of which took 10ms. During the second minute we only served 10 requests, nine of which took 1,000ms and one took 1,200ms.

I'm going to use the nearest-rank definition of a percentile here. To compute p95, sort the observations and pick the one at position `ceil(0.95 * count)`, counting from one.

| | Requests | p95 |
| --- | ---: | ---: |
| First minute | 90 | 10ms |
| Second minute | 10 | 1,200ms |

If we average the two p95s, we get 605ms. We could take the number of requests in each minute into account and compute a weighted average, but that gives us 129ms.

Neither of these numbers is correct. If we actually sort all 100 observations, the 95th is 1,000ms.

![Two minutes of requests, ordered by latency. In the combined set of 100 requests, the 95th is one of the nine requests taking 1,000ms.](img/latency.svg)

The problem is that p95 is a position within a distribution. Once we've kept only the value at that position, we don't know how many observations fell near it. We cannot reconstruct the position of a percentile in the combined distribution from two percentile values, even if we also know how many observations each interval had.

## Keeping a bit more information

For an average, it's enough to keep the sum and the number of observations. For a percentile, we need some idea of the distribution. An obvious way to do this is to keep a histogram.

The idea is simple. If we have a bucket for requests that took roughly 10ms and another bucket for requests that took roughly 1,000ms, we can count the requests in each one. To combine two histograms, we add the counts for each corresponding bucket. We can then find the bucket containing the 95th observation in the combined histogram and estimate its value.

One problem with using buckets of a fixed width is choosing the width. If we use 10ms buckets, they're going to be fairly imprecise for fast requests and unnecessarily precise for slow ones.

In [kelindar/trend](https://github.com/kelindar/trend), the approximate sketches use logarithmically spaced bins. As the latency grows, the bins get wider. Consecutive bin boundaries differ by a factor of about 1.02. A bin near 10ms is about 0.2ms wide, while one near 1,000ms is about 20ms wide. Using a representative value for each bin allows about 1% relative error for an observation in a retained bin. There are separate bins for positive and negative values, and a count for zero.

There's a limit of 1,024 nonzero bins per sketch in this implementation. If we exceed that, Trend collapses the smallest magnitudes into zero, so I wouldn't claim a universal 1% error bound. It does retain the count, sum, minimum and maximum separately.

## Compacting the old observations

Trend is a small time-series store for Go. One can configure it to keep recent observations and compact older ones into time buckets. For a distribution, each compacted time bucket contains the approximate histogram, rather than a single percentile.

Using the 100 requests from earlier, we can ask for two-minute buckets. Let's suppose `latency` is a sketch series and `start` is the start of our first minute:

```go
values, err := latency.Range(ctx, start, end, 2*time.Minute)
check(err)
for _, s := range values {
    fmt.Println(s.Count(), s.Quantile(0.95))
}
```

When all the observations are still available, the quantile is computed exactly. After compacting our observations into one-minute sketches, we can ask the same question again. Trend merges the two sketches into a two-minute bucket before estimating its p95.

Here is what the arithmetic predicts for this example (the Go [example](example.go) checks both paths):

| | Requests | p95 |
| --- | ---: | ---: |
| Raw measurements | 100 | 1,000ms |
| Compacted sketches | 100 | ~1,002ms |

We've traded a little precision for being able to discard the individual observations. The actual result depends on the bin boundaries and the distribution; the numbers above aren't a benchmark. Here's the [calculation and instructions](reproduction.txt).

There's another thing to keep in mind when compacting time-series data: we lose temporal resolution too. Once the observations have been compacted into minute buckets, we can no longer tell which requests happened during the first half of a minute. Queries over older data should therefore use whole retained buckets, aligned to the stored boundaries.

For a graph showing how latency changes over time, I'd rather keep these distributions than have to keep all the HTTP request timings indefinitely. We can then choose the resolution of the graph later, as long as it's no finer than that of the data we've retained.
