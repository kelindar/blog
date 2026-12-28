---
title: "Why a Deleted Row Shouldn't Come Back After a Late Update"
date: 2026-12-28T14:12:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, S3, Distributed Systems]
comments: true
draft: true
cover:
  image: img/tombstone.svg
excerpt: "Two replicas disagree about whether a product is still on sale. A tombstone lets us merge the price update without accidentally bringing a deleted row back."
---

In [kelindar/table](https://github.com/kelindar/table), different processes can have their own local copies of a table and exchange changes through S3. In an earlier post I showed how two people could edit different fields of the same book without overwriting each other.

There's a slightly less obvious case. What if one process deletes the book while another process, which hasn't seen that deletion yet, changes its price?

## What does it mean to delete a row?

Let's say there's a book called `Notebook` in the catalog, currently priced at 10.00. One person decides to take it off sale. Around the same time, somebody else applies a discount.

The first writer deletes the book. The second writer still sees the original book in its local copy and saves a price of 7.50.

If we represented the whole book as a single value and simply chose whichever version had the newest timestamp, a late price update could put the deleted book back in the catalog. This is probably not what the person who took it off sale intended.

The problem is that we've treated two quite different things as the same operation: changing a value in a row and deciding whether that row exists.

![Two processes start with a visible book priced at 10.00. A deletes it; B changes the price to 7.50. After merging, the row is hidden with a retained price of 7.50. An explicit restore makes it visible again.](img/tombstone.svg)

Instead, Table stores the row's existence separately from the individual field values. Deleting a row sets a tombstone, which records that it should no longer be visible. It does not erase its fields.

An ordinary edit to a previously visible row can change a field, but it doesn't change that row back to being visible. Each field has its own version, and existence has a version of its own.

## Trying both orders

I made two copies of a book's table against a local S3 mock and disabled their periodic refreshes for the experiment. Both copies started with the same book at 10.00. Then I applied the deletion and the discount in separate copies, without refreshing either in between.

```go
deleted := left.Delete(ctx, id)
_, discounted := right.Write(ctx, id, func(r *table.Row) error {
    return r.Set("price", 7.50)
})
```

Both changes were accepted locally and I flushed them to the shared bucket. After refreshing both copies, I checked whether the book was still visible. I also ran the same experiment with the discount uploaded first.

| Order of writes | Visible books on A | Visible books on B |
| --- | ---: | ---: |
| Delete, then discount | 0 | 0 |
| Discount, then delete | 0 | 0 |

In either case, the book had disappeared from both copies. The interesting part is the first row of the table. The later price update doesn't bring the book back, even though the process that wrote it had never seen the deletion.

Once a replica knows about the tombstone, trying to edit the deleted row using `Write` returns `table.ErrNotFound`; its edit callback isn't called.

The [complete Go test](example_test.go) reproduces both orderings with a local S3 mock. These aren't timings or an attempt to measure consistency delays; I was checking the result of replaying the same conflicting operations.

## Bringing the book back

Sometimes someone changes their mind and wants to put the book back on sale. Rather than treating an arbitrary edit as an instruction to recreate a row, Table has an explicit `Restore` operation.

```go
if err := left.Restore(ctx, id).Wait(); err != nil {
    return err
}
if err := right.Refresh(ctx); err != nil {
    return err
}
```

At this point, what's the price? The tombstone didn't wipe the row, and the discount was saved as a separate field mutation. After restoring the book and refreshing both copies, I got the following:

| | A | B |
| --- | ---: | ---: |
| Visible books | 1 | 1 |
| Price of `Notebook` | 7.50 | 7.50 |

This is the result in both experiments. Restoring the row brings back its retained field values, including the discount that was merged while the row was deleted.

The same version comparison used to resolve competing field values is used for competing changes to existence. This means an explicit restore is itself a mutation, rather than an instruction to discard the history of a row.

## When should we keep a tombstone?

A tombstone is useful in a system where other writers might still be holding old copies of the data. Simply dropping the information that a row was deleted can make it very hard to distinguish a genuinely new row from an old change that arrives late.

Of course, this is different from erasing someone's data. A deleted row in Table retains its fields so that it can be restored. If an application's requirements call for permanent removal, this operation alone isn't sufficient.

I'd also be a little careful about what a restore means in the application itself. If a product was taken off sale because its price was wrong, I might want the operator to check the price before making it visible again. The database makes the merge deterministic, but it doesn't know why the person deleted the row in the first place.

The [reproduction notes](results.txt) include the exact source revision and the test output.
