package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"laba10/internal/model"
)

const (
	defaultTimeout  = 15 * time.Second
	maxResponseSize = 4 << 20
)

var ErrNotAuthenticated = errors.New("not authenticated: use login or register first")

var ErrSessionExpired = errors.New("session expired: please log in again")

type Client struct {
	baseURL     string
	http        *http.Client
	sessionPath string
	cookieAuth  bool

	mu        sync.RWMutex
	token     string
	csrfToken string
	expiresAt time.Time
	account   *model.Account

	fileMu sync.Mutex
}

type Option func(*Client)

func WithCookieAuth(enabled bool) Option {
	return func(c *Client) { c.cookieAuth = enabled }
}

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.http.Timeout = d
		}
	}
}

func WithSessionFile(path string) Option {
	return func(c *Client) { c.sessionPath = path }
}

func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

func New(baseURL string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		http:    &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.http.Jar == nil {
		jar, err := cookiejar.New(nil)
		if err == nil {
			c.http.Jar = jar
		}
	}
	return c
}

func (c *Client) CookieAuth() bool { return c.cookieAuth }

func (c *Client) CSRFToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.csrfToken
}

func (c *Client) BaseURL() string { return c.baseURL }

func (c *Client) SessionPath() string { return c.sessionPath }

func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

func (c *Client) Account() *model.Account {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.account == nil {
		return nil
	}
	copied := *c.account
	return &copied
}

func (c *Client) ExpiresAt() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.expiresAt
}

func (c *Client) IsAuthenticated() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.token == "" {
		return false
	}
	return c.expiresAt.IsZero() || time.Now().Before(c.expiresAt)
}

func (c *Client) authorized() error {
	c.mu.RLock()
	token, expiresAt := c.token, c.expiresAt
	c.mu.RUnlock()

	if token == "" {
		return ErrNotAuthenticated
	}
	if !expiresAt.IsZero() && !time.Now().Before(expiresAt) {
		return ErrSessionExpired
	}
	return nil
}

func (c *Client) Health(ctx context.Context) (string, error) {
	var out struct {
		Status string `json:"status"`
	}
	if err := c.do(ctx, http.MethodGet, "/health", nil, nil, &out); err != nil {
		return "", err
	}
	return out.Status, nil
}

func (c *Client) Register(ctx context.Context, in model.RegisterInput) (*model.AuthResult, error) {
	var out dataResponse[model.AuthResult]
	if err := c.do(ctx, http.MethodPost, "/auth/register", nil, in, &out); err != nil {
		return nil, err
	}
	if err := c.setAuth(&out.Data); err != nil {
		return &out.Data, err
	}
	return &out.Data, nil
}

func (c *Client) Login(ctx context.Context, in model.LoginInput) (*model.AuthResult, error) {
	var out dataResponse[model.AuthResult]
	if err := c.do(ctx, http.MethodPost, "/auth/login", nil, in, &out); err != nil {
		return nil, err
	}
	if err := c.setAuth(&out.Data); err != nil {
		return &out.Data, err
	}
	return &out.Data, nil
}

func (c *Client) Logout(ctx context.Context) error {
	if c.Token() == "" {
		c.clearAuth()
		return nil
	}

	err := c.do(ctx, http.MethodPost, "/auth/logout", nil, nil, nil)
	c.clearAuth()
	if err == nil {
		return nil
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
		return nil
	}
	return err
}

func (c *Client) Me(ctx context.Context) (*model.Account, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[model.Account]
	if err := c.do(ctx, http.MethodGet, "/auth/me", nil, nil, &out); err != nil {
		return nil, err
	}
	c.setAccount(&out.Data)
	return &out.Data, nil
}

type ListOptions struct {
	Page   int
	Limit  int
	Name   string
	Email  string
	Age    *int
	MinAge *int
	MaxAge *int
	Sort   string
	Order  string
}

func (o ListOptions) values() url.Values {
	q := url.Values{}
	if o.Page > 0 {
		q.Set("page", strconv.Itoa(o.Page))
	}
	if o.Limit > 0 {
		q.Set("limit", strconv.Itoa(o.Limit))
	}
	if o.Name != "" {
		q.Set("name", o.Name)
	}
	if o.Email != "" {
		q.Set("email", o.Email)
	}
	if o.Age != nil {
		q.Set("age", strconv.Itoa(*o.Age))
	}
	if o.MinAge != nil {
		q.Set("min_age", strconv.Itoa(*o.MinAge))
	}
	if o.MaxAge != nil {
		q.Set("max_age", strconv.Itoa(*o.MaxAge))
	}
	if o.Sort != "" {
		q.Set("sort", o.Sort)
	}
	if o.Order != "" {
		q.Set("order", o.Order)
	}
	return q
}

