package sql_test

import (
	"context"
	"testing"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/kelindar/table"
	tablesql "github.com/kelindar/table/sql"
	"github.com/stretchr/testify/require"
)

func TestBlogBulkWrite(t *testing.T) {
	ctx := t.Context()
	server := mock.New("example", "us-east-1")
	server.SetRequestLogging(false)
	defer server.Close()
	bucket := s3.NewBucket(aws.DeriveKey(server.URL(), "access", "secret", "us-east-1", "s3"), "example")
	store, err := table.New("s3://example/products", table.WithBucket(bucket), table.WithFlushInterval(10*time.Millisecond), table.WithRefreshInterval(time.Hour))
	require.NoError(t, err)
	db := tablesql.Open(store)
	_, err = db.ExecContext(ctx, "CREATE TABLE books (title TEXT, price INTEGER CHECK (price >= 0))")
	require.NoError(t, err)
	books, err := store.Open(ctx, "books", nil)
	require.NoError(t, err)
	// Schema binding rejects unknown columns before anything is admitted.
	_, err = db.ExecContext(ctx, "INSERT INTO books(title,unknown) VALUES ('bad',1)")
	require.Error(t, err)
	n, err := books.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 0, n)
	// A value constraint applies to each row when executed.
	_, err = db.ExecContext(ctx, "INSERT INTO books(title,price) VALUES ('A',10),('B',-1),('C',30)")
	require.ErrorIs(t, err, table.ErrInvalidValue)
	require.ErrorContains(t, err, "confirmed rows: 1")
	t.Logf("failed insert: %s", err)
	// Query SQL and Go immediately, then reopen the same S3 prefix.
	rows, err := db.QueryContext(ctx, "SELECT title,price FROM books ORDER BY title")
	require.NoError(t, err)
	require.True(t, rows.Next())
	var title string
	var price int
	require.NoError(t, rows.Scan(&title, &price))
	require.Equal(t, "A", title)
	require.Equal(t, 10, price)
	require.False(t, rows.Next())
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	n, err = books.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	_, err = db.BeginTx(ctx, nil)
	require.Error(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO books(title,price) VALUES ('A',10),('B',20),('C',30)")
	require.NoError(t, err)
	n, err = books.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 4, n)
	t.Logf("after blind retry with fixed B: %d rows (A duplicated)", n)
	require.NoError(t, db.Close())
	require.NoError(t, store.Close(context.Background()))
	again, err := table.New("s3://example/products", table.WithBucket(bucket), table.WithRefreshInterval(time.Hour))
	require.NoError(t, err)
	defer func() { require.NoError(t, again.Close(context.Background())) }()
	reader := tablesql.Open(again)
	defer reader.Close()
	var a, b, c int
	require.NoError(t, reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM books WHERE title='A'").Scan(&a))
	require.NoError(t, reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM books WHERE title='B'").Scan(&b))
	require.NoError(t, reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM books WHERE title='C'").Scan(&c))
	require.Equal(t, 2, a)
	require.Equal(t, 1, b)
	require.Equal(t, 1, c)
	t.Logf("reopened: A=%d B=%d C=%d", a, b, c)
}
