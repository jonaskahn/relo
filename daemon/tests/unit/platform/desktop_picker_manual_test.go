package platform_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/adapters/codingclients"
	"github.com/jonaskahn/relo/internal/adapters/ostrust"
	"github.com/jonaskahn/relo/internal/adapters/proxy"
	appintegration "github.com/jonaskahn/relo/internal/application/integration"
)

// TestAFailedCertificateInstallLeavesTheStepsToDoItByHand pins the recovery the
// picker must offer: whatever refuses the automatic install, the enable leaves
// nothing half-done and the answer carries the user store's own instructions.
func TestAFailedCertificateInstallLeavesTheStepsToDoItByHand(t *testing.T) {
	cases := map[string]struct {
		goos  string
		setup func(rig *pickerRig)
		want  appintegration.PickerReason
	}{
		"declined on macOS": {
			goos: "darwin", setup: func(rig *pickerRig) { rig.trust.declines = true },
			want: appintegration.PickerTrustDeclined,
		},
		"no way to ask on Linux": {
			goos: "linux", setup: func(rig *pickerRig) { rig.trust.userTrustErr = ostrust.ErrUnavailable },
			want: appintegration.PickerTrustDeclined,
		},
		"generic failure on Windows": {
			goos: "windows", setup: func(rig *pickerRig) { rig.trust.userTrustErr = errors.New("no store") },
			want: appintegration.PickerTrustDeclined,
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			rig := &pickerRig{
				trust:   &fakeTrust{state: ostrust.Untrusted, untrustOK: true},
				home:    t.TempDir(),
				library: t.TempDir(),
				wired:   true, interceptUp: true,
			}
			test.setup(rig)
			picker := rig.build(t, test.goos)
			view, err := picker.Enable(context.Background())
			if reason := reasonOfError(t, err); reason != test.want {
				t.Fatalf("reason = %q, want %q", reason, test.want)
			}
			if view.Enabled || view.Armed || view.Address != "" ||
				rig.profile() != codingclients.DesktopPickerAbsent {
				t.Fatalf("view = %+v profile %s, want nothing left on", view, rig.profile())
			}
			if view.Manual == nil || view.Manual.OS != test.goos || view.Manual.Install == "" ||
				view.Manual.CertPath == "" || view.Manual.SHA256 == "" || view.Manual.DocsURL == "" {
				t.Fatalf("manual = %+v, want the steps for the user's own store", view.Manual)
			}
			// The read after a refusal is side-effect free and keeps the steps:
			// the picker reports itself off, but the operator is not left without
			// a way to finish the job.
			after := picker.View(context.Background())
			if after.Reason != appintegration.PickerOff || after.Manual == nil ||
				after.Manual.Install != view.Manual.Install {
				t.Fatalf("view after = %+v, want off with the same steps", after)
			}
		})
	}
}

// TestATrustTheOSDidNotSeeAfterwardsIsNamedAndHasItsSteps keeps the read-back
// failure in its own reason, with the same recovery as a refusal.
func TestATrustTheOSDidNotSeeAfterwardsIsNamedAndHasItsSteps(t *testing.T) {
	rig := &pickerRig{
		trust: &fakeTrust{state: ostrust.Untrusted, untrustOK: true, byHost: map[string]ostrust.State{
			proxy.HostClaudeAI: ostrust.Untrusted,
		}},
		home: t.TempDir(), library: t.TempDir(), wired: true, interceptUp: true,
	}
	picker := rig.build(t, "linux")
	view, err := picker.Enable(context.Background())
	if reason := reasonOfError(t, err); reason != appintegration.PickerTrustPending {
		t.Fatalf("reason = %q, want %q", reason, appintegration.PickerTrustPending)
	}
	if view.Enabled || view.Armed || rig.profile() != codingclients.DesktopPickerAbsent || view.Manual == nil {
		t.Fatalf("view = %+v profile %s, want nothing on and the steps offered", view, rig.profile())
	}
	if rig.trust.asked("untrust") != 1 {
		t.Fatalf("untrust asked %d times, want the trust that did not take taken back", rig.trust.asked("untrust"))
	}
}

// TestInstallingTheCertificateByHandIsWhatTheRetryNeeds is the whole point of the
// recovery: once the OS holds the trust, the same enable works and asks nothing.
func TestInstallingTheCertificateByHandIsWhatTheRetryNeeds(t *testing.T) {
	rig := &pickerRig{
		trust: &fakeTrust{state: ostrust.Untrusted, untrustOK: true, userTrustErr: ostrust.ErrUnavailable},
		home:  t.TempDir(), library: t.TempDir(), wired: true, interceptUp: true,
	}
	picker := rig.build(t, "linux")
	if _, err := picker.Enable(context.Background()); reasonOfError(t, err) != appintegration.PickerTrustDeclined {
		t.Fatalf("error = %v, want the unavailable install refused", err)
	}
	t.Cleanup(func() { _, _ = picker.Disable(context.Background()) })
	// The operator ran the instructions; the OS now holds the trust.
	rig.trust.userTrustErr = nil
	rig.trust.state = ostrust.Trusted
	view, err := picker.Enable(context.Background())
	if err != nil {
		t.Fatalf("Enable() after the manual install error = %v", err)
	}
	if !view.Enabled || !view.Armed || view.Reason != appintegration.PickerRestartRequired {
		t.Fatalf("view = %+v, want the picker on with a restart asked for", view)
	}
	// The failed attempt asked once and got nowhere; the retry must not ask at all.
	if rig.trust.asked("trust") != 1 {
		t.Fatalf("trust asked %d times, want the failed attempt's one ask", rig.trust.asked("trust"))
	}
}

