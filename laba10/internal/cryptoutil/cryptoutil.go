package cryptoutil

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type HashAlgorithm string

const (
	HashMD5    HashAlgorithm = "md5"
	HashSHA256 HashAlgorithm = "sha256"
	HashSHA512 HashAlgorithm = "sha512"
)

var HashAlgorithms = []HashAlgorithm{HashMD5, HashSHA256, HashSHA512}

var ErrUnsupportedHash = errors.New("unsupported hash algorithm")

func ParseHashAlgorithm(name string) (HashAlgorithm, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	normalized = strings.NewReplacer("-", "", "_", "").Replace(normalized)
	switch normalized {
	case "md5":
		return HashMD5, nil
	case "sha256":
		return HashSHA256, nil
	case "sha512":
		return HashSHA512, nil
	default:
		return "", fmt.Errorf("%w: %q (use md5, sha256 or sha512)", ErrUnsupportedHash, name)
	}
}

func (a HashAlgorithm) New() (hash.Hash, error) {
	switch a {
	case HashMD5:
		return md5.New(), nil
	case HashSHA256:
		return sha256.New(), nil
	case HashSHA512:
		return sha512.New(), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedHash, a)
	}
}

func Hash(algo HashAlgorithm, data []byte) (string, error) {
	h, err := algo.New()
	if err != nil {
		return "", err
	}
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func HashReader(algo HashAlgorithm, r io.Reader) (string, error) {
	h, err := algo.New()
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(h, r); err != nil {
		return "", fmt.Errorf("read input: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func VerifyHash(algo HashAlgorithm, data []byte, expectedHex string) (bool, error) {
	expected, err := hex.DecodeString(strings.TrimSpace(expectedHex))
	if err != nil {
		return false, fmt.Errorf("hash must be hexadecimal: %w", err)
	}

	actualHex, err := Hash(algo, data)
	if err != nil {
		return false, err
	}
	actual, err := hex.DecodeString(actualHex)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

const (
	aesScheme     = "laba10-aes-gcm-v1"
	aesIterations = 210_000
	aesKeyLength  = 32
	aesSaltLength = 16
	aesNonceSize  = 12
	aesTagSize    = 16
)

var ErrDecrypt = errors.New("decryption failed: wrong key or corrupted ciphertext")

func EncryptAESGCM(passphrase string, plaintext []byte) (string, error) {
	if passphrase == "" {
		return "", errors.New("secret key must not be empty")
	}

	salt := make([]byte, aesSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, aesIterations, aesKeyLength)
	if err != nil {
		return "", fmt.Errorf("derive key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}

	sealed := gcm.Seal(nil, nonce, plaintext, []byte(aesScheme))
	return strings.Join([]string{
		aesScheme,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(nonce),
		base64.RawStdEncoding.EncodeToString(sealed),
	}, "$"), nil
}

func DecryptAESGCM(passphrase, envelope string) ([]byte, error) {
	if passphrase == "" {
		return nil, ErrDecrypt
	}

	parts := strings.Split(strings.TrimSpace(envelope), "$")
	if len(parts) != 4 || parts[0] != aesScheme {
		return nil, fmt.Errorf("%w: unexpected envelope format", ErrDecrypt)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil || len(salt) != aesSaltLength {
		return nil, fmt.Errorf("%w: invalid salt", ErrDecrypt)
	}
	nonce, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(nonce) != aesNonceSize {
		return nil, fmt.Errorf("%w: invalid nonce", ErrDecrypt)
	}
	sealed, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(sealed) < aesTagSize {
		return nil, fmt.Errorf("%w: invalid ciphertext", ErrDecrypt)
	}

	key, err := pbkdf2.Key(sha256.New, passphrase, salt, aesIterations, aesKeyLength)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	plaintext, err := gcm.Open(nil, nonce, sealed, []byte(aesScheme))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}

type KeyPair struct {
	Private    *rsa.PrivateKey
	Public     *rsa.PublicKey
	PrivatePEM []byte
	PublicPEM  []byte
}

func GenerateRSAKeyPair(bits int) (*rsa.PrivateKey, error) {
	if bits == 0 {
		bits = 2048
	}
	if bits < 2048 {
		return nil, fmt.Errorf("RSA key size %d is too small, use at least 2048 bits", bits)
	}
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, fmt.Errorf("generate RSA key: %w", err)
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("validate RSA key: %w", err)
	}
	return key, nil
}

func EncodePrivateKey(key *rsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal private key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

func EncodePublicKey(key *rsa.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal public key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

func SaveKeyPair(prefix string, key *rsa.PrivateKey) (privatePath, publicPath string, err error) {
	privatePEM, err := EncodePrivateKey(key)
	if err != nil {
		return "", "", err
	}
	publicPEM, err := EncodePublicKey(&key.PublicKey)
	if err != nil {
		return "", "", err
	}

	privatePath = prefix + "-private.pem"
	publicPath = prefix + "-public.pem"
	if err := writeFile(privatePath, privatePEM, 0o600); err != nil {
		return "", "", err
	}
	if err := writeFile(publicPath, publicPEM, 0o644); err != nil {
		return "", "", err
	}
	return privatePath, publicPath, nil
}

func LoadPrivateKey(path string) (*rsa.PrivateKey, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read private key %s: %w", path, err)
	}
	block, _ := pem.Decode(payload)
	if block == nil {
		return nil, fmt.Errorf("private key %s: no PEM block found", path)
	}

	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("private key %s is not RSA", path)
		}
		return rsaKey, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, fmt.Errorf("private key %s: unsupported PEM format", path)
}

func LoadPublicKey(path string) (*rsa.PublicKey, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read public key %s: %w", path, err)
	}
	block, _ := pem.Decode(payload)
	if block == nil {
		return nil, fmt.Errorf("public key %s: no PEM block found", path)
	}

	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("public key %s is not RSA", path)
		}
		return rsaKey, nil
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
		if rsaKey, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			return rsaKey, nil
		}
	}
	return nil, fmt.Errorf("public key %s: unsupported PEM format", path)
}

func Fingerprint(key *rsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return "", fmt.Errorf("marshal public key: %w", err)
	}
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":"), nil
}

