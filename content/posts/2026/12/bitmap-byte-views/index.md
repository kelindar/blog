---
title: "Turning a Bitmap into Bytes Without Copying"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, bitmap, data-structures, serialization]
description: "Sharing a bitmap's backing memory with a byte slice, and knowing when an independent snapshot is needed."
comments: true
draft: true
cover:
  image: img/views.svg
---

A bitmap in [kelindar/bitmap](https://github.com/kelindar/bitmap) is really just a slice of 64-bit integers. This makes it fairly straightforward to save to a file. We already have the data laid out in memory, so why not write it as it is?

In Go, however, a slice of integers isn't a slice of bytes. Normally, if we want to convert a sequence of integers into bytes, we'd allocate a new buffer and encode each value into it.

For a bitmap, I quite like having the option to skip this step.

## Two ways of looking at the same memory

Suppose we have a bitmap containing the numbers 2 and 65. The first bit is in the first 64-bit word, the second is in the next one. Our data is 16 bytes long.

`ToBytes()` gives us a byte slice pointing to the same memory. `FromBytes()` does the reverse: given a suitably backed byte slice with a length divisible by eight, it gives us a bitmap view of it. Internally the library uses `unsafe.Slice` for this.

```go
var bits bitmap.Bitmap
bits.Set(2)
bits.Set(65)

raw := bits.ToBytes()
view := bitmap.FromBytes(raw)
```

Note that we haven't made another copy of our data at this point. We have two ways of looking at the same 16 bytes.

![The bitmap and its byte view share the same memory, whereas a cloned snapshot lives in a separate buffer.](img/views.svg)

That means we have to be a little careful with it. If we call `bits.Set(3)`, we're updating a bit in the existing backing array, and the other bitmap view sees the change as well. The library documents that we should not modify the raw bytes.

This is useful if we're reading or writing data synchronously while we own that buffer. If however we're handing it to another goroutine or want to take a snapshot that stays the same after the original bitmap changes, we should make a copy instead.

```go
snapshot := bitmap.FromBytes(bytes.Clone(raw))
bits.Set(3)

fmt.Println(view.Contains(3))     // true
fmt.Println(snapshot.Contains(3)) // false
```

The copy costs 16 bytes of data in this example. For a bitmap containing a million possible IDs, that's 125,000 bytes of words. Avoiding unnecessary copies can make a difference when repeatedly moving large bitmaps around. But if we need independence, there's no way around actually storing the bytes somewhere else.

Also, if our bitmap grows, it might allocate another array. A previously obtained view is not guaranteed to keep tracking the bitmap's current storage indefinitely.

## Writing bitmaps to a stream

There's another small issue if we want to save several bitmaps to the same file: how do we know where one bitmap ends and the next begins?

The library provides `WriteTo` and `ReadFrom` for this. Each record starts with a four-byte length header (big endian), followed by the raw words. The header tells the reader how much data to read.

I tried writing the original bitmap (now three set bits) and the snapshot (still two set bits) into one buffer, then reading the two bitmaps back.

| Record | Data | Header | Total |
|---|---:|---:|---:|
| Original bitmap | 16 B | 4 B | 20 B |
| Snapshot | 16 B | 4 B | 20 B |
| Both | 32 B | 8 B | 40 B |

Both bitmaps were read back with the expected counts, and the reader had no bytes left. The [example](example.go) checks this along with the aliasing behavior. The numbers are lengths of buffers and records, not measurements of memory allocated on the heap.

I would use this format for trusted data where producer and consumer agree on the representation. The words themselves are stored in native byte order, not a portable canonical endianness. A raw view also requires appropriately aligned backing memory on the target architecture. For an external protocol, I'd define the byte order and length limits explicitly instead of passing arbitrary input to these conversion routines. In particular, the framed reader can allocate based on a length in the input.

The nice part about having both APIs is that we can choose whether we want to view data in memory or read and write records to a stream. The important distinction is whether we own that memory, or are merely borrowing it.

The [complete example](example.go) and [test output](evidence.txt) are available here.
