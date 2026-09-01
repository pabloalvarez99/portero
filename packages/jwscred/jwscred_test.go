package jwscred

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func key(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSignParseRoundTrip(t *testing.T) {
	k := key(t)
	now := time.Now()
	s, err := SignQR(k, "qr-iss-dev", QRClaims{
		Ver: 1, Site: "site_lab", ZN: []string{"lobby-main"}, Doors: []string{"door_lobby_a"}, Cls: "visitor",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "https://access.example.cl",
			ID:        "jti-1",
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(now.Add(30 * time.Minute)),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		t.Fatalf("not compact JWS: %s", s)
	}
	hdr, _, err := jwt.NewParser().ParseUnverified(s, jwt.MapClaims{})
	if err != nil {
		t.Fatal(err)
	}
	if typ, _ := hdr.Header["typ"].(string); typ != TypQR {
		t.Fatalf("typ=%v want %s", hdr.Header["typ"], TypQR)
	}
	c, err := ParseQR(s, func(*jwt.Token) (any, error) { return &k.PublicKey, nil }, 120*time.Second, now)
	if err != nil {
		t.Fatal(err)
	}
	if c.MU != 1 || c.Site != "site_lab" || c.Cls != "visitor" || c.ID != "jti-1" || len(c.Doors) != 1 {
		t.Fatalf("%+v", c)
	}
	raw, _ := json.Marshal(c)
	if strings.Contains(strings.ToLower(string(raw)), `"name"`) || strings.Contains(string(raw), "visitor_name") {
		t.Fatalf("PII in claims: %s", raw)
	}
}

func TestRejectWrongTyp(t *testing.T) {
	k := key(t)
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, QRClaims{
		Ver: 1, Site: "site_lab", Doors: []string{"door_lobby_a"}, MU: 1, Cls: "visitor",
		RegisteredClaims: jwt.RegisteredClaims{ID: "x", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))},
	})
	tok.Header["typ"] = "JWT"
	s, err := tok.SignedString(k)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseQR(s, func(*jwt.Token) (any, error) { return &k.PublicKey, nil }, 120*time.Second, now); err == nil {
		t.Fatal("expected typ reject")
	}
}

func TestRejectExpiredAndNBF(t *testing.T) {
	k := key(t)
	now := time.Now()
	kf := func(*jwt.Token) (any, error) { return &k.PublicKey, nil }
	expired, err := SignQR(k, "k1", QRClaims{
		Ver: 1, Site: "s", Doors: []string{"d"}, Cls: "visitor",
		RegisteredClaims: jwt.RegisteredClaims{
			ID: "e", ExpiresAt: jwt.NewNumericDate(now.Add(-200 * time.Second)),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Hour)),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseQR(expired, kf, 120*time.Second, now); err == nil {
		t.Fatal("expected exp fail")
	}
	nbf, err := SignQR(k, "k1", QRClaims{
		Ver: 1, Site: "s", Doors: []string{"d"}, Cls: "visitor",
		RegisteredClaims: jwt.RegisteredClaims{
			ID: "n", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			NotBefore: jwt.NewNumericDate(now.Add(200 * time.Second)),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseQR(nbf, kf, 120*time.Second, now); err == nil {
		t.Fatal("expected nbf fail")
	}
}
