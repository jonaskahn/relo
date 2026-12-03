// The management API for Claude Desktop's own model picker.
package server

import (
	"context"
	"errors"
	"net/http"

	appintegration "github.com/jonaskahn/relo/internal/application/integration"
)

type pickerResponse struct {
	Supported   bool   `json:"supported"`
	Enabled     bool   `json:"enabled"`
	Armed       bool   `json:"armed"`
	Trust       string `json:"trust"`
	Profile     string `json:"profile"`
	Fingerprint string `json:"fingerprint"`
	Address     string `json:"address"`
	Reason      string `json:"reason"`
	// Connections is what the egress proxy has been asked, as counts.
	Connections pickerConnectionsResponse `json:"connections"`
	// Manual is how to install or remove the certificate by hand in the user's
	// own trust store, which is the one the picker reads.
	Manual *pickerManualResponse `json:"manual"`
	Cowork pickerCoworkResponse  `json:"cowork"`
}

type pickerCoworkResponse struct {
	Enabled bool   `json:"enabled"`
	Armed   bool   `json:"armed"`
	Reason  string `json:"reason"`
	// Trust is the OS's system-wide trust of Relo's root.
	Trust string `json:"trust"`
	// Manual is how to install or remove the certificate by hand.
	Manual *pickerManualResponse `json:"manual"`
}

type pickerManualResponse struct {
	OS       string `json:"os"`
	CertPath string `json:"cert_path"`
	SHA1     string `json:"sha1"`
	SHA256   string `json:"sha256"`
	DocsURL  string `json:"docs_url"`
	Install  string `json:"install"`
	Remove   string `json:"remove"`
	Check    string `json:"check"`
}

type pickerHostResponse struct {
	Host       string `json:"host"`
	Count      int    `json:"count"`
	LastSeenMs int64  `json:"last_seen_ms"`
}

type pickerConnectionsResponse struct {
	Hosts        []pickerHostResponse `json:"hosts"`
	RefusedPeers int                  `json:"refused_peers"`
}

type pickerRequest struct {
	Enabled bool `json:"enabled"`
}

func toPickerResponse(view appintegration.PickerView) pickerResponse {
	hosts := make([]pickerHostResponse, 0, len(view.Connections.Hosts))
	for _, host := range view.Connections.Hosts {
		hosts = append(hosts, pickerHostResponse{Host: host.Host, Count: host.Count, LastSeenMs: host.LastSeenMs})
	}
	return pickerResponse{
		Supported: view.Supported, Enabled: view.Enabled, Armed: view.Armed, Trust: view.Trust,
		Profile: view.Profile, Fingerprint: view.Fingerprint, Address: view.Address, Reason: string(view.Reason),
		Connections: pickerConnectionsResponse{Hosts: hosts, RefusedPeers: view.Connections.RefusedPeers},
		Manual:      toPickerManualResponse(view.Manual),
		Cowork:      toCoworkResponse(view.Cowork),
	}
}

func toCoworkResponse(cowork appintegration.PickerCowork) pickerCoworkResponse {
	return pickerCoworkResponse{
		Enabled: cowork.Enabled, Armed: cowork.Armed, Reason: string(cowork.Reason), Trust: cowork.Trust,
		Manual: toPickerManualResponse(cowork.Manual),
	}
}

// toPickerManualResponse writes the steps to install or remove the certificate by
// hand, or nothing at all when there are none to give.
func toPickerManualResponse(manual *appintegration.PickerManual) *pickerManualResponse {
	if manual == nil {
		return nil
	}
	return &pickerManualResponse{
		OS: manual.OS, CertPath: manual.CertPath, SHA1: manual.SHA1, SHA256: manual.SHA256,
		DocsURL: manual.DocsURL, Install: manual.Install, Remove: manual.Remove, Check: manual.Check,
	}
}

// picker answers the picker, or reports the build has none.
func (s *Server) picker(w http.ResponseWriter, r *http.Request) (appintegration.DesktopPicker, bool) {
	manager, ok := s.integrationsOrUnavailable(w, r)
	if !ok {
		return nil, false
	}
	picker := manager.Picker()
	if picker == nil {
		s.fail(w, r, refusal{
			Status: http.StatusServiceUnavailable, Code: "service_unavailable", Message: "api.service.unavailable",
		})
		return nil, false
	}
	return picker, true
}

func (s *Server) handleGetPicker(w http.ResponseWriter, r *http.Request) {
	picker, ok := s.picker(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, toPickerResponse(picker.View(r.Context())))
}

// handleSetPicker turns the picker on or off. Turning it on is the one request
// that may make the operating system ask the operator to trust Relo's root, so
// it is a deliberate PUT and nothing else does it.
func (s *Server) handleSetPicker(w http.ResponseWriter, r *http.Request) {
	picker, ok := s.picker(w, r)
	if !ok {
		return
	}
	var request pickerRequest
	if !s.decodeJSON(w, r, &request) {
		return
	}
	action := picker.Disable
	if request.Enabled {
		action = picker.Enable
	}
	s.answerPicker(w, r, action)
}

// handleSetPickerCowork turns Cowork routing on or off. Turning it on is a
// deliberate PUT of its own, because it is the request that makes Relo terminate
// TLS for the vendor API.
func (s *Server) handleSetPickerCowork(w http.ResponseWriter, r *http.Request) {
	picker, ok := s.picker(w, r)
	if !ok {
		return
	}
	var request pickerRequest
	if !s.decodeJSON(w, r, &request) {
		return
	}
	action := picker.DisableCowork
	if request.Enabled {
		action = picker.EnableCowork
	}
	s.answerPicker(w, r, action)
}

// handleRemoveCoworkTrust takes Relo's root out of the system-wide trust, which
// is the one thing left to do after Cowork routing is turned off.
func (s *Server) handleRemoveCoworkTrust(w http.ResponseWriter, r *http.Request) {
	picker, ok := s.picker(w, r)
	if !ok {
		return
	}
	s.answerPicker(w, r, picker.RemoveSystemTrust)
}

func (s *Server) handleRemovePickerTrust(w http.ResponseWriter, r *http.Request) {
	picker, ok := s.picker(w, r)
	if !ok {
		return
	}
	s.answerPicker(w, r, picker.RemoveTrust)
}

// answerPicker writes the picker as it stands after an action, and a refusal
// with the reason and the picker beside it so the console can show both.
func (s *Server) answerPicker(w http.ResponseWriter, r *http.Request, action func(ctx context.Context) (appintegration.PickerView, error)) {
	view, err := action(r.Context())
	if err == nil {
		writeJSON(w, http.StatusOK, toPickerResponse(view))
		return
	}
	var refused *appintegration.PickerError
	if !errors.As(err, &refused) {
		s.writeIntegrationError(w, r, err)
		return
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":  map[string]string{"code": string(refused.Reason), "message": err.Error()},
		"picker": toPickerResponse(view),
	})
}
