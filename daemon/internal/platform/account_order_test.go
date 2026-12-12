package platform

import (
	"context"
	"errors"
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
	if err := sqlite.NewCatalogRepo(db).SaveProvider(ctx, sqlite.ProviderRow{ID: "p", Origin: "custom", Label: "p", Auth: "api_key", PoolStrategy: account.StrategyManualOrder, QuotaSwitchPercent: 80, QuotaSoftLimitAction: "stop"}); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewCredentialStore(db)
	for index, id := range []string{"a", "b"} {
		if err := store.Insert(ctx, account.PoolEntry{ID: id, ProviderID: "p", Kind: "api_key", Status: account.StatusActive, OrderPosition: 2 - index}); err != nil {
			t.Fatal(err)
		}
	}
	pools := account.NewManagerWithOptions(store, nil, account.ManagerOptions{HourlyQuota: func(string) (float64, bool) { return 85, true }})
	if err := pools.LoadFromDB(ctx); err != nil {
		t.Fatal(err)
	}
	models := catalog.New(sqlite.NewCatalogReader(db), nil, formats.New())
	restoreManualOrders(models, pools)
	if err := models.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	restoreManualOrders(models, pools)
	if err := pools.GetPool("p").QuotaRefusal(nil); !errors.Is(err, account.ErrQuotaSoftLimit) {
		t.Fatalf("restored quota policy: %v", err)
	}
	pools.GetPool("p").SetQuotaPolicy(100, "continue")
	got, err := pools.GetPool("p").Select(account.Selection{})
	if err != nil || got.ID != "b" || pools.GetPool("p").StrategyName() != account.StrategyManualOrder {
		t.Fatalf("restored %s, %v", got.ID, err)
	}
}
