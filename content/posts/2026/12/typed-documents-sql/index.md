---
title: Why Store Go Structs as JSON in a SQL Database?
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, SQLite, PostgreSQL]
comments: true
draft: true
cover:
  image: img/typed-document.svg
excerpt: "The idea behind kelindar/storage: use Go structs for application objects, JSON for the changing part of the data, and SQL for identity, queries and consistency."
---

Let's say we're building a small system for managing projects. We have tickets, documents, comments and perhaps a few different types of configuration objects. Each has its own fields, but they also have quite a bit in common. They all belong to some organization or project, we create and edit them, and we sometimes need to find out when they were last updated.

The traditional way of doing this is to create a database table for every type, with a column for every field. There's nothing wrong with that. It works particularly well if we know what queries we need to run and the data doesn't change shape too often.

But there's another way of looking at these objects. What if we drew a line between the information that's common to almost everything in the application and the information that only belongs to that particular type?

That's the idea behind [kelindar/storage](https://github.com/kelindar/storage).

## Objects in Go, documents on disk

A ticket in our application might look like this:

```go
type Ticket struct {
    storage.Meta `kind:"ticket" json:",inline"`
    Title        string  `json:"title"`
    Details      Details `json:"details"`
}
```

Embedding `Meta` gives the ticket an identity, lifecycle state and timestamps. We register the type and the Storage driver creates a table for that kind of object.

The interesting part is the table's shape. Instead of making a SQL column for the ticket title, priority or every other field we might add, we store the ticket itself as a JSON document. The same table has ordinary relational columns for the parts that we use across different kinds of resources.

![A Ticket Go struct becomes a row in the ticket table. Shared metadata lives in SQL columns and the document holds the typed ticket payload.](img/typed-document.svg)

The shared columns include the tenant, namespace, ID, state, actors and timestamps. There's also an optional value supplied by the object's `Index() string` method. This gives us some useful things to query without teaching the driver about tickets, documents or whatever else we're building.

If I want to add a display color to a ticket, it doesn't normally require adding a new SQL column. I add the field to the Go struct and it can be included in the JSON we store. Old documents simply won't have that field.

Of course, that doesn't mean we've got rid of schema migrations. Renaming a JSON field might require migrating existing documents. Adding a mandatory field still means deciding what value to use for older records. Also, Go's ordinary JSON decoding ignores fields it doesn't know about, so rolling out a new document shape while older writers are running needs some care.

## How do we query the documents?

Storing JSON is nice, but it would be rather inconvenient if we had to load every document into Go just to find the tickets for one customer.

Both SQLite and PostgreSQL support querying the contents of a JSON document. We can use ordinary SQL for the common metadata and extract particular fields from the JSON when we need them. For example, if we want the high-priority tickets in Acme's `default` namespace, we can express that as one query:

```go
q := storage.Query{
    Tenant:     "acme",
    Namespaces: []string{"default"},
    Filters: map[string][]string{
        "details.priority": {"high"},
    },
    SortBy: []string{"title"},
}
rows, err := storage.Search[*Ticket](ctx, db, q)
```

Underneath, the drivers translate the query into their own SQL dialect. The SQLite driver uses `json_extract` to look inside the document, whereas PostgreSQL uses its own JSON path extraction operators.

Let's say we insert six tickets spread across two customers and two namespaces. Four belong to Acme, three of those belong to the default namespace, and two of those are high priority.

![The six documents are narrowed to four by tenant, then three by namespace and two by the nested priority field.](img/query-filter.svg)

The [complete example](example.go) runs against an in-memory SQLite database with Storage v0.15.0. It runs count queries at each step and retrieves the two matching tickets, sorted by title.

| Filter | Matching tickets |
| --- | ---: |
| All | 6 |
| Acme | 4 |
| Acme / default | 3 |
| Acme / default / high priority | 2 |

The application receives Go tickets, not untyped maps of JSON values. The filtering happens in the database, so we only receive the two matching documents in the result. That's different from saying that the database only read two rows. The drivers create indexes on common fields, such as tenant and namespace, but arbitrary JSON paths don't automatically get indexes. If a particular field becomes important for query performance, it's worth looking at the actual query plan.

Also, tenant and namespace are explicit scoping fields rather than an authorization system. The application still has to decide which ones a user is allowed to access.

## A common contract

The SQLite and PostgreSQL drivers implement the same `storage.Storage` interface. Above that, a handful of generic functions wrap the lower-level operations to return the concrete type of resource we're working with.

In a test, we can create the registry and use an in-memory SQLite database. In a service using PostgreSQL, we can supply a PostgreSQL driver instead. That doesn't mean the engines are interchangeable in every respect. For example, full-text search on SQLite can use an FTS5 index, whereas PostgreSQL's Storage driver implements substring matching. And SQLite has different concurrency characteristics from PostgreSQL. The interface is useful precisely because it captures a set of operations that we expect both drivers to support, rather than trying to hide every difference between them.

Another decision here is to make the operations explicit. If I change a field on a Go struct, nothing automatically saves it to the database. There's no session watching which objects I've modified. When I call `Update`, the driver checks the document version I previously read. If someone else has updated it in the meantime, I get a conflict instead of silently overwriting their change.

The example also fetches two copies of the same ticket and saves the first edit. The second copy's update fails with a version conflict. For operations which can safely be repeated, Storage has a `Patch` function that fetches a fresh copy, applies the requested change, and retries if there's a conflict. That callback needs to be free of side effects, since it might run more than once.

The contract covers quite a bit beyond fetching and saving documents. Resources can declare relationships, have an expiration time or a lifecycle state machine, or have their changes consumed from a durable change log. These are all things that are quite awkward to build separately for each type of resource. They work here because the different types share a common vocabulary for identity and mutations.

## Where would I draw the line?

For application objects that we tend to read and write as a whole, such as documents or configurations, I think this is a fairly nice compromise. The shape of an individual object is primarily defined in Go. The database knows just enough about it to support useful queries, concurrency control and the common bookkeeping.

I wouldn't use the same approach for every kind of data. If we're building a financial ledger, running complicated joins across dozens of tables, or doing aggregations over millions of line items, it's probably better to model that part explicitly in SQL. Updating a Storage object also writes the JSON document, rather than letting us update one particular column in place.

The underlying database isn't going away. In fact, one of the things I find interesting about this approach is how little of a database we need to reinvent. We can keep the bits SQL databases are good at, and make the object model slightly less painful to deal with in Go.

