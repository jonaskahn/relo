// OpenKodo quota prober: the plugin usage endpoint.
package quota

import (
	"context"

	"github.com/jonaskahn/relo/internal/activity"
)

const openKodoUsageEndpoint = "https://openkodo.ai/api/plugin/usage"

// OpenKodoProber reads the quota windows an OpenKodo API key reports.
type OpenKodoProber struct{ balanceHTTP }

// NewOpenKodoProber returns an OpenKodo API-key quota prober.
func NewOpenKodoProber(options ProberOptions) *OpenKodoProber {
	return &OpenKodoProber{newBalanceHTTP(options)}
}

// Probe returns the 5h, 7d and monthly percent windows OpenKodo reports.
func (p *OpenKodoProber) Probe(ctx context.Context, credential activity.Credential) ([]activity.WindowSample, error) {
	if credential.AccessToken == "" {
		return nil, activity.ErrNoCredential
	}
	endpoint := openKodoUsageEndpoint
	if p.endpoint != "" {
		endpoint = p.endpoint
	}
	body, err := p.get(ctx, endpoint, credential)
	if err != nil {
		return nil, err
	}
	var payload struct {
		FiveHour  *float64 `json:"window_5h_used_pct"`
		SevenDay  *float64 `json:"window_7d_used_pct"`
		Plan      *float64 `json:"plan_used_pct"`
		ResetFive string   `json:"resets_5h_at"`
		ResetWeek string   `json:"resets_7d_at"`
		PeriodEnd string   `json:"period_end"`
	}
	if err := decodeBalance(body, &payload); err != nil {
		return nil, err
	}
	windows := []struct {
		percent *float64
		window  string
		resetAt string
		seconds int64
	}{
		{payload.FiveHour, activity.WindowFiveHours, payload.ResetFive, 5 * 60 * 60},
		{payload.SevenDay, activity.WindowSevenDays, payload.ResetWeek, weeklySeconds},
		{payload.Plan, activity.WindowThirtyDays, payload.PeriodEnd, monthlySeconds},
	}
	samples := make([]activity.WindowSample, 0, len(windows))
	for _, entry := range windows {
		if entry.percent == nil {
			continue
		}
		samples = append(samples, activity.WindowSample{
			Window:      entry.window,
			UsedPercent: clampPercent(*entry.percent),
			ResetAt:     probeReset(entry.resetAt),
			Seconds:     entry.seconds,
		})
	}
	return requireBalance(credential.ID, samples)
}
