package storage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jonaskahn/relo/internal/account"
	"github.com/jonaskahn/relo/internal/adapters/sqlite"
	"github.com/jonaskahn/relo/tests/testkit"
)

func TestStrategiesIncludeManualOrder(t *testing.T) {
	got := sqlite.Strategies()
	found := false
	for _, name := range got {
		if name == account.StrategyManualOrder {
			found = true
		}
	}
	if !found {
		t.Fatalf("strategies = %v, want %s", got, account.StrategyManualOrder)
	}
	if err := sqlite.CheckStrategy(account.StrategyManualOrder); err != nil {
		t.Fatalf("CheckStrategy(%s) = %v", account.StrategyManualOrder, err)
	}
}

func TestAccountOrderIsAtomic(t *testing.T) {
	db := testkit.OpenTestDB(t)
	seedProvider(t, db, "p")
	seedProvider(t, db, "foreign")
	ctx := context.Background()
	store := sqlite.NewCredentialStore(db)
	for _, entry := range []account.PoolEntry{
		{ID: "a", ProviderID: "p", Kind: "api_key", Status: account.StatusActive},
		{ID: "b", ProviderID: "p", Kind: "api_key", Status: account.StatusPaused},
		{ID: "foreign", ProviderID: "foreign", Kind: "api_key", Status: account.StatusActive},
	} {
		if err := store.Insert(ctx, entry); err != nil {
			t.Fatal(err)
		}
	}
	for _, ids := range [][]string{nil, {}, {"a"}, {"a", "a"}, {"a", "unknown"}, {"a", "foreign"}, {"a", "b", "foreign"}} {
		if err := store.SaveAccountOrder(ctx, "p", ids); !errors.Is(err, account.ErrInvalidOrder) {
			t.Fatalf("SaveAccountOrder(%v) = %v", ids, err)
		}
		rows, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.OrderPosition != 0 {
				t.Fatalf("invalid order changed %s", row.ID)
			}
		}
		var strategy string
		if err := db.SQL().QueryRow("SELECT pool_strategy FROM providers WHERE id = 'p'").Scan(&strategy); err != nil {
			t.Fatal(err)
		}
		if strategy != account.StrategyLeastLoaded {
			t.Fatalf("invalid order changed strategy to %s", strategy)
		}
	}
	if err := store.SaveAccountOrder(ctx, "p", []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}
	rows, err := sqlite.NewCredentialStore(db).List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		want := map[string]int{"b": 1, "a": 2, "foreign": 0}[row.ID]
		if row.OrderPosition != want {
			t.Fatalf("%s position = %d, want %d", row.ID, row.OrderPosition, want)
		}
	}
	if err := store.Insert(ctx, account.PoolEntry{ID: "new", ProviderID: "p", Kind: "api_key", Status: account.StatusActive}); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(ctx, "b"); err != nil {
		t.Fatal(err)
	}
	rows, err = store.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	account.SortManualOrder(rows)
	var ordered []string
	for _, row := range rows {
		if row.ProviderID == "p" {
			ordered = append(ordered, row.ID)
		}
	}
	if len(ordered) != 2 || ordered[0] != "a" || ordered[1] != "new" {
		t.Fatalf("order after add/delete = %v", ordered)
	}
}

