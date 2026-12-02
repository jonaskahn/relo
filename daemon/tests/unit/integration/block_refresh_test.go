package integration_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/application/integration"
)

// movablePlane serves the data plane on a port a test can move, which is what
// leaves Relo's block stale without anyone editing the file.
func movablePlane(port *int) func(string) string {
	return func(protocol string) string {
		switch protocol {
		case "openai":
			return fmt.Sprintf("http://127.0.0.1:%d", *port)
		case "anthropic":
			return fmt.Sprintf("http://127.0.0.1:%d", *port+1)
		default:
			return ""
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestRefreshHealsAnOutdatedBlockBesideAnUnrelatedEdit is the case that raised
// Repair for an edit Relo has no business with: the block is only old, and the
// operator changed something else in the same file.
func TestRefreshHealsAnOutdatedBlockBesideAnUnrelatedEdit(t *testing.T) {
	h, path, _ := outdatedPi(t)
	ctx := context.Background()
	writeFile(t, path, strings.Replace(readFile(t, path), "{", `{"note":"kept",`, 1))

	file := piFile(t, h)
	view, err := h.manager.Inspect(ctx, "pi")
	if err != nil {
		t.Fatalf("Inspect(pi) error = %v", err)
	}
	if file.Drifted || !file.Outdated {
		t.Fatalf("file = %+v, want outdated and not drifted", file)
	}
	if reasonOfFound(view, integration.ReasonFileChanged) || view.State != integration.StateOn {
		t.Fatalf("view = %+v, want no file_changed and the state on", view)
	}
	if err := h.manager.RefreshOutdatedFiles(ctx, "pi", "rlo_ak_test"); err != nil {
		t.Fatalf("RefreshOutdatedFiles() error = %v", err)
	}
	refreshed := readFile(t, path)
	if !strings.Contains(refreshed, "relo-b-two") || !strings.Contains(refreshed, `"note":"kept"`) {
		t.Fatalf("catalog = %s, want the new model and the operator's key", refreshed)
	}
	if file := piFile(t, h); file.Outdated || file.Drifted {
		t.Fatalf("file = %+v after the refresh, want current", file)
	}
}

// TestEditInsideTheBlockStaysDriftedBesideAnUnrelatedEdit keeps the protection:
// a hand edit of Relo's own entry is not Relo's to overwrite, whatever else
// changed in the file.
func TestEditInsideTheBlockStaysDriftedBesideAnUnrelatedEdit(t *testing.T) {
	h, path, _ := outdatedPi(t)
	edited := strings.Replace(readFile(t, path), "relo-a-one", "relo-hand-edited", 1)
	writeFile(t, path, strings.Replace(edited, "{", `{"note":"kept",`, 1))
	if file := piFile(t, h); !file.Drifted || file.Outdated {
		t.Fatalf("file = %+v, want drifted", file)
	}
}

// TestRecordFromBeforeBlockDigestsStillRefreshes covers an upgrade: the record
// holds the whole file's digest, which holds while the file is unedited, and
// the first refresh replaces it with the block's.
func TestRecordFromBeforeBlockDigestsStillRefreshes(t *testing.T) {
	h, path, models := outdatedPi(t)
	ctx := context.Background()
	files, err := h.store.Files(ctx, "pi")
	if err != nil {
		t.Fatalf("Files(pi) error = %v", err)
	}
	for _, file := range files {
		if file.Kind == "pi-models" {
			file.Digest = h.files.Digest(readFile(t, path))
			if err := h.store.SaveFile(ctx, file); err != nil {
				t.Fatalf("SaveFile() error = %v", err)
			}
		}
	}
	if file := piFile(t, h); file.Drifted || !file.Outdated {
		t.Fatalf("file = %+v, want the old record read as outdated", file)
	}
	if err := h.manager.RefreshOutdatedFiles(ctx, "pi", "rlo_ak_test"); err != nil {
		t.Fatalf("RefreshOutdatedFiles() error = %v", err)
	}
	*models = []integration.ModelRef{{ID: "relo-c-three", Name: "Three", Connection: "C"}}
	writeFile(t, path, strings.Replace(readFile(t, path), "{", `{"note":"kept",`, 1))
	if file := piFile(t, h); file.Drifted || !file.Outdated {
		t.Fatalf("file = %+v, want the refreshed record to read an unrelated edit as outdated", file)
	}
}

func TestCodexBlockIgnoresEditsOutsideIt(t *testing.T) {
	cases := []struct {
		name         string
		edit         func(config string) string
		wantDrifted  bool
		wantOutdated bool
	}{
		{"an unrelated table", func(c string) string { return c + "\n[projects.\"/work\"]\ntrust_level = \"trusted\"\n" }, false, true},
		{"the operator's own key", func(c string) string { return "sandbox_mode = \"workspace-write\"\n" + c }, false, true},
		{"a line inside the managed block", func(c string) string { return strings.Replace(c, `name = "Relo"`, `name = "Mine"`, 1) }, true, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			port := 10201
			h := newHarness(t, movablePlane(&port))
			configPath := h.paths.CodexConfig()
			if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
				t.Fatalf("create the codex directory: %v", err)
			}
			writeFile(t, configPath, "approval_policy = \"never\"\n")
			ctx := context.Background()
			if _, err := h.manager.Enable(ctx, "codex", "rlo_ak_test"); err != nil {
				t.Fatalf("Enable(codex) error = %v", err)
			}
			port = 20201
			writeFile(t, configPath, testCase.edit(readFile(t, configPath)))
			view, err := h.manager.Inspect(ctx, "codex")
			if err != nil {
				t.Fatalf("Inspect(codex) error = %v", err)
			}
			file := fileOf(view, integration.KindCodexConfig)
			if file.Drifted != testCase.wantDrifted || file.Outdated != testCase.wantOutdated {
				t.Fatalf("file = %+v, want drifted %v outdated %v", file, testCase.wantDrifted, testCase.wantOutdated)
			}
		})
	}
}

func TestClaudeSettingsBlockIgnoresEditsOutsideIt(t *testing.T) {
	cases := []struct {
		name         string
		edit         func(settings string) string
		wantDrifted  bool
		wantOutdated bool
	}{
		{"an unrelated key", func(s string) string { return strings.Replace(s, "{", `{"theme":"dark",`, 1) }, false, true},
		{"the gateway address", func(s string) string {
			return strings.Replace(s, "http://127.0.0.1:10202", "http://example.test", 1)
		}, true, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			port := 10201
			h := newHarness(t, movablePlane(&port))
			settingsPath := h.paths.ClaudeSettings()
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatalf("create the claude directory: %v", err)
			}
			writeFile(t, settingsPath, "{\"permissions\":{\"allow\":[\"Bash(make ci)\"]}}\n")
			ctx := context.Background()
			if _, err := h.manager.Enable(ctx, "claude-code", "rlo_ak_test"); err != nil {
				t.Fatalf("Enable(claude-code) error = %v", err)
			}
			port = 20201
			writeFile(t, settingsPath, testCase.edit(readFile(t, settingsPath)))
			view, err := h.manager.Inspect(ctx, "claude-code")
			if err != nil {
				t.Fatalf("Inspect(claude-code) error = %v", err)
			}
			file := fileOf(view, integration.KindClaudeSettings)
			if file.Drifted != testCase.wantDrifted || file.Outdated != testCase.wantOutdated {
				t.Fatalf("file = %+v, want drifted %v outdated %v", file, testCase.wantDrifted, testCase.wantOutdated)
			}
		})
	}
}

