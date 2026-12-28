// See evidence.txt for the dependency version and reproduction commands.
package main

import (
	"fmt"

	"github.com/kelindar/bitmap"
)

func main() {
	var live bitmap.Bitmap
	for _, id := range []uint32{2, 4, 63, 64, 67, 130} {
		live.Set(id)
	}

	values := []string{"A", "B", "C", "D", "E", "F"}
	for _, id := range []uint32{63, 64, 65, 67} {
		offset := live.CountTo(id)
		if live.Contains(id) {
			fmt.Printf("row %d -> slot %d -> %s\n", id, offset, values[offset])
		} else {
			fmt.Printf("row %d -> slot %d (absent)\n", id, offset)
		}
	}

	fmt.Printf("[64, 128): %d\n", live.CountTo(128)-live.CountTo(64))

	// Build the packed order in one scan, rather than counting a prefix per ID.
	var ids []uint32
	live.Range(func(id uint32) {
		ids = append(ids, id)
	})
	fmt.Printf("packed IDs: %v\n", ids)
}
