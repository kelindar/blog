---
title: "Packing Eight Boolean Fields into One Byte"
date: 2026-12-28T10:00:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [go, binary, serialization, data-structures]
description: "Using custom serialization to pack a small record into one byte while keeping a Go struct as the application representation."
comments: true
draft: true
cover:
  image: img/flag-packing.svg
---

A while back, I wrote about [kelindar/binary](https://github.com/kelindar/binary), a serializer I've used for exchanging messages in Go applications. Usually, we can simply define a struct, and the serializer figures out how to encode it.

Occasionally, though, we know a little more about a particular type than the serializer does, and can use that knowledge to make the representation smaller.

Let's say we have a record containing eight boolean flags. I'd probably want to keep the flags as booleans in my Go code since this makes them fairly easy to understand and use. But on the wire, a boolean really needs only a single bit.

## Packing the flags

Imagine that flags A, C and H are enabled. We can assign a bit to each flag, and turn them all into one byte.

![Eight boolean values are encoded from A at bit zero to H at bit seven, producing the byte 0x85.](img/flag-packing.svg)

We get the value 133 (or 85 in hexadecimal): bit 0 contributes 1, bit 2 contributes 4 and bit 7 contributes 128. The other flags are off, so their bits contribute nothing.

The underlying type in the application can still be the same struct.

```go
type Flags struct {
    A, B, C, D, E, F, G, H bool
}
type PackedFlags Flags
```

By default, the library encodes each of those boolean fields separately, as a byte. In this particular struct, eight flags therefore take eight bytes.

## Overriding the representation of a type

One way of providing our own encoding is to implement the standard Go interfaces `encoding.BinaryMarshaler` and `encoding.BinaryUnmarshaler`. This is useful when a type already knows how to turn itself into a byte slice.

Here's the encoding half of the example.

```go
func (f PackedFlags) MarshalBinary() ([]byte, error) {
    values := [...]bool{f.A, f.B, f.C, f.D, f.E, f.F, f.G, f.H}
    var mask byte
    for i, value := range values {
        if value {
            mask |= 1 << i
        }
    }
    return []byte{mask}, nil
}
```

The decoder does the reverse by testing each bit, and checks that it received exactly one byte. We can call the usual `binary.Marshal` and `binary.Unmarshal` methods for our type. The library notices these custom methods and uses them instead of inspecting the fields.

One detail worth knowing is that the serializer prefixes this custom byte slice with its length. Since our data is one byte, the resulting encoding is two bytes: `01 85`. That's useful when the encoded data is of variable size. In this case, however, we always know that it's exactly one byte.

## Controlling the wire format directly

The library also allows us to implement `GetBinaryCodec()` for more control. We return a codec which implements encoding and decoding directly against the serializer's writer and reader. Unlike the standard binary marshaling methods, the library doesn't add a length prefix.

In our example the codec writes one byte, and its decoder reads exactly one byte. If we use the type inside a larger record, the next field begins immediately after that byte. I've kept the full codec in the [example](example.go), since it's a bit longer than the actual packing logic.

Here are the results from encoding the same eight flag values in three different ways.

| Encoding | Bytes on the wire | Length |
|---|---|---:|
| Default struct | `01 00 01 00 00 00 00 01` | 8 B |
| MarshalBinary | `01 85` | 2 B |
| GetBinaryCodec | `85` | 1 B |

I also encoded the custom type in a struct with a second field containing the number 7. The bytes were `85 07`, and both fields decoded correctly. Both an invalid length in the first custom format and a missing byte in the second produced errors in the test.

These are actual encoded sizes, not Go struct sizes or heap measurements. A struct containing a hundred of these flag records would save a few hundred bytes by packing the flags, although the extra encoding and decoding work is unlikely to be worth worrying about unless this is a commonly used type.

## When I'd do this

I would start with the regular serializer. It's considerably easier to read a normal struct and let the library handle its fields. But for types with a fixed, well-understood binary representation, a custom encoding can make quite a bit of sense.

The important part to keep in mind is that we now own the format of this type. We have to agree which bit means what, keep that mapping stable, and handle invalid input. For the direct codec, we also have to make sure we read exactly as many bytes as we wrote. Otherwise the following fields in the enclosing record will no longer line up.

The [complete example](example.go) uses both customization mechanisms, and the [raw output](evidence.txt) shows the exact bytes.
