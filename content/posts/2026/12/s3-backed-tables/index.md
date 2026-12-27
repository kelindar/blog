---
title: Building an In-Memory Database Backed by S3
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, S3, Distributed Systems]
comments: true
draft: true
cover:
  image: img/local-reads.svg
excerpt: "What if we kept a database in memory and used S3 to share changes between processes? A look at local reads, merging edits and the difference between a visible write and a durable one."
---

A few years ago, I wrote about [building a columnar, in-memory store in Go](/posts/2021/06/building-column/). There's a somewhat different problem I've been exploring with [kelindar/table](https://github.com/kelindar/table). Can we keep the data in memory, but have multiple processes access and update it without running a separate database server?

One obvious candidate for storing the data is S3. It's a fairly simple storage interface, but unfortunately doing an HTTP request every time you want to read a row isn't a particularly nice way of building a database.

So, what if we use S3 for persistence and keep the querying part of the database in the application itself?

## Keeping queries local

Imagine we have a small catalog of books that two Go services need to query. Each service holds its own copy of the table in memory. When we change a price, the service updates its local copy and uploads the change to S3. The other service periodically fetches changes it hasn't seen yet.

![Two Go processes query their local copies in memory. They exchange batches of changes via S3, rather than sending queries over the network.](img/local-reads.svg)

This is quite different from accessing an S3 object whenever we need a piece of data. A query against an already loaded table doesn't involve S3 at all. That's nice if you have a dataset that fits in memory and gets queried much more frequently than it changes.

Of course, the catch is that the two copies won't always contain exactly the same data. If I change a price in one process, the other process might still see the old price until it refreshes.

## Merging two updates

Now, let's say both processes hold the same book, with a title and a price. One updates the title while the other changes the price. If we simply stored the whole row as a JSON file in S3, the second upload could overwrite the first one, even though they changed completely unrelated fields.

Table records changes at the field level. Each changed field has a timestamp, and merging two versions of a row essentially means picking the most recent value for each field. If two processes edit the *same* field, the later timestamp wins. The writer ID resolves ties.

![Starting with the same book, process A changes its title and process B changes its price. Once both changes have been exchanged, both copies contain the new title and the new price.](img/merge-edits.svg)

Let's try it out. The example below opens two independent stores against the same S3 prefix (an existing bucket and a fresh prefix for this experiment). It uses [Table v0.3.0](https://github.com/kelindar/table/tree/v0.3.0), which requires Go 1.27 or later.

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    "github.com/kelindar/table"
)

func check(err error) {
    if err != nil {
        log.Fatal(err)
    }
}

