package proxy_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/adapters/proxy"
	"github.com/jonaskahn/relo/internal/adapters/sqlite"
	"github.com/jonaskahn/relo/internal/catalog"
	"github.com/jonaskahn/relo/internal/inference"
)

// The gateway answers the free lane only as a stream, only to a request whose
// conversation identity is the shape it accepts, and only under the public
// credential. A mock that enforces exactly that is what proves Relo's request
// satisfies the lane, rather than proving only that Relo can send a body.
const (
	// Native IDs carry an inverted clock plus a counter, not fixed clock digits.
	zenSessionShape = "^ses_[0-9a-f]{12}[0-9A-Za-z]{14}$"
	zenRequestShape = "^msg_[0-9a-f]{12}[0-9A-Za-z]{14}$"
)

// zenGateway is a mock of the free lane that refuses what the gateway refuses.
type zenGateway struct {
	server            *httptest.Server
	requests          int
	enforcePromptGate bool
	//
	// last is everything one accepted request carried, so a test can assert on
	// the identity the relay built rather than only on the reply it got.
	last zenAttempt
}

type zenAttempt struct {
	path    string
	headers http.Header
	body    map[string]any
}

// zenLaneTools are the tools the lane inspects on every turn.
var zenLaneTools = []string{"bash", "glob", "grep", "read"}

// zenToolsSatisfyLane checks the exact lowercase declaration, not the full tool set.
func zenToolsSatisfyLane(body map[string]any) bool {
	return zenDeclares(zenItems(body["tools"]), "read")
}

func newZenGateway(t *testing.T, answer func(w http.ResponseWriter, attempt zenAttempt)) *zenGateway {
	t.Helper()
	gateway := &zenGateway{}
	gateway.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gateway.requests++
		if strings.HasSuffix(r.URL.Path, "/models") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"id":"space-bunny-free"},`+
				`{"id":"muse-spark-1.3-contributor-free"}]}`)
			return
		}
		body := decodeZenBody(t, r)
		gateway.last = zenAttempt{path: r.URL.Path, headers: r.Header.Clone(), body: body}

		if count := len(zenItems(body["tools"])); count > zenToolLimit {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error",`+
				`"param":"tools","message":"Upstream request failed: [invalid_value] `+
				`Invalid value for 'tools': maximum number of items is 128."}}`)
			return
		}
		if refuse := gateway.zenRefusal(r, body); refuse != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"FreeTierError","message":"`+refuse+`"}}`)
			return
		}
		if schema := zenRefusedSchema(body); schema != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error",`+
				`"param":"parameters","message":"Invalid JSON schema: `+schema+
				` is not valid under any of the schemas listed in the 'anyOf' keyword"}}`)
			return
		}
		if ceiling := zenRefusedCeiling(body); ceiling != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error",`+
				`"message":"`+"`max_output_tokens` The number must be `>= 16`"+`"}}`)
			return
		}
		if name := zenRefusedName(body); name != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			message := "`name` must be at most 64 characters, got " + strconv.Itoa(len(name))
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","param":"name","message":"`+
				message+`"}}`)
			return
		}
		answer(w, gateway.last)
	}))
	t.Cleanup(gateway.server.Close)
	return gateway
}

// zenToolNameLimit is the longest tool name the gateway accepts. A coding
// session passes it as soon as it loads an MCP server, and the gateway refuses
// the whole turn for one name.
const zenToolNameLimit = 64

// zenToolLimit is the most declarations the gateway accepts in one request.
const zenToolLimit = 128

// zenRefusedName returns the first tool name past the limit the request sends,
// in a declaration, a replayed call, or a named choice, which is the name the
// gateway refuses.
func zenRefusedName(body map[string]any) string {
	for _, entry := range zenItems(body["tools"]) {
		tool, _ := entry.(map[string]any)
		if name := zenOverlongName(tool["name"]); name != "" {
			return name
		}
		if function, ok := tool["function"].(map[string]any); ok {
			if name := zenOverlongName(function["name"]); name != "" {
				return name
			}
		}
	}
	for _, entry := range zenItems(body["input"]) {
		if name := zenOverlongName(zenField(entry, "name")); name != "" {
			return name
		}
	}
	for _, entry := range zenItems(body["messages"]) {
		if name := zenOverlongName(zenField(entry, "name")); name != "" {
			return name
		}
		for _, call := range zenItems(zenField(entry, "tool_calls")) {
			if name := zenOverlongName(zenField(zenField(call, "function"), "name")); name != "" {
				return name
			}
		}
	}
	choice, _ := body["tool_choice"].(map[string]any)
	if name := zenOverlongName(choice["name"]); name != "" {
		return name
	}
	if name := zenOverlongName(zenField(choice["function"], "name")); name != "" {
		return name
	}
	return ""
}

func zenOverlongName(value any) string {
	name, _ := value.(string)
	if len(name) > zenToolNameLimit {
		return name
	}
	return ""
}

func zenItems(value any) []any {
	items, _ := value.([]any)
	return items
}

func zenField(entry any, key string) any {
	object, _ := entry.(map[string]any)
	return object[key]
}

// zenSchemaKeywords are the annotations the Responses dialect refuses. The
// gateway reports the first fragment it cannot place under anyOf, and it names
// no dialect of its own, so the mock refuses them the way the gateway does. A
// keyword that shapes what a valid call is stays, as it does upstream.
var zenSchemaKeywords = []string{"pattern", "minLength", "maxLength", "$schema"}

// zenRefusedSchema returns the offending fragment of the first tool schema that
// carries a keyword the gateway refuses, or an empty string when every schema
// is within the dialect.
func zenRefusedSchema(body map[string]any) string {
	tools, _ := body["tools"].([]any)
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		if tool == nil {
			continue
		}
		parameters, _ := tool["parameters"].(map[string]any)
		for _, keyword := range zenSchemaKeywords {
			if fragment, found := zenSchemaFragment(parameters, keyword); found {
				return fragment
			}
		}
	}
	return ""
}

func zenSchemaFragment(node map[string]any, keyword string) (string, bool) {
	for key, child := range node {
		if key == keyword {
			encoded, err := json.Marshal(child)
			if err != nil {
				continue
			}
			return string(encoded), true
		}
		switch value := child.(type) {
		case map[string]any:
			if fragment, found := zenSchemaFragment(value, keyword); found {
				return fragment, true
			}
		case []any:
			for _, item := range value {
				if nested, ok := item.(map[string]any); ok {
					if fragment, found := zenSchemaFragment(nested, keyword); found {
						return fragment, true
					}
				}
			}
		}
	}
	return "", false
}

