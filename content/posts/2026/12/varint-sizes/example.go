package main

import (
	"bytes"
	stdbinary "encoding/binary"
	"fmt"
	"log"
	"math"
	"slices"

	"github.com/kelindar/binary"
)

func check(ok bool, msg string) {
	if !ok {
		log.Fatal(msg)
	}
}

func marshal(v any) []byte {
	data, err := binary.Marshal(v)
	if err != nil {
		log.Fatal(err)
	}
	return data
}

func checkUnsigned(name string, values []uint64, want int) {
	varints := marshal(values)
	// Include the same element-count prefix in the fixed-width comparison.
	fixed := stdbinary.AppendUvarint(nil, uint64(len(values)))
	for _, value := range values {
		fixed = stdbinary.LittleEndian.AppendUint64(fixed, value)
	}
	check(len(varints) == want, fmt.Sprintf("%s: varint length=%d; want %d", name, len(varints), want))
	check(len(fixed) == 800003, "unexpected fixed length")
	var decoded []uint64
	if err := binary.Unmarshal(varints, &decoded); err != nil {
		log.Fatal(err)
	}
	check(slices.Equal(values, decoded), "round-trip mismatch")
	fmt.Printf("%s: fixed=%d varints=%d bytes\n", name, len(fixed), len(varints))
}

func main() {
	small := []uint64{0, 127, 128, 300}
	data := marshal(small)
	check(bytes.Equal(data, []byte{4, 0, 127, 128, 1, 172, 2}), "small wire bytes")
	fmt.Printf("unsigned: % x\n", data)

	signed := []int64{0, -1, 1, -2, 63, -64, 64, -65}
	data = marshal(signed)
	check(bytes.Equal(data, []byte{8, 0, 1, 2, 3, 126, 127, 128, 1, 129, 1}), "signed wire bytes")
	var decoded []int64
	if err := binary.Unmarshal(data, &decoded); err != nil {
		log.Fatal(err)
	}
	check(slices.Equal(signed, decoded), "signed round-trip mismatch")
	fmt.Printf("signed: % x\n", data)

	values := make([]uint64, 100_000)
	for i := range values {
		values[i] = uint64(i % 128)
	}
	checkUnsigned("small counts", values, 100003)
	for i := range values {
		values[i] = 1_700_000_000_000 + uint64(i)
	}
	checkUnsigned("milliseconds", values, 600003)
	for i := range values {
		values[i] = math.MaxUint64 - uint64(i)
	}
	checkUnsigned("high-bit values", values, 1000003)
}
