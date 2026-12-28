---
title: "Is Your Benchmark Waiting for a Random Number?"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "How a shared random-number generator can distort Go concurrency benchmarks, and what changed with math/rand/v2."
tags: ["go", "performance", "benchmarks"]
categories: ["Go"]
cover:
  image: img/random.svg
  alt: Four workers contend for one shared random generator, compared with one generator per worker
---

Suppose we are writing a benchmark for a concurrent hash map. It's useful to have every goroutine look up random keys, so we don't repeatedly hit the same few entries.

But what generates those keys? If we're using a copy of `rand.Rand` shared between goroutines, we'll need to synchronize access to it. We may end up benchmarking that synchronization instead of the map.

I experimented with this problem a few years ago in [kelindar/xxrand](https://github.com/kelindar/xxrand), a small random-number generator. It takes a value from the CPU's timestamp counter on amd64 and hashes it to produce a number. On other architectures it uses an atomic counter. The package is obsolete now that Go has `math/rand/v2`, but the original benchmarking problem is still interesting.

## Sharing a random-number generator

A pseudorandom generator usually has some state which it updates every time we ask it for another number. A `rand.Rand` created with `rand.New` isn't safe to use concurrently. We could protect it with a mutex, but then every goroutine has to acquire that mutex.

![A lock makes each worker wait for the same random generator, while independent generators can run at the same time.](img/random.svg)

This adds a shared resource to our hash map benchmark before we've even called the hash map. A better option for seeded generators is to create a separate one for each worker.

```go
b.RunParallel(func(pb *testing.PB) {
    r := rand.New(rand.NewPCG(workerID.Add(1), 2))
    for pb.Next() {
        m.Load(r.Uint64())
    }
})
```

Here `rand` is `math/rand/v2`. The workers obtain different seeds from an atomic counter once at setup. They update their own generator's state inside the loop, without taking a lock.

If we don't need a particular sequence of random numbers, we could just use the package-level `rand.Uint64()` function instead. It is safe for concurrent use. For reproducible workloads with a precise sequence of keys, I'd generate the inputs ahead of time and have the benchmark workers consume them.

## Measuring the generator itself

I revisited xxrand with a [small benchmark](rng_test.go) using Go 1.27. It deliberately doesn't touch a map. It only generates an unbounded 64-bit number, adds it to a local sum and publishes the sum once per worker.

That last detail matters too. An atomic counter updated for every random number would introduce another shared resource.

The machine I ran this on was busy, so the elapsed times varied quite a bit. I also recorded how much CPU time the whole process consumed. Here are the median CPU times per number generated, measured over three runs of five million numbers each.

| Generator | One worker | Four workers |
|---|---:|---:|
| Shared v1 generator with a lock | 36ns | 188ns |
| Package-level v1 | 106ns | 85ns |
| Package-level v2 | 156ns | 165ns |
| One PCG per worker | 41ns | 47ns |
| xxrand | 354ns | 416ns |

Think of these numbers as a rough amount of CPU work, not the time a caller waits. At four workers the mutex-protected generator used about 0.94 seconds of CPU time in its median run, versus 0.24 seconds for separate PCG generators.

These generators also use different algorithms, so we can't attribute the whole difference to locking. The PCG results at four workers alone varied from 43 to 130ns of CPU time per number. I'd rerun on an otherwise idle machine before making any claim about which generator is fastest. The [raw benchmark output](benchmark-results.txt) includes wall-clock timings as well.

The old `math/rand` package deserves a bit of explanation here. Its top-level functions in current Go also use the runtime's random-number source by default, rather than a global locked generator. The `shared-locked` case represents explicitly sharing a seeded `rand.Rand` with a mutex. It's not a description of current `rand.Uint64()`.

The original xxrand benchmark also compared an unbounded number with a number below a fixed limit. Those are different operations. In the newer benchmark I used `Uint64()` for all five cases to avoid measuring the extra work of reducing the number to a range.

There is another reason I wouldn't use xxrand today. Its bounded methods reduce numbers with a modulo operation. Even if the generator's output is perfectly uniform, this can introduce a bias when the output space isn't a multiple of the bound. These timings say nothing about the quality of the randomness. For secrets, use `crypto/rand`.

I find it useful to benchmark the small pieces a benchmark relies on, especially if we're measuring how well something scales with more goroutines. The standard library gives us good options now. Before tuning the hash map, I'd check that generating its input isn't the slowest operation.
