---
title: "S3 Doesn't Really Have Directories"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, s3, object-storage, filesystems]
description: "How S3 object prefixes and delimiters expose a filesystem-like view through Go's io/fs."
comments: true
draft: true
cover:
  image: img/prefix.svg
---

One thing I quite like about Go's `io/fs` package is that we don't necessarily need to care where a set of files lives. We can write roughly the same code to look through an embedded filesystem, a local folder or a bucket in S3.

That sounds fairly straightforward until we consider how objects in S3 are actually stored. A slash is just another character in the name of an object. There isn't a directory containing pointers to its children like we might imagine on a local disk.

## Making a directory out of a prefix

Suppose we have five objects in a bucket.

```text
reports/2026-11/events.csv
reports/2026-11/summary.json
reports/2026-12/summary.json
reports/index.json
reports-old/archive.json
```

If we want to list the immediate contents of `reports/`, we don't want to download those objects. We don't even want to enumerate all the objects below each of the two monthly folders.

S3's `ListObjectsV2` API lets us specify a prefix and a delimiter. Setting the prefix to `reports/` limits the keys we're interested in, while using `/` as the delimiter groups the keys beyond the next slash into common prefixes. In this case, the result is two common prefixes and one object.

![A listing of reports slash with a slash delimiter groups November and December keys into two common prefixes and returns index.json as one direct object. reports-old slash does not match.](img/prefix.svg)

Notice the trailing slash on the prefix. If we ask for all keys starting with the string `reports` instead, we'll also match `reports-old/archive.json`.

## Using a regular filesystem interface

In [kelindar/s3](https://github.com/kelindar/s3), the bucket implements Go's `fs.FS` and `fs.ReadDirFS` interfaces. A common prefix appears as a directory and an object appears as a file. This means a function taking an `fs.FS` doesn't need to know how we fetched those entries.

```go
entries, err := fs.ReadDir(source, "reports")
if err != nil {
    return err
}
for _, entry := range entries {
    fmt.Println(entry.Name(), entry.IsDir())
}
```

I put the same set of five files into an in-memory `fstest.MapFS` and a local mock S3 server. Using the same listing function, both gave me exactly these three entries.

| Name | Directory? |
|---|---|
| 2026-11 | Yes |
| 2026-12 | Yes |
| index.json | No |

With the S3 implementation, listing the immediate contents translated into one LIST request using prefix `reports/` and delimiter `/`. No file contents were fetched.

## A directory walk is a different operation

The same idea also works recursively with `fs.WalkDir`. There's quite an important distinction between the two, though. When we descend into a common prefix, the client has to issue another listing request for that prefix. A directory walk is not necessarily one request to S3.

Walking the same `reports` directory returned all four files below it, rather than the three immediate entries. The client made five HTTP requests: a failed GET for the starting path, a LIST to check that the prefix exists, and one LIST for each of the three directories visited. There were no GETs for the actual files. The existence check is specific to how this version of the client opens directories, not a requirement of every S3 traversal.

If all we're interested in is the list of months, there's no need to recursively visit every CSV or JSON file below them.

If we do need the contents of an object, we can use `fs.ReadFile` just like with any other filesystem.

```go
data, err := fs.ReadFile(source, "reports/index.json")
```

In the mock, this returned the two bytes `[]` with one GET request. The immediate listing and the full traversal had never fetched those two bytes.

The [runnable example](example.go) includes the mock setup and [request log](evidence.txt). The counts are from the mock and don't say anything about production latency or request prices.

## Where the filesystem analogy breaks

A common prefix isn't a separate object. Unless we store an actual marker object to represent an empty folder, there's no way to list that folder when it doesn't contain any matching keys. Nor should we assume that S3 offers the same atomic rename or directory semantics as a local filesystem.

For large directories, results are paginated. The client handles continuation tokens for `fs.ReadDir`, which collects all the entries before sorting and returning them. If we just want to consume the entries progressively, the library also exposes a `Bucket.List` iterator which visits entries page by page.

I mostly use the filesystem interface to keep the application code simple, while remembering that each listing or file read can translate into an HTTP request. That abstraction doesn't remove the cost of going over the network.

The client is based on the [lightweight S3 implementation from Sneller](https://github.com/SnellerInc/sneller/tree/main/aws/s3), to whom much of the credit for its original design goes.
