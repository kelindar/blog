---
title: "When Different Locks Share a Cache Line"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Why padding independent mutexes changes their performance on multicore CPUs."
tags: ["go", "concurrency", "performance"]
categories: ["Go"]
cover:
  image: img/cache-lines.svg
  alt: Comparing closely packed 24-byte locks against padded 64-byte slots
---

There is a small detail in the implementation of [smutex](https://github.com/kelindar/smutex) that I think is worth explaining. The library uses an array of 128 read/write mutexes. Each mutex occupies 24 bytes on my Linux/amd64 test machine, but the library adds 40 bytes of padding to every one of them.

```go
type SMutex128 struct {
    mu [128]struct {
        sync.RWMutex
        _ [40]byte
    }
}
```

Why would we deliberately waste more memory than the mutex itself uses?

## False sharing

Imagine that two goroutines run on different CPU cores. Each has its own mutex and neither ever tries to acquire the other's lock. We might expect them to run independently.

However, the CPU deals with memory in chunks called cache lines, typically 64 bytes on x86-64. When one core modifies a line, the other core's cached copy of that line may need to be invalidated. Acquiring or releasing a mutex writes to memory inside it.

If two locks are stored next to each other in an array, their internal data might lie in the same cache line. Two cores keep modifying the same line even though they use different locks. This is usually referred to as false sharing.

![With packed locks, several lock objects overlap the same 64-byte cache line. Padding makes the addresses of equivalent fields one cache line apart.](img/cache-lines.svg)

The padding changes the spacing of the lock objects from 24 to 64 bytes. It doesn't require that the array itself start on a cache-line boundary. It separates corresponding fields in neighboring locks by a cache line on this machine. That reduces opportunities for false sharing, but if a mutex straddles a cache-line boundary, different fields of adjacent locks could still end up on the same line.

## Is it worth the extra space?

I wanted to separate this effect from the benefit of sharding itself, so I made a [small benchmark](bench_test.go) with four goroutines. Each goroutine has its own read/write mutex, and repeatedly acquires and releases its write lock. There is no work inside the lock.

I used three layouts:

- A regular array of mutexes, with adjacent entries (0, 1, 2 and 3).
- The same array, but with entries eight slots apart (0, 8, 16 and 24).
- A padded `SMutex128`, again using adjacent entries.

The second layout is useful as a control: it separates the locks in memory without changing the mutex implementation.

| Layout | Median time | Range |
|---|---:|---:|
| Packed, adjacent locks | 17.32 ns/op | 17.16 to 19.73 |
| Packed, spaced apart | 11.06 ns/op | 5.31 to 20.14 |
| Padded, adjacent locks | 16.45 ns/op | 15.65 to 29.23 |

These are medians from five rounds on an AMD EPYC 7763 with Go 1.27.5 and four workers. Each round ran all three layouts and the process was restricted to four virtual CPUs. The elapsed time is divided by the total number of lock/unlock pairs across the workers, not the time one goroutine spends acquiring a lock.

The spaced-out locks gave me the lowest median: 11 ns instead of 17 ns. But the measurements vary quite a bit, and the padded array gave a very similar median to the densely packed array. My first set of measurements on the shared machine was even noisier. I wouldn't claim a consistent speedup from the padding based on this experiment. I'd want to repeat it on a dedicated machine, with controlled CPU placement.

## The cost

The actual sizes of the arrays on this machine are:

| Layout | Memory for 128 locks |
|---|---:|
| Packed | 3,072 bytes |
| Padded | 8,192 bytes |

That's another 5 KiB for each sharded mutex. Not a big deal if I have one or two of them in a service, perhaps a more significant cost if I have thousands.

I wouldn't pad all the mutexes in a program. If the threads are working on unrelated locks only occasionally, false sharing is unlikely to be the limiting factor. Also, if every request needs the same lock, adding padding won't remove that contention. The benchmark is deliberately designed to stress just the lock words.

The [raw numbers and commands](benchmark-results.txt) are available if you want to try the same test. It's an interesting example of how memory layout can affect a program without changing its synchronization semantics.
