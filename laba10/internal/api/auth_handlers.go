package api

import (
	"errors"
	"net/http"
	"time"

	"laba10/internal/auth"
	"laba10/internal/model"
	"laba10/internal/store"
	"laba10/internal/token"
	"laba10/internal/validation"
)

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in model.RegisterInput
	if err := s.decodeJSON(w, r, &in); err != nil {
		s.handleError(w, r, err)
		return
	}

	validation.NormalizeRegister(&in)
	if errs := validation.ValidateRegister(in); errs != nil {
		s.handleError(w, r, errs)
		return
	}

	passwordHash, err := auth.HashPassword(in.Password)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	account := &model.Account{
		Name:         in.Name,
		Email:        in.Email,
		PasswordHash: passwordHash,
		Role:         model.RoleUser,
	}
	if err := s.store.CreateAccount(r.Context(), account); err != nil {
		s.handleError(w, r, err)
		return
	}

	result, err := s.issueSession(r, account)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	s.setAuthCookies(w, result.Token, result.CSRFToken, result.ExpiresAt)
	w.Header().Set("Location", "/auth/me")
	writeJSON(w, http.StatusCreated, dataResponse{Data: result})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in model.LoginInput
	if err := s.decodeJSON(w, r, &in); err != nil {
		s.handleError(w, r, err)
		return
	}

	validation.NormalizeLogin(&in)
	if errs := validation.ValidateLogin(in); errs != nil {
		s.handleError(w, r, errs)
		return
	}

	account, err := s.store.GetAccountByEmail(r.Context(), in.Email)
	if err != nil {
		if errors.Is(err, store.ErrAccountNotFound) {
			s.handleError(w, r, unauthorized("invalid_credentials", "invalid email or password"))
			return
		}
		s.handleError(w, r, err)
		return
	}
	if !auth.VerifyPassword(account.PasswordHash, in.Password) {
		s.handleError(w, r, unauthorized("invalid_credentials", "invalid email or password"))
		return
	}

	result, err := s.issueSession(r, account)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	s.setAuthCookies(w, result.Token, result.CSRFToken, result.ExpiresAt)
	writeJSON(w, http.StatusOK, dataResponse{Data: result})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r.Context())
	if account == nil {
		s.handleError(w, r, unauthorized("invalid_token", "session token is invalid"))
		return
	}
	writeJSON(w, http.StatusOK, dataResponse{Data: account})
}

func (s *Server) issueCSRF(w http.ResponseWriter, r *http.Request) {
	tokenHash := tokenHashFrom(r.Context())
	session, err := s.store.GetSession(r.Context(), tokenHash)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	csrfToken, err := s.csrf.Issue(tokenHash)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	s.setCSRFCookie(w, csrfToken, session.ExpiresAt)
	writeJSON(w, http.StatusOK, dataResponse{Data: map[string]any{
		"csrf_token": csrfToken,
		"expires_at": session.ExpiresAt,
	}})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSession(r.Context(), tokenHashFrom(r.Context())); err != nil {
		s.handleError(w, r, err)
		return
	}
	s.clearAuthCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) issueSession(r *http.Request, account *model.Account) (*model.AuthResult, error) {
	_, _ = s.store.DeleteExpiredSessions(r.Context(), time.Now().UTC())

	rawToken, claims, err := s.tokens.Issue(account.ID, account.Email, account.Role)
	if err != nil {
		return nil, err
	}
	tokenHash := token.Hash(rawToken)

	now := time.Now().UTC().Truncate(time.Millisecond)
	expiresAt := time.Unix(claims.ExpiresAt, 0).UTC()
	session := &model.Session{
		TokenHash:  tokenHash,
		AccountID:  account.ID,
		CreatedAt:  now,
		ExpiresAt:  expiresAt,
		LastUsedAt: now,
	}
	if err := s.store.CreateSession(r.Context(), session); err != nil {
		return nil, err
	}

	csrfToken, err := s.csrf.Issue(tokenHash)
	if err != nil {
		return nil, err
	}

	return &model.AuthResult{
		Token:     rawToken,
		TokenType: "Bearer",
		ExpiresAt: expiresAt,
		CSRFToken: csrfToken,
		Account:   account,
	}, nil
}
