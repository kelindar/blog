---
title: "Loading Configuration from a URI in Go"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Moving a configuration file between disk and object storage without changing the application, and keeping the last valid configuration."
tags: ["go", "configuration", "storage"]
categories: ["Go"]
cover:
  image: img/reload.svg
  alt: Loading bytes and validating configuration before replacing it
---

Suppose we have a little Go service with a configuration file. Initially it's on disk, next to the executable. Later we run a few copies of the service and want them to read the same file from somewhere else, perhaps S3.

There's no particular reason for the code that reads our configuration to know how to talk to S3. All it really needs is the contents of a file.

[kelindar/loader](https://github.com/kelindar/loader) provides a fairly small abstraction over this. We supply a URI and get back a byte slice.

## A file on disk or somewhere else

The simplest use of the library looks like this:

```go
l := loader.New()
raw, err := l.Load(ctx, "file:///config.json")
```

HTTP and the local filesystem are built in. For S3 and Google Cloud Storage we can register the supplied downloaders, or implement our own. Loader looks at the URI scheme and delegates to the appropriate downloader.

The downloader interface consists of a single method:

```go
type Downloader interface {
    DownloadIf(ctx context.Context, uri string,
        updatedSince time.Time) ([]byte, error)
}
```

This is quite useful if we want to test our application without connecting to a cloud provider. The application can use the same loading code regardless of where the bytes come from. Note that the v1.2.0 file adapter strips the leading slash from the parsed path, so the file URI in the example refers to a file in the working directory.

## Updating the configuration

The second useful part of the library is Watch. It checks for a change and sends updates down a Go channel. Rather than reading the entire file on every request, we can keep a parsed configuration in memory.

![A file or HTTP endpoint supplies bytes through Loader; a validation step accepts good data into the active configuration and rejects invalid data.](img/reload.svg)

There are really two separate problems here. Getting a new version of a file is one thing. Deciding whether it's usable is another. If someone accidentally uploads invalid JSON, or sets a limit to a negative number, I'd rather keep using the previous version.

Here's the essential part of the reload loop:

```go
for u := range l.Watch(ctx, uri, interval) {
    if u.Err != nil {
        continue
    }
    if next, err := decode(u.Data); err == nil {
        cfg = next
    }
}
```

In an actual application I'd log the rejected updates and use a mutex or an atomic pointer if other goroutines are reading the configuration. The loader itself doesn't parse or cache application objects.

## Trying it out

I made a little example with a local JSON file and a local HTTP server. The server returns three versions of the same configuration. It deliberately sends a new response on each GET so we can focus on what happens in the application, rather than testing HTTP caching.

| Source | Limit received | Active limit |
|---|---:|---:|
| Local file | 10 | 10 |
| HTTP update 1 | 10 | 10 |
| HTTP update 2 | -1 | 10 |
| HTTP update 3 | 20 | 20 |

The interesting bit is the second update. We received the bytes successfully but didn't replace the configuration. No requests to external services were needed to run the example.

The [complete example](example.go) and [test output](example-results.txt) are available if you want to try this.

## A couple of details

Watch is polling, not a subscription to changes on the remote server. When the file changes several times between polls, we shouldn't expect to see every intermediate version. It's useful for configuration, rules, small data files and similar things, not as a reliable queue of events.

There is also one update channel per watched URI on a Loader instance. Calling Watch twice with the same URI doesn't create two independent subscriptions. If several parts of the application need the configuration, I'd have one loop managing the active value instead.

Finally, this is a byte loader. It reads the entire resource into memory, so I'd use a streaming reader for large files. Authentication and protocol-specific behavior belong to the downloader. In v1.2.0 the HTTP downloader can return a response body without checking the GET status, so don't treat a nil error as proof of a valid HTTP response. Use trusted endpoints and validate the returned data; use a downloader that checks statuses when you need that guarantee.

For small resources that move between local development and remote storage, a URI plus a small reload loop is often all we need.
