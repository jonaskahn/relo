package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/account"
	"github.com/jonaskahn/relo/internal/adapters/sqlite"
)

func TestAccountOrderAPI(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := h.pools.AddCredential(ctx, account.PoolEntry{ID: "two", ProviderID: "openai", Kind: "api_key", Status: account.StatusActive}); err != nil {
		t.Fatal(err)
	}
	p := h.pools.GetPool("openai")
	p.Pins().Pin("existing", "one")
	p.MarkServed("one")
	for _, body := range []string{
		`{}`, `{"account_ids":null}`, `{"account_ids":[]}`,
		`{"account_ids":["one"]}`, `{"account_ids":["one","one"]}`,
		`{"account_ids":["one","missing"]}`,
	} {
		response := h.management(http.MethodPut, "/api/v1/connections/openai/account-order", adminToken, strings.NewReader(body))
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "invalid_account_order") {
			t.Fatalf("invalid order %s = %d %s", body, response.Code, response.Body.String())
		}
		if p.StrategyName() != account.StrategyLeastLoaded {
			t.Fatal("invalid order changed live routing")
		}
	}
	response := h.management(http.MethodPut, "/api/v1/connections/openai/account-order", adminToken, strings.NewReader(`{"account_ids":["two","one"]}`))
	if response.Code != http.StatusOK {
		t.Fatalf("save = %d %s", response.Code, response.Body.String())
	}
	var connection struct {
		Strategy string `json:"pool_strategy"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &connection); err != nil {
		t.Fatal(err)
	}
	if connection.Strategy != account.StrategyManualOrder {
		t.Fatalf("saved strategy = %s", connection.Strategy)
	}
	for _, test := range []struct{ conversation, want string }{{"existing", "one"}, {"new", "two"}} {
		got, err := p.Select(account.Selection{ConversationID: test.conversation})
		if err != nil || got.ID != test.want {
			t.Fatalf("%s = %s, %v", test.conversation, got.ID, err)
		}
	}
	response = h.management(http.MethodGet, "/api/v1/accounts?provider=openai", adminToken, nil)
	var listed struct {
		Items []struct {
			ID       string `json:"id"`
			Position *int   `json:"order_position"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 2 || listed.Items[0].ID != "two" || listed.Items[0].Position == nil || *listed.Items[0].Position != 1 {
		t.Fatalf("accounts = %s", response.Body.String())
	}
	response = h.management(http.MethodPatch, "/api/v1/connections/openai", adminToken, strings.NewReader(`{"pool_strategy":"least-loaded"}`))
	if response.Code != http.StatusOK || p.StrategyName() != account.StrategyLeastLoaded {
		t.Fatalf("switch back = %d %s, live=%s", response.Code, response.Body.String(), p.StrategyName())
	}
	rows, err := sqlite.NewCredentialStore(h.db).List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == "two" && row.OrderPosition != 1 {
			t.Fatal("switching strategy lost saved order")
		}
	}
	for _, test := range []struct {
		path, body string
		status     int
	}{
		{"missing", `{"account_ids":["one","two"]}`, 404},
		{"openai", `{"account_ids":["one","two"],"unknown":true}`, 400},
		{"openai", `{"account_ids":["one","two"]} {}`, 400},
	} {
		response = h.management(http.MethodPut, "/api/v1/connections/"+test.path+"/account-order", adminToken, strings.NewReader(test.body))
		if response.Code != test.status {
			t.Fatalf("%s %s = %d %s", test.path, test.body, response.Code, response.Body.String())
		}
	}
}
