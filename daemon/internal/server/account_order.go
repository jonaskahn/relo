// Account-order transport keeps validation refusals localized at the HTTP boundary.
package server

import (
	"errors"
	"net/http"

	"github.com/jonaskahn/relo/internal/account"
	appaccount "github.com/jonaskahn/relo/internal/application/account"
)

type accountOrderRequest struct {
	AccountIDs []string `json:"account_ids"`
}

func (s *Server) handleSaveAccountOrder(w http.ResponseWriter, r *http.Request) {
	accounts, ok := s.accountsOrUnavailable(w, r)
	if !ok {
		return
	}
	manager, ok := s.catalogAPIOrUnavailable(w, r)
	if !ok {
		return
	}
	var request accountOrderRequest
	if !s.decodeJSON(w, r, &request) {
		return
	}
	if _, err := manager.Provider(r.Context(), r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	if err := accounts.ReorderAccounts(r.Context(), r.PathValue("id"), request.AccountIDs); err != nil {
		s.writeAccountOrderError(w, r, err)
		return
	}
	s.handleGetProvider(w, r)
}

func (s *Server) writeAccountOrderError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, account.ErrInvalidOrder) {
		s.fail(w, r, refusal{Status: http.StatusBadRequest, Code: "invalid_account_order", Message: "api.accounts.order_invalid"})
		return
	}
	if errors.Is(err, appaccount.ErrOrderUnavailable) {
		s.fail(w, r, refusal{Status: http.StatusServiceUnavailable, Code: "service_unavailable", Message: "api.service.unavailable"})
		return
	}
	writeServiceError(w, err)
}
