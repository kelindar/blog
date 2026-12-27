package main

import (
	"fmt"
	"slices"

	"github.com/kelindar/approx"
)

func main() {
	top, err := approx.NewTopK(2)
	check(err)
	exact := make(map[string]int)
	add := func(path string) {
		exact[path]++
		top.Update(path)
	}
	for i := range 100 {
		add(fmt.Sprintf("/documents/%03d", i))
	}
	for range 20 {
		add("/home")
		add("/search")
		add("/home")
	}
	values := top.Values()
	names := make([]string, 0, len(values))
	for _, value := range values {
		names = append(names, value.Value)
		fmt.Printf("%s: actual %d, estimated %d\n", value.Value, exact[value.Value], value.Count)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"/home", "/search"}) {
		panic("unexpected top two")
	}
	fmt.Printf("exact map keys: %d, retained candidates: %d\n", len(exact), len(values))
	previous, _ := top.Reset(2)
	if len(previous) != 2 || len(top.Values()) != 0 {
		panic("reset did not clear candidates")
	}
	fmt.Println("reset starts empty: true")
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
