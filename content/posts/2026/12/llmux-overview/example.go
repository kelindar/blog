package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/kelindar/llmux"
	"github.com/kelindar/llmux/chat"
)

type catalog struct{ calls map[string]int }

func (c catalog) List(context.Context) (map[string]chat.Info, error) {
	return map[string]chat.Info{"upper": {}, "lower": {}}, nil
}
func (c catalog) Load(_ context.Context, target string) (chat.Agent, chat.Info, error) {
	var transform func(string) string
	switch target {
	case "upper":
		transform = strings.ToUpper
	case "lower":
		transform = strings.ToLower
	default:
		return nil, chat.Info{}, chat.NotFound()
	}
	return chat.AgentFunc(func(_ context.Context, req *chat.Request, emit chat.Emit) (chat.Outcome, error) {
		c.calls[target]++
		return chat.Outcome{}, emit.Text(transform(req.Input[0].Content[0].Text))
	}), chat.Info{}, nil
}

func main() {
	c := catalog{calls: map[string]int{}}
	mux := http.NewServeMux()
	mux.Handle("/v1/", http.StripPrefix("/v1", llmux.New(c)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/models", nil))
	var modelList struct{ Data []struct{ ID string } }
	check(json.Unmarshal(rec.Body.Bytes(), &modelList))
	if rec.Code != 200 || len(modelList.Data) != 2 || modelList.Data[0].ID != "lower" || modelList.Data[1].ID != "upper" {
		log.Fatal(rec.Body.String())
	}
	fmt.Println("GET /v1/models: lower, upper")
	for _, path := range []string{"/chat/completions", "/messages"} {
		for _, target := range []string{"upper", "lower", "missing"} {
			body := fmt.Sprintf(`{"model":%q,"max_tokens":32,"messages":[{"role":"user","content":"Hello"}]}`, target)
			req := httptest.NewRequest("POST", "/v1"+path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("anthropic-version", "2023-06-01")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if target == "missing" {
				if rec.Code != 404 {
					log.Fatal(rec.Body.String())
				}
				fmt.Printf("%s %s: HTTP 404\n", path, target)
				continue
			}
			var content struct {
				Choices []struct{ Message struct{ Content string } }
				Content []struct{ Text string }
			}
			check(json.Unmarshal(rec.Body.Bytes(), &content))
			var got string
			switch path {
			case "/chat/completions":
				if len(content.Choices) != 1 {
					log.Fatal(rec.Body.String())
				}
				got = content.Choices[0].Message.Content
			case "/messages":
				if len(content.Content) != 1 {
					log.Fatal(rec.Body.String())
				}
				got = content.Content[0].Text
			}
			want := map[string]string{"upper": "HELLO", "lower": "hello"}[target]
			if rec.Code != 200 || got != want {
				log.Fatal(rec.Body.String())
			}
			fmt.Printf("%s %s: HTTP %d, %q\n", path, target, rec.Code, got)
		}
	}
	if c.calls["upper"] != 2 || c.calls["lower"] != 2 || len(c.calls) != 2 {
		log.Fatal(c.calls)
	}
	fmt.Println("agent invocations: upper=2 lower=2 missing=0")
}
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
