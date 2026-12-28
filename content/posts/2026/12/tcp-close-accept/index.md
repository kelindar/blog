---
title: "A Closed Channel Won't Unblock a TCP Listener"
date: 2026-12-28T00:00:00+04:00
draft: true
description: "Why telling a Go TCP server to stop doesn't interrupt its blocking Accept call."
tags: ["go", "networking", "concurrency"]
categories: ["Go"]
cover:
  image: img/shutdown.svg
  alt: Closing a shutdown channel leaves Accept blocked until the listener closes
---

A while ago I wrote a small [TCP server in Go](https://github.com/kelindar/tcp) with an interface somewhat similar to `net/http`. We give the server a function to handle each connection and it runs that function in a new goroutine.

There's a little detail in the shutdown code that's worth looking at. With the current version of the library, calling `Server.Close()` doesn't actually close the network listener.

## Two different things to close

Imagine the server is idle. We're sitting in a call to `Accept()`, waiting for the next client to connect. In another goroutine we decide to shut down.

The library's `Close` function closes a channel. A goroutine receiving from this channel can now wake up and stop. But the goroutine calling `Accept()` isn't receiving from a channel. It's waiting for a network event.

![Closing the signal leaves Accept waiting. Closing the listener makes Accept return an error, at which point Serve reads the signal.](img/shutdown.svg)

This is particularly easy to miss because the server already checks the closing channel. A simplified version of that loop looks like this:

```go
conn, err := l.Accept()
if err != nil {
    select {
    case <-s.closing():
        return ErrServerClosed
    default:
    }
    return err
}
go s.OnAccept(conn)
```

The problem is the order. We can't reach the `select` until `Accept` returns an error. Even a new successful connection won't make us check the channel.

## Trying it with a real listener

I ran the [example test](shutdown_example_test.go) with a local TCP listener and no clients. It waits for the serving goroutine to enter the accept loop before calling `Server.Close()`.

| Operation | Result in 10 runs |
|---|---:|
| Close only the signal, wait 20ms | 0 server exits |
| Close the network listener as well | 10 server exits |

The test uses an ephemeral port on localhost. After closing the listener, it checks that the server returns `ErrServerClosed` within a one-second test deadline. These are observations about shutdown behavior, not a latency benchmark. The [output](example-results.txt) includes the command and the result.

Why does the second step work? Go's [net.Listener](https://pkg.go.dev/net#Listener) contract says that closing the listener releases any blocked `Accept` calls with an error. Once the call returns, the existing channel check in the TCP server can classify this as an intentional shutdown.

## Who owns the listener?

We can do this without changing the library by keeping a reference to the listener ourselves and using `Serve` rather than `ServeAsync`. The shutdown part then looks like this:

```go
server.Close()
listener.Close()
err := <-done
```

Here `done` is a buffered error channel to which the serving goroutine sends the result of `server.Serve(listener)`. In application code I'd check the close errors too. Closing the signal first is important, otherwise the accept loop might return before we mark the shutdown as intentional.

There's still something missing if we want a proper graceful shutdown. Closing a listener doesn't close the connections that it accepted earlier. Those belong to the handlers. For example, a handler might be blocked reading data from a connected client. We need to decide separately whether to let those handlers finish, ask them to stop, or close their connections after a deadline.

I tend to think about cancellation in terms of what the goroutine is actually waiting for. A channel is fine for signalling that we're done, but we also have to arrange for the operation that's currently blocking to return. With a TCP listener, we already have a method for doing that.
