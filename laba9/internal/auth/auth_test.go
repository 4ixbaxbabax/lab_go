package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if strings.Contains(hash, "correct horse") {
		t.Fatal("hash contains the plain password")
	}
	if !strings.HasPrefix(hash, "pbkdf2_sha256$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Fatal("VerifyPassword rejected the correct password")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Fatal("VerifyPassword accepted a wrong password")
	}
}

func TestHashPasswordUsesRandomSalt(t *testing.T) {
	first, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two hashes of the same password are identical; salt is not random")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	cases := []string{
		"",
		"plaintext",
		"md5$1$abc$def",
		"pbkdf2_sha256$not-a-number$c2FsdA$a2V5",
		"pbkdf2_sha256$1000$!!!$a2V5",
		"pbkdf2_sha256$1000$c2FsdA$!!!",
		"pbkdf2_sha256$1000$c2FsdA",
	}
	for _, hash := range cases {
		if VerifyPassword(hash, "password") {
			t.Errorf("VerifyPassword accepted malformed hash %q", hash)
		}
	}
}

func TestNewToken(t *testing.T) {
	raw1, hash1, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	raw2, hash2, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw1 == "" || raw2 == "" {
		t.Fatal("empty token")
	}
	if raw1 == raw2 {
		t.Fatal("tokens are not unique")
	}
	if hash1 == raw1 || hash2 == raw2 {
		t.Fatal("hash equals the raw token")
	}
	if hash1 != HashToken(raw1) {
		t.Fatal("HashToken is not deterministic")
	}
	if len(hash1) != 64 {
		t.Fatalf("hash length = %d, want 64 hex chars", len(hash1))
	}
}
