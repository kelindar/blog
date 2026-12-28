---
title: "A Small Noise Library for Procedural Generation in Go"
date: 2026-12-28T14:30:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Noise, Procedural Generation, Games]
comments: true
draft: true
cover:
  image: img/noise-signals.svg
excerpt: "Noise gives us reproducible patterns from a seed and some coordinates. Here's how to choose between a few different kinds of noise."
---

If we're generating a little world procedurally, it's quite convenient to be able to ask for the value at a position, without having to generate the entire world ahead of time.

The problem is that there are a couple of quite different sorts of random-looking patterns we might want. A texture made of grain is very different from a map in which we'd like neighboring cells to have similar heights.

[kelindar/noise](https://github.com/kelindar/noise) is a small Go library I built primarily for procedural generation. It provides a few ways of obtaining deterministic values from coordinates, and some methods for placing points throughout an area.

## Pick the pattern you need

A simple place to start is with one coordinate. We can pass the same coordinate to a white noise function and a simplex noise generator.

```go
const seed = uint32(12345)
s := noise.NewSimplex(seed)

x := float32(0.125)
grain := noise.White(seed, x)
smooth := s.Eval(x)
```

White noise in the library is based on hashing the coordinates together with the seed. Changing the coordinate can give us quite a different value, even when we move by a small amount.

Simplex noise instead combines contributions from the gradients around a point. The seed determines a shuffled table of gradients, but two points near each other tend to receive similar contributions. This gives us a fairly smooth signal as we move through space.

I sampled 64 points with the same seed and at the same coordinates, from zero to 7.875 in steps of 0.125.

![Actual samples of simplex and white noise along the same one-dimensional strip. Simplex changes more gradually; white noise is much more jagged for this particular set of coordinates.](img/noise-signals.svg)

One way of quantifying this is to take the absolute difference between each successive pair of values, then calculate their average.

| Noise function | Mean adjacent change |
| --- | ---: |
| Simplex | 0.19 |
| White | 0.80 |

There are 63 adjacent pairs in the experiment. The values are about four times as far apart on average in the white noise samples as in the simplex samples. This is an observed difference in that particular strip, at this spacing, not a universal factor or a performance comparison. The [complete example](example.go) produced the [underlying values](samples.csv).

White noise might make a rather nice input to a grainy effect. For a smoothly changing parameter, such as the brightness of a patch of a large texture, I'd start with simplex. Simplex supports up to three coordinates, so the same idea works in a plane or a volume.

## What else is in the library?

Sometimes a single smooth layer doesn't have quite enough detail. The library also provides fractal Brownian motion through `NewFBM`, which combines several differently scaled layers of simplex noise.

There are also ordinary deterministic random values, such as integers within a range, and sampling methods such as `SSI2` and `Sparse2` for producing well-spaced positions. They answer a different question: where to put things rather than what value to assign to every coordinate.

Those placement algorithms aren't a true Poisson-disk sampler. I'd choose the appropriate method based on what sort of signal or distribution I actually need, rather than using the same one for everything.

## Getting the same world twice

The other useful part of this is reproducibility. The same seed and the same coordinates give us the same answers within this implementation. In the example all 64 samples matched exactly when calculated again. Changing the simplex seed changed 62 of the 64 values.

I would preserve the original seed alongside a world, and keep the coordinate convention fixed. For example, integer coordinates and the floating-point representations of those coordinates needn't hash to the same white noise values. If the world must remain reproducible across software upgrades, I'd also pin the algorithm version.

The library is not intended for cryptographic randomness. The bit I find most convenient about these noise functions is that asking for the value at a distant position doesn't require walking through all the earlier positions.

[Complete example](example.go) | [Reproduction details](validation.txt) | [Library source](https://github.com/kelindar/noise/tree/v0.1.2)
