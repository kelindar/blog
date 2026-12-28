---
title: "Serving Go Agents Through Standard AI APIs"
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, AI, HTTP]
comments: true
draft: true
cover:
  image: img/agent-routing.svg
excerpt: "Put the application behind a small HTTP handler instead of rewriting the agent for each client protocol."
---

There's a distinction between running an agent and exposing an API to a client. An agent might look up something in a database, run a model, or simply perform a calculation. The client just wants to send a request and get a response, often using an existing SDK.

I wrote [kelindar/llmux](https://github.com/kelindar/llmux) to separate those two things. It's a Go HTTP handler which accepts several AI client protocols and calls an agent implemented in the application.

## What does a model name identify?

In a conventional model API, we send a model name in the request. With llmux, the name is a target in a catalogue which the application implements. It can represent an entire agent, not necessarily a particular language model.

The catalogue has two operations: `List` describes the available agents, and `Load` finds the agent for a given name. The handler parses a request, asks the catalogue for the agent, and calls its `Run` function.

![Chat Completions and Messages requests reach one HTTP handler and a catalogue selects a Go agent using the model field.](img/agent-routing.svg)

## A very simple agent

To make this a little more obvious, let's build two rather silly agents. One converts text to uppercase and the other converts it to lowercase.

An agent for a single text message can look like this:

```go
upper := chat.AgentFunc(func(ctx context.Context,
    req *chat.Request, emit chat.Emit) (chat.Outcome, error) {

    text := req.Input[0].Content[0].Text
    return chat.Outcome{}, emit.Text(strings.ToUpper(text))
})
```

I'm deliberately keeping this example to a single text message; a real agent needs to handle the possible input shapes. The interesting bit is that there's nothing OpenAI- or Anthropic-specific in the function.

We attach the catalogue to a regular HTTP server:

```go
mux.Handle("/v1/", http.StripPrefix("/v1",
    llmux.New(catalog)))
```

The application still owns the HTTP server and its middleware. Nothing listens on a port just because we've constructed the handler.

I called both agents from two different API endpoints with the input "Hello", and tried a missing target on each.

| API | upper | lower | missing |
| --- | --- | --- | --- |
| Chat Completions | HELLO | hello | HTTP 404 |
| Messages | HELLO | hello | HTTP 404 |

The [example](example.go) checks the actual JSON responses, including their different shapes. It counted four executions of the two agents (two each), and no execution for either missing target. A request to `GET /models` returned the two catalogue entries.

Nothing here talks to a model or an external HTTP API. These are local requests to the handler, not latency or model-quality benchmarks.

## Where's the boundary?

The library deals with protocol decoding, validation, encoding and streaming. The application deals with the work: how agents are resolved, which users are authorized to call them, the actual inference or other computation, and any application data.

For more complicated agents, the same output callback can emit tool events as well as text. Optional integration points exist for storing Responses turns, serving MCP tools, and handling audio. These aren't services provided automatically by the handler, and the Responses adapter implements a compatibility subset rather than the whole upstream API.

In particular, a user being able to see a target in `List` isn't sufficient authorization to run it. The application should still enforce access in `Load` and its surrounding middleware.

If all we're doing is forwarding arbitrary requests to an upstream model provider, I'd probably use a proxy instead. llmux is useful when the operation behind that protocol actually belongs to our application.

[Complete example](example.go) | [Validation details](validation.txt) | [Library source](https://github.com/kelindar/llmux/tree/v0.5.0)
