---
title: When Your Binary Format Needs a New Field
date: 2026-12-28T00:30:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Serialization, Protocols]
comments: true
draft: true
cover:
  image: img/tagged-record.svg
excerpt: "A small version tag and a length let old Go readers skip a document format they don't understand."
---

One of the nice things about a simple binary format is that we don't have to store the name of every field. If we know we're reading a string followed by an integer, we can just read the two values in that order.

The catch is that both sides need to agree on exactly what comes next. This is quite easy to overlook when rolling out a change to two different services.

## The problem with a new field

Let's say we're sending a note with a title and a sequence number. In [kelindar/binary](https://github.com/kelindar/binary), the title is stored as its length followed by the actual bytes, while the sequence number is stored as a variable-length integer.

Suppose the title is `"hi"` and the sequence number is 7. That's four bytes: the string length, two letters, and the number.

Now we'd like to add a body to our note. We insert a string containing `"world"` between the title and the sequence number. The new format has ten bytes. An old reader, however, still expects an integer immediately after the title. It reads 5 (the length of the new string), rather than 7.

![A new string inserted into a sequential binary record shifts the position of the following integer. The old reader sees the length of the new string as its sequence number.](img/sequential-record.svg)

This is a rather unpleasant failure because decoding can succeed while giving us the wrong value. There are no field names in this format to tell us that the two programs disagree.

## A tag and a length

If we think we'll want to change the representation of a note later, we can wrap the note in a small tagged union. Each version of the format gets a unique number.

```go
type Notes struct {
    V1 *NoteV1 `binary:"1,union"`
    V2 *NoteV2 `binary:"2,union"`
}
```

Here, `NoteV1` contains a title and `NoteV2` contains both a title and a body. The union only allows one of the pointers to be set at a time.

On the wire, the library writes the version number, the length of its encoded body, and then the body itself. Both numbers are unsigned varints. An older reader doesn't need to know the contents of a version it doesn't recognize. It can consume the specified number of bytes and carry on.

![The tagged version has a version number and body length before the fields. The old reader skips the entire nine-byte body and still reads the correct sequence number.](img/tagged-record.svg)

Notice that we've also kept the sequence number outside the union. Old readers can still see that number, even when they can't interpret the note.

For example, a V2 writer and a V1 reader can exchange the same outer record. Once the old reader has decoded it, the V1 pointer is nil and the sequence is still 7. The [complete Go example](example.go) demonstrates this as well as reading an old note with the newer code.

## What does this actually cost?

For these particular values, we can calculate the byte sizes directly:

| Note | Sequential | Tagged | Extra |
| --- | ---: | ---: | ---: |
| V1, title "hi" | 4 | 6 | 2 |
| V2, title "hi" and body "world" | 10 | 12 | 2 |

These numbers include the one-byte sequence number in both formats. The price of putting a version and a boundary around our note is two bytes in these examples. If we were sending one million such notes, that would be two million extra bytes, or about 1.9 MiB, before any network overhead or compression.

The length of a varint depends on its value. At 128, a length or tag needs two bytes instead of one, so the framing isn't always exactly two bytes. This is a wire-size calculation, not a throughput benchmark. The [reproduction notes](reproduce.txt) include the expected byte sequences and a runnable check against the library.

## What happens to an old note?

With this approach, adding another version doesn't change the meaning of any existing version number. A new reader can recognize both V1 and V2. I would normally convert V1 to the current representation in application code, perhaps filling in the new body with an empty string.

There is an important distinction here. An old reader skipping a new version is not the same thing as understanding it. If the old service needs the contents of the note to do its job, then skipping is not enough. We'd need to update the readers before writing the new version, or keep writing V1 until the rollout is finished.

Also, the unknown note is discarded during decoding. If we're building a proxy that needs to relay an unfamiliar version, we should keep the original encoded bytes instead. An empty union and an unknown version both result in nil pointers, so the application must decide whether that is acceptable.

The format is still positional around the union. Changing the position or encoding of the outer fields will break readers just like our first example. The version tag gives us a place where we can deliberately change the format, rather than making the entire record self-describing.

For larger protocols where multiple independent teams or languages need to evolve arbitrary fields, I'd probably use something like Protocol Buffers. But for a compact binary format where we control both ends, I find this a pretty useful bit of flexibility for very little extra data.