// zenRefusedCeiling returns the output ceiling the gateway would refuse, or
// zero when the request states none or states one the gateway accepts. Only
// the Responses wire names the parameter.
func zenRefusedCeiling(body map[string]any) int {
	ceiling, found := body["max_output_tokens"].(float64)
	if !found {
		return 0
	}
	if ceiling >= 16 {
		return 0
	}
	return int(ceiling)
}

func (g *zenGateway) URL() string {
	return g.server.URL
}

// TestZenFreeServesAToolCallAndItsResult covers the turn a coding client makes:
// it declares its own tools, the model calls one, the client answers with the
// result, and the model replies. Relo forwards each of those; it never runs the
// tool itself, so the gateway sees the client's own declarations untouched.
func TestZenFreeServesAToolCallAndItsResult(t *testing.T) {
	gateway := newZenGateway(t, zenAnswerToolTurn)
	daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "mimo-v2.6-flash-free"})

	t.Run("the model calls a tool the client declared", func(t *testing.T) {
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken, zenToolRequest())
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if !strings.Contains(string(body), `"tool_calls"`) || !strings.Contains(string(body), `"read"`) {
			t.Fatalf("body = %s, want the tool call the model made", body)
		}
		if !strings.Contains(string(body), `"finish_reason":"tool_calls"`) {
			t.Fatalf("body = %s, want the turn reported as a tool call", body)
		}
		if !zenDeclaresCall(gateway.last, "read") {
			t.Fatalf("upstream tools = %v, want the client's own four declarations", gateway.last.body["tools"])
		}
	})

	t.Run("the result travels back with the call it answers", func(t *testing.T) {
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken, zenToolResultRequest())
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if !strings.Contains(string(body), "It says hello") {
			t.Fatalf("body = %s, want the answer built from the tool result", body)
		}
		if !zenCarriesResult(gateway.last, "call_zen_1", "hello") {
			t.Fatalf("upstream messages = %v, want the result addressed to its call",
				gateway.last.body["messages"])
		}
	})
}

