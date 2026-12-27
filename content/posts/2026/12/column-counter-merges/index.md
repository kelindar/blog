---
title: Increment the Counter, Don't Set It
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, Concurrency, Columnar]
comments: true
draft: true
cover:
  image: img/lost-update.svg
excerpt: "Two transactions can both increment the same counter and still lose an increment. A look at what happens if we store the operation instead of its result."
---

Imagine we're counting how many times a particular article has been viewed. We have a row in a database with a column called `views` and every time we get a new view, we want to increment the count.

The obvious thing to do is to read the current value, add one to it and write it back. Unfortunately, when we have multiple goroutines doing this at the same time, there's a rather important difference between incrementing a counter and setting it to a particular value.

In [kelindar/column](https://github.com/kelindar/column), there's a distinction between these two operations that I think is worth looking at.

## Losing an update

Let's say our original counter is 100, and we have two incoming requests at around the same time.

Both requests read 100. Both compute a new value of 101. Somewhere afterwards, both writes are applied to the database. We expected to count two more views, but we only counted one.

![Two overlapping transactions both read 100 and stage a write of 101. Even when the writes are applied sequentially, the final value is 101 rather than 102.](img/lost-update.svg)

This can happen even if we make sure writes never run concurrently. The problem isn't necessarily two goroutines writing to the same piece of memory at the same time. It's that the value we're writing was calculated earlier.

Here's an example of how we'd do this in the column store:

```go
counters.QueryAt(id, func(r column.Row) error {
    views, _ := r.Int64("views")
    r.SetInt64("views", views + 1)
    return nil
})
```

The important detail here is when the update actually happens. The callback runs under a read lock for the relevant chunk of the collection, and calling `SetInt64` records a pending update rather than changing the column in place. Once the callback returns, the read lock is released and the update is subsequently applied under an exclusive lock.

Multiple callbacks for the same row can both read the old value, even though their writes will be applied one at a time.

## Record what you want to do

Rather than recording that we want to set a counter to 101, we could record that we want to *add one* to whatever the value is when the update is applied.

```go
counters.QueryAt(id, func(r column.Row) error {
    r.MergeInt64("views", 1)
    return nil
})
```

`MergeInt64` records a different kind of operation in the transaction buffer. For numeric columns, the default merge function adds its argument to the value already in the column.

Now, when the first transaction commits, the counter becomes 101. When the second transaction commits, its increment is applied to the current value of 101, not the 100 it might have read earlier. We get 102, as we'd originally expected.

We don't need to read the counter at all in order to increment it.

The [complete example](example.go) uses eight goroutines on a single row initialized to 100. It deliberately waits until all eight transactions have read the original value and queued their updates, then lets them commit. Taking turns to perform the writes would happen anyway, but the wait makes it possible to reproduce the overlapping reads reliably.

| Eight incoming views | Final counter | Views added |
| --- | ---: | ---: |
| Read and set | 101 | 1 |
| Merge a delta of 1 | 108 | 8 |

These aren't timing measurements. They are the results of running the example, which checks that all eight increments are accounted for when using a merge.

## What about the indexes?

Suppose we're also interested in finding all articles that have at least 108 views. We can create an index that depends on the value of the counter and use it for that query.

There's a subtlety here: a merge operation simply contains the delta of 1. If we were to apply that information directly to the index, we'd be evaluating the condition against 1 rather than against the new counter. That isn't what we want.

In the column store, while applying the merge to the original column, we also replace the pending operation's delta with the actual resulting value and mark it as a regular put operation. Only then do we run through the computed indexes that depend on that column.

![When the last delta of 1 is applied to a value of 107, the column stores 108. The operation buffer now describes a put of 108, and the dependent index evaluates its condition against 108.](img/index-update.svg)

In our example this means that after eight increments from 100, the index has one matching row. After eight overlapping read-and-set updates, the counter is still 101, so it has none.

If one of the transaction callbacks returns an error instead of returning `nil`, its pending updates are discarded. The example also checks that rolling back a decrement from 108 leaves both the counter and the index as they were.

## When is a merge useful?

Adding counters is an obvious use case, since it doesn't really matter in which order we add the increments. Another one might be recording a maximum value, where a merge function picks the larger of the old and new values. The library lets us provide a custom merge function when defining a column.

There are quite a few operations for which we can't do this. Imagine selling the last ticket to an event. We'd have to check whether a ticket is still available and make the sale conditional on the result. Simply merging a delta of -1 into the number of remaining tickets doesn't do that check.

It's also worth pointing out that the store commits chunks separately; this operation doesn't give us full serializable transactions across an entire collection just because each increment is atomic.

I think the useful distinction here is whether we're setting a piece of state or expressing a change to it. If we're counting something, or accumulating values where the operation doesn't depend on exactly when the callback read the existing state, it can be much simpler to let the store apply the change itself.

The code is available at [github.com/kelindar/column](https://github.com/kelindar/column).
