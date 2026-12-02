// Block digest: the fingerprint of the part of a client file that is Relo's, so
// an edit elsewhere in the file never reads as a change to Relo's block.
package codingclients

import (
	"encoding/json"
	"strings"

	"gopkg.in/yaml.v3"
)

// BlockDigest fingerprints Relo's block in a provider or catalog file. The
// block is normalised before it is hashed, so an editor that reformats the file
// keeps the digest. ok is false for a file Relo owns whole and for one with no
// block Relo can read; the caller then keeps its whole-file digest.
func BlockDigest(kind, existing string) (string, bool) {
	block, ok := reloBlock(kind, existing)
	if !ok {
		return "", false
	}
	return Digest(block), true
}

// CodexBlockDigest fingerprints what Relo owns in a Codex configuration: its
// managed block and the model_provider selection. The rest is the operator's.
func CodexBlockDigest(content string) (string, bool) {
	block, found := CodexBlockOf(content)
	if !found {
		return "", false
	}
	document, err := decodeTOML(content)
	if err != nil {
		return "", false
	}
	provider, _ := document["model_provider"].(string)
	return Digest(block + "model_provider=" + provider), true
}

// ClaudeSettingsBlockDigest fingerprints what Relo owns in Claude Code's
// settings: the gateway address and discovery switch, the intercept keys of
// proxy mode, and the key helper when it is Relo's own. The operator's own
// helper and the personal model choice are not part of it.
func ClaudeSettingsBlockDigest(content, helperPath string) (string, bool) {
	document, err := decodeSettings(content)
	if err != nil {
		return "", false
	}
	env, err := settingsEnv(document)
	if err != nil {
		return "", false
	}
	owned := map[string]any{}
	for _, key := range []string{"ANTHROPIC_BASE_URL", ClaudeGatewayDiscoveryEnv, ProxyEnvHTTPS, ProxyEnvCA} {
		if value, found := env[key]; found {
			owned[key] = value
		}
	}
	if helper, _ := document["apiKeyHelper"].(string); helper != "" && helper == helperPath {
		owned["apiKeyHelper"] = helper
	}
	if len(owned) == 0 {
		return "", false
	}
	encoded, err := json.Marshal(owned)
	if err != nil {
		return "", false
	}
	return Digest(string(encoded)), true
}

func reloBlock(kind, existing string) (string, bool) {
	switch kind {
	case FilePi, FileZCode, FileClineProviders, FileClineModels:
		return jsonBlock(existing, []string{"providers", reloProviderID})
	case FileOpenClaw:
		return jsonBlock(existing, []string{"models", "providers", reloProviderID})
	case FileOpenCode:
		return openCodeBlock(existing)
	case FileOMP:
		return yamlBlock(existing, "providers")
	case FileMCode:
		return yamlBlock(existing, "")
	case FileHermes:
		return hermesFenceBlock(existing)
	case FileDSH, FileDSHDesktop:
		return dshBlock(existing, false)
	case FileDSHHeadless:
		return dshBlock(existing, true)
	case FileRaycast:
		return raycastBlock(existing)
	case FileKimi:
		section := strings.TrimSpace(tomlSection(existing, "[providers.relo]"))
		return section, section != ""
	case FileCodeBuddy, FileWorkBuddy:
		return codeBuddyBlock(existing)
	default:
		return "", false
	}
}

func jsonBlock(existing string, path []string) (string, bool) {
	raw, found, err := jsonRaw(existing, path)
	if err != nil || !found {
		return "", false
	}
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return "", false
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err == nil
}

func openCodeBlock(existing string) (string, bool) {
	parts := make([]string, 0, 2)
	for _, path := range [][]string{{"provider", reloProviderID}, {"providers", reloProviderID}} {
		if block, found := jsonBlock(existing, path); found {
			parts = append(parts, strings.Join(path, ".")+"="+block)
		}
	}
	return strings.Join(parts, "\n"), len(parts) > 0
}

func yamlBlock(existing, parent string) (string, bool) {
	var document map[string]any
	if yaml.Unmarshal([]byte(existing), &document) != nil {
		return "", false
	}
	holder := document
	if parent != "" {
		holder, _ = document[parent].(map[string]any)
	}
	return yamlText(holder[reloProviderID])
}

func yamlText(value any) (string, bool) {
	if value == nil {
		return "", false
	}
	encoded, err := yaml.Marshal(value)
	return string(encoded), err == nil
}

func hermesFenceBlock(existing string) (string, bool) {
	fenced, found := hermesFenceEntry(existing)
	if !found {
		return "", false
	}
	var value any
	if yaml.Unmarshal([]byte(fenced), &value) != nil {
		return "", false
	}
	return yamlText(value)
}

func dshBlock(existing string, withDefault bool) (string, bool) {
	document, err := dshDocument(existing)
	if err != nil {
		return "", false
	}
	block := map[string]any{}
	for _, item := range document {
		row, _ := item.(map[string]any)
		switch {
		case row == nil:
		case row["id"] == dshPatchItem:
			providers, err := dshProviders(row)
			if err != nil {
				return "", false
			}
			if entry, found := providers[reloProviderID]; found {
				block["provider"] = entry
			}
		// The headless profile's default-model item is Relo's too: it writes and
		// checks it beside the provider entry.
		case withDefault && row["id"] == dshDefaultItem:
			block["default"] = row[dshConfigPath]
		}
	}
	if block["provider"] == nil {
		return "", false
	}
	return yamlText(block)
}

func raycastBlock(existing string) (string, bool) {
	var document map[string]any
	if yaml.Unmarshal([]byte(existing), &document) != nil {
		return "", false
	}
	items, _ := document["providers"].([]any)
	for _, item := range items {
		row, _ := item.(map[string]any)
		if row["id"] == reloProviderID {
			return yamlText(row)
		}
	}
	return "", false
}

func codeBuddyBlock(existing string) (string, bool) {
	_, entries, err := codeBuddyDocument(existing)
	if err != nil {
		return "", false
	}
	relo := codeBuddyReloEntries(entries)
	if len(relo) == 0 {
		return "", false
	}
	encoded, ok := codeBuddyComparable(relo)
	return string(encoded), ok
}
