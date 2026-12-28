---
title: "How Can a Process Use 1 GB of Memory and Only a Few Megabytes?"
date: 2026-12-28T14:12:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Linux, Memory, Performance]
comments: true
draft: true
cover:
  image: img/memory-mapping.svg
excerpt: "Virtual and resident memory measure different things. A 32 MiB memory mapping makes the distinction visible."
---

One of the more confusing things about looking at the memory usage of a process is that there are several quite different numbers.

I ran a tiny Go program on Linux, and it reported around 1,198 MiB of virtual memory and 2 MiB of resident memory when it started. How can the same process apparently use that much and that little memory at the same time?

## Reserving memory and actually using it

Virtual memory size (VSS, sometimes called VSZ) includes the ranges of virtual addresses mapped into the process. Those include not only pages that we've used but also ranges that haven't been backed by resident physical memory yet.

Resident set size (RSS) counts the resident pages. It includes memory used by the process outside its Go heap, such as memory mappings. RSS is not exclusively owned memory either, since some resident pages may be shared with other processes.

I wanted to see the difference without involving the Go allocator too much, so I used an anonymous Linux memory mapping.

```go
buf, err := syscall.Mmap(-1, 0, 32<<20,
    syscall.PROT_READ|syscall.PROT_WRITE,
    syscall.MAP_PRIVATE|syscall.MAP_ANON)
check(err)
```

This maps 32 MiB of anonymous memory into the process's virtual address space. We haven't actually written anything into it yet.

![The process initially maps 32 MiB of virtual memory without making the pages resident. After writing to each page, the mapping has around 32 MiB of resident memory as well.](img/memory-mapping.svg)

Linux normally supplies physical pages on demand for this sort of mapping. If we now write one byte into each page, we make the kernel provide backing memory for the pages. I used the operating system's page size to make sure I touched every page.

```go
for i := 0; i < len(buf); i += os.Getpagesize() {
    buf[i] = 1
}
```

With a page size of 4 KiB, there are 8,192 pages in that 32 MiB range.

## Watching the two numbers

There's a little package, [kelindar/process](https://github.com/kelindar/process), which is based on older Apcera code for retrieving process metrics. On Linux its `ProcUsage` function reads the memory figures straight from `/proc/<pid>/stat`.

```go
var cpu float64
var rss, vss int64
err := process.ProcUsage(&cpu, &rss, &vss)
check(err)
```

It reports the two memory figures in bytes. I took a sample before mapping the memory, after mapping it, after writing to the pages and after unmapping it.

Here are the changes relative to the initial sample from [three runs](validation.txt) using Go 1.27.5 on Linux.

| Step | VSS increase | RSS increase |
| --- | ---: | ---: |
| Map 32 MiB | 32 MiB | 0 MiB |
| Write to each page | 32 MiB | 32 to 32.1 MiB |
| Unmap | 0 MiB | Around 0.1 MiB |

So we got a 32 MiB increase in VSS without an increase in RSS, followed by a 32 MiB increase in RSS without changing VSS.

The small differences in RSS are to be expected. These counters describe the whole process, not just the anonymous mapping. Also, Linux's [documentation for the stat file](https://man7.org/linux/man-pages/man5/proc_pid_stat.5.html) notes that its resident-page count is approximate. This experiment tells us which number changes, rather than being a precise measurement of the bytes used by the mapping.

The package also returns a CPU percentage, but it isn't sampling CPU and memory in exactly the same way. On Linux it keeps a CPU estimate from periodic samples, while reading the memory values when we call `ProcUsage`.

## What would I put on a dashboard?

If I saw a process with a large VSS but a small RSS, I wouldn't conclude from VSS alone that it had used all that RAM. If I wanted to understand whether the Go heap was growing, I'd also look at the Go runtime's memory statistics.

One thing worth pointing out about this particular version of the process library is that it assumes 4 KiB pages and 100 clock ticks per second on Linux. It also uses a simple whitespace parser for the stat file. These assumptions are fine for the fixture I ran, with a simple process name and confirmed host settings, but I'd check them before using the package for monitoring on a different machine.

[Full example](example.go) | [Reproduction details and output](validation.txt) | [Linux implementation](https://github.com/kelindar/process/blob/69a29e249ec39e635cd4e42f96c227b6ef2f28d7/process_linux.go)
