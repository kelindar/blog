---
title: "Evaluating Small Expressions Over JSON in Go"
date: 2026-12-28T14:39:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, JSON, Expressions, Programming Languages]
comments: true
draft: true
cover:
  image: img/expression-flow.svg
excerpt: "Sometimes we need a small configurable calculation or filter, not another programming language. A look at what kelindar/expr does with JSON."
---

Let's say we're building an application that needs to decide whether an order qualifies for free shipping. The simplest approach is probably something like this:

```go
eligible := order.Total >= 100 && order.Country == "AE"
```

But what if we want to let someone define that rule without changing the Go code? And what if they also want to calculate a value or transform some data?

I don't particularly want to introduce a scripting environment with file access, networking and arbitrary application code just to evaluate a couple of fields. This is what I've been working on with [kelindar/expr](https://github.com/kelindar/expr), a small extension to the [Expr](https://github.com/expr-lang/expr) expression language for evaluating expressions over JSON.

## Separating the rule from the data

An expression can contain arithmetic, comparisons, boolean operators, arrays, maps and various functions. The primary input is called `this`, and there is another optional JSON value called `context` for data supplied by the caller.

For the shipping rule, we might compile this:

```go
rule, err := expr.Compile(
    `this.total >= context.minimum && this.country == context.country`,
)
if err != nil {
    return err
}
```

We can then evaluate it with different orders. Here, `context` contains the shipping policy and `input` contains the order.

```go
policy := []byte(`{"minimum":100,"country":"AE"}`)
order := []byte(`{"total":120,"country":"AE"}`)
value, err := rule.Eval(policy, order, time.Time{})
```

The result is a boolean, not an instruction to actually ship anything. The application decides what to do with it.

![The expression is compiled once. For each evaluation, JSON input and caller metadata are provided to the compiled program, which returns a boolean. The application decides what to do next.](img/expression-flow.svg)

## Running the same program more than once

Internally, the library uses Expr's existing parser, compiler and virtual machine rather than implementing another language from scratch. The compiler turns an expression into a program that can be evaluated repeatedly with different input data. The environment supplies JSON values and registers a set of pure functions for things like collections, string operations, hashing, date arithmetic and validation.

I ran the shipping example with four different orders, using the same compiled program and the same policy in each case:

| Order total | Country | Eligible |
| ---: | --- | --- |
| 120 | AE | true |
| 60 | AE | false |
| 120 | OM | false |
| 100 | AE | true |

That's one compilation and four evaluations. The compiler doesn't have to parse the expression again for each order. Certain straightforward JSON projections and boolean predicates can even bypass the VM, though the example above with caller metadata uses the general evaluation API.

The runtime is also set up to capture the time once per evaluation. If a rule contains two calls to `now()`, they use the same instant. You can pass an explicit time for repeatable evaluations.

## Getting values back

Rules don't necessarily return booleans. Suppose an order has two units priced at 15 and one priced at 25, and we want to calculate its total.

```go
result := expr.Evaluate(expr.Request{
    Expression: `sum(map(this.items, .quantity * .price))`,
    Input: []byte(`{"items":[{"quantity":2,"price":15},{"quantity":1,"price":25}]}`),
})
```

The result contains both the type and the value. In this case the actual result of the test was integer 55 (2 × 15 + 25). This is convenient if you're accepting expressions through an HTTP endpoint, because the caller doesn't necessarily know whether the answer will be a number, string, array, object or some other supported value. Errors are returned in the same envelope with a code and message. For recurrent evaluations I'd use the compiled program directly, since `Evaluate` compiles its expression on each request.

I've included the [Go test](example_test.go) for both examples and the [raw results and commands](results.txt). The test also passes invalid JSON to the compiled program and verifies that it is rejected.

## Why put limits on this?

If we're letting the user write part of the logic, it's fairly easy for them to accidentally produce a large intermediate array, a deeply nested value or an enormous result.

The library bounds the source (8 KiB), input and output JSON (256 KiB each), syntax tree, collection sizes, nesting and VM memory. It only exposes the data supplied by the caller and its registered pure functions; for example, checking whether an IP address belongs to a CIDR range doesn't require making a network request.

Those are useful constraints but they aren't a promise of a particular wall-clock execution time. I'd still put ordinary quotas and resource protections around a service that accepts expressions from external callers. And if the task is to run a long workflow with side effects or talk to a database, an expression is the wrong abstraction altogether.

What makes this interesting to me is that a surprisingly large number of small pieces of application logic don't actually need to *do* anything. They just need to produce a value from some input. It is nice to be able to represent those bits of logic as data as well.
