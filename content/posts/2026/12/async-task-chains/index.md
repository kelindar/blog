---
title: "What Happens When a Task in a Chain Fails?"
date: 2026-12-28T00:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Concurrency, Async]
comments: true
draft: true
cover:
  image: img/task-chain.svg
  alt: "Successful input passes through three steps, while failure skips the remaining callbacks"
excerpt: "Chaining typed Go tasks, propagating errors to dependent work and figuring out what waiting for the first task actually tells us."
---

Sometimes the work I want to do in the background is a little pipeline rather than a list of independent operations. Let's say we're importing a list of orders. For each order, we need to parse the quantity, validate it and write a record. There's little point in attempting the write if the input was invalid.

We could simply do these things in one goroutine, which is often what I'd do. If the intermediate steps are tasks in their own right, though, being able to compose them and keep their individual results is quite handy.

## Passing results down the chain

In [async](https://github.com/kelindar/async), a task has both a result type and an error. With `After` we can create another task that takes the previous result as input, possibly returning a different type.

```go
parsed := async.NewTask(parse)
valid := async.After(parsed, validate)
saved := async.After(valid, save)

parsed.Run(ctx)
receipt, err := saved.Outcome()
```

Here our parser produces an integer, validation returns the validated integer and the final step returns a receipt. We wire up the steps before starting the first task. Note that we're only starting the first one. Each of the other tasks is registered as a continuation of the previous one.

![A pipeline that skips callbacks when a preceding step returns an error.](img/task-chain.svg)

The continuation itself carries the preceding error forward instead of calling its work function. So the intermediate and final task still have outcomes we can wait for.

I put together a [small example](example.go) with these three steps and tried three inputs.

| Input | Callbacks executed | Final result |
|---|---:|---|
| `"12"` | 3 | Success |
| `"oops"` | 1 | Parse error |
| `"0"` | 2 | Validation error |

The last case is interesting. In that example the parser succeeds, but validation fails. Waiting for the parser gives us a successful outcome. Waiting for the last task gives us the validation error.

The error only travels in the direction of the dependencies. I'd generally wait for the final result in a pipeline like this, or check each underlying task if I need to report where it failed.

## What if there are two continuations?

We can also register two continuations on the same task:

```go
left := async.After(parsed, checkStock)
right := async.After(parsed, calculatePrice)
```

This looks like two branches, but they don't automatically run in parallel. In the [v1.6.0 implementation](https://github.com/kelindar/async/blob/v1.6.0/task.go), the task executes its registered continuations in order, on the finishing goroutine. A continuation can run further continuations before it returns.

I blocked the first branch halfway through its callback to check what happens.

| | While first branch is blocked |
|---|---|
| Root's state | Completed |
| Root's `Done` channel | Open |
| Second branch | Not started |

The root's own callback has already returned, but waiting for it includes the time spent executing the registered continuations. Once I released the first branch and let it return an error, the second branch still ran and succeeded. It depends on the root, not on the failed branch. The root's own result remained successful.

The root's state tells us that its own callback has returned, but it doesn't tell us that the whole chain has finished. And waiting long enough for both branches to finish doesn't mean that both succeeded.

## Where I'd use this

For a short sequence of dependent steps, chaining makes the dependency quite explicit. We don't need an extra goroutine waiting for every intermediate result. For independent steps that should run at the same time, I'd use a different arrangement of tasks.

I'd also set up the chain before running it. Registering a continuation after a task has finished returns an error in this version. This is not a system for persistent workflows. If writing the record fails, it won't roll back any changes made by the earlier steps, and retrying or saving the state somewhere durable is still up to the application.

The [complete example](example.go) and [run instructions](reproduce.txt) and [raw output](output.txt) use async v1.6.0. The library is at [github.com/kelindar/async](https://github.com/kelindar/async).
