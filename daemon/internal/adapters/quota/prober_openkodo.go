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
	samples, err := openKodoSamples(body)
	if err != nil {
		return nil, err
	}
	return requireBalance(credential.ID, samples)
}

// openKodoUsage is the part of the usage body Relo reads; an absent
// percentage stays nil so it is skipped rather than read as zero.
type openKodoUsage struct {
	FiveHour  *float64 `json:"window_5h_used_pct"`
	SevenDay  *float64 `json:"window_7d_used_pct"`
	Plan      *float64 `json:"plan_used_pct"`
	ResetFive string   `json:"resets_5h_at"`
	ResetWeek string   `json:"resets_7d_at"`
	PeriodEnd string   `json:"period_end"`
}

// openKodoSamples reads the percent windows the usage body reports.
func openKodoSamples(body []byte) ([]activity.WindowSample, error) {
	var usage openKodoUsage
	if err := decodeBalance(body, &usage); err != nil {
		return nil, err
	}
	var samples []activity.WindowSample
	add := func(percent *float64, window, resetAt string, seconds int64) {
		if percent == nil {
			return
		}
		samples = append(samples, activity.WindowSample{
			Window: window, UsedPercent: clampPercent(*percent),
			ResetAt: probeReset(resetAt), Seconds: seconds,
		})
	}
	add(usage.FiveHour, activity.WindowFiveHours, usage.ResetFive, 5*60*60)
	add(usage.SevenDay, activity.WindowSevenDays, usage.ResetWeek, weeklySeconds)
	add(usage.Plan, activity.WindowThirtyDays, usage.PeriodEnd, monthlySeconds)
	return samples, nil
}
