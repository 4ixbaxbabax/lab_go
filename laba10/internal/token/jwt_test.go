package token_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"laba10/internal/token"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

func TestIssueAndParse(t *testing.T) {
	m, err := token.NewManager(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	raw, issued, err := m.Issue(7, "alice@example.com", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Split(raw, ".")) != 3 {
		t.Fatalf("token is not a JWT: %q", raw)
	}
	if issued.TokenID == "" || issued.ExpiresAt <= time.Now().Unix() {
		t.Fatalf("unexpected claims: %+v", issued)
	}

	claims, err := m.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != 7 || claims.Email != "alice@example.com" || claims.Role != "admin" {
		t.Fatalf("unexpected parsed claims: %+v", claims)
	}
	if claims.TokenID != issued.TokenID {
		t.Fatal("token id changed between issue and parse")
	}

	other, otherClaims, err := m.Issue(7, "alice@example.com", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if other == raw || otherClaims.TokenID == issued.TokenID {
		t.Fatal("two tokens are identical")
	}
}

func TestParseRejectsTampering(t *testing.T) {
	m, err := token.NewManager(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := m.Issue(1, "user@example.com", "user")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(raw, ".")

	cases := map[string]string{
		"modified payload": parts[0] + "." + parts[1] + "AA." + parts[2],
		"modified header":  parts[0] + "AA." + parts[1] + "." + parts[2],
		"modified sig":     parts[0] + "." + parts[1] + "." + parts[2] + "AA",
		"only two parts":   parts[0] + "." + parts[1],
		"empty":            "",
	}
	for name, candidate := range cases {
		if _, err := m.Parse(candidate); !errors.Is(err, token.ErrInvalidToken) {
			t.Fatalf("%s: error = %v, want ErrInvalidToken", name, err)
		}
	}
}

func TestParseRejectsForeignSecret(t *testing.T) {
	issuer, err := token.NewManager(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := token.NewManager([]byte("ffffffffffffffffffffffffffffffff"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := issuer.Issue(1, "user@example.com", "user")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Parse(raw); !errors.Is(err, token.ErrInvalidToken) {
		t.Fatalf("foreign secret error = %v, want ErrInvalidToken", err)
	}
}

func TestExpiry(t *testing.T) {
	m, err := token.NewManager(secret, 30*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := m.Issue(1, "user@example.com", "user")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	if _, err := m.Parse(raw); !errors.Is(err, token.ErrExpiredToken) {
		t.Fatalf("expired token error = %v, want ErrExpiredToken", err)
	}
}

func TestRejectsUnsupportedAlgorithm(t *testing.T) {
	m, err := token.NewManager(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	none := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOjEsImV4cCI6NDA3MDkwODgwMH0."
	if _, err := m.Parse(none); !errors.Is(err, token.ErrInvalidToken) {
		t.Fatalf("alg=none error = %v, want ErrInvalidToken", err)
	}
}

func TestNewManagerRejectsShortSecret(t *testing.T) {
	if _, err := token.NewManager([]byte("short"), time.Hour); err == nil {
		t.Fatal("short secret was accepted")
	}
}

func TestHashIsStable(t *testing.T) {
	if token.Hash("abc") != token.Hash("abc") {
		t.Fatal("hash is not deterministic")
	}
	if token.Hash("abc") == token.Hash("abd") {
		t.Fatal("hash collision for different inputs")
	}
	if len(token.Hash("abc")) != 64 {
		t.Fatal("hash is not SHA-256 hex")
	}
}

func TestGeneratedSecret(t *testing.T) {
	first, err := token.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	second, err := token.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("generated secrets are identical")
	}
	if _, err := token.NewManager([]byte(first), time.Hour); err != nil {
		t.Fatalf("generated secret rejected: %v", err)
	}
}
