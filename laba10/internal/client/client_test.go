package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"laba10/internal/api"
	"laba10/internal/auth"
	"laba10/internal/client"
	"laba10/internal/model"
	"laba10/internal/store"
)

const (
	adminEmail    = "admin@example.com"
	adminPassword = "admin123"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	hash, err := auth.HashPassword(adminPassword)
	if err != nil {
		t.Fatalf("hash admin password: %v", err)
	}
	if err := st.CreateAccount(context.Background(), &model.Account{
		Name:         "Test Admin",
		Email:        adminEmail,
		PasswordHash: hash,
		Role:         model.RoleAdmin,
	}); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(api.New(st, logger).Handler())
	t.Cleanup(ts.Close)
	return ts
}

func newAdminClient(t *testing.T, baseURL string) *client.Client {
	t.Helper()
	c := client.New(baseURL)
	if _, err := c.Login(context.Background(), model.LoginInput{
		Email: adminEmail, Password: adminPassword,
	}); err != nil {
		t.Fatalf("admin login: %v", err)
	}
	return c
}

func TestClientAuthSessionAndCRUD(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	sessionPath := filepath.Join(t.TempDir(), "session.json")

	c := client.New(ts.URL, client.WithSessionFile(sessionPath))
	if err := c.LoadSession(); err != nil {
		t.Fatalf("LoadSession on empty file: %v", err)
	}
	if c.IsAuthenticated() {
		t.Fatal("fresh client reports authenticated")
	}
	if _, _, err := c.ListUsers(ctx, client.ListOptions{}); !errors.Is(err, client.ErrNotAuthenticated) {
		t.Fatalf("ListUsers without login: %v, want ErrNotAuthenticated", err)
	}

	result, err := c.Register(ctx, model.RegisterInput{
		Name: "Client Tester", Email: "client@example.com", Password: "secret123",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if result.Token == "" || !c.IsAuthenticated() {
		t.Fatal("client is not authenticated after Register")
	}

	payload, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("read session file: %v", err)
	}
	var stored client.StoredSession
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("decode session file: %v", err)
	}
	if stored.Token != result.Token {
		t.Fatal("session file does not contain the issued token")
	}
	if stored.Account == nil || stored.Account.Email != "client@example.com" {
		t.Fatalf("unexpected stored account: %+v", stored.Account)
	}

	second := client.New(ts.URL, client.WithSessionFile(sessionPath))
	if err := second.LoadSession(); err != nil {
		t.Fatalf("second LoadSession: %v", err)
	}
	if second.Token() != result.Token {
		t.Fatal("second client did not restore the token")
	}
	account, err := second.Me(ctx)
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if account.Email != "client@example.com" {
		t.Fatalf("Me returned %q", account.Email)
	}

	admin := newAdminClient(t, ts.URL)
	created, err := admin.CreateUser(ctx, model.CreateUserInput{
		Name: "Ivan Petrov", Email: "ivan@example.com", Age: 30,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("CreateUser returned id 0")
	}

	got, err := c.GetUser(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if got.Email != "ivan@example.com" {
		t.Fatalf("GetUser returned %+v", got)
	}

	users, pagination, err := c.ListUsers(ctx, client.ListOptions{Page: 1, Limit: 10, Sort: "id", Order: "asc"})
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 1 || pagination.Total != 1 {
		t.Fatalf("ListUsers = %d users, total %d", len(users), pagination.Total)
	}

	updated, err := admin.UpdateUser(ctx, created.ID, model.UpdateUserInput{
		Name: "Ivan Sidorov", Email: "ivan.sidorov@example.com", Age: 31,
	})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if updated.Name != "Ivan Sidorov" || updated.Age != 31 {
		t.Fatalf("UpdateUser returned %+v", updated)
	}

	if err := admin.DeleteUser(ctx, created.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := c.GetUser(ctx, created.ID); err == nil {
		t.Fatal("GetUser after delete succeeded")
	}

	if err := second.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := os.Stat(sessionPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("session file still exists after logout: %v", err)
	}
	if _, err := second.Me(ctx); !errors.Is(err, client.ErrNotAuthenticated) {
		t.Fatalf("Me after logout: %v, want ErrNotAuthenticated", err)
	}

	_, err = c.Me(ctx)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || apiErr.Code != "invalid_token" {
		t.Fatalf("Me with revoked token: %v, want 401 invalid_token", err)
	}
}

func TestClientParsesValidationErrors(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()

	c := newAdminClient(t, ts.URL)

	_, err := c.CreateUser(ctx, model.CreateUserInput{Name: "X", Email: "bad", Age: 999})
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("CreateUser error = %v, want *client.APIError", err)
	}
	if apiErr.Status != 422 || apiErr.Code != "validation_failed" {
		t.Fatalf("unexpected error: %+v", apiErr)
	}
	if apiErr.Details["email"] == "" || apiErr.Details["age"] == "" {
		t.Fatalf("details were not parsed: %+v", apiErr.Details)
	}
	if apiErr.RequestID == "" {
		t.Fatal("request id was not captured")
	}
}

func TestClientInvalidTokenFromServer(t *testing.T) {
	ts := newTestServer(t)
	sessionPath := filepath.Join(t.TempDir(), "session.json")

	stored := client.StoredSession{
		BaseURL:   ts.URL,
		Token:     "not-a-real-token",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	payload, _ := json.Marshal(stored)
	if err := os.WriteFile(sessionPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	c := client.New(ts.URL, client.WithSessionFile(sessionPath))
	if err := c.LoadSession(); err != nil {
		t.Fatalf("LoadSession: %v", err)
	}

	_, _, err := c.ListUsers(context.Background(), client.ListOptions{})
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || apiErr.Code != "invalid_token" {
		t.Fatalf("ListUsers = %v, want 401 invalid_token", err)
	}
}

func TestExpiredSessionFileIsRemoved(t *testing.T) {
	ts := newTestServer(t)
	sessionPath := filepath.Join(t.TempDir(), "session.json")

	stored := client.StoredSession{
		BaseURL:   ts.URL,
		Token:     "expired-token",
		ExpiresAt: time.Now().Add(-time.Minute),
	}
	payload, _ := json.Marshal(stored)
	if err := os.WriteFile(sessionPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	c := client.New(ts.URL, client.WithSessionFile(sessionPath))
	err := c.LoadSession()
	if !errors.Is(err, client.ErrSessionExpired) {
		t.Fatalf("LoadSession = %v, want ErrSessionExpired", err)
	}
	if c.IsAuthenticated() {
		t.Fatal("expired session is still considered authenticated")
	}
	if _, err := os.Stat(sessionPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired session file was not removed: %v", err)
	}
}

func TestTransportError(t *testing.T) {
	c := client.New("http://127.0.0.1:1", client.WithTimeout(500*time.Millisecond))
	_, err := c.Health(context.Background())
	var transportErr *client.TransportError
	if !errors.As(err, &transportErr) {
		t.Fatalf("Health = %v, want *client.TransportError", err)
	}
}

func TestClientSessionManagement(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()

	first := newAdminClient(t, ts.URL)
	second := newAdminClient(t, ts.URL)

	sessions, err := second.ListSessions(ctx)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("ListSessions returned %d sessions, want 2", len(sessions))
	}
	current := 0
	for _, session := range sessions {
		if session.Current {
			current++
		}
		if session.LastUsedAt.IsZero() || session.ExpiresAt.IsZero() {
			t.Fatalf("incomplete session: %+v", session)
		}
	}
	if current != 1 {
		t.Fatalf("%d sessions marked current, want 1", current)
	}

	revoked, err := second.RevokeOtherSessions(ctx)
	if err != nil {
		t.Fatalf("RevokeOtherSessions: %v", err)
	}
	if revoked != 1 {
		t.Fatalf("revoked %d sessions, want 1", revoked)
	}

	var apiErr *client.APIError
	if _, err := first.Me(ctx); !errors.As(err, &apiErr) || apiErr.Status != 401 {
		t.Fatalf("revoked session Me = %v, want 401", err)
	}
	if _, err := second.Me(ctx); err != nil {
		t.Fatalf("current session Me: %v", err)
	}

	remaining, err := second.ListSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || !remaining[0].Current {
		t.Fatalf("unexpected remaining sessions: %+v", remaining)
	}
}

func TestClientCookieModeUsesCSRF(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()

	c := client.New(ts.URL, client.WithCookieAuth(true))
	result, err := c.Login(ctx, model.LoginInput{Email: adminEmail, Password: adminPassword})
	if err != nil {
		t.Fatalf("cookie login: %v", err)
	}
	if result.CSRFToken == "" || c.CSRFToken() == "" {
		t.Fatal("cookie login did not provide a CSRF token")
	}

	created, err := c.CreateUser(ctx, model.CreateUserInput{
		Name: "Cookie User", Email: "cookie@example.com", Age: 30,
	})
	if err != nil {
		t.Fatalf("CreateUser in cookie mode: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("CreateUser returned id 0")
	}

	if _, err := c.RefreshCSRF(ctx); err != nil {
		t.Fatalf("RefreshCSRF: %v", err)
	}
	if _, err := c.UpdateUser(ctx, created.ID, model.UpdateUserInput{
		Name: "Cookie User 2", Email: "cookie@example.com", Age: 31,
	}); err != nil {
		t.Fatalf("UpdateUser after CSRF rotation: %v", err)
	}
}

func TestSeveralClientsConcurrently(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()

	const clients = 5
	dir := t.TempDir()

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)

	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			c := client.New(ts.URL,
				client.WithSessionFile(filepath.Join(dir, fmt.Sprintf("session-%d.json", i))))
			if err := c.LoadSession(); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}

			if _, err := c.Register(ctx, model.RegisterInput{
				Name:     fmt.Sprintf("Parallel %d", i),
				Email:    fmt.Sprintf("parallel.client.%d@example.com", i),
				Password: "secret123",
			}); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}

			admin := client.New(ts.URL,
				client.WithSessionFile(filepath.Join(dir, fmt.Sprintf("admin-%d.json", i))))
			if _, err := admin.Login(ctx, model.LoginInput{
				Email: adminEmail, Password: adminPassword,
			}); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}

			created, err := admin.CreateUser(ctx, model.CreateUserInput{
				Name:  fmt.Sprintf("Data %d", i),
				Email: fmt.Sprintf("parallel.data.%d@example.com", i),
				Age:   20 + i,
			})
			if err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}

			if _, _, err := c.ListUsers(ctx, client.ListOptions{Page: 1, Limit: 10}); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}
			if err := admin.DeleteUser(ctx, created.ID); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}
			if err := admin.Logout(ctx); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}
			if err := c.Logout(ctx); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}
		}(i)
	}
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("%d concurrent client(s) failed: %v", len(errs), errs)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("session files left after logout: %v", entries)
	}
}
