---
title: "Replacing a Pending Timer in Go"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Using a generation number to invalidate older scheduled work and debounce a sequence of changes."
tags: ["go", "scheduling", "concurrency", "testing"]
categories: ["Go"]
cover:
  image: img/debounce.svg
  alt: Three edits and three scheduled callbacks, but only one save
---

Let's say we're writing a little editor that saves a document when the user stops typing. We don't want to save for every keystroke, so we schedule a save a few milliseconds after an edit.

If another edit happens before the timer expires, we'd like to move the save further into the future. This is generally called debouncing. It's rather useful for things like updating a cache or rebuilding a search index after a bunch of changes.

With a `time.Timer` we can reset the timer. But what if we are already using a scheduler for many small tasks and it doesn't give us a timer handle?

## Give the scheduled work a version

In [kelindar/timeline](https://github.com/kelindar/timeline), we can schedule a callback for a particular time or after a delay. The scheduling functions don't return a handle that we can use to remove the callback.

A small trick here is to assign a generation number to the work. Every time an edit happens, we increment the number and schedule a new callback which remembers it.

Here's the core of it (assuming edits and callbacks run on the same logical thread):

```go
generation++
mine := generation
s.RunAfter(func(_ time.Time, _ time.Duration) bool {
    if mine == generation {
        save()
    }
    return false
}, 40*time.Millisecond)
```

The previous callback is still scheduled, but when it runs, it discovers that it is no longer the current one and returns without saving anything.

## Three edits, one save

Let's make three edits at 0, 20 and 40 milliseconds. Each schedules a save 40 milliseconds later. In the last step, the editor remains idle for long enough for the final callback to run.

![Edits at 0, 20 and 40 milliseconds schedule callbacks at 40, 60 and 80 milliseconds. The first two are stale, while the third saves.](img/debounce.svg)

I ran this using Timeline's manual clock rather than waiting for real time to pass. The [example](example.go) counts both the scheduled callbacks and the actual saves.

| Logical time | Callback generation | Save? |
|---:|---:|---|
| 40ms | 1 | No |
| 60ms | 2 | No |
| 80ms | 3 | Yes |

The scheduler executed three callbacks. The application saved once, after 40 milliseconds with no further edits. In the example the third edit is applied before the 40ms tick is processed. If two operations happen at the same logical time, their ordering still matters.

We can also cancel the pending save without rescheduling it, for example when we close the editor and no longer want to save. Simply increment the generation without adding a new task.

I tested this by scheduling a fourth callback and then immediately invalidating it. The fourth callback ran but the total number of saves remained one. The [test output](example-results.txt) contains both checks.

## It's not removing the timer

There's a fairly important difference between this and resetting an ordinary timer. With a generation number we're cancelling the effect of the callback, not removing it from the scheduler's queue.

If we make 1,000 edits in a short interval, we can end up scheduling 1,000 callbacks even though only the final one does anything useful. These tasks take up space in the queue until their due time. Timeline v1.5.0 also throttles scheduling as the pending-job count approaches 100,000, so I'd avoid accumulating many stale callbacks.

For that reason I'd still reach for a resettable timer when we need to repeatedly move one deadline, especially if we expect high rates of changes or long delays. This technique is more useful if we are already scheduling short-lived work and invalidating some of it occasionally.

The example also deliberately uses one logical thread, so nothing can edit the generation between checking it and applying the save. In real concurrent code, merely making the generation atomic wouldn't make the check and save a single operation. We'd need to serialize that transition, or define what should happen if a save is already in progress. Cancellation can't undo an operation that has already started.

This little generation-number trick applies outside timers too. Sometimes stale work doesn't have to be physically removed, as long as it can cheaply tell whether it's still relevant before applying a result.
