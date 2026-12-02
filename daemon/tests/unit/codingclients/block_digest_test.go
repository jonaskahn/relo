package codingclients_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/adapters/codingclients"
)

type blockCase struct {
	kind      string
	existing  string
	merge     func(existing, base string, models []codingclients.ModelRef) (string, error)
	strip     func(merged string) (string, error)
	unrelated func(merged string) string
	json      bool
}

func jsonKey(merged string) string { return strings.Replace(merged, "{", `{"note":"kept",`, 1) }

func yamlKey(merged string) string { return "extra_setting: kept\n" + merged }

func yamlItem(merged string) string { return merged + "- id: other-item\n  config:\n    note: kept\n" }

func blockCases() []blockCase {
	catalog := func(kind string) func(string, string, []codingclients.ModelRef) (string, error) {
		return func(existing, base string, models []codingclients.ModelRef) (string, error) {
			return codingclients.MergeKind(kind, existing, base, models)
		}
	}
	provider := func(id string) func(string) (string, error) {
		return func(merged string) (string, error) { return codingclients.StripProvider(id, merged) }
	}
	kindStrip := func(kind string) func(string) (string, error) {
		return func(merged string) (string, error) { return codingclients.StripKind(kind, merged) }
	}
	cases := []blockCase{
		{kind: codingclients.FilePi, existing: `{"theme":"dark"}` + "\n", unrelated: jsonKey, json: true},
		{kind: codingclients.FileZCode, existing: `{"providers":{"other":{}}}` + "\n", unrelated: jsonKey, json: true},
		{kind: codingclients.FileClineProviders, existing: `{"providers":{"openai":{"settings":{}}}}` + "\n", unrelated: jsonKey, json: true},
		{kind: codingclients.FileClineModels, existing: "", unrelated: jsonKey, json: true},
		{kind: codingclients.FileOMP, existing: "theme: dark\nproviders:\n  openai:\n    api: openai\n", unrelated: yamlKey},
		{kind: codingclients.FileMCode, existing: "editor: nano\n", unrelated: yamlKey},
		{kind: codingclients.FileRaycast, existing: "providers:\n  - id: openai\n    name: OpenAI\n", unrelated: yamlKey},
		{kind: codingclients.FileDSH, existing: "- id: other\n  config:\n    providers:\n      openai:\n        baseURL: http://example\n", unrelated: yamlItem},
		{kind: codingclients.FileDSHHeadless, existing: "- id: other\n  config:\n    note: kept\n", unrelated: yamlItem},
		{kind: codingclients.FileDSHDesktop, existing: "- id: other\n  config:\n    note: kept\n", unrelated: yamlItem},
		{kind: codingclients.FileKimi, existing: "[providers.other]\nbase_url = \"http://example\"\n", unrelated: func(merged string) string {
			return merged + "\n[providers.extra]\nbase_url = \"http://example\"\n"
		}},
		{kind: codingclients.FileCodeBuddy, existing: `{"availableModels":["user-model"],"models":[{"id":"user-model","vendor":"Someone"}]}` + "\n", unrelated: jsonKey, json: true},
		{kind: codingclients.FileWorkBuddy, existing: `[{"id":"user-model","vendor":"Someone"}]` + "\n", unrelated: func(merged string) string {
			return strings.Replace(merged, "[", `[{"id":"user-added","vendor":"Someone"},`, 1)
		}, json: true},
	}
	for index := range cases {
		cases[index].merge = catalog(cases[index].kind)
		cases[index].strip = kindStrip(cases[index].kind)
	}
	return append(cases,
		blockCase{
			kind: codingclients.FileOpenCode, existing: `{"theme":"dark"}` + "\n", unrelated: jsonKey, json: true,
			merge: func(existing, base string, models []codingclients.ModelRef) (string, error) {
				return codingclients.MergeOpenCode(existing, base, models)
			},
			strip: provider(codingclients.ClientOpenCode),
		},
		blockCase{
			kind: codingclients.FileOpenClaw, existing: `{"gateway":{"port":1}}` + "\n", unrelated: jsonKey, json: true,
			merge: func(existing, base string, models []codingclients.ModelRef) (string, error) {
				return codingclients.MergeOpenClaw(existing, base, models)
			},
			strip: provider(codingclients.ClientOpenClaw),
		},
		blockCase{
			kind: codingclients.FileHermes, existing: "model:\n  default: x\n", unrelated: yamlKey,
			merge: func(existing, base string, models []codingclients.ModelRef) (string, error) {
				return codingclients.MergeHermes(existing, base, models)
			},
			strip: provider(codingclients.ClientHermes),
		},
	)
}

