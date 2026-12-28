---
title: "Finding Shared Events in an S3 Log"
date: 2026-12-28T20:49:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, S3, Databases, Bitmap]
comments: true
draft: true
cover:
  image: img/actor-blocks.svg
excerpt: "One event can belong to several actors. Indexing their positions separately lets us read just the matching compressed blocks from S3."
---

Imagine a game where a player trades an item with another player. I'd like to find that event in either player's history, or look at just the interactions between the two players.

One way is to maintain a separate log for each player. That works fine until the same event belongs to three or four players (or the object being traded). Now we're writing the same payload to several logs.

[Tales](https://github.com/kelindar/tales) is a slightly different sort of database. Instead of updating rows like I did in [Table](/posts/2026/12/s3-backed-tables/), I want an append-only history that can be queried by a time range and one or more actors. An actor could also be a customer, an account or a device. It is simply a 32-bit integer that the application assigns.

## One copy of each event

Let's say Alice is actor 11 and Bob is actor 22. We can write an event with both IDs:

```go
err := log.Log("Alice traded a sword with Bob", 11, 22)
if err != nil {
    return err
}
return log.Sync(ctx)
```

To find their interactions, pass both IDs to the query.

```go
for event, err := range log.Scan(ctx, from, to, 11, 22) {
    if err != nil {
        return err
    }
    fmt.Println(event.Text())
}
```

This means events involving **both** actors, not either of them. To avoid duplicating the payload, the writer keeps a separate bitmap for each actor. If the trade is event number 1 within a chunk, then both Alice's and Bob's bitmaps contain 1.

These numbers are positions within a chunk, not global event IDs. Once the writer has a batch of events, it serializes the actor bitmaps and the data together in an S3 object. A small manifest describes where to find each bitmap and payload block.

![Eight event positions, two actor bitmaps and their intersection. The intersection points to events 1 and 6, in the first and last compressed blocks.](img/actor-blocks.svg)

## Reading less than an object

Fetching the two bitmaps is cheap, but if we still have to download and decompress the whole object to read event 1 and event 6, we've only solved half the problem.

Instead, Tales compresses groups of complete events separately, using Zstandard. The groups are at most 256 KiB before compression. Each one has a byte offset and size, the position of its first event, its event count and time bounds in the manifest.

The reader intersects the actor bitmaps, then finds which blocks contain the resulting positions. S3 allows us to ask for a range of bytes, so we can download only those blocks rather than the whole log.

Of course, the unit of compression is still a block. If we need one event in a block of four events, we still decompress all four. And if matching blocks are close together, Tales may deliberately fetch the small gap between them to avoid another HTTP request. That seems like a reasonable trade to make.

## How much data do we read?

I set up a local mock S3 server with 120 events containing 60 KB each. All events belong to actor 1, and just the first and last also belong to actor 2. I used seeded random bytes so that the results don't primarily measure how well repetitive strings compress.

Here are the actual range reads for three queries against the same chunk, with byte counts rounded to decimal units:

| Actors | Events returned | Range requests | Bytes requested |
| --- | ---: | ---: | ---: |
| 1 | 120 | 2 | 7.20 MB |
| 1 and 2 | 2 | 4 | 480 KB |
| 1 and 3 | 0 | 0 | 0 |

The sparse query uses two extra range requests but transfers roughly 7% of the bytes. It reads two actor bitmaps and two separate compressed blocks. The dense query needs just one bitmap and one contiguous payload range. For actor 3, the manifest says there isn't a bitmap, so there is no reason to fetch the payload at all.

There are some other requests, such as listing writers and fetching manifests. The table counts only the requested byte ranges for actor bitmaps and event data. This is a deterministic local test, not a latency or cost measurement against real S3. I also repeated it after compacting the day and cleaning up the old chunks. All three queries returned the same events and used the same range counts. The [complete test](article_actor_history_test.go) and [raw results](results.txt) include both of those stages.

The cost of reading a long history still depends on the number of chunks, where the matching events fall, and how well the data compresses. If actor 2 is involved in nearly every block, there is probably not much payload data to skip.

## Where I would use this

I'd use this for an append-only log of activities or conversations where I'd typically ask for the history of a particular actor. Each live writer can append independently under the same bucket and prefix. They need distinct writer IDs, and other readers discover committed chunks through the writers' manifests.

A call to `Log` accepts an event into memory. It isn't an acknowledgement from S3. When an event has to survive a process crash, call `Sync` and check the error. Later, if many small chunks accumulate, a scheduled compaction job can consolidate payloads and merge their indexes for older days. Run one compactor per prefix, and leave the most recent two UTC days alone.

There is no general JSON query engine here, and no way to update or delete individual events. Actor IDs are indexes, not an authorization model. I'd probably look elsewhere if I needed full-text search, arbitrary filters, or transactions between events.

The interesting part to me is that a bitmap doesn't have to point into a database page that's already in memory. It can point into a range of another object, even a compressed one. The block directory is the little piece of information that makes that possible.
