package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"laba10/internal/api"
	"laba10/internal/auth"
	"laba10/internal/model"
	"laba10/internal/store"
	"laba10/internal/token"
)

const (
	adminEmail    = "admin@example.com"
	adminPassword = "admin123"
)

type testEnv struct {
	server     *httptest.Server
	store      *store.SQLiteStore
	adminToken string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWithOptions(t, api.Options{})
}

func newTestEnvWithOptions(t *testing.T, opts api.Options) *testEnv {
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

	seedAdmin(t, st)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server, err := api.NewWithOptions(st, logger, opts)
	if err != nil {
		t.Fatalf("new api: %v", err)
	}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	env := &testEnv{server: ts, store: st}
	env.adminToken = env.login(t, adminEmail, adminPassword).Token
	return env
}

func seedAdmin(t *testing.T, st *store.SQLiteStore) {
	t.Helper()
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
	return decodeAuthResult(t, body)
}

func (e *testEnv) login(t *testing.T, email, password string) model.AuthResult {
	t.Helper()

	resp, body := e.request(t, http.MethodPost, "/auth/login", "", model.LoginInput{
		Email: email, Password: password,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: status %d, body %s", resp.StatusCode, body)
	}
	return decodeAuthResult(t, body)
}

func decodeAuthResult(t *testing.T, body []byte) model.AuthResult {
	t.Helper()
	var envelope struct {
		Data model.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode auth response: %v", err)
	}
	if envelope.Data.Token == "" {
		t.Fatal("auth response has an empty token")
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

	resp, body = env.request(t, http.MethodGet, "/users", "not.a.jwt", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("garbage JWT: status %d, want 401, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_token" {
		t.Fatalf("error code = %q, want invalid_token", code)
	}
}

func TestJWTStructureAndClaims(t *testing.T) {
	env := newTestEnv(t)
	result := env.register(t, "JWT Tester", "jwt@example.com", "secret123")

	parts := strings.Split(result.Token, ".")
	if len(parts) != 3 {
		t.Fatalf("token is not a JWT: %q", result.Token)
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		t.Fatal(err)
	}
	if header.Alg != "HS256" || header.Typ != "JWT" {
		t.Fatalf("unexpected JWT header: %+v", header)
	}

	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Subject int64  `json:"sub"`
		Role    string `json:"role"`
		Issuer  string `json:"iss"`
		TokenID string `json:"jti"`
		Exp     int64  `json:"exp"`
	}
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Subject != result.Account.ID || claims.Role != model.RoleUser || claims.Issuer != "laba10" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if claims.TokenID == "" || claims.Exp <= time.Now().Unix() {
		t.Fatalf("token id/expiry missing: %+v", claims)
	}

	tampered := parts[0] + "." + parts[1] + "x." + parts[2]
	resp, body := env.request(t, http.MethodGet, "/auth/me", tampered, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tampered JWT: status %d, want 401, body %s", resp.StatusCode, body)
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
	if registered.TokenType != "Bearer" || registered.CSRFToken == "" {
		t.Fatalf("unexpected auth result: %+v", registered)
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

	loginResult := env.login(t, "alice@example.com", "secret123")
	if loginResult.Token == registered.Token {
		t.Fatal("login must issue a new token")
	}

	resp, body = env.request(t, http.MethodPost, "/auth/logout", loginResult.Token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: status %d, body %s", resp.StatusCode, body)
	}

	resp, body = env.request(t, http.MethodGet, "/auth/me", loginResult.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout: status %d, want 401, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_token" {
		t.Fatalf("error code = %q, want invalid_token", code)
	}

	resp, body = env.request(t, http.MethodGet, "/auth/me", registered.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first session after second logout: status %d, body %s", resp.StatusCode, body)
	}
}

func TestRBAC(t *testing.T) {
	env := newTestEnv(t)
	user := env.register(t, "Regular User", "user@example.com", "secret123")

	resp, body := env.request(t, http.MethodGet, "/users", user.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("user GET /users: status %d, body %s", resp.StatusCode, body)
	}

	cases := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/users", model.CreateUserInput{Name: "Nope", Email: "nope@example.com", Age: 20}},
		{http.MethodPut, "/users/1", model.UpdateUserInput{Name: "Nope", Email: "nope@example.com", Age: 20}},
		{http.MethodDelete, "/users/1", nil},
		{http.MethodGet, "/admin/accounts", nil},
		{http.MethodGet, "/admin/stats", nil},
	}
	for _, tc := range cases {
		resp, body := env.request(t, tc.method, tc.path, user.Token, tc.body)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s as user: status %d, want 403, body %s", tc.method, tc.path, resp.StatusCode, body)
		}
		errEnvelope := decodeError(t, body)
		if errEnvelope.Error.Code != "insufficient_role" {
			t.Fatalf("%s %s error code = %q", tc.method, tc.path, errEnvelope.Error.Code)
		}
		if errEnvelope.Error.Details["required_role"] != model.RoleAdmin {
			t.Fatalf("missing required_role detail: %+v", errEnvelope.Error.Details)
		}
	}

	resp, body = env.request(t, http.MethodGet, "/admin/accounts", env.adminToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin GET /admin/accounts: status %d, body %s", resp.StatusCode, body)
	}
	var accounts struct {
		Data []model.Account `json:"data"`
	}
	if err := json.Unmarshal(body, &accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts.Data) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(accounts.Data))
	}
	for _, account := range accounts.Data {
		if account.PasswordHash != "" {
			t.Fatal("password hash leaked through /admin/accounts")
		}
	}

	resp, body = env.request(t, http.MethodGet, "/admin/stats", env.adminToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin GET /admin/stats: status %d, body %s", resp.StatusCode, body)
	}
	var stats struct {
		Data model.AdminStats `json:"data"`
	}
	if err := json.Unmarshal(body, &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Data.Accounts != 2 || stats.Data.Admins != 1 || stats.Data.RegularUsers != 1 {
		t.Fatalf("unexpected stats: %+v", stats.Data)
	}
}

func TestAdminUserCRUD(t *testing.T) {
	env := newTestEnv(t)
	token := env.adminToken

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
	token := env.adminToken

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
		t.Fatalf("unknown route: status %d, want 404, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "not_found" {
		t.Fatalf("error code = %q, want not_found", code)
	}
}

func TestExpiredAndRevokedTokens(t *testing.T) {
	env := newTestEnvWithOptions(t, api.Options{TokenTTL: 50 * time.Millisecond})
	result := env.register(t, "Session Tester", "session@example.com", "secret123")

	time.Sleep(80 * time.Millisecond)
	resp, body := env.request(t, http.MethodGet, "/users", result.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired token: status %d, want 401, body %s", resp.StatusCode, body)
	}
	if code := decodeError(t, body).Error.Code; code != "token_expired" {
		t.Fatalf("error code = %q, want token_expired", code)
	}

	env2 := newTestEnv(t)
	resp, body = env2.request(t, http.MethodGet, "/users", "definitely-not-a-token", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown token: status %d, want 401", resp.StatusCode)
	}
	if code := decodeError(t, body).Error.Code; code != "invalid_token" {
		t.Fatalf("error code = %q, want invalid_token", code)
	}

	login := env2.login(t, adminEmail, adminPassword)
	resp, body = env2.request(t, http.MethodPost, "/auth/logout", login.Token, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: status %d, body %s", resp.StatusCode, body)
	}
	resp, body = env2.request(t, http.MethodGet, "/users", login.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token: status %d, want 401", resp.StatusCode)
	}
}

func TestCSRFProtectionWithCookieSession(t *testing.T) {
	env := newTestEnv(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	loginBody, _ := json.Marshal(model.LoginInput{Email: adminEmail, Password: adminPassword})
	resp, err := client.Post(env.server.URL+"/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cookie login: %d %s", resp.StatusCode, payload)
	}
	result := decodeAuthResult(t, payload)
	csrfToken := result.CSRFToken
	if csrfToken == "" {
		t.Fatal("login did not return a CSRF token")
	}

	baseURL := env.server.URL
	user := model.CreateUserInput{Name: "CSRF User", Email: "csrf@example.com", Age: 25}
	body, _ := json.Marshal(user)

	resp, err = client.Get(baseURL + "/users")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cookie GET /users: %d %s", resp.StatusCode, payload)
	}

	req, _ := http.NewRequest(http.MethodPost, baseURL+"/users", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cookie POST without CSRF: %d %s", resp.StatusCode, payload)
	}
	if code := decodeError(t, payload).Error.Code; code != "csrf_token_missing" {
		t.Fatalf("error code = %q, want csrf_token_missing", code)
	}

	req, _ = http.NewRequest(http.MethodPost, baseURL+"/users", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "wrong-token")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cookie POST with wrong CSRF: %d %s", resp.StatusCode, payload)
	}
	if code := decodeError(t, payload).Error.Code; code != "csrf_token_invalid" {
		t.Fatalf("error code = %q, want csrf_token_invalid", code)
	}

	req, _ = http.NewRequest(http.MethodPost, baseURL+"/users", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("cookie POST with CSRF: %d %s", resp.StatusCode, payload)
	}

	resp, body = env.request(t, http.MethodPost, "/users", env.adminToken, model.CreateUserInput{
		Name: "Bearer User", Email: "bearer@example.com", Age: 30,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bearer POST without CSRF: %d %s", resp.StatusCode, body)
	}
}

func TestSessionManagementEndpoints(t *testing.T) {
	env := newTestEnv(t)

	first := env.login(t, adminEmail, adminPassword)
	second := env.login(t, adminEmail, adminPassword)

	resp, body := env.request(t, http.MethodGet, "/auth/sessions", second.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /auth/sessions: status %d, body %s", resp.StatusCode, body)
	}
	var envelope struct {
		Data []struct {
			Current    bool      `json:"current"`
			CreatedAt  time.Time `json:"created_at"`
			ExpiresAt  time.Time `json:"expires_at"`
			LastUsedAt time.Time `json:"last_used_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Data) != 3 {
		t.Fatalf("expected 3 sessions, got %d: %s", len(envelope.Data), body)
	}
	current := 0
	for _, session := range envelope.Data {
		if session.Current {
			current++
		}
		if session.ExpiresAt.IsZero() {
			t.Fatal("session expiry was not returned")
		}
	}
	if current != 1 {
		t.Fatalf("%d sessions marked current, want 1", current)
	}
	if strings.Contains(string(body), "token") {
		t.Fatalf("session listing leaks token material: %s", body)
	}

	resp, body = env.request(t, http.MethodDelete, "/auth/sessions", second.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /auth/sessions: status %d, body %s", resp.StatusCode, body)
	}
	var revoked struct {
		Data struct {
			Revoked int `json:"revoked"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &revoked); err != nil {
		t.Fatal(err)
	}
	if revoked.Data.Revoked != 2 {
		t.Fatalf("revoked = %d, want 2", revoked.Data.Revoked)
	}

	resp, body = env.request(t, http.MethodGet, "/auth/me", first.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked session still works: %d %s", resp.StatusCode, body)
	}
	resp, body = env.request(t, http.MethodGet, "/auth/me", second.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("current session was revoked: %d %s", resp.StatusCode, body)
	}
}

func TestSessionTouchUpdatesLastUsed(t *testing.T) {
	env := newTestEnv(t)
	result := env.login(t, adminEmail, adminPassword)

	before := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	if err := env.store.TouchSession(context.Background(), tokenHashOf(t, result.Token), before); err != nil {
		t.Fatal(err)
	}

	if _, body := env.request(t, http.MethodGet, "/auth/me", result.Token, nil); len(body) == 0 {
		t.Fatal("empty response")
	}

	sessions, err := env.store.ListSessions(context.Background(), result.Account.ID)
	if err != nil {
		t.Fatal(err)
	}
	hash := tokenHashOf(t, result.Token)
	var found *model.Session
	for i := range sessions {
		if sessions[i].TokenHash == hash {
			found = &sessions[i]
		}
	}
	if found == nil {
		t.Fatalf("session %s not found in %d sessions", hash, len(sessions))
	}
	if !found.LastUsedAt.After(before) {
		t.Fatalf("last_used_at was not refreshed: %v", found.LastUsedAt)
	}
}

func tokenHashOf(t *testing.T, raw string) string {
	t.Helper()
	return token.Hash(raw)
}

func TestCSRFTokenRotation(t *testing.T) {
	env := newTestEnv(t)

	resp, body := env.request(t, http.MethodGet, "/auth/csrf", env.adminToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("csrf: status %d, body %s", resp.StatusCode, body)
	}
	var envelope struct {
		Data struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Data.CSRFToken == "" {
		t.Fatal("empty CSRF token")
	}
	setCookie := resp.Header.Get("Set-Cookie")
	if !strings.Contains(setCookie, api.CookieCSRFName) {
		t.Fatalf("response does not set the CSRF cookie: %q", setCookie)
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
			result, err := env.registerNoFail(fmt.Sprintf("Client %d", i), email, "secret123")
			if err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}

			admin, err := env.loginNoFail(adminEmail, adminPassword)
			if err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}

			userEmail := fmt.Sprintf("parallel.user.%d@example.com", i)
			created, err := env.createNoFail(admin.Token, model.CreateUserInput{
				Name: fmt.Sprintf("Data %d", i), Email: userEmail, Age: 20 + i,
			})
			if err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}
			if _, err := env.getNoFail(result.Token, created.ID); err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
				return
			}
			if err := env.deleteNoFail(admin.Token, created.ID); err != nil {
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

func (e *testEnv) registerNoFail(name, email, password string) (model.AuthResult, error) {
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
	return decodeAuthNoFail(body)
}

func (e *testEnv) loginNoFail(email, password string) (model.AuthResult, error) {
	payload, _ := json.Marshal(model.LoginInput{Email: email, Password: password})
	resp, err := e.server.Client().Post(e.server.URL+"/auth/login", "application/json", bytes.NewReader(payload))
	if err != nil {
		return model.AuthResult{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return model.AuthResult{}, fmt.Errorf("login %s: HTTP %d: %s", email, resp.StatusCode, body)
	}
	return decodeAuthNoFail(body)
}

func decodeAuthNoFail(body []byte) (model.AuthResult, error) {
	var envelope struct {
		Data model.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return model.AuthResult{}, err
	}
	if envelope.Data.Token == "" {
		return model.AuthResult{}, fmt.Errorf("empty token")
	}
	return envelope.Data, nil
}

func (e *testEnv) createNoFail(token string, in model.CreateUserInput) (*model.User, error) {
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

func (e *testEnv) getNoFail(token string, id int64) (*model.User, error) {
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

func (e *testEnv) deleteNoFail(token string, id int64) error {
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
