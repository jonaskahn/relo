package discovery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/jonaskahn/relo/internal/catalog"
)

const openKodoRoster = `{"object":"list","data":[
  {"id":"reasoner","context_length":1048576,"max_output_tokens":524288,
   "architecture":{"input_modalities":["text","image"]},
   "reasoning":{"supported":true,"efforts":["low","high"]},
   "reasoning_efforts":["low","high"],
   "supported_parameters":["stream","tools","reasoning","reasoning_effort"]},
  {"id":"plain","context_length":131072,
   "architecture":{"input_modalities":["text"]},
   "supported_parameters":["stream","temperature"]},
  {"id":"bare","top_provider":{"max_completion_tokens":4096},"reasoning":true},
  {"id":"explicit","supports_reasoning":false,"supported_reasoning_efforts":["medium"],
   "reasoning":{"supported":true,"efforts":["low"]},
   "supported_parameters":["tools"]}
]}`

func TestOpenKodoListingReadsStatedCapabilities(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected listing request: %s, auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openKodoRoster))
	}))
	defer server.Close()
	models, err := New(server.Client()).List(context.Background(), Target{
		Format: catalog.ModelsOpenAI, BaseURL: server.URL + "/v1",
		Auth: catalog.Authorization{Token: "test-key", KeyHeader: catalog.KeyHeaderBearer},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 4 {
		t.Fatalf("models = %d, want 4", len(models))
	}

	reasoner := models[0]
	assertInt(t, "reasoner context", reasoner.ContextWindow, 1048576)
	assertInt(t, "reasoner output", reasoner.MaxOutput, 524288)
	assertBool(t, "reasoner vision", reasoner.SupportsVision, true)
	assertBool(t, "reasoner tools", reasoner.SupportsTools, true)
	assertBool(t, "reasoner reasoning", reasoner.SupportsReasoning, true)
	if !reflect.DeepEqual(reasoner.ReasoningEfforts, []string{"low", "high"}) {
		t.Errorf("reasoner efforts = %v", reasoner.ReasoningEfforts)
	}

	plain := models[1]
	assertInt(t, "plain context", plain.ContextWindow, 131072)
	assertBool(t, "plain vision", plain.SupportsVision, false)
	assertBool(t, "plain tools", plain.SupportsTools, false)
	if plain.SupportsReasoning != nil || plain.ReasoningEfforts != nil {
		t.Errorf("plain reasoning = %v efforts %v, want unstated", plain.SupportsReasoning, plain.ReasoningEfforts)
	}

	// A reasoning field that is not an object states nothing and keeps the roster.
	bare := models[2]
	assertInt(t, "bare output", bare.MaxOutput, 4096)
	if bare.SupportsReasoning != nil || bare.ReasoningEfforts != nil || bare.SupportsTools != nil {
		t.Errorf("bare = %+v, want reasoning and tools unstated", bare)
	}

	// Explicit fields keep winning over the reasoning block and parameter list.
	explicit := models[3]
	assertBool(t, "explicit reasoning", explicit.SupportsReasoning, false)
	if !reflect.DeepEqual(explicit.ReasoningEfforts, []string{"medium"}) {
		t.Errorf("explicit efforts = %v, want the explicit list", explicit.ReasoningEfforts)
	}
	assertBool(t, "explicit tools", explicit.SupportsTools, true)
}
