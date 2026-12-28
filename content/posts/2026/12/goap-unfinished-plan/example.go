package main

import (
	"fmt"
	"github.com/kelindar/goap"
)

type step struct {
	name              string
	requires, changes *goap.State
}

func (s step) Simulate(*goap.State) (*goap.State, *goap.State) { return s.requires, s.changes }
func (s step) Cost() float32                                   { return 1 }

func run(label string, start, goal *goap.State, actions []goap.Action, wantSteps int, wantReached, wantErr bool) {
	plan, err := goap.Plan(start, goal, actions)
	fmt.Printf("%s: steps=%d err=%v", label, len(plan), err)
	if (err != nil) != wantErr || len(plan) != wantSteps {
		panic("unexpected plan")
	}
	if err != nil {
		fmt.Println()
		return
	}
	actual := start.Clone()
	for _, action := range plan {
		req, changes := action.Simulate(actual)
		ok, err := actual.Match(req)
		if err != nil || !ok {
			panic("invalid action")
		}
		if err := actual.Apply(changes); err != nil {
			panic(err)
		}
	}
	ok, err := actual.Match(goal)
	if ok != wantReached || err != nil {
		panic("unexpected end state")
	}
	fmt.Printf(" final=%s reached=%t err=%v\n", actual, ok, err)
}
func main() {
	actions := []goap.Action{
		step{"pack", goap.StateOf("packed<60"), goap.StateOf("packed+1")},
		step{"ship", goap.StateOf("packed=60", "shipped<60"), goap.StateOf("shipped+1")},
	}
	start := goap.StateOf("packed=0", "shipped=0")
	run("reachable", start, goap.StateOf("packed=60", "shipped=30"), actions, 90, true, false)
	run("conditional goal", start, goap.StateOf("shipped>29"), actions, 90, true, false)
	run("depth-limited", start, goap.StateOf("packed=60", "shipped=60"), actions, 100, false, false)
	run("no actions", start, goap.StateOf("packed=60", "shipped=60"), nil, 0, false, true)
}
