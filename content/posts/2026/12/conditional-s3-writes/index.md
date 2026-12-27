---
title: "Updating a Shared S3 Object Without Losing Changes"
date: 2026-12-28 01:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, S3, Distributed Systems]
comments: true
draft: true
cover:
  image: img/conditional-write.svg
excerpt: "Two processes can read the same S3 object, both change it, and accidentally overwrite each other. A conditional write lets us detect that conflict."
---

One thing I quite like about object storage is that it's just a bunch of files we can access from different machines. We can put a small JSON file in S3, for example, and use it to store the current state of some piece of data.

Things get a little more complicated when more than one process needs to change that file.

## Two writes, one change

Let's say we have two workers collecting statistics. For the sake of a small example, our object contains just the number 10. Both workers want to increment it by one.

The first worker reads 10, adds one to it, and writes 11. The second worker does the same thing. The problem is that it already read 10 before the first worker wrote 11.

We have made two writes, both of which succeed, and we end up with 11 instead of 12. It doesn't matter how quickly the storage system makes a write visible to other readers. The second worker already has the old value in memory.

We could use a lock, but S3 has a rather useful feature called conditional writes that allows us to solve this particular problem differently.

## Comparing before writing

When we download an object from S3, we get an entity tag (ETag) along with the contents. We can include this tag in a subsequent PUT request in the `If-Match` header. This tells S3 to perform the write only if the tag of the current object matches the one we supplied.

This essentially gives us a compare-and-swap operation on an object, comparing its ETag rather than its contents. The important bit is that the storage server checks the condition as part of the write. We don't need to make a separate request just before writing to check if the file has changed.

![Two workers both read the same object. Without a condition, both overwrite it with 11. With If-Match, the second write is rejected and the worker reads 11 before saving 12.](img/conditional-write.svg)

In [kelindar/s3](https://github.com/kelindar/s3), the API for this is fairly small. Let's assume we have read the value, calculated the new contents and kept the ETag that came back:

```go
_, applied, err := bucket.WriteIf(ctx, "counter", next,
    s3.IfMatch(etag))
if err != nil {
    return err
}
if !applied {
    // Someone changed the object. Read it and try again.
}
```

When both workers try to write 11 with the original ETag, the first write succeeds, and the server rejects the second because the ETag changed. In AWS S3 this usually gives us a 412 (precondition failed), which the client turns into `applied == false` with no error.

The second worker can read the new value and try to increment it again, this time using the ETag from its new read.

| | Write attempts | Applied writes | Final value |
| --- | ---: | ---: | ---: |
| Without a condition | 2 | 2 | 11 |
| With a comparison and one retry | 3 | 2 | 12 |

This is a deterministic example with two writers and no other changes. The [complete example](example.go) uses the library's local S3 mock to demonstrate the conflict and recovery without touching a cloud bucket. It's not a performance benchmark: in practice there may be many more conflicting writers and more requests.

## Creating an object

There is another useful condition, `If-None-Match: *`. It tells S3 to write the object only if there isn't already a current object with that key.

```go
_, created, err := bucket.WriteIf(ctx, "manifest.json", contents,
    s3.IfNoneMatch("*"))
```

When two workers try to create the same object that didn't previously exist, one succeeds and the other can discover that the object is already there. We don't need to first check that the key is missing, which would leave a gap between our check and our write.

## A couple of things to keep in mind

The ETag is an opaque tag supplied by the server. It's often an MD5 hash for a simple object on AWS, but not always (for instance with multipart uploads). Use the tag returned by the read, rather than trying to calculate it yourself. It's also not a unique identifier for every modification of an object. If an object changes and later gets the original tag back, an old comparison could succeed. If we need to distinguish successive changes, we can store a revision in the contents themselves.

Another, less obvious issue is what happens when we lose the HTTP response. The server may have successfully stored the new object even though we received a timeout. If we blindly retry the same conditional request, we'll probably receive a precondition failure, which we might mistake for another worker changing the object.

This is why the client doesn't automatically retry conditional PUTs. A failed comparison and an uncertain request are two different things. If we need exactly-once increments despite a lost response, for example, we would need a way to identify whether this particular increment was already applied, such as a recorded operation ID.

S3-compatible providers may also behave slightly differently. I recently [made a change](https://github.com/kelindar/s3/pull/14) to accept an ETag with or without quotes and send its bare value in the conditional PUT, to address a false precondition failure with Hetzner Object Storage. The local tests cover both tag forms; this isn't evidence that every provider handles all conditions the same way. For AWS there are other cases to handle too, such as a concurrent delete returning 409 or 404. Have a look at the [AWS conditional-write documentation](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html) for the details.

This is quite handy for infrequently updated objects such as a small manifest or a set of configuration values. If we're updating the same key hundreds of times per second, I would probably use something other than a shared S3 object. We also don't get a transaction across multiple objects from this, just the ability to specify a condition for a particular object write.

The library is available [on GitHub](https://github.com/kelindar/s3); it was extracted from Sneller's [lightweight S3 client](https://github.com/SnellerInc/sneller/tree/main/aws/s3). Most of the credit for the original client goes to the Sneller team. The [reproduction details](reproduction.txt) include the fixture and exact scope of the example.
