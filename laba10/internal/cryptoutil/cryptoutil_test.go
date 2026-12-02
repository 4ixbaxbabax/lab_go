package cryptoutil_test

import (
	"bytes"
	"crypto/rsa"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laba10/internal/cryptoutil"
)

func TestHashAlgorithms(t *testing.T) {
	const input = "hello"

	want := map[cryptoutil.HashAlgorithm]string{
		cryptoutil.HashMD5:    "5d41402abc4b2a76b9719d911017c592",
		cryptoutil.HashSHA256: "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		cryptoutil.HashSHA512: "9b71d224bd62f3785d96d46ad3ea3d73319bfbc2890caadae2dff72519673ca72323c3d99ba5c11d7c7acc6e14b8c5da0c4663475c2e5c3adef46f73bcdec043",
	}
	for _, algo := range cryptoutil.HashAlgorithms {
		got, err := cryptoutil.Hash(algo, []byte(input))
		if err != nil {
			t.Fatalf("%s: %v", algo, err)
		}
		if got != want[algo] {
			t.Fatalf("%s hash = %s, want %s", algo, got, want[algo])
		}
	}

	for _, name := range []string{"SHA-256", "sha256", "Sha_256"} {
		algo, err := cryptoutil.ParseHashAlgorithm(name)
		if err != nil {
			t.Fatalf("ParseHashAlgorithm(%q): %v", name, err)
		}
		if algo != cryptoutil.HashSHA256 {
			t.Fatalf("ParseHashAlgorithm(%q) = %q", name, algo)
		}
	}
	if _, err := cryptoutil.ParseHashAlgorithm("crc32"); !errors.Is(err, cryptoutil.ErrUnsupportedHash) {
		t.Fatalf("unknown algorithm error = %v", err)
	}
}

func TestVerifyHash(t *testing.T) {
	data := []byte("payload")
	digest, err := cryptoutil.Hash(cryptoutil.HashSHA256, data)
	if err != nil {
		t.Fatal(err)
	}

	ok, err := cryptoutil.VerifyHash(cryptoutil.HashSHA256, data, strings.ToUpper(digest))
	if err != nil || !ok {
		t.Fatalf("VerifyHash = %v, %v; want true", ok, err)
	}

	ok, err = cryptoutil.VerifyHash(cryptoutil.HashSHA256, []byte("payload!"), digest)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("modified data passed integrity verification")
	}

	if _, err := cryptoutil.VerifyHash(cryptoutil.HashSHA256, data, "zzzz"); err == nil {
		t.Fatal("non-hex hash was accepted")
	}
}

