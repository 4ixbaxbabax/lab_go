package tlsutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	CACertFile     = "ca-cert.pem"
	CAKeyFile      = "ca-key.pem"
	ServerCertFile = "server-cert.pem"
	ServerKeyFile  = "server-key.pem"
	ClientCertFile = "client-cert.pem"
	ClientKeyFile  = "client-key.pem"
)

type Paths struct {
	Dir        string
	CACert     string
	CAKey      string
	ServerCert string
	ServerKey  string
	ClientCert string
	ClientKey  string
}

func DefaultPaths(dir string) Paths {
	return Paths{
		Dir:        dir,
		CACert:     filepath.Join(dir, CACertFile),
		CAKey:      filepath.Join(dir, CAKeyFile),
		ServerCert: filepath.Join(dir, ServerCertFile),
		ServerKey:  filepath.Join(dir, ServerKeyFile),
		ClientCert: filepath.Join(dir, ClientCertFile),
		ClientKey:  filepath.Join(dir, ClientKeyFile),
	}
}

func (p Paths) Complete() bool {
	for _, path := range []string{p.CACert, p.CAKey, p.ServerCert, p.ServerKey, p.ClientCert, p.ClientKey} {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	return true
}

func EnsureCertificates(dir string) (Paths, error) {
	paths := DefaultPaths(dir)
	if paths.Complete() {
		return paths, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return paths, fmt.Errorf("create certificate directory %s: %w", dir, err)
	}

	caCert, caKey, err := loadOrCreateCA(paths)
	if err != nil {
		return paths, err
	}

	if !fileExists(paths.ServerCert) || !fileExists(paths.ServerKey) {
		certPEM, keyPEM, err := issueServerCert(caCert, caKey)
		if err != nil {
			return paths, err
		}
		if err := writePEM(paths.ServerCert, certPEM, 0o644); err != nil {
			return paths, err
		}
		if err := writePEM(paths.ServerKey, keyPEM, 0o600); err != nil {
			return paths, err
		}
	}
	if !fileExists(paths.ClientCert) || !fileExists(paths.ClientKey) {
		certPEM, keyPEM, err := issueClientCert(caCert, caKey)
		if err != nil {
			return paths, err
		}
		if err := writePEM(paths.ClientCert, certPEM, 0o644); err != nil {
			return paths, err
		}
		if err := writePEM(paths.ClientKey, keyPEM, 0o600); err != nil {
			return paths, err
		}
	}
	return paths, nil
}

func LoadServerConfig(dir string, requireClientCert bool) (*tls.Config, error) {
	paths := DefaultPaths(dir)
	cert, err := tls.LoadX509KeyPair(paths.ServerCert, paths.ServerKey)
	if err != nil {
		return nil, fmt.Errorf("load server key pair: %w", err)
	}
	pool, err := loadCertPool(paths.CACert)
	if err != nil {
		return nil, err
	}

	cfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS12,
		ServerName:   "localhost",
	}
	if requireClientCert {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		cfg.ClientAuth = tls.NoClientCert
	}
	return cfg, nil
}

func LoadClientConfig(dir, serverName string) (*tls.Config, error) {
	paths := DefaultPaths(dir)
	cert, err := tls.LoadX509KeyPair(paths.ClientCert, paths.ClientKey)
	if err != nil {
		return nil, fmt.Errorf("load client key pair: %w", err)
	}
	pool, err := loadCertPool(paths.CACert)
	if err != nil {
		return nil, err
	}
	if serverName == "" {
		serverName = "localhost"
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		ServerName:   serverName,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func ServerFingerprint(dir string) (string, error) {
	cert, err := readCertificate(DefaultPaths(dir).ServerCert)
	if err != nil {
		return "", err
	}
	return fingerprint(cert), nil
}

func loadOrCreateCA(paths Paths) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	if fileExists(paths.CACert) && fileExists(paths.CAKey) {
		cert, err := readCertificate(paths.CACert)
		if err != nil {
			return nil, nil, err
		}
		key, err := readECKey(paths.CAKey)
		if err != nil {
			return nil, nil, err
		}
		return cert, key, nil
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate CA key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{"laba10"}, CommonName: "laba10 local CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, fmt.Errorf("create CA certificate: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, fmt.Errorf("parse CA certificate: %w", err)
	}
	if err := writePEM(paths.CACert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal CA key: %w", err)
	}
	if err := writePEM(paths.CAKey, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func issueServerCert(ca *x509.Certificate, caKey *ecdsa.PrivateKey) (certPEM, keyPEM []byte, err error) {
	return issueLeaf(ca, caKey, leafOptions{
		commonName:   "localhost",
		organization: []string{"laba10"},
		extKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		dnsNames:     []string{"localhost"},
		ips:          []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	})
}

func issueClientCert(ca *x509.Certificate, caKey *ecdsa.PrivateKey) (certPEM, keyPEM []byte, err error) {
	return issueLeaf(ca, caKey, leafOptions{
		commonName:   "laba10-client",
		organization: []string{"laba10", "clients"},
		extKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	})
}

type leafOptions struct {
	commonName   string
	organization []string
	extKeyUsage  []x509.ExtKeyUsage
	dnsNames     []string
	ips          []net.IP
}

func issueLeaf(ca *x509.Certificate, caKey *ecdsa.PrivateKey, opts leafOptions) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate leaf key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: opts.organization, CommonName: opts.commonName},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(2, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           opts.extKeyUsage,
		BasicConstraintsValid: true,
		DNSNames:              opts.dnsNames,
		IPAddresses:           opts.ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		return nil, nil, fmt.Errorf("create %s certificate: %w", opts.commonName, err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal %s key: %w", opts.commonName, err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}

func loadCertPool(path string) (*x509.CertPool, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read CA certificate %s: %w", path, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(payload) {
		return nil, fmt.Errorf("CA certificate %s: no valid certificate found", path)
	}
	return pool, nil
}

func readCertificate(path string) (*x509.Certificate, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read certificate %s: %w", path, err)
	}
	block, _ := pem.Decode(payload)
	if block == nil {
		return nil, fmt.Errorf("certificate %s: no PEM block found", path)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse certificate %s: %w", path, err)
	}
	return cert, nil
}

func readECKey(path string) (*ecdsa.PrivateKey, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read key %s: %w", path, err)
	}
	block, _ := pem.Decode(payload)
	if block == nil {
		return nil, fmt.Errorf("key %s: no PEM block found", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse key %s: %w", path, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("CA key is not ECDSA")
	}
	return key, nil
}

func fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf("generate serial number: %w", err)
	}
	return serial, nil
}

func writePEM(path string, data []byte, mode os.FileMode) error {
	if err := os.WriteFile(path, data, mode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