func main() {
    if len(os.Args) != 2 {
        log.Fatal("usage: go run . s3://bucket/prefix")
    }
    ctx := context.Background()
    uri := os.Args[1] // supply s3://my-bucket/a-fresh-prefix

    a, err := table.New(uri)
    check(err)
    defer a.Close(ctx)
    b, err := table.New(uri)
    check(err)
    defer b.Close(ctx)

    schema := table.Schema{"title": "TEXT", "price": "REAL >= 0"}
    left, err := a.Open(ctx, "books", schema)
    check(err)
    book, receipt := left.Insert(ctx, func(r *table.Row) error {
        if err := r.Set("title", "Time Machine"); err != nil {
            return err
        }
        return r.Set("price", 10.0)
    })
    check(receipt.Wait())

    right, err := b.Open(ctx, "books", nil)
    check(err)
    check(right.Refresh(ctx))

    _, title := left.Write(ctx, book.ID(), func(r *table.Row) error {
        return r.Set("title", "The Time Machine")
    })
    _, price := right.Write(ctx, book.ID(), func(r *table.Row) error {
        return r.Set("price", 7.50)
    })

    check(title.Wait())
    check(price.Wait())
    check(left.Refresh(ctx))
    check(right.Refresh(ctx))

    for _, books := range []*table.Table{left, right} {
        row, err := books.Read(ctx, book.ID())
        check(err)
        name, _ := row.Get[string]("title")
        cost, _ := row.Get[float64]("price")
        fmt.Printf("%s: %.2f\n", name, cost)
    }
}
```

To run it, save the code as `main.go`, configure S3 credentials in your environment, and substitute a real bucket and unused prefix:

```sh
go mod init example
go get github.com/kelindar/table@v0.3.0
go run . s3://my-bucket/table-example
```

Both copies should print `The Time Machine: 7.50`. The interesting bit is that neither process had to ask the other one for permission to change the book.

This isn't quite the same as a transaction, though. Suppose instead you're selling the last copy of the book. Both processes might see `stock = 1` and independently sell it. Merging their changes doesn't somehow make one of those sales disappear. For that sort of thing I'd rather use a database that gives me the right transactional guarantees.

## When is a write actually saved?

There's another subtlety in the example. When calling `Write`, the change is immediately visible locally, but might not have been uploaded to S3 yet. The receipt returned by the call lets us wait until the upload succeeds.

![A write is immediately visible in the writer's memory, becomes durable when S3 acknowledges the upload, and is visible on another process after it refreshes.](img/write-visibility.svg)

By default, there's a small delay of 100ms before uploading a batch of writes. There's also an optional local write-ahead log (WAL) if we need to replay accepted but not yet uploaded writes after a process crashes. These are two different guarantees, so it's important to know which one we actually need.

Since we're working with immutable uploaded segments, we can periodically compact them into checkpoints instead of replaying the entire history every time a process starts. We can also pin a version of a table and open it later. That's particularly handy when we want to run something against exactly the same dataset multiple times. I'll leave versioning for another post.

## A few measurements

To get a feel for the difference between reading locally and persisting changes, I ran a small [benchmark](bench_test.go) with 1,000 rows (a name and a score), Table v0.3.0 and an in-process mock S3 server. The fixture is loaded before timing starts. Go 1.27.5, Linux amd64, a shared AMD EPYC 7763 host, `GOMAXPROCS=1`, default 100ms upload batching, and background polling effectively disabled (one-hour interval).

| Operation | Median time | Range across 3 runs |
| --- | ---: | ---: |
| Read one row from RAM | 244 ns | 231–249 ns |
| Scan all 1,000 rows | 43.5 µs | 30.8–86.5 µs |
| Change one field, wait for durable receipt | 116 ms | 101–128 ms |
| Change a field, wait, refresh a second copy and read it | 104 ms | 103–119 ms |

The first two are Go benchmark means over 500ms runs; the last two use ten iterations per run, with the median across three runs shown. The timing ranges overlap for the two writes, so I wouldn't conclude that refreshing is somehow cheaper. The mock server lives in the same process and the default batching delay dominates this particular test. Real object-storage network latency, retries and queueing can add more time.

The request counters are arguably the more interesting result. In a separate run, 1,000 warm point reads produced **zero S3 GET, LIST or PUT calls**. One durable field update produced one PUT. One refresh on the other copy produced two GETs and one LIST. These are calls observed at the store's S3 client, not a cloud billing trace.

The [raw results](benchmark-results.txt) and [benchmark code](bench_test.go) are available. To reproduce, save the code as `bench_test.go` in an empty directory and run:

```sh
go mod init example/table-bench
go get github.com/kelindar/table@v0.3.0
GOMAXPROCS=1 go test -run '^TestRequestCounts

I think this makes sense for relatively small datasets which are read frequently, updated independently by different services, and where a bit of staleness isn't a problem. Think reference data, catalogs, configuration, or datasets for evaluating machine learning models.

I wouldn't use it for a bank balance, or for data that's too big to fit in the application's memory. There's a cost to duplicating a dataset on every process, and the S3 requests for syncing and compaction aren't free either. Also, the on-disk format is still experimental, so check the migration notes when upgrading.

What I find particularly interesting is that you can get quite a lot of database functionality by separating persistence from querying, without having to build a database server in the first place. The trick is being honest about the guarantees you're giving up.

