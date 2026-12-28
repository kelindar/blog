package main

import (
	"bufio"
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

const (
	target = "catalog"
	callID = "call_1"
	tool   = "lookup"
	args   = `{"title":"Dune"}`
)

var caps = chat.Info{Tools: true, ClientTools: true}

type catalog struct{}

func (catalog) List(context.Context) (map[string]chat.Info, error) {
	return map[string]chat.Info{target: caps}, nil
}

func (catalog) Load(_ context.Context, name string) (chat.Agent, chat.Info, error) {
	if name != target {
		return nil, chat.Info{}, chat.NotFound()
	}
	return chat.AgentFunc(run), caps, nil
}

func run(_ context.Context, _ *chat.Request, emit chat.Emit) (chat.Outcome, error) {
	for _, event := range []chat.Event{
		chat.ToolStart(callID, tool),
		chat.ToolDelta(callID, `{"title":`),
		chat.ToolDelta(callID, `"Dune"}`),
		chat.ToolDone(callID),
	} {
		if err := emit(event); err != nil {
			return chat.Outcome{}, err
		}
	}
	return chat.Outcome{StopReason: chat.StopToolCall}, nil
}

type observation struct {
	events, fragments int
	id, name, finish  string
	arguments         strings.Builder
}

func main() {
	handler := llmux.New(catalog{})
	for _, test := range []struct {
		path, request, finish string
	}{
		{"/chat/completions", `{"model":"catalog","stream":true,"messages":[{"role":"user","content":"find Dune"}],"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}]}`, "tool_calls"},
		{"/responses", `{"model":"catalog","stream":true,"input":"find Dune","tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]}`, "[DONE]"},
		{"/messages", `{"model":"catalog","stream":true,"max_tokens":32,"messages":[{"role":"user","content":"find Dune"}],"tools":[{"name":"lookup","input_schema":{"type":"object"}}]}`, "tool_use"},
	} {
		req := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.request))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("anthropic-version", "2023-06-01")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			log.Fatalf("%s: HTTP %d: %s", test.path, rec.Code, rec.Body.String())
		}
		obs := observe(test.path, rec.Body.String())
		if obs.id != callID || obs.name != tool || obs.fragments != 2 ||
			obs.arguments.String() != args || obs.finish != test.finish {
			log.Fatalf("%s: unexpected observed stream: %+v", test.path, obs)
		}
		var parsed map[string]string
		check(json.Unmarshal([]byte(obs.arguments.String()), &parsed))
		if parsed["title"] != "Dune" {
			log.Fatalf("incorrect decoded arguments: %v", parsed)
		}
		fmt.Printf("%s: %d SSE data records; %d argument fragments; %s %s; finish=%s; arguments=%s\n",
			test.path, obs.events, obs.fragments, obs.id, obs.name, obs.finish, obs.arguments.String())
		fmt.Println(rec.Body.String())
	}
}

func observe(path, stream string) observation {
	var obs observation
	scan := bufio.NewScanner(strings.NewReader(stream))
	for scan.Scan() {
		line := scan.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		raw := strings.TrimPrefix(line, "data: ")
		obs.events++
		if raw == "[DONE]" {
			if path == "/responses" {
				obs.finish = raw
			}
			continue
		}
		var event map[string]any
		check(json.Unmarshal([]byte(raw), &event))
		switch path {
		case "/chat/completions":
			choices := list(event["choices"])
			if len(choices) == 0 {
				continue
			}
			choice := object(choices[0])
			if finish := str(choice["finish_reason"]); finish != "" {
				obs.finish = finish
			}
			for _, value := range list(object(choice["delta"])["tool_calls"]) {
				call := object(value)
				fn := object(call["function"])
				if id := str(call["id"]); id != "" {
					obs.id = id
				}
				if name := str(fn["name"]); name != "" {
					obs.name = name
				}
				obs.add(str(fn["arguments"]))
			}
		case "/responses":
			switch str(event["type"]) {
			case "response.output_item.added":
				item := object(event["item"])
				obs.id, obs.name = str(item["call_id"]), str(item["name"])
			case "response.function_call_arguments.delta":
				obs.add(str(event["delta"]))
			}
		case "/messages":
			switch str(event["type"]) {
			case "content_block_start":
				block := object(event["content_block"])
				obs.id, obs.name = str(block["id"]), str(block["name"])
			case "content_block_delta":
				obs.add(str(object(event["delta"])["partial_json"]))
			case "message_delta":
				obs.finish = str(object(event["delta"])["stop_reason"])
			}
		}
	}
	check(scan.Err())
	return obs
}

func (o *observation) add(piece string) {
	if piece != "" {
		o.fragments++
		o.arguments.WriteString(piece)
	}
}

func object(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func list(value any) []any {
	result, _ := value.([]any)
	return result
}

func str(value any) string {
	result, _ := value.(string)
	return result
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
