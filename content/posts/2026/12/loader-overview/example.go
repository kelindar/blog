package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/kelindar/loader"
)

type Config struct{ Limit int }

func decode(data []byte) (Config, error) {
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.Limit <= 0 {
		return Config{}, fmt.Errorf("limit must be positive")
	}
	return cfg, nil
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp(".", "loader-example-")
	check(err)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "config.json")
	check(os.WriteFile(path, []byte(`{"limit":10}`), 0600))
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			return
		}
		switch reads.Add(1) {
		case 1:
			fmt.Fprint(w, `{"limit":10}`)
		case 2:
			fmt.Fprint(w, `{"limit":-1}`)
		default:
			fmt.Fprint(w, `{"limit":20}`)
		}
	}))
	defer server.Close()
	l := loader.New()
	raw, err := l.Load(ctx, "file:///"+filepath.ToSlash(path))
	check(err)
	cfg, err := decode(raw)
	check(err)
	if cfg.Limit != 10 {
		panic("file")
	}
	fmt.Println("local file:", cfg.Limit)
	updates := l.Watch(ctx, server.URL, 20*time.Millisecond)
	expected := []int{10, 10, 20}
	for _, want := range expected {
		select {
		case u := <-updates:
			if u.Err == nil {
				if next, err := decode(u.Data); err == nil {
					cfg = next
				} else {
					fmt.Println("rejected invalid configuration")
				}
			} else {
				panic(u.Err)
			}
			if cfg.Limit != want {
				panic("wrong active limit")
			}
			fmt.Println("active limit:", cfg.Limit)
		case <-ctx.Done():
			panic(ctx.Err())
		}
	}
	cancel()
}
