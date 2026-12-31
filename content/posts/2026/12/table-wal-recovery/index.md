---
title: What Happens to a Write When a Process Dies?
date: 2026-12-30T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, S3, Durability]
comments: true
draft: false
cover:
  image: img/crash-window.dev.png
  relative: true
excerpt: "An admitted write, a locally synced log, and an S3 receipt are three different things. A small crash experiment makes the distinction quite clear."
---

In my [earlier post about Table](/posts/2026/12/s3-backed-tables/), I described how a service can keep a copy of a database in memory and upload its changes to S3. The reads are local, and writes get batched up.

There's an interesting question here. What if a process accepts a write and then immediately dies, before the batch has been uploaded?

## Where the write lives

Let's say we have an app with a table of books. It adds a book called `Notebook` and gets a row back. That doesn't necessarily mean the book is in S3 yet.

Without a local log, the new row and the pending upload live in memory. Killing the process can lose both of them. If a process is actively uploading a batch, it might also die just after S3 has saved a change but before it learns that the upload succeeded.

One option is to wait for S3 every time we write something. Another is to keep a **write-ahead log**, or WAL, on local disk which we can replay when the process restarts.

![Without a WAL, a pending edit exists only in memory until the upload. With a WAL, the edit is synced to disk before becoming visible in memory. A crash before upload can be recovered from the same log.](img/crash-window.svg)

In [Table](https://github.com/kelindar/table), the latter is optional. With the WAL enabled, accepted mutations are synced to the local log before they become visible for queries or enter the upload queue. Concurrent writers can share a log sync instead of each doing a separate one.

```go
store, err := table.New("s3://catalog/books",
    table.WithWAL("/data/writer-1"))
if err != nil {
    return err
}
```

The directory here matters. It has to survive the process, and each writer should have its own directory. Putting it in a container's temporary filesystem and getting a brand new filesystem on every restart rather defeats the point.

## Let's kill a writer

I wanted to see this happen rather than just describe it. I set up a mock S3 server in one process and started a separate Go process which added the same book in two experiments, one with and one without a WAL. I delayed the background upload so that I could reliably kill the writer after the write was admitted but before it was uploaded.

Here's the write inside the child process:

```go
row, receipt := books.Write(ctx, "book-42", func(r *table.Row) error {
    return r.Set("title", "Notebook")
})
if row.ID() == "" {
    return receipt.Wait()
}
// For the test, kill the process here.
```

The parent process kills the child without giving it a chance to close or flush the store. First it opens the table from the mock bucket alone. Then it opens it using the original writer's log, if one exists, and flushes any recovered writes.

| | WAL off | WAL on |
| --- | ---: | ---: |
| Accepted rows before killing the writer | 1 | 1 |
| Rows found in S3 before replay | 0 | 0 |
| Rows found in S3 after recovery | 0 | 1 |

The useful bit is that the second writer never waited for a remote upload, yet the book was recoverable. The first writer had returned an admitted row too; it just hadn't saved it anywhere that survived the process.

I also ran Table's own [concurrent crash test](https://github.com/kelindar/table/blob/838de1fe8a719246384f0077f0f8559d2a1f294e/wal_test.go#L796), which starts 32 writers. In one run it recovered all 668 acknowledged writes, without any completed receipt. In another run, with uploads enabled, it checked 38 completed receipts against S3 before replaying the log and recovered all 520 acknowledged writes. The exact counts depend on when the process gets killed.

These are experiments against a local mock, not measurements of S3 latency or the reliability of a particular disk. The [complete crash test](example_test.go) and [reproduction notes](results.txt) include the setup and checks.

## A receipt is not a cancellation token

There's another case worth considering. Imagine the client makes a write and then goes away while it is waiting for S3.

```go
if err := receipt.Wait(); err != nil {
    // A canceled wait is not proof that the write failed.
    return err
}
```

In Table the receipt reports an admission error, or waits for an accepted change to become durable in S3 using the original mutation's context. If that context expires **after** admission, the upload doesn't get rolled back. It can still complete in the background. You can also call `store.Flush` with a fresh context to wait for pending writes.

A retry is therefore not just about checking whether the request failed. If you blindly insert another copy with a generated ID after a timeout, you might end up with two rows. In an application where a logical item already has an ID, it makes sense to reuse that ID and check the result. That alone doesn't make arbitrary edits exactly-once.

## A local disk is a different failure domain

I think it's helpful to think of these choices as two durability boundaries. With a WAL, a process can die and we can reopen the same log against the same S3 destination. With a successful receipt, we know Table has saved the change to S3. A different reader still has to refresh its local copy to see it.

Losing the entire local disk before an upload is a different failure from killing a process. A WAL doesn't help much there. And if the destination changes, a log for the old bucket and prefix shouldn't suddenly be replayed into a different dataset.

In some applications I'll be happy to acknowledge an edit once it has been recorded locally. In others I'd rather wait until the remote object store has accepted it. The important thing is to decide what the application means when it says a write is saved, rather than rely on the fact that a write call happened to return.

