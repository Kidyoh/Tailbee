// Package certs gives the hub HTTPS on its own: automatic certificates from Let's Encrypt
// (or any ACME CA) for a public domain, certificate files you bring, or a self-signed
// certificate for a LAN whose fingerprint agents pin.
package certs

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// Options choose how HTTPS is provided. At most one of Domain, CertFile/KeyFile and
// SelfSigned is used, in that order of preference.
type Options struct {
	Domain   string // public name: certificates are obtained automatically
	Email    string // contact for the CA (expiry notices); optional
	CertFile string
	KeyFile  string
	// SelfSigned generates a certificate for this machine's names and addresses.
	SelfSigned bool
	DataDir    string
	// Directory is the ACME directory URL (default Let's Encrypt production).
	Directory string
	// CAFile trusts an extra root when talking to the ACME server (tests, private CAs).
	CAFile string
}

// Enabled reports whether any HTTPS option is set.
func (o Options) Enabled() bool { return o.Domain != "" || o.CertFile != "" || o.SelfSigned }

// Mode names how certificates are obtained.
func (o Options) Mode() string {
	switch {
	case o.Domain != "":
		return "acme"
	case o.CertFile != "":
		return "files"
	case o.SelfSigned:
		return "self-signed"
	}
	return "off"
}

// Server holds what the HTTP server needs.
type Server struct {
	TLS *tls.Config
	// HTTP serves the plain-HTTP port: ACME challenges, and a redirect to HTTPS for
	// everything else. Nil when no plain-HTTP listener is needed.
	HTTP http.Handler
	// Fingerprint is the self-signed certificate's pin ("sha256:…"), for join commands.
	Fingerprint string
	// PublicKeyPin is the same certificate's public key pin in curl's --pinnedpubkey form
	// ("sha256//…"), so a one-line install can fetch from the hub safely.
	PublicKeyPin string
	// Leaf returns the current certificate (for status and expiry checks); may be nil.
	Leaf func() *x509.Certificate
}

// Setup prepares HTTPS.
func Setup(o Options, log *slog.Logger) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	switch o.Mode() {
	case "acme":
		return setupACME(o, log)
	case "files":
		return setupFiles(o)
	case "self-signed":
		return setupSelfSigned(o, log)
	}
	return nil, errors.New("HTTPS is not configured")
}

func setupACME(o Options, log *slog.Logger) (*Server, error) {
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(o.Domain), "."))
	dir := filepath.Join(o.DataDir, "certs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	client := &acme.Client{DirectoryURL: o.Directory}
	if client.DirectoryURL == "" {
		client.DirectoryURL = autocert.DefaultACMEDirectory
	}
	if o.CAFile != "" {
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		b, err := os.ReadFile(o.CAFile)
		if err != nil {
			return nil, fmt.Errorf("ACME CA file: %w", err)
		}
		if !pool.AppendCertsFromPEM(b) {
			return nil, fmt.Errorf("ACME CA file %s holds no PEM certificates", o.CAFile)
		}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{RootCAs: pool}
		client.HTTPClient = &http.Client{Transport: tr, Timeout: time.Minute}
	}
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(dir),
		HostPolicy: autocert.HostWhitelist(domain),
		Email:      o.Email,
		Client:     client,
	}
	tc := m.TLSConfig()
	tc.MinVersion = tls.VersionTLS12
	inner := tc.GetCertificate
	tc.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		// Clients that connect by IP (health checks, curl -k) still get our certificate.
		if hello.ServerName == "" {
			hello.ServerName = domain
		}
		return inner(hello)
	}
	log.Info("tls: automatic certificates", "domain", domain, "ca", client.DirectoryURL, "cache", dir)
	leaf := func() *x509.Certificate {
		c, err := m.GetCertificate(&tls.ClientHelloInfo{ServerName: domain})
		if err != nil || c == nil || len(c.Certificate) == 0 {
			return nil
		}
		x, _ := x509.ParseCertificate(c.Certificate[0])
		return x
	}
	return &Server{TLS: tc, HTTP: m.HTTPHandler(nil), Leaf: leaf}, nil
}

