---
title: Polling a File Without Downloading It Every Time
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, HTTP, S3, Storage]
comments: true
draft: true
cover:
  image: img/conditional-poll.svg
excerpt: "A small example of checking whether a remote file changed before fetching its contents, and how much traffic this can save."
---

Let's say we have a Go application which loads a catalog of products from a JSON file. We want to pick up changes every few minutes without having to restart the application.

One way of doing this is to put the file somewhere we can access over HTTP and periodically download it. There's a good chance, though, that most of the time we'll be downloading exactly the same file. If we have a few instances of the application running, they will all do this independently.

Instead, why not ask whether the file has changed before downloading it?

## Checking a timestamp

An HTTP server can tell us when a resource was last modified using the `Last-Modified` response header. If we remember this timestamp, we can send it back with the next request in the `If-Modified-Since` header. If the file isn't any newer, the server can return `304 Not Modified` without sending the contents.

One fairly simple way to implement this is by doing a HEAD request first. A HEAD response contains headers but not the response body. We only do a GET if we find something new.

![The client checks the file's modification time with HEAD. An unchanged file needs no GET. A newer file triggers a GET for the contents.](img/conditional-poll.svg)

This is what the HTTP downloader in [kelindar/loader](https://github.com/kelindar/loader) does. It sends a conditional HEAD request. If it gets a 304, or a valid Last-Modified value that's no newer than the timestamp we provided, it returns without doing the GET. If the server doesn't provide a usable timestamp, it falls back to downloading the file.

Suppose we already have a timestamp called `known` for the file. The check itself looks something like this:

```go
next, err := client.LoadIf(ctx, endpoint, known)
if err != nil {
    return err
}
if next != nil {
    return parseAndReplace(next)
}
```

A nil result with no error means there's nothing new to load. The caller can keep the existing catalog in memory instead of parsing it again.

## How much does this actually save?

Let's take a 256 KiB file and simulate 12 polls. We download it the first time, then change it twice, on polls 5 and 9. The other nine checks see the same modification time as the previous download.

![Twelve checks with three changed responses. Ordinary polling downloads twelve bodies; conditional polling downloads only three.](img/polls.svg)

Here's how the requests and response bodies add up:

| | Download every time | Check first |
| --- | ---: | ---: |
| HEAD requests | 0 | 12 |
| GET requests | 12 | 3 |
| File contents transferred | 3 MiB | 768 KiB |

We transfer a quarter of the file data, saving 2.25 MiB. It's an intentionally small example, but if the file were 10 MiB instead of 256 KiB, the same pattern would save 90 MiB.

These are counts and body sizes, rather than a latency benchmark. They exclude HTTP headers and other network overhead. There's a [complete Go example](example.go) using an in-process HTTP server, Loader v1.2.0 and a deterministic sequence of file versions; [measurement notes](measurement-notes.txt) describe the setup and expected counts.

The interesting bit is that we saved bandwidth but increased the total number of requests from 12 to 15. Whenever there is a change, we make two trips to the server instead of one.

If I'm writing a cache specifically for HTTP, I'd probably use conditional GET. A server that handles it properly can return either 304 or a new response body in one request. HEAD followed by GET makes more sense when we want a similar pattern across different storage providers.

## What about a local file, or S3?

The same principle works with a local file. We can call `os.Stat` to check its modification time before reading the contents. With S3, a `HeadObject` request gives us the object's metadata without transferring the data.

Loader's [local file downloader](https://github.com/kelindar/loader/blob/v1.2.0/file/file.go) and [S3 downloader](https://github.com/kelindar/loader/blob/v1.2.0/s3/s3.go) both use this approach. We still need to configure the S3 client and its credentials, but the calling code can use the same `LoadIf` function with a different URI scheme.

Checking metadata isn't free. For S3 we may pay for requests, and if the file changes almost every time, checking before reading may actually cost more. I think this is particularly useful for larger files that change relatively infrequently.

## A couple of things to watch out for

The modification timestamp isn't always a reliable way of identifying a particular version. Loader compares timestamps at one-second precision, so two updates within the same second might look identical. A separate HEAD and GET also leaves a window in which the object can change. If we need to fetch an exact version, we'll need something that identifies the version itself.

Loader has a polling helper called `Watch`, but it uses the local check time as its watermark rather than the server's actual modification timestamp, and it advances that watermark on fetch errors as well. I wouldn't rely on it to deliver every version of a file. The timestamp in the example is known because we control the simulated server, not because `LoadIf` returns it.

Finally, I want the currently working catalog to remain available if a download fails or the new file doesn't parse. In this version of Loader, the HTTP downloader also doesn't check GET status codes, so don't assume that all returned bytes represent a successful server response. For production configuration, validate the status and content before replacing the old copy, and only advance the cache's version after accepting a valid update. An ETag with a conditional GET is another handy option if the server supports it.

The actual idea is fairly simple: check whether we need the file before fetching it. It's quite useful when a small piece of metadata can save reading or transferring a large amount of data.

