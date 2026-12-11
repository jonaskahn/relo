package service_test

import (
	"context"
	"errors"
	"testing"

	appaccount "github.com/jonaskahn/relo/internal/application/account"
)

// stubOrderStore is an OrderStore that records the ids it is asked to save.
type stubOrderStore struct {
	saved []string
	err   error
}

func (s *stubOrderStore) SaveAccountOrder(ctx context.Context, providerID string, ids []string) error {
	s.saved = ids
	return s.err
}

// TestReorderAccountsRequiresOrderStore covers the refusal when the service
// was built without account-order persistence (Orders is nil).
func TestReorderAccountsRequiresOrderStore(t *testing.T) {
	service := appaccount.New(appaccount.Options{})
	err := service.ReorderAccounts(context.Background(), "p", []string{"a"})
	if !errors.Is(err, appaccount.ErrOrderUnavailable) {
		t.Fatalf("ReorderAccounts = %v, want ErrOrderUnavailable", err)
	}
}

// TestReorderAccountsWithoutCatalog covers the happy path through
// SaveAccountOrder when there is no catalog to reload.
func TestReorderAccountsWithoutCatalog(t *testing.T) {
	store := &stubOrderStore{}
	service := appaccount.New(appaccount.Options{Orders: store})
	if err := service.ReorderAccounts(context.Background(), "p", []string{"a", "b"}); err != nil {
		t.Fatalf("ReorderAccounts = %v, want nil", err)
	}
	if len(store.saved) != 2 || store.saved[0] != "a" || store.saved[1] != "b" {
		t.Fatalf("saved = %v, want [a b]", store.saved)
	}
}
