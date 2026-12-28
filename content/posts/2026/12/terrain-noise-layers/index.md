---
title: Building Terrain with a Few Layers of Noise
date: 2026-12-27 22:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Procedural Generation, Noise]
comments: true
draft: true
cover:
  image: img/height-maps.svg
excerpt: "One layer of simplex noise gives us smooth hills and valleys. A few more layers at different scales make the terrain a bit more interesting."
---

Let's imagine we're generating a map for a game. We have some coordinates `x` and `y`, and we want a number at each location representing its elevation.

We could just generate a random number for each pixel, but neighboring pixels would have wildly different heights. So instead of hills and valleys we'd get thousands of little spikes.

## One layer of noise

Simplex noise gives us a value at a particular coordinate, and nearby coordinates generally have similar values. Given the same seed and coordinates we can evaluate it again and get the same result.

One thing I rather like about this is that we don't necessarily have to generate the whole map up front. We can evaluate only the part we need.

But if we just use one layer of simplex noise, the terrain tends to resemble a smooth collection of little hills. There isn't a huge difference in the size of the features in it. How can we add some smaller features while retaining the larger ones?

We can evaluate the same noise function several times, at different scales, and add the results together.

## Adding some detail

Here's a simplified version with two layers:

```go
s := noise.NewSimplex(42)
large := s.Eval(x, y)
small := s.Eval(2*x, 2*y)
height := (large + 0.5*small) / 1.5
```

The first layer determines the broad shape of the terrain. By doubling the coordinates in the second layer, we get features that are about half the size of the features in the first layer. We also multiply the second layer by 0.5, so those small features influence the height less.

Finally, we divide by 1.5, the sum of the two weights. That way, adding more layers doesn't simply multiply the height of our terrain.

Here's the same area sampled with one layer, and then with a few layers combined at different weights.

![Three height maps sampled with the same seed and coordinates, showing one octave, four octaves with gain 0.5, and four octaves with gain 0.8.](img/height-maps.svg)

The colors here are just a visualization of the height. We could decide that everything below a certain height is water, for instance, or use that height in a 3D mesh.

## Octaves, gain and lacunarity

This technique is commonly called fractal Brownian motion (fBM) and there's a function for it in my [noise package](https://github.com/kelindar/noise):

```go
fbm := noise.NewFBM(42)
height := fbm.Eval(2, 0.5, 4, x, y)
```

There are three things we can tweak.

* **Octaves**: the number of layers. Here we use 4.
* **Lacunarity**: how much to multiply the frequency for each subsequent layer. Here we double it every time.
* **Gain**: how much to multiply the weight for each subsequent layer. Here we halve it every time.

With these settings, the frequencies are 1, 2, 4 and 8 relative to the first layer. Their weights are 1, 0.5, 0.25 and 0.125. Those four weights add up to 1.875, which is what our implementation divides the final value by.

Now suppose we increase the gain to 0.8. The frequency of each layer is exactly the same as before, but the smaller details will have a stronger effect on the height.

![Normalized weights for four octaves. A gain of 0.5 gives the largest layer 53 percent of the total weight; at gain 0.8 it gets 34 percent.](img/octave-weights.svg)

I prefer to think in terms of what the resulting image should look like. If I want broad hills with a bit of texture, I'd use a relatively low gain. If I want more detail in the surface, I'd increase it.

## How much difference does that make?

For the figures above, I sampled a grid of 64 by 40 pixels with the same seed and coordinates, then mapped the noise values to heights between 0 and 255. One way to get a feel for how rough that surface is is to measure the difference in height between each pixel and the one next to it horizontally.

Here's the average of all those differences:

| Octaves | Gain | Average height difference |
| ---: | ---: | ---: |
| 1 | | 13.5 |
| 4 | 0.5 | 13.1 |
| 4 | 0.8 | 17.3 |

Adding three layers with a gain of 0.5 produced more fine-scale detail, but didn't increase the average difference in height in this example. This also makes sense since we're reducing the weight of the original layer as we normalize the sum. Increasing the gain to 0.8 made those fine-scale features stronger and gave us noticeably larger average differences between neighboring pixels.

This is just one small patch of terrain. The difference will depend on the coordinates we sample and their spacing as well. Here's the [example](example.go) and the [sample data and calculation](results.txt) for the images.

We also have to evaluate the noise function once for each octave. The [noise benchmarks](https://github.com/kelindar/noise/blob/57f5af2ebf9e794cd6239e6ef8e07a6bb7f73240/README.md#performance) show about 13 nanoseconds per sequential 2D simplex sample and 43 nanoseconds for the four-octave version on an i7-13700K. Those are the published benchmark numbers for the noise function itself, not the time to generate and render this map.

## Generating more than we need

One other thing to keep in mind is the resolution of the output. If the smallest features are much smaller than a pixel, we're spending time evaluating noise that the height map can't properly represent. It can also produce some strange-looking patterns because we're sampling it too sparsely.

In this example we take 16 samples per unit of the first layer's coordinates. By the fourth octave we're taking just two samples per unit of its coordinates. Going to the fifth octave would mean only one sample per unit at that scale.

I'd decide how much detail is actually useful for the application before adding more octaves. For a terrain mesh, that also means thinking about the distance between its vertices. Adding lots of tiny features to a mesh which doesn't have enough vertices to represent them isn't particularly useful.

The nice part is that we can adjust the number of octaves separately from their weight. We don't need another completely different noise function to get a different-looking terrain.
