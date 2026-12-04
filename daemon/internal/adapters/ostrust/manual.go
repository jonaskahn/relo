package ostrust

import (
	"fmt"
	"strings"
)

// DocsURL is Relo's own page on trusting its certificate by hand.
const DocsURL = "https://github.com/jonaskahn/relo/blob/main/docs/guides/trust-the-relo-certificate.md"

// ManualSteps is what an operator needs to install or remove the certificate
// without Relo's help: where it is, what it must be, and the commands that do
// it. A console shows them and never builds a command of its own.
type ManualSteps struct {
	OS       string
	Scope    Scope
	CertPath string
	SHA1     string
	SHA256   string
	DocsURL  string
	Install  string
	Remove   string
	Check    string
}

// Manual describes the manual install and removal of a root on one OS. The
// commands come from the same builders the automatic path runs, so the two
// cannot disagree.
func Manual(goos string, root Root, certPath string) ManualSteps {
	steps := ManualSteps{
		OS: goos, Scope: root.Scope, CertPath: certPath, SHA1: root.SHA1, SHA256: root.SHA256, DocsURL: DocsURL,
	}
	switch goos {
	case "darwin":
		steps.Install, steps.Remove, steps.Check = darwinManual(root, certPath)
	case "windows":
		steps.Install, steps.Remove, steps.Check = windowsManual(root, certPath)
	case "linux":
		steps.Install, steps.Remove, steps.Check = linuxManual(root, certPath)
	}
	return steps
}

// loginKeychain is the keychain the user's own trust lives in, named through the
// shell so the command works for whoever copies it.
const loginKeychain = "$HOME/Library/Keychains/login.keychain-db"

// shellLineAtHome quotes words like shellLine, except the login keychain, which
// it writes as a double-quoted expression: a single-quoted '~' or '$HOME' never
// expands, so the command would name a directory that does not exist.
func shellLineAtHome(words ...string) string {
	quoted := make([]string, len(words))
	for index, word := range words {
		if word == loginKeychain {
			quoted[index] = `"` + loginKeychain + `"`
			continue
		}
		quoted[index] = shellQuote(word)
	}
	return strings.Join(quoted, " ")
}

func darwinManual(root Root, certPath string) (install, remove, check string) {
	if root.Scope != ScopeSystem {
		install = shellLineAtHome(append([]string{securityTool}, addTrustedCertArgs(root.Scope, loginKeychain, certPath)...)...)
		remove = shellLineAtHome(append([]string{securityTool}, removeTrustedCertArgs(root.Scope, certPath)...)...) +
			"; " + shellLineAtHome(append([]string{securityTool}, deleteCertificateArgs(root.SHA1, loginKeychain)...)...)
		return install, remove, shellLine(securityTool, "dump-trust-settings") + " | grep " + shellQuote(root.CommonName)
	}
	// The administrator domain is written as yourself: macOS asks you, and a
	// command run under sudo has no screen to ask on and is refused.
	install = shellLine(append([]string{securityTool}, addTrustedCertArgs(root.Scope, "", certPath)...)...)
	remove = shellLine(append([]string{securityTool}, removeTrustedCertArgs(root.Scope, certPath)...)...) +
		"; sudo " + shellLine(append([]string{securityTool}, deleteCertificateArgs(root.SHA1, systemKeychain)...)...)
	check = shellLine(securityTool, "dump-trust-settings", "-d") + " | grep " + shellQuote(root.CommonName)
	return install, remove, check
}

func windowsManual(root Root, certPath string) (install, remove, check string) {
	user := ""
	if root.Scope != ScopeSystem {
		user = "-user "
	}
	install = fmt.Sprintf(`certutil %s-addstore -f Root "%s"`, user, certPath)
	remove = fmt.Sprintf("certutil %s-delstore Root %s", user, root.SHA1)
	check = fmt.Sprintf("certutil %s-store Root %s", user, root.SHA1)
	return install, remove, check
}

func linuxManual(root Root, certPath string) (install, remove, check string) {
	if root.Scope != ScopeSystem {
		// The user's database is created first and initialized when it is missing
		// or unreadable, which is what the automatic path does before it imports:
		// a fresh machine has no database for certutil to write into. Each name is
		// one double-quoted word, so a home directory with a space in it stays one
		// argument, and nothing here asks for the administrator.
		const dir = "$HOME/.pki/nssdb"
		created := `mkdir -p "` + dir + `"`
		db := `-d "sql:` + dir + `"`
		install = created + " && { certutil " + db + " -L >/dev/null 2>&1 || certutil " + db +
			" -N --empty-password; } && certutil " + db + ` -A -t "C,," -n ` + shellQuote(root.CommonName) +
			" -i " + shellQuote(certPath)
		remove = "certutil " + db + " -D -n " + shellQuote(root.CommonName)
		return install, remove, "certutil " + db + " -V -n " + shellQuote(root.CommonName) + " -u L"
	}
	var installs, removes, checks []string
	for _, family := range anchorFamilies {
		label := map[string]string{"update-ca-certificates": "Debian/Ubuntu", "update-ca-trust": "Fedora/RHEL", "trust": "Arch"}[family.tool]
		installs = append(installs, label+": sudo sh -c "+shellQuote(installScript(family, certPath)))
		removes = append(removes, label+": sudo sh -c "+shellQuote(removeScript(family, certPath)))
		if family.anchor != "" {
			checks = append(checks, label+": "+shellLine("openssl", "x509", "-in", family.anchor, "-noout", "-fingerprint", "-sha256"))
		} else {
			checks = append(checks, label+": trust list --filter=ca-anchors | grep "+shellQuote(root.CommonName))
		}
	}
	return strings.Join(installs, "\n"), strings.Join(removes, "\n"), strings.Join(checks, "\n")
}
