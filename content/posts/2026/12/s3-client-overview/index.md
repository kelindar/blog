---
title: "A Small S3 Client for Go"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, s3, object-storage, filesystems]
description: "Using Go's filesystem interfaces to read objects from S3, and understanding what sits behind a simple file read."
comments: true
draft: true
cover:
  image: img/filesystem.svg
---

One thing I quite like about Go is that we have a standard interface for reading files. Rather than writing code that expects a particular directory on disk, we can write code that accepts an `fs.FS` and let the caller decide where the files come from.

I find this particularly useful when dealing with S3. A fair bit of application code simply needs to open a file, see what's inside and move on. It doesn't necessarily need to know what an S3 request looks like.

[kelindar/s3](https://github.com/kelindar/s3) is a small client built around this idea. It's extracted from [Sneller's S3 client](https://github.com/SnellerInc/sneller/tree/main/aws/s3), and most of the credit for the original implementation goes to the Sneller team.

## A bucket as a filesystem

Let's take a simple example: an application that loads some JSON settings from a file. Rather than reading this file with `os.ReadFile`, we can use the equivalent function in `io/fs`.

```go
func loadTheme(src fs.FS) (string, error) {
    body, err := fs.ReadFile(src, "settings.json")
    if err != nil {
        return "", err
    }
    var settings struct{ Theme string }
    err = json.Unmarshal(body, &settings)
    return settings.Theme, err
}
```

Now the caller can pass `os.DirFS("config")` to read from disk, an embedded filesystem to read a file compiled into the application, or an S3 bucket. Nothing in this function needs to change.

![The same JSON loader reads from local files or an S3 bucket via Go's fs.FS interface. Only the S3 branch talks HTTP.](img/filesystem.svg)

An S3 bucket in this library implements `fs.FS`, including `Open`, and also supports listing and sub-filesystems via the standard Go interfaces. Files can be read and closed in much the same way as local files. On the writing side, things are a little different. The `fs.FS` interface itself is read-only, so the library provides its own `Write` method.

## Reading and writing an object

Given a bucket that we've already configured, we can write a JSON object and read it back through our helper.

```go
_, err := bucket.Write(ctx, "settings.json",
    []byte(`{"theme":"light"}`))
if err != nil {
    return err
}
theme, err := loadTheme(bucket)
```

The write returns an ETag, which is an identifier returned by the object store for that object. I wouldn't treat it as a general-purpose checksum: how it's generated depends on how the object was stored.

The library signs requests using AWS Signature Version 4. We can use `aws.AmbientKey` to find credentials in environment variables, the AWS credentials file or a web identity token. EC2 instance role credentials have a separate helper. For other S3-compatible services we can supply the endpoint and signing details explicitly.

## What's happening on the network?

I ran the example against the library's local mock S3 server. This is nice for testing because we can see exactly which requests the code produces without having to create a real bucket or spend anything.

| Operation | HTTP requests |
|---|---:|
| Load settings from an in-memory filesystem | 0 |
| Write 17-byte JSON object | 1 PUT |
| Load settings from S3 | 1 GET |
| Replace the object with 16-byte JSON | 1 PUT |
| Load the new settings from S3 | 1 GET |

That's four HTTP requests in total. Replacing the object under the same name gives us new content, rather than appending another piece of JSON to what was there before.

These are request counts in a controlled local test, not measurements of network latency. The reason I'd generally avoid treating S3 as a local disk is that this distinction really matters. Reading a few hundred tiny objects could mean a few hundred network requests. A cache, a larger object, or a different storage model might be more appropriate.

## What I'd use it for

S3 is an object store. We give it a name and some bytes, and it allows us to retrieve those bytes later. It's quite handy for things like snapshots, backups, immutable datasets and other blobs that we can read independently. The client also supports ranged reads and multipart uploads when dealing with larger objects.

An object store is not a traditional filesystem, though. If I need to seek to an offset and modify a handful of bytes in place, use filesystem locks, or atomically update several files at once, I wouldn't expect that to work as it does on a local disk. The filesystem interface here is useful primarily as a common way of reading data.

For managing the AWS infrastructure itself, or using the more advanced features of the S3 API, I'd generally stick to the official AWS SDK. This library is intended for the fairly common case of reading and writing objects from an application, without making the rest of the application depend on S3-specific code.

You can find the code on [GitHub](https://github.com/kelindar/s3), as well as the [full example](example.go) and [request log](evidence.txt) used above.
