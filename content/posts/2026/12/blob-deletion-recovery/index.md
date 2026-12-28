---
title: "Deleting a File Is Not One Database Operation"
date: 2026-12-28T20:58:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, Storage]
description: "Keeping enough metadata to finish deleting a file when either the database or object storage fails."
comments: true
draft: true
cover:
  image: img/blob-deletion.svg
---

Let's say we have an application which stores documents in SQLite and attachments in S3. Every attachment has a row with its ID, size and object key. When we want to delete an attachment, both the row and the object need to go.

In which order do we do it?

If we delete the row first, then S3 fails, we've lost the record needed to find and remove the object. If we delete the object first and the SQL delete fails, the row still points to something that doesn't exist.

A SQL transaction doesn't help much here. The object store isn't part of it.

## Remembering what we're doing

In [kelindar/storage](https://github.com/kelindar/storage), I keep the row around a little longer. Before attempting to remove the file, the store changes the blob's state to `deleting`.

![Three steps: a database row starts active alongside a file. The row becomes deleting before the file is removed. The row remains deleting until the file is gone, then the row is removed.](img/blob-deletion.svg)

The deletion is then:

1. Mark the metadata as deleting.
2. Delete the object using the key in the metadata.
3. Delete the metadata.

The interesting bit is that the middle state is persistent. Even if the process stops between any of these operations, the next process can find rows which still need work.

For a blob retrieved in this state, trying to read it returns `ErrDeleting`. The file may physically still be there, but as far as that blob is concerned, it's not available anymore.

## Trying to break it

I created a small SQLite database on disk and a directory for object contents. There's no S3 server here. A file adapter implements the same interface and lets me simulate a failing delete. In a second case, I let the file delete succeed but make the final database delete return an error.

In both cases I upload an unrelated blob as well. After the failure I close and reopen SQLite, restore the failing component, and run recovery.

From the application's point of view, the calls look quite ordinary:

```go
_, err := store.Delete(ctx, blob.URN())
if err != nil {
    // Record the error and come back to it.
}

// Later, using a fresh context and a working backend:
err = store.Recover(ctx)
```

Here is what the test observes.

| Point at which deletion fails | Database state | File present? |
| --- | --- | --- |
| Before removing the file | deleting | Yes |
| After removing the file | deleting | No |
| After reopening and recovery, in both cases | No row | No |

In the two failure cases, a fresh read of the deleting blob is rejected, even when the file is still there. Recovery finds the saved row after reopening the database. Running it a second time leaves the same result, and the unrelated blob remains readable.

This is a small fault injection test, not a benchmark or an actual S3 outage. The [test code](example_test.go) and [output](results.txt) show both failure cases.

## Retrying the middle part

What happens if the file has already been deleted?

The file adapter needs to treat deleting a missing object as a success. We might be trying to repeat an operation which succeeded before the last process stopped. In that case it's fine to move on to removing the row.

Recovery in Storage takes a lock, looks for blobs in the deleting state and tries to finish removing them. If one fails, it reports the error and leaves the row available for a later attempt.

There are still things this doesn't solve. A process that already obtained an active blob before the state changed may have a stale view. The state isn't a lock on readers. And on the upload side, the order is different. The library writes bytes first, inserts the metadata, and attempts cleanup if the insert returns an error. A crash after writing the bytes but before inserting the row can leave an orphan without a database record. I'd still need a separate reconciliation policy for such objects.

This pattern doesn't give us a transaction across two services. It does give us a place to record unfinished work, which is often all we need to make an interrupted delete recoverable.

[Reproduce the example](reproduce.txt) · [Blob implementation](https://github.com/kelindar/storage/blob/c58b81f46e5196522ab8278a38c17dec8f476a24/blob.go) · [Library tests](https://github.com/kelindar/storage/blob/c58b81f46e5196522ab8278a38c17dec8f476a24/blob_test.go)
