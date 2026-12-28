package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kelindar/expr"
)

func main() {
	const limit = 256 << 10
	for _, n := range []int{131071, 131072} {
		input, err := json.Marshal(map[string]string{"value": strings.Repeat("x", n)})
		if err != nil {
			panic(err)
		}
		result := expr.Evaluate(expr.Request{Expression: "repeat(this.value, 2)", Input: input})
		switch value := result.Out.(type) {
		case string:
			encoded, err := json.Marshal(value)
			if err != nil {
				panic(err)
			}
			if len(encoded) != limit || n != 131071 {
				panic("unexpected accepted size")
			}
			fmt.Printf("input %d bytes: string, encoded result %d bytes\n", len(input), len(encoded))
		case expr.Failure:
			if value.Code != "limit_exceeded" || n != 131072 {
				panic(value)
			}
			fmt.Printf("input %d bytes: error, %s, %s\n", len(input), value.Code, value.Message)
		default:
			panic("unexpected result")
		}
	}

	checks := []struct {
		source, input, want string
	}{
		{"this.price > 10", `{"price":5}`, "boolean"},
		{"this.price > 10", `{"price":`, "invalid_input"},
		{"this.", "{}", "compile_error"},
		{"repeat(\"x\", 1000001)", "{}", "limit_exceeded"},
	}
	for _, check := range checks {
		result := expr.Evaluate(expr.Request{Expression: check.source, Input: []byte(check.input)})
		got := result.Type
		if failure, ok := result.Out.(expr.Failure); ok {
			got = failure.Code
			if check.source == "repeat(\"x\", 1000001)" && !strings.Contains(failure.Message, "memory budget") {
				panic(failure)
			}
		}
		if got != check.want {
			panic(fmt.Sprintf("%q: got %s, want %s", check.source, got, check.want))
		}
		if got == "boolean" {
			if result.Out != false {
				panic("expected a successful false result")
			}
			fmt.Printf("%s: boolean false\n", check.source)
			continue
		}
		fmt.Printf("%s: %s\n", check.source, got)
	}
}