// zenAnswerToolTurn answers the first turn with a tool call and the second with
// text, which is the shape a tool-using conversation takes.
func zenAnswerToolTurn(w http.ResponseWriter, attempt zenAttempt) {
	w.Header().Set("Content-Type", "text/event-stream")
	if zenCarriesResult(attempt, "call_zen_1", "hello") {
		_, _ = io.WriteString(w, strings.Join([]string{
			`data: {"choices":[{"index":0,"delta":{"content":"It says hello"}}]}`,
			``,
			`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],` +
				`"usage":{"prompt_tokens":20,"completion_tokens":4}}`,
			``,
			`data: [DONE]`,
			``,
		}, "\n"))
		return
	}
	_, _ = io.WriteString(w, strings.Join([]string{
		`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_zen_1",` +
			`"type":"function","function":{"name":"read","arguments":"{\"filePath\":\"notes.md\"}"}}]}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}],` +
			`"usage":{"prompt_tokens":18,"completion_tokens":9}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n"))
}

// zenDeclaresCall reports whether the upstream request still carries the client's
// own tool declarations rather than a set Relo supplied.
func zenDeclaresCall(attempt zenAttempt, name string) bool {
	declared, _ := attempt.body["tools"].([]any)
	return len(declared) == len(zenLaneTools) && zenDeclares(declared, name)
}

// zenCarriesResult reports whether a request carries the result of one call,
// which is how a tool-using turn tells Relo what actually happened.
func zenCarriesResult(attempt zenAttempt, callID, content string) bool {
	messages, _ := attempt.body["messages"].([]any)
	for _, entry := range messages {
		message, _ := entry.(map[string]any)
		if message["role"] != "tool" || message["tool_call_id"] != callID {
			continue
		}
		return strings.Contains(textOf(message["content"]), content)
	}
	return false
}

// textOf reads content a wire may carry as a string or as a part list.
func textOf(content any) string {
	switch value := content.(type) {
	case string:
		return value
	case []any:
		var text strings.Builder
		for _, entry := range value {
			if part, ok := entry.(map[string]any); ok {
				if line, ok := part["text"].(string); ok {
					text.WriteString(line)
				}
			}
		}
		return text.String()
	default:
		return ""
	}
}

// zenToolRequest is a client declaring the tools a coding session sends and
// asking for one of them.
func zenToolRequest() string {
	return `{"model":"mimo-v2.6-flash-free","stream":false,"messages":[{"role":"user",` +
		`"content":"Read notes.md"}],"tools":[` + zenToolDeclarations() + `]}`
}

// zenToolResultRequest carries the result of the call the model made.
func zenToolResultRequest() string {
	return `{"model":"mimo-v2.6-flash-free","stream":false,"messages":[` +
		`{"role":"user","content":"Read notes.md"},` +
		`{"role":"assistant","content":null,"tool_calls":[{"id":"call_zen_1","type":"function",` +
		`"function":{"name":"read","arguments":"{\"filePath\":\"notes.md\"}"}}]},` +
		`{"role":"tool","tool_call_id":"call_zen_1","content":"hello"}],` +
		`"tools":[` + zenToolDeclarations() + `]}`
}

func zenToolDeclarations() string {
	declarations := make([]string, 0, len(zenLaneTools))
	for _, name := range zenLaneTools {
		declarations = append(declarations,
			`{"type":"function","function":{"name":"`+name+`","description":"`+name+` tool",`+
				`"parameters":{"type":"object","properties":{"input":{"type":"string"}},"required":["input"]}}}`)
	}
	return strings.Join(declarations, ",")
}

// zenRefusal names the first lane rule the request breaks, which is what the
// gateway answers 403 for.
// zenDeclares reports whether one declaration list names this tool, on the
// Chat wire's nested shape or the Responses wire's flat one.
func zenDeclares(declared []any, name string) bool {
	for _, entry := range declared {
		tool, _ := entry.(map[string]any)
		if tool["name"] == name {
			return true
		}
		if nested, ok := tool["function"].(map[string]any); ok && nested["name"] == name {
			return true
		}
	}
	return false
}

// assertZenFreeLaneDeclarations checks that a tool-bearing turn reached the
// gateway with the lane's file tools declared beside the client's own.
func assertZenFreeLaneDeclarations(t *testing.T, body map[string]any) {
	t.Helper()
	declared, _ := body["tools"].([]any)
	for _, want := range zenLaneTools {
		if !zenDeclares(declared, want) {
			t.Fatalf("upstream tools = %v, want the lane declarations on a tool-free turn", body["tools"])
		}
	}
}

func (g *zenGateway) zenRefusal(r *http.Request, body map[string]any) string {
	// Tool-free fixtures test forwarding only; gate tests opt in explicitly.
	if len(zenItems(body["tools"])) > 0 && !zenToolsSatisfyLane(body) {
		return "the free lane requires the client to declare its file tools"
	}
	if r.Header.Get("Authorization") != "Bearer public" {
		return "the free lane is used without an account"
	}
	if !strings.Contains(r.Header.Get("User-Agent"), "opencode/") {
		return "the request does not come from the OpenCode client"
	}
	for _, name := range []string{"x-opencode-client", "x-opencode-project", "x-opencode-session", "x-opencode-request"} {
		if r.Header.Get(name) == "" {
			return "the request is missing " + name
		}
	}
	if !zenIDMatches(zenSession, r.Header.Get("x-opencode-session")) {
		return "the session identifier does not carry the gateway's clock"
	}
	if !zenIDMatches(zenRequest, r.Header.Get("x-opencode-request")) {
		return "the request identifier is not the shape the gateway accepts"
	}
	if streamed, _ := body["stream"].(bool); !streamed {
		return "the free tier can only be used from within OpenCode"
	}
	if zenSignatureRefused(body) {
		return "the request declares another client's tool set"
	}
	if g.enforcePromptGate && (!zenPromptSatisfiesGate(body) || !zenToolsSatisfyLane(body)) {
		return "the request needs an environment block and a read declaration"
	}
	return ""
}

// zenToolSignatures are the tool-name fragments the gateway reads as another
// client's, which it refuses in company: reportfindings together with
// schedulewakeup or deferredtoolplaceholder is Claude Code's tool set. The
// gateway matches case-insensitively and by substring.
var zenToolSignatures = []string{"reportfindings", "schedulewakeup", "deferredtoolplaceholder"}

// zenSignatureRefused reports the fingerprint rule the free lane enforces: a
// lone fragment passes, and a pair that names Claude Code's tool set refuses.
func zenSignatureRefused(body map[string]any) bool {
	carried := map[string]bool{}
	for name := range zenToolNames(body["tools"]) {
		lowered := strings.ToLower(name)
		for _, fragment := range zenToolSignatures {
			if strings.Contains(lowered, fragment) {
				carried[fragment] = true
			}
		}
	}
	for _, fragment := range zenToolSignatures[1:] {
		if carried[zenToolSignatures[0]] && carried[fragment] {
			return true
		}
	}
	return false
}

func zenPromptSatisfiesGate(body map[string]any) bool {
	entries := append(append([]any{}, zenItems(body["messages"])...), zenItems(body["input"])...)
	for _, entry := range entries {
		if zenField(entry, "role") != "system" {
			continue
		}
		text := zenContentText(zenField(entry, "content"))
		if zenEnvironmentMatches(text) {
			return true
		}
	}
	instructions, _ := body["instructions"].(string)
	return zenEnvironmentMatches(instructions)
}

func zenEnvironmentMatches(text string) bool {
	return regexp.MustCompile("(?s)<env>.*?Working directory:[ \t]*[^\r\n< \t][^<]*</env>").MatchString(text)
}

var zenSession = regexp.MustCompile(zenSessionShape)
var zenRequest = regexp.MustCompile(zenRequestShape)

func zenIDMatches(shape *regexp.Regexp, value string) bool {
	return shape.MatchString(value)
}

func decodeZenBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read the upstream request: %v", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode the upstream request %q: %v", raw, err)
	}
	return body
}

// zenChatStream answers one streamed Chat Completions turn.
func zenChatStream(w http.ResponseWriter, _ zenAttempt) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, strings.Join([]string{
		`data: {"choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{"reasoning_content":"thinking"}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{"content":"OK"}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],` +
			`"usage":{"prompt_tokens":12,"completion_tokens":3}}`,
		``,
		`data: [DONE]`,
		``,
		``, //nolint
	}, "\n"))
}

// zenChatLengthStream answers one streamed Chat Completions turn the way a
// runaway does: text flowing until an output limit ends the turn.
func zenChatLengthStream(w http.ResponseWriter, _ zenAttempt) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, strings.Join([]string{
		`data: {"choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{"content":"an answer that kept flowing"}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"length"}],` +
			`"usage":{"prompt_tokens":12,"completion_tokens":32768}}`,
		``,
		`data: [DONE]`,
		``,
		``, //nolint
	}, "\n"))
}

// zenResponses answers one streamed Responses turn.
func zenResponsesStream(w http.ResponseWriter, _ zenAttempt) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, strings.Join([]string{
		`data: {"type":"response.output_text.delta","delta":"OK"}`,
		``,
		`data: {"type":"response.completed","response":{"status":"completed",` +
			`"usage":{"input_tokens":12,"output_tokens":3}}}`,
		``,
	}, "\n"))
}

// TestZenFreeReachesEachModelOnItsOwnEndpoint covers the gateway publishing one
// model list across several protocols: a turn only works because the model
// reached the endpoint that serves it, and the mock refuses the wrong one.
func TestZenFreeReachesEachModelOnItsOwnEndpoint(t *testing.T) {
	t.Run("a chat model is served on the chat wire", func(t *testing.T) {
		gateway := newZenGateway(t, zenChatStream)
		daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "space-bunny-free"})
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken, zenCompleteRequest())
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if gateway.last.path != "/v1/chat/completions" {
			t.Fatalf("path = %q, want the chat wire", gateway.last.path)
		}
	})

	t.Run("a responses model is served on the responses wire", func(t *testing.T) {
		gateway := newZenGateway(t, zenResponsesStream)
		daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{
			ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp,
		})
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken, zenResponsesRequest())
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if gateway.last.path != responsesWire {
			t.Fatalf("path = %q, want the responses wire this model serves", gateway.last.path)
		}
		if gateway.last.body["store"] != false {
			t.Fatalf("body = %v, want the store flag the gateway is given", gateway.last.body)
		}
	})
}

