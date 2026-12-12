package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/account"
	"github.com/jonaskahn/relo/internal/adapters/sqlite"
	"github.com/jonaskahn/relo/internal/adapters/upstream"
	"github.com/jonaskahn/relo/internal/catalog"
	"github.com/jonaskahn/relo/internal/platform"
	"github.com/jonaskahn/relo/internal/routing"
	"github.com/jonaskahn/relo/internal/server"
	"github.com/jonaskahn/relo/tests/testkit"
)

func TestConnectionQuotaPolicyAPI(t *testing.T) {
	h := newHarness(t)
	repo := sqlite.NewCatalogRepo(h.db)
	if err := repo.SaveProvider(context.Background(), sqlite.ProviderRow{ID: "quota", Origin: "custom", Label: "Quota", Auth: "api_key", APIFormat: "openai-chat", BaseURL: h.upstream.URL(), ModelsFormat: "openai", Enabled: true, Rank: 100}); err != nil {
		t.Fatal(err)
	}
	if err := h.catalog.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	read := func(percent int, action string) {
		t.Helper()
		response := h.management(http.MethodGet, "/api/v1/connections/quota", adminToken, nil)
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if response.Code != 200 || body["quota_switch_percent"] != float64(percent) || body["quota_soft_limit_action"] != action {
			t.Fatalf("read: %d %s", response.Code, response.Body)
		}
	}
	read(100, "continue")
	for _, body := range []string{
		"{\"quota_switch_percent\":null}", "{\"quota_switch_percent\":81}", "{\"quota_switch_percent\":80.5}", "{\"quota_switch_percent\":\"80\"}", "{\"quota_soft_limit_action\":null}", "{\"quota_soft_limit_action\":\"pause\"}", "{\"quota_soft_limit_action\":true}", "{\"quota_switch_percent\":80,\"quota_soft_limit_action\":\"wrong\"}",
	} {
		response := h.management(http.MethodPatch, "/api/v1/connections/quota", adminToken, strings.NewReader(body))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", body, response.Code, response.Body)
		}
		read(100, "continue")
	}
	for _, body := range []string{"{\"quota_switch_percent\":80,\"quota_soft_limit_action\":\"stop\"}", "{\"label\":\"Renamed\"}"} {
		response := h.management(http.MethodPatch, "/api/v1/connections/quota", adminToken, strings.NewReader(body))
		if response.Code != 200 {
			t.Fatalf("patch: %d %s", response.Code, response.Body)
		}
		read(80, "stop")
	}
	stored, err := repo.GetProvider(context.Background(), "quota")
	if err != nil || stored.QuotaSwitchPercent != 80 || stored.QuotaSoftLimitAction != "stop" {
		t.Fatalf("stored: %+v %v", stored, err)
	}
}

func TestHourlyQuotaStopAndContinueInference(t *testing.T) {
	for _, action := range []string{"stop", "continue"} {
		t.Run(action, func(t *testing.T) {
			h := newHarness(t)
			entries := []account.PoolEntry{defaultEntry(), {ID: "two", ProviderID: "openai", Status: account.StatusActive, Kind: "api_key", SecretRef: credentialRef}}
			h.server = h.newServerWithOptions(h.cfg, entries, func(options *server.Options) {
				pools := account.NewManagerWithOptions(sqlite.NewCredentialStore(h.db), testkit.SecretStore(h.secrets), account.ManagerOptions{HourlyQuota: func(string) (float64, bool) { return 85, true }})
				if err := pools.LoadFromDB(context.Background()); err != nil {
					t.Fatal(err)
				}
				pools.GetPool("openai").SetQuotaPolicy(80, action)
				options.Pools = pools
				options.Relay = platform.NewRelay(h.newCredentials(pools), upstream.NewExecutor(&http.Client{}, nil, h.logger))
				h.pools = pools
			})
			body := "{\"stream\":true,\"model\":\"openai/gpt-4o\",\"messages\":[{\"role\":\"user\",\"content\":\"hello\"}]}"
			response := h.dataPlane(http.MethodPost, "/v1/chat/completions", dataPlaneToken, strings.NewReader(body))
			if action == "stop" {
				if response.Code != 429 || !strings.Contains(response.Body.String(), "quota_soft_limit_reached") {
					t.Fatalf("stop: %d %s", response.Code, response.Body)
				}
				if response.Header().Get("Retry-After") != "" || h.upstream.requestCount() != 0 {
					t.Fatal("policy contacted upstream or invented a retry wait")
				}
				if !h.pools.ModelCooldownUntil("openai", "gpt-4o").IsZero() {
					t.Fatal("policy created model cooldown")
				}
			} else if response.Code != 200 || h.upstream.requestCount() != 1 {
				t.Fatalf("continue: %d %s", response.Code, response.Body)
			}
		})
	}
}

