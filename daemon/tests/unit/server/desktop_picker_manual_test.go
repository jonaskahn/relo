package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	appintegration "github.com/jonaskahn/relo/internal/application/integration"
)

// userManual and systemManual are the two stores' steps, which must never be
// confused: the picker installs into the user's own, Cowork into the system-wide.
func userManual() *appintegration.PickerManual {
	return &appintegration.PickerManual{
		OS: "linux", CertPath: "/home/me/.relo/ca/ca.pem", SHA1: "USER1A", SHA256: "USER256",
		DocsURL: "https://example.test/guide", Install: `mkdir -p "$HOME/.pki/nssdb"`,
		Remove: "certutil -d sql:$HOME/.pki/nssdb -D", Check: "certutil -d sql:$HOME/.pki/nssdb -L",
	}
}

func systemManual() *appintegration.PickerManual {
	return &appintegration.PickerManual{
		OS: "linux", CertPath: "/home/me/.relo/ca/ca.pem", SHA1: "SYSTEM1A", SHA256: "SYSTEM256",
		DocsURL: "https://example.test/guide", Install: "sudo update-ca-certificates",
		Remove: "sudo rm /usr/local/share/ca-certificates/relo-local-ca.crt",
		Check:  "sudo trust list --filter=ca-anchors",
	}
}

// pickerAnswer is the parts of the picker's own body a test reads, so the two
// manual blocks can be told apart.
type pickerAnswer struct {
	Reason string `json:"reason"`
	Manual *struct {
		CertPath string `json:"cert_path"`
		Install  string `json:"install"`
		SHA256   string `json:"sha256"`
	} `json:"manual"`
	Cowork struct {
		Reason string `json:"reason"`
		Manual *struct {
			Install string `json:"install"`
			SHA256  string `json:"sha256"`
		} `json:"manual"`
	} `json:"cowork"`
}

func decodePickerAnswer(t *testing.T, body string) pickerAnswer {
	t.Helper()
	var answer pickerAnswer
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatalf("body = %s (%v)", body, err)
	}
	return answer
}

// TestThePickerCarriesItsOwnManualStepsBesideCoworks is the two stores in one
// answer: the picker's field is the user's own install, the nested field keeps
// the system-wide one Cowork needs.
func TestThePickerCarriesItsOwnManualStepsBesideCoworks(t *testing.T) {
	picker := &fakePicker{view: appintegration.PickerView{
		Supported: true, Trust: "untrusted", Reason: appintegration.PickerTrustDeclined,
		Manual: userManual(),
		Cowork: appintegration.PickerCowork{
			Reason: appintegration.PickerCoworkTrustUnavailable, Manual: systemManual(),
		},
	}}
	h, served := bindingsServerWith(t, picker)
	status, body := call(t, h, served, http.MethodGet, "/api/v1/integrations/claude-desktop/picker", "")
	if status != http.StatusOK {
		t.Fatalf("GET picker = %d %s", status, body)
	}
	answer := decodePickerAnswer(t, body)
	if answer.Manual == nil || answer.Manual.Install != `mkdir -p "$HOME/.pki/nssdb"` ||
		answer.Manual.SHA256 != "USER256" || answer.Manual.CertPath != "/home/me/.relo/ca/ca.pem" {
		t.Fatalf("manual = %+v, want the user store's steps", answer.Manual)
	}
	if answer.Cowork.Manual == nil || answer.Cowork.Manual.Install != "sudo update-ca-certificates" ||
		answer.Cowork.Manual.SHA256 != "SYSTEM256" {
		t.Fatalf("cowork manual = %+v, want the system-wide steps untouched", answer.Cowork.Manual)
	}
}

// TestARefusedInstallStillAnswersWithTheSteps keeps a 409 useful: the reason, the
// status and the same recovery data the read would carry.
func TestARefusedInstallStillAnswersWithTheSteps(t *testing.T) {
	picker := &fakePicker{
		view: appintegration.PickerView{
			Supported: true, Reason: appintegration.PickerTrustDeclined, Manual: userManual(),
			Cowork: appintegration.PickerCowork{Manual: systemManual()},
		},
		err: &appintegration.PickerError{Reason: appintegration.PickerTrustDeclined},
	}
	h, served := bindingsServerWith(t, picker)
	status, body := call(t, h, served, http.MethodPut, "/api/v1/integrations/claude-desktop/picker", `{"enabled":true}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d %s, want 409", status, body)
	}
	var refused struct {
		Error  struct{ Code string }
		Picker pickerAnswer
	}
	if err := json.Unmarshal([]byte(body), &refused); err != nil {
		t.Fatalf("body = %s (%v)", body, err)
	}
	if refused.Error.Code != "trust_declined" || refused.Picker.Reason != "trust_declined" {
		t.Fatalf("body = %s, want the code and the picker's reason", body)
	}
	if refused.Picker.Manual == nil || refused.Picker.Manual.Install != `mkdir -p "$HOME/.pki/nssdb"` {
		t.Fatalf("manual = %+v, want the user store's steps on the refusal too", refused.Picker.Manual)
	}
	if refused.Picker.Cowork.Manual == nil || refused.Picker.Cowork.Manual.Install != "sudo update-ca-certificates" {
		t.Fatalf("cowork manual = %+v, want the system-wide steps kept apart", refused.Picker.Cowork.Manual)
	}
}

// TestNoManualStepsAtAllSerializesAsNull pins the shape a console reads: an
// absent offer is null, never an object with empty strings.
func TestNoManualStepsAtAllSerializesAsNull(t *testing.T) {
	picker := &fakePicker{view: appintegration.PickerView{Supported: true}}
	h, served := bindingsServerWith(t, picker)
	status, body := call(t, h, served, http.MethodGet, "/api/v1/integrations/claude-desktop/picker", "")
	if status != http.StatusOK || !strings.Contains(body, `"manual":null`) {
		t.Fatalf("GET picker = %d %s, want a null manual", status, body)
	}
	answer := decodePickerAnswer(t, body)
	if answer.Manual != nil || answer.Cowork.Manual != nil {
		t.Fatalf("answer = %+v, want no steps at either level", answer)
	}
}
