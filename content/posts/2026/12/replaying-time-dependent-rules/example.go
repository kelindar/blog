package main

import (
	"fmt"
	"log"
	"time"

	"github.com/kelindar/expr"
)

const rule = `now() >= time(this.starts) && now() < time(this.ends)`

var input = []byte(`{"starts":1767261600,"ends":1767265200}`)

func instant(s string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		log.Fatal(err)
	}
	return at
}

func compile(source string) *expr.Program {
	p, err := expr.Compile(source)
	if err != nil {
		log.Fatal(err)
	}
	return p
}

func allowed(p *expr.Program, at time.Time) bool {
	out, err := p.Eval(nil, input, at)
	if err != nil {
		log.Fatal(err)
	}
	ok, valid := out.(bool)
	if !valid {
		log.Fatalf("expected bool, got %T", out)
	}
	return ok
}

func main() {
	p := compile(rule)
	cases := []struct {
		at   string
		want bool
	}{
		{"2026-01-01T09:59:59Z", false},
		{"2026-01-01T10:00:00Z", true},
		{"2026-01-01T10:30:00Z", true},
		{"2026-01-01T10:59:59.999999999Z", true},
		{"2026-01-01T11:00:00Z", false},
		{"2026-01-01T11:30:00Z", false},
	}
	for _, tc := range cases {
		got := allowed(p, instant(tc.at))
		if got != tc.want {
			log.Fatalf("%s: want %t, got %t", tc.at, tc.want, got)
		}
		fmt.Printf("%s -> %t\n", tc.at, got)
	}

	original := instant("2026-01-01T10:30:00Z")
	sameClock := compile(`now() == now()`)
	for i := 0; i < 1000; i++ {
		if !allowed(p, original) || !allowed(sameClock, time.Time{}) {
			log.Fatalf("inconsistent evaluation at iteration %d", i)
		}
	}
	fmt.Println("Fixed-time replay: 1000/1000 true")
	fmt.Println("Two now() calls in one evaluation: 1000/1000 equal (default clock)")

	for _, at := range []string{"2026-01-01T10:30:00Z", "2026-01-01T14:30:00+04:00"} {
		result := expr.Evaluate(expr.Request{Expression: rule, Input: input, At: at})
		if result.Type != "boolean" || result.Out != true {
			log.Fatalf("unexpected result at %s: %+v", at, result)
		}
		fmt.Printf("Request at %s -> %s(%v)\n", at, result.Type, result.Out)
	}
}
