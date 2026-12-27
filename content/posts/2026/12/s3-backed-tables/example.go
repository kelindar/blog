// Run in a fresh directory with Go 1.27 or later and S3 credentials.
// go mod init example
// go get github.com/kelindar/table@v0.3.0
// go run . s3://my-bucket/a-fresh-prefix
// Use an existing bucket and unused prefix.

package main

import (
    "context"
    "fmt"
    "log"
    "os"

    "github.com/kelindar/table"
)

func check(err error) {
    if err != nil {
        log.Fatal(err)
    }
}

func main() {
    if len(os.Args) != 2 {
        log.Fatal("usage: go run . s3://bucket/prefix")
    }
    ctx := context.Background()
    uri := os.Args[1] // supply s3://my-bucket/a-fresh-prefix

    a, err := table.New(uri)
    check(err)
    defer a.Close(ctx)
    b, err := table.New(uri)
    check(err)
    defer b.Close(ctx)

    schema := table.Schema{"title": "TEXT", "price": "REAL >= 0"}
    left, err := a.Open(ctx, "books", schema)
    check(err)
    book, receipt := left.Insert(ctx, func(r *table.Row) error {
        if err := r.Set("title", "Time Machine"); err != nil {
            return err
        }
        return r.Set("price", 10.0)
    })
    check(receipt.Wait())

    right, err := b.Open(ctx, "books", nil)
    check(err)
    check(right.Refresh(ctx))

    _, title := left.Write(ctx, book.ID(), func(r *table.Row) error {
        return r.Set("title", "The Time Machine")
    })
    _, price := right.Write(ctx, book.ID(), func(r *table.Row) error {
        return r.Set("price", 7.50)
    })

    check(title.Wait())
    check(price.Wait())
    check(left.Refresh(ctx))
    check(right.Refresh(ctx))

    for _, books := range []*table.Table{left, right} {
        row, err := books.Read(ctx, book.ID())
        check(err)
        name, _ := row.Get[string]("title")
        cost, _ := row.Get[float64]("price")
        fmt.Printf("%s: %.2f\n", name, cost)
    }
}
