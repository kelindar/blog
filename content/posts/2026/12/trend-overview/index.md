---
title: "A Small Time-Series Store for Go"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "How to represent samples, counters and distributions without running a separate metrics database."
tags: ["go", "time-series", "storage", "data-structures"]
categories: ["Go"]
cover:
  image: img/series.svg
  alt: Three different kinds of time series
---

Suppose we want to keep a bit of history inside a Go application. It could be the number of jobs processed, the CPU utilization, or the time it takes to perform some operation. We'd like to plot these over the last few hours or days.

There are some very good time-series databases out there, but for a small application with a few metrics I'd rather not run another service just for this.

[kelindar/trend](https://github.com/kelindar/trend) is a little library for storing time-series data inside a Go application. One thing I find quite useful is that it treats different kinds of measurements differently.

## Three kinds of measurement

![CPU level is a sample, completed requests are counter deltas, and request durations are a distribution.](img/series.svg)

CPU utilization is an example of a sample. We are observing a value at a particular point in time. If we set two different values at the same timestamp, the last write wins according to the series' ordering metadata.

The number of requests is a bit different. If we process 3 requests and then 5 more, we want 8, not 5. This is a counter, stored as unsigned deltas rather than a gauge.

Finally, the time it takes to process a request is a distribution. We'd like to know whether most requests are fast and only a few are slow. A single sample at a timestamp can't represent that, so there's a third series type called a sketch.

```go
err = db.Samples("cpu").Set(ctx, at, 0.6)
err = db.Counters("requests").Add(ctx, at, 5)
err = db.Sketches("latency").Add(ctx, at, 12.5)
```

Normally I'd check each error. The library stores timestamps at second resolution, so this isn't a good way to preserve the precise order of events within a second. It does preserve multiple latency observations, though.

## Keeping less history

The data we need from yesterday is often different from the data we need right now. For recent values we can keep the raw observations. For older values we can group them into time buckets, for example one bucket per minute.

The nice thing about sketches is that a bucket can contain information about the whole distribution instead of simply the average. Trend stores recent observations exactly and, when compacting them, uses approximate bins to represent their values. The count, sum, minimum and maximum are retained, while the distribution loses some precision.

To query a series of latency observations, we can ask for one-minute buckets and calculate a percentile from each:

```go
latency := db.Sketches("latency")
buckets, err := latency.Range(ctx, from, to, time.Minute)
for at, sketch := range buckets {
    fmt.Println(at, sketch.Quantile(0.95))
}
```

Unlike a raw event log, old compacted data can't tell us which exact second an individual observation happened in. That's the information we're giving up.

## A small experiment

I used a single-threaded in-memory byte store and recorded 1,000 latency observations, from 1 to 1,000 milliseconds, distributed over 60 seconds. Then I compacted that minute and read it again.

| | Before compaction | After compaction |
|---|---:|---:|
| Time points | 60 | 1 |
| Observations | 1,000 | 1,000 |
| p95 latency | 950 ms | 943.4 ms |
| Encoded series | 5,112–5,469 bytes | 261 bytes |

Across four runs the encoded series became about 20 times smaller, and the p95 was 6.6 milliseconds lower.

The same number of observations is represented in both cases. We lose the per-second detail when we compact, and the percentile can move a little. The encoded size shown here is just the bytes of this particular series stored by Trend, not the memory or disk usage of a database. Different distributions and timestamp patterns will compress differently.

The [complete experiment](example.go) and [raw output](example-results.txt) are available.

## Where does it store the data?

The library itself works with a small byte-store interface. Each logical series has a key, and the storage adapter supplies reads and atomic updates of its encoded state. There are adapters for an in-memory cache, BuntDB, SQLite and Redis. The library takes care of encoding, compression, merging updates and aggregating time windows.

One interesting implication is that we're reading and updating encoded series rather than inserting one independent database row per observation. There is an option to buffer writes before flushing them, which reduces the number of store updates but also means pending observations aren't durable yet.

I wouldn't use this in place of a large metrics system with millions of high-cardinality series, alerting and distributed queries. It doesn't provide a retention policy or a query language either. The compacted data is lossy and the format is specific to the library.

For a service with a modest amount of local history, though, it's nice to have a few primitives that do the right thing for different types of measurements without having to set up another database server.
