package jwscred

import (
	"crypto/ecdsa"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const TypQR = "portero-qr+jwt"
const TypPolicy = "portero-policy+jwt"

type QRClaims struct {
	Ver   int      `json:"ver"`
	Site  string   `json:"site"`
	ZN    []string `json:"zn"`
	Doors []string `json:"doors"`
	MU    int      `json:"mu"`
	Cls   string   `json:"cls"`
	jwt.RegisteredClaims
}

func SignQR(priv *ecdsa.PrivateKey, kid string, c QRClaims) (string, error) {
	if c.MU == 0 {
		c.MU = 1
	}
	t := jwt.NewWithClaims(jwt.SigningMethodES256, c)
	t.Header["typ"] = TypQR
	t.Header["kid"] = kid
	return t.SignedString(priv)
}

func ParseQR(token string, keyfunc jwt.Keyfunc, skew time.Duration, now time.Time) (*QRClaims, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}),
		jwt.WithLeeway(skew),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	var c QRClaims
	tok, err := parser.ParseWithClaims(token, &c, keyfunc)
	if err != nil {
		return nil, err
	}
	if typ, _ := tok.Header["typ"].(string); typ != TypQR {
		return nil, errors.New("bad typ")
	}
	if c.MU < 1 {
		return nil, errors.New("mu")
	}
	return &c, nil
}
