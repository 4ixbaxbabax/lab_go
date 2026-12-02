package api

import (
	"net/http"
	"time"
)

type sessionView struct {
	Current    bool      `json:"current"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r.Context())
	if account == nil {
		s.handleError(w, r, unauthorized("invalid_token", "session token is invalid"))
		return
	}

	sessions, err := s.store.ListSessions(r.Context(), account.ID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	currentHash := tokenHashFrom(r.Context())
	views := make([]sessionView, 0, len(sessions))
	for _, session := range sessions {
		views = append(views, sessionView{
			Current:    session.TokenHash == currentHash,
			CreatedAt:  session.CreatedAt,
			ExpiresAt:  session.ExpiresAt,
			LastUsedAt: session.LastUsedAt,
		})
	}
	writeJSON(w, http.StatusOK, dataResponse{Data: views})
}

func (s *Server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r.Context())
	if account == nil {
		s.handleError(w, r, unauthorized("invalid_token", "session token is invalid"))
		return
	}

	revoked, err := s.store.DeleteOtherSessions(r.Context(), account.ID, tokenHashFrom(r.Context()))
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, dataResponse{Data: map[string]any{"revoked": revoked}})
}
