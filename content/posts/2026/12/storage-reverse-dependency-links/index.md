---
title: "Finding Which Documents Depend on Another Document"
date: 2026-12-28T15:30:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, JSON, Indexing]
comments: true
draft: true
cover:
  image: img/reverse-links.svg
excerpt: "A little experiment with storing a reverse dependency index alongside JSON documents, including what happens when an invalid reference causes an update to roll back."
---

Suppose we're building an application where people can create reports from datasets. A report contains a reference to the dataset it's using, and a dataset can be referenced from quite a few different reports.

Reading a report and figuring out which dataset it uses is pretty straightforward. The inverse problem is slightly more interesting. If somebody wants to remove a dataset, how do we figure out which reports depend on it?

Let's say we are storing the reports as JSON documents in a SQL database. We might be able to query a JSON field, but then we'd have to know all the different kinds of documents that can refer to a dataset, and all the fields where those references could be found.

## A reverse index

One approach I use in [kelindar/storage](https://github.com/kelindar/storage) is to explicitly mark references in the document type. Here's a simplified report definition:

```go
type Report struct {
    storage.Meta `kind:"report" json:",inline"`
    Dataset storage.URN `json:"dataset" link:"dataset"`
}
```

The `link:"dataset"` tag tells Storage to treat that field as a reference to a dataset. A URN identifies the resource, including its tenant, namespace, kind and ID.

When the report is saved, the driver extracts the references and puts them in a separate links table. The entry includes where the reference came from, the target and the path of the field in the original document. It's rather like an inverted index: instead of looking through every source document, we can look up the target and get the incoming links.

```go
refs, err := db.Links(ctx, dataset.URN())
if err != nil {
    return err
}
for _, ref := range refs {
    fmt.Println(ref.Source, ref.Path)
}
```

![The report initially points to January and January's reverse-index lookup finds the report. After the report switches to February, January has no incoming link and February has one. A rejected cross-tenant edit leaves that state unchanged.](img/reverse-links.svg)

The library also supports explicitly declaring links with a method. Not every arbitrary string in a document has to be interpreted as a reference, which I find quite useful.

## What happens if a reference changes?

There is a slightly awkward problem when we maintain derived data separately from the data it represents. Suppose a report switches to a different dataset. We need to write the new JSON, remove the old link and insert a new one. If any of those operations fails halfway through, we could end up with an index that disagrees with our reports.

Since both are in SQL, the SQLite driver does the document update and the replacement of outgoing links in the same transaction. It clears the report's previous outgoing links and inserts whatever the new document declares.

I tried this with a report initially pointing to a January dataset. I switched it to February and then attempted to switch it to a dataset belonging to another tenant, which is rejected by the driver's link validation.

| Operation | January incoming links | February incoming links | Other tenant links |
| --- | ---: | ---: | ---: |
| Create report | 1 | 0 | 0 |
| Switch to February | 0 | 1 | 0 |
| Attempt invalid switch | 0 | 1 | 0 |

After the failed edit I fetched the report again and checked that it still referred to February. The reverse index still agreed with the document. The driver executes the document's SQL update before replacing the links, so this test is particularly useful: it shows that a later link validation failure rolls back the earlier changes too.

The [complete Go test](example_test.go) uses an ephemeral SQLite database. The [raw results and commands](results.txt) show exactly what was verified.

## What does a link guarantee?

I wouldn't mistake this for a general foreign key system. The driver validates link metadata, including the tenant boundary, but doesn't check that every target exists when the document is saved. An incoming link is a useful indication that a resource is referenced; it isn't itself a guarantee that one can safely delete a resource after checking its links. Another report might start referring to it in the meantime.

There is also a distinction between ordinary dependencies and ownership links. The latter can be useful for reasoning about resources that belong to something else, though this doesn't mean deleting a target automatically deletes every document referring to it. The application still has to decide what deletion should mean.

The nice thing about the reverse index is that we don't need a completely separate graph database just to answer “who uses this?” The source documents remain the primary data, and we maintain a small, queryable representation of their references alongside them.
