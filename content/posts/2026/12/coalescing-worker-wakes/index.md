---
title: "When One More Wake-Up Is Enough"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Coalescing notifications with a one-slot channel when a background worker only needs the latest state."
tags: ["go", "concurrency", "async"]
categories: ["Go"]
cover:
  image: img/coalescing-wakes.svg
  alt: Many updates arrive while one callback runs, leaving only one additional callback pending
---

Suppose I have a service that maintains a local copy of some configuration. Whenever the configuration changes, I need to refresh my copy. The refresh itself might take a while, and another hundred changes could arrive in the meantime.

If I queue a job for every change, that's another hundred refreshes. But I'm only interested in the most recent configuration. I'd rather refresh once more when the current refresh finishes.

## A channel with room for one message

This is one of the little patterns in [async](https://github.com/kelindar/async). The `Pulse` worker is given a callback and runs it whenever someone wakes it up. Inside it is a channel of capacity one. The wake-up is effectively a non-blocking send:

```go
select {
case trigger <- struct{}{}:
default:
}
```

If a notification is already pending, sending another wake-up does nothing. Since the callback runs synchronously inside the worker's loop, there can be one callback running and one more pending. The callback does not run concurrently with itself.

![A burst of 100 additional updates arrives during the first refresh. The single slot stores just one pending wake-up, and the second refresh reads the latest version.](img/coalescing-wakes.svg)

## Reading the desired state

Here's how I'd use it for a refresh task. Assume that `readLatest` reads the current configuration and `refresh` updates the local copy.

```go
worker := async.Pulse(ctx, 0, func(ctx context.Context) {
    refresh(ctx, readLatest())
})

// Whenever configuration changes:
worker.Pulse()
```

The update needs to be stored before calling `Pulse()`, since the callback might start straight away. If the state is stored in memory, it needs to be safe to read while another goroutine updates it.

I use zero for the interval because I only want the worker to run on demand. We can also pass a positive interval to refresh periodically in case a notification was missed.

## Do we actually skip the intermediate work?

I set up a [small example](example.go) with an integer representing the configuration version. The first callback reads version 1 and waits on a channel. While it is waiting, I publish versions 2 through 101, calling `Pulse()` after each update. Then I let the callback finish.

| | Count |
|---|---:|
| Explicit wake-ups | 101 |
| Callback runs | 2 |

The first callback read version 1. The second read version 101. I repeated the test ten more times and got the same result each time. This is a count of work done under a deliberately overlapping burst, not a latency benchmark. If changes are spaced far enough apart for the worker to finish each time, they may each get their own refresh.

## When is this a bad idea?

If a message represents something that must happen once, such as recording an individual payment, dropping it is a bug. I'd use a queue or a durable log there. A pulse carries no payload and has no concept of acknowledgement or retries for individual events. It's simply a hint to look at the current state again.

I find this distinction useful when writing background workers. If I can express the work as reconciling some current state, often I don't need to track every notification. I just need to avoid missing the fact that something changed while the worker was busy.

When stopping the worker, `Cancel()` cancels its context and `Wait()` waits for it to exit. The callback should cooperate with cancellation; cancelling won't interrupt a callback that's blocked on its own I/O.

The [example output and setup](example-results.txt) show how to reproduce the experiment. The implementation is in [pulse.go](https://github.com/kelindar/async/blob/v1.6.0/pulse.go).
