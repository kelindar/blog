---
title: "A Little SIMD for Go"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "An introduction to SIMD arithmetic in Go, with typed operations, generated assembly and scalar fallbacks."
tags: ["go", "simd", "performance", "assembly"]
categories: ["Go"]
cover:
  image: img/vector-lanes.svg
  alt: Eight independent 32-bit additions in one vector
---

Let's say we have two arrays of numbers and need to add them together. The rather obvious way to do it in Go is to write a little loop.

```go
for i := range a {
    dst[i] = a[i] + b[i]
}
```

There's nothing wrong with this, but the CPU can often do more than one of these additions at a time. This works particularly well when we're processing lots of values laid out consecutively in memory.

SIMD stands for Single Instruction, Multiple Data. Instead of operating on a single number, an instruction operates on a group of numbers arranged into lanes. For example, a 256-bit AVX2 vector register can hold eight 32-bit integers.

![A 256-bit vector register contains eight 32-bit lanes. Lane-wise addition produces eight independent results.](img/vector-lanes.svg)

This doesn't mean everything will run eight times faster. We still have to load those numbers from memory and store the results, and there may be more than one instruction involved. But we can reduce the amount of arithmetic work needed for the loop.

## A small Go library

I've put some of these operations in [kelindar/simd](https://github.com/kelindar/simd). The interface is fairly simple. We pass in slices, and for element-wise operations we also provide the destination.

```go
a := []int32{1, 2, 3, 4}
b := []int32{10, 20, 30, 40}
dst := make([]int32, len(a))
simd.AddInt32s(dst, a, b)
// dst is now [11, 22, 33, 44]
```

We can reuse that destination for the next operation rather than allocate another slice.

The library covers signed and unsigned integers of 8, 16, 32 and 64 bits, as well as `float32` and `float64`. The typed operations include element-wise addition, subtraction, multiplication and division, alongside sum, min and max. There are also generic wrappers for the three reductions.

The different integer types matter. Adding two 8-bit arrays and adding two 64-bit arrays aren't the same job for the CPU, since a fixed-width register can hold a different number of values. Not every operation has a corresponding efficient native vector instruction, either.

## Picking the implementation

The [implementation](https://github.com/kelindar/simd/blob/v1.2.0/simd.go) checks whether it can use the accelerated path. On amd64, it checks for AVX2 and FMA3. On arm64, there are separate Apple and non-Apple (NEON) assembly files. Otherwise the library uses scalar Go loops. Building with the `noasm` tag forces that fallback too.

The assembly is generated using [gocc](https://github.com/kelindar/gocc) from code that can be optimized by the C compiler. This means the Go package doesn't need a C compiler or cgo when we build a program that uses the library.

In the [example](example.go), I added integers and multiplied floating-point numbers, then compared both results to ordinary Go loops. I used 257 values rather than an even multiple of a register width to include a leftover element.

| Operation | Values equal to scalar loop |
|---|---:|
| int32 addition | 257 of 257 |
| float32 multiplication | 257 of 257 |

Both the native and forced scalar builds produced those same results. The float inputs in this example are finite and exactly representable. This is a correctness check, not a statement about every floating-point value or the precision of a reduction.

## A few practical details

I'd use equally sized, non-empty input and destination slices. Some accelerated wrappers pass pointers and lengths directly into assembly, and don't check all the slice lengths. We shouldn't rely on a bounds check for invalid inputs.

Also watch the type you're using for a reduction. Summing a slice of bytes returns the sum as a byte, so it can't hold an arbitrarily large result. Floating-point sums can differ slightly when the terms are combined in a different order, too.

For a short or complicated operation, the scalar loop is often the simplest thing to write and measure. This package is useful when we already have a reasonably sized numerical array and need to do one of these basic operations on the whole thing.

The library is at [github.com/kelindar/simd](https://github.com/kelindar/simd), with the [example results](example-results.txt) using v1.2.0.
