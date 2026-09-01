package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrExpired         = errors.New("session expired")
)

type Principal struct {
	UserID string
	Role   string
	OrgID  string
}

type record struct {
	p      Principal
	hash   string
	expiry time.Time
}

// Store is the shipped session verifier used by HTTP handlers.
type Store struct {
	mu    sync.Mutex
	byHash map[string]record
	ttl   time.Duration
}

func NewStore(ttl time.Duration) *Store {
	if ttl == 0 {
		ttl = 12 * time.Hour
	}
	return &Store{byHash: map[string]record{}, ttl: ttl}
}

func (s *Store) Issue(p Principal) (raw string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", err
	}
	raw = hex.EncodeToString(b)
	h := hashToken(raw)
	s.mu.Lock()
	s.byHash[h] = record{p: p, hash: h, expiry: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return raw, nil
}

func (s *Store) Verify(raw string) (Principal, error) {
	if raw == "" {
		return Principal{}, ErrUnauthenticated
	}
	h := hashToken(raw)
	s.mu.Lock()
	rec, ok := s.byHash[h]
	s.mu.Unlock()
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	if time.Now().After(rec.expiry) {
		return Principal{}, ErrExpired
	}
	return rec.p, nil
}

func Bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (s *Store) PrincipalFromRequest(r *http.Request) (Principal, error) {
	return s.Verify(Bearer(r))
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func SafeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
