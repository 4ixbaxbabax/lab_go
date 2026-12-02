package csrf

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	scheme    = "v1"
	randomLen = 32
	minSecret = 32
)

var ErrInvalidToken = errors.New("invalid CSRF token")

type Manager struct {
	secret []byte
}

func NewManager(secret []byte) (*Manager, error) {
	if len(secret) < minSecret {
		return nil, fmt.Errorf("CSRF secret must be at least %d bytes, got %d", minSecret, len(secret))
	}
	return &Manager{secret: append([]byte(nil), secret...)}, nil
}

func (m *Manager) Issue(binding string) (string, error) {
	raw := make([]byte, randomLen)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate CSRF token: %w", err)
	}
	nonce := base64.RawURLEncoding.EncodeToString(raw)
	return scheme + "." + nonce + "." + m.mac(binding, nonce), nil
}

func (m *Manager) Verify(binding, token string) error {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 || parts[0] != scheme || parts[1] == "" {
		return ErrInvalidToken
	}
	expected := m.mac(binding, parts[1])
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[2])) != 1 {
		return ErrInvalidToken
	}
	return nil
}

func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (m *Manager) mac(binding, nonce string) string {
	h := hmac.New(sha256.New, m.secret)
	_, _ = h.Write([]byte(binding))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(nonce))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
