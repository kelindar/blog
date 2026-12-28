---
title: Putting Limits Around a JSON Expression
date: 2026-12-28T13:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, JSON, Expressions, Validation]
comments: true
draft: true
cover:
  image: img/output-limit.svg
excerpt: "A small expression can produce a surprisingly large result. A look at how the bounded expression runtime handles that and other errors."
---

An expression like `this.price > 10` can be quite a nice way of letting someone configure a condition in an application. We don't have to change our Go code every time we want to change that condition.

But suppose we expose expressions through an HTTP API, so that we don't necessarily control either the expression or its input. How much data and computation should we allow for a single evaluation?

In [kelindar/expr](https://github.com/kelindar/expr), I put a few limits around the JSON input, the underlying Expr compiler and VM. One limit that I find particularly useful is on the size of the result.

## The output can be bigger than the input

Suppose the input is a JSON object containing a string, and we want to repeat that string twice. The expression is quite small:

```go
result := expr.Evaluate(expr.Request{
    Expression: "repeat(this.value, 2)",
    Input:      input,
})
```

Now let's try it with a string containing 131,072 ASCII characters. Our JSON input is about 128 KiB, well within the 256 KiB limit. The resulting string contains 262,144 characters, though, and we have two more bytes for the quotation marks when encoding it as JSON.

![An input of 131,084 bytes is accepted. Repeating the string twice creates a 262,146-byte JSON result, which exceeds the output limit.](img/output-limit.svg)

I tried two slightly different inputs with the actual evaluator:

| String length | JSON result size | Outcome |
| ---: | ---: | --- |
| 131,071 | 262,144 bytes | String returned |
| 131,072 | 262,146 bytes | `limit_exceeded` |

The first is exactly at the allowed limit, the second is two bytes over it. The difference would be quite hard to spot if we were just checking the length of the expression and the input.

The evaluator checks the size of the encoded result before returning it. It doesn't hand back a truncated string. That's particularly important when the result is supposed to be a usable JSON object or array.

## An error isn't the same thing as false

There's another detail I like about using expressions for rules. A valid condition might legitimately return false, but if we haven't been able to evaluate the condition, that's a different outcome.

```go
if result.Type == "error" {
    failure := result.Out.(expr.Failure)
    fmt.Println(failure.Code)
}
```

When using the typed `Evaluate` interface, we get a separate error result with a code. Here are a few outcomes from the [runnable example](example.go).

| Expression or request | Outcome |
| --- | --- |
| `this.price > 10` (price is 5) | Boolean false |
| Incomplete input JSON | `invalid_input` |
| Incomplete expression (`this.`) | `compile_error` |
| `repeat("x", 1000001)` | `limit_exceeded` |

I wouldn't want to silently treat an invalid expression as a successful false result. Depending on what the condition does, that might mean accepting or rejecting some piece of data for entirely the wrong reason.

## How far do the limits go?

In the current release there are a few places where the runtime restricts what it will accept:

| Limit | Value |
| --- | ---: |
| Expression source | 8 KiB |
| Syntax tree | 1,000 nodes |
| Input and output JSON | 256 KiB each |
| Collection entries | 10,000 |
| Nesting depth | 64 |

The underlying VM also has a memory budget, which is what rejects the last expression in the example above. This is a VM-specific budget, not a bound in bytes on everything the Go process can ever allocate.

The expression functions only have the data and helpers we expose to them. We don't supply arbitrary filesystem or network access. Still, I wouldn't use these limits as a substitute for a separate execution boundary if I needed strict isolation, an exact wall-clock deadline or a service-wide memory limit. They are per-evaluation restrictions, and an API can have many evaluations in flight at once.

For a configuration expression I want fairly predictable behavior, including what happens when the expression fails. Having a small input format, known result limits and an error contract makes this a lot easier to work with.

The example uses [kelindar/expr v0.1.1](https://github.com/kelindar/expr/blob/v0.1.1/expr.go); the [reproduction notes](reproduction.txt) include the measured output and the commands.
