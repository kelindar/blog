package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
)

type Document struct {
	storage.Meta `kind:"document" json:",inline"`
	Title string `json:"title"`
}

func main() {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "storage-changes-")
	check(err)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "changes.db")
	reg := storage.NewRegistry()
	storage.MustRegister[*Document](reg)

	db, err := sqlite.Open(path, reg)
	check(err)
	doc, err := storage.New[*Document]("acme", "default")
	check(err)
	doc.Title = "original"
	doc, err = storage.Insert(ctx, db, doc)
	check(err)
	doc.Title = "updated"
	doc, err = storage.Update(ctx, db, doc)
	check(err)
	_, err = storage.Delete[*Document](ctx, db, doc.URN())
	check(err)

	consume(path, db, []string{"create", "update", "delete"}, true)
	check(db.Close())

	db, err = sqlite.Open(path, reg)
	check(err)
	defer db.Close()
	doc, err = storage.New[*Document]("acme", "default")
	check(err)
	doc.Title = "new"
	_, err = storage.Insert(ctx, db, doc)
	check(err)
	consume(path, db, []string{"create"}, false)
}

func consume(path string, db storage.Storage, want []string, retry bool) {
	// Use a separate connection to inspect the cursor for this test only.
	raw, err := sql.Open("sqlite3", path)
	check(err)
	defer raw.Close()
	var target int64
	check(raw.QueryRow("SELECT MAX(seq) FROM change_log").Scan(&target))

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	done := make(chan error, 1)
	var deliveries [][]string
	go func() {
		done <- db.Changes(ctx, "search-index", "document", time.Time{},
			func(_ context.Context, batch []storage.Change) error {
				actions := make([]string, len(batch))
				for i, ch := range batch {
					actions[i] = ch.Action
				}
				deliveries = append(deliveries, actions)
				if retry && len(deliveries) == 1 {
					return errors.New("simulated index failure")
				}
				return nil
			})
	}()

	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		var seq int64
		err := raw.QueryRowContext(ctx,
			"SELECT seq FROM change_cursors WHERE consumer = ? AND kind = ?",
			"search-index", "document").Scan(&seq)
		if err == nil && seq == target {
			break
		}
		select {
		case <-ctx.Done():
			panic("timed out waiting for cursor")
		case <-tick.C:
		}
	}
	cancel()
	check(<-done)

	wantCalls := 1
	if retry {
		wantCalls = 2
	}
	if len(deliveries) != wantCalls {
		panic(fmt.Sprintf("unexpected deliveries: %v", deliveries))
	}
	for _, actions := range deliveries {
		if !slices.Equal(actions, want) {
			panic(fmt.Sprintf("unexpected actions: %v", actions))
		}
	}
	if retry {
		fmt.Println("Initial callback:", strings.Join(deliveries[0], ", "))
		fmt.Println("Retried callback:", strings.Join(deliveries[1], ", "))
	} else {
		fmt.Println("After reopening:", strings.Join(deliveries[0], ", "))
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

