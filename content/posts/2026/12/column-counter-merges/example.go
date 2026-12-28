package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/kelindar/column"
)

const workers = 8

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}

func overlap(c *column.Collection, id uint32, merge bool) {
	ready := make(chan int64, workers)
	release := make(chan struct{})
	done := make(chan error, workers)

	for i := 0; i < workers; i++ {
		go func() {
			done <- c.QueryAt(id, func(r column.Row) error {
				views, ok := r.Int64("views")
				if !ok {
					ready <- -1
					<-release
					return errors.New("missing counter")
				}
				if merge {
					r.MergeInt64("views", 1)
				} else {
					r.SetInt64("views", views+1)
				}
				ready <- views
				// The callback holds its read lock here. All workers
				// must finish reading and staging their operations
				// before we let any callback return and commit.
				<-release
				return nil
			})
		}()
	}

	for i := 0; i < workers; i++ {
		require(<-ready == 100, "expected every worker to read 100")
	}
	close(release)
	for i := 0; i < workers; i++ {
		check(<-done)
	}
}

func state(c *column.Collection, id uint32) (views int64, matches int) {
	check(c.QueryAt(id, func(r column.Row) error {
		var ok bool
		views, ok = r.Int64("views")
		require(ok, "missing views")
		return nil
	}))
	check(c.Query(func(txn *column.Txn) error {
		matches = txn.With("popular").Count()
		return nil
	}))
	return
}

func main() {
	c := column.NewCollection(column.Options{Vacuum: time.Hour})
	defer c.Close()
	check(c.CreateColumn("views", column.ForInt64()))
	check(c.CreateIndex("popular", "views", func(r column.Reader) bool {
		return r.Int() >= 108
	}))
	id, err := c.Insert(func(r column.Row) error {
		r.SetInt64("views", 100)
		return nil
	})
	check(err)

	overlap(c, id, false)
	views, matches := state(c, id)
	require(views == 101 && matches == 0, "unexpected read-and-set result")
	fmt.Printf("read and set: views=%d, index matches=%d\n", views, matches)

	check(c.QueryAt(id, func(r column.Row) error {
		r.SetInt64("views", 100)
		return nil
	}))

	overlap(c, id, true)
	views, matches = state(c, id)
	require(views == 108 && matches == 1, "unexpected merge result")
	fmt.Printf("merge: views=%d, index matches=%d\n", views, matches)

	abort := errors.New("abort decrement")
	err = c.QueryAt(id, func(r column.Row) error {
		r.MergeInt64("views", -1)
		return abort
	})
	require(errors.Is(err, abort), "expected rollback")
	views, matches = state(c, id)
	require(views == 108 && matches == 1, "rolled back update was applied")
	fmt.Printf("rollback: views=%d, index matches=%d\n", views, matches)
}
