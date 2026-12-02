package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"laba9/internal/auth"
	"laba9/internal/store"
)

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if header == "" {
			s.handleError(w, r, unauthorized(
				"missing_token",
				"authorization header with a Bearer token is required",
			))
			return
		}

		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			s.handleError(w, r, unauthorized(
				"invalid_token",
				"authorization header must be in the form 'Bearer <token>'",
			))
			return
		}

		tokenHash := auth.HashToken(parts[1])
		session, err := s.store.GetSession(r.Context(), tokenHash)
		if err != nil {
			s.handleError(w, r, err)
			return
		}

		account, err := s.store.GetAccountByID(r.Context(), session.AccountID)
		if err != nil {
			if errors.Is(err, store.ErrAccountNotFound) {
				s.handleError(w, r, unauthorized("invalid_token", "session token is invalid or has been revoked"))
				return
			}
			s.handleError(w, r, err)
			return
		}

		ctx := context.WithValue(r.Context(), ctxKeyAccount, account)
		ctx = context.WithValue(ctx, ctxKeyTokenHash, tokenHash)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
