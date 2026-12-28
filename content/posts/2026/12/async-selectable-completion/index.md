---
title: "Waiting for a Go Task Without Another Goroutine"
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Concurrency, Async]
comments: true
draft: true
cover:
  image: img/done-waiters.svg
  alt: "Waiting through a separate goroutine compared with a channel closed by the task itself"
excerpt: "A small experiment with a thousand tasks, and the difference between cancelling work and merely giving up waiting for it."
---

Imagine we've started fetching the details for a product page. It would be nice to display the result if the request finishes in time, or move on if the user navigates away.

In [async](https://github.com/kelindar/async), we can call `task.Outcome()` to wait for the value and error. But what if we want to wait for either the task or a context to finish? Go's `select` works with channels, not with methods that block.

## One goroutine to wait for another

One way to turn a blocking wait into a channel is to start a goroutine:

```go
done := make(chan struct{})
go func() {
    task.Wait()
    close(done)
}()
```

We can now select on `done`. If we stop waiting, though, that extra goroutine still has to wait for the task itself. Making another such adapter for the same task would create another goroutine and channel.

I quite like having separate operations for waiting and doing work. In async, the task already has a way to notify its waiters when it finishes. So we can just use that instead.

```go
select {
case <-async.Done(task):
    value, err := task.Outcome()
    // Use the result.
case <-ctx.Done():
    // Stop waiting.
}
```

![Two ways to turn task completion into a channel notification. The second uses the task itself to close the channel.](img/done-waiters.svg)

## How many goroutines do we actually need?

I created a thousand tasks without starting them. This makes it possible to count the goroutines waiting on the tasks without mixing them up with the ones actually doing work. In both cases I made a selectable notification for every task, then called `Cancel()` on the unstarted tasks to finish the experiment.

| 1,000 pending tasks | Extra goroutines |
|---|---:|
| Wait adapters | 1,000 |
| `async.Done` | 0 |

The result was the same in ten runs. Also, calling `async.Done` twice on each of the pending tasks returned the same channel for all 1,000 of them.

There is no claim here that a thousand tasks execute without goroutines. We haven't run any of them. We're only measuring the cost of getting the notification. These are goroutine counts, not timings or heap allocations.

In the [implementation](https://github.com/kelindar/async/blob/v1.6.0/task.go), an ordinary task keeps a wait group and creates a completion channel when someone first asks for it. Subsequent callers can share the channel. When the work and its registered continuations finish, the task closes it. If the task has already finished, it can give us an already-closed channel instead.

## Stopping the wait isn't stopping the work

If the second branch of the `select` wins, the task hasn't necessarily stopped. If the operation needs to stop too, I'd pass a cancellable context through to the actual request.

There's a somewhat subtle difference in the task's own `Cancel()` method as well. I ran another experiment where the callback starts and then waits for me to release it. Calling `Cancel()` changes its state to cancelled, but the completion channel stays open, and the context supplied to the callback has not been cancelled.

| Observation | After calling Cancel | After releasing the callback |
|---|---|---|
| Task state | Cancelled | Cancelled |
| Completion channel | Open | Closed |

In this particular experiment the work returned 42, but `Outcome()` reported zero and a cancellation error. The value was discarded. The cancellation didn't undo any work the callback had performed, and it didn't make the callback return any sooner.

If I need to know that the work has actually stopped, I'll wait for its completion rather than just check its state.

The [complete example](example.go), [run instructions](reproduce.txt) and [raw output](output.txt) use async v1.6.0. The library is at [github.com/kelindar/async](https://github.com/kelindar/async).
