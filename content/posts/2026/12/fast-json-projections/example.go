package main

import (
	"fmt"

	"github.com/kelindar/expr"
)

const input = `{"id":17,"customer":{"name":" Ada "},"state":"draft","items":[{"sku":"BK-1","qty":2}],"internal":"warehouse"}`
const projection = `{id: this.id, name: trim(this.customer.name), source: "catalog"}`
const projected = `{"id":17,"name":"Ada","source":"catalog"}`

func main() {
	p, err := expr.Compile(projection)
	check(err)
	for _, test := range []struct{ input, want string }{
		{input, projected},
		{`{"customer":{"name":" Ada "}}`, `{"id":null,"name":"Ada","source":"catalog"}`},
	} {
		out, err := p.JSON([]byte(test.input))
		check(err)
		mustEqual(out, test.want)
		fmt.Println(string(out))
	}

	calculation, err := expr.Compile(`{label: trim(this.customer.name) + " (" + this.state + ")"}`)
	check(err)
	out, err := calculation.JSON([]byte(input))
	check(err)
	mustEqual(out, `{"label":"Ada (draft)"}`)
	fmt.Println(string(out))

	if _, err := p.JSON([]byte(`{}`)); err == nil {
		panic("expected missing-name trim error")
	}
	fmt.Println("Missing trim input: error")
	fmt.Printf("Input: %d bytes; projection: %d bytes\n", len(input), len(projected))
}

func mustEqual(out []byte, want string) {
	if string(out) != want {
		panic(fmt.Sprintf("got %s, want %s", out, want))
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

