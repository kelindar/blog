---
title: "Storing a Conversation One Turn at a Time"
date: 2026-12-28T13:46:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, AI, Storage]
comments: true
draft: true
cover:
  image: img/turn-chain.svg
excerpt: "Store the new messages with a reference to the previous response, instead of saving the entire conversation after every turn."
---

A conversation with an agent is essentially a series of messages. If the agent needs the earlier messages to answer the next question, we can send the whole conversation every time. But the previous messages probably haven't changed.

The Responses API has another rather useful way of referring to them: a `previous_response_id`. Instead of sending all the messages, the client sends the new input and an identifier for the previous response. In [kelindar/llmux](https://github.com/kelindar/llmux), the application gets to decide how those references are stored.

## Saving a turn

Let's say we have a conversation with three user messages and three replies. We can save each turn separately, with a link to its parent.

![Three stored turns, each with one user message and one assistant message. Each later turn references the previous response.](img/turn-chain.svg)

There are two methods on the library's `Store` interface. The first, `Accept`, deals with accepting new work. It sees the new turn before any previous messages have been loaded. It can supply a `Finish` function to save the eventual result.

The second, `Load`, gives us a way to resolve the previous response ID into the messages that should precede the new input.

For example, the important part of `Accept` for our little store looks like this (omitting the error and retention checks):

```go
turn := cloneItems(req.Turn)
return chat.Acceptance{
    Finish: func(ctx context.Context,
        resp *chat.Response, err error) error {
        return save(turn, resp.Clone())
    },
}, nil
```

The point of `req.Turn` is that it's just the input from this HTTP request. The saved response includes the ID, parent reference and output items. We don't need to save the older input again.

This is why there are two different points in the interface: at acceptance we can reserve the operation; at completion we have the actual reply to persist. `Finish` can return an error, so a failed save doesn't have to look like a successful completion.

## How much are we actually saving?

I wrote a little fixture which uses JSON files as its store, and an agent which just counts how many messages it receives. There is no model involved. The client submits one new message each time, with the previous response ID.

Each turn constructs a new handler and store object, so the history has to come from the files, rather than the memory of the previous handler.

| Turn | Messages passed to the agent | New messages stored |
| --- | ---: | ---: |
| 1 | 1 | 2 |
| 2 | 3 | 2 |
| 3 | 5 | 2 |

At the end I reopened the store and loaded the last response's history. There were three JSON files containing six messages in total. If instead we kept a separate complete snapshot after every turn, those snapshots would contain 2 + 4 + 6 = 12 messages, including duplicates.

For 100 turns of one question and one reply, the same arithmetic gives 200 messages in separate turn records versus 10,100 messages across all full snapshots. These are message counts, not byte savings: metadata and the actual message sizes would determine the storage difference.

We still send the history to the agent in this example. Saving it once doesn't make the agent's context window smaller or reduce token consumption on its own.

## A few things I'd change in a real store

Loading the history means walking the parent references and putting the turns back in chronological order. If conversations are long, doing this for every call can become expensive. A real store could use checkpoints or a different indexing scheme.

The sample saves successful turns using temporary files and renames. It tests reopening, not process crashes or power loss. For real durability I'd use a database or a properly synchronized file store.

There are other application concerns as well. An ID isn't permission to read a conversation. The store has to authorize the parent reference against the caller, reject missing or invalid references, and handle concurrent requests or retries according to the application's rules. The fixture deliberately doesn't implement those production policies.

I quite like this separation because the protocol doesn't force us into a particular database. We can store each turn once and reconstruct whichever conversation we need.

[Complete example](example.go) | [Validation details](validation.txt) | [Library source](https://github.com/kelindar/llmux/tree/v0.5.0)
