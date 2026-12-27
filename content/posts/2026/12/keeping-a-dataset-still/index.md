---
title: "Keeping a Dataset Still While Everything Else Changes"
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, S3, Versioning]
comments: true
draft: true
cover:
  image: img/pinned-dataset.svg
excerpt: "A small example of how a changing dataset can make a perfectly unchanged model look worse, and how to keep a version around without copying the entire database."
---

Let's say we have a dataset we use to evaluate a spam classifier. Every so often we run the classifier against the dataset and record the percentage of correctly classified messages.

There's a relatively easy mistake to make here. What if the dataset itself changes between runs?

Suppose we start with 10 messages, nine of which are spam. As a deliberately silly baseline, our classifier predicts spam every time. Later, we add two messages that aren't spam and run exactly the same classifier again.

| Dataset | Correct | Accuracy |
| --- | ---: | ---: |
| Original | 9 out of 10 | 90% |
| After adding two messages | 9 out of 12 | 75% |

We lost 15 percentage points without changing a line of the classifier. It's still useful to know how the classifier performs on the latest messages, of course. But if I want to compare two versions of the classifier, I'd rather run both against the same data.

## Pinning a dataset

In my [previous post](/posts/2026/12/s3-backed-tables/), I talked about keeping a table in memory and saving its changes to S3. One nice side effect of storing those changes as immutable objects is that we can keep a reference to an older version of the data.

With [kelindar/table](https://github.com/kelindar/table), we can do this by pinning a table.

```go
v, err := messages.Pin(ctx)
check(err)

// Later, possibly in another process:
baseline, err := messages.Version(ctx, v)
check(err)
```

The version number is specific to the table. Save it alongside the evaluation results, as well as the model and the evaluation code used. Calling `Pin` flushes the table's pending writes. If other processes are uploading at the same time, their changes may also be included.

![The first evaluation uses ten messages. After two legitimate messages are added, the live table has twelve messages. Reopening version 1 still gives ten messages.](img/pinned-dataset.svg)

After adding the two new messages, I close the store, open it again and evaluate the classifier against both the pinned and the live table. The [complete Go example](example.go) uses a local S3 mock, with no cloud account required.

| Table after reopening | Correct | Accuracy |
| --- | ---: | ---: |
| Version 1 | 9 out of 10 | 90% |
| Live | 9 out of 12 | 75% |

A version is read-only. You can query it just like the live table, but writing to it or refreshing it returns an error.

## How much data do we need to keep?

The naive way to implement this would be to create another copy of the dataset each time we run an experiment. A thousand versions of a 100 MB dataset would then use about 100 GB, even if nothing had changed.

Table instead saves batches of changes (segments) and periodically combines them into checkpoints. When a version is pinned, it remembers the current durable checkpoint and the additional segments needed to reconstruct that version. Pins can share those objects. This is a bit like keeping the same book and a list of edits, rather than photocopying the book after each edit.

![An illustrative checkpoint and two immutable segments. Version 1 references the checkpoint and segment A; version 2 shares both and adds segment B. After a new live checkpoint, the pin references keep the old objects alive.](img/shared-objects.svg)

If two versions reference a 100 MB checkpoint, there is only one 100 MB checkpoint object set to keep, not two. Each version still needs metadata, and changing data or creating new checkpoints can increase the amount of retained data. It's not a promise that 1,000 snapshots will fit in 100 MB.

When a pinned version is no longer needed, we can release it:

```go
check(messages.Unpin(ctx, v))
```

This means the storage cleanup can remove objects that neither the live table nor another version needs. It doesn't immediately delete everything associated with that version. A view already opened in memory keeps working, but opening that version again returns `ErrNotFound`.

In particular, pins don't expire automatically. If we ran a daily evaluation and never released any versions, we'd keep adding history even if there were no reason to retain it. And if S3 bucket versioning is enabled, we may need a separate lifecycle rule for old object versions.

I'd start by keeping a fixed baseline and a few recent datasets rather than pinning on every run. That gives us a way to compare results without accumulating more history than we actually use.

There's one more thing worth pointing out: a pinned table isn't a backup or a portable export. It relies on those underlying objects remaining available and on compatible storage formats. For a dataset I need to preserve for years, I'd also export it somewhere separate.

The implementation is in [kelindar/table](https://github.com/kelindar/table). The [example and reproduction notes](reproduction.txt) describe the local fixture.
