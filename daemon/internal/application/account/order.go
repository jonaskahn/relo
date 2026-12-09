// Account ordering coordinates stored positions and live routing without moving conversations.
package account

import (
	"context"
	"errors"
)

// ErrOrderUnavailable reports a service built without account-order persistence.
var ErrOrderUnavailable = errors.New("account ordering is unavailable")

// OrderStore atomically saves the complete live account order and selects manual routing.
// It rejects stale, duplicate, and foreign account IDs without changing any rows.
type OrderStore interface {
	SaveAccountOrder(ctx context.Context, providerID string, ids []string) error
}

// ReorderAccounts applies manual routing to new conversations, preserving existing pins.
func (s *Service) ReorderAccounts(ctx context.Context, providerID string, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orders == nil {
		return ErrOrderUnavailable
	}
	if err := s.orders.SaveAccountOrder(ctx, providerID, ids); err != nil {
		return err
	}
	if s.pools != nil {
		s.pools.GetPool(providerID).ApplyManualOrder(ids)
	}
	if s.catalog != nil {
		return s.catalog.Reload(ctx)
	}
	return nil
}
