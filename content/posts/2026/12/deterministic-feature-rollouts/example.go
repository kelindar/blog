package main

import (
	"fmt"
	"github.com/kelindar/expr"
	"github.com/kelindar/expr/assignment"
)

func program(source string) *expr.Program {
	p, err := expr.Compile(source)
	if err != nil {
		panic(err)
	}
	return p
}
func check(p *expr.Program, input []byte) bool {
	b, err := p.Bool(input)
	if err != nil {
		panic(err)
	}
	return b
}
func bucket(id string, count int, ns string) int {
	b, err := assignment.Bucket(id, count, ns)
	if err != nil {
		panic(err)
	}
	return b
}
func main() {
	a := program(`bucket(this.id, 100, "checkout") < 10`)
	b := program(`bucket(this.id, 100, "checkout") < 30`)
	other := program(`bucket(this.id, 100, "search") < 10`)
	count10, count30, countOther, both, lost, changed, unstable := 0, 0, 0, 0, 0, 0, 0
	for i := 0; i < 10000; i++ {
		id := fmt.Sprintf("user-%05d", i)
		input := []byte(fmt.Sprintf(`{"id":%q}`, id))
		first, expanded, second := check(a, input), check(b, input), check(other, input)
		if first {
			count10++
		}
		if expanded {
			count30++
		}
		if second {
			countOther++
		}
		if first && second {
			both++
		}
		if first && !expanded {
			lost++
		}
		if first != check(a, input) {
			unstable++
		}
		if bucket(id, 100, "checkout") != bucket(id, 101, "checkout") {
			changed++
		}
	}
	fmt.Printf("10%% checkout: %d/10000\n30%% checkout: %d/10000\n10%% search: %d/10000\nBoth 10%% cohorts: %d\nLost expanding: %d\nChanged repeat: %d\nBucket changed from 100 to 101: %d\n", count10, count30, countOther, both, lost, unstable, changed)
	if lost != 0 || unstable != 0 || count10 < 900 || count10 > 1100 || count30 < 2850 || count30 > 3150 {
		panic("unexpected rollout")
	}
}
