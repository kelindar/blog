package example

import (
	"fmt"
	"testing"

	"github.com/kelindar/floats"
)

func input() []float32 {
	v := make([]float32, 64)
	for i := range v {
		v[i] = 1
	}
	v[0] = 64
	return v
}

func Example() {
	q := floats.NewQ4(input())
	fmt.Println(q.At(0), q.At(1), q.At(32))
	// Output: 64 -0 1
}

func TestOutlier(t *testing.T) {
	q := floats.NewQ4(input())
	if len(q.Bytes()) != 36 {
		t.Fatalf("payload: %d", len(q.Bytes()))
	}
	for i := range 64 {
		want := float32(0)
		if i == 0 {
			want = 64
		} else if i >= 32 {
			want = 1
		}
		if got := q.At(i); got != want {
			t.Fatalf("at %d: %v != %v", i, got, want)
		}
	}
	if err := q.Quadrance(input()); err != 31 {
		t.Fatalf("squared error: %v", err)
	}
}
