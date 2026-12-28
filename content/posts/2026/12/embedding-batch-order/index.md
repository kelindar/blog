---
title: Keeping Embeddings in the Right Order
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vector Search, Embeddings, HTTP]
comments: true
draft: true
cover:
  image: img/batch.svg
excerpt: "Why embedding batches need a little more care than simply appending the returned vectors in order."
---

Suppose we're building a vector index for a collection of documents. We have the document IDs and the text, but first we need embeddings. Rather than sending an HTTP request for every document, we'd like to send a batch of texts and get the vectors back in one response.

There is a small detail here that's quite important. We have to make sure each vector belongs to the correct document.

## Matching the response to the request

The optional OpenAI-compatible client in [kelindar/search](https://github.com/kelindar/search/tree/v0.6.0/openai) sends the whole batch in one request. The response has a list of embeddings, each with an `index` identifying the input's position.

Let's imagine our batch contains three documents: cat, dog and bird. To keep the example very small, the embeddings have just three coordinates. The response could contain bird first, then cat, then dog.

![The response entries arrive in the order 2, 0, 1. Their index fields let us put the vectors into the original positions 0, 1, 2.](img/batch.svg)

If we simply appended the vectors as we read them, we'd associate the bird vector with the cat document. The index would accept it without complaining (all the vectors have the same dimensions), but we'd get rather odd search results.

In the [client](https://github.com/kelindar/search/blob/v0.6.0/openai/openai.go), each vector gets assigned directly to its original position. The intended API is then quite simple:

```go
vectors, err := client.EmbedBatch(ctx, texts)
if err != nil {
    return err
}
for i, vector := range vectors {
    index.Add(vector, ids[i])
}
```

Here `texts` and `ids` are slices in the same order. The client handles the response ordering, and the application handles the association with its own IDs. The same pattern works if we're storing the vectors somewhere other than the Search index.

## What if a response is incomplete?

We could attempt to return the vectors we did receive. I prefer not to do that in this API. If the client returns an error, it returns no partial results. In particular, duplicate indices, missing entries, invalid coordinates and unexpected dimensions are rejected.

This is useful because we can decide whether the whole batch is worth retrying before adding anything to the index. A valid response isn't a transaction, though. If our own code fails halfway through storing the returned batch, we need to deal with that separately.

## Trying a few response shapes

I used a small fake HTTP transport to simulate every possible ordering of the three toy vectors, as well as a few invalid responses. No model was called, and no requests went over the network.

| Response | Observed result |
| --- | --- |
| All six permutations of the three entries | Three vectors returned in original input order |
| A repeated index | Error, no vectors |
| One missing entry | Error, no vectors |
| An entry without an index | Error, no vectors |
| A two-dimensional vector in a three-dimensional batch | Error, no vectors |
| A null coordinate | Error, no vectors |
| Empty input batch | No vectors, no request |

Every nonempty batch, including each invalid-response case, resulted in exactly one simulated HTTP request. The empty batch made none. The [complete program](example.go) checks the exact order and the number of requests.

For three documents, single-text calls would require three requests, whereas the batch requires one. This is a count of requests, not a measurement of tokens, price, or how fast a real model runs.

## A few things to keep in the application

The client doesn't split large batches or automatically retry errors. I'd choose a sensible batch size based on the embedding provider's limits, and keep track of the original IDs until the results have been stored successfully.

I'd also keep track of which embedding model produced the vectors. Checking that the dimensions match is a good idea, but two models with the same number of dimensions don't necessarily produce comparable embeddings. Nor can the client detect a provider that gives us the wrong vector with an apparently valid index.

We don't necessarily need elaborate infrastructure for an embedding pipeline. Getting the ordering right, not accepting half a batch by accident, and keeping the original document IDs are a useful start.

The [reproduction notes](reproduction.txt) contain the exact Search provider version and output.