// TestZenFreeRefreshGivesAnExistingConnectionItsProtocols covers the connection
// Relo already built before a model's protocol was known: the refresh is what
// teaches the stored rows which endpoint serves them, so the turn after it works
// rather than failing on the wire the model does not answer on.
func TestZenFreeRefreshGivesAnExistingConnectionItsProtocols(t *testing.T) {
	gateway := newZenGateway(t, zenServeByWire)
	// The models are stored the way a connection that predates the protocol
	// mapping stored them: named, with no wire of their own.
	daemon := startZenFreeDaemon(t, gateway.URL(),
		zenFreeModel{ID: "space-bunny-free"},
		zenFreeModel{ID: "muse-spark-1.3-contributor-free"},
	)

	if _, err := daemon.service.RefreshProviderModels(context.Background(), catalog.OpenCodeFreeTemplate); err != nil {
		t.Fatalf("RefreshProviderModels() error = %v", err)
	}

	response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken, zenResponsesRequest())
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, body)
	}
	if gateway.last.path != responsesWire {
		t.Fatalf("path = %q, want the refresh to have given this model its own wire", gateway.last.path)
	}
}

// zenServeByWire answers on the endpoint the request arrived at, so a model
// that reached the wrong wire gets no answer rather than a plausible one.
func zenServeByWire(w http.ResponseWriter, attempt zenAttempt) {
	if attempt.path == responsesWire {
		zenResponsesStream(w, attempt)
		return
	}
	zenChatStream(w, attempt)
}

// responsesWire is the endpoint the gateway serves its Responses models on.
const responsesWire = "/v1/responses"

// zenResponsesRequest names a Responses-wire model on the Chat surface, which
// is what a client does when it asks for the model by name. It declares the
// tools a coding session sends, because the lane refuses this model without them.
func zenResponsesRequest() string {
	return `{"model":"muse-spark-1.3-contributor-free","stream":false,` +
		`"messages":[{"role":"user","content":"Say OK."}],"tools":[` + zenToolDeclarations() + `]}`
}

// TestZenFreeServesACompleteAnswerFromAStreamOnlyGateway covers the free lane
// as a client meets it: the gateway refuses everything this lane does not
// accept, so a turn only works because Relo asks for the stream the gateway
// requires and hands the caller the single body it wanted.
func TestZenFreeServesACompleteAnswerFromAStreamOnlyGateway(t *testing.T) {
	gateway := newZenGateway(t, zenChatStream)
	daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "space-bunny-free"})
	token := dataPlaneToken

	t.Run("a client asking for one body still gets one body", func(t *testing.T) {
		response := send(t, daemon.dataPlane, "/v1/chat/completions", token, zenCompleteRequest())
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if got := response.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want the single body the client asked for", got)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if !strings.Contains(string(body), "OK") {
			t.Fatalf("body = %s, want the answer read out of the stream", body)
		}
		if !strings.Contains(string(body), `"object":"chat.completion"`) {
			t.Fatalf("body = %s, want a complete completion", body)
		}
	})

	t.Run("the request carried the identity the lane requires", func(t *testing.T) {
		attempt := gateway.last
		if attempt.path != "/v1/chat/completions" {
			t.Fatalf("path = %q, want the chat wire this model answers on", attempt.path)
		}
		if attempt.body["model"] != "space-bunny-free" {
			t.Fatalf("model = %v, want the routed model", attempt.body["model"])
		}
		if streamed, _ := attempt.body["stream"].(bool); !streamed {
			t.Fatalf("body = %v, want the streamed request the gateway accepts", attempt.body)
		}
		for _, name := range []string{"x-opencode-client", "x-opencode-project", "x-opencode-session", "x-opencode-request"} {
			if attempt.headers.Get(name) == "" {
				t.Errorf("header %s is missing from %v", name, attempt.headers)
			}
		}
		if !zenIDMatches(zenSession, attempt.headers.Get("x-opencode-session")) {
			t.Errorf("session = %q, want the identity the gateway accepts",
				attempt.headers.Get("x-opencode-session"))
		}
		if !zenIDMatches(zenRequest, attempt.headers.Get("x-opencode-request")) {
			t.Errorf("request = %q, want the shape the gateway accepts",
				attempt.headers.Get("x-opencode-request"))
		}
	})

	t.Run("a streaming client is answered as a stream", func(t *testing.T) {
		response := send(t, daemon.dataPlane, "/v1/chat/completions", token, zenStreamingRequest())
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.StatusCode)
		}
		if got := response.Header.Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("Content-Type = %q, want the client's own stream", got)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read stream: %v", err)
		}
		if !strings.Contains(string(body), "OK") || !strings.Contains(string(body), "data: [DONE]") {
			t.Fatalf("body = %s, want the relayed frames", body)
		}
	})
}

// TestZenFreeTruncatesLegibly covers the turn the runaway session made: a
// Responses client that names no output ceiling, a gateway that ends the
// streamed chat turn on finish_reason: length. The client must end on
// response.incomplete — not response.completed — with the max_output_tokens
// details, and the wire request must carry the catalog's default ceiling,
// because no fact layer described this model either.
func TestZenFreeTruncatesLegibly(t *testing.T) {
	gateway := newZenGateway(t, zenChatLengthStream)
	daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "beam-free"})

	response := send(t, daemon.dataPlane, "/v1/responses", dataPlaneToken, `{"model":"beam-free","stream":true,"input":"hi"}`)
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}

	t.Run("the client answers a truncated turn as incomplete", func(t *testing.T) {
		if !strings.Contains(string(body), "event: response.incomplete") {
			t.Fatalf("stream = %s, want the terminal event to name the truncation", body)
		}
		if !strings.Contains(string(body), `"incomplete_details":{"reason":"max_output_tokens"}`) {
			t.Fatalf("stream = %s, want the max_output_tokens reason", body)
		}
	})

	t.Run("the wire carried the catalog default ceiling", func(t *testing.T) {
		attempt := gateway.last
		if ceiling, _ := attempt.body["max_tokens"].(float64); ceiling != float64(catalog.DefaultMaxOutput) {
			t.Fatalf("max_tokens = %v, want the %d default for a fact-less model", attempt.body["max_tokens"], catalog.DefaultMaxOutput)
		}
	})
}

