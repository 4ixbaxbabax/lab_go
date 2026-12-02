package tlsutil_test

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"laba10/internal/tlsutil"
)

func TestEnsureCertificates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "certs")

	paths, err := tlsutil.EnsureCertificates(dir)
	if err != nil {
		t.Fatalf("EnsureCertificates: %v", err)
	}
	if !paths.Complete() {
		t.Fatal("certificate set is incomplete")
	}
	for _, path := range []string{paths.CACert, paths.ServerCert, paths.ClientCert} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}

	first, err := os.ReadFile(paths.CACert)
	if err != nil {
		t.Fatal(err)
	}
	again, err := tlsutil.EnsureCertificates(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(again.CACert)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("CA certificate changed on the second run")
	}

	fingerprint, err := tlsutil.ServerFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fingerprint == "" {
		t.Fatal("empty server fingerprint")
	}
}

func TestMutualTLSHandshake(t *testing.T) {
	dir := t.TempDir()
	if _, err := tlsutil.EnsureCertificates(dir); err != nil {
		t.Fatal(err)
	}

	serverCfg, err := tlsutil.LoadServerConfig(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	clientCfg, err := tlsutil.LoadClientConfig(dir, "localhost")
	if err != nil {
		t.Fatal(err)
	}

	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))
	_ = serverConn.SetDeadline(time.Now().Add(5 * time.Second))

	serverErr := make(chan error, 1)
	serverState := make(chan tls.ConnectionState, 1)
	go func() {
		tlsServer := tls.Server(serverConn, serverCfg)
		if err := tlsServer.Handshake(); err != nil {
			serverErr <- err
			return
		}
		serverState <- tlsServer.ConnectionState()
		serverErr <- nil
	}()

	tlsClient := tls.Client(clientConn, clientCfg)
	if err := tlsClient.Handshake(); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("server handshake: %v", err)
	}

	state := tlsClient.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		t.Fatal("server did not present a certificate")
	}
	if len(state.VerifiedChains) == 0 {
		t.Fatal("server certificate was not verified against the CA")
	}
	if state.Version < tls.VersionTLS12 {
		t.Fatalf("unexpected TLS version %d", state.Version)
	}

	server := <-serverState
	if len(server.PeerCertificates) == 0 {
		t.Fatal("server did not receive a client certificate")
	}
	if cn := server.PeerCertificates[0].Subject.CommonName; cn != "laba10-client" {
		t.Fatalf("unexpected client CN: %s", cn)
	}
	if len(server.VerifiedChains) == 0 {
		t.Fatal("client certificate was not verified against the CA")
	}
}

func TestClientWithoutCertificateIsRejected(t *testing.T) {
	dir := t.TempDir()
	if _, err := tlsutil.EnsureCertificates(dir); err != nil {
		t.Fatal(err)
	}

	serverCfg, err := tlsutil.LoadServerConfig(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	clientCfg, err := tlsutil.LoadClientConfig(dir, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	clientCfg.Certificates = nil

	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))
	_ = serverConn.SetDeadline(time.Now().Add(5 * time.Second))

	go func() {
		conn := tls.Server(serverConn, serverCfg)
		if err := conn.Handshake(); err != nil {
			return
		}
		_, _ = conn.Read(make([]byte, 1))
	}()

	client := tls.Client(clientConn, clientCfg)
	handshakeErr := client.Handshake()
	_, readErr := client.Read(make([]byte, 1))
	if handshakeErr == nil && readErr == nil {
		t.Fatal("mTLS handshake succeeded without a client certificate")
	}
}

func TestServerCertificateFields(t *testing.T) {
	dir := t.TempDir()
	if _, err := tlsutil.EnsureCertificates(dir); err != nil {
		t.Fatal(err)
	}

	cfg, err := tlsutil.LoadServerConfig(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Certificates) != 1 {
		t.Fatal("no server certificate loaded")
	}
	leaf, err := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if leaf.Subject.CommonName != "localhost" {
		t.Fatalf("unexpected CN: %s", leaf.Subject.CommonName)
	}
	found := false
	for _, name := range leaf.DNSNames {
		if name == "localhost" {
			found = true
		}
	}
	if !found {
		t.Fatalf("localhost missing from SANs: %v", leaf.DNSNames)
	}
	if leaf.IsCA {
		t.Fatal("server certificate is a CA certificate")
	}
}