const SignatureAlgorithm = "RSA-PSS-SHA256"

func Sign(key *rsa.PrivateKey, message []byte) ([]byte, error) {
	digest := sha256.Sum256(message)
	sig, err := rsa.SignPSS(rand.Reader, key, crypto.SHA256, digest[:], &rsa.PSSOptions{
		SaltLength: rsa.PSSSaltLengthEqualsHash,
		Hash:       crypto.SHA256,
	})
	if err != nil {
		return nil, fmt.Errorf("sign message: %w", err)
	}
	return sig, nil
}

func VerifySignature(key *rsa.PublicKey, message, signature []byte) error {
	digest := sha256.Sum256(message)
	if err := rsa.VerifyPSS(key, crypto.SHA256, digest[:], signature, &rsa.PSSOptions{
		SaltLength: rsa.PSSSaltLengthEqualsHash,
		Hash:       crypto.SHA256,
	}); err != nil {
		return fmt.Errorf("signature verification failed: %w", err)
	}
	return nil
}

const (
	hybridVersion   = 1
	hybridScheme    = "laba10-rsa-oaep-aes-gcm-v1"
	hybridKeyLength = 32
)

var ErrAsymmetricDecrypt = errors.New("asymmetric decryption failed: wrong key or corrupted ciphertext")

func EncryptForPublicKey(key *rsa.PublicKey, plaintext []byte) ([]byte, error) {
	sessionKey := make([]byte, hybridKeyLength)
	if _, err := rand.Read(sessionKey); err != nil {
		return nil, fmt.Errorf("generate session key: %w", err)
	}

	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, key, sessionKey, []byte(hybridScheme))
	if err != nil {
		return nil, fmt.Errorf("wrap session key: %w", err)
	}

	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, plaintext, []byte(hybridScheme))

	out := make([]byte, 0, 1+4+len(wrapped)+len(nonce)+len(sealed))
	out = append(out, hybridVersion)
	out = binary.BigEndian.AppendUint32(out, uint32(len(wrapped)))
	out = append(out, wrapped...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

func DecryptWithPrivateKey(key *rsa.PrivateKey, envelope []byte) ([]byte, error) {
	if len(envelope) < 1+4 {
		return nil, ErrAsymmetricDecrypt
	}
	if envelope[0] != hybridVersion {
		return nil, fmt.Errorf("%w: unsupported version %d", ErrAsymmetricDecrypt, envelope[0])
	}
	wrappedLen := int(binary.BigEndian.Uint32(envelope[1:5]))
	if wrappedLen <= 0 || len(envelope) < 5+wrappedLen+aesNonceSize+aesTagSize {
		return nil, fmt.Errorf("%w: truncated envelope", ErrAsymmetricDecrypt)
	}
	wrapped := envelope[5 : 5+wrappedLen]
	rest := envelope[5+wrappedLen:]
	nonce, sealed := rest[:aesNonceSize], rest[aesNonceSize:]

	sessionKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, key, wrapped, []byte(hybridScheme))
	if err != nil {
		return nil, ErrAsymmetricDecrypt
	}
	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAsymmetricDecrypt, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAsymmetricDecrypt, err)
	}
	plaintext, err := gcm.Open(nil, nonce, sealed, []byte(hybridScheme))
	if err != nil {
		return nil, ErrAsymmetricDecrypt
	}
	return plaintext, nil
}

func writeFile(path string, data []byte, mode os.FileMode) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	return nil
}
