package column_test

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/kelindar/column"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlogComputedIndex(t *testing.T) {
	books := column.NewCollection()
	t.Cleanup(func() { require.NoError(t, books.Close()) })
	require.NoError(t, books.CreateColumn("price", column.ForInt64()))
	require.NoError(t, books.CreateColumn("title", column.ForString()))
	const rows = 1024
	var ids [rows]uint32
	for i := range ids {
		id, err := books.Insert(func(r column.Row) error {
			r.SetInt64("price", int64(i))
			r.SetString("title", "Notebook")
			return nil
		})
		require.NoError(t, err)
		ids[i] = id
	}

	var indexedCalls, scanCalls atomic.Int64
	require.NoError(t, books.CreateIndex("cheap", "price", func(r column.Reader) bool {
		indexedCalls.Add(1)
		return r.Int() < 100
	}))
	assert.Equal(t, int64(rows), indexedCalls.Load())
	t.Logf("building index: %d predicate calls", indexedCalls.Load())
	indexedCalls.Store(0)
	countIndexed := func() int {
		t.Helper()
		var n int
		require.NoError(t, books.Query(func(txn *column.Txn) error {
			n = txn.With("cheap").Count()
			return nil
		}))
		return n
	}
	for i := 0; i < 100; i++ {
		require.NoError(t, books.Query(func(txn *column.Txn) error {
			assert.Equal(t, 100, txn.WithInt("price", func(p int64) bool {
				scanCalls.Add(1)
				return p < 100
			}).Count())
			return nil
		}))
		assert.Equal(t, 100, countIndexed())
	}
	assert.Equal(t, int64(rows*100), scanCalls.Load())
	assert.Zero(t, indexedCalls.Load())
	t.Logf("100 queries: scan %d predicate calls, indexed %d predicate calls, 100 matches each", scanCalls.Load(), indexedCalls.Load())

	require.NoError(t, books.QueryAt(ids[0], func(r column.Row) error {
		r.SetString("title", "Sketchbook")
		return nil
	}))
	assert.Zero(t, indexedCalls.Load())
	require.NoError(t, books.QueryAt(ids[0], func(r column.Row) error {
		r.SetInt64("price", 999)
		return nil
	}))
	assert.Equal(t, 99, countIndexed())
	require.NoError(t, books.QueryAt(ids[500], func(r column.Row) error {
		r.SetInt64("price", 1)
		return nil
	}))
	assert.Equal(t, 100, countIndexed())
	assert.Equal(t, int64(2), indexedCalls.Load())
	t.Logf("unrelated title edit + 2 price edits: %d index predicate calls, count 100 -> 99 -> 100", indexedCalls.Load())

	indexedCalls.Store(0)
	aborted := errors.New("abort")
	require.ErrorIs(t, books.QueryAt(ids[1], func(r column.Row) error {
		r.SetInt64("price", 999)
		return aborted
	}), aborted)
	assert.Zero(t, indexedCalls.Load())
	assert.Equal(t, 100, countIndexed())
	require.True(t, books.DeleteAt(ids[1]))
	assert.Equal(t, 99, countIndexed())
	assert.Zero(t, indexedCalls.Load())
	t.Logf("rolled-back price edit and deletion: %d predicate calls, count 100 -> 100 -> 99", indexedCalls.Load())
}
