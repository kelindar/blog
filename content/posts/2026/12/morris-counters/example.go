// A small example for the approximate counters in kelindar/approx.
// Run with Go 1.22 or later in a fresh module:
//
//   go mod init example
//   go get github.com/kelindar/approx@667224bf7a07b62af55e43be95d8b21bcc976e3c
//   go run example.go
//
// The actual estimates vary from one run to the next.
package main

import (
	"fmt"

	"github.com/kelindar/approx"
)

func main() {
	var c8 approx.Count8
	var c16 approx.Count16
	for i := 0; i < 10_000; i++ {
		c8.Increment()
		c16.Increment()
	}
	fmt.Println("Exact:", 10_000)
	fmt.Println("Count8:", c8.Estimate())
	fmt.Println("Count16:", c16.Estimate())
}
