---
title: "Was That Benchmark Actually Faster?"
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Benchmarking, Performance, Testing]
comments: true
draft: true
cover:
  image: img/intervals.svg
  alt: "Four timing ratio intervals, two on either side of the practical tolerance and two showing similar or uncertain results."
excerpt: "Two benchmarks can report exactly the same speedup and yet lead to very different conclusions."
---

Suppose I'm optimizing a piece of Go code and get 100ns per operation before the change and 94ns afterwards. Is my code faster? I would certainly like it to be, but how much do I trust those two numbers?

This is the problem that [kelindar/bench](https://github.com/kelindar/bench) tries to address. When comparing two benchmark runs, the library keeps the individual timing samples and tries to decide whether the difference between them is large enough to be useful.

## Two different 6% reductions

Let's take two sets of benchmark results. In both cases the median (the middle of the sorted timings) goes from 100ns to 94ns, but in the second case the timings vary much more.

I fed these synthetic timings directly into the library's comparison function. There's no actual code being timed here. I just wanted to see how it treats the same change with different amounts of noise.

| Comparison | New median | Conclusion |
| --- | ---: | --- |
| Stable measurements | 94ns | Faster |
| Noisy measurements | 94ns | Uncertain |
| Small, stable change | 98ns | Similar |
| Stable regression | 108ns | Slower |

The old median is 100ns in all four examples. Each comparison had eight timing samples before the change and eight afterwards. The library computed a confidence interval around the ratio of the two medians (the new time divided by the old time). A ratio of 1 means no change, and a ratio of 0.94 means 6% less time per operation.

![Intervals for the ratio of the new median to the old one. The first and last intervals clear the 5% tolerance; the second overlaps both thresholds and the third fits within the tolerance.](img/intervals.svg)

I find it useful to have a margin within which I don't care about performance changes. The default in Bench is a factor of 1.05 in either direction. For timing ratios this means anything from 1/1.05 (about 0.952) to 1.05. The margin is reciprocal because exchanging the before and after runs should also exchange the verdict.

If the entire interval is below the lower line, I'd call the new code faster. If it's above the upper line, it's a regression. If the interval fits entirely inside the margin, there's evidence that the difference is small enough not to worry about.

The interval for the stable 94ns case is 93.6% to 94.4% of the old time. The interesting case is the noisy one. Its observed median is still 6% lower, but the interval goes from about 75% to 124% of the old time. That leaves room for both a large improvement and a regression. I haven't learnt very much from that run.

## How much does resampling help?

Rather than assuming the timings follow a normal distribution, Bench draws samples with replacement from each set, computes the median of each draw and compares the two medians. It repeats this 100,000 times by default. That's the bootstrap part. It works on the logarithm of the ratio, so reciprocal changes are treated consistently.

Bench uses a bias-corrected and accelerated bootstrap interval (BCa) and widens it using bounds based on the sorted observations. Small samples can give an overly optimistic bootstrap interval, especially if many timings are equal. The wider bounds are deliberately conservative.

For instance, I also tried the same procedure with two timings before (99ns and 101ns) and two after (80ns and 82ns). The observed median dropped by 19%, but the result was still uncertain after 100,000 resamples. At the default 95% confidence level, Bench needs at least seven observations per group for its conservative bounds to be finite, even in a very clean run. More resamples don't create more measurements.

There is another small complication. Imagine that a machine gets busy halfway through the test and the timings remain high for the rest of the run. Those measurements might be related to one another. Bench checks for unusually long sequences on the same side of the median and, when it detects clustering, samples consecutive blocks rather than single values. It's a heuristic, not a guarantee that the remaining blocks are independent. I'd be careful with results from a machine under constantly changing load.

## Watching regressions in CI

Bench can also save the results for comparison against a subsequent run. It stores the timings and captures the environment, such as the CPU model, Go version and runtime settings. It measures a small calibration workload during sampling as well. If the environment changed, or the calibration results are not comparable, it reports an inconclusive result rather than trying to correct the timings by a guessed factor.

This makes it possible to assert a performance requirement in a test. For a benchmark with a previously saved baseline, the simplest version looks like this:

```go
bench.Assert(t, func(b *bench.B) {
    b.Run("lookup", func(i int) {
        lookup(i)
    })
}, bench.WithFile("baseline.gob"))
```

Here, `lookup` would be the operation we're actually testing. The baseline is created first with a normal, writable `bench.Run`. The assertion uses a dry run by default so it doesn't overwrite those measurements, and fails only on a supported regression. This is quite different from asserting that the test ran at a certain number of nanoseconds on a CI machine.

An uncertain result won't fail the assertion. If I need a conclusive comparison, I can inspect the `Report.Inconclusive` returned by `b.Run` and decide whether to retry or fail the job. The 95% confidence applies to a single comparison, not an entire benchmark suite, and a CPU calibration isn't a measure of every cache, memory or thermal effect. I'd still use a dedicated runner when a small regression is costly.

I still use ordinary Go benchmarks to investigate performance. For comparisons I want the extra information: have I seen enough to tell the difference, or do I need another run?

The library is at [github.com/kelindar/bench](https://github.com/kelindar/bench). The [test fixture](article_confidence_test.go) runs the actual comparison function with the synthetic observations above, and the [raw results and reproduction instructions](results.txt) include the intervals and source revision.
