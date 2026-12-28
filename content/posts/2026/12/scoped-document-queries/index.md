---
title: "When an Empty Selection Must Return Nothing"
date: 2026-12-28T20:59:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, Storage]
description: "Combining whole namespaces and individual document grants with the rest of a query, without losing the meaning of nil."
comments: true
draft: true
cover:
  image: img/query-selection.svg
---

Imagine we have a small document store. Some documents belong to my team, and I can see everything in that namespace. Other documents are shared with me individually. When I search for open documents, I'd like to see the open ones I can access.

We can fetch the documents from the database and then filter them in Go. The problem comes when we want to return a page of 20 documents, or just count how many matching documents there are. If the database applies the limit before we apply the access filter, there might be a lot fewer than 20 documents on that page.

I'd rather express the selection in the same query.

## Combining the sets

Let's say my team owns A and B, and someone in another team shares document C with me. D is in the same namespace as C, but it isn't shared with me. There's also E, in a namespace I don't have access to.

![Documents A and B are accessible because the whole team namespace is selected. C is selected individually in shared. Open documents A and C remain after applying the status filter; D, E, F are excluded by namespace, ID or tenant.](img/query-selection.svg)

In [kelindar/storage](https://github.com/kelindar/storage) the query can express this as a map. The keys are namespaces and the values are lists of IDs. A nil list selects the whole namespace.

```go
query := storage.Query{
    Tenant: "acme",
    Selection: map[string][]string{
        "team": nil,
        "shared": {sharedID},
    },
    Filters: map[string][]string{"status": {"open"}},
}
```

Conceptually, the database runs something like this:

```sql
WHERE tenant = ?
  AND (namespace = 'team'
       OR (namespace = 'shared' AND id = ?))
  AND status = 'open'
```

I've simplified the last line. Storage actually compares the field inside the JSON document, and passes values to SQL as parameters. The point is where the parentheses go. The two grants are alternatives, while the tenant and status must match in both cases.

Simply selecting the namespaces `team` and `shared` would also select D. A list of IDs by itself isn't quite right either, because we don't want to enumerate all of the documents in the team namespace just to select it.

## Nil isn't an empty map

This is a case where the distinction matters quite a bit.

| Value of Selection | Meaning |
| --- | --- |
| nil | No additional selection restriction |
| Empty map | Select no documents |
| {"team": nil} | Select all documents in team |
| {"team": []} | Select no documents in team |

The distinction lets us use the same query type for a normal unrestricted search and for a search where the caller has no matching grants. If we're constructing the latter, I think it's worth starting with an allocated empty map rather than a nil map.

The tenant matters independently. The selection itself doesn't check identities or permissions. In an application I'd build the tenant and selection from authenticated context and trusted access data, then apply the request's permitted search filters. I wouldn't let the request overwrite either the selection or the tenant.

## A tiny experiment

I put six documents into an in-memory SQLite database. The other tenant has an open document F in its own team namespace.

| Document | Tenant | Namespace | Status |
| --- | --- | --- | --- |
| A | acme | team | open |
| B | acme | team | closed |
| C | acme | shared | open |
| D | acme | shared | open |
| E | acme | other | open |
| F | other | team | open |

With a grant to the whole team namespace and to C individually in shared, I get the following results.

| Query | Count | Documents |
| --- | ---: | --- |
| Tenant only, nil selection | 5 | A, B, C, D, E |
| Tenant and empty selection | 0 | None |
| Tenant and grants | 3 | A, B, C |
| Tenant, both namespaces, open | 3 | A, C, D |
| Tenant, grants, open | 2 | A, C |
| Grants and open, without tenant | 3 | A, C, F |

I also asked for the second page, one row per page, sorted by document name. With all three restrictions applied it returns C.

These are actual query and count results from the [Go test](example_test.go), not estimates. I tested SQLite here. The PostgreSQL driver constructs the same kind of SQL condition, but this experiment doesn't run a PostgreSQL server.

Storage is expressing a selection over documents, not deciding who's allowed to see them. Once the application has made that decision, the useful part is being able to combine the resulting set with normal database filters before counting, sorting and limiting.

[Reproduce the example](reproduce.txt) · [SQLite query implementation](https://github.com/kelindar/storage/blob/c58b81f46e5196522ab8278a38c17dec8f476a24/driver/sqlite/storage.go#L185-L261) · [Query definition](https://github.com/kelindar/storage/blob/c58b81f46e5196522ab8278a38c17dec8f476a24/types.go#L191-L211)
