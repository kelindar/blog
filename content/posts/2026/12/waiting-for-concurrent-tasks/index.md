---
title: "Waiting for Concurrent Tasks in Go"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Running a group of independent Go tasks with bounded concurrency and deciding how to handle their errors."
tags: ["go", "concurrency", "async", "performance"]
categories: ["Go"]
cover:
  image: img/worker-limits.svg
  alt: Comparing a two-worker pool and six concurrent tasks
---

Let's say we're building a product page and have to fetch the price, stock and a few other pieces of data. The calls are independent, so it doesn't make much sense to wait for each one before starting the next.

There is a bit more to this than starting a few goroutines. What if we have a thousand calls to make rather than six? And what if one of them fails? These are separate questions: how much work should run at once, and what do we want to do with the results?

## A list of tasks

In [async](https://github.com/kelindar/async), a task is a function that takes a context and returns a value and an error. We can create a list of such tasks without running them straight away. Let's say we already have a list of calls to make:

```go
var tasks []async.Task[string]
for _, call := range calls {
    tasks = append(tasks, async.NewTask(call))
}

batch := async.InvokeAll(ctx, 2, tasks)
err := batch.Wait()
```

The number 2 here controls how many tasks can run at the same time. Internally the dispatcher starts two workers. Each worker takes a task, runs it and waits for its outcome before taking another one from the queue.

Alternatively, we could pass 0. This starts all the tasks and then waits for all of them (fork/join). It doesn't mean one task per CPU.

![Six jobs in a worker pool with two active and four waiting, compared with fork/join where all six can be running.](img/worker-limits.svg)

In a [small experiment](example.go) I have six tasks, each waiting on a channel before proceeding. I don't release the channel until either two tasks or all six have started, depending on the limit.

| Concurrency setting | Most tasks running at once |
|---|---:|
| 2 | 2 |
| 0 | 6 |

This is the observed count of callbacks which had started but not yet finished. Some of them are blocked, so six running tasks doesn't imply six CPUs doing work.

For a database that has only a few available connections, running everything at once doesn't necessarily help. It can just move the queue from the application to the database.

## Finishing versus succeeding

There is a useful distinction in the [v1.6.0 implementation](https://github.com/kelindar/async/blob/v1.6.0/invoke_all.go). In fork/join mode, `Wait` returns the joined errors from the individual tasks. In the bounded mode, it waits for the workers to finish, but doesn't propagate errors from each individual callback.

I changed two of the six tasks in the previous example to return an error. In both cases, four tasks succeeded and two failed.

| | Bounded (2) | Fork/join (0) |
|---|---:|---:|
| Successful tasks | 4 | 4 |
| Failed tasks | 2 | 2 |
| Batch returned an error | No | Yes |

The bounded batch finishing with no error doesn't mean the product page data is complete. We need to look at the actual task outcomes.

```go
for _, task := range tasks {
    value, err := task.Outcome()
    if err != nil {
        log.Print(err)
        continue
    }
    results = append(results, value)
}
```

If we simply want the errors, we can call `async.WaitAll(tasks...)` after all the tasks have run. This uses `errors.Join` to collect failures, so we can also identify a particular underlying error with `errors.Is`.

Neither of these batch modes automatically stops the remaining work on the first failure. For independent pieces of data that's often what I want. If we have to stop the moment one fails, we need a different policy.

## Cancellation requires a bit of care

For a task running a remote request, I'd pass the supplied context through to the request, so cancelling the parent context can stop that request too. The task function itself has to cooperate. Cancelling a running task doesn't kill its goroutine.

In bounded mode cancellation also means that some queued tasks may never start. A task that hasn't started or been cancelled cannot report an outcome yet, so don't blindly wait for every task after cancelling the worker pool.

I like this pattern for independent requests because the limit and the result policy can be thought about separately. A limit prevents too many calls from happening at once. Checking the individual results tells us what actually succeeded.

The [example output and setup](example-results.txt) are available if you'd like to run it yourself. The library is at [github.com/kelindar/async](https://github.com/kelindar/async).
