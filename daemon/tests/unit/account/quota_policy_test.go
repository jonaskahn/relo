package pool_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jonaskahn/relo/internal/account"
)

func TestHourlySoftLimitBeforeAffinity(t *testing.T) {
	for _, threshold := range []int{60, 75, 80, 90, 95} {
		for _, strategy := range []string{"least-loaded", "manual-order", "round-robin", "random"} {
			t.Run(fmt.Sprintf("%d/%s", threshold, strategy), func(t *testing.T) {
				used := map[string]float64{"a": float64(threshold) - 0.01, "b": 10}
				chosen, _ := account.StrategyNamed(strategy)
				pool := account.NewPoolWithOptions("p", account.Options{Strategy: chosen, HourlyQuota: func(id string) (float64, bool) { v, ok := used[id]; return v, ok }})
				for _, id := range []string{"a", "b"} {
					pool.Add(account.PoolEntry{ID: id, Status: account.StatusActive})
				}
				pool.SetQuotaPolicy(threshold, "stop")
				pool.Pins().Pin("chat", "a")
				pool.MarkServed("a")
				entry, err := pool.Select(account.Selection{ConversationID: "chat", Prefer: "a"})
				if err != nil || entry.ID != "a" {
					t.Fatalf("below threshold: %v %v", entry, err)
				}
				used["a"] = float64(threshold)
				entry, err = pool.Select(account.Selection{ConversationID: "chat", Prefer: "a", Exclude: []string{"b"}})
				if err != nil || entry.ID != "b" {
					t.Fatalf("at threshold: %v %v", entry, err)
				}
				used["b"] = float64(threshold) + 1
				if _, err = pool.Select(account.Selection{}); !errors.Is(err, account.ErrQuotaSoftLimit) {
					t.Fatalf("stop: %v", err)
				}
				pool.SetQuotaPolicy(threshold, "continue")
				if _, err = pool.Select(account.Selection{}); err != nil {
					t.Fatalf("continue: %v", err)
				}
				pool.SetQuotaPolicy(threshold, "stop")
				delete(used, "b")
				entry, err = pool.Select(account.Selection{})
				if err != nil || entry.ID != "b" {
					t.Fatalf("unknown quota: %v %v", entry, err)
				}
				used["b"] = 0
				entry, err = pool.Select(account.Selection{})
				if err != nil || entry.ID != "b" {
					t.Fatalf("reset: %v %v", entry, err)
				}
			})
		}
	}
}

func TestHourlyPolicyDisabledForDefaultAndSingleAccount(t *testing.T) {
	calls := 0
	pool := account.NewPoolWithOptions("p", account.Options{HourlyQuota: func(string) (float64, bool) { calls++; return 100, true }})
	pool.Add(account.PoolEntry{ID: "a", Status: account.StatusActive})
	pool.SetQuotaPolicy(80, "stop")
	if _, err := pool.Select(account.Selection{}); err != nil {
		t.Fatal(err)
	}
	pool.Add(account.PoolEntry{ID: "b", Status: account.StatusActive})
	pool.SetQuotaPolicy(100, "stop")
	if _, err := pool.Select(account.Selection{}); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("disabled policy read quota %d times", calls)
	}
}

func TestHourlyPolicyDoesNotRevivePausedAccount(t *testing.T) {
	pool := account.NewPoolWithOptions("p", account.Options{HourlyQuota: func(id string) (float64, bool) {
		if id == "a" {
			return 90, true
		}
		return 0, true
	}})
	pool.Add(account.PoolEntry{ID: "a", Status: account.StatusActive})
	pool.Add(account.PoolEntry{ID: "b", Status: account.StatusPaused})
	pool.SetQuotaPolicy(80, "stop")
	if _, err := pool.Select(account.Selection{}); !errors.Is(err, account.ErrQuotaSoftLimit) {
		t.Fatal(err)
	}
	pool.SetQuotaPolicy(80, "continue")
	entry, err := pool.Select(account.Selection{})
	if err != nil || entry.ID != "a" {
		t.Fatalf("%v %v", entry, err)
	}
}

func TestHourlyPolicyUsesRequestModelEligibility(t *testing.T) {
	index := account.NewModelIndex(nil)
	index.SetRoster("a", []string{"pro"}, account.ModelSourceListing)
	index.SetRoster("b", []string{"mini"}, account.ModelSourceListing)
	pool := account.NewPoolWithOptions("p", account.Options{Models: index, HourlyQuota: func(id string) (float64, bool) {
		if id == "a" {
			return 85, true
		}
		return 10, true
	}})
	for _, id := range []string{"a", "b"} {
		pool.Add(account.PoolEntry{ID: id, Status: account.StatusActive})
	}
	pool.SetQuotaPolicy(80, "stop")
	if _, err := pool.Select(account.Selection{Models: []string{"pro"}}); !errors.Is(err, account.ErrQuotaSoftLimit) {
		t.Fatalf("unrelated healthy account bypassed policy: %v", err)
	}
	if _, err := pool.Select(account.Selection{Models: []string{"missing"}}); !errors.Is(err, account.ErrNoModelAccount) {
		t.Fatalf("lost model refusal: %v", err)
	}
	pool.Add(account.PoolEntry{ID: "c", Status: account.StatusActive})
	chosen, err := pool.Select(account.Selection{Models: []string{"pro"}})
	if err != nil || chosen.ID != "c" {
		t.Fatalf("third eligible account: %+v %v", chosen, err)
	}
	pool.Remove("c")
	if _, err := pool.Select(account.Selection{Models: []string{"pro"}}); !errors.Is(err, account.ErrQuotaSoftLimit) {
		t.Fatalf("removed account remained eligible: %v", err)
	}
}

func TestHourlyPolicyConcurrentUpdates(t *testing.T) {
	pool := account.NewPoolWithOptions("p", account.Options{HourlyQuota: func(string) (float64, bool) { return 85, true }})
	for _, id := range []string{"a", "b"} {
		pool.Add(account.PoolEntry{ID: id, Status: account.StatusActive})
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for j := 0; j < 100; j++ {
				pool.SetQuotaPolicy(80, "continue")
				_, _ = pool.Select(account.Selection{})
				_ = pool.QuotaRefusal(nil)
			}
		})
	}
	wg.Wait()
}