type Pagination struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func (c *Client) ListUsers(ctx context.Context, opts ListOptions) ([]model.User, Pagination, error) {
	if err := c.authorized(); err != nil {
		return nil, Pagination{}, err
	}
	var out listResponse[model.User]
	if err := c.do(ctx, http.MethodGet, "/users", opts.values(), nil, &out); err != nil {
		return nil, Pagination{}, err
	}
	return out.Data, out.Pagination, nil
}

func (c *Client) GetUser(ctx context.Context, id int64) (*model.User, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[model.User]
	if err := c.do(ctx, http.MethodGet, "/users/"+strconv.FormatInt(id, 10), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

func (c *Client) CreateUser(ctx context.Context, in model.CreateUserInput) (*model.User, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[model.User]
	if err := c.do(ctx, http.MethodPost, "/users", nil, in, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

func (c *Client) UpdateUser(ctx context.Context, id int64, in model.UpdateUserInput) (*model.User, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[model.User]
	if err := c.do(ctx, http.MethodPut, "/users/"+strconv.FormatInt(id, 10), nil, in, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

func (c *Client) DeleteUser(ctx context.Context, id int64) error {
	if err := c.authorized(); err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, "/users/"+strconv.FormatInt(id, 10), nil, nil, nil)
}

func (c *Client) ListAccounts(ctx context.Context) ([]model.Account, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[[]model.Account]
	if err := c.do(ctx, http.MethodGet, "/admin/accounts", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

func (c *Client) AdminStats(ctx context.Context) (*model.AdminStats, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[model.AdminStats]
	if err := c.do(ctx, http.MethodGet, "/admin/stats", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

func (c *Client) RefreshCSRF(ctx context.Context) (string, error) {
	if err := c.authorized(); err != nil {
		return "", err
	}
	var out struct {
		Data struct {
			CSRFToken string    `json:"csrf_token"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/auth/csrf", nil, nil, &out); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.csrfToken = out.Data.CSRFToken
	c.mu.Unlock()
	_ = c.persist()
	return out.Data.CSRFToken, nil
}

type Session struct {
	Current    bool      `json:"current"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

func (c *Client) ListSessions(ctx context.Context) ([]Session, error) {
	if err := c.authorized(); err != nil {
		return nil, err
	}
	var out dataResponse[[]Session]
	if err := c.do(ctx, http.MethodGet, "/auth/sessions", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

func (c *Client) RevokeOtherSessions(ctx context.Context) (int, error) {
	if err := c.authorized(); err != nil {
		return 0, err
	}
	var out struct {
		Data struct {
			Revoked int `json:"revoked"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodDelete, "/auth/sessions", nil, nil, &out); err != nil {
		return 0, err
	}
	return out.Data.Revoked, nil
}

type APIError struct {
	Status    int
	Code      string
	Message   string
	Details   map[string]string
	RequestID string
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("HTTP %d %s: %s", e.Status, e.Code, e.Message)
	if len(e.Details) > 0 {
		msg += " (" + e.DetailsString() + ")"
	}
	return msg
}

func (e *APIError) DetailsString() string {
	if len(e.Details) == 0 {
		return ""
	}
	keys := make([]string, 0, len(e.Details))
	for k := range e.Details {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Details[k])
	}
	return strings.Join(parts, "; ")
}

func (e *APIError) IsUnauthorized() bool { return e.Status == http.StatusUnauthorized }

type TransportError struct {
	Method string
	URL    string
	Err    error
}

func (e *TransportError) Error() string {
	return fmt.Sprintf("%s %s: %v", e.Method, e.URL, e.Err)
}

func (e *TransportError) Unwrap() error { return e.Err }

type dataResponse[T any] struct {
	Data T `json:"data"`
}

type listResponse[T any] struct {
	Data       []T        `json:"data"`
	Pagination Pagination `json:"pagination"`
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		reader = bytes.NewReader(payload)
	}

	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Request-ID", newRequestID())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookieAuth {
		if unsafeMethod(method) {
			if csrfToken := c.CSRFToken(); csrfToken != "" {
				req.Header.Set("X-CSRF-Token", csrfToken)
			}
		}
	} else if token := c.Token(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return &TransportError{Method: method, URL: endpoint, Err: err}
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newAPIError(resp, payload)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("decode response (HTTP %d): %w", resp.StatusCode, err)
	}
	return nil
}

func newAPIError(resp *http.Response, payload []byte) *APIError {
	apiErr := &APIError{
		Status:    resp.StatusCode,
		Code:      "http_error",
		Message:   http.StatusText(resp.StatusCode),
		RequestID: resp.Header.Get("X-Request-ID"),
	}

	var envelope struct {
		Error struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(payload, &envelope); err == nil && envelope.Error.Code != "" {
		apiErr.Code = envelope.Error.Code
		apiErr.Message = envelope.Error.Message
		apiErr.Details = envelope.Error.Details
		return apiErr
	}

	if text := strings.TrimSpace(string(payload)); text != "" {
		if len(text) > 300 {
			text = text[:300] + "..."
		}
		apiErr.Message = text
	}
	return apiErr
}

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

func unsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

type StoredSession struct {
	BaseURL   string         `json:"base_url"`
	Token     string         `json:"token"`
	CSRFToken string         `json:"csrf_token,omitempty"`
	ExpiresAt time.Time      `json:"expires_at"`
	Account   *model.Account `json:"account,omitempty"`
}

func (c *Client) LoadSession() error {
	if c.sessionPath == "" {
		return nil
	}

	payload, err := os.ReadFile(c.sessionPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read session file %s: %w", c.sessionPath, err)
	}

	var stored StoredSession
	if err := json.Unmarshal(payload, &stored); err != nil {
		return fmt.Errorf("parse session file %s: %w", c.sessionPath, err)
	}
	if stored.BaseURL != "" && strings.TrimRight(stored.BaseURL, "/") != c.baseURL {
		return fmt.Errorf("session file %s belongs to %s, not %s",
			c.sessionPath, stored.BaseURL, c.baseURL)
	}
	if stored.Token == "" {
		return nil
	}
	if !stored.ExpiresAt.IsZero() && !time.Now().Before(stored.ExpiresAt) {
		c.clearAuth()
		return ErrSessionExpired
	}

	c.mu.Lock()
	c.token = stored.Token
	c.csrfToken = stored.CSRFToken
	c.expiresAt = stored.ExpiresAt
	c.account = stored.Account
	c.mu.Unlock()
	return nil
}

func (c *Client) setAuth(result *model.AuthResult) error {
	if result == nil || result.Token == "" {
		return errors.New("server returned an empty session token")
	}
	c.mu.Lock()
	c.token = result.Token
	c.csrfToken = result.CSRFToken
	c.expiresAt = result.ExpiresAt
	c.account = result.Account
	c.mu.Unlock()
	return c.persist()
}

func (c *Client) setAccount(account *model.Account) {
	c.mu.Lock()
	c.account = account
	c.mu.Unlock()
	_ = c.persist()
}

func (c *Client) clearAuth() {
	c.mu.Lock()
	c.token = ""
	c.csrfToken = ""
	c.expiresAt = time.Time{}
	c.account = nil
	c.mu.Unlock()
	_ = c.removeSessionFile()
}

func (c *Client) persist() error {
	if c.sessionPath == "" {
		return nil
	}

	c.mu.RLock()
	stored := StoredSession{
		BaseURL:   c.baseURL,
		Token:     c.token,
		CSRFToken: c.csrfToken,
		ExpiresAt: c.expiresAt,
		Account:   c.account,
	}
	c.mu.RUnlock()

	if stored.Token == "" {
		return c.removeSessionFile()
	}

	payload, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}

	c.fileMu.Lock()
	defer c.fileMu.Unlock()

	dir := filepath.Dir(c.sessionPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create session directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".laba10-session-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp session file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("protect session file: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write session file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync session file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close session file: %w", err)
	}
	if err := os.Rename(tmpName, c.sessionPath); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("save session file %s: %w", c.sessionPath, err)
	}
	return nil
}

func (c *Client) removeSessionFile() error {
	if c.sessionPath == "" {
		return nil
	}
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	if err := os.Remove(c.sessionPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove session file %s: %w", c.sessionPath, err)
	}
	return nil
}
