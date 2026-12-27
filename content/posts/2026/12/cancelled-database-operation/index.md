---
title: A Cancelled Database Operation Can Still Succeed
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, SQLite, PostgreSQL, Concurrency]
comments: true
draft: true
cover:
  image: img/lost-result.svg
excerpt: "A rather subtle failure when acquiring a database-backed lease, and why a cancelled context doesn't tell us whether a write happened."
---

Imagine we have a couple of instances of the same Go application, each running a scheduler. Every five minutes we want to rebuild a catalog, but we only want one instance to do the work at a time.

If both instances already use the same database, we could create a table for named locks. An instance tries to obtain the lock before starting its work and releases it afterwards. Add an expiration time to the lock so that another instance can take over if the first one crashes.

This is essentially how the advisory leases in [kelindar/storage](https://github.com/kelindar/storage) work, in both the SQLite and PostgreSQL drivers. There's a relatively subtle problem here, though. What happens if acquiring the lock returns an error?

## Did we get the lock or not?

A lease is represented by a row with a name, an owner and an expiration time. When acquiring it, we generate a new random owner token and try to insert a row, or replace the existing row if it has already expired.

The default lease lasts a minute and the holder renews it about every 20 seconds. If it stops renewing the lease, someone else can eventually acquire it.

Now imagine that the database successfully inserts our row but, before we receive the result, the context gets cancelled. The acquisition function returns an error and we conclude we didn't get the lock.

![A writes a lease successfully, but its caller receives a cancellation error before receiving the result. The next caller finds the lease still held.](img/lost-result.svg)

The database, however, thinks we've got it. We're not going to run the task and there's no renewal or release goroutine, since acquiring the lease failed. Another instance that wants to run the task might be waiting for almost a minute for no good reason.

This is a general problem with database operations. A cancellation or a lost connection isn't proof that a transaction didn't commit. The client may have stopped waiting after the work has already happened.

## Can we just delete the row?

Since we know the name of the lock, we could simply delete it if something goes wrong. Unfortunately, there's another subtlety. If we had been waiting for a lock already owned by someone else, deleting it by name would remove *their* lock.

Even if we really did own it at some point, our lease might have expired. Another process could already have taken over with a different token.

![Cleaning up by name alone deletes the current lease even if its owner is B. Including the owner token means an old attempt by A cannot delete B's lease.](img/owner-check.svg)

That's where the owner token comes in. We can attempt to delete the row that belongs to this particular acquisition attempt, even if we aren't sure we acquired it.

There's one more thing to consider. The original context is cancelled, so we can't use it to do the cleanup. Instead, the drivers create a short-lived context for this operation. The important part of the cleanup looks like this:

```go
ctx, cancel := context.WithTimeout(
    context.Background(), 5*time.Second)
defer cancel()

db.ExecContext(ctx, `DELETE FROM locks
    WHERE name = ? AND owner = ?`, name, owner)
```

If there's no row for the name and owner pair, this doesn't delete anything. If the acquisition succeeded and the row still belongs to us, it releases the lease.

We still return the original acquisition error to the caller. The cleanup is a best-effort operation with a five-second timeout; if the database isn't available, we're back to waiting for expiry.

## Reproducing the problem

Timing bugs can be quite annoying to test. Randomly cancelling requests around the time the database commits might reproduce the issue, but it also might not.

In [the regression tests for this change](https://github.com/kelindar/storage/pull/14), the SQL driver is wrapped so that it actually executes the acquisition, then deliberately throws away the successful result and reports a cancellation error. We can now reproduce the problem without depending on how quickly the Go scheduler switches goroutines.

In the SQLite test, the first caller's lease lasts 60 seconds. The next caller gets only one second to acquire the same key.

| | Previous implementation | With owner cleanup |
| --- | --- | --- |
| Interrupted acquisition | Returns cancellation | Returns cancellation |
| Next caller, one-second deadline | Times out | Acquires lease |

The pull request reports that the deterministic regression failed against the old driver and passed with the fix, for both SQLite and PostgreSQL. It also reports that an earlier SQLite stress probe left 38 orphaned leases, while four runs with the fix left zero across 20,513 cancelled acquisitions. These are results from the original investigation, rather than a claim about the probability of this happening in a production system. The SQLite regression also passed when rerun with the v0.15.0 driver. The PostgreSQL result is from the original pull request.

There's also a small [runnable example](example.go) to play with. It uses a test SQLite database and deliberately inserts a lease before cancelling the context. We try cleaning up the row with the cancelled context, then with a new context. After another caller obtains the lease through Storage's public API, we attempt the cleanup again using the old owner token.

Deleting the row with the fresh context affects one row. Repeating the cleanup with the old token, after the next caller has acquired the lease, affects zero rows. The [reproduction notes](test-notes.txt) include the commands for the original driver regression tests as well.

## A lease is still a lease

This doesn't mean that the scheduler can now run a task exactly once. If its database connection dies or the process stops for long enough, it can lose its lease while in the middle of doing something. That's why the Storage API returns a context representing the lease as well as a release function. Code doing the work should notice if that context is cancelled.

Nor is a random owner token the same as a fencing token, which can be used by the resource being updated to reject writes from an older holder. If that's the guarantee we need, we have to design for it separately.

The rather nice thing about this particular fix is that we don't need to find out exactly what happened to the original SQL statement. We can safely clean up either way, provided that we're specific enough about which attempt we're cleaning up.

