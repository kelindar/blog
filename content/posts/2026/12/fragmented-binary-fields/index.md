---
title: "Reading Binary Fields from a Fragmented Stream"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, binary, io, networking]
description: "Why a typed binary field needs an exact number of bytes, even when an io.Reader returns smaller chunks."
comments: true
draft: true
cover:
  image: img/fragmented-fields.svg
---

One of those little things that can be surprisingly easy to miss when working with binary protocols is that reading from a stream is not quite the same as reading from a byte slice. If I expect a 32-bit integer, I need four bytes. But a call to `Read` with a buffer of four bytes isn't required to return four bytes.

Let's take a small example where this distinction becomes fairly obvious.

## A record with two fields

Suppose we have a record consisting of a 16-bit type and a 32-bit ID. There are no variable-length fields here, so the whole record takes exactly six bytes.

Here's how I can write the record using [kelindar/iostream](https://github.com/kelindar/iostream), a small binary reader and writer I built for Go.

```go
w := iostream.NewWriter(dst)
if err := w.WriteUint16(0x1234); err != nil {
    return err
}
if err := w.WriteUint32(0xa1b2c3d4); err != nil {
    return err
}
```

The bytes written are:

```text
34 12 d4 c3 b2 a1
```

The fixed-width integer methods in this package use little-endian encoding, so the least significant byte comes first. It's a useful habit to inspect an exact byte sequence like this when writing a protocol, particularly if another component written in a different language will need to decode it.

## A field isn't a read

Now imagine those six bytes arriving one at a time. The number of reads we need doesn't tell us where the fields begin or end. The first two bytes make up the type, and the following four make up the ID.

![Six bytes split into uint16 and uint32 little-endian fields. The fields are reconstructed from six individual reads; a missing final byte makes the last field incomplete.](img/fragmented-fields.svg)

For fixed-width fields, the typed reader handles this by getting the required number of bytes for each value before decoding it.

```go
r := iostream.NewReader(src)
kind, err := r.ReadUint16()
if err != nil {
    return err
}
id, err := r.ReadUint32()
if err != nil {
    return err
}
```

I made a small fixture implementing `io.Reader` that never returns more than one byte per call. Decoding the record with the code above gave me both original values in six reads from that source. In other words, six calls to the underlying `Read` method produced two complete fields.

On a real network, the number of reads can be quite different. The point is that the decoding works irrespective of those chunk sizes.

## What if the last byte never arrives?

I removed the final byte from the fixture and tried the same decoding code. The first field still decoded correctly, but the ID was incomplete.

The behavior is slightly different if the reader is created from a `bytes.Buffer`. The library has a shortcut for an in-memory buffer that can take a subslice directly rather than reading into a separate scratch buffer.

Here's what I observed with the two sources.

| Source | Result reading the ID | Reader offset |
|---|---|---:|
| Complete fragmented stream | Success | 6 |
| Five-byte fragmented stream | Unexpected EOF | 5 |
| Five-byte bytes.Buffer | EOF | 2 |

For the fragmented input, the reader consumed the three available ID bytes before finding the stream had ended. The in-memory reader saw that the requested four-byte field didn't fit in the remaining slice and left its offset unchanged.

The important part is that neither produced a valid ID. We shouldn't keep trying to read the rest of a record after that failure or assume that every underlying source leaves the reader at exactly the same position.

## When we need raw bytes

The typed methods aren't quite the same as the ordinary `Read` method on the reader. That method still behaves like a regular `io.Reader`. On my one-byte fixture, reading into a four-byte buffer returned one byte and no error.

When we need to fill the entire buffer, Go's standard library already gives us an operation for this.

```go
var field [4]byte
if _, err := io.ReadFull(r, field[:]); err != nil {
    return err
}
```

That works for any `io.Reader`, whether it comes from the binary reader, a file or a socket. If we've already wrapped a stream, we should keep reading through the same wrapper. It may have buffered some of the underlying bytes.

The [complete example](example.go) includes the writer, the fragmented reader and the short-record cases. The [reproduction details](evidence.txt) contain the exact six-byte payload and the output.

For fixed-width fields, I mostly just let the typed reader handle the byte order and the exact amount of data needed. The thing I don't want to lose when making the API more convenient is the error. A partially read field isn't an integer we should do anything with.
