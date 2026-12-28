---
title: "Embedding Small Lua Rules in Go"
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Lua, Scripting]
comments: true
draft: true
cover:
  image: img/lua-boundary.svg
excerpt: "Keep the application in Go and put a small, changeable piece of logic in Lua."
---

Sometimes I want to change a little bit of application logic without building and deploying a new Go binary. A pricing rule is a good example. The service already knows how to look up a book and its price, but the rules for discounts might change.

This is what [kelindar/lua](https://github.com/kelindar/lua) is for. It wraps GopherLua in a fairly small interface for keeping scripts around and calling them from Go.

## A function, rather than a program

The convention is that a script exposes a function called `main()`. Go passes arguments to this function, and the script returns a value.

Let's say we sell a book for 1,200 cents and give members a 200-cent discount. The rule can live in a little Lua file:

```lua
local book = require("book")

function main(member)
    local price = book.price("dune")
    if member then return price - 200 end
    return price
end
```

The interesting part is that `book` doesn't need to be written in Lua. It's actually a module we provide from Go.

![Go calls a Lua pricing rule with a membership flag. The rule calls the Go book module for a price, then returns the discounted cost.](img/lua-boundary.svg)

## Giving Lua access to Go

We can register native functions in a module. Such functions take Lua values and return a value and an error (or just an error). For our example, I'll use a tiny fixed catalogue rather than a database.

```go
book := &lua.NativeModule{Name: "book"}
check(book.Register("price", lookupPrice))

script, err := lua.FromString("price.lua", source,
    lua.Standard(), book)
check(err)

value, err := script.Run(ctx, true)
check(err)
fmt.Println(value.String())
```

Here, `lookupPrice` is a Go function accepting a `lua.String` and returning a `lua.Number` and an error. The [complete example](example.go) contains its implementation. The script simply uses Lua's familiar `require()` to find the module.

I ran the rule with a few different inputs:

| Membership | Cost |
| --- | ---: |
| No | 1,200 cents |
| Yes | 1,000 cents |
| No | 1,200 cents |

The discount is $2. The original catalogue entry hasn't changed. The rule calculates a price, and the application can decide whether to accept that result.

If the Go function returns an error (in this case for an unknown book), the Lua call fails and Go receives an error from `Run`. It doesn't receive a made-up price.

## Keeping the script around

Rather than constructing a Lua interpreter on each call, the library compiles the source and keeps a pool of VMs behind the script. The same script can run concurrently and can be updated with `script.Update(reader)`.

State outside `main()` belongs to an individual VM, not to the whole application. I'd generally keep shared mutable state in Go. Native callbacks can run concurrently if the pool has several VMs, so they need to be safe for that as well.

## What should the script be allowed to do?

I used `lua.Standard()` to omit the optional standard libraries. In the example, I also checked that both `io` and `os` are absent. Alternatively, we can select individual libraries such as `math` or `string`.

This makes it fairly convenient to give rules just the few application operations they need. It isn't, however, a way to safely execute arbitrary untrusted code. A callback can expose sensitive operations, and restricting libraries doesn't impose memory or CPU limits. I wouldn't use this as the only isolation layer for customer-supplied programs.

For small editable bits of logic in an otherwise compiled application, I quite like this approach. If the entire program is going to live in Lua, or the script never changes, the wrapper probably buys us less.

[Complete example](example.go) | [Validation details](validation.txt) | [Library source](https://github.com/kelindar/lua/tree/v1.6.0)