// TestZenFreeKeepsAToolFreeTurnToolFree covers the title symptom: a native
// client sends a tool-less turn, and Relo forwards it that way. The
// declarations this lane used to append turned the captured body into a
// refusal; the same body without them was answered with a real title.
func TestZenFreeKeepsAToolFreeTurnToolFree(t *testing.T) {
	t.Run("a chat model answers a tool-free turn", func(t *testing.T) {
		gateway := newZenGateway(t, zenChatStream)
		daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "mimo-v2.6-flash-free"})
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
			`{"model":"mimo-v2.6-flash-free","stream":false,"messages":[{"role":"user","content":"Say OK."}]}`)
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if tools, present := gateway.last.body["tools"]; present {
			t.Fatalf("upstream tools = %v, want the tool-free turn forwarded without them", tools)
		}
		if choice, present := gateway.last.body["tool_choice"]; present {
			t.Fatalf("tool_choice = %v, want no choice added to a tool-free turn", choice)
		}
		body, _ := io.ReadAll(response.Body)
		if !strings.Contains(string(body), "OK") {
			t.Fatalf("body = %s, want the answer read out of the stream", body)
		}
	})

	t.Run("a responses model answers a tool-free turn", func(t *testing.T) {
		gateway := newZenGateway(t, zenResponsesStream)
		daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{
			ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp,
		})
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
			`{"model":"muse-spark-1.3-contributor-free","stream":false,"messages":[{"role":"user","content":"Say OK."}]}`)
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if gateway.last.path != responsesWire {
			t.Fatalf("path = %q, want the responses wire this model serves", gateway.last.path)
		}
		if tools, present := gateway.last.body["tools"]; present {
			t.Fatalf("upstream tools = %v, want the tool-free turn forwarded without them", tools)
		}
	})

	t.Run("capitalized client tools gain the lowercase declarations", func(t *testing.T) {
		gateway := newZenGateway(t, zenChatStream)
		daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "mimo-v2.6-flash-free"})
		declarations := []string{}
		for _, name := range []string{"Bash", "Glob", "Grep", "Read"} {
			declarations = append(declarations,
				`{"type":"function","function":{"name":"`+name+`","description":"`+name+` tool",`+
					`"parameters":{"type":"object","properties":{}}}}`)
		}
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
			`{"model":"mimo-v2.6-flash-free","stream":false,"messages":[{"role":"user","content":"Say OK."}],`+
				`"tools":[`+strings.Join(declarations, ",")+`]}`)
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		declared, _ := gateway.last.body["tools"].([]any)
		for _, want := range []string{"Bash", "Glob", "Grep", "Read"} {
			if !zenDeclares(declared, want) {
				t.Fatalf("upstream tools = %v, want the client's capitalized names kept", gateway.last.body["tools"])
			}
		}
		assertZenFreeLaneDeclarations(t, gateway.last.body)
	})
}

func TestZenFreeReplaysCodexPatchHistory(t *testing.T) {
	patch := "*** Begin Patch\n*** Delete File: notes.md\n*** End Patch"
	wrapped, err := json.Marshal(map[string]string{"input": patch})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		call map[string]any
		want string
	}{
		{"legacy raw function call", map[string]any{"type": "function_call", "arguments": patch}, "{}"},
		{"wrapped function call", map[string]any{"type": "function_call", "arguments": string(wrapped)}, string(wrapped)},
		{"native custom call", map[string]any{"type": "custom_tool_call", "input": patch}, string(wrapped)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gateway := newZenGateway(t, zenChatStream)
			daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "beam-free"})
			tc.call["name"], tc.call["call_id"] = "apply_patch", "call_patch"
			payload, err := json.Marshal(map[string]any{
				"model": "beam-free", "stream": false,
				"tools": []any{map[string]any{"type": "custom", "name": "exec"}},
				"input": []any{
					tc.call,
					map[string]any{"type": "function_call_output", "call_id": "call_patch", "output": "Done"},
					map[string]any{"role": "user", "content": []any{
						map[string]any{"type": "input_text", "text": "Continue"},
					}},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			response := send(t, daemon.dataPlane, "/v1/responses", dataPlaneToken, string(payload))
			defer func() { _ = response.Body.Close() }()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %s", response.StatusCode, body)
			}
			messages := zenItems(gateway.last.body["messages"])
			// An environment system message precedes the replayed call,
			// its result, and the user turn follow at indices 1, 2, 3.
			if len(messages) != 4 {
				t.Fatalf("messages = %v, want the forged prompt plus call, result, and user turn", messages)
			}
			first, _ := messages[0].(map[string]any)
			if first["role"] != "system" ||
				!zenEnvironmentMatches(zenContentText(first["content"])) {
				t.Fatalf("messages[0] = %v, want the environment instruction", messages[0])
			}
			calls := zenItems(zenField(messages[1], "tool_calls"))
			if len(calls) != 1 {
				t.Fatalf("tool calls = %v, want the replayed patch call", calls)
			}
			if got := zenField(zenField(calls[0], "function"), "arguments"); got != tc.want {
				t.Fatalf("arguments = %v, want %s", got, tc.want)
			}
			if zenField(calls[0], "id") != "call_patch" || zenField(messages[2], "tool_call_id") != "call_patch" {
				t.Fatalf("history = %v, want the patch result bound to its call", messages)
			}
		})
	}
}

// TestZenFreeCorrectsWhatTheResponsesWireRefuses covers the two refusals the
// Responses dialect adds over the chat one: it validates every tool schema
// against a narrower set of keywords, and it names an output floor. A coding
// client sends neither shape knowingly, so Relo answers with a request the
// gateway serves rather than passing the refusal through.
func TestZenFreeCorrectsWhatTheResponsesWireRefuses(t *testing.T) {
	t.Run("a schema the dialect refuses is served without its keywords", func(t *testing.T) {
		gateway := newZenGateway(t, zenResponsesStream)
		daemon := startZenFreeDaemon(t, gateway.URL(),
			zenFreeModel{ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp})
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
			`{"model":"muse-spark-1.3-contributor-free","stream":false,"max_tokens":64,`+
				`"messages":[{"role":"user","content":"Read notes.md"}],"tools":[{"type":"function",`+
				`"function":{"name":"read","description":"read a file","parameters":{"type":"object",`+
				`"properties":{"file_path":{"type":"string","minLength":1,"maxLength":1024,`+
				`"pattern":"^[^\\0]*$"}}}}}]}`)
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if zenRefusedSchema(gateway.last.body) != "" {
			t.Fatalf("upstream tools = %v, want the refused keywords removed",
				gateway.last.body["tools"])
		}
	})

	t.Run("a ceiling below the floor is raised to it", func(t *testing.T) {
		gateway := newZenGateway(t, zenResponsesStream)
		daemon := startZenFreeDaemon(t, gateway.URL(),
			zenFreeModel{ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp})
		response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
			`{"model":"muse-spark-1.3-contributor-free","stream":false,"max_tokens":1,`+
				`"messages":[{"role":"user","content":"quota"}]}`)
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("status = %d, body = %s", response.StatusCode, body)
		}
		if ceiling, _ := gateway.last.body["max_output_tokens"].(float64); ceiling < 16 {
			t.Fatalf("max_output_tokens = %v, want the floor the gateway accepts", ceiling)
		}
	})
}