The code is available at [github.com/kelindar/table](https://github.com/kelindar/table).
 -v
GOMAXPROCS=1 go test -run '^

I think this makes sense for relatively small datasets which are read frequently, updated independently by different services, and where a bit of staleness isn't a problem. Think reference data, catalogs, configuration, or datasets for evaluating machine learning models.

I wouldn't use it for a bank balance, or for data that's too big to fit in the application's memory. There's a cost to duplicating a dataset on every process, and the S3 requests for syncing and compaction aren't free either. Also, the on-disk format is still experimental, so check the migration notes when upgrading.

What I find particularly interesting is that you can get quite a lot of database functionality by separating persistence from querying, without having to build a database server in the first place. The trick is being honest about the guarantees you're giving up.

The code is available at [github.com/kelindar/table](https://github.com/kelindar/table).
 \
  -bench '^BenchmarkTable/(Read|Scan1000)

I think this makes sense for relatively small datasets which are read frequently, updated independently by different services, and where a bit of staleness isn't a problem. Think reference data, catalogs, configuration, or datasets for evaluating machine learning models.

I wouldn't use it for a bank balance, or for data that's too big to fit in the application's memory. There's a cost to duplicating a dataset on every process, and the S3 requests for syncing and compaction aren't free either. Also, the on-disk format is still experimental, so check the migration notes when upgrading.

What I find particularly interesting is that you can get quite a lot of database functionality by separating persistence from querying, without having to build a database server in the first place. The trick is being honest about the guarantees you're giving up.

The code is available at [github.com/kelindar/table](https://github.com/kelindar/table).
 \
  -benchmem -benchtime=500ms -count=3
GOMAXPROCS=1 go test -run '^

I think this makes sense for relatively small datasets which are read frequently, updated independently by different services, and where a bit of staleness isn't a problem. Think reference data, catalogs, configuration, or datasets for evaluating machine learning models.

I wouldn't use it for a bank balance, or for data that's too big to fit in the application's memory. There's a cost to duplicating a dataset on every process, and the S3 requests for syncing and compaction aren't free either. Also, the on-disk format is still experimental, so check the migration notes when upgrading.

What I find particularly interesting is that you can get quite a lot of database functionality by separating persistence from querying, without having to build a database server in the first place. The trick is being honest about the guarantees you're giving up.

The code is available at [github.com/kelindar/table](https://github.com/kelindar/table).
 \
  -bench '^BenchmarkTable/(DurableWrite|WriterToReader)

I think this makes sense for relatively small datasets which are read frequently, updated independently by different services, and where a bit of staleness isn't a problem. Think reference data, catalogs, configuration, or datasets for evaluating machine learning models.

I wouldn't use it for a bank balance, or for data that's too big to fit in the application's memory. There's a cost to duplicating a dataset on every process, and the S3 requests for syncing and compaction aren't free either. Also, the on-disk format is still experimental, so check the migration notes when upgrading.

What I find particularly interesting is that you can get quite a lot of database functionality by separating persistence from querying, without having to build a database server in the first place. The trick is being honest about the guarantees you're giving up.

The code is available at [github.com/kelindar/table](https://github.com/kelindar/table).
 \
  -benchmem -benchtime=10x -count=3
```

This gets at the trade-off rather nicely. A read in memory and a durable write are completely different operations. If I have a workload with lots of reads for every write, the absence of network requests on the read path matters quite a lot. But those local read timings don't tell us anything about the time it takes to durably save an update in a remote bucket.

## When would I use this?

I think this makes sense for relatively small datasets which are read frequently, updated independently by different services, and where a bit of staleness isn't a problem. Think reference data, catalogs, configuration, or datasets for evaluating machine learning models.

I wouldn't use it for a bank balance, or for data that's too big to fit in the application's memory. There's a cost to duplicating a dataset on every process, and the S3 requests for syncing and compaction aren't free either. Also, the on-disk format is still experimental, so check the migration notes when upgrading.

What I find particularly interesting is that you can get quite a lot of database functionality by separating persistence from querying, without having to build a database server in the first place. The trick is being honest about the guarantees you're giving up.

The code is available at [github.com/kelindar/table](https://github.com/kelindar/table).
