// See evidence.txt for commands and the tested dependency.
package main

import (
	"fmt"
	"slices"

	"github.com/kelindar/bitmap"
)

func main() {
	var booked, blocked bitmap.Bitmap
	booked.Set(2)
	booked.Set(5)
	blocked.Set(5)
	blocked.Set(7)

	unavailable := booked.Clone(nil)
	unavailable.Or(blocked)
	var ids []uint32
	unavailable.Range(func(id uint32) { ids = append(ids, id) })
	if !slices.Equal(ids, []uint32{2, 5, 7}) || unavailable.Count() != 3 || !unavailable.Contains(5) {
		panic("unexpected unavailable seats")
	}
	fmt.Printf("unavailable=%v, count=%d, seat 5 unavailable=%t\n", ids, unavailable.Count(), unavailable.Contains(5))

	booked.Remove(5)
	unavailable = booked.Clone(nil)
	unavailable.Or(blocked)
	if booked.Contains(5) || !unavailable.Contains(5) || unavailable.Count() != 3 {
		panic("blocked seat became available")
	}
	fmt.Printf("after cancellation: booked=%t, unavailable=%t\n", booked.Contains(5), unavailable.Contains(5))

	var compact, sparse bitmap.Bitmap
	compact.Grow(9_999)
	sparse.Set(999_999)
	if len(compact)*8 != 1256 || len(sparse)*8 != 125000 || sparse.Count() != 1 {
		panic("unexpected storage")
	}
	fmt.Printf("10,000 possible IDs: %d bytes in words\n", len(compact)*8)
	fmt.Printf("one set bit at 999,999: %d bytes in words\n", len(sparse)*8)
}
