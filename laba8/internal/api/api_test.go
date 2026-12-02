package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"laba8/internal/api"
	"laba8/internal/model"
	"laba8/internal/store"
)

type testEnv struct {
	t     *testing.T
	http  *httptest.Server
	store *store.SQLiteStore
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	st, err := store.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(api.New(st, logger).Handler())

	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})

	return &testEnv{t: t, http: srv, store: st}
}

func (e *testEnv) request(method, path string, body any) (int, http.Header, []byte) {
	e.t.Helper()

	var reader io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			reader = strings.NewReader(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				e.t.Fatalf("marshal request body: %v", err)
			}
			reader = bytes.NewReader(b)
		}
	}

	req, err := http.NewRequest(method, e.http.URL+path, reader)
	if err != nil {
		e.t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := e.http.Client().Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response body: %v", err)
	}
	return resp.StatusCode, resp.Header, raw
}

func (e *testEnv) createUser(name, email string, age int) model.User {
	e.t.Helper()
	status, _, body := e.request(http.MethodPost, "/users", model.CreateUserInput{
		Name: name, Email: email, Age: age,
	})
	if status != http.StatusCreated {
		e.t.Fatalf("create user: got status %d, body %s", status, body)
	}
	return decodeUser(e.t, body)
}

type userPayload struct {
	Data model.User `json:"data"`
}

type listPayload struct {
	Data       []model.User `json:"data"`
	Pagination struct {
		Page       int `json:"page"`
		Limit      int `json:"limit"`
		Total      int `json:"total"`
		TotalPages int `json:"total_pages"`
	} `json:"pagination"`
}

type errorPayload struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details map[string]string `json:"details"`
	} `json:"error"`
}

func decodeUser(t *testing.T, body []byte) model.User {
	t.Helper()
	var p userPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode user response %q: %v", body, err)
	}
	return p.Data
}

func decodeList(t *testing.T, body []byte) listPayload {
	t.Helper()
	var p listPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode list response %q: %v", body, err)
	}
	return p
}

func decodeError(t *testing.T, body []byte) errorPayload {
	t.Helper()
	var p errorPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode error response %q: %v", body, err)
	}
	return p
}

func TestHealth(t *testing.T) {
	env := newTestEnv(t)

	status, _, body := env.request(http.MethodGet, "/health", nil)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}
	if !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestCreateUser(t *testing.T) {
	env := newTestEnv(t)

	status, headers, body := env.request(http.MethodPost, "/users", model.CreateUserInput{
		Name:  "  Alice Johnson ",
		Email: "  Alice@Example.COM ",
		Age:   28,
	})

	if status != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", status, body)
	}
	if got := headers.Get("Location"); got != "/users/1" {
		t.Errorf("Location = %q, want /users/1", got)
	}
	if ct := headers.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	u := decodeUser(t, body)
	if u.ID != 1 {
		t.Errorf("id = %d, want 1", u.ID)
	}
	if u.Name != "Alice Johnson" {
		t.Errorf("name = %q, want %q", u.Name, "Alice Johnson")
	}
	if u.Email != "alice@example.com" {
		t.Errorf("email = %q, want alice@example.com", u.Email)
	}
	if u.Age != 28 {
		t.Errorf("age = %d, want 28", u.Age)
	}
	if u.CreatedAt.IsZero() || u.UpdatedAt.IsZero() {
		t.Errorf("timestamps must be set: %+v", u)
	}
}

