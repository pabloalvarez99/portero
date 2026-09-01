package auth

import (
	"net/http"
	"testing"
	"time"
)

func TestVerifyRejectsMissingAndInvalid(t *testing.T) {
	s := NewStore(time.Hour)
	if _, err := s.Verify(""); err != ErrUnauthenticated {
		t.Fatalf("empty: %v", err)
	}
	if _, err := s.Verify("deadbeef"); err != ErrUnauthenticated {
		t.Fatalf("junk: %v", err)
	}
	r, _ := http.NewRequest("POST", "/v1/doors/x/unlock", nil)
	if _, err := s.PrincipalFromRequest(r); err != ErrUnauthenticated {
		t.Fatalf("no header: %v", err)
	}
}

func TestVerifyAcceptsIssuedSession(t *testing.T) {
	s := NewStore(time.Hour)
	tok, err := s.Issue(Principal{UserID: "u1", Role: "resident", OrgID: "o1"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if p.Role != "resident" || p.UserID != "u1" {
		t.Fatalf("%+v", p)
	}
	r, _ := http.NewRequest("POST", "/v1/invites", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	got, err := s.PrincipalFromRequest(r)
	if err != nil || got.UserID != "u1" {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestExpiredRejected(t *testing.T) {
	s := NewStore(time.Millisecond)
	tok, _ := s.Issue(Principal{UserID: "u", Role: "admin"})
	time.Sleep(5 * time.Millisecond)
	if _, err := s.Verify(tok); err != ErrExpired {
		t.Fatalf("want expired, got %v", err)
	}
}
