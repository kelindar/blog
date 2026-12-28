---
title: Using SIMD in Go Without Cgo
date: 2026-12-28 00:20:00
author: "Roman Atachiants"
categories: [Engineering]
tags: [Go, SIMD, Assembly, Performance]
comments: true
draft: true
cover:
  image: img/generation.svg
excerpt: "Can we let a C compiler vectorize a loop, then use the generated instructions directly from Go?"
---

If you've ever tried to speed up a tight loop in Go, you've probably looked at SIMD instructions. These let us perform the same operation on several values at the same time. The problem is that writing and maintaining assembly for different processors isn't particularly fun.

C compilers have had quite good support for vectorizing loops for a while. So what if we wrote just the loop in C, let Clang optimize it, and then called the resulting assembly from Go?

This is essentially what [gocc](https://github.com/kelindar/gocc) does.

## Generating assembly once

One way to call a C function from Go is to use cgo. There's nothing fundamentally wrong with that, especially if we'd like to use an existing C library. However, if all we need is a fairly small numerical function, we have another option.

We can compile the C source ahead of time, translate the resulting instructions into Go assembly, and check the generated files into our Go package. The people using our package don't need Clang or cgo to build it.

![Clang and gocc are needed when generating the files. The normal application build only consumes the generated Go declaration and assembly.](img/generation.svg)

There's a bit more to it than converting the syntax of the instructions. C and Go have different calling conventions. The generated code has to read the Go arguments, put them where the C compiler expects them, and make sure the result gets back to Go. This is one of the things gocc takes care of.

## Letting the compiler vectorize a loop

Let's look at a fairly simple example. We have two arrays of bytes, and we'd like to multiply each pair of bytes, storing the low eight bits of the result.

Here's the [C function from the repository](https://github.com/kelindar/gocc/blob/7a1c582a3535ec7c40e7471e1f60bdc214538ae3/example/test_simd_mul.c):

```c
// gocc: uint8_simd_mul(input1, input2, output *byte, size uint64)
void uint8_simd_mul(uint8_t *input1, uint8_t *input2,
                    uint8_t *output, uint64_t size) {
    #pragma clang loop vectorize(enable) interleave(enable)
    for (int i = 0; i < (int)size; i++)
        output[i] = input1[i] * input2[i];
}
```

There are no SIMD intrinsics in that loop. The pragma encourages Clang to vectorize and interleave it. The annotation above the function tells gocc what the Go declaration should look like.

The interesting part is what the compiler actually did. In the [checked-in AVX2 assembly](https://github.com/kelindar/gocc/blob/7a1c582a3535ec7c40e7471e1f60bdc214538ae3/example/simd/test_simd_mul_amd64_avx2.s), generated using Clang 17, the main vector loop loads four groups of 32 bytes from each input and stores four groups of 32 bytes in the output. It increments its index by 128.

![The main AVX2 loop processes four groups of 32 byte products before moving to the next block. Smaller loops and scalar instructions handle the remainder.](img/vector-block.svg)

For this particular generated function, if we have 10,000 bytes in each of two separate input arrays, we can split the work into 78 full blocks of 128 bytes, with 16 bytes left over for the smaller paths.

This doesn't mean that the function is 128 times faster than a Go loop. Each block requires several instructions, including widening bytes to 16 bits, multiplying, masking and packing them back into bytes. There are also checks for overlapping buffers and small inputs, as well as the cost of moving data in and out of registers.

## How much faster is it?

I ran the existing byte multiplication benchmark in the gocc repository on an AMD EPYC 7763, using Clang 17's checked-in assembly and Go 1.27.5. Both implementations reuse the same input and output buffers. These are the medians from three runs:

| Elements multiplied | Go loop | AVX2 assembly |
| ---: | ---: | ---: |
| 100 | 78 ns | 64 ns |
| 10,000 | 7.6 µs | 0.52 µs |

The 100-byte results varied quite a bit, so I wouldn't read much into that difference. For the larger array, the generated loop took about one fifteenth of the time of the Go loop. Neither version allocated during the timed part.

It's a fairly tight benchmark with hot buffers, though. It doesn't tell us how much faster a complete application would be, and it isn't a comparison with calling the same function via cgo. The [raw results and commands](benchmark-results.txt) are available if you'd like to reproduce it.

## Calling it from Go

Suppose we've generated the baseline amd64 version, giving it the suffix `_sse`. With slices of the same length and a separate output buffer, the actual call looks like this:

```go
a := []byte{2, 3, 200}
b := []byte{3, 4, 2}
dst := make([]byte, len(a))
uint8_simd_mul_sse(unsafe.SliceData(a),
    unsafe.SliceData(b), unsafe.SliceData(dst), uint64(len(a)))
// dst = [6 12 144]
```

The last result is 144 because the C function stores a byte, and 400 modulo 256 is 144. A Go `byte` multiplication has the same behavior.

Passing pointers like this means we don't get Go's usual slice bounds checks inside the function. I'd check lengths before calling it, keep the buffers separate, and limit the size to what the C loop's `int` index can represent. The [complete example and tests](example/example_amd64_test.go) do this and compare the generated functions with a regular Go loop for several input sizes.

I've included the [C source](example/csrc/test_simd_mul.c), [baseline generated Go](example/test_simd_mul_amd64_sse.go) and [baseline assembly](example/test_simd_mul_amd64_sse.s) as well. The [reproduction notes](reproduce.txt) explain how to build the example without cgo and run the benchmarks.

## Shipping more than one version

The amd64 version and the AVX2 version have the same interface. The distinction is which instructions the processor can execute. Generating AVX2 code doesn't make a processor support AVX2, so I'd check for the required CPU features before calling it. Otherwise we could crash on a machine that doesn't support those instructions.

With gocc, we can generate multiple versions with distinct function names, put architecture build constraints on them and pick the appropriate function at runtime. A normal Go implementation is a useful fallback, and also gives us something to test the assembly against.

I wouldn't use this to bring an entire C library into Go. gocc is geared towards relatively self-contained functions; the generated code can't allocate heap memory or call out to external libraries. We'd still need to test the output on the architectures we're targeting, and measure the particular loop to see whether it's worth optimizing in the first place.

What I like about this approach is that the compiler doing the vectorization doesn't have to be part of our application build. We get to do the fairly boring work of optimizing a loop in C, while keeping the rest of the project in Go.
