package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"laba9/internal/api"
	"laba9/internal/auth"
	"laba9/internal/model"
	"laba9/internal/store"
)

type testEnv struct {
	server *httptest.Server
	store  *store.SQLiteStore
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(api.New(st, logger).Handler())
	t.Cleanup(ts.Close)

	return &testEnv{server: ts, store: st}
}

func (e *testEnv) request(t *testing.T, method, path, token string, body any) (*http.Response, []byte) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	resp.Body.Close()
	return resp, payload
}

func (e *testEnv) register(t *testing.T, name, email, password string) model.AuthResult {
	t.Helper()

	resp, body := e.request(t, http.MethodPost, "/auth/register", "", model.RegisterInput{
		Name:     name,
		Email:    email,
		Password: password,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: status %d, body %s", resp.StatusCode, body)
	}

	var envelope struct {
		Data model.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if envelope.Data.Token == "" {
		t.Fatal("register returned an empty token")
	}
	return envelope.Data
}

type errorEnvelope struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details map[string]string `json:"details"`
	} `json:"error"`
}

func decodeError(t *testing.T, body []byte) errorEnvelope {
	t.Helper()
	var envelope errorEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode error response: %v (body %s)", err, body)
	}
	return envelope
}

func TestHealthAndAuthRequired(t *testing.T) {
	env := newTestEnv(t)

	resp, body := env.request(t, http.MethodGet, "/health", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health: status %d, body %s", resp.StatusCode, body)
	}
	if string(body) != "{\"status\":\"ok\"}\n" {
		t.Fatalf("health body = %q", body)
	}

	resp, body = env.request(t, http.MethodGet, "/users", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /users without token: status %d, want 401", resp.StatusCode)
	}
	if got := resp.Header.Get("WWW-Authenticate"); got == "" {
		t.Fatal("401 response has no WWW-Authenticate header")
	}
	if code := decodeError(t, body).Error.Code; code != "missing_token" {
		t.Fatalf("error code = %q, want missing_token", code)
	}

	req, err := http.NewRequest(http.MethodGet, env.server.URL+"/users", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Token abc")
	resp, err = env.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("malformed auth: status %d, want 401", resp.StatusCode)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_token" {
		t.Fatalf("error code = %q, want invalid_token", code)
	}
}

