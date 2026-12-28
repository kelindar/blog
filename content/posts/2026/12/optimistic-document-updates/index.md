---
title: What If Two Requests Try to Update the Same Document?
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, SQLite, Concurrency]
comments: true
draft: true
cover:
  image: img/optimistic-write.svg
excerpt: "Two people see three books in stock and each tries to buy two. How an optimistic update catches the conflict, and when retrying the operation actually makes sense."
---

Suppose we have an online bookshop with three copies of a book left in stock and two customers each want to order two copies.

The obvious way to do this in Go is to retrieve the book, check whether there are enough copies, subtract two, and save the new value. What happens when two requests do this at almost the same time?

## The lost update

Both requests can fetch the same book while it has three copies left. Both check the quantity, calculate the new value of one, and write it back.

The database now says there is one copy left. We've also told two people that they've each bought two copies of a book we only had three of. Not ideal.

One way of avoiding this is to hold a lock while reading and updating the book. Another is to let both processes read it normally, but require that the **version we read is still the version in the database** when we write it back.

![Two requests read stock of three at version v1. A reserves two and commits stock of one at v2. B submits its old v1, is rejected, refetches one and can no longer reserve two.](img/optimistic-write.svg)

I use this second approach in [kelindar/storage](https://github.com/kelindar/storage), which stores typed Go resources in SQLite or PostgreSQL.

## The version is part of the update

Storage uses the resource's `UpdatedAt` field as an optimistic version. It isn't just a timestamp that gets shown somewhere in the UI. The SQLite driver includes that timestamp in the SQL predicate.

The essence of the update looks something like this (leaving out unrelated metadata and indexes):

```sql
UPDATE books
SET data = ?, updated_at = ?
WHERE tenant = ? AND namespace = ? AND id = ?
  AND updated_at = ?
```

If another process has changed the book since we read it, the version no longer matches, so the update affects zero rows. The driver returns `storage.ErrConflict` rather than quietly overwriting somebody else's changes. The actual code advances the version even if the wall clock hasn't moved forwards.

It is quite important that the comparison occurs as part of the SQL update itself. Checking the version in a separate read would simply introduce another window in which someone else can change the document.

## What does a retry mean?

There are basically two ways to deal with a conflict. If the user is editing a document, it might be better to show them the new version and let them decide which edits to keep.

For simpler operations like reserving stock, we can fetch the fresh value and run the same calculation again. Storage has a `Patch` helper which does this when an optimistic update conflicts.

```go
_, err := storage.Patch(ctx, db, urn, func(b *BookStock) error {
    if b.Available < 2 {
        return insufficient
    }
    b.Available -= 2
    return nil
})
```

Notice that we aren't just retrying a previously computed value of `1`. We're retrying the decision to reserve two books. A newer version may tell us that it's no longer possible.

## A small experiment

I reproduced this with an ephemeral SQLite database, an object that starts with three copies available, and two different snapshots of that object. Then I simulated a different kind of update: someone changed the book's title just before my reservation reached the database.

| Competing change | Reservation result | Copies left |
| --- | --- | ---: |
| Someone else reserves 2 copies first | Stale update conflicts; retry finds insufficient stock | 1 |
| Someone changes the book's title | Patch retries and reserves 2; new title preserved | 1 |

In the second case I deliberately forced one conflict and counted how many times the patch callback was invoked. It ran **twice**, but only one stock reservation was committed. The new title was also retained.

That's a useful property if you're changing different parts of a document. The version comparison catches a conflict even if it was an unrelated field that changed. Refetching and applying a small patch allows both changes to survive, provided the new state still satisfies the application's requirements.

You can find the [complete test](example_test.go) and [reproduction notes](results.txt) if you'd like to try the two interleavings yourself. This isn't a throughput benchmark; I was interested in the exact result of the updates.

## Where I'd be careful

The callback passed to `Patch` can run more than once (up to ten attempts in the current implementation). I wouldn't send a confirmation email, make a payment or publish a message from inside that callback. Otherwise the same external action could happen on a failed attempt and again on the successful one. If you need reliable external delivery, that deserves its own transactional design.

There's also a helper called `Overwrite` which refreshes your version before updating. That can be handy when you intentionally want a replacement, but it's quite different from refetching the document and reapplying just the change you intended.

Optimistic concurrency works particularly nicely when conflicting edits are uncommon. It doesn't turn a single-document update into a transaction spanning several objects, nor does it guarantee that somebody will eventually win after the retry limit. If we need to enforce an invariant across several rows, we'd need to design for that separately.

For this little bookshop example, though, it solves the problem rather neatly: the database can tell us that we made the decision using out-of-date information, and we can make it again with the right information.

