package main

import (
	"context"
	"fmt"
	"github.com/kelindar/lua"
	"log"
	"strings"
)

const source = `
local book = require("book")
function main(member)
    local price = book.price("dune")
    if member then return price - 200 end
    return price
end
`

func main() {
	book := &lua.NativeModule{Name: "book"}
	check(book.Register("price", func(id lua.String) (lua.Number, error) {
		if id != "dune" {
			return 0, fmt.Errorf("unknown book")
		}
		return 1200, nil
	}))
	script, err := lua.New("price.lua", strings.NewReader(source), 1, lua.Standard(), book)
	check(err)
	ctx := context.Background()
	for _, test := range []struct {
		member bool
		want   string
	}{{false, "1200"}, {true, "1000"}, {false, "1200"}} {
		result, err := script.Run(ctx, test.member)
		check(err)
		if result.String() != test.want {
			log.Fatalf("want %s, got %s", test.want, result.String())
		}
		fmt.Printf("member=%t: %s cents\n", test.member, result.String())
	}
	check(script.Update(strings.NewReader(`
 function main() return require("book").price("missing") end
 `)))
	_, err = script.Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "unknown book") {
		log.Fatalf("expected callback error, got %v", err)
	}
	fmt.Println("unknown book: Go error returned to caller")
	check(script.Update(strings.NewReader(`function main() return io == nil and os == nil end`)))
	result, err := script.Run(ctx)
	check(err)
	if result.String() != "true" {
		log.Fatal("io or os available")
	}
	fmt.Println("restricted libraries: io and os absent")
}
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
