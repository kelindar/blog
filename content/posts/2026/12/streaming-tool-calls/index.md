---
title: "Streaming a Tool Call Through Three Different APIs"
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, AI, Streaming, APIs]
comments: true
draft: true
cover:
  image: img/tool-stream.svg
excerpt: "A tool call arrives in several pieces over a stream. How can the same Go agent talk to clients that expect different events?"
---

One of the things that becomes a bit tedious when implementing an agent in Go is dealing with different client protocols. The client might speak OpenAI Chat Completions, Responses or Anthropic Messages.

The underlying operation is often much the same. Let's say our agent wants the client to look up a book. Conceptually, it needs to request a function named `lookup` with a bit of JSON as its arguments.

## What if the arguments arrive in pieces?

When streaming a response, the arguments quite often don't arrive as a complete JSON document. For example, we could receive these two fragments:

```text
{"title":
"Dune"}
```

Neither fragment is a valid JSON document on its own. We have to keep track of which call it belongs to, append the pieces, and know when the arguments are complete.

I find it easier to think in terms of a few events, without thinking about any particular HTTP response format.

In [kelindar/llmux](https://github.com/kelindar/llmux), an in-process Go agent has a single event callback, `Emit`. For a tool call we can start the call, emit a few argument deltas and then mark the call as done.

![A Go agent emits a tool-call start, two argument fragments and a done event. The protocol encoders represent the same call as a Chat Completions tool call, Responses function call or Anthropic tool use.](img/tool-stream.svg)

Here's a rather simple agent that does exactly that:

```go
for _, event := range []chat.Event{
    chat.ToolStart("call_1", "lookup"),
    chat.ToolDelta("call_1", `{"title":`),
    chat.ToolDelta("call_1", `"Dune"}`),
    chat.ToolDone("call_1"),
} {
    if err := emit(event); err != nil {
        return chat.Outcome{}, err
    }
}
return chat.Outcome{StopReason: chat.StopToolCall}, nil
```

Notice that the call ID stays the same. It identifies the call, whereas the tool name identifies the function. If we call the same tool twice, these should be two different calls.

## One call, different responses

I ran the function above through all three HTTP handlers using a [local Go example](example.go), without calling a model or running a real book lookup. In each case I requested streaming and provided the client tool definition.

The client can recover the same call from all three streams, but the format of the messages varies.

| Protocol | Stream records |
| --- | ---: |
| Chat Completions | 5 |
| Responses | 9 |
| Anthropic Messages | 7 |

I counted the Server-Sent Events data records, including the terminal records. The number of messages isn't a measurement of how fast any of the APIs are. Each stream has precisely two non-empty argument fragments.

The way we associate a fragment with a call differs, too. Chat Completions uses the tool call index. Responses sends a `response.function_call_arguments.delta` event with an item ID. Anthropic sends an `input_json_delta` with a content block index. The event opening the call tells the client how to map these identifiers back to the original function call.

The example reconstructs the arguments from the actual emitted events, checks the call ID and name, and parses the result as JSON. All three yield `{"title":"Dune"}`.

There's a nice difference between the semantics of the agent and the semantics of the stream. We emitted four events in the agent. The protocol still needs its own start and end messages around those events. This makes it possible to implement the agent independently of how each client expects its response to be streamed.

## Who actually runs the tool?

All of this only requests a tool call. The agent isn't looking up a book yet.

A client can use the assembled arguments and its own tool definition to decide which function to run. It should validate those arguments, and check any required permissions, before it runs the function. If we instead want to run a tool inside the agent, that's an implementation detail of the agent and doesn't need to become a client tool call.

In this example the catalog explicitly declares that the agent supports client tools. The library's default agent capability doesn't allow handing off arbitrary functions to a client.

As for the event callback, it's serial. If different goroutines produce tool arguments, they need to coordinate how those events are emitted. We also have to stop when `Emit` returns an error.

The experiment here tests how three protocol encoders represent the same tool call. It doesn't measure model inference time or prove support for the entire API of any provider. In particular, the Responses endpoint implements a compatibility subset.

The bit I like about doing it this way is that my agent only needs to express what it's doing. The HTTP encoders handle the different details of the wire format.

[Complete local example](example.go) | [Reproduction details and raw streams](validation.txt) | [Library source](https://github.com/kelindar/llmux/tree/v0.5.0)
