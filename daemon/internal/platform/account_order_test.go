package platform

import (
	"context"
	"testing"

	"github.com/jonaskahn/relo/internal/account"
	"github.com/jonaskahn/relo/internal/adapters/sqlite"
	"github.com/jonaskahn/relo/internal/adapters/wire/formats"
	"github.com/jonaskahn/relo/internal/catalog"
	"github.com/jonaskahn/relo/tests/testkit"
)

func TestRestoreManualOrderFromStoredConnection(t *testing.T) {
	db := testkit.OpenTestDB(t)
	ctx := context.Background()
	if err := sqlite.NewCatalogRepo(db).SaveProvider(ctx, sqlite.ProviderRow{ID: "p", Origin: "custom", Label: "p", Auth: "api_key", PoolStrategy: account.StrategyManualOrder}); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewCredentialStore(db)
	for index, id := range []string{"a", "b"} {
		if err := store.Insert(ctx, account.PoolEntry{ID: id, ProviderID: "p", Kind: "api_key", Status: account.StatusActive, OrderPosition: 2 - index}); err != nil {
			t.Fatal(err)
		}
	}
	pools := account.NewManager(store, nil)
	if err := pools.LoadFromDB(ctx); err != nil {
		t.Fatal(err)
	}
	models := catalog.New(sqlite.NewCatalogReader(db), nil, formats.New())
	restoreManualOrders(models, pools)
	if err := models.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	restoreManualOrders(models, pools)
	got, err := pools.GetPool("p").Select(account.Selection{})
	if err != nil || got.ID != "b" || pools.GetPool("p").StrategyName() != account.StrategyManualOrder {
		t.Fatalf("restored %s, %v", got.ID, err)
	}
}
