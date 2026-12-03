//go:build unix

package ostrust_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jonaskahn/relo/internal/adapters/ostrust"
)

// userRoot is the same root as root, seen as the one the picker installs: the
// user's own store.
func userRoot() ostrust.Root {
	scoped := root
	scoped.Scope, scoped.SHA256 = ostrust.ScopeUser, sha256Fingerprint
	return scoped
}

// fakeCertutil writes a certutil of the test's own into home/bin and returns
// the PATH that finds it first. No test ever runs a real trust utility.
func fakeCertutil(t *testing.T, home, script string) string {
	t.Helper()
	tools := filepath.Join(home, "bin")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tools, "certutil")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	// The test's directory comes first, so it is the certutil that runs; the
	// rest of the path is what the command itself needs for mkdir.
	return tools + ":" + os.Getenv("PATH")
}

// runInstall runs the user install command a fresh machine would copy, with a
// home and a PATH of the test's own.
func runInstall(t *testing.T, install, home, path string) (string, error) {
	t.Helper()
	command := exec.Command("sh", "-c", install)
	command.Env = []string{"HOME=" + home, "PATH=" + path}
	output, err := command.CombinedOutput()
	return string(output), err
}

// TestTheUserManualStepsNameTheStoreThePickerReads pins the commands an operator
// copies for the Desktop picker: the user's own store on each OS, with nothing
// that asks for the administrator and nothing left unexpanded.
func TestTheUserManualStepsNameTheStoreThePickerReads(t *testing.T) {
	steps := ostrust.Manual("darwin", userRoot(), "/Users/me/.relo/ca/ca.pem")
	if !strings.Contains(steps.Install, `-k' "$HOME/Library/Keychains/login.keychain-db"`) ||
		!strings.Contains(steps.Install, "'/Users/me/.relo/ca/ca.pem'") {
		t.Errorf("macOS install = %s, want the login keychain and the file", steps.Install)
	}
	if !strings.Contains(steps.Remove, `"$HOME/Library/Keychains/login.keychain-db"`) {
		t.Errorf("macOS remove = %s, want the login keychain delete", steps.Remove)
	}
	// The administrator domain is the system scope's flag, and no user command
	// may reach for the administrator at all.
	for _, command := range []string{steps.Install, steps.Remove, steps.Check} {
		if strings.Contains(command, "'-d'") || strings.Contains(command, "sudo") {
			t.Errorf("macOS user command = %s, want the user's own keychain and no elevation", command)
		}
	}

	windows := ostrust.Manual("windows", userRoot(), `C:\Users\me\.relo\ca\ca.pem`)
	if windows.Install != `certutil -user -addstore -f Root "C:\Users\me\.relo\ca\ca.pem"` ||
		windows.Remove != "certutil -user -delstore Root "+fingerprint ||
		windows.Check != "certutil -user -store Root "+fingerprint {
		t.Errorf("windows user steps = %+v, want the -user store", windows)
	}

	linux := ostrust.Manual("linux", userRoot(), "/home/me/.relo/ca/ca.pem")
	for _, command := range []string{linux.Install, linux.Remove, linux.Check} {
		if !strings.Contains(command, `-d "sql:$HOME/.pki/nssdb"`) || strings.Contains(command, "sudo") {
			t.Errorf("linux user command = %s, want the user NSS database and no elevation", command)
		}
	}
	if !strings.Contains(linux.Install, `mkdir -p "$HOME/.pki/nssdb"`) {
		t.Errorf("linux install = %s, want the database created before it is used", linux.Install)
	}
}

// TestTheSystemManualStepsStaySystemWide keeps the other scope as it was: the
// picker's recovery path changes nothing about what Cowork asks for.
func TestTheSystemManualStepsStaySystemWide(t *testing.T) {
	mac := ostrust.Manual("darwin", systemRoot(), "/Users/x/.relo/ca/ca.pem")
	for _, command := range []string{mac.Install, mac.Remove, mac.Check} {
		if strings.Contains(command, "login.keychain") || strings.Contains(command, "sudo") && command == mac.Install {
			t.Errorf("macOS system command = %s, want the administrator domain", command)
		}
	}
	windows := ostrust.Manual("windows", systemRoot(), `C:\x\ca.pem`)
	if strings.Contains(windows.Install, "-user") || strings.Contains(windows.Check, "-user") {
		t.Errorf("windows system steps = %+v, want the machine store", windows)
	}
	linux := ostrust.Manual("linux", systemRoot(), "/home/x/.relo/ca/ca.pem")
	for _, want := range []string{"Debian/Ubuntu:", "Fedora/RHEL:", "Arch:", "sudo"} {
		if !strings.Contains(linux.Install, want) {
			t.Errorf("linux system install = %s, want %q", linux.Install, want)
		}
	}
	if strings.Contains(linux.Install, "nssdb") {
		t.Errorf("linux system install = %s, want no user database", linux.Install)
	}
}

