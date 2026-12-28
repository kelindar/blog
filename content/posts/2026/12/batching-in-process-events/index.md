---
title: Batching Events Inside a Go Process
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Concurrency, Performance]
comments: true
draft: true
cover:
  image: img/batch.svg
excerpt: "A look at why a small delay can help when dispatching lots of events in Go, and what happens when one subscriber can't keep up."
---

Let's say we have a small inventory service. Whenever the stock of an item changes, we need to invalidate a cache, update some metrics and perhaps notify another part of the application.

We could just call three functions and be done with it. The trouble is that the part of the code responsible for updating stock now needs to know who is interested in those changes. I like using events for this sort of thing, especially if all the code already runs in the same Go process.

## One event, several consumers

A Go channel is often the first thing I'd reach for. When two goroutines receive from the same channel, though, each value goes to one of them. Both our cache and metrics need to see the event.

In [kelindar/event](https://github.com/kelindar/event), each subscriber has its own queue. Publishing an event adds it to every queue for that event type. Assuming we already have a dispatcher and an event type called `StockChanged`, we can do something like this:

```go
defer event.Subscribe(bus, func(e StockChanged) {
    fmt.Println("invalidate", e.SKU)
    done.Done()
})()
defer event.Subscribe(bus, func(e StockChanged) {
    fmt.Println("record", e.SKU)
    done.Done()
})()
event.Publish(bus, StockChanged{SKU: 42})
```

Here `done` is a wait group initialized for two callbacks. In the [complete example](example.go) we wait for both to finish before exiting. They may print in either order.

So far, there's nothing particularly clever about this. We could also create two buffered channels and send the event to both. The interesting bit is how we get the values from the queues to the subscribers.

## A small delay

Instead of notifying sleeping subscribers every time an event is published, the dispatcher wakes them periodically. By default, this happens every 500 microseconds (half a millisecond).

Each subscriber has two slices, one for newly arrived work and another for the events it's processing. When it wakes up, it swaps the slices under a lock, then releases the lock before invoking the callbacks. While the subscriber is working on the first batch, we can already publish the next one.

![The publisher fills a subscriber's incoming slice. The subscriber swaps it with an empty slice, then processes the batch without holding the lock.](img/batch.svg)

Let's say we're publishing 500,000 events per second at a steady rate. In half a millisecond, about 250 events arrive. A sleeping subscriber can pick them up together instead of getting a separate notification for each one.

Of course, a ticker adds some latency if the subscriber is idle. A single event might sit in the queue until the next tick. A subscriber that's already working can find more events without waiting for another tick. Half a millisecond is the configured interval, not a guarantee about when a callback runs.

## What can we actually measure?

The [benchmark in the event repository](https://github.com/kelindar/event/blob/615f1cc28713af378fabdee81df9f055bc843265/bench/main.go) publishes small events containing a single integer and has each callback increment a counter. The README reports the following results on an Intel i7-13700K, with one event type:

| Subscribers | Total callbacks per second |
| ---: | ---: |
| 1 | 25.9 million |
| 10 | 77.1 million |

Notice that the second number counts callbacks across all ten subscribers. Each publication means ten callbacks in this case, so it doesn't mean 77 million separate events were published each second.

More importantly, this is a throughput benchmark with very little work in the callback. It doesn't measure how long an individual event sits in the queue before a subscriber sees it. The original benchmark also compares against channels with a buffer of one. I'd be careful about drawing a general conclusion about channels from that comparison. The [measurement details](benchmark-notes.txt) explain what was timed and how to repeat it.

## What happens when a subscriber gets slow?

Suppose one callback is doing some expensive work and another just increments a counter. Each has its own queue, so the fast one doesn't need to wait for the slow callback to return.

There is a limit, though. If we publish 2,000 events per second and the slow subscriber consumes 500 of them, we're accumulating 1,500 events per second. After 10 seconds there would be 15,000 unfinished events if nothing throttles the publisher.

![Over ten seconds, 20,000 events arrive and 5,000 are processed. 15,000 events are left unfinished.](img/backlog.svg)

Event puts a limit of 50,000 items on each incoming queue. If a queue reaches this limit, publishing that event type waits for room. This is deliberate. Otherwise a slow subscriber could keep allocating memory until we run out of it.

For an eight-byte event, 50,000 values occupy about 391 KiB in the slice. That's just the incoming payload; there's also the batch currently being processed, unused slice capacity and any memory referenced by the events. It's not a total memory limit.

If you're using an event dispatcher like this, think about the slowest subscriber before worrying about how many events you can publish per second. Once its incoming queue fills, it can slow down the publisher and, consequently, delivery to the other subscribers of that event type.

## When would I use it?

For a simple worker that reads from a queue, I'd still start with a channel. For decoupling modules which do a fair amount of in-process pub/sub, batching and having separate queues are quite useful.

I wouldn't use this to represent the fact that we sold an item or charged a customer, if losing that fact would be a problem. The dispatcher is in memory. Publishing isn't an acknowledgement that the callback ran, and closing the dispatcher doesn't wait for the remaining callbacks. For important events, I'd want the change recorded somewhere durable first.

The code is available at [github.com/kelindar/event](https://github.com/kelindar/event).
