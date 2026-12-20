package auth

import (
	"github.com/golang-jwt/jwt/v5"
	"strings"
	"testing"
	"time"
)

func TestToken(t *testing.T) {
	key := []byte(strings.Repeat("z", 32))
	token, err := Issue(key, 42, "HR")
	if err != nil {
		t.Fatal(err)
	}
	who, err := Verify(key, token)
	if err != nil || who.ID != 42 || who.Role != "HR" {
		t.Fatal("bad claims")
	}
	bad := []string{"", token + "abc", "bad.token"}
	for _, alg := range []jwt.SigningMethod{jwt.SigningMethodHS256, jwt.SigningMethodHS384} {
		for _, exp := range []int64{0, time.Now().Add(time.Hour).Unix()} {
			claims := jwt.MapClaims{"sub": "42", "role": "HR", "iss": "jobportal", "exp": exp}
			if alg == jwt.SigningMethodHS256 && exp != 0 {
				claims["iss"] = "other"
			}
			raw, _ := jwt.NewWithClaims(alg, claims).SignedString(key)
			bad = append(bad, raw)
		}
	}
	for _, raw := range bad {
		if _, err := Verify(key, raw); err == nil {
			t.Error("accepted invalid token")
		}
	}
}
