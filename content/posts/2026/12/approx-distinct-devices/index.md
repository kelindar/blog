---
title: "Counting Distinct Devices Without Keeping Their IDs"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, approx, hyperloglog, data-structures]
description: "Estimating the number of different keys in a stream, and why forwarding every observation matters."
comments: true
draft: true
cover:
  image: img/cardinality.svg
---

Suppose we're receiving telemetry from a few thousand devices. Each device sends us a message every now and then, and we'd like to know roughly how many different devices sent us a message today.

We could put their IDs in a map and get the exact count by looking at the length of that map. The nice thing is that we get membership queries for free. The downside is that as the number of devices grows, so does that map, and we don't really need to remember the IDs if we're only reporting a count.

This is a different problem from counting how many messages we've received. One device sending us 100 messages still contributes just one to the number of devices.

## Getting an estimate from hashes

HyperLogLog is a neat way of estimating the number of distinct values. The idea is to hash each value and look at properties of the resulting bits. For instance, with uniformly distributed hashes, a long sequence of leading zero bits should be quite rare.

If we encounter one of these rare sequences, it tells us something about how many different hashes we've probably seen. However, looking at only the longest sequence we encounter would give quite a noisy estimate. So HyperLogLog divides the hashes into a number of groups by using some of the hash bits and maintains a small register for each group.

When we see the same hash again, it updates the same register with the same value. There is no additional information to store. This means that we can estimate the number of distinct keys without keeping all the keys themselves.

## The cardinality in TopK

In [kelindar/approx](https://github.com/kelindar/approx), the TopK structure has a HyperLogLog sketch built in (from [axiomhq/hyperloglog](https://github.com/axiomhq/hyperloglog)). We can query it via the `Cardinality()` method. Passing zero to `NewTopK` means that we don't retain any candidate strings, although the frequency sketch is still present.

```go
tracker, err := approx.NewTopK(0)
if err != nil {
    return err
}
for _, device := range devices {
    tracker.Update(device)
}
fmt.Println(tracker.Cardinality())
```

There's a subtlety in this implementation. The count-min sketch is updated first and only if one of its approximate counters changes does the hash get forwarded to the HyperLogLog sketch. It's an optimization for the top-K tracker, but for cardinality it matters: a new key that happens to hit existing counters may not get forwarded on its first appearance.

![A new device can be skipped by TopK's frequency-counter gate, while a standalone HyperLogLog receives every hash.](img/cardinality.svg)

## Trying it with two streams

I generated device IDs in a loop, then sent exactly the same IDs through a second time. The number of messages doubled, but the exact number of devices didn't change.

For comparison I also sent every hash directly to a standalone HyperLogLog of the same type used internally by TopK. Both used the same hash function.

Here are the results from three runs. The frequency sketch uses probabilistic counters, so its decisions can vary from run to run.

| Distinct devices | Messages | TopK cardinality estimate | Direct HyperLogLog |
|---|---:|---:|---:|
| 1,000 | 1,000 | 1,000 | 1,000 |
| 1,000 | 2,000 | 1,000 | 1,000 |
| 100,000 | 100,000 | 99,111–99,399 | 99,988 |
| 100,000 | 200,000 | 99,962–99,983 | 99,988 |

The first example is fairly boring, but the larger one is interesting. TopK's estimate gets closer to the actual count after the second pass, although we haven't actually introduced a single new device. Some previously skipped hashes are getting another chance to reach the cardinality sketch.

The standalone sketch, on the other hand, produces the same estimate on both passes. It's not exact (99,988 rather than 100,000), but inserting the same hashes again doesn't change it.

These are results for one fixed collection of synthetic IDs and three runs of the frequency counters. I wouldn't take the difference here as a general error bound.

## Which count would I use?

If I'm already using TopK to get the most popular devices or URLs, the accompanying distinct estimate can be useful for a rough picture of the traffic. If the distinct count is the main thing I care about, I'd feed every hash directly to HyperLogLog instead. That way we avoid having another approximate data structure decide which hashes it receives.

And if we need to know precisely how many subscribers to bill, or whether a particular subscriber has been seen, we should use something exact. An estimate of the size of a set isn't the set itself.

The [full example](example.go) includes both approaches, and the [raw results](evidence.txt) include all three runs.