func TestHashReader(t *testing.T) {
	data := []byte("streamed content")
	want, err := cryptoutil.Hash(cryptoutil.HashSHA512, data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := cryptoutil.HashReader(cryptoutil.HashSHA512, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("HashReader = %s, want %s", got, want)
	}
}

func TestAESRoundTrip(t *testing.T) {
	plaintext := []byte("Секретное сообщение: 42")
	envelope, err := cryptoutil.EncryptAESGCM("correct horse battery staple", plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(envelope, "laba10-aes-gcm-v1$") {
		t.Fatalf("unexpected envelope: %s", envelope)
	}
	if strings.Contains(envelope, string(plaintext)) {
		t.Fatal("plaintext is visible in the ciphertext envelope")
	}

	decrypted, err := cryptoutil.DecryptAESGCM("correct horse battery staple", envelope)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("decrypted = %q", decrypted)
	}

	if _, err := cryptoutil.DecryptAESGCM("wrong key", envelope); !errors.Is(err, cryptoutil.ErrDecrypt) {
		t.Fatalf("wrong key error = %v, want ErrDecrypt", err)
	}

	parts := strings.Split(envelope, "$")
	payload := []byte(parts[3])
	if payload[0] == 'A' {
		payload[0] = 'B'
	} else {
		payload[0] = 'A'
	}
	tampered := strings.Join([]string{parts[0], parts[1], parts[2], string(payload)}, "$")
	if _, err := cryptoutil.DecryptAESGCM("correct horse battery staple", tampered); !errors.Is(err, cryptoutil.ErrDecrypt) {
		t.Fatalf("tampered ciphertext error = %v, want ErrDecrypt", err)
	}

	second, err := cryptoutil.EncryptAESGCM("correct horse battery staple", plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if second == envelope {
		t.Fatal("two encryptions produced identical ciphertext")
	}

	if _, err := cryptoutil.EncryptAESGCM("", plaintext); err == nil {
		t.Fatal("empty passphrase was accepted")
	}
}

func TestRSAKeyPairPersistence(t *testing.T) {
	dir := t.TempDir()
	key, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		t.Fatal(err)
	}
	privatePath, publicPath, err := cryptoutil.SaveKeyPair(filepath.Join(dir, "tester"), key)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(privatePath); err != nil {
		t.Fatalf("private key missing: %v", err)
	}
	if _, err := os.Stat(publicPath); err != nil {
		t.Fatalf("public key missing: %v", err)
	}

	loadedPrivate, err := cryptoutil.LoadPrivateKey(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	loadedPublic, err := cryptoutil.LoadPublicKey(publicPath)
	if err != nil {
		t.Fatal(err)
	}
	if loadedPrivate.N.Cmp(key.N) != 0 {
		t.Fatal("loaded private key differs from the generated one")
	}
	if loadedPublic.N.Cmp(key.PublicKey.N) != 0 {
		t.Fatal("loaded public key differs from the generated one")
	}

	fingerprint, err := cryptoutil.Fingerprint(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Split(fingerprint, ":")) != 32 {
		t.Fatalf("unexpected fingerprint format: %s", fingerprint)
	}

	if _, _, err := cryptoutil.SaveKeyPair(dir, key); err == nil {
		_ = err
	}

	if _, err := cryptoutil.GenerateRSAKeyPair(1024); err == nil {
		t.Fatal("weak RSA key size was accepted")
	}
}

func TestSignAndVerify(t *testing.T) {
	alice, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		t.Fatal(err)
	}

	message := []byte("Перевод 1000 RUB")
	signature, err := cryptoutil.Sign(alice, message)
	if err != nil {
		t.Fatal(err)
	}

	if err := cryptoutil.VerifySignature(&alice.PublicKey, message, signature); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := cryptoutil.VerifySignature(&bob.PublicKey, message, signature); err == nil {
		t.Fatal("signature verified with a foreign public key")
	}

	tampered := append([]byte(nil), message...)
	tampered[0] ^= 0xff
	if err := cryptoutil.VerifySignature(&alice.PublicKey, tampered, signature); err == nil {
		t.Fatal("signature verified for modified message")
	}

	broken := append([]byte(nil), signature...)
	broken[0] ^= 0xff
	if err := cryptoutil.VerifySignature(&alice.PublicKey, message, broken); err == nil {
		t.Fatal("modified signature was accepted")
	}
}

func TestAsymmetricEncryption(t *testing.T) {
	bob, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		t.Fatal(err)
	}
	alice, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		t.Fatal(err)
	}

	plaintext := bytes.Repeat([]byte("данные "), 500)
	envelope, err := cryptoutil.EncryptForPublicKey(&bob.PublicKey, plaintext)
	if err != nil {
		t.Fatal(err)
	}

	decrypted, err := cryptoutil.DecryptWithPrivateKey(bob, envelope)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decrypted, plaintext) {
		t.Fatal("decrypted plaintext differs")
	}

	if _, err := cryptoutil.DecryptWithPrivateKey(alice, envelope); !errors.Is(err, cryptoutil.ErrAsymmetricDecrypt) {
		t.Fatalf("foreign key error = %v, want ErrAsymmetricDecrypt", err)
	}

	envelope[len(envelope)-1] ^= 0xff
	if _, err := cryptoutil.DecryptWithPrivateKey(bob, envelope); !errors.Is(err, cryptoutil.ErrAsymmetricDecrypt) {
		t.Fatalf("tampered envelope error = %v, want ErrAsymmetricDecrypt", err)
	}
}

var _ = (*rsa.PrivateKey)(nil)
