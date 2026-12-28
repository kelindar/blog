---
title: "What Happens to Lua State When We Pool VMs?"
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Lua, Concurrency]
comments: true
draft: true
cover:
  image: img/vm-counters.svg
excerpt: "A pool of Lua interpreters can keep scripts running concurrently, but it also changes where their state lives."
---

Let's say we have a Go service that runs a little Lua function whenever a request comes in. Loading and compiling the script every time seems wasteful, especially if it's the same script.

In [kelindar/lua](https://github.com/kelindar/lua), a script can be compiled once and run on a pool of Lua virtual machines. There's an interesting side effect of doing this which is easy to miss.

## How much state do we have?

Let's write a fairly pointless Lua function:

```lua
local counter = 0

function main()
    counter = counter + 1
    return counter
end
```

The counter lives outside `main()`, so calling the function twice in the same VM returns 1 and then 2. What happens if we have a pool of two VMs?

```go
script, err := lua.New("counter.lua",
    strings.NewReader(source), 2, lua.Standard())
check(err)

for i := 0; i < 4; i++ {
    value, err := script.Run(ctx)
    check(err)
    fmt.Println(value.String())
}
```

The four calls return 1, 1, 2, 2. With a pool of one VM, they return 1, 2, 3, 4.

![With two pooled VMs, four sequential calls increment two independent counters. Each VM starts its own counter at zero, then keeps it across calls.](img/vm-counters.svg)

There's nothing particularly magical about the order of those numbers. The pool is a buffered Go channel. Each call takes a VM out of the channel, runs the function, then puts that VM back. Because these calls are sequential and we started with two idle VMs, we go around the pool in order.

With concurrent calls, we shouldn't rely on that order. We can have two scripts running at once with this pool, but each VM is borrowed by only one call at a time.

The important thing here is the scope of the counter. We have one copy of the compiled code, but two copies of the execution state. This includes our counter, as well as any other state the script keeps outside the function.

## Reloading the script

A nice property of keeping the script around is that we can update it without recreating the calling service.

```go
err := script.Update(strings.NewReader(source))
check(err)
```

I ran a few more calls against the same pool of two VMs, including an unsuccessful update with invalid Lua syntax. This is what I got in a [small Go example](example.go):

| Operation | Returned values |
| --- | --- |
| Four calls to a new pool | 1, 1, 2, 2 |
| Two calls after an invalid update | 3, 3 |
| Two calls after a valid update | 1, 1 |

An invalid update leaves our existing code and counters in place. A successful update creates a fresh pool and runs the top-level code once in each new VM. This resets the counters to zero, even though I've supplied the same source code.

The implementation holds a read lock during each run and takes a write lock when replacing the pool. A reload waits for current runs to finish. It doesn't interrupt a script that is already running.

These are counts from four serial runs and two reload experiments, not a benchmark of how fast Lua can execute.

## What would I keep in a VM?

I'd use a variable outside `main()` for something like a read-only configuration table, built when the VM is loaded. In that case it doesn't matter which VM a request ends up using.

If I were writing a pricing rule that needs a temporary variable for each calculation, I'd keep that variable inside `main()`. If I actually wanted a shared counter across all requests, I'd keep it in Go, with appropriate synchronization, and expose an operation to Lua.

One thing worth remembering is that pooling doesn't make Lua a security boundary. Two runs can see each other's state if they happen to use the same VM. The `lua.Standard()` option used here restricts the available built-in libraries, but doesn't limit CPU time or memory.

There is a trade-off here. Reusing a VM saves us from initializing it for every call, but it also means that we reuse the state. If that distinction is clear, it's quite a convenient way to keep a script running inside an application.

[Complete example](example.go) | [Reproduction details](validation.txt) | [Library source](https://github.com/kelindar/lua/tree/v1.6.0)
