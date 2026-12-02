package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"laba10/internal/tlsutil"
)

func main() {
	var (
		dir   = flag.String("dir", "certs", "certificate output directory")
		force = flag.Bool("force", false, "delete existing certificates and generate a new CA")
	)
	flag.Parse()

	if *force {
		paths := tlsutil.DefaultPaths(*dir)
		for _, path := range []string{paths.CACert, paths.CAKey, paths.ServerCert, paths.ServerKey, paths.ClientCert, paths.ClientKey} {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "удалить %s: %v\n", path, err)
				os.Exit(1)
			}
		}
	}

	paths, err := tlsutil.EnsureCertificates(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
	fingerprint, err := tlsutil.ServerFingerprint(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}

	fmt.Println("PKI готова:")
	for _, path := range []string{
		paths.CACert, paths.CAKey,
		paths.ServerCert, paths.ServerKey,
		paths.ClientCert, paths.ClientKey,
	} {
		info, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", path, err)
			os.Exit(1)
		}
		fmt.Printf("  %-40s %6d bytes\n", filepath.Clean(path), info.Size())
	}
	fmt.Printf("\nОтпечаток сертификата сервера (SHA-256):\n  %s\n", fingerprint)
	fmt.Println("\nЗапуск:")
	fmt.Println("  go run ./cmd/tls-server -addr localhost:8443 -certs " + *dir)
	fmt.Println("  go run ./cmd/tls-client -addr localhost:8443 -certs " + *dir)
}
