package pool_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jonaskahn/relo/internal/account"
)

func TestManualOrderStrategy(t *testing.T) {
	strategy, err := account.StrategyNamed(account.StrategyManualOrder)
	if err != nil || account.StrategyName(strategy) != account.StrategyManualOrder {
		t.Fatalf("manual strategy = %v, %v", strategy, err)
	}
	if _, err := strategy.Select(nil, account.Selection{}); !errors.Is(err, account.ErrNoCredentials) {
		t.Fatalf("empty selection = %v", err)
	}
	tests := []struct {
		name    string
		entries []account.PoolEntry
		want    string
	}{
		{"saved positions beat priority", []account.PoolEntry{{ID: "a", OrderPosition: 2, Priority: 100}, {ID: "b", OrderPosition: 1, Priority: -100}}, "b"},
		{"saved accounts precede new accounts", []account.PoolEntry{{ID: "new", InsertionOrder: 1}, {ID: "saved", OrderPosition: 1, InsertionOrder: 2}}, "saved"},
		{"unsaved candidate after saved loses", []account.PoolEntry{{ID: "saved", OrderPosition: 1, InsertionOrder: 1}, {ID: "new", InsertionOrder: 2}}, "saved"},
		{"insertion breaks unset positions", []account.PoolEntry{{ID: "a", InsertionOrder: 2}, {ID: "z", InsertionOrder: 1}}, "z"},
		{"equal positions keep candidate order", []account.PoolEntry{{ID: "first"}, {ID: "second"}}, "first"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for range 3 {
				got, err := strategy.Select(test.entries, account.Selection{})
				if err != nil || got.ID != test.want {
					t.Fatalf("selected %s, %v; want %s", got.ID, err, test.want)
				}
			}
		})
	}
}

func TestSortManualOrder(t *testing.T) {
	entries := []account.PoolEntry{
		{ID: "b", ProviderID: "p", OrderPosition: 2, InsertionOrder: 1},
		{ID: "a", ProviderID: "q", OrderPosition: 1, InsertionOrder: 2},
		{ID: "c", ProviderID: "p", OrderPosition: 1, InsertionOrder: 3},
		{ID: "d", ProviderID: "q", InsertionOrder: 4},
	}
	account.SortManualOrder(entries)
	want := []string{"c", "b", "a", "d"} // provider p: c(pos1) then b(pos2); provider q: a(pos1) then d(insertion)
	for index, e := range entries {
		if e.ID != want[index] {
			t.Fatalf("sorted[%d] = %s, want %s; full = %v", index, e.ID, want[index], entries)
		}
	}
}

func TestManualOrderKeepsPinsButNotConnectionStickiness(t *testing.T) {
	p := account.NewPool("p")
	p.Add(account.PoolEntry{ID: "a", Status: account.StatusActive})
	p.Add(account.PoolEntry{ID: "b", Status: account.StatusActive})
	p.Pins().Pin("existing", "a")
	p.MarkServed("a")
	p.ApplyManualOrder([]string{"b", "a"})
	check := func(selection account.Selection, want string) {
		t.Helper()
		got, err := p.Select(selection)
		if err != nil || got.ID != want {
			t.Fatalf("Select(%+v) = %s, %v; want %s", selection, got.ID, err, want)
		}
	}
	check(account.Selection{ConversationID: "existing"}, "a")
	check(account.Selection{ConversationID: "new"}, "b")
	check(account.Selection{Prefer: "a"}, "a")
	check(account.Selection{Exclude: []string{"b"}}, "a")
	p.MarkServed("a")
	check(account.Selection{}, "b")
	if err := p.Pause("b"); err != nil {
		t.Fatal(err)
	}
	check(account.Selection{}, "a")
	if err := p.Resume("b"); err != nil {
		t.Fatal(err)
	}
	check(account.Selection{}, "b")
	p.RecordFailure("b", 429, time.Minute)
	check(account.Selection{}, "a")
	p.RecordSuccess("b")
	check(account.Selection{}, "b")
}

func TestManualOrderSkipsAccountsWithoutTheRequestedModel(t *testing.T) {
	index := account.NewModelIndex(nil)
	index.SetRoster("first", []string{"basic"}, "listing")
	index.SetRoster("second", []string{"pro"}, "listing")
	p := account.NewPoolWithOptions("p", account.Options{Models: index, Strategy: &account.ManualOrderStrategy{}})
	p.Add(account.PoolEntry{ID: "first", Status: account.StatusActive, OrderPosition: 1})
	p.Add(account.PoolEntry{ID: "second", Status: account.StatusActive, OrderPosition: 2})
	got, err := p.Select(account.Selection{Models: []string{"pro"}})
	if err != nil || got.ID != "second" {
		t.Fatalf("model selection = %s, %v", got.ID, err)
	}
	got, err = p.Select(account.Selection{Models: []string{"basic"}})
	if err != nil || got.ID != "first" {
		t.Fatalf("fallback changed order: %s, %v", got.ID, err)
	}
}
