---
title: "When an Object Store Has Too Many Little Changes"
date: 2026-12-28T15:30:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, S3, Storage]
comments: true
draft: true
cover:
  image: img/checkpoint.svg
excerpt: "How an immutable log of changes gradually turns into a checkpoint, and why publishing the checkpoint before deleting the log matters."
---

One of the things I like about storing database updates as immutable objects is that writers don't have to overwrite the same file each time they edit a bit of data. I've used this approach in [Table](https://github.com/kelindar/table), which I [wrote about earlier](/posts/2026/12/s3-backed-tables/).

There is a catch, though. If we change the same record many times, we'll eventually accumulate quite a lot of old changes which are no longer interesting for the current state of the table.

## Keeping a smaller history

Imagine we've recorded a series of readings from a sensor. Each time we receive a reading, we replace the last value. Suppose we've just written values from 1 to 12, with each value uploaded separately as an immutable segment.

A process loading that table without a checkpoint has to apply the changes. Once it has processed them, it essentially just needs the latest value (12) and enough metadata to merge new changes correctly.

A checkpoint stores that state and identifies the segments it covers. A new reader starts from the checkpoint instead of replaying its entire history.

![Twelve immutable segments each contain an update to the same sensor. A checkpoint represents their combined state and the segments can be removed after its pointer is published. A new segment holding value 13 remains as a tail.](img/checkpoint.svg)

The actual checkpoint uses a manifest and can store row shards separately, rather than necessarily rewriting one giant serialized table. When creating a new checkpoint, Table can reuse unchanged shards. The checkpoint also includes metadata needed for reconciliation; it's not simply a dump of the current values.

## A small experiment

I turned off frequent background polling for a local test using a mock S3 server. I wrote 12 updates to the same row and flushed each one separately:

```go
for value := 1; value <= 12; value++ {
    _, receipt := readings.Write(ctx, "sensor-1", func(r *table.Row) error {
        return r.Set("value", value)
    })
    if err := store.Flush(ctx); err != nil { return err }
    if err := receipt.Wait(); err != nil { return err }
}
```

I then opened the table from a separate store handle, checked the value, closed the writer (which attempts a final checkpoint), and opened the table again. Finally I wrote another update.

| Stage | Segment objects | Checkpoint objects | Latest value |
| --- | ---: | ---: | ---: |
| Twelve separate updates | 12 | 0 | 12 |
| After checkpoint and cleanup | 0 | 1 | 12 |
| One more update | 1 | 1 | 13 |

Before the checkpoint there were twelve uploaded segment objects to replay. Afterwards there were none, and the fresh reader still saw 12. The next update required just one additional segment, and a fresh view saw 13.

The object counts exclude the schema and current root pointer. They also aren't a promise about how many HTTP requests are required, since opening a table involves other metadata and listing operations. The particular checkpoint here represents a single row, not a large database. The [complete test](example_test.go) and [raw results with reproducibility commands](results.txt) show the exact setup.

## Which should happen first?

If we were simply to delete the old segments as we went, a reader could come along in the middle of the compaction and find that part of the dataset was missing.

Instead, Table builds and stores the immutable checkpoint first, and conditionally publishes a pointer to it. Only after that publication succeeds can it prune objects that the new checkpoint covers and that aren't needed elsewhere. If another compactor changes the pointer at the same time, the conditional publication may fail and the work is retried.

The failure case is particularly interesting. There's a regression test in the library where a checkpoint builder uploads its new data but the pointer replacement fails. The old pointer remains unchanged, and a fresh reader still sees the latest value by replaying the uploaded segment. I ran that test too. The important thing here isn't that all the temporary objects immediately disappear, but that there remains a complete route to the data.

Older pinned versions can still need some of the segments and checkpoint shards, in which case cleanup must keep them. That's a separate retention decision.

## How often should we compact?

A checkpoint is additional work. It involves reading segments, merging their contents and writing new data. If we did that for every little update, the benefit of batching changes would largely go away.

Table's background maintenance takes into account the segment backlog and periodic cleanup, and the store tries a final compaction when closing. I wouldn't treat `Close` as a stronger durability acknowledgment than a successful write receipt, or as proof that compaction must have succeeded: the implementation deliberately leaves durable segments available when the final checkpoint fails.

There is a useful distinction here. An immutable segment log is how the database records changes. A checkpoint is how it avoids rereading all of those changes forever.
