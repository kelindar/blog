package storage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type BookStock struct {
	storage.Meta `kind:"bookstock" json:",inline"`
	Available    int    `json:"available"`
	Title        string `json:"title"`
}

var insufficient = errors.New("not enough stock")

func reserve(book *BookStock) error {
	if book.Available < 2 {
		return insufficient
	}
	book.Available -= 2
	return nil
}

// competingStore forces a real competing update just before one Patch attempt.
type competingStore struct {
	storage.Storage
	compete func() error
}

func (s *competingStore) Update(ctx context.Context, v storage.Object) (storage.Object, error) {
	if s.compete != nil {
		compete := s.compete
		s.compete = nil
		if err := compete(); err != nil {
			return nil, err
		}
	}
	return s.Storage.Update(ctx, v)
}

func TestBlogCAS(t *testing.T) {
	ctx := t.Context()
	registry := storage.NewRegistry()
	storage.MustRegister[*BookStock](registry)
	db := sqlite.OpenEphemeral(registry)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	seed := func() *BookStock {
		t.Helper()
		stock, err := storage.Create[*BookStock](ctx, db, func(b *BookStock) error {
			b.Available, b.Title = 3, "Notebook"
			return nil
		}, "shop", "default")
		require.NoError(t, err)
		return stock
	}

	t.Run("stale update", func(t *testing.T) {
		book := seed()
		a, err := storage.Fetch[*BookStock](ctx, db, book.URN())
		require.NoError(t, err)
		b, err := storage.Fetch[*BookStock](ctx, db, book.URN())
		require.NoError(t, err)
		require.NoError(t, reserve(a))
		require.NoError(t, reserve(b))
		_, err = storage.Update(ctx, db, a)
		require.NoError(t, err)
		_, err = storage.Update(ctx, db, b)
		require.ErrorIs(t, err, storage.ErrConflict)

		_, err = storage.Patch(ctx, db, book.URN(), reserve)
		require.ErrorIs(t, err, insufficient)
		current, err := storage.Fetch[*BookStock](ctx, db, book.URN())
		require.NoError(t, err)
		assert.Equal(t, 1, current.Available)
		t.Logf("start=3, A=2 reserved, B=conflict, retry=%s, final=%d", errString(insufficient), current.Available)
	})

	t.Run("retry after unrelated edit", func(t *testing.T) {
		book := seed()
		s := &competingStore{Storage: db}
		s.compete = func() error {
			_, err := storage.Patch(ctx, db, book.URN(), func(b *BookStock) error {
				b.Title = "Notebook (blue)"
				return nil
			})
			return err
		}

		attempts := 0 // Test instrumentation only.
		updated, err := storage.Patch(ctx, s, book.URN(), func(b *BookStock) error {
			attempts++
			return reserve(b)
		})
		require.NoError(t, err)
		assert.Equal(t, 2, attempts)
		assert.Equal(t, "Notebook (blue)", updated.Title)
		assert.Equal(t, 1, updated.Available)
		t.Logf("callback ran %d times; title=%q; available=%d", attempts, updated.Title, updated.Available)
	})
}

func errString(err error) string { return err.Error() }
