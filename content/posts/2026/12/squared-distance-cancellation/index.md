---
title: When Squared Distance Loses Small Differences
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Floating Point, Vectors, Numerical Methods]
comments: true
draft: true
cover:
  image: img/cancellation.svg
excerpt: "Two mathematically equivalent ways to calculate squared Euclidean distance can give quite different answers in float32."
---

Imagine that we have two vectors with nearly the same coordinates, but those coordinates are quite large. We want to know how different the two vectors are.

In [kelindar/floats](https://github.com/kelindar/floats), the `Quadrance` operation calculates squared Euclidean distance. It's essentially the usual Euclidean distance without the square root, and it's useful when we only need to compare distances.

There is an interesting numerical problem here. Two ways of calculating exactly the same quantity can produce very different answers in floating-point arithmetic.

## Two ways to get the distance

For vectors x and y, the squared distance is the sum of the squared component differences.

```text
d² = Σ (x[i] - y[i])²
```

Expanding the square gives us another expression:

```text
d² = dot(x, x) + dot(y, y) - 2 × dot(x, y)
```

The second form is quite convenient when we already have the squared lengths of our vectors and are calculating dot products anyway. But it can involve subtracting two very large, nearly equal numbers.

When we store these intermediate quantities in float32, we may have already rounded away the small difference we're actually interested in.

## A small numerical example

Let's make a vector where all 32 coordinates are 1,024. The vector we're comparing it with has all of its coordinates set to 1,024.25. Each difference is exactly 0.25, so the squared distance is 32 × 0.25² = 2.

![The direct distance squares small differences before summing them. The alternative subtracts two large quantities which become equal in float32, losing the distance of 2.](img/cancellation.svg)

In the example I'm going to store the first vector as FP16 and keep the second as float32. This is intentional: 1,024 is exactly representable in FP16, and the other coordinates are exactly representable in float32. We've not lost any precision by storing these particular inputs.

Here's the relevant bit of the experiment:

```go
row := floats.NewFP16(x)

xx := row.Dot(row)
yy := float32(normY)
xy := row.Dot(y)
viaDot := float32(xx+yy) - float32(2*xy)
direct := row.Quadrance(y)
```

The variable `normY` is the squared length of y, accumulated in float64 and then explicitly converted to float32 here. The other two dot products are already float32 outputs from the library.

## What actually happens?

I varied the difference between corresponding coordinates while keeping the first vector the same. Here's the output from the [small test program](example.go).

| Difference per coordinate | Dot identity (default) | Dot identity (pure Go) | Direct (both) |
| ---: | ---: | ---: | ---: |
| 0.0009765625 | 0 | 32 | 0.00003052 |
| 0.0078125 | 0 | 0 | 0.001953125 |
| 0.25 | 0 | 0 | 2 |
| 1 | 32 | 32 | 32 |
| 2 | 128 | 128 | 128 |

On the default implementation on this machine, the dot product form gives zero for the first three inputs. I also ran the same example with the portable Go implementation (the `noasm` build tag). In the first row it actually gives 32, rather than a tiny distance. Small rounding differences in the dot-product calculations are amplified when we subtract the large quantities.

The direct calculation agrees with 32 × difference² for all five inputs on both implementations. These are exact powers-of-two differences, not estimates from a random benchmark.

Why? In the case of the 0.25 difference, the two large terms we'd subtract are roughly 67 million. At that magnitude, adjacent positive float32 values are already eight apart. There simply isn't enough precision left in the rounded quantities to recover the missing 2.

## Which way should we use?

The [mixed-format distance implementation](https://github.com/kelindar/floats/blob/v0.3.3/REFERENCE.md#choosing-a-scoring-operation) subtracts decoded components in float64 before squaring and accumulating them. Even though the final distance is returned as float32, it's a comparatively small number by then.

It's still possible to lose information when quantizing the original coordinates themselves. If we stored both vectors in FP16, 1,024.25 would round to 1,024 and there would be nothing for even a perfect distance calculation to recover. The distance we've measured is between the values we actually have available.

The dot product identity isn't wrong, and it may be fine for data where distances are large compared with the magnitude of the coordinates. Computing all the terms in higher precision can also help, provided we haven't already rounded them. But if the job is to distinguish very similar vectors with comparatively large coordinates, I'd prefer summing the squared differences directly.

The [reproduction notes](reproduction.txt) contain the exact commands and Go output for Floats v0.3.3.
