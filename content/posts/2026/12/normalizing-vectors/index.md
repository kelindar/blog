---
title: Why Normalize a Vector Before Searching?
date: 2026-12-28T13:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vector Search, Similarity, Quantization]
comments: true
draft: true
cover:
  image: img/unit-vectors.svg
excerpt: "A little geometry behind vector search, and why I normalize embeddings before storing them in a Q8 index."
---

Suppose we've got a few vectors representing documents and we want to find the one that's closest to a query. One fairly simple way of comparing the vectors is to compute their dot product. We multiply corresponding elements together and add them up.

There's a little problem with using that directly. A relatively large number in an embedding can give it a high score, even if it isn't pointing in quite the right direction.

## The dot product and the angle

Let's use two-dimensional vectors so that we can actually see what's going on. Our query is (5, 0), and we have three vectors in the index:

| Document | Vector | Dot product |
| --- | --- | ---: |
| Large | (30, 40) | 150 |
| Aligned | (1, 0) | 5 |
| Opposite | (-1, 0) | -5 |

The dot product prefers the first document. The second vector points in exactly the same direction as our query, but because its length is much smaller, it comes second.

If we're interested in direction rather than magnitude, what we want is cosine similarity. We divide the dot product by the lengths of both vectors. The length of (30, 40) is 50, and the length of our query is 5. So its cosine similarity is 150 / (50 × 5), or 0.6.

What if we normalize the vectors before we do the search, though? We can divide every element by the length of its vector, leaving us with a vector of length 1. The denominator in the cosine calculation becomes 1, so we can use a plain dot product instead.

![Unit vectors on a circle. Our query and aligned vector point right, the large vector has an x component of 0.6, and the opposite vector points left.](img/unit-vectors.svg)

## How this works in the index

This is what I do in the current Q8 implementation of [kelindar/search](https://github.com/kelindar/search). When we add a vector, the index first normalizes it and then encodes it as Q8 blocks using [kelindar/floats](https://github.com/kelindar/floats). On each search, it normalizes and encodes the query once. The inner loop still has to compute a dot product for every document, but doesn't have to calculate the lengths of the vectors again.

Here's that little example using the actual index.

```go
index := search.NewIndex[string]()
index.Add([]float32{30, 40}, "large")
index.Add([]float32{1, 0}, "aligned")
index.Add([]float32{-1, 0}, "opposite")

results := index.Search([]float32{5, 0}, 3)
```

I ran it and compared the returned relevance scores to the exact cosine calculation.

| Document | Exact cosine | Q8 relevance |
| --- | ---: | ---: |
| Aligned | 1 | 0.9999 |
| Large | 0.6 | 0.5983 |
| Opposite | -1 | -0.9999 |

The two calculations rank the documents in the same order. There is a small difference in the scores because the index stores quantized versions of the vectors, rather than the original float32 values.

When I change the query to (500, 0), the order and the Q8 scores are identical in this example. We've changed how long the query is, not what direction it's pointing.

## A few details worth knowing

One practical detail is that the current `Add` and `Search` methods normalize the slices we pass them in place. If we pass (3, 4) to `Add`, that slice contains approximately (0.6, 0.8) when the call returns. If we need the original values elsewhere, we should pass a copy.

The vectors need to be finite, nonzero and of the same dimension and embedding model. A zero vector doesn't have a direction, and the implementation doesn't define a meaningful cosine score for it. It panics on a mismatched dimension. Quantized scores also needn't land exactly in the range from -1 to 1, so I wouldn't interpret them as percentages.

This example is deliberately tiny. It demonstrates what normalization changes, rather than measuring retrieval quality on any particular embedding model. There are cases where magnitude is meaningful and cosine isn't a good choice. I'd start by figuring out what I actually want the score to measure.

The [complete example](example.go) and [reproduction notes](reproduction.txt) use the [Q8 implementation in search v0.6.0](https://github.com/kelindar/search/blob/v0.6.0/index.go). No model or network service is needed to run the example.
