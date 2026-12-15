package templates

import (
	"testing"

	"github.com/jonaskahn/relo/internal/catalog"
)

func TestOpenKodoTemplateOffersChatResponsesAndMessages(t *testing.T) {
	template, found := Get("openkodo", nil)
	if !found {
		t.Fatal("OpenKodo template missing without models.dev")
	}
	if template.Label != "OpenKodo" || template.Kind != KindKey || template.Origin != catalog.OriginTemplate {
		t.Fatalf("unexpected template identity: %+v", template)
	}
	if template.Auth != catalog.AuthAPIKey || template.KeyHeader != catalog.KeyHeaderBearer {
		t.Fatal("template must authenticate with a bearer API key")
	}
	if template.DefaultBaseURL != "https://api.openkodo.ai/v1" || template.DefaultFormat != catalog.FormatOpenAIChat {
		t.Fatal("template must default to the OpenKodo Chat Completions endpoint")
	}
	if template.ModelsSource != "listing" || template.ModelsFormat != catalog.ModelsOpenAI {
		t.Fatal("template must discover the upstream model roster from the OpenAI-shaped listing")
	}
	if template.DocURL != "https://openkodo.ai/docs/api" {
		t.Fatalf("documentation URL = %q", template.DocURL)
	}
	if len(template.AvailableFormats) != 3 {
		t.Fatalf("format options = %d, want chat, responses, and messages", len(template.AvailableFormats))
	}
	options := []struct {
		format  catalog.APIFormat
		keyHdr  catalog.KeyHeader
		baseURL string
	}{
		{catalog.FormatOpenAIChat, catalog.KeyHeaderBearer, "https://api.openkodo.ai/v1"},
		{catalog.FormatOpenAIResp, catalog.KeyHeaderBearer, "https://api.openkodo.ai/v1"},
		// The Messages codec appends /messages to the base, so the base keeps /v1.
		{catalog.FormatAnthropic, catalog.KeyHeaderXApiKey, "https://api.openkodo.ai/v1"},
	}
	for _, want := range options {
		option, found := template.FormatOption(want.format)
		if !found {
			t.Fatalf("format %s not offered", want.format)
		}
		if option.DefaultBaseURL != want.baseURL || option.KeyHeader != want.keyHdr || option.ModelsFormat != catalog.ModelsOpenAI {
			t.Errorf("format %s option = %+v", want.format, option)
		}
	}
}