func TestCreateUserValidation(t *testing.T) {
	env := newTestEnv(t)

	tests := []struct {
		name       string
		body       any
		wantStatus int
		wantCode   string
		wantField  string
	}{
		{
			name:       "empty object",
			body:       "{}",
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "name",
		},
		{
			name:       "name too short",
			body:       `{"name":"A","email":"a@example.com","age":30}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "name",
		},
		{
			name:       "invalid email",
			body:       `{"name":"Alice","email":"not-an-email","age":30}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "email",
		},
		{
			name:       "age zero",
			body:       `{"name":"Alice","email":"alice@example.com","age":0}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "age",
		},
		{
			name:       "age too big",
			body:       `{"name":"Alice","email":"alice@example.com","age":151}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "age",
		},
		{
			name:       "unknown field",
			body:       `{"name":"Alice","email":"alice@example.com","age":30,"password":"secret"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "unknown_field",
		},
		{
			name:       "malformed json",
			body:       `{"name":`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
		{
			name:       "wrong age type",
			body:       `{"name":"Alice","email":"alice@example.com","age":"30"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
		{
			name:       "trailing json",
			body:       `{"name":"Alice","email":"alice@example.com","age":30}{"x":1}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
		{
			name:       "empty body",
			body:       "",
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, _, body := env.request(http.MethodPost, "/users", tc.body)
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", status, tc.wantStatus, body)
			}
			apiErr := decodeError(t, body)
			if apiErr.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", apiErr.Error.Code, tc.wantCode)
			}
			if tc.wantField != "" {
				if _, ok := apiErr.Error.Details[tc.wantField]; !ok {
					t.Errorf("details = %v, want field %q", apiErr.Error.Details, tc.wantField)
				}
			}
		})
	}
}

func TestCreateUserDuplicateEmail(t *testing.T) {
	env := newTestEnv(t)
	env.createUser("Alice", "alice@example.com", 28)

	status, _, body := env.request(http.MethodPost, "/users", model.CreateUserInput{
		Name: "Another Alice", Email: "ALICE@example.com", Age: 30,
	})
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %s)", status, body)
	}
	if code := decodeError(t, body).Error.Code; code != "email_taken" {
		t.Errorf("code = %q, want email_taken", code)
	}
}

func TestGetUser(t *testing.T) {
	env := newTestEnv(t)
	created := env.createUser("Alice", "alice@example.com", 28)

	t.Run("found", func(t *testing.T) {
		status, _, body := env.request(http.MethodGet, "/users/"+strconv.FormatInt(created.ID, 10), nil)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %s)", status, body)
		}
		got := decodeUser(t, body)
		if got != created {
			t.Errorf("got %+v, want %+v", got, created)
		}
	})

	t.Run("not found", func(t *testing.T) {
		status, _, body := env.request(http.MethodGet, "/users/99999", nil)
		if status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
		if code := decodeError(t, body).Error.Code; code != "user_not_found" {
			t.Errorf("code = %q, want user_not_found", code)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		status, _, body := env.request(http.MethodGet, "/users/abc", nil)
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", status)
		}
		if code := decodeError(t, body).Error.Code; code != "invalid_id" {
			t.Errorf("code = %q, want invalid_id", code)
		}
	})
}

func TestUpdateUser(t *testing.T) {
	env := newTestEnv(t)
	created := env.createUser("Alice", "alice@example.com", 28)
	path := "/users/" + strconv.FormatInt(created.ID, 10)

	t.Run("success", func(t *testing.T) {
		status, _, body := env.request(http.MethodPut, path, model.UpdateUserInput{
			Name: "Alice Cooper", Email: "alice.cooper@example.com", Age: 29,
		})
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %s)", status, body)
		}
		updated := decodeUser(t, body)
		if updated.ID != created.ID || updated.Name != "Alice Cooper" ||
			updated.Email != "alice.cooper@example.com" || updated.Age != 29 {
			t.Errorf("unexpected updated user: %+v", updated)
		}
		if updated.CreatedAt.UnixMilli() != created.CreatedAt.UnixMilli() {
			t.Errorf("created_at changed: %v -> %v", created.CreatedAt, updated.CreatedAt)
		}
		if updated.UpdatedAt.Before(created.UpdatedAt) {
			t.Errorf("updated_at not refreshed: %v -> %v", created.UpdatedAt, updated.UpdatedAt)
		}

		status, _, body = env.request(http.MethodGet, path, nil)
		if status != http.StatusOK {
			t.Fatalf("get after update: status %d", status)
		}
		if got := decodeUser(t, body); got.Name != "Alice Cooper" {
			t.Errorf("name after reload = %q", got.Name)
		}
	})

	t.Run("not found", func(t *testing.T) {
		status, _, _ := env.request(http.MethodPut, "/users/424242", model.UpdateUserInput{
			Name: "Ghost", Email: "ghost@example.com", Age: 30,
		})
		if status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})

	t.Run("invalid body", func(t *testing.T) {
		status, _, body := env.request(http.MethodPut, path, model.UpdateUserInput{
			Name: "Alice", Email: "bad-email", Age: 30,
		})
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422 (body %s)", status, body)
		}
		if _, ok := decodeError(t, body).Error.Details["email"]; !ok {
			t.Error("expected an email detail")
		}
	})

	t.Run("duplicate email", func(t *testing.T) {
		other := env.createUser("Bob", "bob@example.com", 33)
		env.createUser("Carol", "carol@example.com", 41)

		status, _, body := env.request(http.MethodPut, "/users/"+strconv.FormatInt(other.ID, 10), model.UpdateUserInput{
			Name: "Bob", Email: "carol@example.com", Age: 33,
		})
		if status != http.StatusConflict {
			t.Fatalf("status = %d, want 409 (body %s)", status, body)
		}
	})
}

func TestDeleteUser(t *testing.T) {
	env := newTestEnv(t)
	created := env.createUser("Alice", "alice@example.com", 28)
	path := "/users/" + strconv.FormatInt(created.ID, 10)

	status, _, body := env.request(http.MethodDelete, path, nil)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", status, body)
	}
	if len(body) != 0 {
		t.Errorf("204 response must have an empty body, got %q", body)
	}

	status, _, _ = env.request(http.MethodGet, path, nil)
	if status != http.StatusNotFound {
		t.Fatalf("get after delete: status = %d, want 404", status)
	}

	status, _, _ = env.request(http.MethodDelete, path, nil)
	if status != http.StatusNotFound {
		t.Fatalf("second delete: status = %d, want 404", status)
	}

	status, _, _ = env.request(http.MethodDelete, "/users/abc", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid id delete: status = %d, want 400", status)
	}
}

func TestListUsersPaginationAndFiltering(t *testing.T) {
	env := newTestEnv(t)

	for i := 0; i < 25; i++ {
		env.createUser(
			fmt.Sprintf("User%02d", i),
			fmt.Sprintf("user%02d@example.com", i),
			20+i%10,
		)
	}

	t.Run("default page", func(t *testing.T) {
		status, _, body := env.request(http.MethodGet, "/users", nil)
		if status != http.StatusOK {
			t.Fatalf("status = %d", status)
		}
		list := decodeList(t, body)
		if len(list.Data) != 10 {
			t.Errorf("items = %d, want 10", len(list.Data))
		}
		if list.Pagination.Page != 1 || list.Pagination.Limit != 10 ||
			list.Pagination.Total != 25 || list.Pagination.TotalPages != 3 {
			t.Errorf("pagination = %+v", list.Pagination)
		}
	})

	t.Run("second page", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?page=2&limit=10", nil)
		list := decodeList(t, body)
		if len(list.Data) != 10 || list.Pagination.Page != 2 {
			t.Errorf("got %d items on page %d", len(list.Data), list.Pagination.Page)
		}
		if list.Data[0].ID != 11 {
			t.Errorf("first id on page 2 = %d, want 11", list.Data[0].ID)
		}
	})

	t.Run("last partial page", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?page=3&limit=10", nil)
		list := decodeList(t, body)
		if len(list.Data) != 5 {
			t.Errorf("items = %d, want 5", len(list.Data))
		}
	})

	t.Run("page out of range", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?page=4&limit=10", nil)
		list := decodeList(t, body)
		if len(list.Data) != 0 {
			t.Errorf("items = %d, want 0", len(list.Data))
		}
		if list.Pagination.Total != 25 {
			t.Errorf("total = %d, want 25", list.Pagination.Total)
		}
	})

	t.Run("name filter", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?name=User1&limit=100", nil)
		list := decodeList(t, body)
		if list.Pagination.Total != 10 {
			t.Errorf("total = %d, want 10", list.Pagination.Total)
		}
		for _, u := range list.Data {
			if !strings.HasPrefix(u.Name, "User1") {
				t.Errorf("unexpected name %q", u.Name)
			}
		}
	})

	t.Run("age range filter", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?min_age=28&max_age=29&limit=100", nil)
		list := decodeList(t, body)
		if list.Pagination.Total != 4 {
			t.Errorf("total = %d, want 4", list.Pagination.Total)
		}
		for _, u := range list.Data {
			if u.Age < 28 || u.Age > 29 {
				t.Errorf("age %d outside [28,29]", u.Age)
			}
		}
	})

	t.Run("exact age filter", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?age=25&limit=100", nil)
		if total := decodeList(t, body).Pagination.Total; total != 2 {
			t.Errorf("total = %d, want 2", total)
		}
	})

	t.Run("sort by age desc", func(t *testing.T) {
		_, _, body := env.request(http.MethodGet, "/users?sort=age&order=desc&limit=100", nil)
		list := decodeList(t, body)
		if len(list.Data) != 25 {
			t.Fatalf("items = %d", len(list.Data))
		}
		for i := 1; i < len(list.Data); i++ {
			if list.Data[i-1].Age < list.Data[i].Age {
				t.Errorf("not sorted desc at %d: %d then %d", i, list.Data[i-1].Age, list.Data[i].Age)
			}
		}
	})

	t.Run("invalid query parameters", func(t *testing.T) {
		paths := []string{
			"/users?page=0",
			"/users?page=abc",
			"/users?limit=0",
			"/users?limit=101",
			"/users?age=-1",
			"/users?min_age=40&max_age=20",
			"/users?sort=password",
			"/users?order=up",
		}
		for _, path := range paths {
			status, _, body := env.request(http.MethodGet, path, nil)
			if status != http.StatusBadRequest {
				t.Errorf("%s: status = %d, want 400 (body %s)", path, status, body)
			}
			if code := decodeError(t, body).Error.Code; code != "invalid_parameter" {
				t.Errorf("%s: code = %q, want invalid_parameter", path, code)
			}
		}
	})
}

func TestListUsersEmpty(t *testing.T) {
	env := newTestEnv(t)

	status, _, body := env.request(http.MethodGet, "/users", nil)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if !strings.Contains(string(body), `"data":[]`) {
		t.Errorf("empty list must encode as [], got %s", body)
	}
	list := decodeList(t, body)
	if list.Pagination.Total != 0 || list.Pagination.TotalPages != 0 {
		t.Errorf("pagination = %+v", list.Pagination)
	}
}

func TestUnknownRoute(t *testing.T) {
	env := newTestEnv(t)

	status, _, body := env.request(http.MethodGet, "/does-not-exist", nil)
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", status)
	}
	if code := decodeError(t, body).Error.Code; code != "not_found" {
		t.Errorf("code = %q, want not_found", code)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	env := newTestEnv(t)

	status, _, _ := env.request(http.MethodDelete, "/users", nil)
	if status != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", status)
	}
}

func TestRequestIDHeader(t *testing.T) {
	env := newTestEnv(t)

	_, headers, _ := env.request(http.MethodGet, "/health", nil)
	if headers.Get("X-Request-ID") == "" {
		t.Error("X-Request-ID must be set")
	}

	req, err := http.NewRequest(http.MethodGet, env.http.URL+"/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Request-ID", "my-request-id")
	resp, err := env.http.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("X-Request-ID"); got != "my-request-id" {
		t.Errorf("X-Request-ID = %q, want my-request-id", got)
	}
}
