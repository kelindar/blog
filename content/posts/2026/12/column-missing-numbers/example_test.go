package column_test

import (
	"testing"

	"github.com/kelindar/column"
)

func TestBlogMissingNumbers(t *testing.T) {
	sensors := column.NewCollection()
	defer sensors.Close()
	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	check(sensors.CreateColumn("temperature", column.ForInt64()))
	check(sensors.CreateColumn("sensor", column.ForString()))
	type sample struct {
		name    string
		temp    int64
		present bool
	}
	samples := []sample{
		{"A", 0, true},
		{"B", 10, true},
		{"C", 20, true},
		{"D", 0, false},
		{"E", 0, false},
	}
	for _, s := range samples {
		id, err := sensors.Insert(func(r column.Row) error {
			r.SetString("sensor", s.name)
			if s.present {
				r.SetInt64("temperature", s.temp)
			}
			return nil
		})
		check(err)
		check(sensors.QueryAt(id, func(r column.Row) error {
			value, ok := r.Int64("temperature")
			if value != s.temp || ok != s.present {
				t.Fatalf("%s: got (%d, %t)", s.name, value, ok)
			}
			t.Logf("sensor %s: value=%d present=%t", s.name, value, ok)
			return nil
		}))
	}
	check(sensors.Query(func(txn *column.Txn) error {
		all := txn.Count()
		avg := txn.Int64("temperature").Avg()
		if all != 5 || avg != 6 {
			t.Fatalf("all=%d avg=%v", all, avg)
		}
		t.Logf("all rows=%d, unfiltered average=%g", all, avg)
		return nil
	}))
	check(sensors.Query(func(txn *column.Txn) error {
		txn.With("temperature")
		n := txn.Count()
		avg := txn.Int64("temperature").Avg()
		if n != 3 || avg != 10 {
			t.Fatalf("present=%d avg=%v", n, avg)
		}
		t.Logf("present rows=%d, present average=%g", n, avg)
		return nil
	}))
	check(sensors.Query(func(txn *column.Txn) error {
		n := txn.Without("temperature").Count()
		if n != 2 {
			t.Fatalf("missing=%d", n)
		}
		t.Logf("missing rows=%d", n)
		return nil
	}))
	calls := 0
	check(sensors.Query(func(txn *column.Txn) error {
		n := txn.WithInt("temperature", func(v int64) bool {
			calls++
			return v == 0
		}).Count()
		if n != 1 || calls != 3 {
			t.Fatalf("explicit zeros=%d predicate calls=%d", n, calls)
		}
		t.Logf("explicit zeros=%d, predicate calls=%d", n, calls)
		return nil
	}))
}
