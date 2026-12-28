package expr_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/kelindar/expr"
)

func TestBlogOverview(t *testing.T) {
	program, err := expr.Compile(`this.total >= context.minimum && this.country == context.country`)
	if err != nil {
		t.Fatal(err)
	}
	ctx := []byte(`{"minimum":100,"country":"AE"}`)
	cases := []struct {
		input string
		want  bool
	}{
		{`{"total":120,"country":"AE"}`, true},
		{`{"total":60,"country":"AE"}`, false},
		{`{"total":120,"country":"OM"}`, false},
		{`{"total":100,"country":"AE"}`, true},
	}
	for _, c := range cases {
		out, err := program.Eval(ctx, []byte(c.input), time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if out != c.want {
			t.Fatalf("input %s: got %v want %v", c.input, out, c.want)
		}
		fmt.Printf("%s -> %v\n", c.input, out)
	}

	result := expr.Evaluate(expr.Request{
		Expression: `sum(map(this.items, .quantity * .price))`,
		Input:      []byte(`{"items":[{"quantity":2,"price":15},{"quantity":1,"price":25}]}`),
	})
	fmt.Printf("total: type=%s out=%v (%T)\n", result.Type, result.Out, result.Out)
	if fmt.Sprint(result.Out) != "55" || (result.Type != "integer" && result.Type != "number") {
		t.Fatalf("unexpected total: %+v", result)
	}
	if _, err := program.Eval(ctx, []byte("{bad"), time.Time{}); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	fmt.Println("invalid JSON rejected")
}
