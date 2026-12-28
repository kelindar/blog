---
title: Loading a Vector Index Without Losing the Old One
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Vector Search, Serialization, Databases]
comments: true
draft: true
cover:
  image: img/load-index.svg
excerpt: "Why I read a replacement index into temporary storage, and what happens when a saved vector index has been cut short."
---

If an application has spent a while generating embeddings for a dataset, we probably don't want to generate them again every time it starts. In [kelindar/search](https://github.com/kelindar/search), we can save the index as a file and load it back into memory.

We could also use this to refresh an index in a running application. But what happens if we're loading an incomplete file? It would be a bit unfortunate if we lost the index we've already got as well.

## What actually goes into the file?

The current Q8 index uses version 2 of its binary format. The first byte identifies the version, followed by the number of dimensions and the number of rows. Then we write the quantized vectors in order, along with their associated values when the values are strings or byte slices.

Since a Q8 block contains 32 values, the index pads vectors to a multiple of 32 internally. It still writes the original number of dimensions in the header, so we know what shape the queries are supposed to have when the index is loaded again.

Here's a tiny example. A new index contains three-dimensional vectors for two documents:

```go
replacement := search.NewIndex[string]()
replacement.Add([]float32{1, 0, 0}, "first")
replacement.Add([]float32{0, 1, 0}, "second")

var buf bytes.Buffer
n, err := replacement.WriteTo(&buf)
```

On my little [test program](example.go), the uncompressed stream is 84 bytes. Each vector needs one 34-byte Q8 block, even though it has only three components. The rest of the stream is the header and the two document names. The `WriteFile` method also applies flate compression, so a file wouldn't necessarily have this exact size.

## Reading into temporary storage

Suppose we've already got an index for a different dataset, with two-dimensional vectors. There are two approaches to reloading it:

1. Clear the old index and add the new rows to it as we read them.
2. Build the replacement somewhere else, then replace the old index when we've read it successfully.

I prefer the second approach here. The first can leave us with half an index if there's a read error partway through.

![Read the header and rows into temporary storage. On an error the original index stays intact; after a complete successful read, both rows and dimensions are replaced.](img/load-index.svg)

In the [actual reader](https://github.com/kelindar/search/blob/v0.6.0/index_codec.go), the dimensions and rows are initially local variables. It uses `io.ReadFull` to read the bytes for each Q8 vector and reads the associated values. If a read fails, the method returns an error before updating the index. Only at the end does it assign the new dimensions and rows.

Of course, there is a cost. For a while we have both the old index and at least part of the replacement in memory. Also, this doesn't make it safe to race a reload against searches. The index doesn't synchronize reads and writes, so the application should arrange that separately.

## Trying every truncated prefix

I took the 84-byte stream and tried to load it into an index that already contained one document, called "original". For each attempt, I cut the stream at a different point. First, I passed zero bytes, then one, then two, and so on up to 83 bytes.

```go
for cutoff := range data {
    _, err := current.ReadFrom(bytes.NewReader(data[:cutoff]))
    // Check the error and that the old index still matches.
}
```

In the [complete test](example.go), I serialized the current index again after every failed read and compared it byte for byte with its original representation. I also queried it with its original two-dimensional query.

| Attempt | Result |
| --- | --- |
| Every truncated prefix (84 attempts) | Error, original index unchanged |
| Unsupported version byte | Error, original index unchanged |
| Complete 84-byte stream | Success, replaced by two rows |

After the complete retry, a three-dimensional query returned "second". We hadn't just kept the original rows on failure; we'd also kept the dimensions needed to query them.

## What about the previous file format?

Version 1 files aren't supported by this reader. The format has changed to store Q8 blocks, so we need to rebuild older indexes from the original embeddings or source documents. The version field helps us detect an incompatible stream, rather than accidentally interpreting it as some other layout.

This doesn't mean we can repair a damaged file or guarantee that a file contains correct data. The example only tests incomplete prefixes of this particular stream and an unsupported version header. And the reader behavior doesn't make the file-writing operation crash safe. For instance, `WriteFile` opens the destination with `os.Create`, which replaces its previous contents. If we need the previous snapshot to survive an interrupted write, we should arrange to write and validate a temporary file before replacing the existing one.

For an incomplete download, however, it's rather nice to be able to reject the replacement and retry it without destroying all the useful data we already had.

The [reproduction notes](reproduction.txt) include the exact commands and observed output from Search v0.6.0.