func TestAccountOrderRollsBackOnStrategyFailure(t *testing.T) {
	db := testkit.OpenTestDB(t)
	seedProvider(t, db, "p")
	store := sqlite.NewCredentialStore(db)
	ctx := context.Background()
	for _, id := range []string{"a", "b"} {
		if err := store.Insert(ctx, account.PoolEntry{ID: id, ProviderID: "p", Kind: "api_key", Status: account.StatusActive}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.SQL().Exec("CREATE TRIGGER refuse_manual_order BEFORE UPDATE OF pool_strategy ON providers BEGIN SELECT RAISE(ABORT, 'forced write failure'); END"); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAccountOrder(ctx, "p", []string{"b", "a"}); err == nil {
		t.Fatal("want failed strategy write")
	}
	rows, err := store.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.OrderPosition != 0 {
			t.Fatalf("rollback left position on %s", row.ID)
		}
	}
}

func TestAccountOrderFailsOnCredentialWrite(t *testing.T) {
	db := testkit.OpenTestDB(t)
	seedProvider(t, db, "p")
	store := sqlite.NewCredentialStore(db)
	ctx := context.Background()
	for _, id := range []string{"a", "b"} {
		if err := store.Insert(ctx, account.PoolEntry{ID: id, ProviderID: "p", Kind: "api_key", Status: account.StatusActive}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.SQL().Exec("CREATE TRIGGER refuse_credential_write BEFORE UPDATE ON credentials BEGIN SELECT RAISE(ABORT, 'forced credential write failure'); END"); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAccountOrder(ctx, "p", []string{"b", "a"}); err == nil {
		t.Fatal("want failed credential write")
	}
	rows, err := store.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.OrderPosition != 0 {
			t.Fatalf("rollback left position on %s", row.ID)
		}
	}
}

func TestAccountOrderSurvivesDatabaseRestart(t *testing.T) {
	logger, _ := testkit.TestLogger(t)
	path := t.TempDir() + "/order.db"
	db, err := sqlite.OpenDB(path, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.Migrate(db); err != nil {
		t.Fatal(err)
	}
	seedProvider(t, db, "p")
	store := sqlite.NewCredentialStore(db)
	ctx := context.Background()
	for _, id := range []string{"z-first", "a-second"} {
		if err := store.Insert(ctx, account.PoolEntry{ID: id, ProviderID: "p", Kind: "api_key", Status: account.StatusActive}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveAccountOrder(ctx, "p", []string{"a-second", "z-first"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sqlite.OpenDB(path, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(db); err != nil {
		t.Fatal(err)
	}
	pools := account.NewManager(sqlite.NewCredentialStore(db), nil)
	if err := pools.LoadFromDB(ctx); err != nil {
		t.Fatal(err)
	}
	provider, err := sqlite.NewCatalogRepo(db).GetProvider(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if err := pools.ApplyStrategy("p", provider.PoolStrategy); err != nil {
		t.Fatal(err)
	}
	got, err := pools.GetPool("p").Select(account.Selection{})
	if err != nil || got.ID != "a-second" {
		t.Fatalf("restart selected %s, %v", got.ID, err)
	}
}

func TestAccountOrderMigrationPreservesExistingState(t *testing.T) {
	logger, _ := testkit.TestLogger(t)
	db, err := sqlite.OpenDB(t.TempDir()+"/upgrade.db", logger)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.SQL().Exec("CREATE TABLE schema_migrations (version INTEGER NOT NULL PRIMARY KEY, applied_at INTEGER NOT NULL, checksum TEXT NOT NULL) STRICT"); err != nil {
		t.Fatal(err)
	}
	migrations, err := sqlite.LoadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.Version < 45 {
			if err := sqlite.ApplyMigration(db, m); err != nil {
				t.Fatal(err)
			}
		}
	}
	execLostThreadSQL(t, db, "INSERT INTO providers (id,template_id,origin,label,auth,api_format,base_url,models_source,models_format,enabled,rank,pool_strategy,created_at,updated_at) VALUES ('p','p','template','P','api_key','openai-chat','https://example.com','listing','openai',1,100,'random',1,1)")
	execLostThreadSQL(t, db, "UPDATE providers SET pool_strategy='random' WHERE id='p'")
	execLostThreadSQL(t, db, "INSERT INTO credentials (id,provider_id,kind,status,created_at,updated_at) VALUES ('a','p','api_key','active',1,1),('b','p','api_key','paused',1,1)")
	execLostThreadSQL(t, db, "INSERT INTO models (provider_id,model_id,updated_at) VALUES ('p','m',1)")
	execLostThreadSQL(t, db, "INSERT INTO credential_rosters (credential_id,source,models_count,observed_at) VALUES ('a','listing',1,1)")
	if err := sqlite.Migrate(db); err != nil {
		t.Fatal(err)
	}
	var percent int
	var action string
	if err := db.SQL().QueryRow("SELECT quota_switch_percent,quota_soft_limit_action FROM providers WHERE id='p'").Scan(&percent, &action); err != nil {
		t.Fatal(err)
	}
	if percent != 100 || action != "continue" {
		t.Fatalf("upgrade quota policy=%d/%s", percent, action)
	}
	var strategy string
	if err := db.SQL().QueryRow("SELECT pool_strategy FROM providers WHERE id='p'").Scan(&strategy); err != nil {
		t.Fatal(err)
	}
	if strategy != "random" {
		t.Fatalf("upgrade changed strategy to %s", strategy)
	}
	for _, table := range []string{"credentials", "models", "credential_rosters"} {
		var count int
		if err := db.SQL().QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		want := 1
		if table == "credentials" {
			want = 2
		}
		if count != want {
			t.Fatalf("%s count=%d want=%d", table, count, want)
		}
	}
	rows, err := sqlite.NewCredentialStore(db).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.OrderPosition != 0 {
			t.Fatal("upgrade assigned an order")
		}
	}
	if err := sqlite.NewCredentialStore(db).SaveAccountOrder(context.Background(), "p", []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}
}
