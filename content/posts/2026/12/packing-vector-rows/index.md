---
title: Storing a Collection of Vectors in One Buffer
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vector Search, Quantization, Memory]
comments: true
draft: true
cover:
  image: img/packed-rows.svg
excerpt: "A look at how to lay out a collection of compressed embeddings in one allocation, without changing the vectors or their scores."
---

Let's say we're storing 1,024 embeddings, each containing 768 float32 values. We could keep them as a slice of Go slices, or encode each vector into Q8 using [kelindar/floats](https://github.com/kelindar/floats).

Once we've chosen Q8, there's still a small decision to make about how we lay out the compressed rows in memory. We don't necessarily need to allocate a separate block of memory for every vector.

## The size of a row

Q8 stores a two-byte scale and 32 signed eight-bit values per block, so one block takes 34 bytes. For a vector with 768 components, we have 24 blocks, or 816 bytes per row.

Here's a straightforward way to encode a collection of embeddings:

```go
rows := make([]floats.Q8, len(docs))
for i, doc := range docs {
    rows[i] = floats.NewQ8(doc)
}
```

Each call to `NewQ8` allocates the bytes needed to store that particular vector. We end up with a collection of row views, each with its own backing storage.

Since all of our vectors have the same number of dimensions, we could instead work out how much space the entire collection needs in advance. Allocate that space once, and give each row a piece of the resulting buffer.

![Separately allocated row views each have their own 816-byte allocation. Packed row views point to consecutive 816-byte regions of one buffer.](img/packed-rows.svg)

The constructors in the library accept a caller-supplied byte buffer. We can encode the documents directly into that buffer.

```go
stride := floats.SizeQ8(len(docs[0]))
raw := make([]byte, len(docs)*stride)
rows := make([]floats.Q8, len(docs))

for i, doc := range docs {
    rows[i] = floats.NewQ8(doc, raw[i*stride:(i+1)*stride])
}
```

The first vector goes into bytes 0 through 815, the second into bytes 816 through 1,631, and so on. We're not adding an offset table or compressing the values any further. All we need to locate a row is its position and the size of a row.

## What did we actually save?

I generated 1,024 synthetic 768-dimensional vectors using a fixed random seed, and encoded the same values in both layouts. Then I computed a score for every row using `floats.DotBatch` with the same float32 query.

Both layouts produce the same compressed bytes for every row and exactly the same scores. I also used Go's `testing.AllocsPerRun` to count allocations while constructing the two collections. These are five runs after a warm-up, using Go 1.27.5 on Linux amd64.

| | Separate rows | One packed buffer |
| --- | ---: | ---: |
| Encoded bytes | 835,584 | 835,584 |
| Allocations when constructing rows | 1,025 | 2 |

The first measure includes the 1,024 encoded rows, not the row-view slice or allocator bookkeeping. In the second measure, both approaches allocate a slice of row views. The difference comes down to allocating the encoded storage 1,024 times versus once.

These are allocation counts from the [example](example.go), not measurements of resident memory or search latency. Separately allocated vectors might be quite close together in memory anyway, depending on when and how they were allocated. If the order of the views follows the order of the packed buffer, the packed form does give us a predictable access pattern during a scan. Whether that translates into faster searches is a separate measurement.

## Borrowing bytes that already exist

Another interesting use for this layout is loading a tensor that is already encoded in Q8_0. Instead of decoding it to float32 and quantizing it again, we can borrow a row directly.

```go
row := floats.NewQ8(dims, raw[offset:offset+stride])
```

Notice the difference from the constructor above. We're passing a number of components rather than float32 values. This makes a view of the existing encoded bytes without writing new values into them. We need the correct layout and complete Q8 blocks for that to work.

There is a trade-off to borrowing storage. If we encode new values into that region of the buffer, a view of that row sees the change. I checked this in the example by making a second view of one row and updating its original bytes. We should keep the underlying storage unchanged while we're searching, and clone a row if we need to modify it independently.

For a collection of equally sized, mostly static embeddings, I tend to like this arrangement. We can still use the normal vector operations, but we don't have to manage a separate backing allocation for every document.

The [reproduction notes](reproduction.txt) use [floats v0.3.3](https://github.com/kelindar/floats/tree/v0.3.3) and include the exact output.