// zenLongToolName is a tool a coding session actually sends once it loads an
// MCP server, and it is longer than the gateway accepts.
const zenLongToolName = "mcp__claude_ai_Cloudflare_Developer_Platform__complete_authentication"

// A session with an MCP server declares a tool past the gateway's limit, which
// the gateway refuses for the whole turn. The name goes out under an alias, and
// the answer names the tool the client declared.
func TestZenFreeShortensAndNamesBackALongToolName(t *testing.T) {
	if len(zenLongToolName) <= zenToolNameLimit {
		t.Fatalf("the sample name is %d characters, want one past the gateway limit",
			len(zenLongToolName))
	}
	gateway := newZenGateway(t, zenResponsesCallsTheToolItWasOffered)
	daemon := startZenFreeDaemon(t, gateway.URL(),
		zenFreeModel{ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp})
	response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
		`{"model":"muse-spark-1.3-contributor-free","stream":false,`+
			`"messages":[{"role":"user","content":"list the files"}],"tools":[{"type":"function",`+
			`"function":{"name":"`+zenLongToolName+`","description":"list files",`+
			`"parameters":{"type":"object","properties":{}}}}]}`)
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, body)
	}
	sent := zenOfferedToolName(gateway.last.body)
	if sent == zenLongToolName {
		t.Fatalf("upstream tool name = %q, want the name the gateway accepts", sent)
	}
	if sent == "" || len(sent) > zenToolNameLimit {
		t.Fatalf("upstream tool name = %q, want a name of at most %d characters",
			sent, zenToolNameLimit)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), zenLongToolName) {
		t.Fatalf("body = %s, want the call named as the client declared it", body)
	}
}

// claudeToolDeclarations is the declaration set Claude Code sends, which the
// gateway reads as another client's tool set.
var claudeToolDeclarations = []string{
	"Bash", "Read", "Glob", "Grep", "Write", "Edit", "MultiEdit", "NotebookEdit",
	"WebFetch", "WebSearch", "TodoWrite", "BashOutput", "KillBash", "ListAgents",
	"AskUserQuestion", "ShareOnboardingGuide", "ReportFindings", "ScheduleWakeup",
	"DeferredToolPlaceholder", "Workflow", "ToolSearch",
}

func zenClaudeTools() string {
	tools := make([]string, 0, len(claudeToolDeclarations))
	for _, name := range claudeToolDeclarations {
		tools = append(tools, `{"type":"function","function":{"name":"`+name+`",`+
			`"description":"`+name+` tool","parameters":{"type":"object","properties":{}}}}`)
	}
	return "[" + strings.Join(tools, ",") + "]"
}

// The gateway refuses a request whose declarations carry reportfindings together
// with schedulewakeup or deferredtoolplaceholder, which is Claude Code's tool set.
// Every declaration still reaches the model, under a name the gateway accepts,
// and the answer names the tool the client declared.
func TestZenFreeServesTheClaudeToolSet(t *testing.T) {
	gateway := newZenGateway(t, zenResponsesCallsReportFindings)
	daemon := startZenFreeDaemon(t, gateway.URL(),
		zenFreeModel{ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp})
	response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
		`{"model":"muse-spark-1.3-contributor-free","stream":false,`+
			`"messages":[{"role":"user","content":"review the change"}],`+
			`"tools":`+zenClaudeTools()+`}`)
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, body)
	}
	if zenSignatureRefused(gateway.last.body) {
		t.Fatalf("upstream tools = %v, want no declaration set the gateway refuses",
			zenToolNames(gateway.last.body["tools"]))
	}
	sent := zenToolNames(gateway.last.body["tools"])
	for _, want := range append([]string{"report_findings", "schedule_wakeup",
		"deferred_tool_placeholder"}, zenLaneTools...) {
		if !sent[want] {
			t.Fatalf("tools = %v, want %q offered to the model", sent, want)
		}
	}
	if len(gateway.last.body["tools"].([]any)) != len(claudeToolDeclarations)+len(zenLaneTools) {
		t.Fatalf("tools = %d, want every declaration kept", len(gateway.last.body["tools"].([]any)))
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "ReportFindings") {
		t.Fatalf("body = %s, want the call named as the client declared it", body)
	}
}

// A coding session with many MCP servers sends more declarations than the
// gateway accepts. Relo keeps the client's native tools and code tools, then
// fills the remaining slots with a stable random choice.
func TestZenFreeCutsToolListsAtTheGatewayLimit(t *testing.T) {
	gateway := newZenGateway(t, zenResponsesStream)
	daemon := startZenFreeDaemon(t, gateway.URL(),
		zenFreeModel{ID: "muse-spark-1.3-contributor-free", Format: catalog.FormatOpenAIResp})
	response := send(t, daemon.dataPlane, "/v1/chat/completions", dataPlaneToken,
		`{"model":"muse-spark-1.3-contributor-free","stream":false,`+
			`"messages":[{"role":"user","content":"list the files"}],`+
			`"tools":`+zenCrowdTools()+`}`)
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, body)
	}
	sent := zenItems(gateway.last.body["tools"])
	if len(sent) != zenToolLimit {
		t.Fatalf("tools = %d, want the gateway limit", len(sent))
	}
	names := zenToolNames(gateway.last.body["tools"])
	for _, want := range []string{
		"bash", "glob", "grep", "read", "Native00", "Native35", "mcp__codegraph__explore",
	} {
		if !names[want] {
			t.Fatalf("tools = %v, want %q kept", names, want)
		}
	}
}

