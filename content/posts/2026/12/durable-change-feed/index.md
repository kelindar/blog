---
title: A Small Durable Change Feed for a Database
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, SQLite, PostgreSQL]
comments: true
draft: true
cover:
  image: img/transaction.svg
excerpt: "How a database can help keep a search index up to date, even when the process building the index is restarted."
---

Imagine that our application stores a bunch of documents in a database and has a separate search index. Whenever we edit a document, we need to update the corresponding entry in the index.

The tempting solution is to save the document and then send a notification to the indexer. Unfortunately, the application might crash just after saving the document but before sending the notification. There is nothing wrong with the database, but our search index is now out of date.

We can make this a little easier to deal with if we keep a small log of document changes inside the database itself.

## Recording the notification with the write

When updating a document, the [SQLite and PostgreSQL drivers in Storage](https://github.com/kelindar/storage) write the document and append a change record within the same database transaction. If the transaction fails, neither operation is committed.

The change record is quite simple. It contains the resource's URN (its unique identity), an action such as create, update or delete, and the time of the change.

![The document and its change-log record are written in one transaction. Both are committed together, or both are rolled back.](img/transaction.svg)

The nice thing is that the indexer doesn't have to be online at the time we save the document. Later, it can query the change log to find out which entries need updating.

It doesn't need previous versions of the document either. Suppose I edit the title of a document five times before the indexer gets around to processing the changes. It can fetch the current document and update the index to reflect its latest state. If the document no longer exists, the indexer can remove the entry instead.

In other words, this is a notification that a resource needs looking at again, not a copy of what that resource looked like at every version.

## Remembering where we got to

An indexer needs to remember how much of the log it has already processed. Storage keeps a cursor in the database, identified by the name of the consumer and the resource kind. It advances the cursor after the callback successfully handles its batch.

For example, a consumer called `search-index` could process document changes like this:

```go
db.Changes(ctx, "search-index", "document", time.Time{},
    func(ctx context.Context, batch []storage.Change) error {
        for _, change := range batch {
            if err := refreshIndex(ctx, change.URN); err != nil {
                return err
            }
        }
        return nil
    })
```

Here, `refreshIndex` would fetch the current resource and update or remove the corresponding index entry. A zero time starts at the beginning of the retained history for a new consumer. Once a consumer's cursor exists, subsequent calls with the same name and kind resume from it rather than resetting the position.

Both drivers read at most 256 change records per batch. That means if an offline consumer has accumulated 1,000 matching records, it needs four batches to catch up, assuming no more changes arrive and there are no retries. When there's no work, the drivers wait about a second before polling again, so this isn't intended to be an instantaneous notification mechanism.

## What if the index update fails?

Imagine we get a batch of three changes. We update the index for the first two, but encounter an error on the third one.

We don't want to move the cursor past the third change, since we haven't processed it. In this case the change feed retries the whole batch of three after a short delay. The first two changes will be handled again.

![A batch of three changes fails on the third. The saved cursor stays in place, the same batch is retried, and only a successful callback advances the cursor.](img/retry.svg)

For updating an index this is usually fine. Replacing the same index entry with the current version of the resource twice should give us the same result as replacing it once.

This is often called at-least-once delivery. Even after the callback succeeds, the process could crash before saving the cursor. The next consumer run might get the batch again.

If the callback instead sent an email or charged a credit card, running the same operation twice would be a rather bigger problem. We'd need an appropriate idempotency mechanism, or a different design.

## A small example

I've included a [runnable example](example.go) that creates, edits and deletes a document while the consumer is offline. It then starts reading the change feed, deliberately fails on its first callback and allows the second one to succeed.

Once the cursor has been saved, it closes the SQLite database, opens it again and creates another document. The same consumer starts from its saved position.

| Consumer run | Changes delivered |
| --- | --- |
| Initial callback | create, update, delete |
| Retried callback | create, update, delete |
| After reopening the database | create |

Instead of losing the first three changes when the application restarted, or starting from the beginning every time, we remember the last successfully processed batch.

The example uses Storage v0.15.0 and its SQLite driver. There are no network calls or external message brokers involved. The [test notes](reproduction.txt) include the setup and describe how the example waits for the cursor to be saved before stopping.

## How much of a message broker is this?

I think it's a useful alternative when all we need to do is keep a derived view of a database up to date. We already have the database and can use the same transaction to record changes. For a small application, that can be quite a bit simpler than introducing a separate event system.

There are a few practical limitations. Storage's background sweeper, when started, removes change records older than seven days. An indexer that has been offline for longer might need to rebuild its index from the current documents. The cursor orders records by their timestamps with a sequence number to break ties. It isn't database transaction-log ordering; clock changes or late-committing transactions can put a newly visible change behind a saved cursor. A periodic reconciliation of the index is useful.

Each independently processed feed needs its own consumer name. The cursor isn't a mechanism for distributing work between several concurrent instances of the same indexer.

I'd use this as a way of waking up work that can safely be repeated or repaired. I wouldn't treat it as an immutable audit log, a persistent record of every version of an object, or a replacement for a proper message broker when we need stronger delivery and ordering guarantees.

