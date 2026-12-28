---
title: "Writing a Small Binary Protocol in Go"
date: 2026-12-28T15:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Serialization, Networking]
comments: true
draft: true
cover:
  image: img/message-layout.svg
excerpt: "A look at kelindar/iostream, explicit wire formats, and what happens when you buffer small writes to a stream."
---

Sometimes I don't want a serializer to figure out the format of a message from a Go struct. I'd rather decide exactly what goes into the stream, in what order and how it is encoded.

For instance, imagine that we have our own little protocol for communicating between processes. We want to send a message consisting of a one-byte type, a two-byte identifier and a string. We need the type to know what kind of message we're reading, but the rest of the layout is specific to that message.

This is the sort of thing [kelindar/iostream](https://github.com/kelindar/iostream) is useful for. It's a pair of small wrappers around Go's `io.Reader` and `io.Writer` with methods for reading and writing binary values.

## A format made of fields

Here's what writing a message could look like:

```go
func writeMessage(w *iostream.Writer, id uint16, text string) error {
    if err := w.WriteUint8(1); err != nil {
        return err
    }
    if err := w.WriteUint16(id); err != nil {
        return err
    }
    return w.WriteString(text)
}
```

The library writes the fixed-width integers in little-endian order, and prefixes the string with its byte length using a variable-length unsigned integer. It doesn't include a description of the message format.

![Two consecutive messages in a stream. The first is six bytes and the second is nine bytes, each with a type, ID, string length and string data.](img/message-layout.svg)

If we write message 42 with the text "hi", and then message 43 with the text "hello", we get exactly 15 bytes. The first message is six bytes and the second is nine. No separator is needed between them because the reader knows how to consume every field.

The complementary read methods return the type, identifier and string. Both wrappers have an `Offset()` method, so we can also see how far we've advanced into the stream.

## What is a stream doing here?

Unlike a serializer that returns a complete byte slice, the writer can send each field directly to an arbitrary destination. That could be a file, a network connection or a buffer. It also supports floats, signed and unsigned integers (fixed or variable width), booleans, byte slices, arrays and values implementing Go's binary or text marshaling interfaces.

One detail worth noting is that there isn't necessarily any buffering on the write side. In the message above, writing the string generates two writes: the length and then the bytes themselves.

I wrote the same two messages using a small counting wrapper around a buffer. Then I put a standard `bufio.Writer` between the binary writer and that buffer and flushed it after both messages.

| Destination | Underlying Write calls | Payload |
| --- | ---: | ---: |
| Direct | 8 | 15 bytes |
| Buffered, then flushed | 1 | 15 bytes |

The bytes produced in both cases were identical, and reading the two messages gave the original identifiers and strings with offsets of 6 and 15.

This isn't a measurement of network packets or system calls. It's the number of calls made to the underlying writer in this particular experiment. With a real network connection I would usually buffer a series of small fields, so the writes are less fragmented, but I'd also have to decide when the buffer should be flushed.

```go
w := iostream.NewWriter(bufio.NewWriter(conn))
if err := writeMessage(w, 42, "hi"); err != nil {
    return err
}
return w.Flush()
```

Here `Flush()` delegates to the underlying writer if it supports that operation. The [complete Go test](example_test.go) includes both messages, the two destinations and the reader. I've also included the [raw bytes, revision and repro commands](results.txt).

## When does this make sense?

The difference between this and something like [kelindar/binary](https://github.com/kelindar/binary) is largely about who determines the wire format. With Binary, the fields of a Go type determine what gets encoded by default. With iostream, we decide explicitly which fields to write and which methods to use for them.

That is particularly useful when implementing a protocol that someone else has specified, or when we need complete control over what goes into a binary file.

Of course, it means we're responsible for quite a bit ourselves. The two ends need to agree on the format, and we need to define versioning, limits on incoming message sizes, error handling and any checksums or authentication. Some read helpers allocate according to lengths from the stream, so I'd put appropriate validation around untrusted input rather than assuming the package implements a safe protocol on its own.

For a known binary layout, though, it's nice to write the encoding directly as a sequence of ordinary Go calls.
