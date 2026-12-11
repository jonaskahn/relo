package service_test

import (
	"context"
	"testing"

	account "github.com/jonaskahn/relo/internal/account"
	appaccount "github.com/jonaskahn/relo/internal/application/account"
	appcatalog "github.com/jonaskahn/relo/internal/application/catalog"
	"github.com/jonaskahn/relo/internal/catalog"
)

// stubCatalogStore is a minimal catalog.Store whose GetProvider reports a
// stored connection; every other method is a no-op stub.
type stubCatalogStore struct {
	provider catalog.ConnectionRecord
}

func (s *stubCatalogStore) ListConnections(context.Context) ([]catalog.ConnectionRecord, error) {
	return nil, nil
}
func (s *stubCatalogStore) GetProvider(context.Context, string) (catalog.ConnectionRecord, error) {
	return s.provider, nil
}
func (s *stubCatalogStore) SaveProvider(context.Context, catalog.ConnectionRecord) error { return nil }
func (s *stubCatalogStore) DeleteProvider(context.Context, string) error                 { return nil }
func (s *stubCatalogStore) GetModel(context.Context, string, string) (catalog.ModelRecord, error) {
	return catalog.ModelRecord{}, nil
}
func (s *stubCatalogStore) SaveModel(context.Context, catalog.ModelRecord) error { return nil }
func (s *stubCatalogStore) DeleteModelRow(context.Context, string, string) error { return nil }
func (s *stubCatalogStore) ListModelFacts(context.Context, string, string) ([]catalog.FactsRecord, error) {
	return nil, nil
}
func (s *stubCatalogStore) SaveModelFacts(context.Context, catalog.FactsRecord) error { return nil }
func (s *stubCatalogStore) DeleteModelFactsLayer(context.Context, string, string, string) error {
	return nil
}
func (s *stubCatalogStore) CommitProbe(context.Context, catalog.ConnectionRecord, account.PoolEntry, []catalog.ModelRecord, []catalog.FactsRecord) error {
	return nil
}
func (s *stubCatalogStore) RecordRefresh(context.Context, string, int64, string) error { return nil }
func (s *stubCatalogStore) RefreshProviderModels(context.Context, string, []catalog.ModelRecord, []catalog.FactsRecord, []string, []string, int64, string) error {
	return nil
}
func (s *stubCatalogStore) SaveModelRequestConfigs(context.Context, string, string, []catalog.ModelRequestConfig) error {
	return nil
}
func (s *stubCatalogStore) ModelRequestConfigs(context.Context, string, string) ([]catalog.ModelRequestConfig, error) {
	return nil, nil
}
func (s *stubCatalogStore) SaveAccountCapabilities(context.Context, string, string, []catalog.AccountFactsRecord) error {
	return nil
}
func (s *stubCatalogStore) SaveModelsDevFacts(context.Context, []catalog.FactsRecord, catalog.ModelsDevStateRecord) error {
	return nil
}
func (s *stubCatalogStore) GetModelsDevState(context.Context) (catalog.ModelsDevStateRecord, bool, error) {
	return catalog.ModelsDevStateRecord{}, false, nil
}

// stubAccounts is an appcatalog.Accounts whose lock is a no-op.
type stubAccounts struct{}

func (stubAccounts) AddAccount(context.Context, appaccount.NewAccount) (appaccount.Account, error) {
	return appaccount.Account{}, nil
}
func (stubAccounts) WithLock(fn func()) { fn() }

// TestPatchProviderWithoutAccounts covers the early return when the catalog
// service was built without an account lifecycle (Accounts is nil).
func TestPatchProviderWithoutAccounts(t *testing.T) {
	svc := appcatalog.New(appcatalog.Options{Store: &stubCatalogStore{}})
	// Accounts is nil, so PatchProvider returns s.patchProvider directly
	// (writes.go:111-112) without taking the WithLock path.
	_, _ = svc.PatchProvider(context.Background(), "p", appcatalog.ProviderPatch{})
}

// TestPatchProviderRejectsUnknownStrategy covers the validation error for an
// unknown pool strategy before any store write is attempted.
func TestPatchProviderRejectsUnknownStrategy(t *testing.T) {
	svc := appcatalog.New(appcatalog.Options{
		Accounts: stubAccounts{},
		Store:    &stubCatalogStore{},
	})
	bogus := "not-a-strategy"
	_, err := svc.PatchProvider(context.Background(), "p", appcatalog.ProviderPatch{PoolStrategy: &bogus})
	if err == nil {
		t.Fatal("PatchProvider accepted an unknown strategy")
	}
}
