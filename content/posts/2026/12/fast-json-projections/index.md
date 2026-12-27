---
title: Compiling Small JSON Transformations in Go
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, JSON, Performance, Expressions]
comments: true
draft: true
cover:
  image: img/projection.svg
excerpt: "A look at how compiling a JSON projection once can avoid evaluating a general-purpose expression for every document."
---

Suppose we're building an application that lets users configure how to transform a piece of JSON. One person might want to pick a few fields out of an incoming document. Another might want to calculate something or combine a few strings.

We could write a Go function for each transformation, but then every change to the transformation would require us to change the application. We could also start writing our own little programming language. Fortunately, we don't really need to do that either.

[Expr](https://github.com/expr-lang/expr) is quite a nice expression language for Go. It compiles an expression into a program that we can run against different inputs. I have a small extension called [kelindar/expr](https://github.com/kelindar/expr) which puts a bounded, JSON-oriented runtime around it.

There's an interesting optimization in there which I think is worth looking at.

## Compile once

Let's say the input is an order document with an ID, a customer, some items and internal fields that we don't particularly want to expose in the result. We only need the ID and the customer's name, plus a literal value indicating the source.

```go
p, err := expr.Compile(`{
    id: this.id,
    name: trim(this.customer.name),
    source: "catalog"
}`)

// After checking err, use p for subsequent documents.
out, err := p.JSON(input)
```

Here `this` represents the JSON document. If the name contains leading or trailing spaces, `trim` removes them. The input and output of this expression are shown below.

![The input contains five fields. The projection reads the ID and the nested customer name, trims it, and adds a fixed source value. The output has three fields.](img/projection.svg)

The little input in this example is 109 bytes (minified JSON), whereas the output is 41 bytes. If we wanted to transform 10,000 such documents, we could compile the expression once and then evaluate it 10,000 times. There's no need to parse and recompile the same bit of source for every document.

That's quite useful on its own. But what if we didn't need to run the expression program for every document either?

## Does every expression need a VM?

For most expressions, compilation produces code for Expr's virtual machine (VM). The VM evaluates the program, we convert its result into ordinary Go values and then marshal them back into JSON when that's the desired output.

If we look at the expression above, though, there's not a whole lot of computation going on. It's basically a list of JSON fields to copy, with a little bit of string trimming and a constant.

So when the compiler sees an expression of that particular form, it can build a small projection plan instead. Each output field is represented by its name and either a JSON path, a literal or a path whose string value needs trimming. This is done during compilation.

![The general path evaluates a compiled VM program, normalizes its result and serializes it. The projection path reads the necessary JSON paths and builds the output JSON directly. Both paths validate input and output.](img/paths.svg)

When we call `JSON` on the compiled program, the evaluator checks if it has such a plan. If it does, it can use [GJSON](https://github.com/tidwall/gjson) to look up the required paths and append their JSON values directly into an output buffer. Literal fields are already encoded, and for trimming we decode and encode the particular string we need. We skip running the VM for this particular case.

That doesn't mean the input goes unchecked. The runtime validates the input JSON and the resulting JSON in either case. GJSON can look up the requested parts without unmarshalling the whole document into a tree of Go maps and slices, but input validation still has to examine the document.

## What happens when the expression gets more complicated?

Consider changing the expression so that the output combines the customer name and the order state into one string. This is still quite a simple expression to write:

```go
{label: trim(this.customer.name) + " (" + this.state + ")"}
```

This isn't a simple projection anymore. The compiler doesn't produce the specialized plan for an addition like this and the expression runs through the VM instead. The caller uses exactly the same `JSON` method.

The [example](example.go) runs both expressions and also tries a document which is missing the ID field:

| Expression / input | Output |
| --- | --- |
| Projection | `{"id":17,"name":"Ada","source":"catalog"}` |
| Missing ID | `{"id":null,"name":"Ada","source":"catalog"}` |
| Concatenation | `{"label":"Ada (draft)"}` |

There's another subtlety. If a field is missing, a plain projection can emit null. But if we ask it to trim that missing value, it falls back to general evaluation, which reports an error. The optimized path shouldn't change how the expression behaves simply because it happens to look like a projection.

I ran a [small benchmark](bench_test.go) using the same already-compiled expression and 109-byte input. Both methods produce exactly the same JSON output.

| Path | Time | Bytes allocated per call |
| --- | ---: | ---: |
| Projection | 3.4 µs | 184 |
| VM + JSON encoding | 8.0 µs | 1,264 |

For this little example, the projection took less than half the time and allocated about one-seventh as many bytes. Neither measurement includes compiling the expression. These are medians of three runs using Go 1.27.5 on an AMD EPYC 7763, Linux, with one logical Go processor. The [raw results and reproduction notes](reproduction.txt) include the exact benchmark and commands. Not every expression supports the projection path, and a larger or different input could change the result.

## How much of a language do we need?

If I want to compute a new field based on several values, or filter an array of objects, I'd rather write the expression naturally than change how I write it just to hit a fast path. The nice thing about the approach is that we can do that. We have a general language when we need it, and the compiler can spot a few particularly common cases.

I also wouldn't want an expression used inside a configuration file to behave like an arbitrary Go program. This runtime offers a limited set of operations over JSON with fixed size and nesting limits (for example, input and output are each limited to 256 KiB). It doesn't let expressions issue network requests or read application secrets from some global environment. We still have to decide what data we pass into it, and constrain how often or how much work the application asks it to do. These limits aren't a hard CPU-time deadline.

Sometimes the best way to optimize a general mechanism is to notice when it doesn't actually need to be general.

