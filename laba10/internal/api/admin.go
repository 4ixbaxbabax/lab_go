package api

import (
	"net/http"
	"time"

	"laba10/internal/model"
)

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, dataResponse{Data: accounts})
}

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	_, userCount, err := s.store.List(r.Context(), listAllParams())
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	stats := model.AdminStats{
		Accounts:    len(accounts),
		Users:       userCount,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, account := range accounts {
		if account.Role == model.RoleAdmin {
			stats.Admins++
		} else {
			stats.RegularUsers++
		}
	}
	writeJSON(w, http.StatusOK, dataResponse{Data: stats})
}
