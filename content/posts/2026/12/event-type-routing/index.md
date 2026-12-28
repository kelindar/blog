---
title: "Routing Go Events by Type and Topic"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "How numeric event IDs and Go types work together in an in-process dispatcher."
tags: ["go", "events", "concurrency"]
categories: ["Go"]
cover:
  image: img/topics.svg
  alt: A shared event payload routed to two different topic IDs
---

Suppose we have two inventories, perhaps two warehouses. We receive price changes from both and would like each warehouse's cache to receive only its own changes.

We could make two different Go structs for what is essentially the same event. Or we could use the same struct and put the warehouse ID in it. In [kelindar/event](https://github.com/kelindar/event), it's possible to route the event using that ID.

## A single type or many topics?

The only method required by the dispatcher is `Type() uint32`. Normally this returns a constant for a given Go type. For instance, a stock change might return 1 and an order might return 2.

But the value can also depend on the contents of the event:

```go
type Change struct {
    Topic uint32
    Price int
}

func (c Change) Type() uint32 {
    return c.Topic
}
```

Now we have two distinct pieces of information. The Go type describes what information is carried in the event. The numeric ID determines where it goes.

There is a little detail here. The usual `Subscribe` function infers the event's ID by calling Type on the zero value of the Go type. For our Change struct, that would be zero. We want to tell the dispatcher which ID to listen to explicitly.

```go
cancel := event.SubscribeTo(bus, 10, func(c Change) {
    fmt.Println(c.Price)
})
defer cancel()

event.Publish(bus, Change{Topic: 10, Price: 11})
event.Publish(bus, Change{Topic: 20, Price: 21})
```

The callback is only interested in changes whose topic is 10. It doesn't need to receive the other events and filter them afterwards.

![Two changes with identical Go payload types are routed by numeric IDs 10 and 20 to different subscribers.](img/topics.svg)

## What arrives?

I tried this with a subscriber on each topic and published four changes. I also published one change before registering either subscriber, to check what would happen to it.

| Subscriber | Values received |
|---|---|
| Topic 10 | 11, 12 |
| Topic 20 | 21, 22 |

The change published before registration wasn't delivered later. There isn't any replay mechanism here. After removing the first subscriber and adding a new subscriber on topic 10, a subsequent change with value 13 went to the new one.

This is a fairly simple test, but it checks routing and subscription lifecycle rather than how many events we can deliver per second. The [complete example](example.go) waits for the handlers and checks the received values.

## Don't reuse an ID for a different Go type

What if we define another Go event type and give it the ID 10 as well?

Internally, the dispatcher keeps a sorted array of IDs and their subscriber groups. When we publish, it performs a binary search for the ID and casts the corresponding group to the expected generic type. For the ID 10, the group already expects Change.

Giving another Go type the same ID doesn't create a second group. It produces a panic because the types conflict. In v1.5.2 this also happens after the last subscriber for that ID has been removed: the dispatcher retains the original group.

I'd reserve a set of non-overlapping IDs for each type, or use a fixed set of constant IDs. Having a few separate routing IDs for the same payload can be handy, but I wouldn't create an event topic for every user of a large application. Each group creates a processing goroutine and remains registered until the dispatcher is closed.

The cancellation function returned by SubscribeTo removes a subscriber from future broadcasts. It doesn't wait for already queued callbacks to finish. If we need to know a handler has finished doing something, that's still a separate synchronization problem.

For something like two caches within the same service, though, this makes it quite easy to use one Go struct while only delivering the events to the modules that are interested in them.

The [example output](example-results.txt) was verified with the released v1.5.2.
