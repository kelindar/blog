package tales

import (
	"context"
	"fmt"
	"math/rand"
	"testing"
	"time"

	s3mock "github.com/kelindar/s3/mock"
	"github.com/stretchr/testify/require"
)

// Uses testService, collectEvents, eventTexts, and measuredClient from
// Tales' existing tests. Copy this file into the module root.
func TestArticleActorHistory(t *testing.T) {
	ctx := context.Background()
	server := s3mock.New("events", "us-east-1")
	defer server.Close()
	day := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	writer := testService(t, server, "article", "writer", func(c *config) {
		c.now = func() time.Time { return day }
	})

	rng := rand.New(rand.NewSource(42))
	payload := make([]byte, 60_000)
	all, shared := []string{}, []string{}
	for i := 0; i < 120; i++ {
		_, err := rng.Read(payload)
		require.NoError(t, err)
		text := string(payload)
		actors := []uint32{1}
		if i == 0 || i == 119 {
			actors = append(actors, 2)
			shared = append(shared, text)
		}
		require.NoError(t, writer.Log(text, actors...))
		all = append(all, text)
	}
	require.NoError(t, writer.Sync(ctx))
	require.NoError(t, writer.Close())

	clock := day.Add(72 * time.Hour)
	reader := testService(t, server, "article", "reader", func(c *config) {
		c.now = func() time.Time { return clock }
	})
	defer reader.Close()
	meter := &measuredClient{Client: reader.s3Client}
	reader.s3Client = meter

	for _, stage := range []string{"writer", "compact", "cleaned"} {
		if stage != "writer" {
			if stage == "cleaned" {
				clock = clock.Add(25 * time.Hour)
			}
			require.NoError(t, reader.Compact(ctx, day))
		}
		for _, query := range []struct {
			name   string
			actors []uint32
			want   []string
			ranges int
		}{
			{"1", []uint32{1}, all, 2},
			{"1,2", []uint32{1, 2}, shared, 4},
			{"1,3", []uint32{1, 3}, nil, 0},
		} {
			meter.bytes, meter.requests = 0, 0
			events := collectEvents(t, reader.Scan(ctx, day, day, query.actors...))
			require.Equal(t, len(query.want), len(events))
			if len(query.want) > 0 {
				require.Equal(t, query.want, eventTexts(events))
			}
			require.Equal(t, query.ranges, meter.requests)
			fmt.Printf("%s | %s | %d | %d | %d\n", stage, query.name, len(events), meter.requests, meter.bytes)
		}
	}
	require.False(t, server.ObjectExists("article/"+keyOfChunk(dayKey(day), writer.config.WriterID, 0)))
}
