---
title: "Why a Sharded Mutex Sometimes Helps"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "How a fixed set of locks allows independent resources to be updated in parallel, and why a bad key distribution can undo the benefit."
tags: ["go", "concurrency", "performance", "data-structures"]
categories: ["Go"]
cover:
  image: img/shard-collisions.svg
  alt: Keys 1 and 129 collide on shard 1 while key 2 uses a separate lock
---

Consider a service that keeps a bit of state for each customer. Two goroutines need to update the state of two different customers. If both have to acquire a single mutex, one waits for the other even though the data they are accessing isn't related.

There's a fairly simple alternative. Rather than have a lock for every customer or just one lock for all of them, we can keep a small, fixed array of locks and assign each customer to one of them.

## 128 locks

In [smutex](https://github.com/kelindar/smutex), this comes down to an array of 128 `sync.RWMutex` values. Each lock is selected by taking the shard argument modulo 128. Here's a little example for integer keys:

```go
var mu smutex.SMutex128

mu.Lock(1)
// Update some state belonging to key 1.
mu.Unlock(1)
```

If another goroutine needs to acquire the write lock for key 2 at the same time, it can. It will use a different lock. But key 129 isn't independent of key 1 as far as the mutex is concerned. Both map to lock number 1.

![Keys 1 and 129 map to RWMutex 1, so they contend. Key 2 maps to a different RWMutex and can proceed independently.](img/shard-collisions.svg)

I tested this in a [small Go program](example.go). While key 1 was locked, key 2 could acquire its lock, and key 129 hadn't acquired its lock. Key 129 acquired only after key 1 was released.

So one thing to think about is the way IDs are assigned. Sequential integers distribute well across these locks. IDs that are all multiples of 128 don't. If the IDs aren't well distributed, we can hash them first, provided we always use the same hash to lock and unlock the resource.

## Shard the data too

A subtle mistake would be to protect different keys inside the same Go map with different mutexes. The problem is that two inserts into one map can still change the same internal structure, even if the keys are different.

Instead, we could keep 128 separate maps, one per shard:

```go
mu.Lock(key)
maps[key%128][key] = value
mu.Unlock(key)
```

This assumes that all the maps have been initialized, and all accesses (including reads) take the appropriate lock. A reader can use `RLock` on the same key. If all I needed were a concurrent map, I'd probably look at `sync.Map` first. A sharded lock is more general, as it can protect arbitrary state within each shard.

## Does sharding actually improve throughput?

I tried a very small benchmark using four goroutines, each incrementing its own counter. The counters have padding between them so neighboring counters don't share a cache line. Each increment takes and releases a write lock.

First I use keys 0, 1, 2 and 3 so the goroutines get distinct locks. Then I use keys 0, 128, 256 and 384 so all four use the same lock. The counters remain independent in both cases.

Here are the median results from three runs on an AMD EPYC 7763 machine using Go 1.27.5.

| Keys | One RWMutex | Sharded mutex |
|---|---:|---:|
| Four distinct shards | 226 ns/op | 99 ns/op |
| All collide on shard 0 | 341 ns/op | 332 ns/op |

These numbers are the total elapsed benchmark time divided by the number of increments across the four goroutines, rather than the time spent waiting for one specific lock.

With separate shards, sharding gave me more than twice the throughput in this small test. With collisions, the two implementations were fairly close and the results varied substantially between runs. This is a shared machine, so there is noise. I wouldn't read much into the small difference in the second row.

The [benchmark code](bench_test.go) and [raw measurements](benchmark-results.txt) are available if you'd like to try it on your own machine. Both versions reported zero allocations per increment.

## How much memory does that use?

There is a cost to keeping so many locks. On my Linux/amd64 test machine, one `sync.RWMutex` occupies 24 bytes, whereas a `SMutex128` occupies 8,192 bytes, or 8 KiB.

The bigger size comes partly from padding each mutex to 64 bytes, which is intended to reduce false sharing between neighboring locks. Two threads can modify unrelated locks and still interfere with each other if those locks share a cache line.

This is only the memory used by the mutex itself. The memory used by the state it protects is separate.

I'd start with one ordinary mutex and measure the contention. If it's significant, and if the data naturally splits into independent pieces, sharding is an option worth trying. If all the work happens on a single hot key or needs to update several shards atomically, the extra locks don't magically solve the problem.

As with a regular mutex, always take care to lock everything that needs to be protected. When an operation needs several shards, acquire distinct shard locks in a consistent order to avoid deadlocks. An ordinary mutex may actually be much simpler.

The library is available at [github.com/kelindar/smutex](https://github.com/kelindar/smutex).
