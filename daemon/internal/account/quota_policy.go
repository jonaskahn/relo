// Hourly quota policy filters accounts before affinity or strategy selection.
package account

import (
	"errors"
	"fmt"
)

// ErrQuotaSoftLimit reports a connection held by its hourly quota policy.
var ErrQuotaSoftLimit = errors.New("hourly quota soft limit reached")

// QuotaSoftLimitError identifies the connection and operator-selected threshold.
type QuotaSoftLimitError struct {
	ProviderID string
	Percent    int
}

// Error describes the policy without exposing account identities.
func (e *QuotaSoftLimitError) Error() string {
	return fmt.Sprintf("%s: every eligible account reached the %d%% hourly quota soft limit", e.ProviderID, e.Percent)
}

// Unwrap lets callers distinguish a policy refusal from upstream failure.
func (e *QuotaSoftLimitError) Unwrap() error { return ErrQuotaSoftLimit }

// ValidQuotaSwitchPercent reports whether a threshold is one of the operator presets.
func ValidQuotaSwitchPercent(percent int) bool {
	switch percent {
	case 60, 75, 80, 90, 95, 100:
		return true
	}
	return false
}

// SetQuotaPolicy applies a saved choice without resetting pool health or affinity.
func (p *Pool) SetQuotaPolicy(percent int, action string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.quotaPercent, p.quotaAction = percent, action
}

func (p *Pool) quotaCandidates(entries []PoolEntry) ([]PoolEntry, error) {
	p.mu.RLock()
	percent, action, lookup, count := p.quotaPercent, p.quotaAction, p.hourlyQuota, len(p.entries)
	p.mu.RUnlock()
	if percent == 0 || percent >= 100 || count < 2 || lookup == nil || len(entries) == 0 {
		return entries, nil
	}
	// Observations can lag concurrent requests; a guaranteed cap would need quota reservation.
	kept := make([]PoolEntry, 0, len(entries))
	for _, entry := range entries {
		used, known := lookup(entry.ID)
		if !known || used < float64(percent) {
			kept = append(kept, entry)
		}
	}
	if len(kept) > 0 {
		return kept, nil
	}
	if action != "stop" {
		return entries, nil
	}
	return nil, &QuotaSoftLimitError{ProviderID: p.providerID, Percent: percent}
}

// QuotaRefusal reports a policy-only refusal without acquiring accounts or touching pins.
func (p *Pool) QuotaRefusal(models []string) error {
	_, err := p.quotaCandidates(p.servable(p.ready(), models))
	return err
}

func (p *Pool) quotaPolicyActive() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.quotaPercent > 0 && p.quotaPercent < 100 && len(p.entries) >= 2 && p.hourlyQuota != nil
}

func (p *Pool) selectQuota(remaining []PoolEntry, ctx Selection) (PoolEntry, error) {
	for len(remaining) > 0 {
		candidates, err := p.quotaCandidates(remaining)
		if err != nil {
			return PoolEntry{}, err
		}
		preferred, found := preferredEntry(candidates, ctx.Prefer)
		if found {
			if p.Breaker(preferred.ID).IsAvailable() {
				return preferred, nil
			}
			remaining = withoutID(remaining, preferred.ID)
			continue
		}
		chosen, pin, err := p.choose(p.withRetryFallback(candidates, ctx.Exclude), ctx)
		if err != nil {
			return PoolEntry{}, err
		}
		if !p.Breaker(chosen.ID).IsAvailable() {
			remaining = withoutID(remaining, chosen.ID)
			continue
		}
		if pin {
			p.pins.Pin(ctx.ConversationID, chosen.ID)
		}
		return chosen, nil
	}
	return PoolEntry{}, ErrNoCredentials
}
