---
title: "Listing S3 Objects One Page at a Time"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, s3, object-storage, iterators]
description: "How lazy listing in a Go S3 client avoids fetching pages that the application never needs."
comments: true
draft: true
cover:
  image: img/pages.svg
---

Let's say we have a bucket in S3 containing a few thousand reports. We want to show a handful of them in an application. It would be a bit of a waste to fetch the names and metadata of every report just to display ten.

This is one of the cases where I quite like Go's iterators. They give us a way of reading values as we need them, without having to introduce a separate interface for fetching the next batch.

[kelindar/s3](https://github.com/kelindar/s3) has both the standard filesystem-style `ReadDir` method and a lazy `List` method. Let's look at the difference.

## What is a page of objects?

S3 doesn't necessarily return all the results of a listing in a single request. For the usual ListObjectsV2 API, a response contains up to 1,000 entries. If there are more, it includes a continuation token. We pass that token with the next request to continue listing.

Note that the token isn't necessarily an object key or a number we can increment. We should use it as supplied by the service.

Imagine that we have 2,500 objects directly under a prefix called `reports/`, with no further nested prefixes. They fit into three pages of 1,000, 1,000 and 500 entries in our test.

![Three pages of 1,000, 1,000 and 500 results; an early stop after ten entries requires only the first listing response.](img/pages.svg)

If we call `ReadDir("reports")` on the bucket, the library fetches all the pages, collects the entries and sorts the resulting slice by name. That's useful when we know we need the entire list. But what if we only need the first few?

## Using an iterator

The `List` method returns an iterator over directory entries. We can loop over it and stop as soon as we have enough results.

```go
for entry, err := range bucket.List(ctx, "reports") {
    if err != nil {
        return err
    }
    names = append(names, entry.Name())
    if len(names) == 10 {
        break
    }
}
```

The first page is fetched as the iteration starts. Once our code stops the loop, the library stops requesting more pages. It doesn't issue ten individual requests for ten objects. It gets one listing response and yields entries from that response one by one.

This also makes it quite natural to scan a prefix to find a file matching some condition, or to process a long list without first collecting it into a large slice. Errors are returned by the iterator, and we should check them. In a long scan, some results may already have been delivered before an error occurs.

## How many requests does it make?

I created 2,500 small objects in the library's local mock S3 server and compared three ways of listing them. The objects all have names of the form `reports/0000.json` through `reports/2499.json`.

| What we did | Entries returned to the application | HTTP requests |
|---|---:|---:|
| List and stop after 10 | 10 | 1 |
| List and consume everything | 2,500 | 3 |
| ReadDir | 2,500 | 3 |

The interesting bit to me is that the first case avoids two requests without any additional pagination code in the application. The loop simply stops.

If we're listing a large number of objects, the lazy method also doesn't collect every page into one big slice within the client. It still parses one complete listing response at a time. In our example, even though we only use ten entries, the first response contains 1,000. This is lazy at the page level, not at the individual entry level.

The numbers above are actual HTTP requests to a local mock, not measurements of latency or AWS cost. The [test](example.go) also checks that the subsequent requests include a continuation token, and that no request for the next page is made after breaking the loop.

## A few things to keep in mind

`List` is not recursive; it uses the filesystem-like directory view of the bucket. Subdirectories can appear as entries too. Unlike `ReadDir`, the iterator doesn't do a final sort of all the entries, so I wouldn't use it to promise a globally sorted listing across all S3-compatible services.

And a multi-page listing isn't a transaction over the contents of the bucket. Objects may be added or removed while we're scanning. If what we want is an exact snapshot of a dataset, I would keep a separate manifest describing that snapshot.

For a UI showing a few objects or a background job processing objects as it encounters them, the iterator is often a good fit. For a small directory that we actually need to sort and display in full, `ReadDir` is perfectly fine.

The [full example](example.go) and [request log](evidence.txt) are available if you'd like to see how it works.