func digestOf(t *testing.T, kind, content string) string {
	t.Helper()
	digest, ok := codingclients.BlockDigest(kind, content)
	if !ok || digest == "" {
		t.Fatalf("BlockDigest(%s) found no block in:\n%s", kind, content)
	}
	return digest
}

// TestBlockDigestFollowsOnlyReloBlock walks every kind that shares its file
// with the operator: an edit elsewhere keeps the digest, a change to Relo's own
// entry moves it, and a file without the block has none.
func TestBlockDigestFollowsOnlyReloBlock(t *testing.T) {
	base := "http://127.0.0.1:10201"
	models := []codingclients.ModelRef{{ID: "relo-openai-gpt-4o", Name: "GPT-4o"}}
	moved := []codingclients.ModelRef{{ID: "relo-openai-gpt-5", Name: "GPT-5"}}
	for _, testCase := range blockCases() {
		t.Run(testCase.kind, func(t *testing.T) {
			merged, err := testCase.merge(testCase.existing, base, models)
			if err != nil {
				t.Fatalf("merge error = %v", err)
			}
			want := digestOf(t, testCase.kind, merged)

			if got := digestOf(t, testCase.kind, testCase.unrelated(merged)); got != want {
				t.Fatalf("digest moved after an edit outside the block:\n%s", testCase.unrelated(merged))
			}
			// Some blocks carry only the address and no models, so the entry moves
			// on both.
			other, err := testCase.merge(testCase.existing, "http://127.0.0.1:20201", moved)
			if err != nil {
				t.Fatalf("merge (moved entry) error = %v", err)
			}
			if digestOf(t, testCase.kind, other) == want {
				t.Fatalf("digest did not move when Relo's entry changed:\n%s", other)
			}
			if testCase.json {
				var indented bytes.Buffer
				if err := json.Indent(&indented, []byte(merged), "", "      "); err != nil {
					t.Fatalf("indent: %v", err)
				}
				if got := digestOf(t, testCase.kind, indented.String()); got != want {
					t.Fatalf("digest moved after a reformat:\n%s", indented.String())
				}
			}
			stripped, err := testCase.strip(merged)
			if err != nil {
				t.Fatalf("strip error = %v", err)
			}
			if digest, ok := codingclients.BlockDigest(testCase.kind, stripped); ok {
				t.Fatalf("BlockDigest() = %q on a file without Relo's block:\n%s", digest, stripped)
			}
		})
	}
}

func TestBlockDigestIsAbsentForAFileReloOwnsWhole(t *testing.T) {
	if digest, ok := codingclients.BlockDigest("key", "rlo_ak_secret\n"); ok {
		t.Fatalf("BlockDigest(key) = %q, want none for a file Relo owns whole", digest)
	}
}

func TestCodexBlockDigestFollowsOnlyTheManagedBlock(t *testing.T) {
	base := "http://127.0.0.1:10201"
	helper := "/relo/key-helper"
	merged, err := codingclients.MergeCodexConfig("approval_policy = \"never\"\n", base, "/relo/catalog.json", helper, false)
	if err != nil {
		t.Fatalf("MergeCodexConfig() error = %v", err)
	}
	want, ok := codingclients.CodexBlockDigest(merged)
	if !ok {
		t.Fatalf("CodexBlockDigest() found no block in:\n%s", merged)
	}
	elsewhere := "sandbox_mode = \"workspace-write\"\n" + merged + "\n[projects.\"/work\"]\ntrust_level = \"trusted\"\n"
	if got, _ := codingclients.CodexBlockDigest(elsewhere); got != want {
		t.Fatalf("digest moved after an edit outside the block:\n%s", elsewhere)
	}
	inside := strings.Replace(merged, `name = "Relo"`, `name = "Mine"`, 1)
	if got, _ := codingclients.CodexBlockDigest(inside); got == want {
		t.Fatalf("digest did not move after an edit inside the block:\n%s", inside)
	}
	reselected := strings.Replace(merged, `model_provider = "relo"`, `model_provider = "other"`, 1)
	if got, _ := codingclients.CodexBlockDigest(reselected); got == want {
		t.Fatalf("digest did not move when model_provider left Relo:\n%s", reselected)
	}
	if digest, ok := codingclients.CodexBlockDigest("approval_policy = \"never\"\n"); ok {
		t.Fatalf("CodexBlockDigest() = %q on a file without the block", digest)
	}
}

