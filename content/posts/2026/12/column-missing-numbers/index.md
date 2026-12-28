---
title: "When Zero Isn't a Missing Value"
date: 2026-12-28T16:25:00+04:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, Databases, Columnar Storage]
description: "A bitmap can tell us which numeric values exist, even when zero is a perfectly valid observation."
comments: true
draft: true
cover:
  image: img/presence-bitmap.svg
---

Let's say we're collecting temperatures from five sensors. Three sensors have reported 0, 10 and 20 degrees, while the other two haven't reported anything yet. What's the average temperature?

If we represent the missing values as zero, the answer is 6 degrees. However, we only have three observations, so I'd argue the answer should be 10.

## A separate bit for each value

In [kelindar/column](https://github.com/kelindar/column), numeric columns store values in slices of the corresponding Go type. Alongside the values there's a bitmap that keeps track of which slots actually contain data.

![Five live sensor rows have numeric slots holding 0, 10, 20, 0 and 0. A separate presence bitmap has bits 1, 1, 1, 0 and 0. Sensor A reported zero, while D and E are missing.](img/presence-bitmap.svg)

The rather nice thing about this representation is that it doesn't require us to reserve a special number for a missing value. It works for an integer column where every possible integer may be valid.

A block of 16,384 row positions needs 2,048 bytes of presence bits and 131,072 bytes for an int64 data slice of the same length. That's an extra 1/64 of the number storage (roughly 1.6%), before the slice metadata and other parts of the collection. It doesn't store just the present numbers, though. A field that's almost always missing still has slots allocated for it.

Once we have that bitmap, the accessor can return a value and a boolean, much like reading from a Go map:

```go
value, ok := row.Int64("temperature")
if ok {
    fmt.Println(value)
}
```

The boolean tells us whether the value was set, even if the number itself happens to be zero. In the sensor example, we insert five rows and set the temperature on just three of them.

| Sensor | Returned value | Present? |
| --- | ---: | --- |
| A | 0 | Yes |
| B | 10 | Yes |
| C | 20 | Yes |
| D | 0 | No |
| E | 0 | No |

## Filtering before aggregating

The other useful part is that we can use the same bitmap as a query filter. Let's say we have a query selecting all five sensors. If we call `Avg()` directly on the temperature column, Column divides the sum of the selected slots by the number of selected rows.

To include only the sensors that have reported a temperature, we can narrow down the selection explicitly beforehand.

```go
err := sensors.Query(func(txn *column.Txn) error {
    txn.With("temperature")
    fmt.Println(txn.Int64("temperature").Avg())
    return nil
})
```

This intersects the current query bitmap with the presence bitmap. Now the average is calculated over three rows rather than five.

We can also use `Without("temperature")` to find sensors that haven't reported a value, or `WithInt("temperature", func(v int64) bool { return v == 0 })` to find those which have actually reported zero. The numeric predicate is evaluated only on present values.

## A tiny experiment

I ran a test with exactly these five sensors:

| Query | Result |
| --- | ---: |
| Count all sensors | 5 |
| Count sensors with a temperature | 3 |
| Count sensors missing a temperature | 2 |
| Count temperatures equal to zero | 1 |
| Average over all rows | 6 |
| Average over present temperatures | 10 |

These are the actual query results, not benchmark timings. The [complete Go test](example_test.go) and [raw output](results.txt) also check that the numeric predicate was called just three times.

An unfiltered average uses all selected row positions, so in this particular fixture the two fresh unset slots contributed zero. I wouldn't rely on this behaviour to supply a default value. If we need an average over measured observations, filtering by presence first is the important part. For an entirely missing set, check the count before asking for the average.

I think this is particularly handy for an in-memory store. We can keep the numeric values in a plain slice, use one bit to represent whether a value exists, and still query for the difference between missing and zero.
