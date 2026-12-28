---
title: Rolling Out a Feature Without Storing Every Assignment
date: 2026-12-28T14:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Expressions, Feature Flags, Hashing]
comments: true
draft: true
cover:
  image: img/rollout.svg
excerpt: "Using deterministic hash buckets to pick a rollout cohort and expand it without kicking out existing users."
---

Let's say we've built a new checkout flow and want to make it available to 10% of our users. We could generate a random number whenever someone opens the page, but then they'd potentially get a different checkout flow every time.

We could also generate a random assignment once and save it in a database. There is another way to do it which I quite like, especially if the application already has a stable user ID.

## Hash the ID

A hash function turns some data into a number. If we hash the same input with the same function, we'll get the same number again. Taking the remainder after dividing by 100 gives us a number between 0 and 99. Let's call this the user's bucket.

We can then put users with buckets 0 to 9 into the new checkout flow and everyone else into the existing one.

In [kelindar/expr](https://github.com/kelindar/expr), this is available as the `bucket` helper, so it can form part of an application-defined rule.

```text
bucket(this.id, 100, "checkout") < 10
```

Here `this.id` comes from our JSON input. The optional namespace ("checkout") becomes part of the value being hashed. The [implementation](https://github.com/kelindar/expr/blob/v0.1.1/assignment/assignment.go) serializes the input and namespace into canonical JSON, hashes it with XXH3 and takes the remainder.

The useful property isn't really the hash itself. It's the fact that we can calculate the assignment again without storing a record for every user.

## Expanding the rollout

Suppose everything looks good and we want to go from 10% to 30%. We can change the cutoff to 30 and leave everything else alone.

![The same 100 buckets are used at both 10% and 30%. The first 10 buckets remain selected, and another 20 become eligible.](img/rollout.svg)

We don't want to change the number of buckets, though. Hash modulo 100 and hash modulo 101 are different functions for our purposes; changing the divisor can reassign existing users.

For example, here's the Go side of the evaluation, with a rule compiled once and evaluated against a JSON input:

```go
rule, err := expr.Compile(`bucket(this.id, 100, "checkout") < 30`)
if err != nil {
    return err
}
enabled, err := rule.Bool([]byte(`{"id":"user-00001"}`))
```

The application still handles errors and decides what to do with a false result. It's worth keeping the expression itself separate from the application code that enables the feature.

## Trying 10,000 IDs

I generated 10,000 strings from "user-00000" through "user-09999". I evaluated the checkout rule at both cutoffs and also tested another namespace, "search", with the same 10% cutoff.

| Assignment | Number of users |
| --- | ---: |
| Checkout, 10% cutoff | 1,038 |
| Checkout, 30% cutoff | 2,974 |
| Search, 10% cutoff | 1,054 |
| In both 10% cohorts | 101 |
| Lost on expanding checkout from 10% to 30% | 0 |
| Changed on evaluating the same checkout rule again | 0 |
| Bucket changed when changing divisor from 100 to 101 | 9,914 |

The number of selected users isn't exactly 1,000 for the 10% rule. A hash distributes IDs across buckets, it doesn't count how many users have already been assigned. Likewise, different namespaces aren't disjoint: some users will happen to be selected for both features.

The last row counts changes in the bucket number, not necessarily changes in whether the user gets the new feature.

The important result for rolling out the checkout feature is the zero in the fifth row. Everyone who was already using it remained eligible when the threshold went up.

## What would I use this for?

This is handy for progressively enabling a feature when we don't want to maintain a list of everyone who's allowed to use it. A separate namespace for each feature gives us different assignments. A single namespace is useful if several changes should share the same cohort.

It isn't quite the same thing as an experiment management system. We still need to record exposures and outcomes if we're measuring how a change performs. If we want a precisely sized cohort, or to preserve assignments after changing hashing rules or user identifiers, a stored assignment may be preferable.

And because XXH3 is a non-cryptographic hash, this is not a method for checking authorization or preventing someone from choosing an ID that lands in a particular bucket. For feature flags, I'd use an ID that the application has already established, not arbitrary text someone sends us.

The [complete example](example.go) and [observed output](reproduction.txt) use Expr v0.1.1. The numbers are from the synthetic IDs above rather than a production rollout.
