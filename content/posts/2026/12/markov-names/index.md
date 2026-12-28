---
title: Making Up Names with a Small Markov Model
date: 2026-12-28T16:24:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Algorithms, Procedural Generation]
comments: true
draft: true
cover:
  image: img/transitions.svg
excerpt: "A little generator that learns which letters tend to follow one another."
---

Let's say we're building a game with a procedurally generated map. We need names for the towns, but strings like `XQ7Z` don't really look like town names. We could pick names from a list, although it'd be nice if the game could make up some new ones too.

A small Markov model can do a surprisingly decent job at this. The idea is to learn what letter tends to follow a short sequence of letters in a set of existing names.

## A model with two letters of memory

I have a little experimental [Markov model library in Go](https://github.com/kelindar/markov), a port of Martin Evans' [Marvellous Markov Models](https://github.com/martindevans/MarvellousMarkovModels).

Instead of using a long list of real names, let's start with four observations so we can do the arithmetic by hand.

```go
builder := markov.New(2)
builder.Teach("mara", "mara", "mari", "tara")
model := builder.Build()
```

The number two means that the generator will look at the last two letters to decide what comes next. In this case the model can start with `ma` (three observations) or `ta` (one observation). Both are always followed by an `r`.

The interesting bit happens once we get to `ar`. In our four observations, an `a` follows `ar` three times, and an `i` follows it once. It doesn't matter how we got to `ar`, since the model only remembers those two letters.

![A transition diagram showing how ma and ta both lead to ar, which chooses a with probability 3/4 or i with probability 1/4. Both ra and ri end the name.](img/transitions.svg)

Now the model can make up `tari`, even though it hasn't seen that name in the observations. It can choose `ta` with a probability of 1 in 4, then choose `i` after `ar` with a probability of 1 in 4. That gives `tari` a probability of 1 in 16, or 6.25%.

## What happens if we remember more?

Let's generate a few names. We can pass a Go random number generator to the model, which makes an experiment like this quite easy to repeat.

```go
rng := rand.New(rand.NewSource(42))
name := model.Generate(rng)
```

I generated 10,000 names using the same four observations, first with two letters of memory and then with three.

| Name | 2 letters | 3 letters |
| --- | ---: | ---: |
| mara | 5,568 | 4,955 |
| mari | 1,914 | 2,450 |
| tara | 1,896 | 2,595 |
| tari | 622 | 0 |

With two letters, 622 of the 10,000 names are `tari`. That's 6.22%, quite close to the probability we calculated. With three letters, we don't get a single `tari`. The three-letter context `tar` was only ever followed by `a`, so the model has no reason to try `i`.

With a longer memory, the generated names tend to stick closer to the examples. With a shorter memory, more paths meet and we get more opportunities to make up new words. For town names I'd play with this number and see which outputs I actually like.

## A small word generator

There are a few things to keep in mind about this implementation. It learns from lowercase strings and slices by byte rather than by Unicode character, so the little exercise here deliberately uses ASCII. It also represents the end of each observation as a possible transition. More complicated observations could create cycles, so it's worth noting that `Generate` doesn't have a maximum output length. This experimental library is good for playing with the idea; I'd add a length limit and handle Unicode before using it with arbitrary input.

The counts above are from Go 1.27.5 with seed 42. They're not timings or claims about the quality of generated names. The idea I quite like is that there is no dictionary of the output names, only tables of what comes next. Change the observations and the tables change with them.

[Complete example](example.go) | [Module](go.mod) | [Checksums](go.sum) | [Validation details](validation.txt) | [Library source](https://github.com/kelindar/markov)
