//go:build linux

package ostrust_test

import (
	"context"
	"os/exec"
	"testing"

	"github.com/jonaskahn/relo/internal/adapters/ostrust"
	"github.com/jonaskahn/relo/internal/adapters/proxy"
)

func TestLinuxManualImportWithRealNSS(t *testing.T) {
	if _, err := exec.LookPath("certutil"); err != nil {
		t.Skip("requires NSS certutil")
	}
	home := t.TempDir()
	authority, err := proxy.LoadOrCreateAuthority(t.TempDir(), proxy.InterceptHosts...)
	if err != nil {
		t.Fatal(err)
	}
	root := ostrust.Root{PEM: authority.PEM(), CommonName: proxy.CommonName, SHA256: authority.SHA256()}
	steps := ostrust.Manual("linux", root, authority.CAPathFile())
	if output, err := runInstall(t, steps.Install, home, "/usr/bin:/bin"); err != nil {
		t.Fatalf("manual import: %v (%s)", err, output)
	}
	if output, err := runInstall(t, steps.Check, home, "/usr/bin:/bin"); err != nil {
		t.Fatalf("manual check: %v (%s)", err, output)
	}
	store := ostrust.New("linux", home, nil)
	if got := store.Inspect(context.Background(), root); got != ostrust.Trusted {
		t.Fatalf("manual import inspection = %s, want trusted", got)
	}
	if err := store.Untrust(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	home = t.TempDir()
	store = ostrust.New("linux", home, nil)
	if err := store.Trust(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	if got := store.Inspect(context.Background(), root); got != ostrust.Trusted {
		t.Fatalf("automatic import inspection = %s, want trusted", got)
	}
	command := exec.Command("certutil", "-d", "sql:"+home+"/.pki/nssdb", "-M", "-n", root.CommonName, "-t", ",,")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("remove trust flags: %v (%s)", err, output)
	}
	if got := store.Inspect(context.Background(), root); got != ostrust.Untrusted {
		t.Fatalf("certificate without trust flags = %s, want untrusted", got)
	}
}
