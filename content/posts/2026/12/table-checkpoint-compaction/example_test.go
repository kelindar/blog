package table_test

import (
	"context"
	"testing"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/kelindar/table"
	"github.com/stretchr/testify/require"
)

func TestBlogCheckpoint(t *testing.T) {
	ctx := t.Context()
	server := mock.New("table-test", "us-east-1")
	t.Cleanup(server.Close)
	server.SetRequestLogging(false)
	bucket := s3.NewBucket(aws.DeriveKey(server.URL(), "access", "secret", "us-east-1", "s3"), "table-test")
	open := func(schema table.Schema) (*table.Store, *table.Table) {
		t.Helper()
		store, err := table.New("s3://table-test/blog-checkpoint", table.WithBucket(bucket),
			table.WithRefreshInterval(time.Hour), table.WithFlushInterval(time.Hour))
		require.NoError(t, err)
		t.Cleanup(func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			require.NoError(t, store.Close(closeCtx))
		})
		items, err := store.Open(ctx, "readings", schema)
		require.NoError(t, err)
		return store, items
	}
	write := func(store *table.Store, items *table.Table, value int) {
		t.Helper()
		_, receipt := items.Write(ctx, "sensor-1", func(row *table.Row) error {
			return row.Set("value", value)
		})
		require.NoError(t, store.Flush(ctx))
		require.NoError(t, receipt.Wait())
	}
	verify := func(items *table.Table, value int) {
		t.Helper()
		row, err := items.Read(ctx, "sensor-1")
		require.NoError(t, err)
		actual, ok := row.Get[int]("value")
		require.True(t, ok)
		require.Equal(t, value, actual)
		n, err := items.Count(ctx)
		require.NoError(t, err)
		require.Equal(t, 1, n)
	}

	const prefix = "blog-checkpoint/tables/readings/"
	writer, items := open(table.Schema{"value": "INTEGER"})
	for value := 1; value <= 12; value++ {
		write(writer, items, value)
	}
	require.Len(t, server.ListObjects(prefix+"segments/"), 12)
	require.Empty(t, server.ListObjects(prefix+"checkpoints/"))
	_, replay := open(nil)
	verify(replay, 12)
	t.Log("before checkpoint: 12 segments, 0 checkpoint objects, value 12")

	// Close drains writes and attempts checkpoint publication and cleanup.
	require.NoError(t, writer.Close(ctx))
	require.Empty(t, server.ListObjects(prefix+"segments/"))
	checkpoints := server.ListObjects(prefix + "checkpoints/")
	require.Len(t, checkpoints, 1)
	after, loaded := open(nil)
	verify(loaded, 12)
	t.Logf("after checkpoint: 0 segments, %d checkpoint objects, value 12", len(checkpoints))

	write(after, loaded, 13)
	require.Len(t, server.ListObjects(prefix+"segments/"), 1)
	require.Equal(t, checkpoints, server.ListObjects(prefix+"checkpoints/"))
	_, tail := open(nil)
	verify(tail, 13)
	t.Log("checkpoint plus tail: 1 segment, 1 checkpoint object, value 13")
}
