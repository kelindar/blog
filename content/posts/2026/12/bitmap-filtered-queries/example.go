package main

import (
	"fmt"
	"log"

	"github.com/kelindar/bitmap"
)

type product struct {
	wireless, solar, inStock, discontinued bool
}

type indexes struct {
	wireless, solar, inStock, discontinued bitmap.Bitmap
}

func catalogue(n int) ([]product, indexes) {
	rows := make([]product, n)
	words := (n + 63) / 64
	idx := indexes{
		wireless:     make(bitmap.Bitmap, words),
		solar:        make(bitmap.Bitmap, words),
		inStock:      make(bitmap.Bitmap, words),
		discontinued: make(bitmap.Bitmap, words),
	}
	for i := range rows {
		p := product{
			wireless:     i%5 < 2,
			solar:        i%10 < 3,
			inStock:      i%4 != 0,
			discontinued: i%20 == 11,
		}
		rows[i] = p

		if p.wireless {
			idx.wireless.Set(uint32(i))
		}
		if p.solar {
			idx.solar.Set(uint32(i))
		}
		if p.inStock {
			idx.inStock.Set(uint32(i))
		}
		if p.discontinued {
			idx.discontinued.Set(uint32(i))
		}
	}
	return rows, idx
}

func check(ok bool, msg string) {
	if !ok {
		log.Fatal(msg)
	}
}

func run(n int, want int) {
	rows, idx := catalogue(n)
	matches := idx.wireless.Clone(nil)
	matches.Or(idx.solar)
	union := matches.Count()
	matches.And(idx.inStock)
	available := matches.Count()
	matches.AndNot(idx.discontinued)
	got := matches.Count()

	// Independently evaluate the original predicate row by row.
	var scan, scanUnion, scanAvailable int
	for i, p := range rows {
		tag := p.wireless || p.solar
		if tag {
			scanUnion++
		}
		if p.inStock && tag {
			scanAvailable++
		}
		keep := p.inStock && tag && !p.discontinued
		if keep {
			scan++
		}
		if matches.Contains(uint32(i)) != keep {
			log.Fatalf("row %d disagrees", i)
		}
	}
	check(got == want && got == scan && union == scanUnion && available == scanAvailable, "counts disagree")
	// The receiving bitmap was cloned, so the indexes remain unchanged.
	check(idx.wireless.Count() == 8*(n/20), "wireless index was modified")
	check(idx.solar.Count() == 6*(n/20), "solar index was modified")
	check(idx.inStock.Count() == 15*(n/20), "in-stock index was modified")
	check(idx.discontinued.Count() == n/20, "discontinued index was modified")

	fmt.Printf("%d products: wireless=%d solar=%d union=%d stocked=%d matches=%d\n",
		n, idx.wireless.Count(), idx.solar.Count(), union, available, got)
	if n == 20 {
		var ids []uint32
		matches.Range(func(i uint32) { ids = append(ids, i) })
		fmt.Println("matching rows:", ids)
	}
	words := (n + 63) / 64
	check(len(idx.wireless) == words && len(idx.solar) == words &&
		len(idx.inStock) == words && len(idx.discontinued) == words &&
		len(matches) == words, "unexpected word lengths")
	bytes := 8 * words
	fmt.Printf("one bitmap=%d bytes, four indexes=%d bytes, including scratch=%d bytes\n", bytes, 4*bytes, 5*bytes)
}

func main() {
	run(20, 6)
	run(1_000_000, 300_000)
}
