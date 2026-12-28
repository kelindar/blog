---
title: Scheduling Timers in Buckets
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Scheduling, Data Structures]
comments: true
draft: true
cover:
  image: img/buckets.svg
excerpt: "A scheduler doesn't always need to look at every pending job. Here's how a small ring of buckets works, and when it makes sense to use one."
---

Let's say we're writing a multiplayer game and we need to schedule a few thousand little things in the near future. A player should be able to use an ability again in 300 milliseconds, an animation should end in half a second, and so on.

We could keep a list of things to do and go through the entire list every 10 milliseconds. Or we could keep a priority queue ordered by time, which would give us the next event without having to traverse the entire list.

There's also a rather simple option if most of these events don't need very precise timing. In [kelindar/timeline](https://github.com/kelindar/timeline), I use a fixed set of buckets, each representing a 10-millisecond window.

## Bucketing by time

The idea is to represent time as an integer number of ticks. A second consists of 100 ticks, so we can use a ring of 100 buckets and put each task into a bucket based on the remainder of its tick number divided by 100.

For instance, if we're starting at time zero, at 50 milliseconds we're on tick 5. At 1,050 milliseconds we're on tick 105. Both belong to bucket 5.

![The 100-bucket ring has one bucket per 10 milliseconds of a second. Two tasks scheduled one second apart have tick numbers 5 and 105 and share bucket 5.](img/buckets.svg)

Now, every time the clock advances, we only look at the bucket corresponding to the current tick. We still need to keep the actual tick number of each task, otherwise we'd end up executing both of the above tasks at 50 milliseconds.

Here's what happens when bucket 5 is visited for the first, second and third time with three tasks scheduled one second apart.

![Bucket 5 contains tasks due at 50, 1050 and 2050 milliseconds. The first visit inspects three tasks and executes one; the second inspects two and executes one; the third inspects one and executes it.](img/revisits.svg)

We simply keep future tasks in the bucket for the next rotation. There's no separate bucket for every second in the future.

## How much work do we save?

Let's take 10,000 one-off tasks, spread evenly across the next 100 ticks. That's 100 tasks per bucket.

| Work on the first tick | Tasks inspected |
| --- | ---: |
| Scan a list of all pending tasks | 10,000 |
| Inspect the current bucket | 100 |

We look at one hundredth of the tasks on that first tick. With this particular distribution, over the full second the bucketed scheduler examines every task exactly once. These numbers count task inspections, rather than time spent on the CPU; they're not benchmark timings.

The advantage over a simple list becomes smaller if we have lots of tasks scheduled far into the future, since the same task will be inspected each time its bucket comes around. For example, in the earlier illustration, those three tasks require six inspections (3 + 2 + 1).

The buckets are deliberately small in number. This works quite well for short-lived tasks, but a priority queue is a reasonable alternative when tasks are sparse or the next event may be hours away.

## Testing without waiting

One of the useful properties of representing time as ticks is that we don't actually need a wall clock in order to exercise the scheduler. The implementation provides a `Seek` method to set the initial tick and a `Tick` method to process the next one.

```go
s := timeline.New()
s.Seek(time.Unix(0, 0))
s.RunAt(func(now time.Time, _ time.Duration) bool {
    fmt.Println(now.UnixMilli(), "ms")
    return false
}, time.UnixMilli(50))
for i := 0; i < 6; i++ {
    s.Tick()
}
```

This prints `50 ms` without having to wait for 50 milliseconds. The [complete example](example.go) checks the three tasks a second apart, and also schedules 10,000 tasks to check that exactly 100 execute on each tick in the evenly distributed case.

There's one other thing to keep in mind. The scheduler rounds positive times down to a multiple of 10 milliseconds, so a task scheduled for 55 milliseconds goes into the 50-millisecond bucket. This isn't a suitable timer if the task must never run before its specified deadline. For those cases, we'd need a different rounding rule or another check against the actual deadline.

In a running system, we can let `Start` drive the clock, rather than calling `Tick` ourselves. Callbacks are executed sequentially outside the bucket lock. A slow callback can therefore delay other callbacks and subsequent ticks. The 10-millisecond resolution is a property of how we represent time, not a guarantee about how precisely the operating system will run our code.

I think that's a useful trade-off to keep in mind when choosing a timer data structure: do we need exact deadlines over a long time span, or do we mostly need to process a lot of fairly short-lived tasks within a small time window?

The library is available at [github.com/kelindar/timeline](https://github.com/kelindar/timeline).
