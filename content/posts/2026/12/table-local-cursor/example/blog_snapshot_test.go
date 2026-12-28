package table

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/stretchr/testify/require"
)

func TestBlogSnapshot(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	server := mock.New("example", "us-east-1")
	server.SetRequestLogging(false)
	defer server.Close()
	bucket := s3.NewBucket(aws.DeriveKey(server.URL(), "access", "secret", "us-east-1", "s3"), "example")
	store, err := New("s3://example/catalog", WithBucket(bucket), WithFlushInterval(time.Hour), WithRefreshInterval(time.Hour))
	require.NoError(t, err)
	defer func() { require.NoError(t, store.Close(context.Background())) }()
	books, err := store.Open(ctx, "books", Schema{"price": "INTEGER"})
	require.NoError(t, err)
	const n = 1024
	ids := make([]string, n)
	for i := range ids {
		row, _ := books.Insert(ctx, func(r *Row) error { return r.Set("price", int64(10)) })
		require.NotEmpty(t, row.ID())
		ids[i] = row.ID()
	}
	require.NoError(t, store.Flush(ctx))
	// Await the asynchronous local block builder, not a storage checkpoint.
	books.commandMu.Lock()
	j := books.sealing
	books.commandMu.Unlock()
	if j != nil {
		select {
		case <-j.done:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	// The builder publishes after signaling. Poll only the local directory.
	require.Eventually(t, func() bool { books.mu.RLock(); defer books.mu.RUnlock(); return len(books.columns.Pages) > 0 }, time.Second, time.Millisecond)
	books.mu.RLock()
	pages := len(books.columns.Pages)
	words := 0
	for _, p := range books.columns.Pages {
		words += len(p.Visible)
	}
	books.mu.RUnlock()
	require.Equal(t, 1, pages)
	require.Equal(t, 16, words)
	before := store.Stats()
	next, closeCursor, err := books.Cursor(ctx)
	require.NoError(t, err)
	defer closeCursor()
	row, ok := next()
	require.True(t, ok)
	old := map[string]bool{row.ID(): true}
	price, ok := row.Get[int64]("price")
	require.True(t, ok)
	require.EqualValues(t, 10, price)
	var completed = make(chan error, 1)
	go func() {
		for i, id := range ids {
			if i%2 == 0 {
				books.Delete(ctx, id)
				continue
			}
			r, _ := books.Write(ctx, id, func(row *Row) error { return row.Set("price", int64(20)) })
			if r.ID() != id {
				completed <- fmt.Errorf("update not accepted")
				return
			}
		}
		for range 256 {
			r, _ := books.Insert(ctx, func(row *Row) error { return row.Set("price", int64(30)) })
			if r.ID() == "" {
				completed <- fmt.Errorf("insert not accepted")
				return
			}
		}
		completed <- nil
	}()
	// A writer completes while the reader is paused, without waiting on a reader lock.
	select {
	case err := <-completed:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("writer blocked", ctx.Err())
	}
	for r, ok := next(); ok; r, ok = next() {
		require.False(t, old[r.ID()])
		old[r.ID()] = true
		v, found := r.Get[int64]("price")
		require.True(t, found)
		require.EqualValues(t, 10, v)
	}
	require.Len(t, old, n)
	for _, id := range ids {
		require.True(t, old[id])
	}
	counts := map[int64]int{}
	for r, err := range books.Each(ctx) {
		require.NoError(t, err)
		v, ok := r.Get[int64]("price")
		require.True(t, ok)
		counts[v]++
	}
	require.Equal(t, map[int64]int{20: 512, 30: 256}, counts)
	after := store.Stats()
	require.Equal(t, before.Gets, after.Gets)
	require.Equal(t, before.Lists, after.Lists)
	t.Logf("old cursor: %d original IDs at price 10; new scan: 512 at price 20, 256 at price 30; writer completed while cursor paused", len(old))
	t.Logf("resident block visibility: 16 uint64 words for 1,024 slots = 128 bytes (bitmap only)")
	t.Logf("Store.Stats delta: GET=%d LIST=%d PUT=%d DELETE=%d (before explicit final flush)", after.Gets-before.Gets, after.Lists-before.Lists, after.Puts-before.Puts, after.Deletes-before.Deletes)
	require.NoError(t, store.Flush(ctx))
}
