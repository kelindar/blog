---
title: "Moving a Filter From the Read Path to the Write Path"
date: 2026-12-28T14:12:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, Bitmap, Columnar Storage]
comments: true
draft: true
cover:
  image: img/computed-filter.svg
excerpt: "What happens if we store the result of a predicate in a bitmap and keep it up to date as the underlying values change? A small experiment with computed indexes in kelindar/column."
---

A while ago I wrote about [using bitmaps to query a columnar store](/posts/2021/06/building-column/). A bitmap is a particularly nice representation for things which are either true or false for each row. But how does it stay up to date when the underlying data changes?

Let's say we have a catalog of books and frequently want to query the books priced below a certain amount.

## Evaluating a filter once

A fairly natural way of doing this is to scan the price column and apply a function to each value. There's nothing particularly wrong with this, especially if the query only runs occasionally.

But if we're executing exactly the same filter repeatedly, it might make more sense to store whether each book matches. An approach I use in [kelindar/column](https://github.com/kelindar/column) is to create what I call a *computed index*. It's essentially a bitmap whose bits are determined by a predicate applied to a column.

```go
if err := books.CreateIndex("cheap", "price", func(r column.Reader) bool {
    return r.Int() < 100
}); err != nil {
    return err
}
```

Here, `price` is an integer column storing prices in cents and `cheap` stores whether each price is below 100 cents. It doesn't store the price again. We can query it like any other bitmap index.

```go
err := books.Query(func(txn *column.Txn) error {
    n := txn.With("cheap").Count()
    fmt.Println(n)
    return nil
})
```

The predicate is evaluated when the index is created to populate it from the values that are already present, and for subsequent changes to the dependent column. It doesn't have to be invoked whenever we query that bitmap.

![A price column holds five values. Creating a computed index evaluates price below 100 and produces bits 1, 1, 0, 0, 1. After changing one price from 80 to 120, only that row's bit is cleared.](img/computed-filter.svg)

## What happens when a price changes?

In Column, modifications are queued by a transaction and applied on commit. First the store applies updates to the underlying column and then passes the resulting values through its computed indexes.

That order matters. For example, if the book's price is incremented by 40, an index on the book's price needs to compare the new price, rather than comparing the number 40 with the threshold.

If we change a book's title, there is no reason to recalculate an index that only depends on its price. If we delete the book, the index's bit is cleared without evaluating the price predicate again.

This is also why I wouldn't use a mutable external variable or a predicate based on the current time to define such an index. Changing the variable or letting another second pass doesn't update the price column, so the corresponding bits wouldn't automatically be recalculated.

## Counting calls rather than nanoseconds

I wanted to see what the library actually does here. I loaded 1,024 books, priced from 0 to 1,023 cents, and counted calls to the predicate. In both cases, there were 100 qualifying books.

| Operation | Predicate calls |
| --- | ---: |
| Create computed index | 1,024 |
| Run the indexed filter 100 times | 0 |
| Run the equivalent scanning filter 100 times | 102,400 |

The index effectively moves work from the point where the query runs to the point where a value changes. There is still bitmap intersection and counting work to do on each indexed query, so zero calls doesn't mean zero time. I'm deliberately counting calls here, not trying to claim a particular speedup in milliseconds.

I then changed a book's title, changed two prices (one crossing the threshold in each direction), tried a price edit that failed and was rolled back, and deleted one matching book.

| Change | Index predicate calls | Matching books after |
| --- | ---: | ---: |
| Change unrelated title | 0 | 100 |
| Price moves above threshold | 1 | 99 |
| Another price moves below threshold | 1 | 100 |
| Roll back a price edit | 0 | 100 |
| Delete a matching book | 0 | 99 |

What I find interesting is that we aren't rebuilding the whole bitmap after each edit. Only the affected price gets evaluated, and the corresponding bit is set or cleared.

You can reproduce the experiment using the [complete Go test](example_test.go). The [results and source revision](results.txt) are included separately.

## When is it worth doing?

There is a memory cost associated with this. A dense bitmap needs one bit for each possible row position, before accounting for the surrounding collection and its other data structures. At least in principle, 1,024 row positions need just 128 bytes of bits. If the collection is much larger or has many indexes, that cost adds up.

There is also extra work on writes, especially if a column has several expensive computed predicates. I wouldn't create an index for every possible query just in case someone runs it someday.

For a filter which gets used repeatedly and rarely changes its definition, though, it's a useful technique. Instead of making every query figure out which books are cheap, let the price update do the calculation once and store the result in a bit.
