package anthropic_test

import (
	"testing"

	"github.com/jonaskahn/relo/internal/adapters/wire"
	"github.com/jonaskahn/relo/internal/inference"
)

func cachedBlocks(t *testing.T, body map[string]any) (marked, total int) {
	t.Helper()
	messages, _ := body["messages"].([]any)
	for _, message := range messages {
		blocks, _ := message.(map[string]any)["content"].([]any)
		for _, block := range blocks {
			total++
			if _, ok := block.(map[string]any)["cache_control"]; ok {
				marked++
			}
		}
	}
	return marked, total
}

func TestClaudeLoginMarksTheLastMessageForTheCache(t *testing.T) {
	request := canonicalRequest(true)
	request.Messages = append(request.Messages,
		inference.Message{Role: inference.RoleAssistant, Content: []inference.ContentPart{{Type: inference.ContentTypeText, Text: "hi"}}},
		inference.Message{Role: inference.RoleUser, Content: []inference.ContentPart{{Type: inference.ContentTypeText, Text: "again"}}},
	)

	t.Run("a subscription request ends on one default-TTL breakpoint", func(t *testing.T) {
		body := encodeBody(t, request, wire.CodecOpts{CredentialRef: "oauth-token", AuthMethod: "oauth"})
		marked, total := cachedBlocks(t, body)
		if marked != 1 || total != 3 {
			t.Fatalf("marked = %d of %d blocks, want exactly one", marked, total)
		}
		messages := body["messages"].([]any)
		last := messages[len(messages)-1].(map[string]any)["content"].([]any)
		control, _ := last[len(last)-1].(map[string]any)["cache_control"].(map[string]any)
		if control["type"] != "ephemeral" || control["ttl"] != nil {
			t.Fatalf("last block cache_control = %v, want ephemeral without a ttl", control)
		}
	})

	t.Run("a keyed request is left as the client wrote it", func(t *testing.T) {
		body := encodeBody(t, request, wire.CodecOpts{CredentialRef: "sk-key", AuthMethod: "api_key"})
		if marked, _ := cachedBlocks(t, body); marked != 0 {
			t.Fatalf("marked = %d blocks, want none", marked)
		}
	})
}
