package storage_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
	"github.com/kelindar/storage/state"
	"github.com/stretchr/testify/require"
)

var errInjected = errors.New("injected delete failure")

type diskFiles struct {
	dir        string
	failDelete bool
}

func (f *diskFiles) Open(name string) (fs.File, error) {
	return os.DirFS(f.dir).Open(name)
}
func (f *diskFiles) Write(ctx context.Context, name string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path := filepath.Join(f.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	return "", os.WriteFile(path, data, 0600)
}
func (f *diskFiles) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.failDelete {
		return errInjected
	}
	err := os.Remove(filepath.Join(f.dir, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

type deleteFailure struct {
	storage.Storage
}

func (s deleteFailure) Delete(context.Context, storage.URN) (storage.Object, error) {
	return nil, errInjected
}

func TestBlogBlobRecovery(t *testing.T) {
	for _, tc := range []struct {
		name        string
		fileFailure bool
	}{
		{"file unavailable", true},
		{"metadata delete failed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			reg := storage.NewRegistry()
			storage.MustRegister[*storage.Blob](reg, storage.Options{
				States: state.Machine{
					"create": "* -> active",
					"delete": "active -> deleting",
				},
			})
			dsn := filepath.Join(t.TempDir(), "metadata.db")
			files := &diskFiles{dir: t.TempDir()}
			db, err := sqlite.Open(dsn, reg)
			require.NoError(t, err)

			store := storage.NewStore(db, files)
			scope := storage.URN{Tenant: "acme", Namespace: "team"}
			blob, err := store.Upload(ctx, scope, "text/plain", []byte("remove me"))
			require.NoError(t, err)
			keep, err := store.Upload(ctx, scope, "text/plain", []byte("keep me"))
			require.NoError(t, err)
			require.Equal(t, state.Active, blob.State)
			_, err = fs.Stat(files, blob.ObjectKey)
			require.NoError(t, err)
			t.Log("before deletion: active row, file present")

			if tc.fileFailure {
				files.failDelete = true
			} else {
				store = storage.NewStore(deleteFailure{db}, files)
			}
			_, err = store.Delete(ctx, blob.URN())
			require.ErrorIs(t, err, errInjected)
			pending, err := storage.Fetch[*storage.Blob](ctx, store, blob.URN())
			require.NoError(t, err)
			require.Equal(t, state.Deleting, pending.State)
			_, err = pending.Read(ctx)
			require.ErrorIs(t, err, storage.ErrDeleting)
			_, statErr := fs.Stat(files, blob.ObjectKey)
			if tc.fileFailure {
				require.NoError(t, statErr)
			} else {
				require.ErrorIs(t, statErr, fs.ErrNotExist)
			}
			t.Logf("after failure: deleting row, file present=%t, read rejected", statErr == nil)

			require.NoError(t, db.Close())
			db, err = sqlite.Open(dsn, reg)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, db.Close()) })
			files = &diskFiles{dir: files.dir}
			store = storage.NewStore(db, files)
			pending, err = storage.Fetch[*storage.Blob](ctx, store, blob.URN())
			require.NoError(t, err)
			require.Equal(t, state.Deleting, pending.State)
			t.Log("after reopening SQLite: deleting row remains")
			require.NoError(t, store.Recover(ctx))
			_, err = storage.Fetch[*storage.Blob](ctx, store, blob.URN())
			require.ErrorIs(t, err, storage.ErrNotFound)
			_, err = fs.Stat(files, blob.ObjectKey)
			require.ErrorIs(t, err, fs.ErrNotExist)
			require.NoError(t, store.Recover(ctx))
			survivor, err := storage.Fetch[*storage.Blob](ctx, store, keep.URN())
			require.NoError(t, err)
			data, err := survivor.Read(ctx)
			require.NoError(t, err)
			require.Equal(t, "keep me", string(data))
			n, err := storage.Count[*storage.Blob](ctx, store, storage.Query{})
			require.NoError(t, err)
			require.Equal(t, 1, n)
			t.Log("after recovery twice: row absent, file absent, 1 unrelated blob still readable")
		})
	}
}