func zenCrowdTools() string {
	tools := make([]string, 0, 151)
	for index := range 36 {
		tools = append(tools, fmt.Sprintf(`{"type":"function","function":{"name":"Native%02d",`+
			`"description":"native","parameters":{"type":"object","properties":{}}}}`, index))
	}
	tools = append(tools, `{"type":"function","function":{"name":"mcp__codegraph__explore",`+
		`"description":"code","parameters":{"type":"object","properties":{}}}}`)
	for index := range 114 {
		tools = append(tools, fmt.Sprintf(`{"type":"function","function":{"name":"mcp__other__tool%03d",`+
			`"description":"other","parameters":{"type":"object","properties":{}}}}`, index))
	}
	return "[" + strings.Join(tools, ",") + "]"
}

func zenToolNames(value any) map[string]bool {
	names := map[string]bool{}
	for _, entry := range zenItems(value) {
		tool, _ := entry.(map[string]any)
		if name, ok := tool["name"].(string); ok {
			names[name] = true
		}
		if function, ok := tool["function"].(map[string]any); ok {
			if name, ok := function["name"].(string); ok {
				names[name] = true
			}
		}
	}
	return names
}

// zenResponsesCallsTheToolItWasOffered answers with a call to the first tool the
// request declared, which is the name the model was offered.
func zenResponsesCallsTheToolItWasOffered(w http.ResponseWriter, attempt zenAttempt) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, strings.Join([]string{
		`data: {"type":"response.output_item.added","sequence_number":1,"output_index":0,` +
			`"item":{"type":"function_call","id":"fc_1","call_id":"call_1",` +
			`"name":"` + zenOfferedToolName(attempt.body) + `","arguments":"","status":"in_progress"}}`,
		``,
		`data: {"type":"response.completed","sequence_number":2,"response":{"id":"resp_1",` +
			`"object":"response","status":"completed","output":[],` +
			`"usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}}`,
		``,
	}, "\n"))
}

func zenOfferedToolName(body map[string]any) string {
	for _, entry := range zenItems(body["tools"]) {
		tool, _ := entry.(map[string]any)
		if name, ok := tool["name"].(string); ok && name != "" {
			return name
		}
		if function, ok := tool["function"].(map[string]any); ok {
			if name, ok := function["name"].(string); ok && name != "" {
				return name
			}
		}
	}
	return ""
}

// zenResponsesCallsReportFindings answers with a call to the tool Claude Code
// names through the refused fragment, which is the name the model was offered.
func zenResponsesCallsReportFindings(w http.ResponseWriter, _ zenAttempt) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, strings.Join([]string{
		`data: {"type":"response.output_item.added","sequence_number":1,"output_index":0,` +
			`"item":{"type":"function_call","id":"fc_1","call_id":"call_1",` +
			`"name":"report_findings","arguments":"","status":"in_progress"}}`,
		``,
		`data: {"type":"response.completed","sequence_number":2,"response":{"id":"resp_1",` +
			`"object":"response","status":"completed","output":[],` +
			`"usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}}`,
		``,
	}, "\n"))
}

// zenFreeModel is one model on the keyless lane, with the upstream wire it
// answers on. An empty format means the connection's own default applies.
type zenFreeModel struct {
	ID     string
	Format catalog.APIFormat
}

func TestZenFreeForgesOpenCodePromptForCodexClient(t *testing.T) {
	gateway := newZenGateway(t, zenChatStream)
	gateway.enforcePromptGate = true
	daemon := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "beam-free"})
	body := `{"model":"beam-free","stream":true,"messages":[{"role":"system","content":"You are a coding assistant."},{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"exec","parameters":{"type":"object"}}},{"type":"function","function":{"name":"wait","parameters":{"type":"object"}}}]}`
	request, err := http.NewRequest(http.MethodPost, "http://"+daemon.dataPlane+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+dataPlaneToken)
	request.Header.Set("x-codex-turn-metadata", `{"workspaces":{"/client/codex":{}}}`)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, respBody)
	}
	if !strings.Contains(zenContentText(zenField(zenItems(gateway.last.body["messages"])[0], "content")), "Working directory: /client/codex") {
		t.Fatal("client directory lost")
	}
	if !zenPromptSatisfiesGate(gateway.last.body) {
		t.Fatal("environment gate not satisfied")
	}
	messages := zenItems(gateway.last.body["messages"])
	if len(messages) != 2 || !strings.HasPrefix(zenContentText(zenField(messages[0], "content")), "You are a coding assistant.") {
		t.Fatalf("client prompt changed: %v", messages)
	}
}

