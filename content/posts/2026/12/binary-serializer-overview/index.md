---
title: "A Small Binary Serializer for Go"
date: 2026-12-28T14:39:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Serialization, Performance]
comments: true
draft: true
cover:
  image: img/binary-layout.svg
excerpt: "A look at kelindar/binary, why a known Go type can make serialization simpler, and what we give up by leaving field names out of the payload."
---

Quite often I find myself serializing data between a couple of Go processes which I control. One example is exchanging messages between brokers in [Emitter](https://github.com/emitter-io/emitter). Both sides know what a message looks like, so sending the field names with every message seems a bit unnecessary.

This is the problem [kelindar/binary](https://github.com/kelindar/binary) is meant to solve. I wanted something about as simple to use as Go's JSON encoder, but with a compact binary representation of a known Go type.

## Encoding a Go type

Let's say we're sending readings from a sensor.

```go
type Reading struct {
    ID      uint32
    Sensor  string
    Active  bool
    Samples []uint16
}
```

The interesting thing here is that the Go type already tells us the fields, their order and how to interpret them. The encoder doesn't need to send this information.

Binary uses reflection to build a codec for a concrete Go type, and caches the codec so it can be reused. It encodes the exported fields of a struct in order, using compact integer representations and length prefixes for things of variable size (such as strings and slices).

![The Go struct supplies the order and types. The payload contains the ID, length-prefixed sensor name, boolean and count-prefixed array of samples.](img/binary-layout.svg)

Consequently, the decoder needs to know the type as well.

```go
data, err := binary.Marshal(reading)
if err != nil {
    return err
}

var out Reading
return binary.Unmarshal(data, &out)
```

The underlying package supports strings, booleans, numeric types, structs, arrays, slices, maps and pointers, including nested combinations of supported types. It doesn't encode arbitrary interface values by attaching their Go type names. Fields can also be omitted with the `binary:"-"` tag.

## How many bytes?

I encoded a reading with ID 42, the sensor name "room", the active flag set to true, and three samples (21, 22 and 23). I encoded the same Go value using the standard library's JSON encoder.

| Encoding | Size |
| --- | ---: |
| JSON | 60 bytes |
| Binary | 11 bytes |

That's 49 fewer bytes per reading. If we sent one million copies of that same small message, the raw payload would be about 60 MB of JSON compared to 11 MB of binary, excluding transport overhead.

The difference is quite easy to see when you look at those 11 bytes: one for the ID, one for the length of the sensor name and four for the name, one for the boolean, and one for the number of samples followed by the three sample values.

Both encoders decoded back to the original Go value in the test. These are actual payload sizes, not a throughput benchmark. The savings depend on the data; if the message is mostly a long string, removing its field name won't make nearly as much difference.

The library can also write straight into an `io.Writer` with `binary.MarshalTo(reading, writer)`. I find this useful when writing to a buffer that I already have, rather than creating another byte slice just to copy it elsewhere. The [complete Go test](example_test.go) also checks that the streaming form produces the same bytes. The [raw results, revision and commands](results.txt) are separate.

## When I wouldn't use this

The format's simplicity comes with a fairly important constraint: both ends have to agree on the field layout. Suppose we encode a struct containing two strings, `Left` followed by `Right`. If a receiver decodes it into a struct where those fields appear in reverse order, it will happily read the first string into `Right` and the second into `Left`. There are no field names on the wire to tell it that something is wrong. I reproduced exactly this behavior in the test.

There is support for explicitly versioned tagged unions and custom codecs, but the sequential format won't evolve a schema for you. If I'm exposing a public API, have several different programming languages involved or expect a lot of independently deployed clients, I'd usually prefer JSON or a format such as Protocol Buffers.

For internal Go messages with a known format, though, this is a rather nice property. We can leave the type information in the Go code, and put just the data on the wire.
