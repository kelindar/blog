---
title: Compressed Vectors in Go
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vectors, Quantization, SIMD]
comments: true
draft: true
cover:
  image: img/representations.svg
excerpt: "An introduction to storing and computing with compressed vectors, and how much space and precision we trade for different encodings."
---

A fairly common thing to do with embeddings is to keep them in memory and compare them with an incoming query. In Go, an embedding is usually a slice of `float32`. For a vector with 1,536 values, this is 6,144 bytes. A million of those vectors already need about 6.1 GB, just for the numbers.

This is the problem [kelindar/floats](https://github.com/kelindar/floats) tries to address. Rather than compress the vectors into a file and decompress them before doing maths, the idea is to represent them with fewer bytes and compute directly on that representation.

## What are we actually storing?

There are two rather different ways of reducing the number of bits used for a value. We can keep something resembling a floating-point number with a smaller exponent and mantissa. Or we can store small integers and share a scaling factor across a group of values.

![Float32 and FP16 represent each value individually. Q8 groups 32 small integers with a shared two-byte scale.](img/representations.svg)

Floats supports five compressed representations. FP16 uses 16 bits, FP8 uses eight, and FP4 uses just four. Q8 and Q4 use blocks of 32 integers, with an additional two-byte scale (the GGML Q8_0 and Q4_0 layouts). For example, a Q8 block takes 34 bytes instead of 128 bytes for the original 32 float32 values.

Here's what the vector payload alone would take for one million vectors of 1,536 dimensions:

| Representation | Size per vector | Total |
| --- | ---: | ---: |
| Float32 | 6,144 B | 6.14 GB |
| FP16 | 3,072 B | 3.07 GB |
| FP8 | 1,536 B | 1.54 GB |
| Q8 | 1,632 B | 1.63 GB |
| Q4 | 864 B | 864 MB |
| FP4 | 768 B | 768 MB |

These are decimal units and don't include the slice headers, allocation overhead or the rest of the application's data. The block formats also need a multiple of 32 values, so smaller or oddly sized rows may need padding.

## Using a compressed vector

The constructors take a slice of floats and encode its values. You can still access individual coordinates, or compare the compressed vector to an ordinary float32 query.

```go
values := []float32{3, 4, 0}
v := floats.NewFP16(values)

fmt.Println(len(v.Bytes()))          // 6
fmt.Println(v.Dot([]float32{1, 0, 0})) // 3
```

The same operations are available in the other formats. There's also cosine similarity, squared Euclidean distance, and batch operations to compare several compressed rows against one query. The kernels operate on the encoded values; we don't need to allocate a decoded float32 slice for every row.

The library selects SIMD kernels on supported amd64 and arm64 processors and otherwise uses Go implementations. Smaller vectors can also help when a scan spends much of its time reading memory. This doesn't automatically mean the arithmetic is faster in every format or on every processor.

## How much precision are we losing?

I tried the five formats on a small example: 32 values spread between roughly -1 and 1, and a query of the same length. This gives us one complete block for both Q formats.

| Format | Bytes | Dot product | Average error (RMSE) |
| --- | ---: | ---: | ---: |
| Float32 | 128 | 0.8000 | 0 |
| FP16 | 64 | 0.8002 | 0.0001 |
| Q8 | 34 | 0.7924 | 0.0024 |
| FP8 | 32 | 0.8854 | 0.0169 |
| Q4 | 18 | 0.7554 | 0.0472 |
| FP4 | 16 | -0.1667 | 0.1399 |

The dot product is the sum of products of corresponding coordinates. It changes slightly if the stored coordinates are rounded. The last column measures how far the decoded coordinates are from their originals, using root mean square error (smaller is better).

In this particular case, Q8 uses almost the same amount of space as FP8 but gives us a result closer to the original. FP4 actually changes the sign of the dot product. The numbers come from [this small program](example.go), not from an embedding benchmark. Different inputs may behave quite differently.

## Which format would I use?

For embeddings I'd probably start with Q8. It uses about a quarter of the space of float32, and a shared scale can adapt to the values in each block. If space is much more important, I'd try Q4 and measure how many of the original nearest neighbors I still get back. If I'm doing numerical work where small differences matter, FP16 or simply keeping float32 may make more sense.

It is also possible to keep the original training data or embeddings somewhere else, and compress only the copy used for retrieval. This lets us change the representation later without pretending we can reconstruct the original values exactly.

Floats is the numerical building block here. It doesn't decide which vectors to search, where to store them on disk or which application object a match represents. For readers interested in vector indexes, that's what the [search library](https://github.com/kelindar/search) builds on top of.

The [example and observed output](reproduction.txt) use Floats v0.3.3.