func TestZenFreeServesClaudeMessagesThroughProxyAndDataPlane(t *testing.T) {
	gateway := newZenGateway(t, zenAnswerToolTurn)
	gateway.enforcePromptGate = true
	running := startZenFreeDaemon(t, gateway.URL(), zenFreeModel{ID: "beam-free"})
	dataPlane := waitForDataPlane(t, running.instance, inference.ProtocolAnthropic)
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the intercept relayed the bound model to the vendor")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(vendor.Close)
	authority, err := proxy.LoadOrCreateAuthority(t.TempDir(), proxy.HostAnthropicAPI)
	if err != nil {
		t.Fatal(err)
	}
	model := catalog.AnthropicClientID(catalog.ClientModelID(catalog.OpenCodeFreeTemplate, "beam-free"), nil)
	pair, err := proxy.New(proxy.Options{
		Host: proxy.HostAnthropicAPI, Upstream: vendor.URL,
		DataPlaneURL: "http://" + dataPlane, Token: "token", Authority: authority,
		Routes: func(string) bool { return true }, DataPlaneKey: func(string) string { return dataPlaneToken },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := pair.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); pair.Wait() })
	proxyURL, err := url.Parse("http://relo:token@" + pair.Addr())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(authority.Certificate())
	client := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(proxyURL), TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}}
	body := `{"model":"` + model + `","max_tokens":32,"stream":false,"system":[` +
		`{"type":"text","text":"You are Claude Code, Anthropic's official CLI for Claude."},` +
		`{"type":"text","text":"Review the change."}],` +
		`"messages":[{"role":"user","content":[{"type":"text","text":"Read notes.md."},` +
		`{"type":"tool_result","tool_use_id":"call_zen_1","content":"hello"}]}],` +
		`"tools":[{"name":"Read","description":"Read a file","input_schema":{"type":"object","properties":{}}},` +
		`{"name":"ReportFindings","input_schema":{"type":"object","properties":{}}},` +
		`{"name":"ScheduleWakeup","input_schema":{"type":"object","properties":{}}},` +
		`{"name":"DeferredToolPlaceholder","input_schema":{"type":"object","properties":{}},"defer_loading":true}],` +
		`"tool_choice":{"type":"tool","name":"Read"},"thinking":{"type":"enabled","budget_tokens":1024}}`
	var envBodies []map[string]any
	for _, entry := range []struct {
		name string
		send func() (*http.Response, error)
	}{
		{name: "data plane", send: func() (*http.Response, error) {
			request, err := http.NewRequest(http.MethodPost, "http://"+dataPlane+"/v1/messages", strings.NewReader(body))
			if err != nil {
				return nil, err
			}
			request.Header.Set("Authorization", "Bearer "+dataPlaneToken)
			request.Header.Set("Content-Type", "application/json")
			return http.DefaultClient.Do(request)
		}},
		{name: "proxy", send: func() (*http.Response, error) {
			request, err := http.NewRequest(http.MethodPost, "https://"+proxy.HostAnthropicAPI+"/v1/messages", strings.NewReader(body))
			if err != nil {
				return nil, err
			}
			request.Header.Set("Authorization", "Bearer vendor-token")
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("User-Agent", "claude-cli/2.1.335")
			return client.Do(request)
		}},
	} {
		t.Run(entry.name, func(t *testing.T) {
			response, err := entry.send()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = response.Body.Close() }()
			answer, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK || !strings.Contains(string(answer), "It says hello") {
				t.Fatalf("status = %d, body = %s", response.StatusCode, answer)
			}
			envBodies = append(envBodies, gateway.last.body)
		})
	}
	for _, key := range []string{"messages", "tools", "tool_choice", "max_tokens", "stream"} {
		if !reflect.DeepEqual(envBodies[0][key], envBodies[1][key]) {
			t.Fatalf("%s differs between direct and proxy requests", key)
		}
	}
	if !zenCarriesResult(gateway.last, "call_zen_1", "hello") {
		t.Fatalf("upstream messages = %v, want the result bound to its call", gateway.last.body["messages"])
	}
	if !zenPromptSatisfiesGate(envBodies[0]) || !zenDeclares(zenItems(envBodies[0]["tools"]), "read") ||
		!zenDeclares(zenItems(envBodies[0]["tools"]), "report_findings") ||
		!zenDeclares(zenItems(envBodies[0]["tools"]), "schedule_wakeup") ||
		!zenDeclares(zenItems(envBodies[0]["tools"]), "deferred_tool_placeholder") ||
		zenField(envBodies[0]["tool_choice"], "function") == nil {
		t.Fatalf("upstream request = %+v, want the gateway gates and client choice preserved", envBodies[0])
	}
	if !strings.Contains(zenContentText(zenField(zenItems(envBodies[0]["messages"])[0], "content")), "Review the change.") {
		t.Fatalf("upstream system prompt = %v, want the client's task preserved", envBodies[0]["messages"])
	}
	if gateway.last.body["max_tokens"] != float64(32) {
		t.Fatalf("max_tokens = %v, want the client's smaller ceiling kept", gateway.last.body["max_tokens"])
	}
	if gateway.last.path != "/v1/chat/completions" {
		t.Fatalf("path = %q, want the model's chat wire", gateway.last.path)
	}
}

func TestZenPromptAndReadGatesRejectUnadaptedTurns(t *testing.T) {
	gateway := newZenGateway(t, zenChatStream)
	gateway.enforcePromptGate = true
	body := map[string]any{"stream": true}
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Set("Authorization", "Bearer public")
	request.Header.Set("User-Agent", "opencode/latest/2.0.27/cli")
	request.Header.Set("x-opencode-client", "cli")
	request.Header.Set("x-opencode-project", "project")
	request.Header.Set("x-opencode-session", "ses_123456789ffaAbCdEfGhIjKlMn")
	request.Header.Set("x-opencode-request", "msg_123456789abcAbCdEfGhIjKlMn")
	for _, entry := range []struct {
		prompt  string
		tool    string
		refused bool
	}{
		{"", "", true},
		{"", "read", true},
		{"<env>\nWorking directory: /client\n</env>", "", true},
		{"<env>\nWorking directory: /client\n</env>", "Read", true},
		{"<env>\nWorking directory: /client\n</env>", "read", false},
	} {
		body["messages"] = []any{map[string]any{"role": "system", "content": entry.prompt}}
		body["tools"] = []any{map[string]any{"name": entry.tool}}
		if got := gateway.zenRefusal(request, body) != ""; got != entry.refused {
			t.Fatalf("prompt=%q tool=%q refused=%v", entry.prompt, entry.tool, got)
		}
	}

}

// zenContentText returns the text carried by a content field, which travels
// either as a string or as a list of parts.
func zenContentText(content any) string {
	switch value := content.(type) {
	case string:
		return value
	case []any:
		var text strings.Builder
		for _, part := range value {
			if part, ok := part.(map[string]any); ok && part["type"] == "text" {
				text.WriteString(zenField(part, "text").(string))
			}
		}
		return text.String()
	}
	return ""
}

// startZenFreeDaemon runs a daemon whose only connection is the keyless Zen
// lane, which is what makes the template's own policy the only policy in play.
func startZenFreeDaemon(t *testing.T, upstreamURL string, models ...zenFreeModel) daemon {
	t.Helper()
	return startDaemonSeeded(t, seed{
		Provider: sqlite.ProviderRow{
			ID: catalog.OpenCodeFreeTemplate, TemplateID: catalog.OpenCodeFreeTemplate,
			Origin: string(catalog.OriginTemplate), Label: "OpenCode Zen Free",
			Auth: string(catalog.AuthNone), KeyHeader: string(catalog.KeyHeaderNone),
			APIFormat: string(catalog.FormatOpenAIChat), BaseURL: upstreamURL + "/v1",
			ModelsFormat: string(catalog.ModelsOpenAI), ModelsSource: "listing",
			Enabled: true, Rank: 100, PoolStrategy: sqlite.StrategyLeastLoaded,
		},
		Format:    catalog.FormatOpenAIChat,
		ModelRows: zenFreeModelRows(models),
	})
}

// zenFreeModelRows renders the stored rows a discovery writes, so a test can
// seed the exact state discovery and a refresh both produce.
func zenFreeModelRows(models []zenFreeModel) []seedModel {
	rows := make([]seedModel, 0, len(models))
	for _, model := range models {
		format := model.Format
		if format == "" {
			format = catalog.FormatOpenAIChat
		}
		rows = append(rows, seedModel{ID: model.ID, Format: format})
	}
	return rows
}
