---
title: Planning Actions Instead of Scripting Them
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Algorithms, Games]
comments: true
draft: true
cover:
  image: img/action-graph.svg
excerpt: "Give a game character a set of actions and a desired state, then let it figure out what to do and in which order."
---

Imagine we're making a little gardening game. We have a character that needs to water a plant. It has a watering can, a tap to refill it and an automatic sprinkler.

We could write a function that checks if the watering can is empty, refills it if necessary, waters the plant, and repeats this until the soil is wet enough. That would work. But what happens if running the sprinkler is quicker? Or if the character starts with a full watering can?

One approach I quite like for this sort of problem is goal-oriented action planning, or GOAP. Instead of specifying a sequence of actions, we describe what each action does, and we let a search algorithm decide which ones to use.

## Describing the world

In [kelindar/goap](https://github.com/kelindar/goap), we represent the state of the world using a few named values. For our example, let's use a soil moisture value and a watering can that is either full (1) or empty (0).

We start with dry soil and a full can. Let's say we want the soil moisture to reach 2, and we have the following three actions.

| Action | Requires | Changes | Cost |
| --- | --- | --- | ---: |
| Water | Full can, moisture below 2 | Moisture +1, empty the can | 1 |
| Refill | Empty can, moisture below 2 | Fill the can | 1 |
| Sprinkler | Dry soil | Moisture = 2 | 5 |

The numbers are just costs we've chosen for this example. We could use estimated time, energy or some other quantity, depending on what we want to optimize.

The library describes the requirements and effects as small expressions. Here's how we'd tell it about the world and the actions (the `action` helper is defined in the [complete example](example.go)).

```go
start := goap.StateOf("soil=0", "can=1")
goal := goap.StateOf("soil=2")
actions := []goap.Action{
    action("water", 1, []string{"can=1", "soil<2"},
        []string{"soil+1", "can=0"}),
    action("refill", 1, []string{"can=0", "soil<2"},
        []string{"can=1"}),
    action("sprinkler", 5, []string{"soil=0"},
        []string{"soil=2"}),
}
plan, err := goap.Plan(start, goal, actions)
```

Notice that our goal doesn't say anything about the can. We don't care if it's full or empty once the plant has been watered.

## Looking for a plan

If you've implemented pathfinding before, this should feel quite familiar. We're searching a graph, except that instead of moving between places on a map, we're moving between possible states of the world.

At each state, we look at the available actions and discard those whose requirements aren't satisfied. We simulate each remaining action by applying its effects to a copy of the current state. This gives us the next possible states.

![The search can reach moisture 2 by watering, refilling and watering again at cost 3, or by using the sprinkler at cost 5. Each state records soil moisture and the can's contents.](img/action-graph.svg)

We don't have to build this entire graph beforehand. We create new states as we consider the actions.

The planner uses an A* style search. It keeps possible states in a priority queue and considers the sum of two numbers:

- The cost of all the actions taken so far (often called `g`).
- An estimate of how far we still are from the goal (often called `h`).

For this library, the estimate is based on the differences between the values in the state and those in the goal. In our case, that's simply the difference between the current soil moisture and 2.

| State | Cost so far | Distance to goal | Sum |
| --- | ---: | ---: | ---: |
| Water once | 1 | 1 | 2 |
| Refill after watering | 2 | 1 | 3 |
| Water again | 3 | 0 | 3 |
| Use sprinkler at the start | 5 | 0 | 5 |

The lower scores are considered first, so we follow the three-action path before the sprinkler path. The planner returns the actions by tracing the parents of the chosen goal state.

This is why the sprinkler isn't necessarily the best option, even though it's only one action.

## Changing the cost

Now let's imagine the sprinkler is particularly efficient and costs us 1 instead of 5. We don't need to change the code that determines which actions to perform. We just change the cost of the sprinkler and let the planner run again.

| Sprinkler cost | Selected plan | Total cost |
| --- | --- | ---: |
| 5 | Water, refill, water | 3 |
| 1 | Sprinkler | 1 |

These are the exact costs for our small example; they aren't performance measurements. The [example program](example.go) checks the returned actions, applies the effects and verifies that the resulting state satisfies the goal.

There are a few caveats. This particular estimate of distance doesn't necessarily lower-bound the remaining cost if the costs and state values are on different scales. In another example, a cheap action might change a value by 100, making the numerical distance much larger than the actual cost of reaching the goal. An A* style search with such an estimate isn't guaranteed to return the cheapest possible plan in every case.

There's also a depth limit in the implementation. If it reaches that limit, it may return a sequence of actions without having met the goal. It's worth checking the result against the goal before relying on it.

Finally, producing a plan isn't the same thing as executing it. The world might have changed since we made the plan. If something has emptied our watering can, we need to check the next action's requirements again and possibly generate a new plan.

For relatively small game worlds, I find this a useful way of separating the list of things a character knows how to do from its decision about what to do next.

The code is available at [github.com/kelindar/goap](https://github.com/kelindar/goap).
