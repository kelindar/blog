// See evidence.txt for the tested dependency and commands.
package main

import (
	"bytes"
	"fmt"

	"github.com/kelindar/bitmap"
)

func main() {
	var bits bitmap.Bitmap
	bits.Set(2)
	bits.Set(65)

	raw := bits.ToBytes()
	view := bitmap.FromBytes(raw)
	snapshot := bitmap.FromBytes(bytes.Clone(raw))

	bits.Set(3) // within an existing word; no growth
	if !view.Contains(3) || snapshot.Contains(3) || len(raw) != 16 {
		panic("unexpected aliasing")
	}
	fmt.Printf("raw bytes=%d, view sees bit 3=%t, snapshot sees bit 3=%t\n",
		len(raw), view.Contains(3), snapshot.Contains(3))

	var stream bytes.Buffer
	n1, err := bits.WriteTo(&stream)
	check(err)
	n2, err := snapshot.WriteTo(&stream)
	check(err)
	fmt.Printf("framed records=%d+%d, stream bytes=%d\n", n1, n2, stream.Len())

	first, err := bitmap.ReadFrom(&stream)
	check(err)
	second, err := bitmap.ReadFrom(&stream)
	check(err)
	if first.Count() != 3 || second.Count() != 2 || stream.Len() != 0 || n1 != 20 || n2 != 20 {
		panic("unexpected framed records")
	}
	fmt.Printf("decoded counts=%d, %d; remaining bytes=%d\n", first.Count(), second.Count(), stream.Len())
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
