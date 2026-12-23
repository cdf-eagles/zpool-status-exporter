package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/exporter-toolkit/web"
)

const (
	exampleWebConfig = "../../examples/web-config.yml"
	examplePassword  = "example"
	// exampleHash is the bcrypt hash of examplePassword.
	exampleHash = "$2a$04$xAkYo0p7LUQtNTYQBzY.PeJz8NHyaihMyKGbWSkm7OXwssPcAWG4K"
)

// writeCertificate writes a self-signed certificate for 127.0.0.1 and its key,
// and returns the certificate.
func writeCertificate(t *testing.T, certFile, keyFile string) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	for file, block := range map[string]*pem.Block{
		certFile: {Type: "CERTIFICATE", Bytes: der},
		keyFile:  {Type: "PRIVATE KEY", Bytes: keyDER},
	} {
		if err := os.WriteFile(file, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func replaceOnce(t *testing.T, s, old, replacement string) string {
	t.Helper()
	if strings.Count(s, old) != 1 {
		t.Fatalf("%q must appear once in the example", old)
	}
	return strings.Replace(s, old, replacement, 1)
}

func TestExampleWebConfig(t *testing.T) {
	data, err := os.ReadFile(exampleWebConfig)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")
	cert := writeCertificate(t, certFile, keyFile)
	config := replaceOnce(t, string(data), "/etc/ssl/zpool-status-exporter/fullchain.pem", certFile)
	config = replaceOnce(t, config, "/etc/ssl/zpool-status-exporter/privkey.pem", keyFile)
	file := filepath.Join(dir, "web-config.yml")
	write := func(content string) {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(config)
	if err := web.Validate(file); err == nil {
		t.Fatal("the example must not be valid with its placeholder hash")
	}
	write(replaceOnce(t, config, "<bcrypt hash>", exampleHash))

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"--web.listen-address=" + address, "--web.config.file=" + file,
			"--no-collector.pool", "--no-collector.iostat", "--no-collector.arc", "--no-collector.kstat",
			"--no-collector.datasets", "--path.smartctl=/nonexistent"}, io.Discard, io.Discard)
	}()

	roots := x509.NewCertPool()
	roots.AddCert(cert)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	get := func(path, password string) (int, error) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+address+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if password != "" {
			req.SetBasicAuth("prometheus", password)
		}
		res, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		return res.StatusCode, res.Body.Close()
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := get("/healthz", examplePassword); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("no answer: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, path := range []string{"/metrics", "/healthz"} {
		for password, want := range map[string]int{"": 401, "wrong": 401, examplePassword: 200} {
			if code, err := get(path, password); err != nil || code != want {
				t.Errorf("%s with password %q: %d %v, want %d", path, password, code, err, want)
			}
		}
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit code %d", code)
	}
}
