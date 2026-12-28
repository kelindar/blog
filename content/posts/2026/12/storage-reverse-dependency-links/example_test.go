package sqlite_test

import (
	"testing"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
	"github.com/stretchr/testify/require"
)

type dataset struct {
	storage.Meta `kind:"dataset" json:",inline"`
	Name         string `json:"name"`
}

type report struct {
	storage.Meta `kind:"report" json:",inline"`
	Dataset      storage.URN `json:"dataset" link:"dataset"`
}

func TestBlogReverseLinks(t *testing.T) {
	ctx := t.Context()
	registry := storage.NewRegistry()
	_, err := storage.Register[*dataset](registry)
	require.NoError(t, err)
	_, err = storage.Register[*report](registry)
	require.NoError(t, err)
	db := sqlite.OpenEphemeral(registry)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	makeDataset := func(tenant, name string) *dataset {
		d, err := storage.Create(ctx, db, func(d *dataset) error {
			d.Name = name
			return nil
		}, tenant, "default")
		require.NoError(t, err)
		return d
	}
	a, b, other := makeDataset("acme", "January"), makeDataset("acme", "February"), makeDataset("other", "Foreign")
	r, err := storage.Create(ctx, db, func(r *report) error {
		r.Dataset = a.URN()
		return nil
	}, "acme", "default")
	require.NoError(t, err)
	linkCount := func(target storage.URN) int {
		links, err := db.Links(ctx, target)
		require.NoError(t, err)
		if len(links) == 1 {
			require.Equal(t, r.URN(), links[0].Source)
			require.Equal(t, storage.Path("dataset"), links[0].Path)
			require.Equal(t, storage.LinkDependency, links[0].Kind)
		}
		return len(links)
	}
	check := func(name string, target storage.URN, wantA, wantB int) {
		t.Helper()
		stored, err := storage.Fetch[*report](ctx, db, r.URN())
		require.NoError(t, err)
		require.Equal(t, target, stored.Dataset)
		require.Equal(t, wantA, linkCount(a.URN()))
		require.Equal(t, wantB, linkCount(b.URN()))
		require.Zero(t, linkCount(other.URN()))
		t.Logf("%s: January links=%d, February links=%d, foreign links=0", name, wantA, wantB)
	}
	check("created", a.URN(), 1, 0)
	r.Dataset = b.URN()
	r, err = storage.Update(ctx, db, r)
	require.NoError(t, err)
	check("switched", b.URN(), 0, 1)

	r.Dataset = other.URN()
	_, err = storage.Update(ctx, db, r)
	require.ErrorContains(t, err, "link crosses tenants")
	check("rejected edit rolled back", b.URN(), 0, 1)
}
