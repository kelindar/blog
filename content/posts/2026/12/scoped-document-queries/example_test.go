package storage_test

import (
	"fmt"
	"testing"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
	"github.com/stretchr/testify/require"
)

type ScopeNote struct {
	storage.Meta `kind:"scope_note" json:",inline"`
	Name         string `json:"name"`
	Workflow     string `json:"status"`
}

func TestBlogQueryScope(t *testing.T) {
	ctx := t.Context()
	reg := storage.NewRegistry()
	storage.MustRegister[*ScopeNote](reg)
	db := sqlite.OpenEphemeral(reg)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	for i, row := range []struct{ tenant, namespace, name, status string }{
		{"acme", "team", "A", "open"},
		{"acme", "team", "B", "closed"},
		{"acme", "shared", "C", "open"},
		{"acme", "shared", "D", "open"},
		{"acme", "other", "E", "open"},
		{"other", "team", "F", "open"},
	} {
		note, err := storage.New[*ScopeNote](row.tenant, row.namespace)
		require.NoError(t, err)
		note.ID, note.Name, note.Workflow = fmt.Sprintf("%020d", i+1), row.name, row.status
		_, err = storage.Insert(ctx, db, note)
		require.NoError(t, err)
	}

	grants := map[string][]string{
		"team":   nil,
		"shared": {"00000000000000000003"},
	}
	open := map[string][]string{"status": {"open"}}
	cases := []struct {
		name  string
		query storage.Query
		want  []string
	}{
		{"nil selection", storage.Query{Tenant: "acme"}, []string{"A", "B", "C", "D", "E"}},
		{"empty selection", storage.Query{Tenant: "acme", Selection: map[string][]string{}}, nil},
		{"empty IDs", storage.Query{Tenant: "acme", Selection: map[string][]string{"team": {}}}, nil},
		{"selected", storage.Query{Tenant: "acme", Selection: grants}, []string{"A", "B", "C"}},
		{"namespace filter alone", storage.Query{Tenant: "acme", Namespaces: []string{"team", "shared"}, Filters: open}, []string{"A", "C", "D"}},
		{"selected and open", storage.Query{Tenant: "acme", Selection: grants, Filters: open}, []string{"A", "C"}},
		{"missing tenant", storage.Query{Selection: grants, Filters: open}, []string{"A", "C", "F"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, err := storage.Count[*ScopeNote](ctx, db, tc.query)
			require.NoError(t, err)
			require.Equal(t, len(tc.want), n)
			tc.query.SortBy = []string{"name"}
			rows, err := storage.Search[*ScopeNote](ctx, db, tc.query)
			require.NoError(t, err)
			var got []string
			for note := range rows {
				got = append(got, note.Name)
			}
			require.Equal(t, tc.want, got)
			t.Logf("count=%d, rows=%v", n, got)
		})
	}
	rows, err := storage.Search[*ScopeNote](ctx, db, storage.Query{
		Tenant: "acme", Selection: grants, Filters: open,
		SortBy: []string{"name"}, Offset: 1, Limit: 1,
	})
	require.NoError(t, err)
	var page []string
	for note := range rows {
		page = append(page, note.Name)
	}
	require.Equal(t, []string{"C"}, page)
	t.Logf("page 2, size 1: %v", page)
}
