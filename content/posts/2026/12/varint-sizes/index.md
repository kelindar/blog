---
title: When a 64-bit Integer Takes One Byte
date: 2026-12-28T01:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Serialization, Compression]
comments: true
draft: true
cover:
  image: img/varint.svg
excerpt: "Most integers don't need all 64 bits. How variable-length encoding saves bytes, and how it can make data larger instead."
---

In Go, a `uint64` occupies eight bytes. But we don't necessarily need to use eight bytes when sending the value over a network or storing it on disk. If we're counting things, most of our numbers might be quite small.

This is one of the little tricks used in my [binary serialization library](https://github.com/kelindar/binary). The encoding follows the same varint representation used by Go's standard library.

## Seven bits at a time

An unsigned varint uses seven bits from each byte to represent the number. The remaining bit tells us whether there are more bytes to read.

So, numbers from 0 through 127 fit in one byte. The number 128 needs a second byte.

For something like 300, we start by writing the lowest seven bits, which give us 44. We set the highest bit to 1 because more bits follow. Then we write the remaining value, 2, in a second byte.

![The number 300 is encoded as two bytes, ac and 02. The first byte contains the continuation bit and seven payload bits. The second is the final byte.](img/varint.svg)

When decoding, we reconstruct the value as 44 + 2 × 128, which is 300. We don't need to store a separate length for each integer because the continuation bit tells us when to stop.

Let's try encoding four integers:

```go
data, err := binary.Marshal([]uint64{0, 127, 128, 300})
if err != nil {
    panic(err)
}
fmt.Printf("% x\n", data) // 04 00 7f 80 01 ac 02
```

The first byte (04) is the number of elements in the slice. The remaining six bytes encode the four integers. With a fixed-width representation using eight bytes per value and the same element-count prefix, we'd need 33 bytes instead of 7.

## What about negative numbers?

For signed integers, we could treat the highest bit of a signed value as the sign. Unfortunately, that approach doesn't give us small unsigned values for many small negative integers.

Instead, the library uses the standard zigzag mapping used by Go's signed varints. It maps 0 to 0, -1 to 1, 1 to 2, -2 to 3 and so on. Small signed magnitudes still take very little space, regardless of their sign.

This changes the boundary a bit: signed values from -64 to 63 fit into a single byte. Outside that range we need more bytes. The exact mapping is included in the [complete example](example.go).

## When is a varint worth it?

Let's imagine we're storing 100,000 64-bit unsigned integers. I used three simple sets of values, each with exactly the same size in memory. The first contains small counts between 0 and 127, the second contains consecutive Unix timestamps in milliseconds and the third is a deliberately bad case, consecutive values near the largest possible uint64.

| Values | Fixed-width | Varints |
| --- | ---: | ---: |
| Small counts | 800,003 bytes | 100,003 bytes |
| Timestamps (around 1.7 trillion) | 800,003 bytes | 600,003 bytes |
| Near MaxUint64 | 800,003 bytes | 1,000,003 bytes |

The three extra bytes in every row are for the common element-count prefix. These figures are encoded sizes, not Go heap memory.

![Three equal-sized datasets have quite different wire sizes. Small counts need one byte per item, current millisecond timestamps need six, and values near MaxUint64 need ten.](img/size-comparison.svg)

The small numbers need about one eighth of the space. Millisecond timestamps take six bytes per value, so we save around a quarter. But when we use all 64 bits of the integer, varints take ten bytes per value and actually make the message 25% bigger.

All the numbers can be checked against the library using the [Go example](example.go), with more details in the [reproduction notes](reproduce.txt). I wouldn't read too much into them as a performance comparison. We're only measuring encoded lengths here, not time spent encoding or decoding.

One more thing worth considering is random access. In a fixed-width array, the 100th number starts at a known byte offset. With varints, we generally have to walk the preceding values (unless we keep a separate index or add block boundaries). That might be a perfectly reasonable trade-off for a message that we always decode from start to finish.

For small counters, IDs or a sequence of modest integer changes, variable-length encoding is often a nice fit. If I have large, high-entropy integers or a file I want to index directly, I'd consider fixed-width encoding instead.
