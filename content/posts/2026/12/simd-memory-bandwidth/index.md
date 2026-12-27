---
title: How Much Does SIMD Help When Summing an Array?
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, SIMD, Performance]
comments: true
draft: true
cover:
  image: img/sum.svg
excerpt: "A simple array sum illustrates why SIMD benchmarks need to account for the size of the data."
---

How fast can we sum an array of integers? It's a fairly simple operation, but quite a nice example of how the speed of a computation depends on where the data comes from.

Here's the usual way of doing it in Go.

```go
var total uint64
for _, v := range values {
    total += v
}
```

Every addition depends on the previous result. We also have to load every integer from the array. These are two different problems. SIMD helps with the first one.

## Adding several numbers at once

A 256-bit AVX2 register can hold four 64-bit integers. We can keep four separate partial sums in one register, add the next four numbers to these sums and then add the partial sums together at the end.

![An array of eight integers is read in two groups of four. Four lane sums are accumulated independently and finally added together.](img/sum.svg)

In practice, a compiler can use multiple registers and handle the tail separately. We don't have to write that ourselves to use [kelindar/simd](https://github.com/kelindar/simd).

```go
total := simd.SumUint64s(values)
```

The implementation uses AVX2 on supported amd64 CPUs (the library also checks for FMA3), and supports arm64 SIMD paths. Otherwise it uses a Go loop. I am using unsigned integers here so that the result doesn't depend on the order of additions, unlike floating point. The result is still a uint64, so a sum too large to fit will wrap.

## How much data are we adding?

Suppose we have two arrays. The first one has 2,048 integers, and the second has 16,777,216.

| Array | Size of data read per sum |
| --- | ---: |
| 2,048 × uint64 | 16 KiB |
| 16,777,216 × uint64 | 128 MiB |

We run the same operation on both. The vectorized version can do several additions in parallel, but it still has to read all those bytes.

If the 16 KiB array is already in the CPU cache, the processor can get to its data quite quickly. The 128 MiB array is a very different problem. Depending on the processor and what else is running, some or much of the data will have to come from memory rather than the nearest cache. It doesn't help much to have four lanes ready to add if the next elements haven't arrived yet.

Here's a useful way of thinking about it. If we could read 20 GB/s from memory, reading 128 MiB alone would take about 6.7 ms. That's just an illustrative calculation (134,217,728 bytes divided by 20 billion bytes per second), not a measurement of a particular machine.

## Measuring it

I ran a small benchmark on an AMD EPYC 7763 with AVX2, using Go 1.27.5 and one Go processor. Both versions return the same sum. The arrays are filled before starting the timer, so the results measure repeated scans, not array creation.

| Input size | Go loop | SIMD |
| --- | ---: | ---: |
| 16 KiB | 939 ns | 120 ns |
| 128 MiB | 12.1 ms | 8.7 ms |

These are the medians of three runs. SIMD is about 8 times faster on the small array, but only 1.4 times faster on the large one. Neither version allocates memory during the benchmark.

For the small array, SIMD processes about 137 GB of input per second. For the large one, it's about 15 GB/s. This doesn't mean the RAM can deliver 137 GB/s. The small array can sit in cache and be read over and over. These are rates calculated from the input size and elapsed time, not measured DRAM bandwidth. The benchmark does not tell us which cache levels the data came from.

[Raw measurements and benchmark details](benchmark-results.txt).

If you're trying to optimize a loop over an array, measure it at the size you actually use. Sometimes the most useful optimization is to do several operations in one pass, so we read the data once instead of twice. Another option is to reduce the amount of data we store, if the application can afford it.

SIMD is useful, but the arithmetic is only part of the problem.

[Complete benchmark and correctness test](example/sum_test.go) · [Reproduce](reproduce.txt) · [SIMD implementation](https://github.com/kelindar/simd/blob/15bded05f2450aa595f2d3d8bb30424b6da3d7ad/codegen/simd_avx2_amd64.c)
