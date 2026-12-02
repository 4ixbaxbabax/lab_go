package main

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"laba10/internal/tlsutil"
)

func main() {
	var (
		addr         = flag.String("addr", env("TLS_ADDR", "localhost:8443"), "server address")
		certDir      = flag.String("certs", env("TLS_CERT_DIR", "certs"), "directory with CA/client PEM files")
		serverName   = flag.String("server-name", "localhost", "name checked in the server certificate")
		message      = flag.String("message", "", "one-shot message to send (default: interactive)")
		insecure     = flag.Bool("insecure", false, "DANGER: skip server certificate verification")
		noClientCert = flag.Bool("no-client-cert", false, "DANGER: do not present a client certificate (mTLS demo)")
		timeout      = flag.Duration("timeout", 10*time.Second, "dial and read timeout")
	)
	flag.Parse()

	cfg, err := tlsutil.LoadClientConfig(*certDir, *serverName)
	if err != nil {
		fail("cannot load client TLS config: %v", err)
	}
	if *insecure {
		fmt.Fprintln(os.Stderr, "ВНИМАНИЕ: проверка сертификата сервера отключена (-insecure).")
		cfg.InsecureSkipVerify = true
	}
	if *noClientCert {
		fmt.Fprintln(os.Stderr, "ВНИМАНИЕ: клиентский сертификат не отправляется (-no-client-cert).")
		cfg.Certificates = nil
	}

	dialer := &net.Dialer{Timeout: *timeout}
	conn, err := tls.DialWithDialer(dialer, "tcp", *addr, cfg)
	if err != nil {
		fail("TLS-соединение не установлено: %v", err)
	}
	defer conn.Close()

	state := conn.ConnectionState()
	fmt.Println("TLS-соединение установлено.")
	fmt.Printf("  Версия:       %s\n", versionName(state.Version))
	fmt.Printf("  Шифр:         %s\n", tls.CipherSuiteName(state.CipherSuite))
	if len(state.PeerCertificates) > 0 {
		leaf := state.PeerCertificates[0]
		fmt.Printf("  Сервер:       CN=%s\n", leaf.Subject.CommonName)
		fmt.Printf("  SAN:          %s\n", strings.Join(leaf.DNSNames, ", "))
		fmt.Printf("  Действителен: %s — %s\n",
			leaf.NotBefore.UTC().Format("2006-01-02"),
			leaf.NotAfter.UTC().Format("2006-01-02"))
		fmt.Printf("  Отпечаток:    %s\n", fingerprint(leaf))
	}
	if len(state.PeerCertificates) > 1 {
		fmt.Printf("  Цепочка:      %d сертификата(ов), корень CA проверен\n", len(state.PeerCertificates))
	}
	if len(state.VerifiedChains) == 0 {
		fmt.Println("  Проверка:     НЕ ВЫПОЛНЕНА (insecure mode)")
	} else {
		fmt.Println("  Проверка:     сертификат сервера подтверждён локальным CA")
	}
	fmt.Println()

	if *message != "" {
		if err := sendLine(conn, *message, *timeout); err != nil {
			explainTLSFailure(err)
			os.Exit(1)
		}
		return
	}

	fmt.Println("Введите команду (PING, TIME, WHOAMI, QUIT) или текст. Ctrl+Z/Ctrl+D — выход.")
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			fmt.Println()
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if err := sendLine(conn, line, *timeout); err != nil {
			explainTLSFailure(err)
			os.Exit(1)
		}
		if strings.EqualFold(line, "QUIT") || strings.EqualFold(line, "EXIT") {
			return
		}
	}
}

func sendLine(conn *tls.Conn, line string, timeout time.Duration) error {
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(conn, line); err != nil {
		return err
	}
	response, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Errorf("чтение ответа: %w", err)
	}
	fmt.Printf("Сервер: %s", response)
	return nil
}

func fingerprint(cert *x509.Certificate) string {
	sum := sha256Sum(cert.Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

func sha256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

func versionName(v uint16) string {
	switch v {
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	default:
		return fmt.Sprintf("0x%04x", v)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func explainTLSFailure(err error) {
	text := err.Error()
	fail("ошибка обмена данными: %v", err)
	switch {
	case strings.Contains(text, "certificate required"):
		fmt.Fprintln(os.Stderr, "Сервер требует клиентский сертификат (mTLS). Запустите без -no-client-cert и проверьте -certs.")
	case strings.Contains(text, "bad certificate"), strings.Contains(text, "unknown certificate"):
		fmt.Fprintln(os.Stderr, "Сертификат не подписан CA сервера. Перегенерируйте оба комплекта одной командой certgen.")
	case strings.Contains(text, "certificate is valid for"):
		fmt.Fprintln(os.Stderr, "Имя в сертификате не совпадает с -server-name. Используйте localhost.")
	}
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