// TestSavingAClaudeModelChoiceKeepsTheBlockDigest guards the preference write:
// it rewrites the settings file, and must not swap the block's digest for the
// whole file's, or the next unrelated edit would read as a drift again.
func TestSavingAClaudeModelChoiceKeepsTheBlockDigest(t *testing.T) {
	port := 10201
	h := newHarness(t, movablePlane(&port))
	settingsPath := h.paths.ClaudeSettings()
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("create the claude directory: %v", err)
	}
	writeFile(t, settingsPath, "{\"model\":\"opus\"}\n")
	ctx := context.Background()
	if _, err := h.manager.Enable(ctx, "claude-code", "rlo_ak_test"); err != nil {
		t.Fatalf("Enable(claude-code) error = %v", err)
	}
	if _, err := h.manager.WriteClaudePreferences(ctx, integration.ClaudePreferenceUpdate{Model: "claude-relo-openai--gpt-4o", Effort: "high"}); err != nil {
		t.Fatalf("WriteClaudePreferences() error = %v", err)
	}
	port = 20201
	writeFile(t, settingsPath, strings.Replace(readFile(t, settingsPath), "{", `{"theme":"dark",`, 1))
	view, err := h.manager.Inspect(ctx, "claude-code")
	if err != nil {
		t.Fatalf("Inspect(claude-code) error = %v", err)
	}
	if file := fileOf(view, integration.KindClaudeSettings); file.Drifted || !file.Outdated {
		t.Fatalf("file = %+v, want outdated and not drifted", file)
	}
}
