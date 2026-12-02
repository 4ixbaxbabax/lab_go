package api

import (
	"context"
	"errors"
	"net/http"

	"laba10/internal/store"
	"laba10/internal/validation"
)

type apiError struct {
	Status  int
	Code    string
	Message string
	Details map[string]string
}

func (e *apiError) Error() string { return e.Message }

func badRequest(code, message string) *apiError {
	return &apiError{Status: http.StatusBadRequest, Code: code, Message: message}
}

func unauthorized(code, message string) *apiError {
	return &apiError{Status: http.StatusUnauthorized, Code: code, Message: message}
}

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

func (s *Server) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		ae *apiError
		ve validation.FieldErrors
	)

	switch {
	case errors.As(err, &ae):

	case errors.As(err, &ve):
		ae = &apiError{
			Status:  http.StatusUnprocessableEntity,
			Code:    "validation_failed",
			Message: "request body contains invalid fields",
			Details: map[string]string(ve),
		}

	case errors.Is(err, store.ErrNotFound):
		ae = &apiError{
			Status:  http.StatusNotFound,
			Code:    "user_not_found",
			Message: "user not found",
		}

	case errors.Is(err, store.ErrEmailTaken):
		ae = &apiError{
			Status:  http.StatusConflict,
			Code:    "email_taken",
			Message: "a user with this email already exists",
			Details: map[string]string{"email": "email is already in use"},
		}

	case errors.Is(err, store.ErrAccountNotFound):
		ae = &apiError{
			Status:  http.StatusNotFound,
			Code:    "account_not_found",
			Message: "account not found",
		}

	case errors.Is(err, store.ErrAccountEmailTaken):
		ae = &apiError{
			Status:  http.StatusConflict,
			Code:    "email_taken",
			Message: "an account with this email already exists",
			Details: map[string]string{"email": "email is already in use"},
		}

	case errors.Is(err, store.ErrSessionNotFound):
		ae = unauthorized("invalid_token", "session token is invalid or has been revoked")

	case errors.Is(err, store.ErrSessionExpired):
		ae = unauthorized("token_expired", "session token has expired, please log in again")

	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return

	default:
		s.log.Error("unhandled error",
			"error", err,
			"method", r.Method,
			"path", r.URL.Path,
			"request_id", requestIDFrom(r.Context()),
		)
		ae = &apiError{
			Status:  http.StatusInternalServerError,
			Code:    "internal_error",
			Message: "internal server error",
		}
	}

	if ae.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="laba10"`)
	}
	writeJSON(w, ae.Status, errorResponse{Error: errorBody{
		Code:    ae.Code,
		Message: ae.Message,
		Details: ae.Details,
	}})
}
