package api

import (
	"context"
	"net/http"
	"strconv"

	"laba8/internal/model"
	"laba8/internal/validation"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	params, err := parseListParams(r)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	users, total, err := s.store.List(r.Context(), params)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + params.Limit - 1) / params.Limit
	}

	writeJSON(w, http.StatusOK, listResponse{
		Data: users,
		Pagination: pagination{
			Page:       params.Page,
			Limit:      params.Limit,
			Total:      total,
			TotalPages: totalPages,
		},
	})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in model.CreateUserInput
	if err := s.decodeJSON(w, r, &in); err != nil {
		s.handleError(w, r, err)
		return
	}

	validation.NormalizeCreate(&in)
	if errs := validation.ValidateCreate(in); errs != nil {
		s.handleError(w, r, errs)
		return
	}

	u := &model.User{Name: in.Name, Email: in.Email, Age: in.Age}
	if err := s.store.Create(r.Context(), u); err != nil {
		s.handleError(w, r, err)
		return
	}

	w.Header().Set("Location", "/users/"+strconv.FormatInt(u.ID, 10))
	writeJSON(w, http.StatusCreated, dataResponse{Data: u})
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	u, err := s.store.GetByID(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, dataResponse{Data: u})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	var in model.UpdateUserInput
	if err := s.decodeJSON(w, r, &in); err != nil {
		s.handleError(w, r, err)
		return
	}

	validation.NormalizeUpdate(&in)
	if errs := validation.ValidateUpdate(in); errs != nil {
		s.handleError(w, r, errs)
		return
	}

	u := &model.User{ID: id, Name: in.Name, Email: in.Email, Age: in.Age}
	if err := s.store.Update(r.Context(), u); err != nil {
		s.handleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, dataResponse{Data: u})
}

func (s *Server) methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		s.handleError(w, r, &apiError{
			Status:  http.StatusMethodNotAllowed,
			Code:    "method_not_allowed",
			Message: r.Method + " is not allowed for this route",
		})
	}
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		s.handleError(w, r, err)
		return
	}

	if err := s.store.Delete(r.Context(), id); err != nil {
		s.handleError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.handleError(w, r, &apiError{
		Status:  http.StatusNotFound,
		Code:    "not_found",
		Message: "route not found",
	})
}

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyRequestID).(string)
	return id
}

func parseID(r *http.Request) (int64, error) {
	raw := r.PathValue("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, &apiError{
			Status:  http.StatusBadRequest,
			Code:    "invalid_id",
			Message: "id must be a positive integer",
			Details: map[string]string{"id": "invalid user id"},
		}
	}
	return id, nil
}
