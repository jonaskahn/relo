package platform

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appintegration "github.com/jonaskahn/relo/internal/application/integration"
	"github.com/jonaskahn/relo/internal/catalog"
	"github.com/jonaskahn/relo/tests/testkit"
)

func TestProxyCatalogRowsCarryThePickerIDNameAndWindow(t *testing.T) {
	window := int64(400000)
	rows := proxyCatalogRows(func() []appintegration.ModelRef {
		return []appintegration.ModelRef{
			{ID: "claude-relo-openai--alpha", Name: "Alpha", ContextWindow: &window},
			{ID: "claude-reloc-cheap", Name: "Cheap"},
		}
	}, nil)()
	if len(rows) != 2 || rows[0].ID != "claude-relo-openai--alpha" || rows[0].ContextWindow != window ||
		rows[1].ID != "claude-reloc-cheap" || rows[1].ContextWindow != 0 || rows[0].Name == "" {
		t.Fatalf("rows = %+v, want one row per model with the window when known", rows)
	}
}

func TestProxyCatalogHidesOnlySubscriptionModels(t *testing.T) {
	db := testkit.OpenTestDB(t)
	testkit.CustomProvider(t, db, testkit.Upstream{
		ID: "subscription", Label: "Claude.ai", APIFormat: catalog.FormatAnthropic,
		BaseURL: "https://api.anthropic.com/v1", Auth: catalog.AuthNone,
		ModelsFormat: catalog.ModelsNone, Models: []string{"claude-sonnet-4-6"},
	})
	if _, err := db.SQL().Exec("UPDATE providers SET template_id = 'claude' WHERE id = 'subscription'"); err != nil {
		t.Fatal(err)
	}
	models := testkit.ReloadCatalog(t, db, nil)
	rows := proxyCatalogRows(func() []appintegration.ModelRef {
		return []appintegration.ModelRef{
			{ID: "claude-relo-subscription--claude-sonnet-4-6", Name: "Claude.ai"},
			{ID: "claude-relo-api--claude-sonnet-4-6", Name: "API Claude"},
			{ID: "claude-reloc-coding", Name: "Coding route"},
		}
	}, models)()
	if len(rows) != 2 || rows[0].ID != "claude-relo-api--claude-sonnet-4-6" || rows[1].ID != "claude-reloc-coding" {
		t.Fatalf("picker rows = %+v", rows)
	}
	claim := proxyRouteClaim(models)
	if claim("claude-sonnet-4-6") || !claim("claude-relo-subscription--claude-sonnet-4-6") {
		t.Fatal("native selections and existing Relo aliases must remain distinct")
	}
}

// A daemon shutdown must keep the token and certificate the client's settings
// carry; turning the integration off removes the token, and the shared root stays.
func TestAShutdownKeepsTheTokenAndCertificateButRetireRemovesTheToken(t *testing.T) {
	home := t.TempDir()
	runtime := NewProxyRuntime(ProxyRuntimeOptions{Home: home})
	target := appintegration.ProxyTarget{Host: "api.anthropic.com", DataPlaneURL: "http://127.0.0.1:1"}
	first, err := runtime.Ensure(context.Background(), "claude-code", target)
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	runtime.Stop()
	if _, running := runtime.Status("claude-code"); running {
		t.Fatal("Stop() left the intercept running")
	}
	again := NewProxyRuntime(ProxyRuntimeOptions{Home: home})
	second, err := again.Ensure(context.Background(), "claude-code", target)
	if err != nil {
		t.Fatalf("Ensure() after a restart error = %v", err)
	}
	if strings.SplitN(first.URL, "@", 2)[0] != strings.SplitN(second.URL, "@", 2)[0] || first.CAPath != second.CAPath {
		t.Fatalf("restart gave %q / %q, want the same credential and certificate", second.URL, second.CAPath)
	}
	if err := again.Retire("claude-code"); err != nil {
		t.Fatalf("Retire() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "proxy-mode", "claude-code")); !os.IsNotExist(err) {
		t.Fatalf("Retire() left the intercept's directory behind: %v", err)
	}
	if first.CAPath != filepath.Join(AuthorityDir(home), "ca.pem") {
		t.Fatalf("certificate path = %q, want the one shared root", first.CAPath)
	}
	if _, err := os.Stat(first.CAPath); err != nil {
		t.Fatalf("Retire() removed the shared root: %v", err)
	}
}

func TestTheRuntimeDropsTheClientsCatalogWhenAnInterceptStartsAndStops(t *testing.T) {
	dropped := 0
	runtime := NewProxyRuntime(ProxyRuntimeOptions{Home: t.TempDir(), Invalidate: func() { dropped++ }})
	target := appintegration.ProxyTarget{Host: "api.anthropic.com", DataPlaneURL: "http://127.0.0.1:1"}
	if _, err := runtime.Ensure(context.Background(), "claude-code", target); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if dropped != 1 {
		t.Fatalf("dropped after Ensure = %d, want 1", dropped)
	}
	if err := runtime.Retire("claude-code"); err != nil {
		t.Fatalf("Retire() error = %v", err)
	}
	if dropped != 2 {
		t.Fatalf("dropped after Retire = %d, want 2", dropped)
	}
}

// A restart keeps the port a client's open session names, and a taken port
// falls back to a new one rather than refusing to start.
func TestARestartKeepsTheInterceptsPortUnlessSomethingTookIt(t *testing.T) {
	home := t.TempDir()
	target := appintegration.ProxyTarget{Host: "api.anthropic.com", DataPlaneURL: "http://127.0.0.1:1"}
	runtime := NewProxyRuntime(ProxyRuntimeOptions{Home: home})
	first, err := runtime.Ensure(context.Background(), "claude-code", target)
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	runtime.Stop()

	again := NewProxyRuntime(ProxyRuntimeOptions{Home: home})
	second, err := again.Ensure(context.Background(), "claude-code", target)
	if err != nil {
		t.Fatalf("Ensure() after a restart error = %v", err)
	}
	if first.URL != second.URL {
		t.Fatalf("restart gave %q, want the same address %q", second.URL, first.URL)
	}
	again.Stop()

	held, err := net.Listen("tcp", strings.SplitN(first.URL, "@", 2)[1])
	if err != nil {
		t.Skipf("the port was taken before the test could hold it: %v", err)
	}
	defer func() { _ = held.Close() }()
	crowded := NewProxyRuntime(ProxyRuntimeOptions{Home: home})
	third, err := crowded.Ensure(context.Background(), "claude-code", target)
	if err != nil {
		t.Fatalf("Ensure() with the port taken error = %v", err)
	}
	defer crowded.Stop()
	if third.URL == first.URL {
		t.Fatalf("a taken port was reused: %q", third.URL)
	}
}
