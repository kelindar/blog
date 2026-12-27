package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
)

const (
	name = "catalog"
	oldOwner = "old-attempt"
	deleteOwned = "DELETE FROM locks WHERE name = ? AND owner = ?"
)

func main() {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "storage-lease-")
	check(err)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "lease.db")

	store, err := sqlite.Open(path, storage.NewRegistry())
	check(err)
	defer store.Close()
	raw, err := sql.Open("sqlite3", path)
	check(err)
	defer raw.Close()

	// Simulate a successful write whose result the caller loses.
	attempt, cancel := context.WithCancel(ctx)
	_, err = raw.ExecContext(attempt, "INSERT INTO locks(name, owner, expires_at) VALUES (?, ?, ?)",
		name, oldOwner, time.Now().Add(time.Minute).UnixMilli())
	check(err)
	cancel()

	_, err = raw.ExecContext(attempt, deleteOwned, name, oldOwner)
	if !errors.Is(err, context.Canceled) {
		panic(fmt.Sprintf("expected cancellation, got %v", err))
	}
	fmt.Println("Cleanup with cancelled context: context canceled")

	cleanup, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	result, err := raw.ExecContext(cleanup, deleteOwned, name, oldOwner)
	check(err)
	expectRows(result, 1)
	fmt.Println("Cleanup with fresh context: 1 row deleted")

	next, done := context.WithTimeout(ctx, time.Second)
	defer done()
	_, unlock, err := store.Lock(next, name)
	check(err)
	defer unlock()
	fmt.Println("Next caller: acquired")

	// The old token must not delete the successor's lease.
	result, err = raw.ExecContext(cleanup, deleteOwned, name, oldOwner)
	check(err)
	expectRows(result, 0)
	var current string
	check(raw.QueryRowContext(ctx, "SELECT owner FROM locks WHERE name = ?", name).Scan(&current))
	if current == oldOwner || current == "" {
		panic("wrong owner for successor")
	}
	fmt.Println("Old token against new owner: 0 rows deleted")
}

func expectRows(result sql.Result, want int64) {
	got, err := result.RowsAffected()
	check(err)
	if got != want {
		panic(fmt.Sprintf("affected %d rows, want %d", got, want))
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

