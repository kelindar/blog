package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kelindar/llmux"
	"github.com/kelindar/llmux/chat"
)

type record struct {
	Turn     []chat.Item
	Response chat.Response
}
type store struct{ dir string }

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (s store) Load(_ context.Context, id string) ([]chat.Item, error) {
	if !validID.MatchString(id) {
		return nil, chat.NotFound()
	}
	data, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if os.IsNotExist(err) {
		return nil, chat.NotFound()
	}
	if err != nil {
		return nil, err
	}
	var r record
	if err = json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	var history []chat.Item
	if r.Response.Previous != nil {
		history, err = s.Load(context.Background(), *r.Response.Previous)
		if err != nil {
			return nil, err
		}
	}
	history = append(history, r.Turn...)
	return append(history, r.Response.Output...), nil
}

func (s store) Accept(_ context.Context, t *chat.TurnRequest) (chat.Acceptance, error) {
	if !t.Retain {
		return chat.Acceptance{}, chat.Unsupported("store", "retention required")
	}
	turn := make([]chat.Item, len(t.Turn))
	for i, item := range t.Turn {
		turn[i] = item.Clone()
	}
	return chat.Acceptance{Finish: func(_ context.Context, r *chat.Response, err error) error {
		if err != nil {
			return nil
		}
		data, err := json.Marshal(record{Turn: turn, Response: r.Clone()})
		if err != nil {
			return err
		}
		path := filepath.Join(s.dir, r.ID+".json")
		if err = os.WriteFile(path+".tmp", data, 0600); err != nil {
			return err
		}
		return os.Rename(path+".tmp", path)
	}}, nil
}

type catalog struct{ agent chat.Agent }

func (c catalog) List(context.Context) (map[string]chat.Info, error) {
	return map[string]chat.Info{"counter": {Continuation: true}}, nil
}
func (c catalog) Load(_ context.Context, target string) (chat.Agent, chat.Info, error) {
	if target != "counter" {
		return nil, chat.Info{}, chat.NotFound()
	}
	return c.agent, chat.Info{Continuation: true}, nil
}
func main() {
	dir, err := os.MkdirTemp("", "turn-storage-")
	check(err)
	defer os.RemoveAll(dir)
	var calls int
	c := catalog{agent: chat.AgentFunc(func(_ context.Context, req *chat.Request, emit chat.Emit) (chat.Outcome, error) {
		calls++
		return chat.Outcome{}, emit.Text(fmt.Sprintf("I see %d messages", len(req.Input)))
	})}
	var previous string
	for i := 1; i <= 3; i++ {
		// Construct a fresh handler and Store each time; only files supply history.
		h := llmux.New(c, llmux.WithStore(store{dir}), llmux.WithStoreDefault(true))
		body := map[string]any{"model": "counter", "input": fmt.Sprintf("turn %d", i)}
		if previous != "" {
			body["previous_response_id"] = previous
		}
		encoded, err := json.Marshal(body)
		check(err)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/responses", strings.NewReader(string(encoded))))
		if rec.Code != 200 {
			log.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
		}
		var response struct{ ID string }
		check(json.Unmarshal(rec.Body.Bytes(), &response))
		if response.ID == "" {
			log.Fatal("missing ID")
		}
		file, err := os.ReadFile(filepath.Join(dir, response.ID+".json"))
		check(err)
		var r record
		check(json.Unmarshal(file, &r))
		got := r.Response.Output[0].Content[0].Text
		want := fmt.Sprintf("I see %d messages", 2*i-1)
		if len(r.Turn) != 1 || len(r.Response.Output) != 1 || got != want {
			log.Fatalf("turn %d: %v", i, r)
		}
		fmt.Printf("turn %d: %s; saved user=%d assistant=%d\n", i, got, len(r.Turn), len(r.Response.Output))
		previous = response.ID
	}
	files, err := os.ReadDir(dir)
	check(err)
	history, err := (store{dir}).Load(context.Background(), previous)
	check(err)
	if len(files) != 3 || len(history) != 6 || calls != 3 {
		log.Fatalf("files=%d history=%d calls=%d", len(files), len(history), calls)
	}
	fmt.Printf("reopened store: %d files, %d stored messages, %d agent calls\n", len(files), len(history), calls)
}
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
