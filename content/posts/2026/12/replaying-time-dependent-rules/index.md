---
title: "When Was This Rule Evaluated?"
date: 2026-12-28T15:35:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, JSON, Expressions, Time]
comments: true
draft: true
cover:
  image: img/coupon-time.svg
excerpt: "A look at why the time at which we evaluate a rule matters, and how passing that time explicitly makes it possible to replay a decision later."
---

Let's say we have a coupon which is valid between 10:00 and 11:00. A customer places an order at 10:30, and an hour later we want to find out whether the coupon applied to that order.

If we run the rule at 11:30, the coupon has expired. But that's not actually the question we were trying to answer. We want to know whether it was valid when the order was placed.

## What does now mean?

In [kelindar/expr](https://github.com/kelindar/expr), I've been using a little expression language for things like configurable conditions over JSON. We can express the coupon rule as follows:

```text
now() >= time(this.starts) && now() < time(this.ends)
```

Here, `starts` and `ends` are Unix timestamps. The `time()` function converts them into time values so we can compare them with `now()`.

I've deliberately used `>=` on one side and `<` on the other. The coupon becomes valid at exactly 10:00 and is no longer valid at exactly 11:00. This is quite a handy convention when working with time windows that sit next to one another.

![A coupon is valid from 10:00 until 11:00 UTC. Evaluating at the order time of 10:30 returns true, while evaluating at the later worker time of 11:30 returns false.](img/coupon-time.svg)

Normally, when we evaluate an expression, we probably want `now()` to mean the time right now. But there's no particular reason why it has to.

## Evaluating a rule at a particular time

When evaluating a compiled expression with `Eval`, we can tell it what time to use. Here, `program` is the compiled coupon rule and `input` is the JSON containing the two timestamps.

```go
at := time.Date(2026, 1, 1, 10, 30, 0, 0, time.UTC)
value, err := program.Eval(nil, input, at)
```

I used a coupon valid between 10:00 and 11:00 UTC on January 1, 2026, and ran the same program against the same input at six different times.

| Evaluation time (UTC) | Coupon valid? |
| --- | --- |
| 09:59:59 | false |
| 10:00:00 | true |
| 10:30:00 | true |
| 10:59:59.999999999 | true |
| 11:00:00 | false |
| 11:30:00 | false |

The interesting thing is that we don't have to change our system clock to do any of this. We just change the time passed into the expression.

There's another small detail in the runtime. Each evaluation captures the time once. If an expression contains two calls to `now()`, they don't end up reading two different clock values. I ran the coupon rule 1,000 times with the original order time and got `true` all 1,000 times. In another check, the expression `now() == now()` was true in all 1,000 evaluations with the default clock.

If we pass a zero Go time, the runtime uses the current UTC time. So we still get the usual behaviour when we don't need to replay anything.

## Replaying a request

When using the `Evaluate` request-oriented API, there's an optional `At` field, which accepts an RFC3339 timestamp.

```go
result := expr.Evaluate(expr.Request{
    Expression: rule, Input: input,
    At: "2026-01-01T10:30:00Z",
})
```

I tried both `10:30:00Z` and `14:30:00+04:00` for the same date. They both returned a boolean `true`, since they're two ways of writing the same instant.

For some applications, what we really want is a rule that runs at the time we process a request. In others, the event may have happened much earlier than that. A worker picking up an order from a queue is a good example. If the policy is based on order time, I'd use a timestamp captured by the application when accepting the order, rather than the time when the worker happens to run. I wouldn't blindly trust a timestamp provided by the customer either.

Of course, passing the same time is only part of replaying a decision. We also have to keep the original JSON and the rule that was used, along with any context the rule reads. If we change the coupon's expiry in the database, an evaluation against the new expiry might return something different.

Time is just one more input to a rule. I think it's rather useful to be able to see it and control it instead of having it hidden behind a call to the system clock.

The [complete example](example.go) includes the checks from above, and the [raw results](results.txt) include the commands I used to run it.
