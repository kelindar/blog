package main

import (
	"fmt"
	"strings"

	"github.com/kelindar/goap"
)

type operation struct {
	name       string
	cost       float32
	req, out   *goap.State
}

func action(name string, cost float32, req, out []string) goap.Action {
	return operation{name, cost, goap.StateOf(req...), goap.StateOf(out...)}
}

func (a operation) Simulate(_ *goap.State) (*goap.State, *goap.State) {
	return a.req, a.out
}

func (a operation) Cost() float32 { return a.cost }

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func run(sprinklerCost float32, expected string, expectedCost float32) {
	start := goap.StateOf("soil=0", "can=1")
	goal := goap.StateOf("soil=2")
	actions := []goap.Action{
		action("water", 1, []string{"can=1", "soil<2"}, []string{"soil+1", "can=0"}),
		action("refill", 1, []string{"can=0", "soil<2"}, []string{"can=1"}),
		action("sprinkler", sprinklerCost, []string{"soil=0"}, []string{"soil=2"}),
	}
	plan, err := goap.Plan(start, goal, actions)
	check(err)

	world := start.Clone()
	var names []string
	var total float32
	for _, a := range plan {
		req, out := a.Simulate(world)
		ok, err := world.Match(req)
		check(err)
		if !ok {
			panic("action requirements not satisfied")
		}
		check(world.Apply(out))
		names = append(names, a.(operation).name)
		total += a.Cost()
	}
	ok, err := world.Match(goal)
	check(err)
	result := strings.Join(names, ", ")
	if !ok || result != expected || total != expectedCost {
		panic(fmt.Sprintf("unexpected plan %q (cost %g, goal reached %t)", result, total, ok))
	}
	fmt.Printf("sprinkler cost %g: %s (total %g, goal reached %t)\n", sprinklerCost, result, total, ok)
}

func main() {
	run(5, "water, refill, water", 3)
	run(1, "sprinkler", 1)
}
