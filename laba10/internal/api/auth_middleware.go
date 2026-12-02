package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"laba10/internal/csrf"
	"laba10/internal/store"
	"laba10/internal/token"
)

type authSource string

const (
	authSourceBearer authSource = "bearer"
	authSourceCookie authSource = "cookie"
)

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, source, err := tokenFromRequest(r)
		if err != nil {
			s.handleError(w, r, err)
			return
		}

		claims, err := s.tokens.Parse(raw)
		if err != nil {
			if errors.Is(err, token.ErrExpiredToken) {
				s.handleError(w, r, unauthorized("token_expired", "access token has expired, please log in again"))
				return
			}
			s.handleError(w, r, unauthorized("invalid_token", "access token is invalid"))
			return
		}

		tokenHash := token.Hash(raw)
		session, err := s.store.GetSession(r.Context(), tokenHash)
		if err != nil {
			s.handleError(w, r, err)
			return
		}
		if session.AccountID != claims.Subject {
			s.handleError(w, r, unauthorized("invalid_token", "access token is invalid"))
			return
		}

		account, err := s.store.GetAccountByID(r.Context(), claims.Subject)
		if err != nil {
			if errors.Is(err, store.ErrAccountNotFound) {
				s.handleError(w, r, unauthorized("invalid_token", "session token is invalid or has been revoked"))
				return
			}
			s.handleError(w, r, err)
			return
		}

		if source == authSourceCookie && isUnsafeMethod(r.Method) {
			if err := s.verifyCSRF(r, tokenHash); err != nil {
				s.handleError(w, r, err)
				return
			}
		}

		if now := time.Now().UTC(); now.Sub(session.LastUsedAt) > time.Minute {
			if err := s.store.TouchSession(r.Context(), tokenHash, now); err != nil {
				s.log.Warn("cannot update session last_used_at",
					"error", err, "request_id", requestIDFrom(r.Context()))
			}
		}

		ctx := context.WithValue(r.Context(), ctxKeyAccount, account)
		ctx = context.WithValue(ctx, ctxKeyTokenHash, tokenHash)
		ctx = context.WithValue(ctx, ctxKeyAuthSource, source)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account := accountFrom(r.Context())
		if account == nil {
			s.handleError(w, r, unauthorized("invalid_token", "authentication is required"))
			return
		}
		if account.Role != role {
			s.handleError(w, r, &apiError{
				Status:  http.StatusForbidden,
				Code:    "insufficient_role",
				Message: "this resource requires the " + role + " role",
				Details: map[string]string{
					"required_role": role,
					"your_role":     account.Role,
				},
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func tokenFromRequest(r *http.Request) (string, authSource, error) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header != "" {
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			return "", "", unauthorized("invalid_token",
				"authorization header must be in the form 'Bearer <token>'")
		}
		return parts[1], authSourceBearer, nil
	}

	cookie, err := r.Cookie(CookieSessionName)
	if err == nil && cookie.Value != "" {
		return cookie.Value, authSourceCookie, nil
	}
	return "", "", unauthorized("missing_token",
		"authentication required: provide a Bearer token or a session cookie")
}

func (s *Server) verifyCSRF(r *http.Request, tokenHash string) error {
	cookie, err := r.Cookie(CookieCSRFName)
	if err != nil || cookie.Value == "" {
		return &apiError{
			Status:  http.StatusForbidden,
			Code:    "csrf_token_missing",
			Message: "CSRF cookie is missing; call GET /auth/csrf and send the token in X-CSRF-Token",
		}
	}

	header := strings.TrimSpace(r.Header.Get(HeaderCSRFName))
	if header == "" {
		return &apiError{
			Status:  http.StatusForbidden,
			Code:    "csrf_token_missing",
			Message: "X-CSRF-Token header is required for cookie-authenticated state-changing requests",
		}
	}
	if !csrf.Equal(header, cookie.Value) {
		return &apiError{
			Status:  http.StatusForbidden,
			Code:    "csrf_token_invalid",
			Message: "CSRF header and cookie do not match",
		}
	}
	if err := s.csrf.Verify(tokenHash, header); err != nil {
		return &apiError{
			Status:  http.StatusForbidden,
			Code:    "csrf_token_invalid",
			Message: "CSRF token is invalid or does not belong to this session",
		}
	}
	return nil
}

func isUnsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}
