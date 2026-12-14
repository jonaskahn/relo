package templates

import (
	"testing"

	"github.com/jonaskahn/relo/internal/catalog"
)

func TestExperientialTemplateUsesChatAndModelListing(t *testing.T) {
	template, found := Get("experiential", nil)
	if !found {
		t.Fatal("Experiential Labs template missing without models.dev")
	}
	if template.Label != "Experiential Labs" || template.Kind != KindKey || template.Origin != catalog.OriginTemplate {
		t.Fatalf("unexpected template identity: %+v", template)
	}
	if template.Auth != catalog.AuthAPIKey || template.KeyHeader != catalog.KeyHeaderBearer {
		t.Fatal("template must authenticate with a bearer API key")
	}
	if template.DefaultBaseURL != "https://api.experientiallabs.ai/v1" || template.DefaultFormat != catalog.FormatOpenAIChat {
		t.Fatal("template must use the Experiential Chat Completions endpoint")
	}
	if template.ModelsSource != "listing" || template.ModelsFormat != catalog.ModelsOpenAI {
		t.Fatal("template must discover the upstream model roster")
	}
	option, found := template.FormatOption(catalog.FormatOpenAIChat)
	if !found || option.DefaultBaseURL != template.DefaultBaseURL || option.KeyHeader != template.KeyHeader || option.ModelsFormat != template.ModelsFormat {
		t.Fatalf("unexpected chat option: %+v", option)
	}
	if template.DocURL != "https://docs.experientiallabs.ai/docs/chat-completions" {
		t.Fatalf("documentation URL = %q", template.DocURL)
	}
}
