---
title: Reading a Table While It Changes
date: 2026-12-28T12:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, Concurrency]
comments: true
draft: true
cover:
  image: img/cursor.svg
excerpt: "How do we keep a scan consistent while somebody else edits the same in-memory table? Immutable blocks and a small bitmap make it possible to let the writer go ahead."
---

Suppose we've built a little book catalog and want to export all the prices to a CSV file. Another goroutine is changing some of those prices while we're writing the file.

We could hold a read lock for the entire export. This gives us a consistent view, but the writer would have to wait for the file to be written. Alternatively, we could let the writer through between individual reads and end up with a rather strange CSV that mixes different versions of the catalog.

In [kelindar/table](https://github.com/kelindar/table), I've been taking a slightly different approach. Since the table lives in the application, I want the scan to keep working even if the person consuming its results goes off to do some rather slow I/O.

## A view of the table

The table packs rows into immutable blocks. An edit doesn't modify the bytes of the old row in place. A bitmap describes which slots in the block are currently visible, and a separate collection holds the recent edits that haven't been packed yet.

To start a scan, we take a read lock long enough to capture the block references, copy the visibility bitmaps and record the references to recent rows. We can then release the lock before calling the code that consumes the rows.

![The cursor retains an earlier visibility bitmap. Editing B and deleting A hide their slots from the live view, while inserting E adds a new row. The old cursor still sees A, B, C and D.](img/cursor.svg)

In this little example the old cursor still sees the four original books. A new cursor sees B at its new price, C, D and E. Both use the same immutable block and their own view of its visible slots.

The interesting part is how much we have to copy. A full block of 1,024 slots needs a visibility bitmap of 128 bytes, or 16 64-bit words. There are block references, recent rows and other bookkeeping too, of course. But we don't need to copy the contents of each book to make a consistent view.

## Trying it out

Here's the little cursor API. There's also `Each` if you just want to range over the table.

```go
next, closeCursor, err := books.Cursor(ctx)
if err != nil {
    return err
}
defer closeCursor()

for row, ok := next(); ok; row, ok = next() {
    price, _ := row.Get[int64]("price")
    fmt.Println(price)
}
```

I tried this with 1,024 books, all at a price of 10. I opened a cursor, read one row and then paused the reader. While it was paused, another goroutine deleted half the books, changed the price of the remaining half to 20 and inserted 256 new books at a price of 30.

The writer finished before I resumed the old cursor. Here is what each scan contained.

| Price | Old cursor | New scan |
| --- | ---: | ---: |
| 10 | 1,024 | 0 |
| 20 | 0 | 512 |
| 30 | 0 | 256 |
| Total | 1,024 | 768 |

This includes the first row that had already been read. The test checks that each original ID appears exactly once in the old cursor, even though half of those IDs no longer appear in the live table.

The store also counted no S3 GET or LIST operations during these scans. This was an already-loaded table using a local mock S3 server, with background refresh and flush intervals set to an hour. The experiment checks what the reader sees and whether the writer gets through, not how fast a scan would run on a particular machine.

## How long should we keep a view?

This is a local snapshot, not a [durable version](https://github.com/kelindar/table#versioning). No version number is created, and we can't reopen the view on another machine. The cursor doesn't have to see changes that haven't reached this process yet.

There is a cost to keeping the cursor open. As the table replaces blocks, the old blocks may still be reachable through the cursor. They can't be collected until the reader releases them. A reader that stays open for an hour while the entire dataset changes can end up retaining quite a lot of memory.

This is why I'd close the cursor as soon as the export finishes. The table guarantees neither a particular scan order nor a new view each time we read the next row. If I want to see the latest local values, I'll open another cursor.

Here's the [complete test](example/blog_snapshot_test.go), with the [results and reproduction steps](evidence.txt). The view capture itself is in [table.go](https://github.com/kelindar/table/blob/0511dc57684efd13a4657d2320d531d9568fdea2/table.go#L187-L312).
