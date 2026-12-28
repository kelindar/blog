---
title: When an SQL Statement Succeeds Halfway
date: 2026-12-28T12:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, SQL, Databases, S3]
comments: true
draft: true
cover:
  image: img/bulk-write.svg
excerpt: "A single SQL statement doesn't necessarily mean an atomic operation. A small experiment with bulk inserts, failed checks and retries in an S3-backed table."
---

One thing I like about Go's `database/sql` package is that I can use a familiar interface without necessarily knowing what sits behind it. In [kelindar/table](https://github.com/kelindar/table), the driver runs statements against the same local tables we can access through the Go API.

But the interface by itself doesn't tell us what a write guarantees. In particular, I want to know what happens when I get an error halfway through inserting a batch of rows.

Here's a small table for our imaginary bookshop.

```sql
CREATE TABLE books (
    title TEXT,
    price INTEGER CHECK (price >= 0)
)
```

Now let's insert three books.

```sql
INSERT INTO books(title, price)
VALUES ('A', 10), ('B', -1), ('C', 30)
```

Obviously B's price isn't valid. Would you expect this statement to leave the table empty or to contain A?

## A batch of receipts

In Table, each row is an independent write. The SQL engine first binds the statement, validates things like column names and checks the number of write candidates against configured limits. But the constraint on a row's value gets checked when we submit the row.

There's a receipt for each accepted write. The driver collects receipts in groups of up to 128 and waits for their uploads. If a row fails validation, it drains the outstanding receipts before returning the error.

![A valid first row reaches S3 before the statement returns the error from B. C is never attempted. Retrying the corrected statement would insert A a second time.](img/bulk-write.svg)

In this case A's receipt succeeds, B fails, and we never attempt C. We get an error containing `confirmed rows: 1`. An ordinary `SELECT` immediately after the error returns just A.

I tried the same thing against a local mock S3 bucket and then fixed B's price and retried the whole statement.

| Operation | Number of rows |
| --- | ---: |
| Invalid column name | 0 |
| Three-row insert, B fails | 1 |
| Retry all three with valid prices | 4 |
| Close and reopen the store | 4 |

On reopening we have two copies of A, one B and one C. This wasn't just a temporary local value. The acknowledged first insert made it to S3 and survived reopening the table.

The [complete test](example/blog_bulk_test.go) checks the result both through `database/sql` and through the Go table's `Count` method. Both see the same rows. The experiment is about the outcome of the statement, not the performance of the mock server.

## Retrying writes

If I were importing a catalog like this, I would validate the input before submitting a batch and keep an application-level ID for each book. On failure I would check what actually exists before attempting the missing writes.

For a known ID, the Go API can write a row using that ID instead of generating a new one each time:

```go
_, receipt := books.Write(ctx, id, func(r *table.Row) error {
    return r.Set("price", price)
})
err := receipt.Wait()
```

This is useful for setting an absolute value again, with the usual field-level merge rules. It doesn't make a multi-row operation atomic, and I wouldn't assume that an arbitrary read-modify-write operation could be repeated safely.

Also, the confirmed row count on an error counts receipts that returned successfully. It's not necessarily an exact count of all writes that reached S3 if there was a network failure. A response can get lost after the object is stored. In that case I need to reconcile the state before trying again.

The SQL driver rejects `Begin`, so there isn't a transaction I can wrap around these inserts. If the application needs an all-or-nothing update across a group of rows, I'd use a database that supports those transactions in the first place.

The implementation is in [write.go](https://github.com/kelindar/table/blob/0511dc57684efd13a4657d2320d531d9568fdea2/internal/sql/write.go#L71-L165). Here are the [test output and reproduction steps](evidence.txt).
