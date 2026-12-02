package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

func (s *Server) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return badRequest("invalid_json", "request body must contain exactly one JSON object")
	}
	return nil
}

func decodeError(err error) error {
	var maxErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxErr):
		return &apiError{
			Status:  http.StatusRequestEntityTooLarge,
			Code:    "body_too_large",
			Message: "request body is too large (max 1 MiB)",
		}
	case errors.Is(err, io.EOF):
		return badRequest("invalid_json", "request body must not be empty")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return badRequest("unknown_field", err.Error())
	default:
		return badRequest("invalid_json", "request body contains malformed JSON")
	}
}