func setupFiles(o Options) (*Server, error) {
	if o.KeyFile == "" {
		return nil, errors.New("a certificate file needs its key file (TAILBEE_TLS_KEY)")
	}
	pair, err := tls.LoadX509KeyPair(o.CertFile, o.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load certificate: %w", err)
	}
	// Reload on change, so a renewed certificate (certbot, cert-manager) is picked up.
	var mu sync.Mutex
	cur := &pair
	var mod time.Time
	if st, err := os.Stat(o.CertFile); err == nil {
		mod = st.ModTime()
	}
	current := func() *tls.Certificate {
		mu.Lock()
		defer mu.Unlock()
		if st, err := os.Stat(o.CertFile); err == nil && st.ModTime().After(mod) {
			if p, err := tls.LoadX509KeyPair(o.CertFile, o.KeyFile); err == nil {
				cur, mod = &p, st.ModTime()
			}
		}
		return cur
	}
	tc := &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return current(), nil }}
	leaf := func() *x509.Certificate {
		x, _ := x509.ParseCertificate(current().Certificate[0])
		return x
	}
	return &Server{TLS: tc, HTTP: Redirect(), Leaf: leaf}, nil
}

// SelfSignedPaths are where the generated certificate lives in the data directory.
func SelfSignedPaths(dataDir string) (cert, key string) {
	return filepath.Join(dataDir, "certs", "self-signed.crt"), filepath.Join(dataDir, "certs", "self-signed.key")
}

func setupSelfSigned(o Options, log *slog.Logger) (*Server, error) {
	certPath, keyPath := SelfSignedPaths(o.DataDir)
	if _, err := os.Stat(certPath); errors.Is(err, os.ErrNotExist) {
		if err := generate(certPath, keyPath, o.Domain); err != nil {
			return nil, err
		}
		log.Info("tls: generated a self-signed certificate", "file", certPath)
	}
	s, err := setupFiles(Options{CertFile: certPath, KeyFile: keyPath})
	if err != nil {
		return nil, err
	}
	s.Fingerprint = Fingerprint(s.Leaf().Raw)
	s.PublicKeyPin = PublicKeyPin(s.Leaf().RawSubjectPublicKeyInfo)
	s.HTTP = nil // no plain-HTTP port for a LAN hub
	log.Info("tls: self-signed certificate; agents pin it", "fingerprint", s.Fingerprint)
	return s, nil
}

// generate writes a 10-year ECDSA certificate for this machine's host name and addresses.
func generate(certPath, keyPath, extraName string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	host, _ := os.Hostname()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Tailbee hub " + host, Organization: []string{"Tailbee (self-signed)"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	if host != "" {
		tmpl.DNSNames = append(tmpl.DNSNames, host)
	}
	if extraName != "" {
		tmpl.DNSNames = append(tmpl.DNSNames, extraName)
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && !ipn.IP.IsLinkLocalUnicast() {
				tmpl.IPAddresses = append(tmpl.IPAddresses, ipn.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	return os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// Fingerprint is the SHA-256 pin of a DER certificate, as agents take it.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// PublicKeyPin is the SHA-256 of a certificate's SubjectPublicKeyInfo, as curl's
// --pinnedpubkey takes it.
func PublicKeyPin(spki []byte) string {
	sum := sha256.Sum256(spki)
	return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
}

// Redirect sends plain-HTTP requests to the same URL over HTTPS.
func Redirect() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}

// Obtain fetches (or loads from cache) the certificate now, so setup can report success or
// a clear error instead of waiting for the first visitor.
func (s *Server) Obtain(ctx context.Context, domain string) (*x509.Certificate, error) {
	type result struct {
		c   *tls.Certificate
		err error
	}
	ch := make(chan result, 1)
	go func() {
		c, err := s.TLS.GetCertificate(&tls.ClientHelloInfo{ServerName: domain, SupportedProtos: []string{"h2", "http/1.1"},
			CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256}, SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
			SupportedCurves: []tls.CurveID{tls.CurveP256}, SupportedVersions: []uint16{tls.VersionTLS13, tls.VersionTLS12}})
		ch <- result{c, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		return x509.ParseCertificate(r.c.Certificate[0])
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
