---
title: "What Does a Recurring Timer Mean?"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Testing scheduled callbacks on a logical clock, choosing intervals that match its resolution, and distinguishing scheduled from real execution time."
tags: ["go", "concurrency", "scheduling", "testing"]
categories: ["Go"]
cover:
  image: img/interval-rounding.svg
  alt: Requested 35 millisecond intervals versus the actual 30 millisecond callbacks
---

Suppose I want to recharge something in a game every 100ms, but only until it's fully charged. I could have a ticker for each object, keep track of which ones need stopping and wait for each of them. Alternatively, many such objects can share a scheduler.

With an ordinary wall clock, the test for this behaviour might take several seconds and sometimes fail when the machine gets busy. I much prefer being able to specify a time, advance it and check what happened.

## A callback that can repeat

In [timeline](https://github.com/kelindar/timeline), a scheduled callback receives two arguments, the logical time and an elapsed duration. When I schedule a recurring callback, returning true means it should be scheduled again. Returning false stops that particular sequence.

```go
scheduler.RunEveryAt(func(now time.Time, elapsed time.Duration) bool {
    energy++
    return energy < 3
}, 30*time.Millisecond, start)
```

There are a few ways to specify the start time. `RunEveryAt` takes an explicit time, `RunEveryAfter` takes a delay and `RunEvery` aligns the first run to the next interval boundary.

Internally, the scheduler represents time in 10ms ticks. This introduces a detail that's easy to overlook if we think exclusively in terms of durations.

## A 35ms interval

What happens if we ask for a callback every 35ms, starting at 20ms?

35 isn't divisible by 10. In the [current v1.5.0 implementation](https://github.com/kelindar/timeline/blob/v1.5.0/timeline.go), intervals are converted using integer division. As a result, the requested 35ms interval becomes three ticks, or 30ms. The next execution is scheduled relative to the logical tick at which the previous callback ran.

![Requested callbacks at 20, 55 and 90 milliseconds compared with actual logical callbacks at 20, 50 and 80 milliseconds.](img/interval-rounding.svg)

Here's what the [example program](example.go) showed when I returned false from the third callback.

| Callback | Requested schedule | Actual logical time | Reported elapsed |
|---|---:|---:|---:|
| 1 | 20ms | 20ms | 20ms |
| 2 | 55ms | 50ms | 30ms |
| 3 | 90ms | 80ms | 30ms |

We're 10ms ahead of the originally requested schedule by the third callback. That's not caused by a noisy clock or a slow goroutine. It's entirely a consequence of how the interval is represented.

For this particular resolution, I'd use intervals that are positive multiples of 10ms. A duration below 10ms converts to zero ticks and shouldn't be used with the recurring API.

## Testing without waiting

The nice thing about this example is that I didn't have to sleep for 200ms. The scheduler exposes a manual clock:

```go
scheduler.Seek(time.Unix(0, 0))
// Schedule callbacks using this clock.
for i := 0; i <= 20; i++ {
    scheduler.Tick()
}
```

Each call processes the current logical tick and advances the clock to the next one. I can check both the reported timestamps and the number of callbacks in the same test. In this case, advancing through the 200ms tick still produced only three callbacks, since the third returned false.

The elapsed argument in the table is derived from scheduling information. It represents 20ms until the first callback and then 30ms between scheduled runs. It doesn't measure how long an individual callback took to execute. If the work itself takes a while, that needs a different measurement.

## Logical time and real time

We can also run the scheduler with `Start`, which aligns the initial clock and advances it using a ticker. But the callback runs inline as part of processing a tick. An expensive callback can delay the next one, and logical ticks shouldn't be interpreted as a guarantee of actual wall-clock timing.

For tests and a game's simulation I find the explicit clock particularly useful. I can advance it as fast as the machine can process the work and check the state at a particular tick. For a real-world deadline or an operation which has to run at exact wall-clock times, I'd choose a mechanism that explicitly handles those requirements.

The [reproduction and output](example-results.txt) use the released v1.5.0. The library is at [github.com/kelindar/timeline](https://github.com/kelindar/timeline).
