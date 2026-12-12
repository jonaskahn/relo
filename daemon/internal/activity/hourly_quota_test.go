package activity

import (
	"context"
	"errors"
	"testing"
)

func TestHourlyAllowance(t *testing.T) {
	money := 2.0
	for _, tt := range []struct {
		name     string
		snapshot Snapshot
		want     bool
	}{
		{"one hour", Snapshot{Seconds: 3600}, true},
		{"three hours", Snapshot{Seconds: 10800}, true},
		{"legacy five hours", Snapshot{Window: WindowFiveHours}, true},
		{"day", Snapshot{Seconds: 86400}, false},
		{"week", Snapshot{Seconds: 604800}, false},
		{"unknown", Snapshot{Window: "monthly"}, false},
		{"pool", Snapshot{Seconds: 3600, Pool: true}, false},
		{"money", Snapshot{Seconds: 3600, Amount: &money}, false},
		{"currency", Snapshot{Seconds: 3600, Currency: "USD"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.snapshot.HourlyAllowance(); got != tt.want {
				t.Fatalf("got %v want %v", got, tt.want)
			}
		})
	}
}

type hourlyRepo struct {
	windows []Snapshot
	err     error
}

func (r *hourlyRepo) UpsertSnapshots(context.Context, []Snapshot) error { return nil }
func (r *hourlyRepo) ListSnapshots(context.Context, string) ([]Snapshot, error) {
	return r.windows, r.err
}
func (r *hourlyRepo) AppendHistory(context.Context, []Snapshot) error  { return nil }
func (r *hourlyRepo) TrimHistory(context.Context, HistoryBounds) error { return nil }

func TestHourlyUsageReadsLiveGoverningWindows(t *testing.T) {
	repo := &hourlyRepo{windows: []Snapshot{
		{Seconds: 3600, UsedPercent: 60}, {Window: WindowFiveHours, UsedPercent: 80},
		{Seconds: 604800, UsedPercent: 99}, {Seconds: 3600, UsedPercent: 100, Pool: true},
		{Seconds: 3600, UsedPercent: 100, ResetAt: 1},
	}}
	cache := NewCache(repo, CacheOptions{})
	used, known := cache.HourlyUsage(context.Background(), "a")
	if !known || used != 80 {
		t.Fatalf("usage=%v,%v", used, known)
	}
	repo.windows = nil
	if _, known = cache.HourlyUsage(context.Background(), "a"); known {
		t.Fatal("missing quota should be unknown")
	}
	repo.err = errors.New("read failed")
	if _, known = cache.HourlyUsage(context.Background(), "a"); known {
		t.Fatal("failed read should be unknown")
	}
}
