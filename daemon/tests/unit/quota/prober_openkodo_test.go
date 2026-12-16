package quota_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jonaskahn/relo/internal/activity"
	"github.com/jonaskahn/relo/internal/adapters/quota"
)

func TestOpenKodoProber(t *testing.T) {
	server := balanceServer(t, map[string]string{"/probe": `{
		"window_5h_used_pct": 94.4,
		"window_7d_used_pct": 48.3,
		"plan_used_pct": 19.3,
		"resets_5h_at": "2026-11-30T16:11:44Z",
		"resets_7d_at": "2026-12-07T10:02:22Z",
		"period_end": "2026-12-30T10:02:22Z"
	}`}, http.StatusOK)
	prober := quota.NewOpenKodoProber(quota.ProberOptions{Endpoint: server.URL + "/probe"})
	samples, err := prober.Probe(context.Background(), activity.Credential{ID: "key-1", AccessToken: "secret"})
	if err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	want := []struct {
		window  string
		used    float64
		resetAt string
		seconds int64
	}{
		{activity.WindowFiveHours, 94.4, "2026-11-30T16:11:44Z", 5 * 60 * 60},
		{activity.WindowSevenDays, 48.3, "2026-12-07T10:02:22Z", 7 * 24 * 60 * 60},
		{activity.WindowThirtyDays, 19.3, "2026-12-30T10:02:22Z", 30 * 24 * 60 * 60},
	}
	if len(samples) != len(want) {
		t.Fatalf("samples = %+v, want %d", samples, len(want))
	}
	for i, w := range want {
		parsed, err := time.Parse(time.RFC3339, w.resetAt)
		if err != nil {
			t.Fatalf("bad want reset time: %v", err)
		}
		s := samples[i]
		if s.Window != w.window || s.UsedPercent != w.used || s.ResetAt != parsed.Unix() || s.Seconds != w.seconds {
			t.Fatalf("sample %d = %+v, want %+v", i, s, w)
		}
		if s.Amount != nil || s.Currency != "" {
			t.Fatalf("sample %d = %+v, want no money fields", i, s)
		}
	}
}

func TestOpenKodoProberPartialResponse(t *testing.T) {
	server := balanceServer(t, map[string]string{"/probe": `{"window_5h_used_pct": 10, "plan_used_pct": 20,
		"resets_5h_at": "2026-11-30T16:11:44Z", "period_end": "2026-12-30T10:02:22Z"}`}, http.StatusOK)
	prober := quota.NewOpenKodoProber(quota.ProberOptions{Endpoint: server.URL + "/probe"})
	samples, err := prober.Probe(context.Background(), activity.Credential{ID: "key-1", AccessToken: "secret"})
	if err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if len(samples) != 2 || samples[0].Window != activity.WindowFiveHours || samples[1].Window != activity.WindowThirtyDays {
		t.Fatalf("samples = %+v, want 5h and 30d", samples)
	}
}

func TestOpenKodoProberClampsPercent(t *testing.T) {
	server := balanceServer(t, map[string]string{"/probe": `{"window_5h_used_pct": 150}`}, http.StatusOK)
	prober := quota.NewOpenKodoProber(quota.ProberOptions{Endpoint: server.URL + "/probe"})
	samples, err := prober.Probe(context.Background(), activity.Credential{ID: "key-1", AccessToken: "secret"})
	if err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if len(samples) != 1 || samples[0].UsedPercent != 100 {
		t.Fatalf("samples = %+v, want one sample clamped to 100", samples)
	}
}

func TestOpenKodoProberRejectsAndValidates(t *testing.T) {
	t.Run("401 is rejected", func(t *testing.T) {
		server := balanceServer(t, map[string]string{"/probe": `{}`}, http.StatusUnauthorized)
		prober := quota.NewOpenKodoProber(quota.ProberOptions{Endpoint: server.URL + "/probe"})
		_, err := prober.Probe(context.Background(), activity.Credential{ID: "key-1", AccessToken: "bad"})
		if !errors.Is(err, activity.ErrProbeRejected) {
			t.Fatalf("Probe() error = %v, want ErrProbeRejected", err)
		}
	})
	t.Run("empty object is an invalid response", func(t *testing.T) {
		server := balanceServer(t, map[string]string{"/probe": `{}`}, http.StatusOK)
		prober := quota.NewOpenKodoProber(quota.ProberOptions{Endpoint: server.URL + "/probe"})
		_, err := prober.Probe(context.Background(), activity.Credential{ID: "key-1", AccessToken: "secret"})
		if !errors.Is(err, activity.ErrProbeResponse) {
			t.Fatalf("Probe() error = %v, want ErrProbeResponse", err)
		}
	})
	t.Run("empty token needs no request", func(t *testing.T) {
		prober := quota.NewOpenKodoProber(quota.ProberOptions{})
		_, err := prober.Probe(context.Background(), activity.Credential{ID: "key-1"})
		if !errors.Is(err, activity.ErrNoCredential) {
			t.Fatalf("Probe() error = %v, want ErrNoCredential", err)
		}
	})
}
