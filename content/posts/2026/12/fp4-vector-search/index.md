---
title: "When 4 Bits Are Not Enough for Vector Search"
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vector Search, Quantization, SIMD]
comments: true
draft: true
cover:
  image: img/recall.svg
excerpt: "A million embeddings take over 6 GB in float32. What happens if we store them using 4 or 8 bits instead? It turns out that how we represent the numbers matters quite a lot."
---

In [a previous post](/posts/2024/10/search-lib/), I wrote about doing brute-force vector search in Go. One of the nice things about this approach is its simplicity. We have a bunch of vectors in memory and for every query we calculate the similarity against all of them.

There's a problem though. If we're storing one million embeddings with 1,536 dimensions as float32, that's a little over **6 GB** of memory just for the vectors. And for a full scan we somehow need to get all of that data to the CPU.

I've been exploring some of the ways to represent these vectors in [kelindar/floats](https://github.com/kelindar/floats). Would it make sense to store them as 4-bit floating point numbers instead?

## Where did all my numbers go?

Let's first look at FP4, specifically the E2M1 format. Apart from the sign, we have just two bits for the exponent and one for the mantissa. The positive numbers (including zero) we can represent are:

`0, 0.5, 1, 1.5, 2, 3, 4, 6`

Now imagine we have a normalized embedding with 1,536 dimensions. If its coordinates are of roughly the same magnitude, each has a magnitude of around 0.026 (1 divided by the square root of 1,536).

Our smallest positive FP4 number is 0.5, so anything smaller than 0.25 in magnitude gets rounded to zero. The distribution of the numbers in an embedding will of course depend on the model, but it's pretty easy to lose most of the vector this way.

![Diagram showing small positive and negative embedding components rounding to zero in FP4, while a Q8 scaled block preserves nonzero values.](img/rounding.svg)

The problem is that a zero vector doesn't have a direction. We can't even calculate a meaningful cosine similarity with it.

## What if we store a scale?

There are a number of ways to deal with this. One that's supported by the library is the Q8_0 format used by GGML.

Instead of directly encoding each coordinate, we split the vector into blocks of 32 values. For each block we calculate a scale by taking the maximum absolute value and dividing it by 127. We then divide the values by that scale and round them to signed 8-bit integers. Lastly, we store the scale itself as a 16-bit floating point number.

Suppose the largest value in our block is 0.04. The scale is about 0.000315, so a value like 0.02 can be stored as an integer around 64. Multiplying it by the stored scale gives us back something quite close to 0.02.

We're effectively using the integer range for the numbers that we actually have rather than for numbers we might have had.

Q4_0 does something similar with 4-bit codes, but has a much smaller range of integer values. With either format we're paying for those two extra bytes for every 32 elements. For a vector of 1,536 dimensions, Q8 uses 1,632 bytes and Q4 uses 864 bytes. That's still quite a bit smaller than the original 6,144 bytes, though neither is quite 8 or 4 bits per element.

## Does it find the right documents?

Here's something I think is worth measuring before choosing a quantization format. We don't necessarily care about getting each number back exactly. What we care about is finding the same nearest neighbors for our queries.

