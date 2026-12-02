package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"laba10/internal/tlsutil"
)

func main() {
	var (
		addr     = flag.String("addr", env("TLS_ADDR", "localhost:8443"), "TLS listen address")
		certDir  = flag.String("certs", env("TLS_CERT_DIR", "certs"), "directory with CA/server/client PEM files")
		mutual   = flag.Bool("mutual", true, "require and verify a client certificate (mTLS)")
		timeout  = flag.Duration("idle-timeout", 5*time.Minute, "per-connection idle timeout")
		logLevel = flag.String("log-level", "info", "debug | info | warn | error")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel(*logLevel)}))

	paths, err := tlsutil.EnsureCertificates(*certDir)
	if err != nil {
		logger.Error("cannot prepare certificates", "error", err)
		os.Exit(1)
	}

	cfg, err := tlsutil.LoadServerConfig(*certDir, *mutual)
	if err != nil {
		logger.Error("cannot build TLS config", "error", err)
		os.Exit(1)
	}
	fingerprint, err := tlsutil.ServerFingerprint(*certDir)
	if err != nil {
		logger.Error("cannot read server fingerprint", "error", err)
		os.Exit(1)
	}

	listener, err := tls.Listen("tcp", *addr, cfg)
	if err != nil {
		logger.Error("cannot listen", "addr", *addr, "error", err)
		os.Exit(1)
	}
	defer listener.Close()

	logger.Info("TLS server started",
		"addr", *addr,
		"mutual_tls", *mutual,
		"min_version", "TLS 1.2",
		"server_cert_fingerprint", fingerprint,
		"ca_cert", paths.CACert,
		"client_cert", paths.ClientCert,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	go func() {
		<-ctx.Done()
		logger.Info("shutdown signal received, closing listener")
		_ = listener.Close()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			logger.Warn("accept failed", "error", err)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			handleConnection(ctx, conn, logger, *timeout)
		}()
	}

	wg.Wait()
	logger.Info("server stopped")
}

func handleConnection(ctx context.Context, conn net.Conn, logger *slog.Logger, idle time.Duration) {
	defer conn.Close()

	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		logger.Error("accepted connection is not TLS", "remote", conn.RemoteAddr())
		return
	}

	_ = conn.SetDeadline(time.Now().Add(idle))
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		logger.Warn("TLS handshake failed", "remote", conn.RemoteAddr(), "error", err)
		return
	}

	state := tlsConn.ConnectionState()
	clientName := "anonymous"
	if len(state.PeerCertificates) > 0 {
		clientName = state.PeerCertificates[0].Subject.CommonName
	}
	logger.Info("client connected",
		"remote", conn.RemoteAddr(),
		"client_cn", clientName,
		"tls_version", tlsVersionName(state.Version),
		"cipher", tls.CipherSuiteName(state.CipherSuite),
		"mutual_tls", len(state.PeerCertificates) > 0,
	)

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	writer := bufio.NewWriter(conn)

	for {
		_ = conn.SetDeadline(time.Now().Add(idle))
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		switch strings.ToUpper(line) {
		case "PING":
			fmt.Fprintln(writer, "PONG")
		case "TIME":
			fmt.Fprintln(writer, time.Now().UTC().Format(time.RFC3339))
		case "WHOAMI":
			fmt.Fprintf(writer, "%s (CN=%s)\n", clientName, clientName)
		case "QUIT", "EXIT":
			fmt.Fprintln(writer, "BYE")
			_ = writer.Flush()
			return
		default:
			fmt.Fprintf(writer, "ЭХО: %s\n", line)
		}
		if err := writer.Flush(); err != nil {
			logger.Warn("write failed", "remote", conn.RemoteAddr(), "error", err)
			return
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, net.ErrClosed) {
		logger.Warn("read failed", "remote", conn.RemoteAddr(), "error", err)
	}
	logger.Info("client disconnected", "remote", conn.RemoteAddr(), "client_cn", clientName)
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	default:
		return fmt.Sprintf("0x%04x", v)
	}
}

func parseLevel(value string) slog.Level {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