// TestTheManualStepsAreTheUsersOwnStoreOnEveryPlatform pins the scope of what is
// offered: each OS gets its user store's commands, never the system-wide ones
// Cowork asks for.
func TestTheManualStepsAreTheUsersOwnStoreOnEveryPlatform(t *testing.T) {
	cases := map[string]struct{ install, check []string }{
		"darwin": {
			install: []string{`"$HOME/Library/Keychains/login.keychain-db"`},
			check:   []string{"dump-trust-settings"},
		},
		"windows": {
			install: []string{"-user -addstore"},
			check:   []string{"-user -store"},
		},
		"linux": {
			install: []string{`certutil -d "sql:$HOME/.pki/nssdb"`, "mkdir -p"},
			check:   []string{`-d "sql:$HOME/.pki/nssdb" -V`, "-u L"},
		},
	}
	for goos, want := range cases {
		rig := &pickerRig{
			trust: &fakeTrust{state: ostrust.Untrusted, untrustOK: true, declines: true},
			home:  t.TempDir(), library: t.TempDir(), wired: true, interceptUp: true,
		}
		view, err := rig.build(t, goos).Enable(context.Background())
		if reasonOfError(t, err) != appintegration.PickerTrustDeclined || view.Manual == nil {
			t.Fatalf("%s: view = %+v error = %v, want the steps", goos, view, err)
		}
		for _, fragment := range want.install {
			if !strings.Contains(view.Manual.Install, fragment) {
				t.Errorf("%s install = %s, want %q", goos, view.Manual.Install, fragment)
			}
		}
		for _, fragment := range want.check {
			if !strings.Contains(view.Manual.Check, fragment) {
				t.Errorf("%s check = %s, want %q", goos, view.Manual.Check, fragment)
			}
		}
		if strings.Contains(view.Manual.Install, "sudo") {
			t.Errorf("%s install = %s, want no elevation for the user's own store", goos, view.Manual.Install)
		}
		if view.Manual.SHA256 != view.Fingerprint {
			t.Errorf("%s sha256 = %s, want the root's %s", goos, view.Manual.SHA256, view.Fingerprint)
		}
	}
}

// TestAnUnsupportedSystemOrARefusedRootHasNoSteps keeps the offer to the one case
// it belongs to: an install that failed on a system that can hold the trust.
func TestAnUnsupportedSystemOrARefusedRootHasNoSteps(t *testing.T) {
	unsupported := &pickerRig{
		trust: &fakeTrust{state: ostrust.Untrusted, untrustOK: true},
		home:  t.TempDir(), library: t.TempDir(), wired: true, interceptUp: true,
	}
	view := unsupported.build(t, "plan9").View(context.Background())
	if view.Manual != nil || view.Reason != appintegration.PickerUnsupportedOS {
		t.Fatalf("view = %+v, want an unsupported system with no steps", view)
	}

	refused := &pickerRig{
		trust: &fakeTrust{state: ostrust.Untrusted, untrustOK: true},
		home:  t.TempDir(), library: t.TempDir(), wired: true, interceptUp: true,
		authorityErr: errors.New("no root"),
	}
	view, err := refused.build(t, "linux").Enable(context.Background())
	if reason := reasonOfError(t, err); reason != appintegration.PickerCAUnverified {
		t.Fatalf("reason = %q, want %q", reason, appintegration.PickerCAUnverified)
	}
	if view.Manual != nil {
		t.Fatalf("manual = %+v, want no steps for a root that failed its safety check", view.Manual)
	}
}

// TestTheStepsAreNotOfferedForSomethingElse keeps the recovery panel from showing
// for a failure that is not the certificate's install: the profile write is the
// nearest one, and it comes with no manual data.
func TestTheStepsAreNotOfferedForAStepThatIsNotTheInstall(t *testing.T) {
	rig := &pickerRig{
		trust: &fakeTrust{state: ostrust.Untrusted, untrustOK: true},
		home:  t.TempDir(), library: t.TempDir(), wired: false, interceptUp: true,
	}
	view, err := rig.build(t, "linux").Enable(context.Background())
	if reason := reasonOfError(t, err); reason != appintegration.PickerNeedsDesktopProxy {
		t.Fatalf("reason = %q, want %q", reason, appintegration.PickerNeedsDesktopProxy)
	}
	if view.Manual == nil {
		t.Fatal("manual = nil, want the steps still described for a system that can hold the trust")
	}
	if view.Reason == appintegration.PickerTrustDeclined || view.Reason == appintegration.PickerTrustPending {
		t.Fatalf("reason = %q, want a reason that is not the certificate's install", view.Reason)
	}
}
