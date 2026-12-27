---
title: Finding the Top K Without Sorting Everything
date: 2026-12-28 00:40:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Search, Algorithms, Data Structures]
comments: true
draft: true
cover:
  image: img/top-k.svg
excerpt: "If we only need the five most similar vectors, why sort all the scores? A small heap lets us keep track of the best candidates while scanning."
---

When searching a set of embeddings, we usually don't need to know the similarity of every document to our query. We just need a handful of results to show the user or pass to a language model.

Let's say we have 10,000 documents and want the five most relevant ones. If we score every document, we could collect the 10,000 results, sort them by relevance, and return the first five. It works, but we end up sorting a lot of values we don't actually need.

In [kelindar/search](https://github.com/kelindar/search), I use a slightly different approach.

## Keeping the best candidates

Imagine we're looking for the top three results and the first three scores we get are 0.2, 0.8 and 0.4. At this point, all three are in our result set. The least relevant one has a score of 0.2.

If the next document gets a score of 0.1, there's no reason to keep it. If we see a score of 0.9, it can replace the candidate with a score of 0.2. The interesting part is that we can make each of these decisions knowing just the lowest score in our current set of candidates.

![As we scan, we retain only the three highest scores. A low score changes nothing; a higher one replaces the smallest candidate.](img/top-k.svg)

A min-heap is a rather convenient data structure for this. The smallest score is always at its root, so we can compare the next score with it without traversing the heap.

We add results until the heap has three entries. After that, every candidate whose score is greater than the root replaces it. We rearrange the heap as necessary to find the new minimum.

Once we've scanned the entire dataset, we sort just these three remaining results in descending order before returning them. This is roughly how the [search implementation](https://github.com/kelindar/search/blob/1bf24aa76e8069f4d71ff5bc9b2aea560eb5c579/index.go) works.

We can stop storing additional results after we've reached our desired number of candidates, but we can't stop scoring the remaining documents. The very last document in our dataset could be the best result.

## How much work do we save?

With 10,000 vectors, asking for five results instead of every result still requires 10,000 similarity calculations.

The difference is what we do with those scores:

| | Collect all, then sort | Bounded heap |
| --- | ---: | ---: |
| Similarity calculations | 10,000 | 10,000 |
| Result slots needed | 10,000 | 5 |
| Results sorted at the end | 10,000 | 5 |

The heap only contains five candidates in this case, so there's no need for a temporary results array containing every document. A new candidate doesn't even require a heap update unless it's better than the current minimum.

Maintaining a heap of size *k* takes logarithmic time in *k* per insertion or replacement. Sorting all *n* results takes logarithmic time in *n* per result on average. So if *k* is much smaller than *n*, it is quite nice to be able to discard most of the candidates as we go.

Of course, these aren't CPU timings. We haven't removed the dot product calculations, and there's still an index of vectors behind all this. The main savings are in the work and memory required for selecting the results.

## What does it look like in practice?

I ran two searches against an index of 10,000 synthetic 384-dimensional vectors. One asked for five results and the other asked for all 10,000. Both used the same index and the same query.

| Number of results | Time per search | Memory allocated per search |
| ---: | ---: | ---: |
| 5 | 1.21 ms | 520 bytes |
| 10,000 | 3.65 ms | 160 KiB |

In this benchmark, the first search took about a third of the time and allocated very little memory. There was some variation between runs, though. This is the median of three runs on an AMD EPYC 7763 with Go 1.27.5.

The comparison isn't against a separate sorting algorithm. Both searches use the same heap-based implementation and score every vector. The second one simply asks for many more results, so it keeps a much larger heap and has to sort all those results before returning them. The memory figures are bytes allocated by each call, not the memory used to store the index.

The [raw results and reproduction commands](benchmark-results.txt) are available separately.

## A small example

I've tried to keep the search API fairly simple. We provide an embedding and some value associated with it. In this example, we'll use two-dimensional vectors so that it's easy to see why one result is preferred over another.

```go
index := search.NewIndex[string]()
index.Add([]float32{0, 1}, "orthogonal")
index.Add([]float32{-1, 0}, "opposite")
index.Add([]float32{3, 4}, "diagonal")
index.Add([]float32{1, 0}, "aligned")
results := index.Search([]float32{1, 0}, 2)
```

![The aligned vector is the nearest by cosine similarity, followed by the diagonal.](img/similarity.svg)

The two results are `aligned`, followed by `diagonal`. The other vectors are perpendicular and opposite to our query and have lower scores.

There is a small nuance here. The index normalizes and quantizes its vectors to Q8 before scoring them. The search scans all the *stored* vectors, so we don't miss candidates due to traversal of an approximate-neighbor graph. This doesn't mean the scores are exact cosine similarities of the original float32 vectors. Quantization can still change their order, and scores that tie needn't be returned in a particular order.

The [complete example](example/example_test.go) includes an additional test that compares the top five scores against the same index's full ranking, as well as the synthetic benchmark used above.

## When would I use it?

This pattern isn't limited to vector search. It's quite handy whenever we have to score a lot of items but only need a small number of them: finding the cheapest available offers, the most popular items after applying a filter, or a few matches from a stream of events.

The trick is knowing which part of the problem we're solving. A bounded heap reduces the cost of selecting a small number of results. It doesn't make an exhaustive vector index sublinear in the number of vectors. If the actual bottleneck is calculating all those similarities, we need to look at that separately.
