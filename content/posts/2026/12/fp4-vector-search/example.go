// Run in a fresh directory with Go 1.27 or later.
// go mod init example
// go get github.com/kelindar/floats@71a5090677c0431f4b3ff2bcf0449bc54ce4dc04
// go run .

package main

import (
    "fmt"

    "github.com/kelindar/floats"
)

func main() {
    row := make([]float32, 32)
    row[0], row[1] = 0.02, 0.04
    query := make([]float32, 32)
    query[0] = 1

    fp4 := floats.NewFP4(row)
    q8 := floats.NewQ8(row)

    fmt.Println(fp4.At(0), fp4.Cosine(query))
    fmt.Println(q8.At(0), q8.Cosine(query))
}
