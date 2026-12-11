package anthropic

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRebaseNativeBodyFallsBackWithoutMessages keeps the reuse honest: only an
// object holding at least one message is a request this codec may retarget.
func TestRebaseNativeBodyFallsBackWithoutMessages(t *testing.T) {
	cases := map[string]string{
		"an empty message list": `{"messages":[]}`,
		"no message list":       `{"model":"m","system":"s"}`,
		"not an object":         `[1,2,3]`,
		"not json":              `{`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := rebaseNativeBody([]byte(body), "claude-sonnet-4", nil, nativeOverride{}); ok {
				t.Fatalf("body = %s, want the canonical encoder", body)
			}
		})
	}
}

// TestRebaseNativeBodyAddsTheModelItWasNotGiven pins that a client which sent
// no model still gets one: the attempt runs against a model of Relo's choosing,
// so the body has to name it even though the client did not.
func TestRebaseNativeBodyAddsTheModelItWasNotGiven(t *testing.T) {
	body := `{"messages":[{"role":"user","content":[]}],"max_tokens":16}`
	rebuilt, ok := rebaseNativeBody([]byte(body), "claude-sonnet-4", nil, nativeOverride{})
	if !ok {
		t.Fatal("want the body retargeted")
	}
	if string(rebuilt) != `{"messages":[{"role":"user","content":[]}],"max_tokens":16,"model":"claude-sonnet-4"}` {
		t.Fatalf("body = %s, want the model appended", rebuilt)
	}
}

// TestRebaseNativeBodyNormalizesThinkingDisplay pins the one client control
// retargeting does rewrite. Claude Code asks for thinking updates, a value the
// public Messages API refuses with a 400, so an unknown display becomes the
// nearest value this API accepts. A display it does accept is the client's own.
func TestRebaseNativeBodyNormalizesThinkingDisplay(t *testing.T) {
	cases := []struct {
		name     string
		thinking string
		want     string
	}{
		{name: "an unknown display becomes omitted", thinking: `{"type":"adaptive","display":"updates"}`,
			want: `{"type":"adaptive","display":"omitted"}`},
		{name: "summarized is kept", thinking: `{"type":"adaptive","display":"summarized"}`,
			want: `{"type":"adaptive","display":"summarized"}`},
		{name: "omitted is kept", thinking: `{"type":"adaptive","display":"omitted"}`,
			want: `{"type":"adaptive","display":"omitted"}`},
		{name: "no display is left alone", thinking: `{"type":"enabled","budget_tokens":1024}`,
			want: `{"type":"enabled","budget_tokens":1024}`},
		{name: "a display that is not a string is left alone", thinking: `{"type":"adaptive","display":42}`,
			want: `{"type":"adaptive","display":42}`},
		{name: "a thinking field that is not an object is left alone", thinking: `"adaptive"`,
			want: `"adaptive"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"model":"m","thinking":` + tc.thinking + `,"messages":[{"role":"user","content":[]}]}`
			rebuilt, ok := rebaseNativeBody([]byte(body), "claude-sonnet-4", nil, nativeOverride{})
			if !ok {
				t.Fatal("want the body retargeted")
			}
			if want := `"thinking":` + tc.want; !strings.Contains(string(rebuilt), want) {
				t.Fatalf("body = %s, want %s", rebuilt, want)
			}
		})
	}
}

// TestInboundKeepsTheClientsOwnBody pins that the body the client sent is the
// body an attempt on the Messages wire reuses, byte for byte.
func TestInboundKeepsTheClientsOwnBody(t *testing.T) {
	body := `{"model":"claude-sonnet-4","messages":[{"role":"user","content":"hi"}]}`
	inbound := NewInbound()
	request := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	if _, err := inbound.DecodeRequest(request); err != nil {
		t.Fatalf("DecodeRequest() error = %v", err)
	}
	if string(inbound.NativeBody()) != body {
		t.Fatalf("native body = %s, want the client's own bytes", inbound.NativeBody())
	}
}

func TestNativeRetargetingPreservesPromptCacheBoundaries(t *testing.T) {
	body := `{"model":"claude-sonnet-4-6","system":[{"type":"text","text":"stable system","cache_control":{"type":"ephemeral","ttl":"1h"}}],"tools":[{"name":"read","input_schema":{"type":"object"},"cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":[{"type":"text","text":"cached history","cache_control":{"type":"ephemeral"}}]}]}`
	request := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	inbound := NewInbound()
	if _, err := inbound.DecodeRequest(request); err != nil {
		t.Fatal(err)
	}
	rebased, ok := rebaseNativeBody(inbound.NativeBody(), "claude-sonnet-4-6", nil, nativeOverride{})
	if !ok || string(rebased) != body {
		t.Fatalf("native cache boundaries changed: %s", rebased)
	}
}

