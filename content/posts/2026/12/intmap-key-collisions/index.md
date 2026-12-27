---
title: When Integer Keys Collide
date: 2026-12-28 00:00:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Data Structures, Hash Tables, Performance]
comments: true
draft: true
cover:
  image: img/robin-hood.svg
excerpt: "A look at Robin Hood hashing and why the actual distribution of your integer keys matters more than just the number of entries."
---

Let's say we want to keep a mapping between an object ID and its position in an array. If both numbers fit into 32 bits, a simple `map[uint32]uint32` in Go is probably where we'd start.

There isn't much information to store for each entry, just 8 bytes of useful data. So can we organize a hash table in such a way that the keys and values sit right next to one another, and don't require much additional information?

That's roughly the idea behind [kelindar/intmap](https://github.com/kelindar/intmap), which is based on an earlier [implementation by Brent Pedersen](https://github.com/brentp/intintmap).

## Putting keys and values next to one another

The map is backed by one slice of `uint32`. The first two integers are a key and a value, the next two are another key and value, and so on.

To find a key, we hash it and convert the hash to a slot in the array. Of course, more than one key can hash to the same slot. Instead of allocating a separate list of entries there, we can simply look at the next slot in the array, then the next one, until we find a free spot.

In this particular implementation, a key of zero indicates an empty slot. Since zero is also a perfectly valid key, the map has a separate field to store its value.

One thing I find quite interesting about this layout is what we can do when two keys collide.

## The Robin Hood part

Imagine we have a map with eight slots. With the hash function in the library, keys 2 and 10 both want slot 3, while key 3 wants slot 4.

We first insert keys 2 and 3. These end up in their original slots. Now we insert 10:

![Keys 2 and 10 hash to slot 3. When inserting key 10, it takes slot 4 from the key that is currently at its original slot. The displaced key moves to slot 5.](img/robin-hood.svg)

At slot 4, key 10 has already traveled one position from where it wanted to be, whereas the current occupant, key 3, hasn't moved at all.

We swap the two entries. Key 10 takes slot 4 and key 3 moves on to the next available slot. Each ends up one position away from its own starting slot. This is called Robin Hood hashing: when there's a collision, an entry that's farther from home gets priority over one that's closer to home.

The nice thing about it is that we can sometimes stop early when looking for a key that isn't there.

Let's look for key 18, which also hashes to slot 3. We check the first two occupied slots and then arrive at slot 5. We're now two slots away from our starting point, but key 3, which is sitting there, is only one slot away from its own. If key 18 had been inserted, it would have taken that slot instead. So there's no point looking beyond it.

In other words, we check three slots to conclude that the key isn't there, even though the next slot is the first empty one.

Deleting a key requires a bit of care too. If we simply erased key 2 from slot 3, we would no longer find key 10 when searching from that slot. The implementation instead moves the displaced keys backwards, one slot at a time, until it reaches an empty slot or a key already at its original position.

```go
m := intmap.New(3)
m.Store(2, 20)
m.Store(3, 30)
m.Store(10, 100)
_, found := m.Load(18) // false

m.Delete(2)
v, ok := m.Load(10) // 100, true
```

The [complete example](example.go) checks the layout before and after deletion as well as the result of the lookups.

## The number of entries isn't the whole story

Of course, none of this means collisions are cheap if we have a lot of them.

The map uses a power-of-two number of slots. In the current implementation, hashing an integer involves multiplying it by an odd constant, doing an XOR, and taking the low bits of the result to select the initial slot. That works quite nicely for sequential integers, but let's see what happens with a different pattern.

Let's create two maps with 512 entries each. Both have 1,024 slots.

- In the first map, we'll use keys 1, 2, 3 and so on up to 512.
- In the second map, we'll use keys 1,024, 2,048, 3,072 and so on up to 524,288.

These patterns might seem a little contrived, but it's not unusual to encode several pieces of information in an integer. If all the changing parts are in the higher bits, we might end up with keys whose lower bits are identical.

![The same 512 values occupy 1,024 slots in two maps. The sequential keys have different initial slots; the multiples of 1,024 have the same initial slot and form a long cluster.](img/key-distribution.svg)

In the first case, all 512 keys hash to different initial slots. In the second, since the lowest 10 bits are zero for every key, they all hash to the same slot.

We can calculate the number of slots checked, based on the actual hashing and probing rules:

| Key pattern | Average slots checked for an existing key | Slots checked for the next missing key |
| --- | ---: | ---: |
| 1, 2, 3, ... | 1 | 1 |
| 1,024, 2,048, 3,072, ... | 256.5 | 513 |

In the second case the first inserted key is in its original slot, the second is one slot away and the last is 511 slots away. Looking for the next missing key means walking through all 512 entries before finally finding an empty slot.

These are counts of slot inspections, not timings, and the [example](example.go) checks them against the map's layout. We have exactly the same number of elements and the same amount of memory in both maps, but quite a different amount of work to do for a lookup.

I also ran a small [benchmark](bench_test.go) to see what this means in practice. Here are the median times from three runs:

| Key pattern | Existing key | Missing key |
| --- | ---: | ---: |
| Sequential | 5.2 ns | 5.0 ns |
| Multiples of 1,024 | 713 ns | 1.1 µs |

This was on an AMD EPYC 7763 with Go 1.27.5, with Go restricted to one processor. Both patterns reported zero allocations per lookup. Bear in mind that we're repeatedly querying the same small 8 KiB tables, walking the existing keys in order or repeatedly asking for the next missing key. These numbers aren't a measure of latency in a real application or a comparison against the standard Go map. The [raw results and commands](reproduce.txt) are available if you'd like to reproduce the experiment.

## A small note about memory

A slot occupies two 32-bit integers, so both our 1,024-slot maps allocate 8 KiB for the underlying array. That doesn't include the map structure or allocator overhead.

On larger maps, it can be somewhat surprising how much room there is for empty slots. If we initialize a map for one million entries with the default fill factor of 0.8, the constructor rounds the required 1.25 million slots up to a power of two. We end up with 2,097,152 slots, or 16 MiB for the array. The useful key/value pairs occupy about 7.6 MiB, so we have allocated a little more than twice as many bytes.

The fill factor is the threshold for growing the table, rather than a guarantee that we're using 80% of the allocated slots. This is something to consider if we're building a lot of little maps or expecting to store a very specific number of entries.

As with a standard Go map, don't read and modify this map concurrently without synchronization. There is a separate locked wrapper in the library.

I would still start with a standard Go map in most situations. But if you know the type and distribution of your data, it's quite interesting to look at what a specialized map can do with contiguous storage. Just remember to benchmark it using keys that look like the ones you'll use in the application. A benchmark with consecutive integer keys might tell a very different story from one with packed IDs.

The code is available at [github.com/kelindar/intmap](https://github.com/kelindar/intmap).
