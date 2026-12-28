// Run in a fresh directory with Go 1.27 or later.
// go mod init example
// go get github.com/kelindar/bitmap@v1.7.0 github.com/kelindar/roaring@v0.1.4
// go run .

package main

import (
    "fmt"

    "github.com/kelindar/bitmap"
    "github.com/kelindar/roaring"
)

func main() {
    var sale, stock bitmap.Bitmap
    saleR, stockR := roaring.New(), roaring.New()

    for _, id := range []uint32{3, 9, 130, 65538} {
        sale.Set(id)
        saleR.Set(id)
    }
    for _, id := range []uint32{9, 130, 65544} {
        stock.Set(id)
        stockR.Set(id)
    }

    sale.And(stock)
    saleR.And(stockR)

    fmt.Println(sale.Count(), saleR.Count()) // 2 2
    saleR.Range(func(id uint32) bool {
        fmt.Println(id) // 9, then 130
        return true
    })
}
