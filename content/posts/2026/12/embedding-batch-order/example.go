package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/kelindar/search/openai"
)

type transport struct {
	body     string
	requests int
}

func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.requests++
	var req struct {
		Input []string `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(req.Input, []string{"cat", "dog", "bird"}) || r.Method != "POST" || r.URL.Path != "/v1/embeddings" {
		return nil, fmt.Errorf("unexpected request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(t.body)), Header: make(http.Header), Request: r}, nil
}
func main() {
	texts := []string{"cat", "dog", "bird"}
	want := [][]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	entries := []string{`{"index":0,"embedding":[1,0,0]}`, `{"index":1,"embedding":[0,1,0]}`, `{"index":2,"embedding":[0,0,1]}`}
	permutations := [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	t := new(transport)
	client, err := openai.New("fake", "toy", openai.BaseURL("https://example.invalid/v1"), openai.Dimensions(3), openai.HTTPClient(&http.Client{Transport: t}))
	if err != nil {
		panic(err)
	}
	for _, p := range permutations {
		t.body = `{"data":[` + entries[p[0]] + "," + entries[p[1]] + "," + entries[p[2]] + `]}`
		vectors, err := client.EmbedBatch(context.Background(), texts)
		if err != nil || !reflect.DeepEqual(vectors, want) {
			panic(fmt.Sprintf("permutation %v: %v %v", p, vectors, err))
		}
	}
	fmt.Printf("All %d permutations: correct input order, %d HTTP requests\n", len(permutations), t.requests)
	bad := []struct{ name, body string }{
		{"duplicate index", `{"data":[` + entries[0] + "," + entries[0] + "," + entries[2] + `]}`},
		{"missing item", `{"data":[` + entries[0] + "," + entries[2] + `]}`},
		{"missing index", `{"data":[` + entries[0] + "," + entries[1] + "," + `{"embedding":[0,0,1]}]}`},
		{"wrong dimension", `{"data":[` + entries[0] + "," + entries[1] + "," + `{"index":2,"embedding":[0,1]}]}`},
		{"null coordinate", `{"data":[` + entries[0] + "," + entries[1] + "," + `{"index":2,"embedding":[0,null,1]}]}`},
	}
	for _, c := range bad {
		t.body = c.body
		before := t.requests
		vectors, err := client.EmbedBatch(context.Background(), texts)
		if err == nil || vectors != nil || t.requests-before != 1 {
			panic(fmt.Sprintf("accepted %s", c.name))
		}
		fmt.Printf("%s: error, no vectors, one request\n", c.name)
	}
	before := t.requests
	vectors, err := client.EmbedBatch(context.Background(), nil)
	if err != nil || len(vectors) != 0 || t.requests != before {
		panic("unexpected empty result")
	}
	fmt.Println("Empty batch: zero results, zero requests")
}
