package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kelindar/storage"
	"github.com/kelindar/storage/driver/sqlite"
)

type Details struct {
	Priority string `json:"priority"`
}

type Ticket struct {
	storage.Meta `kind:"ticket" json:",inline"`
	Title        string  `json:"title"`
	Details      Details `json:"details"`
}

func main() {
	ctx := context.Background()
	registry := storage.NewRegistry()
	storage.MustRegister[*Ticket](registry)
	db := sqlite.OpenEphemeral(registry)
	defer db.Close()

	for _, row := range []struct{ tenant, namespace, title, priority string }{
		{"acme", "default", "A", "high"},
		{"acme", "default", "B", "low"},
		{"acme", "default", "C", "high"},
		{"acme", "archive", "D", "high"},
		{"other", "default", "E", "high"},
		{"other", "default", "F", "low"},
	} {
		ticket, err := storage.New[*Ticket](row.tenant, row.namespace)
		check(err)
		ticket.Title, ticket.Details.Priority = row.title, row.priority
		_, err = storage.Insert(ctx, db, ticket)
		check(err)
	}

	for _, test := range []struct {
		label string
		q storage.Query
		want int
	}{
		{"All", storage.Query{}, 6},
		{"Acme", storage.Query{Tenant: "acme"}, 4},
		{"Acme/default", storage.Query{Tenant: "acme", Namespaces: []string{"default"}}, 3},
		{"Acme/default/high", storage.Query{
			Tenant: "acme", Namespaces: []string{"default"},
			Filters: map[string][]string{"details.priority": {"high"}},
		}, 2},
	} {
		n, err := storage.Count[*Ticket](ctx, db, test.q)
		check(err)
		if n != test.want {
			panic(fmt.Sprintf("count %s = %d, want %d", test.label, n, test.want))
		}
		fmt.Printf("%s: %d\n", test.label, n)
	}

	q := storage.Query{
		Tenant:     "acme",
		Namespaces: []string{"default"},
		Filters: map[string][]string{
			"details.priority": {"high"},
		},
		SortBy: []string{"title"},
	}
	rows, err := storage.Search[*Ticket](ctx, db, q)
	check(err)
	tickets := storage.Collect(rows, nil)
	titles := make([]string, 0, len(tickets))
	for _, ticket := range tickets {
		titles = append(titles, ticket.Title)
	}
	if !slices.Equal(titles, []string{"A", "C"}) {
		panic(fmt.Sprintf("unexpected titles: %v", titles))
	}
	fmt.Println("Matches:", strings.Join(titles, ", "))

	// Two readers edit the same saved version. Only the first update wins.
	first, err := storage.Fetch[*Ticket](ctx, db, tickets[0].URN())
	check(err)
	stale, err := storage.Fetch[*Ticket](ctx, db, tickets[0].URN())
	check(err)
	first.Title = "First edit"
	first, err = storage.Update(ctx, db, first)
	check(err)
	stale.Title = "Second edit"
	_, err = storage.Update(ctx, db, stale)
	if !errors.Is(err, storage.ErrConflict) {
		panic(fmt.Sprintf("expected conflict, got %v", err))
	}
	saved, err := storage.Fetch[*Ticket](ctx, db, first.URN())
	check(err)
	if saved.Title != "First edit" {
		panic(fmt.Sprintf("wrong persisted title: %s", saved.Title))
	}
	fmt.Println("Stale update rejected; saved:", saved.Title)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

