// Package netcards lets graphics cards of other computers in the home network
// compute for this one. The helper there shows its cards and passes connections
// on to the compute program; everything is encrypted and needs its code.
package netcards

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base32"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiserver/internal/hardware"
)

var letters = base32.StdEncoding.WithPadding(base32.NoPadding)

// half is the length of the key and of the certificate check in a code.
const half = 26

const (
	statePath   = "/karten"
	computePath = "/rechnen"
	fanPath     = "/luefter"
	revokePath  = "/widerruf"
)

// Identity is what a helper proves itself with.
type Identity struct {
	path string
	cert tls.Certificate
	mu   sync.Mutex
	key  string // can be renewed, the certificate stays
}

// LoadIdentity reads the identity from dir or creates it.
func LoadIdentity(dir string) (*Identity, error) {
	path := filepath.Join(dir, "helfer.pem")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if data, err = newIdentity(); err == nil {
			err = os.WriteFile(path, data, 0o600)
		}
	}
	if err != nil {
		return nil, err
	}
	c, err := tls.X509KeyPair(data, data)
	if err != nil {
		return nil, err
	}
	for rest := data; ; {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil {
			return nil, errors.New(path + " has no code")
		}
		if b.Type == "CODE" {
			return &Identity{path: path, cert: c, key: string(b.Bytes)}, nil
		}
	}
}

func newIdentity() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "kartenhelfer"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(30, 0, 0)}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, b := range []pem.Block{{Type: "CERTIFICATE", Bytes: der}, {Type: "PRIVATE KEY", Bytes: private}, {Type: "CODE", Bytes: []byte(newKey())}} {
		out = append(out, pem.EncodeToMemory(&b)...)
	}
	return out, nil
}

func newKey() string {
	var secret [16]byte
	rand.Read(secret[:]) // never fails since Go 1.24
	return letters.EncodeToString(secret[:])
}

// Renew makes a new code. Whoever has the old one gets in no more.
func (i *Identity) Renew() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	data, err := os.ReadFile(i.path)
	if err != nil {
		return err
	}
	key := newKey()
	var out []byte
	for rest := data; ; {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil {
			break
		}
		if b.Type == "CODE" {
			b.Bytes = []byte(key)
		}
		out = append(out, pem.EncodeToMemory(b)...)
	}
	if err := os.WriteFile(i.path+".neu", out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(i.path+".neu", i.path); err != nil {
		return err
	}
	i.key = key
	return nil
}

func (i *Identity) fits(given string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return subtle.ConstantTimeCompare([]byte(given), []byte("Bearer "+i.key)) == 1
}

func short(der []byte) string {
	sum := sha256.Sum256(der)
	return letters.EncodeToString(sum[:16])
}

// Code is what a person enters at the server: the key, and a check with which
// the server recognises this helper before it shows the key to anybody.
func (i *Identity) Code() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	s := i.key + short(i.cert.Certificate[0])
	var parts []string
	for ; len(s) > 4; s = s[4:] {
		parts = append(parts, s[:4])
	}
	return strings.Join(append(parts, s), "-")
}

// Helper answers the server.
type Helper struct {
	Identity *Identity
	Cards    func() []hardware.Card
	// Compute starts the compute program for one connection and returns the way
	// to it. Closing it also ends the program, which frees the memory of the card.
	Compute func(ctx context.Context, card string) (io.ReadWriteCloser, error)
	SetFan  func(card string, percent int) error
}

// Serve answers on l until ctx ends.
func (h *Helper) Serve(ctx context.Context, l net.Listener) error {
	var mu sync.Mutex
	working, ends := context.WithCancel(ctx) // connections that are open with the present code
	present := func() context.Context { mu.Lock(); defer mu.Unlock(); return working }
	defer func() { mu.Lock(); ends(); mu.Unlock() }()
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+statePath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(h.Cards()) // a lost connection is the problem of the other side
	})
	mux.HandleFunc("POST "+computePath, func(w http.ResponseWriter, r *http.Request) {
		ctx := present()
		way, err := h.Compute(ctx, r.URL.Query().Get("karte"))
		if err != nil {
			log.Printf("compute program: %v", err)
			http.Error(w, "compute program", http.StatusServiceUnavailable)
			return
		}
		defer way.Close()
		conn, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			log.Printf("connection: %v", err)
			return
		}
		conn.SetDeadline(time.Time{})
		stop := context.AfterFunc(ctx, func() { conn.Close() }) // the server below no longer knows it
		defer stop()
		if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: karte\r\n\r\n"); err != nil {
			conn.Close()
			return
		}
		Join(&early{conn, buffered.Reader}, way)
	})
	mux.HandleFunc("POST "+revokePath, func(w http.ResponseWriter, _ *http.Request) {
		if err := h.Identity.Renew(); err != nil {
			log.Printf("new code: %v", err)
			http.Error(w, "code", http.StatusInternalServerError)
			return
		}
		log.Print("Der KI-Server hat diesen Rechner getrennt. Der alte Code gilt nicht mehr.")
		mu.Lock()
		defer mu.Unlock()
		ends()
		working, ends = context.WithCancel(ctx)
	})
	mux.HandleFunc("POST "+fanPath, func(w http.ResponseWriter, r *http.Request) {
		percent, err := strconv.Atoi(r.URL.Query().Get("prozent"))
		if err == nil {
			err = h.SetFan(r.URL.Query().Get("karte"), percent)
		}
		if err != nil {
			log.Printf("fans: %v", err)
			http.Error(w, "fans", http.StatusBadRequest)
		}
	})
	s := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.Identity.fits(r.Header.Get("Authorization")) {
			http.Error(w, "code", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	}), TLSConfig: &tls.Config{Certificates: []tls.Certificate{h.Identity.cert}, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}},
		TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){}} // connections are taken over, HTTP/2 cannot do that
	stop := context.AfterFunc(ctx, func() { s.Close() })
	defer stop()
	if err := s.ServeTLS(l, "", ""); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// early is a connection of which some bytes were already read.
type early struct {
	net.Conn
	r *bufio.Reader
}

func (e *early) Read(p []byte) (int, error) { return e.r.Read(p) }

// Join passes bytes on in both directions until one side ends, then closes both.
func Join(a, b io.ReadWriteCloser) {
	done := make(chan struct{}, 2)
	pass := func(to io.Writer, from io.Reader) {
		io.CopyBuffer(struct{ io.Writer }{to}, struct{ io.Reader }{from}, make([]byte, 256<<10)) // an end is normal here
		done <- struct{}{}
	}
	go pass(a, b)
	go pass(b, a)
	<-done
	a.Close()
	b.Close()
	<-done
}
