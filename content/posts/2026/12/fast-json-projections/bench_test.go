package main

import (
	"testing"
	"time"

	json "encoding/json/v2"
	"github.com/kelindar/expr"
)

var result []byte

func BenchmarkProjection(b *testing.B) {
	p, err := expr.Compile(projection)
	if err != nil {
		b.Fatal(err)
	}
	raw := []byte(input)
	now := time.Unix(0, 0).UTC()

	b.Run("JSON", func(b *testing.B) {
		out, err := p.JSON(raw)
		if err != nil || string(out) != projected {
			b.Fatalf("got %s, %v", out, err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			out, err := p.JSON(raw)
			if err != nil {
				b.Fatal(err)
			}
			result = out
		}
	})
	b.Run("EvalAndMarshal", func(b *testing.B) {
		value, err := p.Eval(nil, raw, now)
		if err != nil {
			b.Fatal(err)
		}
		out, err := json.Marshal(value, json.Deterministic(true))
		if err != nil || string(out) != projected {
			b.Fatalf("got %s, %v", out, err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			value, err := p.Eval(nil, raw, now)
			if err != nil {
				b.Fatal(err)
			}
			result, err = json.Marshal(value, json.Deterministic(true))
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

