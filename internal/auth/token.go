package auth

import (
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"strconv"
	"strings"
	"time"
)

const (
	Student = "STUDENT"
	HR      = "HR"
	issuer  = "jobportal"
)

type Actor struct {
	ID   uint64
	Role string
}
type claims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

func Issue(key []byte, id uint64, role string) (string, error) {
	now := time.Now()
	payload := claims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: strconv.FormatUint(id, 10), Issuer: issuer, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(2 * time.Hour)),
	}, Role: role}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, payload).SignedString(key)
}
func Verify(key []byte, raw string) (Actor, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return Actor{}, errors.New("invalid token")
	}
	id, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || id == 0 || (c.Role != Student && c.Role != HR) {
		return Actor{}, errors.New("invalid claims")
	}
	return Actor{ID: id, Role: c.Role}, nil
}
func Bearer(key []byte, h string) (Actor, error) {
	fields := strings.Fields(h)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return Actor{}, errors.New("missing token")
	}
	return Verify(key, fields[1])
}
