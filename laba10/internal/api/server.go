package api

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"laba10/internal/csrf"
	"laba10/internal/store"
	"laba10/internal/token"
)

const maxBodyBytes = 1 << 20

const defaultSessionTTL = 24 * time.Hour

const (
	CookieSessionName = "laba10_session"
	CookieCSRFName    = "laba10_csrf"
	HeaderCSRFName    = "X-CSRF-Token"
)

type Options struct {
	TokenTTL      time.Duration
	JWTSecret     []byte
	CSRFSecret    []byte
	SecureCookies bool
}

type Server struct {
	store         store.Store
	log           *slog.Logger
	tokens        *token.Manager
	csrf          *csrf.Manager
	secureCookies bool
}

func New(st store.Store, log *slog.Logger) *Server {
	s, err := NewWithOptions(st, log, Options{})
	if err != nil {
		panic(fmt.Sprintf("api.New: %v", err))
	}
	return s
}

func NewWithOptions(st store.Store, log *slog.Logger, opts Options) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	ttl := opts.TokenTTL
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}

	jwtSecret := opts.JWTSecret
	if len(jwtSecret) == 0 {
		generated, err := token.GenerateSecret()
		if err != nil {
			return nil, err
		}
		jwtSecret = []byte(generated)
	}
	tokens, err := token.NewManager(jwtSecret, ttl)
	if err != nil {
		return nil, fmt.Errorf("configure JWT manager: %w", err)
	}

	csrfSecret := opts.CSRFSecret
	if len(csrfSecret) == 0 {
		sum := sha256.Sum256(append(append([]byte(nil), jwtSecret...), []byte(":csrf")...))
		csrfSecret = sum[:]
	}
	csrfManager, err := csrf.NewManager(csrfSecret)
	if err != nil {
		return nil, fmt.Errorf("configure CSRF manager: %w", err)
	}

	return &Server{
		store:         st,
		log:           log,
		tokens:        tokens,
		csrf:          csrfManager,
		secureCookies: opts.SecureCookies,
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.health)

	mux.HandleFunc("POST /auth/register", s.register)
	mux.HandleFunc("POST /auth/login", s.login)

	mux.Handle("GET /auth/me", s.requireAuth(http.HandlerFunc(s.me)))
	mux.Handle("POST /auth/logout", s.requireAuth(http.HandlerFunc(s.logout)))
	mux.Handle("GET /auth/csrf", s.requireAuth(http.HandlerFunc(s.issueCSRF)))
	mux.Handle("GET /auth/sessions", s.requireAuth(http.HandlerFunc(s.listSessions)))
	mux.Handle("DELETE /auth/sessions", s.requireAuth(http.HandlerFunc(s.revokeOtherSessions)))

	mux.Handle("GET /users", s.requireAuth(http.HandlerFunc(s.listUsers)))
	mux.Handle("GET /users/{id}", s.requireAuth(http.HandlerFunc(s.getUser)))

	mux.Handle("POST /users", s.requireAuth(s.requireRole("admin", http.HandlerFunc(s.createUser))))
	mux.Handle("PUT /users/{id}", s.requireAuth(s.requireRole("admin", http.HandlerFunc(s.updateUser))))
	mux.Handle("DELETE /users/{id}", s.requireAuth(s.requireRole("admin", http.HandlerFunc(s.deleteUser))))

	mux.Handle("GET /admin/accounts", s.requireAuth(s.requireRole("admin", http.HandlerFunc(s.listAccounts))))
	mux.Handle("GET /admin/stats", s.requireAuth(s.requireRole("admin", http.HandlerFunc(s.adminStats))))

	mux.HandleFunc("/auth/register", s.methodNotAllowed("POST"))
	mux.HandleFunc("/auth/login", s.methodNotAllowed("POST"))
	mux.HandleFunc("/auth/me", s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/auth/logout", s.methodNotAllowed("POST"))
	mux.HandleFunc("/auth/csrf", s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/auth/sessions", s.methodNotAllowed("GET, HEAD, DELETE"))
	mux.HandleFunc("/users", s.methodNotAllowed("GET, HEAD, POST"))
	mux.HandleFunc("/users/{id}", s.methodNotAllowed("GET, HEAD, PUT, DELETE"))
	mux.HandleFunc("/admin/accounts", s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/admin/stats", s.methodNotAllowed("GET, HEAD"))

	mux.HandleFunc("/", s.notFound)

	return chain(mux, s.withRequestID, s.withLogging, s.withSecurityHeaders, s.withRecovery)
}

func chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
