package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/kelindar/loader"
)

const size = 256 << 10

type stats struct {
	head atomic.Int64
	get  atomic.Int64
	body atomic.Int64
}

func modifiedAt(version int64) time.Time {
	return time.Unix(1700000000+version*60, 0).UTC()
}

func run(conditional bool) statsSnapshot {
	var version atomic.Int64
	var counts stats
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := version.Load()
		modified := modifiedAt(v)
		w.Header().Set("Last-Modified", modified.Format(http.TimeFormat))
		switch r.Method {
		case http.MethodHead:
			counts.head.Add(1)
			since, err := http.ParseTime(r.Header.Get("If-Modified-Since"))
			if err == nil && !modified.After(since) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(size))
		case http.MethodGet:
			counts.get.Add(1)
			w.Header().Set("Content-Length", strconv.Itoa(size))
			n, err := w.Write(bytes.Repeat([]byte{byte(v)}, size))
			if err != nil {
				panic(err)
			}
			counts.body.Add(int64(n))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	client := loader.New()
	endpoint := srv.URL
	known := time.Unix(0, 0)
	var cache []byte
	for i := int64(0); i < 12; i++ {
		v := 1 + i/4
		version.Store(v)
		if conditional {
			next, err := client.LoadIf(ctx, endpoint, known)
			must(err)
			if (next != nil) != (i%4 == 0) {
				panic("unexpected conditional result")
			}
			if next != nil {
				cache = next
				known = modifiedAt(v) // Known because the test controls the server.
			}
		} else {
			resp, err := http.Get(endpoint)
			must(err)
			cache, err = io.ReadAll(resp.Body)
			must(resp.Body.Close())
			must(err)
			if resp.StatusCode != http.StatusOK {
				panic(resp.Status)
			}
		}
		if !bytes.Equal(cache, bytes.Repeat([]byte{byte(v)}, size)) {
			panic("incorrect cached contents")
		}
	}
	srv.Close() // Wait for all handlers to finish before taking the snapshot.
	return statsSnapshot{counts.head.Load(), counts.get.Load(), counts.body.Load()}
}

type statsSnapshot struct {
	head, get, body int64
}

func main() {
	for _, conditional := range []bool{false, true} {
		got := run(conditional)
		want := statsSnapshot{0, 12, 12 * size}
		label := "Download every time"
		if conditional {
			want = statsSnapshot{12, 3, 3 * size}
			label = "Check first"
		}
		if got != want {
			panic(fmt.Sprintf("got %+v, want %+v", got, want))
		}
		fmt.Printf("%s: HEAD=%d GET=%d body=%d bytes\n", label, got.head, got.get, got.body)
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