func TestClaudeSettingsBlockDigestFollowsOnlyReloKeys(t *testing.T) {
	base := "http://127.0.0.1:10202"
	helper := "/relo/key-helper"
	merged, err := codingclients.MergeClaudeSettings(`{"model":"opus"}`+"\n", base, helper, true)
	if err != nil {
		t.Fatalf("MergeClaudeSettings() error = %v", err)
	}
	want, ok := codingclients.ClaudeSettingsBlockDigest(merged, helper)
	if !ok {
		t.Fatalf("ClaudeSettingsBlockDigest() found no block in:\n%s", merged)
	}
	elsewhere := strings.Replace(strings.Replace(merged, `"opus"`, `"sonnet"`, 1), "{", `{"theme":"dark",`, 1)
	if got, _ := codingclients.ClaudeSettingsBlockDigest(elsewhere, helper); got != want {
		t.Fatalf("digest moved after an edit outside Relo's keys:\n%s", elsewhere)
	}
	moved := strings.Replace(merged, base, "http://example.test", 1)
	if got, _ := codingclients.ClaudeSettingsBlockDigest(moved, helper); got == want {
		t.Fatalf("digest did not move after the gateway address changed:\n%s", moved)
	}
	own := strings.Replace(merged, helper, "/operator/own-helper", 1)
	withoutHelper, ok := codingclients.ClaudeSettingsBlockDigest(own, helper)
	if !ok || withoutHelper == want {
		t.Fatalf("digest = %q ok = %v, want Relo's helper to count and the operator's own not to", withoutHelper, ok)
	}
	other := strings.Replace(own, "/operator/own-helper", "/operator/another-helper", 1)
	if got, _ := codingclients.ClaudeSettingsBlockDigest(other, helper); got != withoutHelper {
		t.Fatalf("digest moved after the operator's own helper changed:\n%s", other)
	}
	if digest, ok := codingclients.ClaudeSettingsBlockDigest(`{"model":"opus"}`, helper); ok {
		t.Fatalf("ClaudeSettingsBlockDigest() = %q on settings with none of Relo's keys", digest)
	}
}

// TestBlockDigestIsAbsentForAFileItCannotRead keeps a hand-broken file from
// yielding a digest: the caller then keeps its whole-file digest.
func TestBlockDigestIsAbsentForAFileItCannotRead(t *testing.T) {
	const fence = "# >>> relo (managed) >>>\nname: [unclosed\n# <<< relo (managed) <<<\n"
	for _, testCase := range []struct{ name, kind, content string }{
		{"omp yaml", codingclients.FileOMP, "providers: [unclosed\n"},
		{"mcode yaml", codingclients.FileMCode, "editor: [unclosed\n"},
		{"raycast yaml", codingclients.FileRaycast, "providers: [unclosed\n"},
		{"hermes fenced yaml", codingclients.FileHermes, fence},
		{"dsh yaml", codingclients.FileDSH, "- [unclosed\n"},
		{"dsh rows without a map", codingclients.FileDSH, "- just-text\n"},
		{"dsh providers not a map", codingclients.FileDSH, "- id: llm-pi-ai\n  config:\n    providers: oops\n"},
		{"codebuddy json", codingclients.FileCodeBuddy, "{"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if digest, ok := codingclients.BlockDigest(testCase.kind, testCase.content); ok {
				t.Fatalf("BlockDigest(%s) = %q on an unreadable file:\n%s", testCase.kind, digest, testCase.content)
			}
		})
	}
}

func TestCodexBlockDigestIsAbsentForUnreadableTOML(t *testing.T) {
	merged, err := codingclients.MergeCodexConfig("", "http://127.0.0.1:10201", "/relo/catalog.json", "/relo/key-helper", false)
	if err != nil {
		t.Fatalf("MergeCodexConfig() error = %v", err)
	}
	broken := merged + "\n[unclosed\n"
	if digest, ok := codingclients.CodexBlockDigest(broken); ok {
		t.Fatalf("CodexBlockDigest() = %q on a file that is not TOML:\n%s", digest, broken)
	}
}

func TestClaudeSettingsBlockDigestIsAbsentForUnreadableSettings(t *testing.T) {
	for name, content := range map[string]string{
		"not json":          "{",
		"env not an object": `{"env":"oops"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if digest, ok := codingclients.ClaudeSettingsBlockDigest(content, "/relo/key-helper"); ok {
				t.Fatalf("ClaudeSettingsBlockDigest() = %q on %s", digest, content)
			}
		})
	}
}
