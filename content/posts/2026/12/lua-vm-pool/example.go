package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"

	"github.com/kelindar/lua"
)

const source = `
local counter = 0

function main()
    counter = counter + 1
    return counter
end
`

func main() {
	for _, n := range []int{1, 2} {
		script, err := lua.New("counter.lua", strings.NewReader(source), n, lua.Standard())
		check(err)
		before := run(script, 4)
		want := map[int][]int{1: {1, 2, 3, 4}, 2: {1, 1, 2, 2}}[n]
		if !slices.Equal(before, want) {
			log.Fatalf("pool %d: got %v, want %v", n, before, want)
		}
		fmt.Printf("%d VM(s), 4 runs: %v\n", n, before)

		if n == 2 {
			err = script.Update(strings.NewReader("function main("))
			if err == nil {
				log.Fatal("broken script unexpectedly accepted")
			}
			afterFailure := run(script, 2)
			if !slices.Equal(afterFailure, []int{3, 3}) {
				log.Fatalf("invalid update replaced live pool: %v", afterFailure)
			}
			fmt.Printf("invalid update, 2 runs: %v\n", afterFailure)
			check(script.Update(strings.NewReader(source)))
			afterReload := run(script, 2)
			if !slices.Equal(afterReload, []int{1, 1}) {
				log.Fatalf("reload did not reset counters: %v", afterReload)
			}
			fmt.Printf("valid update, 2 runs: %v\n", afterReload)
		}
		check(script.Close())
	}
}

func run(s *lua.Script, n int) []int {
	values := make([]int, n)
	for i := range values {
		value, err := s.Run(context.Background())
		check(err)
		values[i], err = strconv.Atoi(value.String())
		check(err)
	}
	return values
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
