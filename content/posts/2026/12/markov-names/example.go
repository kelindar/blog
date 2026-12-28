package main

import (
	"fmt"
	"math/rand"

	"github.com/kelindar/markov"
)

const samples = 10000

func run(order int) {
	builder := markov.New(order)
	builder.Teach("mara", "mara", "mari", "tara")
	model := builder.Build()
	rng := rand.New(rand.NewSource(42))

	counts := map[string]int{}
	for i := 0; i < samples; i++ {
		counts[model.Generate(rng)]++
	}
	want := 3
	if order == 2 {
		want = 4
	}
	if len(counts) != want {
		panic(fmt.Sprintf("unexpected generated strings: %v", counts))
	}
	fmt.Printf("order=%d: ", order)
	for _, word := range []string{"mara", "mari", "tara", "tari"} {
		fmt.Printf("%s=%d ", word, counts[word])
	}
	fmt.Println()
	if order == 2 {
		// Probability of 'tari' in this fixture: 1/4 * 1/4.
		if counts["tari"] < 550 || counts["tari"] > 700 {
			panic("unexpected tari frequency")
		}
	} else if counts["tari"] != 0 {
		panic("order 3 should not generate tari")
	}
}

func main() {
	run(2)
	run(3)
}
