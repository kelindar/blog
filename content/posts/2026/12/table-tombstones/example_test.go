package table_test

import (
	"context"
	"testing"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/kelindar/table"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlogTombstone(t *testing.T) {
	for _, tc := range []struct {
		name        string
		deleteFirst bool
	}{
		{"delete then edit", true},
		{"edit then delete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			server := mock.New("table-test", "us-east-1")
			t.Cleanup(server.Close)
			server.SetRequestLogging(false)
			bucket := s3.NewBucket(aws.DeriveKey(server.URL(), "access", "secret", "us-east-1", "s3"), "table-test")
			open := func(schema table.Schema) (*table.Store, *table.Table) {
				t.Helper()
				store, err := table.New("s3://table-test/blog-tombstone", table.WithBucket(bucket),
					table.WithRefreshInterval(time.Hour), table.WithFlushInterval(time.Hour))
				require.NoError(t, err)
				t.Cleanup(func() {
					closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					require.NoError(t, store.Close(closeCtx))
				})
				books, err := store.Open(ctx, "books", schema)
				require.NoError(t, err)
				return store, books
			}
			a, left := open(table.Schema{"title": "TEXT", "price": "REAL"})
			const id = "book-42"
			_, receipt := left.Write(ctx, id, func(r *table.Row) error {
				if err := r.Set("title", "Notebook"); err != nil {
					return err
				}
				return r.Set("price", 10.0)
			})
			require.NoError(t, a.Flush(ctx))
			require.NoError(t, receipt.Wait())
			b, right := open(nil)
			_, err := right.Read(ctx, id)
			require.NoError(t, err)

			takeOffSale := func() {
				r := left.Delete(ctx, id)
				require.NoError(t, a.Flush(ctx))
				require.NoError(t, r.Wait())
			}
			discount := func() {
				_, r := right.Write(ctx, id, func(row *table.Row) error {
					return row.Set("price", 7.50)
				})
				require.NoError(t, b.Flush(ctx))
				require.NoError(t, r.Wait())
			}

			if tc.deleteFirst {
				takeOffSale()
				discount() // Right has not refreshed since the delete.
			} else {
				discount()
				takeOffSale() // Left has not refreshed since the update.
			}
			for _, books := range []*table.Table{left, right} {
				require.NoError(t, books.Refresh(ctx))
				_, err := books.Read(ctx, id)
				assert.ErrorIs(t, err, table.ErrNotFound)
				n, err := books.Count(ctx)
				require.NoError(t, err)
				assert.Equal(t, 0, n)
			}

			// Once a replica knows about the tombstone, normal Write is rejected.
			_, receipt = right.Write(ctx, id, func(*table.Row) error {
				t.Fatal("a deleted row should not be editable")
				return nil
			})
			require.ErrorIs(t, receipt.Wait(), table.ErrNotFound)

			// Restore visibility explicitly, without overwriting any field.
			receipt = left.Restore(ctx, id)
			require.NoError(t, a.Flush(ctx))
			require.NoError(t, receipt.Wait())
			for _, books := range []*table.Table{left, right} {
				require.NoError(t, books.Refresh(ctx))
				row, err := books.Read(ctx, id)
				require.NoError(t, err)
				price, ok := row.Get[float64]("price")
				require.True(t, ok)
				assert.Equal(t, 7.50, price)
				title, ok := row.Get[string]("title")
				require.True(t, ok)
				assert.Equal(t, "Notebook", title)
				n, err := books.Count(ctx)
				require.NoError(t, err)
				assert.Equal(t, 1, n)
			}
			t.Logf("%s: merged visible rows=0/0, restored visible rows=1/1, price=7.50/7.50", tc.name)
		})
	}
}