// TestTheLinuxUserInstallCreatesAWatchableDatabase pins the whole command: a
// machine with no database gets one created and initialized before the import,
// one that already answers is left alone, and an initialization that fails stops
// before anything is imported.
func TestTheLinuxUserInstallCreatesAWatchableDatabase(t *testing.T) {
	cases := map[string]struct {
		script      string
		initialized bool
		imported    bool
	}{
		"no database yet":      {script: `case "$*" in *-L*) exit 1;; esac` + "\nexit 0\n", initialized: true, imported: true},
		"database answers":     {script: "exit 0\n", initialized: false, imported: true},
		"initialization fails": {script: "exit 1\n", initialized: true, imported: false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			certPath := filepath.Join(home, "ca.pem")
			if err := os.WriteFile(certPath, []byte("cert"), 0o600); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(home, "calls")
			path := fakeCertutil(t, home, `echo "$@" >> `+quote(log)+"\n"+test.script)
			install := ostrust.Manual("linux", userRoot(), certPath).Install
			_, _ = runInstall(t, install, home, path)
			recorded, err := os.ReadFile(log)
			if err != nil {
				t.Fatalf("calls = %v, want the command to have reached certutil", err)
			}
			calls := string(recorded)
			if got := strings.Contains(calls, "-N --empty-password"); got != test.initialized {
				t.Errorf("initialization ran = %v, want %v (calls: %s)", got, test.initialized, calls)
			}
			imported := strings.Contains(calls, "-A -t C,, -n Relo Local CA -i "+certPath)
			if imported != test.imported {
				t.Errorf("import ran = %v, want %v (calls: %s)", imported, test.imported, calls)
			}
		})
	}
}

// TestTheLinuxUserInstallSurvivesAHomeWithSpaces keeps one home directory one
// argument: the database name is quoted where it is built, so a space or an
// apostrophe in the path never splits it.
func TestTheLinuxUserInstallSurvivesAHomeWithSpaces(t *testing.T) {
	home := filepath.Join(t.TempDir(), "with space", "and'quote")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(home, "ca'ted.pem")
	if err := os.WriteFile(certPath, []byte("cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(home, "calls")
	path := fakeCertutil(t, home, `echo "$@" >> `+quote(log)+"\nexit 0\n")
	install := ostrust.Manual("linux", userRoot(), certPath).Install
	if _, err := runInstall(t, install, home, path); err != nil {
		t.Fatalf("install error = %v", err)
	}
	recorded, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("calls = %v, want the import recorded", err)
	}
	want := "-d sql:" + filepath.Join(home, ".pki", "nssdb") + " -A -t C,, -n Relo Local CA -i " + certPath
	if !strings.Contains(string(recorded), want) {
		t.Errorf("calls = %q, want %q kept whole", string(recorded), want)
	}
}

// TestTheMacUserStepsReachTheLoginKeychain evaluates the generated command's
// arguments without running a trust utility: everything after the absolute
// /usr/bin/security word is handed to sh, which only prints what it received.
func TestTheMacUserStepsReachTheLoginKeychain(t *testing.T) {
	steps := ostrust.Manual("darwin", userRoot(), "/Users/me/.relo/ca/ca.pem")
	_, arguments, found := strings.Cut(steps.Install, " ")
	if !found {
		t.Fatalf("install = %s, want a command line", steps.Install)
	}
	home := t.TempDir()
	command := exec.Command("sh", "-c", "set -- "+arguments+`; printf '%s\n' "$@"`)
	command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("evaluating %s error = %v (%s)", arguments, err, output)
	}
	keychain := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	for _, want := range []string{keychain, "/Users/me/.relo/ca/ca.pem"} {
		if !strings.Contains(string(output), want+"\n") {
			t.Errorf("arguments = %q, want %q as its own argument", output, want)
		}
	}
	if strings.Contains(string(output), "$HOME") {
		t.Errorf("arguments = %q, want the home expanded by the shell", output)
	}
}

// quote makes one word safe inside the sh line that writes the call log.
func quote(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
