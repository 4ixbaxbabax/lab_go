package api

import (
	"log/slog"
	"net/http"
	"time"

	"laba9/internal/store"
)

const maxBodyBytes = 1 << 20

const defaultSessionTTL = 24 * time.Hour

type Server struct {
	store    store.Store
	log      *slog.Logger
	tokenTTL time.Duration
}

func New(st store.Store, log *slog.Logger) *Server {
	return &Server{store: st, log: log, tokenTTL: defaultSessionTTL}
}

func NewWithTokenTTL(st store.Store, log *slog.Logger, ttl time.Duration) *Server {
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}
	return &Server{store: st, log: log, tokenTTL: ttl}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.health)

	mux.HandleFunc("POST /auth/register", s.register)
	mux.HandleFunc("POST /auth/login", s.login)

	mux.Handle("GET /auth/me", s.requireAuth(http.HandlerFunc(s.me)))
	mux.Handle("POST /auth/logout", s.requireAuth(http.HandlerFunc(s.logout)))

	mux.Handle("GET /users", s.requireAuth(http.HandlerFunc(s.listUsers)))
	mux.Handle("POST /users", s.requireAuth(http.HandlerFunc(s.createUser)))
	mux.Handle("GET /users/{id}", s.requireAuth(http.HandlerFunc(s.getUser)))
	mux.Handle("PUT /users/{id}", s.requireAuth(http.HandlerFunc(s.updateUser)))
	mux.Handle("DELETE /users/{id}", s.requireAuth(http.HandlerFunc(s.deleteUser)))

	mux.HandleFunc("/auth/register", s.methodNotAllowed("POST"))
	mux.HandleFunc("/auth/login", s.methodNotAllowed("POST"))
	mux.HandleFunc("/auth/me", s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/auth/logout", s.methodNotAllowed("POST"))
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
