package api

import (
	"log/slog"
	"net/http"

	"laba8/internal/store"
)

const maxBodyBytes = 1 << 20

type Server struct {
	store store.UserStore
	log   *slog.Logger
}

func New(st store.UserStore, log *slog.Logger) *Server {
	return &Server{store: st, log: log}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.health)

	mux.HandleFunc("GET /users", s.listUsers)
	mux.HandleFunc("POST /users", s.createUser)
	mux.HandleFunc("GET /users/{id}", s.getUser)
	mux.HandleFunc("PUT /users/{id}", s.updateUser)
	mux.HandleFunc("DELETE /users/{id}", s.deleteUser)

	mux.HandleFunc("/users", s.methodNotAllowed("GET, HEAD, POST"))
	mux.HandleFunc("/users/{id}", s.methodNotAllowed("GET, HEAD, PUT, DELETE"))

	mux.HandleFunc("/", s.notFound)

	return chain(mux, s.withRequestID, s.withLogging, s.withRecovery)
}

func chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
