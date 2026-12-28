---
title: "When Does an S3 Upload Become Multipart?"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, s3, object-storage, io]
description: "How a single WriteFrom call turns into a multipart upload, with request counts measured against a local mock."
comments: true
draft: true
cover:
  image: img/upload-parts.svg
---

When uploading a small object to S3, I generally don't need to think about what happens underneath. I have some bytes and send them to the bucket with a PUT request. But once that object becomes a fairly large file, it can be useful to split it up before sending it.

There's a distinction here between splitting a file into parts and splitting it into separate objects. With S3 multipart uploads, we are still writing one object. The service assembles it once we've finished uploading all the parts.

## One method, two upload paths

In [kelindar/s3](https://github.com/kelindar/s3), there's a `Bucket.WriteFrom` method that takes an `io.ReaderAt` and the total size in bytes. Unlike a regular `io.Reader`, a reader exposing `ReadAt` lets us read a range of a file at a specific offset.

An open local file implements that interface, so we don't need to load the entire file into a byte slice ourselves.

```go
info, err := file.Stat()
if err != nil {
    return err
}
return bucket.WriteFrom(ctx, "archive.bin", file, info.Size())
```

The version I tested makes a fairly simple decision based on size. For objects smaller than 5 MiB, it reads the object into a buffer and sends one PUT. Starting at 5 MiB, it uses a multipart upload, even if the object happens to fit into a single part.

## Splitting up the file

I uploaded two objects to a local mock server, one of 4 MiB and another of 11 MiB. The first object took one request. The second followed the multipart path and uploaded three parts.

![A 4 MiB object takes one PUT. An 11 MiB object starts an upload, PUTs two 5 MiB parts and one 1 MiB part, and completes. If the final read fails, the client attempts to abort instead.](img/upload-parts.svg)

You might wonder why the last part is only 1 MiB if the part size is 5 MiB. The minimum doesn't apply to the last part, which just contains whatever is left over.

Here are the requests I actually counted.

| Operation | 4 MiB | 11 MiB |
|---|---:|---:|
| Ordinary PUT | 1 | 0 |
| Start multipart | 0 | 1 |
| Upload part | 0 | 3 |
| Complete multipart | 0 | 1 |
| Total | 1 | 5 |

The mock also verified that the bytes in the resulting objects exactly matched their original data. These numbers count requests, not latency or cloud charges.

## Reading several parts at once

The nice thing about `io.ReaderAt` is that the positions are independent of one another. We can read the first 5 MiB from offset zero and the next 5 MiB from offset 5 MiB, and upload those parts in parallel. Part numbers tell S3 how to reconstruct the original order, regardless of which request finishes first.

The current implementation limits the number of workers reading full parts to 40. For very large objects, it increases the part size if necessary rather than letting the number of parts exceed the limit. It waits for the full parts to finish before reading and uploading the remaining tail.

One thing to keep in mind is that this is not a constant 5 MiB memory budget. Workers hold their own part buffers while reading and sending bytes. If we already have the entire object in a byte slice, using `WriteFrom` won't suddenly make that slice disappear either. So I'd pass the file directly when it's available on disk.

## What happens if a read fails?

The size we pass to `WriteFrom` actually matters. In a third test, I declared an object of 11 MiB but only gave the client 10 MiB of source data.

Both full parts were sent, but the final 1 MiB was missing. The client returned an unexpected EOF error and attempted to abort the multipart upload instead of completing it. The mock recorded one start request, two part requests and one abort. No object with the new key existed, and no unfinished multipart upload remained in this test.

Of course, an abort request is itself an operation on S3 that can fail. The client attempts that cleanup on error, but we shouldn't assume that an interrupted upload can always be cleaned up successfully by the caller. This method also doesn't expose a persisted upload ID for resuming later.

The [complete example](example.go) and [reproduction details](evidence.txt) are here. All three paths run against a localhost mock with fixture credentials.

There's a small trade-off in having more HTTP operations, but we can send independent portions of a large file concurrently without allocating a single object-sized buffer. For a small object, a plain PUT still makes quite a lot of sense.

The library is based on [Sneller's lightweight S3 client](https://github.com/SnellerInc/sneller/tree/main/aws/s3), which deserves much of the credit for the original implementation.
