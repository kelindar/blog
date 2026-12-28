---
title: "Measuring CPU Usage From Inside a Go Process"
date: 2026-12-28T15:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Monitoring, Operating Systems]
comments: true
draft: true
cover:
  image: img/cpu-sampling.svg
excerpt: "A look at the process library and why CPU usage is measured over a time interval rather than read like a memory counter."
---

If I'm writing a Go service, it's sometimes quite useful to have it report a few statistics about itself. For instance, how much CPU time it's consuming and roughly how much memory it's using.

We can read Go runtime metrics, but those aren't quite the same thing as asking the operating system about a process. What if the program uses memory or CPU time outside the Go runtime, for instance?

[kelindar/process](https://github.com/kelindar/process) is a tiny library for retrieving CPU and memory usage for the process that is currently running. It intentionally has a rather small interface:

```go
var cpu float64
var rss, vss int64

if err := process.ProcUsage(&cpu, &rss, &vss); err != nil {
    return err
}
```

It supplies a CPU percentage and resident and virtual memory measurements in bytes. It's not a process listing library; there isn't a PID argument.

## Why CPU usage needs time

A memory measurement is usually about how much memory the process has at some point in time. CPU usage, on the other hand, is a rate. The amount of CPU time a program has accumulated since it started doesn't tell us much about how busy it is right now.

Suppose we see that a process has accumulated 0.5 seconds of CPU time at one observation, and 1.3 seconds at the next. If those observations are one second apart, the process used 0.8 seconds of CPU time during that interval, or about 80% of one CPU.

![Two hypothetical samples one second apart. Total CPU time increases from 0.5 to 1.3 seconds, giving 0.8 seconds of CPU time per elapsed second, or 80 percent.](img/cpu-sampling.svg)

If the process's threads use two cores at once it can accumulate more than one second of CPU time during a second on the clock. A per-core percentage can therefore exceed 100%.

On Linux, the library reads the process's information from `/proc/<pid>/stat`. It accumulates the user and system CPU ticks and keeps a background sample, approximately once per second. The difference between consecutive samples gives us an estimate of current utilization. Calling `ProcUsage` does not force it to take a new CPU sample every time; it reads the cached percentage.

## Watching a process become busy

I tried a small test on Linux. First I let the process sit idle, then did a calculation in a loop for about three seconds, and then let it sit idle again. I called `ProcUsage` at the end of each of those phases.

| Phase | Reported CPU |
| --- | ---: |
| Idle | 1.0% |
| One busy Go goroutine | 94.0% |
| Idle again | 0.0% |

The busy phase was intentionally just one Go goroutine. It doesn't mean 94% of the entire machine was busy. It means the process's reported utilization was roughly equivalent to most of one CPU during the last sample interval.

The exact percentage can change with scheduling, other activity in the process and when the sample is taken. This isn't a benchmark of the library. It's just an illustration of what the counter reports. The [complete Go test](example_test.go) checks that the busy reading is higher than either idle reading. The [results and repro commands](results.txt) are included separately.

## A note on portability

The operating systems don't all expose this information in the same way. The library has separate implementations, for example using the proc filesystem on Linux, invoking `ps` on macOS, and reading performance counters on Windows. The last of these caches samples for a couple of seconds. I only ran the example on Linux, and I wouldn't assume every platform has exactly the same sampling interval or memory semantics.

There are also some assumptions in this rather old Linux implementation: the tick count is taken to be 100 per second, the resident-memory calculation assumes 4 KiB pages, and the stat file is split on whitespace. These assumptions deserve attention if I were using it with an unusual kernel or process name.

For monitoring a fleet of containers or gathering system-wide metrics I'd use a more complete monitoring library. And for understanding *where* CPU time is going inside Go, I'd use a profiler.

But it is quite handy to have a small self-reporting interface, especially when we want a coarse indication of how busy a service has become. The important bit is understanding what we're measuring: CPU utilization belongs to an interval, not to the instant we ask for it.
