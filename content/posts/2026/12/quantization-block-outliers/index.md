---
title: What Happens to Small Numbers When We Quantize a Vector?
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Quantization, Vectors]
comments: true
draft: true
cover:
  image: img/blocks.svg
excerpt: "Why storing a scale for every 32 numbers can keep a single outlier from ruining the precision of an entire vector."
---

Imagine we have an array of 64 floating point numbers. They're all 1, except for the first one, which is 64. How would we store this array using 4 bits per number?

If we tried to represent the whole array using one scale, we'd need to leave enough room for the 64. Unfortunately, that leaves very little room for the small numbers. They can all end up being rounded to zero.

One way around this is to divide the array into smaller blocks. Each block has its own scale.

## Choosing a scale

In [kelindar/floats](https://github.com/kelindar/floats), the Q4 type uses the GGML Q4_0 format. It stores 32 numbers together as 16 bytes of codes and a 2-byte scale (a half-precision float).

Each code represents an integer between -8 and 7. The decoded value is simply the integer times the scale. The scale is chosen by taking the signed value with the largest magnitude in that block and dividing by -8. The sign of the scale matters because there is one extra negative integer available.

Let's go back to our array. The first block has a 64, so its scale is -8. The representable numbers are spaced 8 units apart. There is no way to keep a 1 precisely; the closest value is zero.

In the second block, the largest number is 1. The scale is now -0.125, and there's enough precision to store those ones exactly.

![An outlier widens the spacing between representable numbers in the first block. The second block keeps all its ones.](img/blocks.svg)

Here's what this looks like in Go:

```go
v := make([]float32, 64)
for i := range v {
    v[i] = 1
}
v[0] = 64

q := floats.NewQ4(v)
fmt.Println(q.At(0), q.At(1), q.At(32))
```

The result is `64 -0 1`. The negative zero is just floating point's signed zero, numerically the same as zero; it comes from multiplying the zero code by the negative scale. The outlier only affected the 31 small values that happened to be stored alongside it. The second block is fine.

## The price of scales

With 4-bit codes alone, the 64 numbers would take 32 bytes. With two scales, it becomes 36 bytes. Here's the actual payload size:

| Format | 64 values |
| --- | ---: |
| Float32 | 256 bytes |
| 4-bit codes alone | 32 bytes |
| Q4 with block scales | 36 bytes |

We pay an extra 4 bytes to store the scales, and the compressed array is still about 7 times smaller than the original float32 array. This excludes any Go slice or struct overhead.

There's a trade-off here. If one block has a lot of variation in magnitude, its small values can still disappear. For the example above, the sum of the squared reconstruction errors is 31 (each of the 31 lost ones contributes an error of 1). This is a deliberately simple example with a single outlier, not an estimate for real embeddings or model weights.

Also, Q4_0 uses fixed blocks of 32. The stored scale itself is rounded to 16 bits, and that can introduce additional error. In our example both scales happen to be exactly representable.

## Why the order matters

If the same 64 ended up in a block of entirely different values, it would be those values that suffered. For instance, take 62 ones and two 64s. If both 64s are in the first block, 30 ones are lost. If there's one 64 in each block, all 62 ones disappear. Exactly the same numbers, just a different order.

For embeddings, I wouldn't rearrange the dimensions just to get nicer looking blocks. The query must use the same order, and learned weights have their own semantics. But it is worth inspecting the ranges within blocks and not just the range of the whole vector.

The other option is using more bits. Q8_0 has the same block size but 32 bytes of codes rather than 16, leaving a much finer grid of representable numbers.

When considering whether to compress something to four bits, look at the actual distribution of reconstruction errors or, better yet, the accuracy of the operation you're using the vectors for. The payload size alone doesn't tell you how useful the numbers are anymore.

[Complete example and test](example/outlier_test.go) · [Reproduce](reproduce.txt) · [Block encoding source](https://github.com/kelindar/floats/blob/71a5090677c0431f4b3ff2bcf0449bc54ce4dc04/internal/ggml/blocks.go)
