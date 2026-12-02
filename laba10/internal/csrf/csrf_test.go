package csrf_test

import (
	"errors"
	"strings"
	"testing"

	"laba10/internal/csrf"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

func TestIssueAndVerify(t *testing.T) {
	m, err := csrf.NewManager(secret)
	if err != nil {
		t.Fatal(err)
	}

	token, err := m.Issue("session-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Split(token, ".")) != 3 {
		t.Fatalf("unexpected token format: %s", token)
	}
	if err := m.Verify("session-1", token); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}

	if err := m.Verify("session-2", token); !errors.Is(err, csrf.ErrInvalidToken) {
		t.Fatalf("foreign binding error = %v, want ErrInvalidToken", err)
	}

	parts := strings.Split(token, ".")
	signature := []byte(parts[2])
	if signature[0] == 'A' {
		signature[0] = 'B'
	} else {
		signature[0] = 'A'
	}
	forged := parts[0] + "." + parts[1] + "." + string(signature)
	if err := m.Verify("session-1", forged); !errors.Is(err, csrf.ErrInvalidToken) {
		t.Fatalf("forged signature error = %v, want ErrInvalidToken", err)
	}
	if err := m.Verify("session-1", "garbage"); !errors.Is(err, csrf.ErrInvalidToken) {
		t.Fatalf("garbage token error = %v, want ErrInvalidToken", err)
	}
}

func TestTokensAreUnique(t *testing.T) {
	m, err := csrf.NewManager(secret)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := m.Issue("s")
	second, _ := m.Issue("s")
	if first == second {
		t.Fatal("two CSRF tokens are identical")
	}
}

func TestManagerRejectsShortSecret(t *testing.T) {
	if _, err := csrf.NewManager([]byte("tiny")); err == nil {
		t.Fatal("short CSRF secret was accepted")
	}
}

func TestEqual(t *testing.T) {
	if !csrf.Equal("abc", "abc") {
		t.Fatal("equal strings reported as different")
	}
	if csrf.Equal("abc", "abd") {
		t.Fatal("different strings reported as equal")
	}
	if csrf.Equal("abc", "ab") {
		t.Fatal("different lengths reported as equal")
	}
}
