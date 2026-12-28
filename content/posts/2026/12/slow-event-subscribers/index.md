---
title: "What Happens When an Event Subscriber Is Slow?"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Separate subscriber queues allow fast event handlers to keep working, but eventually a slow handler can hold up publishers."
tags: ["go", "concurrency", "events", "performance"]
categories: ["Go"]
cover:
  image: img/independent-queues.svg
  alt: Independent queues for two event subscribers
---

Suppose we have an in-process event dispatcher. One module publishes a price change, another updates a cache and a third sends an email. It would be a little unfortunate if the email module slowed down every price update, wouldn't it?

This is one of the reasons I like to separate event publication from the work done by the subscribers. There's an important detail though. If a subscriber cannot keep up indefinitely, where do its events go?

## Give each subscriber a queue

With [event](https://github.com/kelindar/event), each subscriber has its own queue and goroutine. When we call `Publish`, the dispatcher appends the event to the queues of the subscribers of that type.

A subscriber periodically wakes up, swaps its queue with an empty one, releases the lock and calls the handler for the events it just took. The handler itself doesn't hold the queue lock. While it's working, other goroutines can fill its next batch.

![A publisher adds events to two subscriber queues. The fast handler finishes all the events while the slow handler is blocked on the first one.](img/independent-queues.svg)

Let's block one subscriber on purpose:

```go
event.Subscribe(bus, func(e change) {
    if e == 0 {
        <-release
    }
    slow.Add(1)
})

event.Subscribe(bus, func(e change) {
    fast.Add(1)
})
```

In the [complete example](example.go), I wait until the slow subscriber starts handling the first event. Then I publish another 1,000 events of the same type. The fast subscriber can process all of them before I release the slow one.

| | Published | Fast completed | Slow completed |
|---|---:|---:|---:|
| Slow handler blocked | 1,001 | 1,001 | 0 |
| After releasing it | 1,001 | 1,001 | 1,001 |

This is a count rather than a throughput benchmark. It proves that the slow handler didn't need to finish before the fast handler could make progress. The example includes timeouts and checks the counts.

There's another implication. A successful return from `Publish` doesn't mean anybody has finished handling that event. If the next step depends on the outcome of a handler, use a synchronous operation or arrange an explicit acknowledgement.

## What if the queue keeps growing?

Let's imagine publishing 10,000 events per second while one handler can only process 8,000. After five seconds that subscriber is about 10,000 events behind; after 25 seconds it's about 50,000 behind. It's simple arithmetic, independent of the cost of a queue.

In the [current released implementation](https://github.com/kelindar/event/blob/v1.5.2/event.go), the dispatcher attempts to apply backpressure when the longest subscriber queue reaches 50,000 events. A publisher can wait on a condition variable if it finds that a queue is still full. It doesn't simply discard the event because one subscriber is slow.

That number is not a hard memory bound. The check relies on a high-water mark which the periodic flusher resets, and a consumer can also have a separate batch already being processed. I wouldn't use this dispatcher where a strict maximum pending event count is a requirement.

Each event type has its own group of subscriber queues, so the pressure is shared by publishers of that type. This makes sense if every subscriber should eventually receive each event, but it also means that an overloaded subscriber can affect unrelated subscribers to that same event.

This is worth thinking about before putting a remote call in an event handler. Processing a quick cache invalidation in a handler is quite different from waiting for a service that might take ten seconds to respond.

## A queue doesn't make a system durable

These queues live in the process. They don't survive a crash. Closing the dispatcher also isn't a delivery acknowledgement or a guarantee that the handlers have drained their queues.

I'd use this for work that belongs inside one process, where the handler is reasonably quick or the producer can tolerate waiting. For a slow external operation that needs retry, persistence or its own failure policy, I'd rather put that work in a queue designed for that purpose.

The useful distinction here is between starting work and completing it. Separate goroutines give us some freedom in when the work happens. They don't remove the cost of doing that work.

The code is available at [github.com/kelindar/event](https://github.com/kelindar/event). The [example and its output](example-results.txt) use the released v1.5.2.
