---
title: "Reading Just the Bytes You Need from S3"
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, S3, Storage]
comments: true
draft: true
cover:
  image: img/range.svg
excerpt: "A tiny fixed-block file format and an example of how to read a single block from object storage without downloading the rest."
---

If we keep data in S3, we don't necessarily have to download the entire object to read something from it. S3 supports HTTP range requests, which let us ask for a specific part of an object. This is quite useful when the format of the file itself gives us a way to work out where the data is.

Let's say we've stored 256 blocks of data, each 4 KiB in size, in a single S3 object. It's really just an array of blocks. If we want block number 42 (starting from zero), we know it starts at byte 42 × 4,096 = 172,032. We don't need to read the previous 42 blocks to get there.

![A 1 MiB object consists of 256 consecutive 4 KiB blocks. Block number 42, from offset 172032 through 176127 inclusive, is fetched without downloading the rest.](img/range.svg)

To ask for those 4,096 bytes, the HTTP request has the following header:

```http
Range: bytes=172032-176127
```

Notice that the end of the range is inclusive. The Go API in [kelindar/s3](https://github.com/kelindar/s3) accepts the offset and the length instead, which I find a bit easier to work with.

```go
const size = 4096
offset := int64(42 * size)
reader, err := bucket.OpenRange("blocks.bin", etag, offset, size)
check(err)
defer reader.Close()
block, err := io.ReadAll(reader)
check(err)
```

The [complete example](example.go) fills the blocks with known data, reads the entire object and then reads just block 42. It compares the returned bytes and checks the HTTP requests on a local S3 mock.

| Operation | Bytes returned | GET requests |
| --- | ---: | ---: |
| Read the entire object | 1,048,576 | 1 |
| Read block 42 | 4,096 | 1 |

In both cases we made one GET request, but the range read got just one 256th of the data. These are response payload sizes, not a measurement of speed or cloud pricing.

## What happens if the object changes?

Imagine we read a header which tells us that a particular record starts at offset 172,032, and somebody replaces the object before we get around to fetching that record.

The same offset could point to something completely different in the replacement object. To avoid accidentally combining data from two versions, we can pass the ETag from our first read when requesting the next range. The client sends an `If-Match` header. If the object no longer matches, we get `s3.ErrETagChanged` and can start over.

If the key is immutable, there's no need to worry about replacements. If we do overwrite it, I'd keep the ETag with the index or read both the index and the data from an object associated with the same ETag. This is an object-level check, not a transaction across different keys.

There's another practical detail. The library's ordinary file `Read` method, after seeking, can request the remaining contents from that position. Passing a small buffer to `Read` doesn't necessarily make a small HTTP range request. Use `OpenRange` or the library's `ReaderAt` interface for tightly bounded reads.

Also make sure the storage endpoint supports range requests properly. This client accepts HTTP 200 responses as well as partial-content responses, so a server ignoring the Range header may return the whole object. In a fixed-block format I would at least check the number of returned bytes and reject a response that doesn't match the expected block size.

## When a single block isn't enough

If the records have variable lengths, we need a small index containing their offsets and sizes. A format like Parquet has metadata that lets readers decide which parts of the file to fetch without scanning everything. With one large compressed stream, on the other hand, we may not be able to decode an arbitrary slice at all. It helps to compress blocks independently if we need random access.

There's a tradeoff here. If we need just a couple of blocks, fetching them separately saves a lot of data transfer. If we need all 256, making 256 tiny requests instead of one probably isn't what we want. We might group adjacent ranges, or just download the object when querying most of its contents.

The nice thing is that the file format and the way we access it can be designed together. We can keep objects reasonably large without necessarily making every read equally large.

The [code](https://github.com/kelindar/s3) is based on the lightweight S3 client originally developed by the [Sneller team](https://github.com/SnellerInc/sneller/tree/main/aws/s3). The local fixture and assumptions are in the [reproduction notes](reproduction.txt).