// TestRebaseNativeBodyDropsMetadataWithoutAnAccount pins that an attempt with
// no account attribution carries none, rather than the client's own.
func TestRebaseNativeBodyDropsMetadataWithoutAnAccount(t *testing.T) {
	body := `{"model":"m","metadata":{"user_id":"caller"},"messages":[{"role":"user","content":[]}]}`
	rebuilt, ok := rebaseNativeBody([]byte(body), "claude-sonnet-4", nil, nativeOverride{})
	if !ok {
		t.Fatal("want the body retargeted")
	}
	if string(rebuilt) != `{"model":"claude-sonnet-4","messages":[{"role":"user","content":[]}]}` {
		t.Fatalf("body = %s, want the caller's attribution dropped", rebuilt)
	}
}

// TestRebaseNativeBodyDropsToolChoiceWithoutTools pins that a reused body is
// held to the same rule as an encoded one: a choice with nothing to choose is
// refused upstream, so it never travels. A body with tools keeps its choice.
func TestRebaseNativeBodyDropsToolChoiceWithoutTools(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "no tools drops the choice",
			body: `{"model":"m","messages":[{"role":"user","content":[]}],"tools":[],"tool_choice":{"type":"auto"}}`,
			want: `{"model":"claude-sonnet-4","messages":[{"role":"user","content":[]}],"tools":[]}`,
		},
		{
			name: "no tool list drops the choice",
			body: `{"model":"m","messages":[{"role":"user","content":[]}],"tool_choice":{"type":"auto"}}`,
			want: `{"model":"claude-sonnet-4","messages":[{"role":"user","content":[]}]}`,
		},
		{
			name: "a declared tool keeps the choice",
			body: `{"model":"m","messages":[{"role":"user","content":[]}],"tools":[{"name":"read","input_schema":{"type":"object"}}],"tool_choice":{"type":"auto"}}`,
			want: `{"model":"claude-sonnet-4","messages":[{"role":"user","content":[]}],"tools":[{"name":"read","input_schema":{"type":"object"}}],"tool_choice":{"type":"auto"}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rebuilt, ok := rebaseNativeBody([]byte(tc.body), "claude-sonnet-4", nil, nativeOverride{})
			if !ok {
				t.Fatal("want the body retargeted")
			}
			if string(rebuilt) != tc.want {
				t.Fatalf("body = %s, want %s", rebuilt, tc.want)
			}
		})
	}
}

// TestRebaseNativeBodyEnforcesProviderBudgetAndThinking pins that a native
// Messages body cannot bypass the attempt's provider-authoritative controls.
func TestRebaseNativeBodyEnforcesProviderBudgetAndThinking(t *testing.T) {
	body := `{"model":"m","max_tokens":1234,"thinking":{"type":"enabled","budget_tokens":1024},"messages":[{"role":"user","content":[]}]}`
	rebuilt, ok := rebaseNativeBody([]byte(body), "claude-sonnet-4", nil, nativeOverride{
		MaxTokens: 65536, Thinking: &thinkingDef{Type: "enabled", BudgetTokens: 8192}, EnforceThinking: true,
	})
	if !ok {
		t.Fatal("want the body retargeted")
	}
	if !strings.Contains(string(rebuilt), `"max_tokens":65536`) ||
		!strings.Contains(string(rebuilt), `"budget_tokens":8192`) {
		t.Fatalf("body = %s, want the provider budget and thinking tuple", rebuilt)
	}
}

// TestRebaseNativeBodyEnforcesOrDropsBothReasoningControls pins that a reused
// client body cannot bypass the attempt's resolution: a level rewrites both
// thinking and output_config, and an omitted control removes both.
func TestRebaseNativeBodyEnforcesOrDropsBothReasoningControls(t *testing.T) {
	body := `{"model":"m","thinking":{"type":"enabled","budget_tokens":1024},` +
		`"output_config":{"effort":"low"},"messages":[{"role":"user","content":[]}]}`
	rebuilt, ok := rebaseNativeBody([]byte(body), "claude-sonnet-5-5", nil, nativeOverride{
		Thinking: &thinkingDef{Type: "adaptive"}, OutputConfig: &outputConfig{Effort: "high"},
		EnforceThinking: true,
	})
	if !ok {
		t.Fatal("want the body retargeted")
	}
	if !strings.Contains(string(rebuilt), `"output_config":{"effort":"high"}`) ||
		!strings.Contains(string(rebuilt), `"thinking":{"type":"adaptive"}`) {
		t.Fatalf("body = %s, want both controls rewritten", rebuilt)
	}

	dropped, ok := rebaseNativeBody([]byte(body), "claude-sonnet-5-5", nil, nativeOverride{
		EnforceThinking: true, DropReasoning: true,
	})
	if !ok {
		t.Fatal("want the body retargeted")
	}
	if strings.Contains(string(dropped), "thinking") || strings.Contains(string(dropped), "output_config") {
		t.Fatalf("body = %s, want both reasoning controls removed", dropped)
	}
}
