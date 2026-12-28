---
title: Filtering Before Ranking in Vector Search
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vector Search, Indexes, Databases]
comments: true
draft: true
cover:
  image: img/filter.svg
excerpt: "Why searching for the nearest neighbors and filtering the answer isn't always the same as searching only the eligible documents."
---

Imagine we have a collection of help articles, split into different product categories. We want to find the two most relevant articles for a particular category. We already have embeddings for all the articles.

One rather tempting way to do this is to run a vector search across the entire collection, take the top two results, then remove any articles from other categories. Quite often, however, this doesn't return the top two articles in the category we wanted. It might return nothing at all.

## The order matters

Let's imagine that the nearest six matches to our query are ordered like this:

![Four articles from other categories rank above two articles from the desired category. Taking two globally and then filtering yields nothing, while selecting the desired category first returns both articles.](img/filter.svg)

The global top two are both from the wrong category. But the two articles we actually wanted are still in the index, at positions five and six.

We could ask for more results on the assumption that we'll find enough matches after filtering. This is sometimes called oversampling. In our example, asking for five results would give us one eligible article, but we'd need to ask for six to get both. In larger datasets there isn't a fixed oversampling factor that guarantees we get enough matches.

## Choosing an index first

The current Q8 [kelindar/search](https://github.com/kelindar/search) library has a simple API: `Add` associates a value with a vector, and `Search` returns up to k results, ordered by relevance. The [search implementation](https://github.com/kelindar/search/blob/v0.6.0/index.go) compares the query with every row in that index. It doesn't provide a metadata filter argument.

For a small application with a handful of stable categories, we could make one index per category. The application chooses which index to search, rather than filtering the results of a single large query.

```go
target := search.NewIndex[doc]()
target.Add([]float32{0.6, 0.8}, doc{"target-1", "target"})
target.Add([]float32{0, 1}, doc{"target-2", "target"})

matches := target.Search([]float32{1, 0}, 2)
```

Here `doc` is a little struct with an ID and group. We're using two-dimensional synthetic vectors so it's easy to see what happens. The application would own the mapping between a category and its index (for instance, a Go map). This isn't a native partitioning feature of the library.

## Trying a few search sizes

I built two test collections. The first contains four wrong-category articles and two target articles, as in the diagram. The second has 100 wrong-category articles instead. All the wrong-category articles are closer to the query than the two target articles.

I ran a global search and filtered its output, then searched the target index directly with k set to two. Here are the results from the [complete test](example.go).

| Collection | Global results requested | Eligible articles found |
| --- | ---: | ---: |
| 6 articles | 2 | 0 |
| 6 articles | 4 | 0 |
| 6 articles | 5 | 1 |
| 6 articles | 6 | 2 |
| 102 articles | 2 | 0 |
| 102 articles | 100 | 0 |
| 102 articles | 101 | 1 |
| 102 articles | 102 | 2 |

In both collections, searching just the target index returns the two eligible IDs in the correct relevance order. The global index compares 102 vectors for the larger query, whereas the target index compares two. Those are the numbers of rows scanned by this exhaustive implementation, not measured timings.

Of course, the test was deliberately constructed to make oversampling fail until almost everything had been returned. A real dataset will have some mix of categories among its closest matches. The point is that if we don't know that mix in advance, we can't know how many global results we'll have to request.

## When would I partition an index?

I think this works nicely when the groups are disjoint, relatively stable, and we almost always search within one group. There's no need to keep a second global index in this case, unless we want to support global search as well.

If an article can belong to many categories, separate indexes may duplicate its vector. If we need arbitrary combinations of tags, dates and permissions, we probably don't want to maintain a separate index for every combination. An index that supports filtering the candidate set natively would be a better fit, or we could use a different retrieval architecture.

We also shouldn't treat choosing a partition as an authorization mechanism. The application has to verify that someone is entitled to search that set of documents in the first place.

The distinction matters regardless of which vector search library we're using: the top k results after restricting the eligible candidates aren't necessarily the same as the eligible results amongst the global top k.

The [reproduction notes](reproduction.txt) use Search v0.6.0, with the Q8 index.
