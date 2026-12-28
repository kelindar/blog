---
title: Counting with a Single Byte
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Data Structures, Probability]
comments: true
draft: true
cover:
  image: img/counter.svg
excerpt: "An 8-bit counter can estimate tens of thousands of events. Let's have a look at how it works and how much accuracy we give up."
---

A byte can represent 256 different values, so one would think the most events we can count with a byte is 255. But do we actually need to know the exact number of events?

Imagine we have a million products and we want to keep track of how often each one has been viewed. For a rough popularity score, it probably doesn't matter whether a product has been viewed 10,000 or 10,100 times. Could we use a smaller counter at the expense of some precision?

This is the idea behind Robert Morris's approximate counting algorithm, which I've implemented in [kelindar/approx](https://github.com/kelindar/approx).

## Count less often

Instead of storing the number of events directly, we store a number `c` which represents a position on a curve. The further along the curve we are, the larger the distance between consecutive estimates.

For example, in my 8-bit implementation, moving from state 10 to 11 increases the estimate on this curve by about 1.4, before rounding to an integer. Moving from 100 to 101 increases it by about 24.

![The same one-byte counter stores a state, not the event count. The gap between consecutive estimates increases as the state grows.](img/counter.svg)

We don't want to add 24 to the estimate every time we observe an event, since we would end up with a much larger count. Instead, we only advance about once every 24 events. The rest of the time we do nothing.

More generally, if moving to the next state increases our estimate by 100, we advance with a probability of 1/100. Before rounding or hitting the limit of the counter, the estimate grows by one per event on average, even though most events leave the counter unchanged.

Here's roughly what happens inside an increment:

```text
if random() < probability[c] {
    c++
}
return estimate[c]
```

The implementation doesn't calculate an exponential or divide anything on every call. Both the probabilities and the estimates are precomputed in lookup tables. We just look up the probability, generate a random number and sometimes increment the counter.

## How accurate is it?

Let's say we observe 10,000 events and count them with both the 8-bit and 16-bit versions. If we repeat this many times, we'll get a different estimate on almost every run.

We can actually calculate the distribution of the possible estimates without running a random experiment. Start with all the probability at state zero. For each event, some of the probability stays at the current state and the rest moves to the next state, according to the probabilities in the lookup table.

Here's what this calculation gives us for 10,000 events:

| Counter | Middle 90% of estimates | Average error |
| --- | ---: | ---: |
| 8-bit | 7,991 to 12,090 | 10.0% |
| 16-bit | 9,841 to 10,160 | 0.8% |

In other words, about nine times out of ten, the two-byte counter should give us something between roughly 9,840 and 10,160. The one-byte version has a much wider range. The average error is the average distance from the true count, expressed as a percentage.

![The middle 90% of modeled estimates around a true count of 10,000. The two-byte counter stays much closer to the true count.](img/accuracy.svg)

These are calculated estimates, not results from one random run. They aren't guarantees for individual counters. I've calculated the distribution using the transition probabilities and integer estimates from the [implementation](https://github.com/kelindar/approx/blob/667224bf7a07b62af55e43be95d8b21bcc976e3c/count.go), assuming independent uniform random numbers. Here's the [small program](model.js) that computes the table.

There's a catch though. Once the 8-bit counter reaches state 255 it cannot advance any further. Its largest estimate is 101,681. In the same probabilistic model, almost half the counters have already reached that state after observing 100,000 events. I wouldn't use the 8-bit version if I expected to regularly reach 100,000 events. The 16-bit counter has considerably more headroom, with a maximum estimate of about 1.38 billion.

## How much memory do we save?

If we know each product's position in a slice, we can store the counters directly in an array. For a million products, the actual counter values take:

| Counter | Memory |
| --- | ---: |
| uint64 | 7.63 MiB |
| approx.Count16 | 1.91 MiB |
| approx.Count8 | 0.95 MiB |

That's eight times less storage for the one-byte counters compared to storing exact 64-bit integers. Of course, if we know our exact counts fit in a `uint32`, we can use four bytes instead.

The library has shared lookup tables, which take roughly 771 KiB on a 64-bit machine. We only need one copy of those tables, regardless of how many counters we create. So this is much more interesting if we have a lot of counters. And if we still need a map to associate every product ID with an index, its memory needs to be accounted for separately.

The API is rather simple. Each `Count8` starts at zero:

```go
var views approx.Count8
for i := 0; i < 10_000; i++ {
    views.Increment()
}
fmt.Println(views.Estimate())
```

If you'd like to see both counters side by side, here's the [full example](example.go). Note that the individual `Count8` and `Count16` counters aren't safe to update from multiple goroutines at the same time. There's also a `Count16x4` which packs four 16-bit counters into an atomic 64-bit integer.

I wouldn't use an approximate counter for billing or inventory, where being off by a few percent is a real problem. For things such as keeping track of which data is frequently accessed, a small estimate can be quite useful. And if I need to distinguish two counts that are close together, I'd probably use the 16-bit counter or an exact count.