For the [accuracy benchmark](https://github.com/kelindar/floats/blob/71a5090677c0431f4b3ff2bcf0449bc54ce4dc04/bench/accuracy/README.md) in the library, recall@10 measures the fraction of the original ten nearest neighbors we still find after compressing the stored vectors. The queries stay in float32. We use exhaustive cosine search as the reference, so there's no approximate search algorithm involved here.

![Bar chart comparing measured recall at 10 on the food review dataset: FP4 0.9%, Q4 97.0%, FP8 99.3%, Q8 99.8%, FP16 100%.](img/recall.svg)

On 667 unique food-review embeddings and 100 held-out queries, every candidate became a zero vector when encoded as unscaled FP4. The 0.9% recall came entirely from how the benchmark breaks ties. Q8 recovered 99.8% of the original top ten.

On the GloVe word embeddings the results are a bit different. FP4 managed 74.92%, Q4 got 91.17%, and Q8 got 99.38%. So even with the same format, recall depends quite a lot on the data. The [benchmark results](https://github.com/kelindar/floats/tree/71a5090677c0431f4b3ff2bcf0449bc54ce4dc04/bench/accuracy) include the source data preparation and a few other encodings.

## A small example

One of the nice things about the implementation is that we don't actually need to allocate a temporary float32 vector to calculate cosine similarity. We can calculate it against packed rows directly.

Here's a little artificial example that demonstrates the difference between FP4 and Q8 on small numbers. You can try it with Go 1.27 and `go get github.com/kelindar/floats@71a5090677c0431f4b3ff2bcf0449bc54ce4dc04`.

```go
package main

import (
    "fmt"

    "github.com/kelindar/floats"
)

func main() {
    row := make([]float32, 32)
    row[0], row[1] = 0.02, 0.04
    query := make([]float32, 32)
    query[0] = 1

    fp4 := floats.NewFP4(row)
    q8 := floats.NewQ8(row)

    fmt.Println(fp4.At(0), fp4.Cosine(query))
    fmt.Println(q8.At(0), q8.Cosine(query))
}
```

The FP4 value is zero and cosine is NaN. With Q8 we get a value close to 0.02 and a cosine around 0.45. We can also use `floats.CosineBatch` to calculate scores against many compressed rows at once, reusing the output buffer for subsequent queries. Q4 and Q8 require dimensions divisible by 32, so if you need to pad an input, pad the query the same way.

## Is smaller also faster?

Here's where it gets a bit counterintuitive. The [retrieval benchmark](https://github.com/kelindar/floats/blob/71a5090677c0431f4b3ff2bcf0449bc54ce4dc04/bench/accuracy/README.md#retrieval-timing) measures the same food-review data, scanning all 667 candidates for each query and selecting the top ten. The numbers below are medians per query, on one logical CPU of an AMD EPYC 9V74 (AVX-512, Linux amd64, Go 1.27.5), with 16 runs per binary. Encoding and shuffling are outside the timer. All timed calls allocated zero bytes.

| Format | Bytes per vector | Recall@10 | Packed search |
| --- | ---: | ---: | ---: |
| FP16 | 3,072 | 100.0% | 77 µs |
| Q8 | 1,632 | 99.8% | 187 µs |
| Q4 | 864 | 97.0% | 184 µs |

Q8 uses about half the storage of FP16, yet FP16 finished this packed scan more than twice as quickly. I wouldn't read much into the 3µs difference between Q4 and Q8; the benchmark didn't test statistical significance between the formats.

Memory layout can also change the picture. In a [separate 768-dimensional cosine microbenchmark](https://github.com/kelindar/floats/blob/71a5090677c0431f4b3ff2bcf0449bc54ce4dc04/bench/search/README.md#comparison-with-v032), the packed case reuses 256 adjacent rows. A scattered scan visits 64 MiB of individually allocated rows in random order. FP16 took 53.3 ns per vector when packed and 306.6 ns when scattered; Q8 took 141.8 ns and 273.8 ns respectively. These aren't timings for the full search pipeline. They show why I'd measure both cache locality and arithmetic cost before choosing a format.

## Which one would I use?

For embeddings, I'd start with Q8 and measure recall on data from the model I actually intend to use. I'd also compare against FP16 and benchmark the memory layout I intend to use.

The nice part is that we can try another format without changing the rest of our search implementation. And if we're after something like 4-bit storage, I'd definitely look at Q4 or a scaled FP4 implementation before using FP4 directly. In fact, the benchmark includes a row-scaled FP4 reference that gets 96.4% recall on the same food-review data, as opposed to 0.9% for unscaled FP4. It's a different encoding, not something the ordinary FP4 constructor does automatically.

Those two numbers alone are a good reason to look beyond just the number of bits.