func TestHourlyQuotaStopFallsBackWithoutCoolingRoute(t *testing.T) {
	h := newHarness(t)
	repo := sqlite.NewCatalogRepo(h.db)
	if err := repo.SaveProvider(context.Background(), sqlite.ProviderRow{ID: "backup", Origin: "custom", Label: "Backup", Auth: "none", APIFormat: "openai-chat", BaseURL: h.upstream.URL(), ModelsFormat: "none", Enabled: true, Rank: 100}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveModel(context.Background(), sqlite.ModelRow{ProviderID: "backup", ModelID: "gpt-4o", APIFormat: "openai-chat", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	h.server = h.newServerWithOptions(h.cfg, []account.PoolEntry{defaultEntry(), {ID: "two", ProviderID: "openai", Status: account.StatusActive, Kind: "api_key", SecretRef: credentialRef}}, func(options *server.Options) {
		pools := account.NewManagerWithOptions(sqlite.NewCredentialStore(h.db), testkit.SecretStore(h.secrets), account.ManagerOptions{HourlyQuota: func(string) (float64, bool) { return 85, true }})
		if err := pools.LoadFromDB(context.Background()); err != nil {
			t.Fatal(err)
		}
		pools.GetPool("openai").SetQuotaPolicy(80, "stop")
		options.Pools = pools
		options.Relay = platform.NewRelay(h.newCredentials(pools), upstream.NewExecutor(&http.Client{}, nil, h.logger))
	})
	if err := repo.SaveRoute(context.Background(), catalog.RouteRecord{ID: "quota-route", Label: "Quota route", Strategy: "priority", Enabled: true, Listed: true, Members: []catalog.RouteMemberRecord{{ProviderID: "openai", ModelID: "gpt-4o", Enabled: true, Weight: 1}, {Position: 1, ProviderID: "backup", ModelID: "gpt-4o", Enabled: true, Weight: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := h.catalog.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := "{\"stream\":true,\"model\":\"quota-route\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}"
	for i := 0; i < 2; i++ {
		response := h.dataPlane(http.MethodPost, "/v1/chat/completions", dataPlaneToken, strings.NewReader(body))
		if response.Code != 200 {
			t.Fatalf("fallback %d: %d %s", i, response.Code, response.Body)
		}
	}
	if h.upstream.requestCount() != 2 {
		t.Fatalf("upstream calls=%d", h.upstream.requestCount())
	}
}

func TestHourlyQuotaPreviewShowsSkippedConnection(t *testing.T) {
	h := newHarness(t)
	pools := account.NewManagerWithOptions(sqlite.NewCredentialStore(h.db), testkit.SecretStore(h.secrets), account.ManagerOptions{HourlyQuota: func(string) (float64, bool) { return 85, true }})
	pool := pools.GetPool("openai")
	pool.Add(defaultEntry())
	pool.Add(account.PoolEntry{ID: "two", ProviderID: "openai", Status: account.StatusActive})
	pool.SetQuotaPolicy(80, "stop")
	router := routing.New(routing.Options{Catalog: h.catalog, Pools: pools})
	before, err := router.Plan(context.Background(), routing.Request{Model: "openai/gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		plan, err := router.Preview(context.Background(), routing.Request{Model: "openai/gpt-4o"})
		if err != nil || len(plan.Candidates) != 0 || len(plan.Skipped) != 1 || !strings.Contains(plan.Skipped[0].Reason, "80%") {
			t.Fatalf("preview %+v %v", plan, err)
		}
	}
	after, err := router.Plan(context.Background(), routing.Request{Model: "openai/gpt-4o"})
	if err != nil || len(before.Candidates) != len(after.Candidates) {
		t.Fatal("preview changed routing state")
	}
}
