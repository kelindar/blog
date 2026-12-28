---
title: "When a Planner Returns an Unfinished Plan"
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Algorithms, Games]
comments: true
draft: true
cover:
  image: img/partial-plan.svg
  alt: "A 120-action plan stops after 100 actions, with 20 shipping steps remaining."
excerpt: "A plan without an error hasn't necessarily reached its goal. Here's a small example of what happens when an action planner hits its depth limit."
---

Imagine we're making a little warehouse simulation. A character needs to pack and ship 60 parcels. It can pack one parcel at a time and start shipping once all 60 are packed.

We can represent the world with two counters and give the character these two actions using [kelindar/goap](https://github.com/kelindar/goap).

| Action | Requires | Changes |
| --- | --- | --- |
| Pack | Fewer than 60 packed | Packed +1 |
| Ship | 60 packed, fewer than 60 shipped | Shipped +1 |

The shortest plan takes 120 actions. There isn't another route in this example. The interesting part is what happens when we ask the planner to find it.

## Limiting the depth of the search

An action planner searches through possible future states of the world. Every action can lead to a new state. If we give the planner a lot of possible actions, the number of states it has to consider can grow quickly.

The implementation currently has a depth limit of 100 actions. When it takes a state at that depth from the search queue, it returns the path to that state. It doesn't return an error for reaching the limit, and it doesn't first check whether the goal was reached.

![The planner can pack all 60 parcels but reaches its depth limit after shipping 40 of them. Another 20 shipping actions are needed.](img/partial-plan.svg)

I tried the planner with four inputs. In the last case I removed both actions so there was no way to move beyond the initial state.

| Goal | Actions returned | Error? | Goal reached? |
| --- | ---: | --- | --- |
| 60 packed, 30 shipped | 90 | No | Yes |
| More than 29 shipped | 90 | No | Yes |
| 60 packed, 60 shipped | 100 | No | No |
| 60 packed, 60 shipped (no actions) | 0 | Yes | No |

Notice that the 100-action result looks successful if we only check the error. It leaves 20 parcels unshipped.

The depth limit isn't a time limit. The search may have to examine many branches before reaching depth 100. Also, the first state at the limit is not necessarily the best partial plan out of all the states in the search queue. In our example, the only interesting path is a straight line.

## Checking where the plan leads

How can we tell if we received the complete plan? We already have the information needed to check it. Each action describes its requirements and effects, so we can apply them to a copy of the starting state and compare it with the goal.

```go
actual := start.Clone()
for _, action := range plan {
    req, changes := action.Simulate(actual)
    ok, err := actual.Match(req)
    if err != nil || !ok { panic("invalid action") }
    if err := actual.Apply(changes); err != nil { panic(err) }
}
ok, err := actual.Match(goal)
```

For brevity, this example panics if an action fails validation. In an application we would return the error. After replaying the plan, `actual.Match(goal)` tells us if this plan really gets us where we want to go. The [complete example](example.go) checks every action and validates the final result, and the [output](reproduce.txt) shows the four cases above.

This is also useful when the goal is a condition rather than an exact set of values. If our goal is `shipped>29`, for instance, we only need to satisfy that condition. We don't need the final state to equal the goal object.

## What to do with a partial plan?

In a little warehouse game, doing some of the work and then asking for another plan could be perfectly fine. We can use the new world state as our starting point.

But if the character must finish a task before spending any resources, replaying the plan is a useful check before we begin. A partial sequence of actions might leave the character somewhere we don't want it to be.

An error tells us the search failed to find a plan or couldn't evaluate one of the rules. The absence of an error isn't enough to tell us we can complete the task. I'd make that decision based on the final simulated state and still check the action's requirements during actual execution, since the world can change between planning and execution.