func TestRegisterLoginMeLogout(t *testing.T) {
	env := newTestEnv(t)

	registered := env.register(t, "Alice", "alice@example.com", "secret123")
	if registered.Account == nil || registered.Account.Email != "alice@example.com" {
		t.Fatalf("unexpected account: %+v", registered.Account)
	}
	if registered.Account.PasswordHash != "" {
		t.Fatal("password hash leaked into the API response")
	}
	if registered.TokenType != "Bearer" {
		t.Fatalf("token type = %q, want Bearer", registered.TokenType)
	}
	if !registered.ExpiresAt.After(time.Now()) {
		t.Fatalf("token expires in the past: %v", registered.ExpiresAt)
	}

	resp, body := env.request(t, http.MethodGet, "/auth/me", registered.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me: status %d, body %s", resp.StatusCode, body)
	}

	resp, body = env.request(t, http.MethodPost, "/auth/register", "", model.RegisterInput{
		Name: "Alice Again", Email: "alice@example.com", Password: "secret123",
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate register: status %d, want 409, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "email_taken" {
		t.Fatalf("error code = %q, want email_taken", code)
	}

	resp, body = env.request(t, http.MethodPost, "/auth/login", "", model.LoginInput{
		Email: "alice@example.com", Password: "wrong-password",
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: status %d, want 401, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_credentials" {
		t.Fatalf("error code = %q, want invalid_credentials", code)
	}

	resp, body = env.request(t, http.MethodPost, "/auth/login", "", model.LoginInput{
		Email: "alice@example.com", Password: "secret123",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: status %d, body %s", resp.StatusCode, body)
	}
	var loginEnvelope struct {
		Data model.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(body, &loginEnvelope); err != nil {
		t.Fatal(err)
	}
	if loginEnvelope.Data.Token == "" || loginEnvelope.Data.Token == registered.Token {
		t.Fatal("login must issue a new, non-empty token")
	}

	resp, body = env.request(t, http.MethodPost, "/auth/logout", loginEnvelope.Data.Token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: status %d, body %s", resp.StatusCode, body)
	}

	resp, body = env.request(t, http.MethodGet, "/auth/me", loginEnvelope.Data.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout: status %d, want 401", resp.StatusCode)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_token" {
		t.Fatalf("error code = %q, want invalid_token", code)
	}

	resp, body = env.request(t, http.MethodGet, "/auth/me", registered.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first session after second logout: status %d, body %s", resp.StatusCode, body)
	}
}

func TestUserCRUD(t *testing.T) {
	env := newTestEnv(t)
	authResult := env.register(t, "CRUD Tester", "crud@example.com", "secret123")
	token := authResult.Token

	resp, body := env.request(t, http.MethodPost, "/users", token, model.CreateUserInput{
		Name: "Ivan Petrov", Email: "ivan@example.com", Age: 30,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", resp.StatusCode, body)
	}
	if loc := resp.Header.Get("Location"); loc == "" {
		t.Fatal("create response has no Location header")
	}

	var created struct {
		Data model.User `json:"data"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	id := created.Data.ID
	if id <= 0 || created.Data.Name != "Ivan Petrov" || created.Data.Age != 30 {
		t.Fatalf("unexpected created user: %+v", created.Data)
	}

	resp, body = env.request(t, http.MethodGet, fmt.Sprintf("/users/%d", id), token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status %d, body %s", resp.StatusCode, body)
	}

	resp, body = env.request(t, http.MethodPut, fmt.Sprintf("/users/%d", id), token, model.UpdateUserInput{
		Name: "Ivan Sidorov", Email: "ivan.sidorov@example.com", Age: 31,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update: status %d, body %s", resp.StatusCode, body)
	}
	var updated struct {
		Data model.User `json:"data"`
	}
	if err := json.Unmarshal(body, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Data.Name != "Ivan Sidorov" || updated.Data.Email != "ivan.sidorov@example.com" || updated.Data.Age != 31 {
		t.Fatalf("unexpected updated user: %+v", updated.Data)
	}
	if !updated.Data.CreatedAt.Equal(created.Data.CreatedAt) {
		t.Fatal("created_at changed after update")
	}

	resp, body = env.request(t, http.MethodGet, "/users?name=sidorov&sort=age&order=desc", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: status %d, body %s", resp.StatusCode, body)
	}
	var list struct {
		Data       []model.User `json:"data"`
		Pagination struct {
			Page       int `json:"page"`
			Limit      int `json:"limit"`
			Total      int `json:"total"`
			TotalPages int `json:"total_pages"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	if list.Pagination.Total != 1 || len(list.Data) != 1 || list.Data[0].ID != id {
		t.Fatalf("unexpected list response: %+v", list)
	}

	resp, body = env.request(t, http.MethodDelete, fmt.Sprintf("/users/%d", id), token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: status %d, body %s", resp.StatusCode, body)
	}

	resp, body = env.request(t, http.MethodGet, fmt.Sprintf("/users/%d", id), token, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get deleted: status %d, want 404", resp.StatusCode)
	}
	if code := decodeError(t, body).Error.Code; code != "user_not_found" {
		t.Fatalf("error code = %q, want user_not_found", code)
	}
}

func TestValidationAndRoutingErrors(t *testing.T) {
	env := newTestEnv(t)
	token := env.register(t, "Validator", "validator@example.com", "secret123").Token

	resp, body := env.request(t, http.MethodPost, "/users", token, map[string]any{
		"name": "A", "email": "not-an-email", "age": 200,
	})
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid user: status %d, want 422, body %s", resp.StatusCode, body)
	}
	errEnvelope := decodeError(t, body)
	if errEnvelope.Error.Code != "validation_failed" {
		t.Fatalf("error code = %q", errEnvelope.Error.Code)
	}
	if _, ok := errEnvelope.Error.Details["email"]; !ok {
		t.Fatalf("missing email detail: %+v", errEnvelope.Error.Details)
	}

	resp, body = env.request(t, http.MethodPost, "/users", token, map[string]any{
		"name": "Valid Name", "email": "valid@example.com", "age": 20, "role": "admin",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field: status %d, want 400, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "unknown_field" {
		t.Fatalf("error code = %q, want unknown_field", code)
	}

	resp, body = env.request(t, http.MethodGet, "/users/abc", token, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid id: status %d, want 400, body %s", resp.StatusCode, body)
	}

	resp, body = env.request(t, http.MethodPatch, "/users/1", token, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("PATCH: status %d, want 405, body %s", resp.StatusCode, body)
	}
	if allow := resp.Header.Get("Allow"); allow == "" {
		t.Fatal("405 response has no Allow header")
	}

	resp, body = env.request(t, http.MethodGet, "/nope", token, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route: status %d, want 404", resp.StatusCode)
	}
	if code := decodeError(t, body).Error.Code; code != "not_found" {
		t.Fatalf("error code = %q, want not_found", code)
	}
}

func TestExpiredAndRevokedTokens(t *testing.T) {
	env := newTestEnv(t)
	authResult := env.register(t, "Session Tester", "session@example.com", "secret123")

	raw := "expired-token"
	session := &model.Session{
		TokenHash:  auth.HashToken(raw),
		AccountID:  authResult.Account.ID,
		CreatedAt:  time.Now().Add(-2 * time.Hour),
		ExpiresAt:  time.Now().Add(-time.Hour),
		LastUsedAt: time.Now().Add(-2 * time.Hour),
	}
	if err := env.store.CreateSession(context.Background(), session); err != nil {
		t.Fatalf("create expired session: %v", err)
	}

	resp, body := env.request(t, http.MethodGet, "/users", raw, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired token: status %d, want 401, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "token_expired" {
		t.Fatalf("error code = %q, want token_expired", code)
	}

	resp, body = env.request(t, http.MethodGet, "/users", "definitely-not-a-token", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown token: status %d, want 401", resp.StatusCode)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_token" {
		t.Fatalf("error code = %q, want invalid_token", code)
	}

	resp, body = env.request(t, http.MethodPost, "/auth/logout", authResult.Token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: status %d, body %s", resp.StatusCode, body)
	}
	resp, body = env.request(t, http.MethodGet, "/users", authResult.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token: status %d, want 401", resp.StatusCode)
	}
}

func TestConcurrentClients(t *testing.T) {
	env := newTestEnv(t)

	const clients = 8
	var (
		wg     sync.WaitGroup
		errsMu sync.Mutex
		errs   []error
	)

	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			email := fmt.Sprintf("parallel.%d@example.com", i)
			result, err := env.registerNoFail(t, fmt.Sprintf("Client %d", i), email, "secret123")
			if err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}

			userEmail := fmt.Sprintf("parallel.user.%d@example.com", i)
			created, err := env.createNoFail(t, result.Token, model.CreateUserInput{
				Name: fmt.Sprintf("Data %d", i), Email: userEmail, Age: 20 + i,
			})
			if err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}
			if _, err := env.getNoFail(t, result.Token, created.ID); err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}
			if err := env.deleteNoFail(t, result.Token, created.ID); err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}
		}(i)
	}
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("%d concurrent client(s) failed: %v", len(errs), errs)
	}
}

func (e *testEnv) registerNoFail(t *testing.T, name, email, password string) (model.AuthResult, error) {
	t.Helper()
	payload, _ := json.Marshal(model.RegisterInput{Name: name, Email: email, Password: password})
	resp, err := e.server.Client().Post(e.server.URL+"/auth/register", "application/json", bytes.NewReader(payload))
	if err != nil {
		return model.AuthResult{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		return model.AuthResult{}, fmt.Errorf("register %s: HTTP %d: %s", email, resp.StatusCode, body)
	}
	var envelope struct {
		Data model.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return model.AuthResult{}, err
	}
	return envelope.Data, nil
}

func (e *testEnv) createNoFail(t *testing.T, token string, in model.CreateUserInput) (*model.User, error) {
	t.Helper()
	payload, _ := json.Marshal(in)
	req, _ := http.NewRequest(http.MethodPost, e.server.URL+"/users", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := e.server.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("create: HTTP %d: %s", resp.StatusCode, body)
	}
	var envelope struct {
		Data model.User `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

func (e *testEnv) getNoFail(t *testing.T, token string, id int64) (*model.User, error) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/users/%d", e.server.URL, id), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := e.server.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get %d: HTTP %d: %s", id, resp.StatusCode, body)
	}
	var envelope struct {
		Data model.User `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

func (e *testEnv) deleteNoFail(t *testing.T, token string, id int64) error {
	t.Helper()
	req, _ := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/users/%d", e.server.URL, id), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := e.server.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("delete %d: HTTP %d: %s", id, resp.StatusCode, body)
	}
	return nil
}
