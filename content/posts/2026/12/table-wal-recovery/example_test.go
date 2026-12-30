package table_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kelindar/s3"
	"github.com/kelindar/s3/aws"
	"github.com/kelindar/s3/mock"
	"github.com/kelindar/table"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const location = "s3://table-test/blog-recovery"
const id = "book-42"

func recoveryBucket(url string) *s3.Bucket {
	return s3.NewBucket(aws.DeriveKey(url, "access", "secret", "us-east-1", "s3"), "table-test")
}

func TestBlogRecovery(t *testing.T) {
	if endpoint := os.Getenv("BLOG_RECOVERY_ENDPOINT"); endpoint != "" {
		opts := []table.Option{table.WithBucket(recoveryBucket(endpoint)), table.WithFlushInterval(time.Hour)}
		if dir := os.Getenv("BLOG_RECOVERY_LOG"); dir != "" {
			opts = append(opts, table.WithWAL(dir))
		}
		store, err := table.New(location, opts...)
		require.NoError(t, err)
		books, err := store.Open(t.Context(), "books", nil)
		require.NoError(t, err)
		row, _ := books.Write(t.Context(), id, func(row *table.Row) error {
			return row.Set("title", "Notebook")
		})
		require.Equal(t, id, row.ID())
		fmt.Println("ACCEPTED")
		time.Sleep(time.Hour)
		return
	}

	for _, useWAL := range []bool{false, true} {
		t.Run(fmt.Sprintf("wal=%t", useWAL), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			server := mock.New("table-test", "us-east-1")
			defer server.Close()
			server.SetRequestLogging(false)
			bucket := recoveryBucket(server.URL())
			wal := filepath.Join(t.TempDir(), "writer")

			store, err := table.New(location, table.WithBucket(bucket))
			require.NoError(t, err)
			_, err = store.Open(ctx, "books", table.Schema{"title": "TEXT"})
			require.NoError(t, err)
			require.NoError(t, store.Close(ctx))

			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBlogRecovery$")
			log := ""
			if useWAL {
				log = wal
			}
			cmd.Env = append(os.Environ(), "BLOG_RECOVERY_ENDPOINT="+server.URL(), "BLOG_RECOVERY_LOG="+log)
			out, err := cmd.StdoutPipe()
			require.NoError(t, err)
			require.NoError(t, cmd.Start())
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			line, err := bufio.NewReader(out).ReadString('\n')
			require.NoError(t, err)
			require.Equal(t, "ACCEPTED\n", line)
			require.NoError(t, cmd.Process.Kill())
			require.Error(t, cmd.Wait())

			// Check S3 alone before any log replay.
			remote, err := table.New(location, table.WithBucket(bucket))
			require.NoError(t, err)
			books, err := remote.Open(ctx, "books", nil)
			require.NoError(t, err)
			_, err = books.Read(ctx, id)
			require.ErrorIs(t, err, table.ErrNotFound)
			require.NoError(t, remote.Close(ctx))

			// Reopen using the same endpoint, bucket, prefix, table and log.
			opts := []table.Option{table.WithBucket(bucket)}
			if useWAL {
				opts = append(opts, table.WithWAL(wal))
			}
			restarted, err := table.New(location, opts...)
			require.NoError(t, err)
			books, err = restarted.Open(ctx, "books", nil)
			require.NoError(t, err)
			row, err := books.Read(ctx, id)
			if useWAL {
				require.NoError(t, err)
				assert.Equal(t, "Notebook", title(row))
			} else {
				require.ErrorIs(t, err, table.ErrNotFound)
			}
			require.NoError(t, restarted.Flush(ctx))
			require.NoError(t, restarted.Close(ctx))

			remote, err = table.New(location, table.WithBucket(bucket))
			require.NoError(t, err)
			books, err = remote.Open(ctx, "books", nil)
			require.NoError(t, err)
			row, err = books.Read(ctx, id)
			if useWAL {
				require.NoError(t, err)
				assert.Equal(t, "Notebook", title(row))
			} else {
				require.ErrorIs(t, err, table.ErrNotFound)
			}
			require.NoError(t, remote.Close(ctx))
			t.Logf("WAL=%t: accepted 1; S3 before restart 0; S3 after recovery %d", useWAL, map[bool]int{true: 1, false: 0}[useWAL])
		})
	}
}

func title(row table.Row) string {
	value, _ := row.Get[string]("title")
	return value
}
