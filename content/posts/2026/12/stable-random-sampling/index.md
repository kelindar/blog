---
title: A Random Sample You Don't Have to Store
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Hashing, Sampling]
comments: true
draft: true
cover:
  image: img/rollout-buckets.svg
excerpt: "If we pick a random bucket for each user based on their ID, we can increase the size of a rollout without changing who's already in it."
---

Let's say we're rolling out a new feature and want 10% of our users to see it. The next day we'd like to increase that to 20%, but we probably don't want the feature to disappear for half of the users who had access to it yesterday.

One way to solve this is to keep a list of the users who have access and add to it every time we change the percentage. But there's a rather nice way of doing this without storing the list.

## A random number for each user

A usual pseudo-random number generator gives us a sequence of numbers. If we initialize it with the same seed, we can generate the same sequence again. The problem is that the value we assign to a user depends on where they appear in that sequence.

Instead, let's calculate a number directly from the user's ID. We'll hash it and take the remainder after dividing by 100. That gives us one of 100 buckets, numbered from 0 to 99.

That's essentially what the `IntN` function in my [noise package](https://github.com/kelindar/noise) does.

```go
func enabled(userID uint64, percentage int) bool {
    return noise.IntN(42, 100, userID) < percentage
}
```

The number 42 here is our seed. As long as we use the same seed, ID and hashing algorithm, the user gets the same bucket. If we process the users in the opposite order, or from several machines, it makes no difference to their assignment.

To enable the feature for approximately 10% of our users, we enable buckets 0 to 9. To increase it to 20%, we enable buckets 0 to 19 instead.

![The occupied buckets widen from 0–9 to 0–19 as the percentage increases.](img/rollout-buckets.svg)

A user in bucket 7 still has access after we increase the percentage. A user in bucket 12 now has access too. And a user in bucket 81 still doesn't.

This works even if you're checking a single user and have no idea how many other users there are.

## How random is it?

Let's take 10,000 sequential user IDs, from 0 to 9,999, and calculate their buckets using the current implementation of `noise.IntN`. Here's how it works out:

| Rollout | Users with access | Previously enabled users kept |
| --- | ---: | ---: |
| 10%, seed 42 | 1,022 | |
| 20%, seed 42 | 1,996 | 1,022 |
| 20%, seed 43 | 1,996 | 215 |

The percentage is approximate for a finite set of users. We got 1,022 users rather than exactly 1,000 at 10%. But when we increased the threshold using the same seed, every one of those users kept the feature and another 974 got access.

When we changed the seed, 807 of the original 1,022 users lost access. Interestingly, the total number of users with the feature was identical.

![Comparing the two 20% rollouts, both have 1,996 users but the changed seed keeps only 215 original users.](img/rollout-overlap.svg)

These counts come from a [small reference calculation](bucket-check.js) of the integer hash in the [current noise implementation](https://github.com/kelindar/noise/blob/57f5af2ebf9e794cd6239e6ef8e07a6bb7f73240/noise.go). Here's the [equivalent Go example](example.go) and [reproduction details](reproduce.txt).

## A word about the seed

There's an interesting detail in the hash that I wouldn't overlook. It first combines the seed with the input using XOR, before mixing the bits. In this particular implementation, seeds 42 and 43 swap the assignments of adjacent integer IDs. For example, the first few buckets are:

| ID | Seed 42 | Seed 43 |
| --- | ---: | ---: |
| 0 | 28 | 41 |
| 1 | 41 | 28 |
| 2 | 72 | 87 |
| 3 | 87 | 72 |

Since our test contains complete pairs of adjacent IDs, both seeds happen to produce exactly the same set of bucket counts. They've simply assigned them to different users.

If we're running multiple experiments, I wouldn't assume that incrementing the seed creates statistically independent groups. For independent experiment assignments, I'd use a hash designed for that purpose with a stable encoding of both the experiment ID and the user ID, then check assignment overlap. Also, this is a non-cryptographic hash; I wouldn't use it to make security decisions or to hide assignments from someone who knows the algorithm.

For a gradual rollout, the important thing is simply to keep the seed and the definition of the user ID stable. Changing either of them (or changing the hashing implementation) may reshuffle existing users.

## Do we really need to store a list?

If we have a million users and want to enable the feature for 10%, an explicit list of 100,000 64-bit IDs needs about 800 KB just for the IDs. In practice we'd probably store them in some kind of index as well.

Or we can store a seed and a percentage and calculate the bucket whenever we need it. The [published noise benchmarks](https://github.com/kelindar/noise/blob/57f5af2ebf9e794cd6239e6ef8e07a6bb7f73240/README.md#performance) report about 4 nanoseconds per call on an i7-13700K, with no heap allocations, for bucketing sequential IDs into 100 buckets. That's just hashing an integer and taking the remainder, not fetching a user or evaluating the rest of a feature flag.

Of course, there are cases where we do need to store an assignment. We might need to remember when a user actually saw a feature, support overrides for individual users, or keep a historical record of an experiment. Calculating a bucket doesn't replace any of that.

But if all we're trying to do is give a consistent percentage of users access to something, I quite like how little code and state it requires. Make sure the users have stable IDs, and store the seed alongside the rollout percentage rather than choosing a new one on every deployment.
