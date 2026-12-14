package discovery

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/jonaskahn/relo/internal/catalog"
)

func TestExperientialListingPreservesFactsAndSkipsNonChatModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected listing request: %s, auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"reasoner","supports_completions":true,"context_window_tokens":131072,"maximum_output_tokens":32768,
			 "supports_tools":true,"supports_reasoning":true,"supports_image_input":false,"supported_reasoning_efforts":["medium"],
			 "input_cost_per_million_tokens_usd":0.844,"output_cost_per_million_tokens_usd":1.688,
			 "cached_input_cost_per_million_tokens_usd":0.211,"cache_write_cost_per_million_tokens_usd":0.25,
			 "pricing":{"input_nano_usd_per_million_tokens":844000000}},
			{"id":"free","supports_tools":false,"supports_reasoning":false,"supports_image_input":true,
			 "supported_reasoning_efforts":[],"input_cost_per_million_tokens_usd":0,"output_cost_per_million_tokens_usd":0},
			{"id":"unknown","context_window_tokens":0,"maximum_output_tokens":-1},
			{"id":"embedding","supports_completions":false}
		]}`))
	}))
	defer server.Close()
	models, err := New(server.Client()).List(context.Background(), Target{
		Format: catalog.ModelsOpenAI, BaseURL: server.URL + "/v1",
		Auth: catalog.Authorization{Token: "test-key", KeyHeader: catalog.KeyHeaderBearer},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 3 {
		t.Fatalf("models = %d, want 3 conversational entries", len(models))
	}
	model := models[0]
	assertInt(t, "context", model.ContextWindow, 131072)
	assertInt(t, "output limit", model.MaxOutput, 32768)
	assertBool(t, "tools", model.SupportsTools, true)
	assertBool(t, "reasoning", model.SupportsReasoning, true)
	assertBool(t, "vision", model.SupportsVision, false)
	if !reflect.DeepEqual(model.ReasoningEfforts, []string{"medium"}) || model.Prices == nil {
		t.Fatalf("missing reasoning efforts or prices: %+v", model)
	}
	assertInt(t, "input price", model.Prices.Input, 844000)
	assertInt(t, "output price", model.Prices.Output, 1688000)
	assertInt(t, "cache read", model.Prices.CacheRead, 211000)
	assertInt(t, "cache write", model.Prices.CacheWrite, 250000)
	free := models[1]
	assertBool(t, "free tools", free.SupportsTools, false)
	assertBool(t, "free reasoning", free.SupportsReasoning, false)
	assertBool(t, "free vision", free.SupportsVision, true)
	if free.ReasoningEfforts == nil || len(free.ReasoningEfforts) != 0 || free.Prices == nil {
		t.Fatalf("explicit empty efforts or zero prices lost: %+v", free)
	}
	assertInt(t, "free input", free.Prices.Input, 0)
	assertInt(t, "free output", free.Prices.Output, 0)
	unknown := models[2]
	if unknown.ContextWindow != nil || unknown.MaxOutput != nil || unknown.Prices != nil || unknown.SupportsTools != nil || unknown.SupportsReasoning != nil || unknown.SupportsVision != nil || unknown.ReasoningEfforts != nil {
		t.Fatalf("unstated facts must remain unknown: %+v", unknown)
	}
}

func TestOpenAIStandardMetadataWinsOverExperientialAliases(t *testing.T) {
	var entry openAIModelEntry
	err := json.Unmarshal([]byte(`{"id":"mixed","context_window":200000,"context_window_tokens":131072,
		"max_output_tokens":8000,"maximum_output_tokens":32768,
		"input_cost_per_million_tokens_usd":1,"output_cost_per_million_tokens_usd":2,
		"pricing":{"prompt":"0.000003","completion":"0.000004"}}`), &entry)
	if err != nil {
		t.Fatal(err)
	}
	model, found := openAIModel(entry)
	if !found || model.Prices == nil {
		t.Fatal("mixed model missing")
	}
	assertInt(t, "context", model.ContextWindow, 200000)
	assertInt(t, "max output", model.MaxOutput, 8000)
	assertInt(t, "input price", model.Prices.Input, 3000000)
	assertInt(t, "output price", model.Prices.Output, 4000000)
}

func TestPerMillionUSDRejectsInvalidRates(t *testing.T) {
	for _, value := range []float64{-1, math.Inf(1), math.NaN(), math.MaxFloat64} {
		if got := parsePerMillionUSD(new(value)); got != nil {
			t.Errorf("rate %v = %d, want unknown", value, *got)
		}
	}
	if parsePerMillionUSD(nil) != nil {
		t.Fatal("absent rate must remain unknown")
	}
}
